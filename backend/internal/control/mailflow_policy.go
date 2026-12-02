package control

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type controlMailFlowSettings struct {
	PlusAddressing        bool
	SendFromAliases       bool
	SMTPAuth              bool
	ReplyAllProtection    bool
	ReplyAllMinRecipients int
	ReplyAllMinMessages   int
	ReplyAllBlockHours    int
}

func (s *Server) mailFlowSettings(ctx context.Context, tenantID string) controlMailFlowSettings {
	settings := controlMailFlowSettings{
		PlusAddressing: true, SendFromAliases: true, SMTPAuth: true,
		ReplyAllProtection: true, ReplyAllMinRecipients: 2500, ReplyAllMinMessages: 10,
		ReplyAllBlockHours: 6,
	}
	_ = s.db.QueryRow(ctx, `
		SELECT plus_addressing, send_from_aliases, smtp_auth, reply_all_protection,
		       reply_all_min_recipients, reply_all_min_messages, reply_all_block_hours
		FROM public.tenant_mail_flow_settings WHERE tenant_id=$1
	`, tenantID).Scan(&settings.PlusAddressing, &settings.SendFromAliases, &settings.SMTPAuth,
		&settings.ReplyAllProtection, &settings.ReplyAllMinRecipients, &settings.ReplyAllMinMessages,
		&settings.ReplyAllBlockHours)
	return settings
}

// routingForDomain returns the tenant and outbound permission for a managed
// domain, including a parent domain that accepts subdomains.
func (s *Server) routingForDomain(ctx context.Context, domain string) (tenantID string, allowOutbound bool, managed bool) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return "", true, false
	}
	err := s.db.QueryRow(ctx, `
		SELECT tenant_id::text, allow_outbound FROM public.mail_domains
		WHERE status IN ('verified','manual')
		  AND (lower(domain::text)=$1 OR (accept_subdomains AND $1 LIKE '%.' || lower(domain::text)))
		ORDER BY (lower(domain::text)=$1) DESC, length(domain::text) DESC LIMIT 1
	`, domain).Scan(&tenantID, &allowOutbound)
	if err != nil {
		return "", true, false
	}
	return tenantID, allowOutbound, true
}

func (s *Server) senderAliasAllowed(ctx context.Context, tenantID, saslUser, sender string) bool {
	saslUser = strings.ToLower(strings.TrimSpace(saslUser))
	sender = strings.ToLower(strings.TrimSpace(sender))
	if saslUser == "" || sender == "" {
		return true
	}
	var primary string
	if err := s.db.QueryRow(ctx, `SELECT lower(email::text) FROM public.users WHERE tenant_id=$1 AND lower(email::text)=$2 AND deleted_at IS NULL`, tenantID, saslUser).Scan(&primary); err != nil {
		// Some deployments use a dedicated submission identity; do the
		// conservative alias check against the requested sender itself.
		return true
	}
	if primary == sender {
		return true
	}
	var canSend bool
	if err := s.db.QueryRow(ctx, `
		SELECT can_send FROM public.user_aliases
		WHERE tenant_id=$1 AND user_id=(SELECT id FROM public.users WHERE tenant_id=$1 AND lower(email::text)=$2 AND deleted_at IS NULL)
		  AND lower(email::text)=$3 AND active
	`, tenantID, saslUser, sender).Scan(&canSend); err != nil {
		return false
	}
	return canSend
}

func (s *Server) activeReplyAllBlock(ctx context.Context, tenantID, senderDomain string) (time.Time, bool) {
	var until time.Time
	if err := s.db.QueryRow(ctx, `
		SELECT blocked_until FROM public.mail_flow_blocks
		WHERE tenant_id=$1 AND sender_domain=$2 AND blocked_until > now()
	`, tenantID, senderDomain).Scan(&until); err != nil {
		return time.Time{}, false
	}
	return until, true
}

