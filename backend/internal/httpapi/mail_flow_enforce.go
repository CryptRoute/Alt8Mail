package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/remotedomain"
)

func (s *Server) tenantLocalDomain(ctx context.Context, tenantID, domain string) (bool, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return false, nil
	}
	var exists bool
	err := s.store.DB.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM mail_domains
			WHERE tenant_id=$1 AND status IN ('verified','manual')
			  AND (lower(domain::text)=$2 OR (accept_subdomains AND $2 LIKE '%.' || lower(domain::text)))
		)
	`, tenantID, domain).Scan(&exists)
	return exists, err
}

func (s *Server) tenantLocalDomains(ctx context.Context, tenantID string) (map[string]bool, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT lower(domain::text), accept_subdomains FROM mail_domains
		WHERE tenant_id=$1 AND status IN ('verified','manual')
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]bool{}
	for rows.Next() {
		var domain string
		var subdomains bool
		if rows.Scan(&domain, &subdomains) == nil {
			result[domain] = subdomains
		}
	}
	return result, rows.Err()
}

func localDomainMatch(domains map[string]bool, domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domains[domain] {
		return true
	}
	for local, subdomains := range domains {
		if subdomains && strings.HasSuffix(domain, "."+local) {
			return true
		}
	}
	return false
}

func (s *Server) domainOutboundAllowed(ctx context.Context, tenantID, address string) (bool, error) {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return true, nil
	}
	domain := strings.ToLower(address[at+1:])
	var allowed bool
	err := s.store.DB.QueryRow(ctx, `
		SELECT allow_outbound FROM mail_domains
		WHERE tenant_id=$1 AND (lower(domain::text)=$2 OR (accept_subdomains AND $2 LIKE '%.' || lower(domain::text)))
		ORDER BY (lower(domain::text)=$2) DESC, length(domain::text) DESC LIMIT 1
	`, tenantID, domain).Scan(&allowed)
	if err != nil {
		return true, nil
	}
	return allowed, nil
}

func (s *Server) enforcePlusAddressing(ctx context.Context, tenantID string, recipients []any, enabled bool) error {
	if enabled {
		return nil
	}
	localDomains, err := s.tenantLocalDomains(ctx, tenantID)
	if err != nil {
		return nil
	}
	for _, raw := range recipients {
		person, _ := raw.(map[string]any)
		email := strings.ToLower(strings.TrimSpace(stateString(person, "email")))
		at := strings.LastIndex(email, "@")
		if at <= 0 {
			continue
		}
		local := email[:at]
		if strings.Contains(local, "+") && localDomainMatch(localDomains, email[at+1:]) {
			return fail(http.StatusBadRequest, "PLUS_ADDRESSING_DISABLED",
				"Plus addressing is disabled for this organization. Send to the recipient's base address.")
		}
	}
	return nil
}

func (s *Server) activeReplyAllBlock(ctx context.Context, tenantID, senderDomain string) (time.Time, bool) {
	var until time.Time
	if err := s.store.DB.QueryRow(ctx, `
		SELECT blocked_until FROM public.mail_flow_blocks
		WHERE tenant_id=$1 AND sender_domain=$2 AND blocked_until > now()
	`, tenantID, senderDomain).Scan(&until); err != nil {
		return time.Time{}, false
	}
	return until, true
}

func (s *Server) checkReplyAllStorm(ctx context.Context, tenantID, senderDomain, sender string, recipientCount int, settings mailFlowSettings) error {
	if !settings.ReplyAllProtection {
		return nil
	}
	senderDomain = strings.ToLower(strings.TrimSpace(senderDomain))
	if senderDomain == "" {
		return nil
	}
	if until, blocked := s.activeReplyAllBlock(ctx, tenantID, senderDomain); blocked {
		return failDetails(http.StatusTooManyRequests, "REPLY_ALL_BLOCKED",
			"Reply-all storm protection is active for this sender domain until "+formatAdminTime(until)+".",
			map[string]any{"blockedUntil": formatAdminTime(until)})
	}
	if recipientCount < settings.ReplyAllMinRecipients {
		return nil
	}
	eventID := newID("replyall")
	if _, err := s.store.DB.Exec(ctx, `
		INSERT INTO public.mail_flow_reply_all_events (tenant_id, sender_domain, sender, queue_id, recipient_count)
		VALUES ($1,$2,$3,$4,$5)
	`, tenantID, senderDomain, sender, eventID, recipientCount); err != nil {
		return nil
	}
	var count int
	_ = s.store.DB.QueryRow(ctx, `
		SELECT count(*) FROM public.mail_flow_reply_all_events
		WHERE tenant_id=$1 AND sender_domain=$2 AND created_at > now() - interval '10 minutes'
	`, tenantID, senderDomain).Scan(&count)
	if count < settings.ReplyAllMinMessages {
		return nil
	}
	until := time.Now().UTC().Add(time.Duration(settings.ReplyAllBlockHours) * time.Hour)
	_, _ = s.store.DB.Exec(ctx, `
		INSERT INTO public.mail_flow_blocks (tenant_id, sender_domain, blocked_until, reason)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (tenant_id, sender_domain) DO UPDATE SET blocked_until=excluded.blocked_until, reason=excluded.reason
	`, tenantID, senderDomain, until, fmt.Sprintf("reply-all storm: %d high-recipient messages in 10 minutes", count))
	return failDetails(http.StatusTooManyRequests, "REPLY_ALL_BLOCKED",
		"Reply-all storm protection blocked sending for "+senderDomain+" until "+formatAdminTime(until)+".",
		map[string]any{"blockedUntil": formatAdminTime(until), "messages": count})
}

func remotePolicyForItem(policy remotedomain.Effective) remotedomain.Effective {
	return policy
}

func effectiveRemotePolicyForItem(item map[string]any) remotedomain.Effective {
	if policy, ok := item["remotePolicy"].(remotedomain.Effective); ok {
		return policy
	}
	return remotedomain.Effective{
		AllowAutoReplies: true, AllowAutoForwarding: true, AllowDeliveryReports: true,
		AllowNonDeliveryReports: true, AllowMeetingForward: true, RichText: "follow_user",
	}
}

func recipientEmails(item map[string]any) []string {
	result := []string{}
	for _, key := range []string{"to", "cc", "bcc"} {
		for _, raw := range stateSlice(item, key) {
			person, _ := raw.(map[string]any)
			if email := strings.TrimSpace(stateString(person, "email")); email != "" {
				result = append(result, email)
			}
		}
	}
	return result
}

func recipientDomainList(item map[string]any) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, email := range recipientEmails(item) {
		at := strings.LastIndex(email, "@")
		if at < 0 {
			continue
		}
		domain := strings.ToLower(strings.TrimSpace(email[at+1:]))
		if domain != "" && !seen[domain] {
			seen[domain] = true
			result = append(result, domain)
		}
	}
	return result
}

func (s *Server) attachRemotePolicy(ctx context.Context, tenantID string, item map[string]any) {
	local, err := s.tenantLocalDomains(ctx, tenantID)
	if err != nil {
		local = map[string]bool{}
	}
	external := []string{}
	for _, domain := range recipientDomainList(item) {
		if !localDomainMatch(local, domain) {
			external = append(external, domain)
		}
	}
	item["remotePolicy"] = s.remotePolicyForRecipients(ctx, tenantID, external)
}
