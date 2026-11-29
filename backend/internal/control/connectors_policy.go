package control

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailconnector"
)

type connectorPolicyRule struct {
	ID         string
	Name       string
	Domains    []string
	AllowedIPs []string
	TLSMode    string
}

type connectorPolicySnapshot struct {
	byTenant     map[string][]connectorPolicyRule
	domainTenant map[string]string
	loadedAt     time.Time
}

func (s *Server) invalidateConnectorPolicyCache() {
	s.connectorPolicyMu.Lock()
	s.connectorPolicyAt = time.Time{}
	s.connectorPolicyMu.Unlock()
}

func (s *Server) currentConnectorPolicy(ctx context.Context) *connectorPolicySnapshot {
	if s.db == nil {
		return nil
	}
	s.connectorPolicyMu.Lock()
	defer s.connectorPolicyMu.Unlock()
	if s.connectorPolicy != nil && time.Since(s.connectorPolicyAt) < 10*time.Second {
		return s.connectorPolicy
	}
	snapshot, err := s.loadConnectorPolicySnapshot(ctx)
	if err != nil {
		s.logger.Warn("inbound connector policy cache refresh failed", "err", err)
		return s.connectorPolicy
	}
	s.connectorPolicy = snapshot
	s.connectorPolicyAt = time.Now()
	return snapshot
}

func (s *Server) loadConnectorPolicySnapshot(ctx context.Context) (*connectorPolicySnapshot, error) {
	snapshot := &connectorPolicySnapshot{
		byTenant:     map[string][]connectorPolicyRule{},
		domainTenant: map[string]string{},
		loadedAt:     time.Now(),
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, tenant_id::text, name, domains,
		       ARRAY(SELECT x::text FROM unnest(allowed_ips) x), tls_mode
		FROM public.mail_connectors
		WHERE direction='inbound' AND enabled AND validation_state IN ('valid','warning')
	`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var rule connectorPolicyRule
		var tenantID string
		if rows.Scan(&rule.ID, &tenantID, &rule.Name, &rule.Domains, &rule.AllowedIPs, &rule.TLSMode) == nil {
			snapshot.byTenant[tenantID] = append(snapshot.byTenant[tenantID], rule)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	domainRows, err := s.db.Query(ctx, `SELECT lower(domain::text), tenant_id::text FROM public.mail_domains`)
	if err != nil {
		return nil, err
	}
	for domainRows.Next() {
		var domain, tenantID string
		if domainRows.Scan(&domain, &tenantID) == nil {
			snapshot.domainTenant[domain] = tenantID
		}
	}
	domainRows.Close()
	return snapshot, domainRows.Err()
}

// connectorPolicyDecision enforces inbound partner connectors. It returns a
// policy response plus whether a connector matched. Local injections and
// authenticated submissions are deliberately outside connector scope: they
// belong to webmail, cron and the Alt8Mail submission path, not a partner.
func (s *Server) connectorPolicyDecision(ctx context.Context, attrs map[string]string) (string, bool) {
	response, cleartext, matched := evaluateInboundConnector(s.currentConnectorPolicy(ctx), attrs)
	if cleartext != nil {
		s.warnConnectorCleartext(*cleartext)
	}
	return response, matched
}

// evaluateInboundConnector is the pure decision used by the policy daemon and
// its unit tests. A nil snapshot means no connector data is available and the
// normal SMTP policy continues.
func evaluateInboundConnector(snapshot *connectorPolicySnapshot, attrs map[string]string) (string, *connectorPolicyRule, bool) {
	sender := strings.TrimSpace(attrs["sender"])
	recipient := strings.TrimSpace(attrs["recipient"])
	if recipient == "" || strings.TrimSpace(attrs["sasl_username"]) != "" {
		return "", nil, false
	}
	clientIP := strings.TrimSpace(attrs["client_address"])
	if parsed := net.ParseIP(clientIP); parsed == nil || parsed.IsLoopback() {
		return "", nil, false
	}
	if snapshot == nil {
		return "", nil, false
	}
	tenantID := snapshot.domainTenant[emailDomain(recipient)]
	if tenantID == "" {
		return "", nil, false
	}
	rules := snapshot.byTenant[tenantID]
	if len(rules) == 0 {
		return "", nil, false
	}
	senderDomain := emailDomain(sender)
	var ipRule *connectorPolicyRule
	var domainRule *connectorPolicyRule
	for i := range rules {
		rule := &rules[i]
		if mailconnector.AllowedIPMatches(rule.AllowedIPs, clientIP) {
			if ipRule == nil || senderDomain != "" && connectorDomainsMatch(rule.Domains, senderDomain) {
				ipRule = rule
			}
		}
		if senderDomain != "" && domainRule == nil && connectorDomainsMatch(rule.Domains, senderDomain) {
			domainRule = rule
		}
	}
	tlsActive := policyTLSActive(attrs)
	if ipRule != nil {
		if len(ipRule.Domains) == 0 {
			return "action=REJECT 5.7.1 Inbound connector has no authorized sender domains", nil, true
		}
		if senderDomain != "" && !connectorDomainsMatch(ipRule.Domains, senderDomain) {
			return "action=REJECT 5.7.1 Sender domain is not authorized for this inbound connector", nil, true
		}
		if ipRule.TLSMode != mailconnector.TLSModeOpportunistic && !tlsActive {
			return "action=REJECT 5.7.1 TLS is required for this inbound connector", nil, true
		}
		if ipRule.TLSMode == mailconnector.TLSModeOpportunistic && !tlsActive {
			return "action=DUNNO", ipRule, true
		}
		return "action=DUNNO", nil, true
	}
	if domainRule != nil {
		return "action=REJECT 5.7.1 Sender domain is configured for an inbound connector but this client IP is not authorized", nil, true
	}
	return "", nil, false
}

func connectorDomainsMatch(domains []string, senderDomain string) bool {
	for _, domain := range domains {
		if mailconnector.DomainMatches(domain, senderDomain) {
			return true
		}
	}
	return false
}

func policyTLSActive(attrs map[string]string) bool {
	for _, key := range []string{"encryption_protocol", "tls_version"} {
		value := strings.ToLower(strings.TrimSpace(attrs[key]))
		if value != "" && value != "none" && !strings.Contains(value, "plain") {
			return true
		}
	}
	return false
}

func (s *Server) warnConnectorCleartext(rule connectorPolicyRule) {
	if _, seen := s.connectorWarned.LoadOrStore(rule.ID+":inbound-cleartext", time.Now()); !seen {
		s.logger.Warn("inbound connector accepted cleartext mail under opportunistic TLS",
			"connector", rule.Name, "connector_id", rule.ID)
	}
}