func (s *Server) replyAllPolicy(ctx context.Context, tenantID, senderDomain, sender, queueID string, recipientCount int, settings controlMailFlowSettings) (string, string) {
	if !settings.ReplyAllProtection {
		return "", ""
	}
	if until, blocked := s.activeReplyAllBlock(ctx, tenantID, senderDomain); blocked {
		return "REPLY_ALL_BLOCKED", fmt.Sprintf("Reply-all storm protection is active until %s", until.UTC().Format(time.RFC3339))
	}
	if recipientCount < settings.ReplyAllMinRecipients {
		return "", ""
	}
	if queueID == "" {
		queueID = fmt.Sprintf("%s:%d", sender, time.Now().UnixNano())
	}
	if _, err := s.db.Exec(ctx, `
		INSERT INTO public.mail_flow_reply_all_events (tenant_id, sender_domain, sender, queue_id, recipient_count)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (tenant_id, sender_domain, queue_id) WHERE queue_id <> '' DO NOTHING
	`, tenantID, senderDomain, sender, queueID, recipientCount); err != nil {
		return "", ""
	}
	var count int
	_ = s.db.QueryRow(ctx, `
		SELECT count(*) FROM public.mail_flow_reply_all_events
		WHERE tenant_id=$1 AND sender_domain=$2 AND created_at > now() - interval '10 minutes'
	`, tenantID, senderDomain).Scan(&count)
	if count < settings.ReplyAllMinMessages {
		return "", ""
	}
	until := time.Now().UTC().Add(time.Duration(settings.ReplyAllBlockHours) * time.Hour)
	_, _ = s.db.Exec(ctx, `
		INSERT INTO public.mail_flow_blocks (tenant_id, sender_domain, blocked_until, reason)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (tenant_id, sender_domain) DO UPDATE SET blocked_until=excluded.blocked_until, reason=excluded.reason
	`, tenantID, senderDomain, until, fmt.Sprintf("reply-all storm: %d high-recipient messages in 10 minutes", count))
	return "REPLY_ALL_BLOCKED", fmt.Sprintf("Reply-all storm protection blocked this domain until %s", until.UTC().Format(time.RFC3339))
}

// mailFlowPolicyDecision is called from the SMTP policy daemon for every RCPT.
// It returns an empty string when normal policy should continue.
func (s *Server) mailFlowPolicyDecision(ctx context.Context, attrs map[string]string, authenticated, localClient bool) string {
	sender := strings.TrimSpace(attrs["sender"])
	recipient := strings.TrimSpace(attrs["recipient"])
	senderDomain := emailDomain(sender)
	recipientDomain := emailDomain(recipient)
	if recipientDomain != "" {
		recipientTenant, _, managedRecipient := s.routingForDomain(ctx, recipientDomain)
		if managedRecipient {
			settings := s.mailFlowSettings(ctx, recipientTenant)
			if !settings.PlusAddressing {
				localPart := recipient
				if at := strings.Index(localPart, "@"); at >= 0 {
					localPart = localPart[:at]
				}
				if strings.Contains(localPart, "+") {
					return "action=REJECT 5.1.1 Plus addressing is disabled for this organization"
				}
			}
		}
	}
	if senderDomain == "" || !(authenticated || localClient) {
		return ""
	}
	tenantID, allowOutbound, managed := s.routingForDomain(ctx, senderDomain)
	if !managed {
		return ""
	}
	settings := s.mailFlowSettings(ctx, tenantID)
	if !allowOutbound {
		return "action=REJECT 5.7.1 Sending is disabled for this domain"
	}
	if authenticated && !settings.SMTPAuth {
		return "action=REJECT 5.7.1 SMTP AUTH is disabled for this organization"
	}
	if authenticated && !settings.SendFromAliases && !s.senderAliasAllowed(ctx, tenantID, attrs["sasl_username"], sender) {
		return "action=REJECT 5.7.1 Sending from aliases is disabled for this organization"
	}
	recipientCount, _ := strconv.Atoi(strings.TrimSpace(attrs["recipient_count"]))
	code, reason := s.replyAllPolicy(ctx, tenantID, senderDomain, sender, strings.TrimSpace(attrs["queue_id"]), recipientCount, settings)
	if code != "" {
		return "action=DEFER 4.7.1 " + reason
	}
	return ""
}
