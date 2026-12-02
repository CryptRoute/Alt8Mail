package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type adminDomainRow struct {
	ID                 string
	Domain             string
	Selector           string
	Status             string
	Token              string
	DMARCPolicy        string
	CatchAll           string
	LastError          string
	DKIMRecord         string
	DKIMKeyError       string
	MTAMode            string
	MTALastError       string
	DomainType         string
	RelayConnectorID   string
	RelayConnectorName string
	MTAMaxAge          int
	MailboxCount       int
	IsPrimary          bool
	MX                 bool
	SPF                bool
	DKIM               bool
	DMARC              bool
	MTAVerified        bool
	AcceptSubdomains   bool
	AllowOutbound      bool
	VerifiedAt         *time.Time
	LastChecked        *time.Time
	Created            *time.Time
}

func (s *Server) adminDomainRows(ctx context.Context, tenantID, id string) ([]adminDomainRow, error) {
	query := `
		SELECT d.id::text, d.domain::text, d.is_primary, COALESCE(d.dkim_selector, ''), d.status,
		       COALESCE(d.verification_token, ''), d.verified_at, d.mx_verified, d.spf_verified,
		       d.dkim_verified, d.dmarc_verified, d.dmarc_policy, d.catch_all, d.last_checked_at, d.last_error, d.created_at,
		       COALESCE(d.dkim_record, ''), COALESCE(d.dkim_key_error, ''),
		       d.mta_sts_mode, d.mta_sts_max_age, d.mta_sts_verified, d.mta_sts_last_error,
		       d.domain_type, d.accept_subdomains, d.allow_outbound,
		       COALESCE(d.relay_connector_id, ''), COALESCE(c.name, ''),
		       (SELECT count(*) FROM users u
		        WHERE u.tenant_id = d.tenant_id AND u.deleted_at IS NULL
		          AND (lower(split_part(u.email::text, '@', 2)) = lower(d.domain::text)
		               OR (d.accept_subdomains AND lower(split_part(u.email::text, '@', 2)) LIKE '%.' || lower(d.domain::text)))) AS mailbox_count
		FROM mail_domains d
		LEFT JOIN mail_connectors c ON c.id = d.relay_connector_id AND c.tenant_id = d.tenant_id
		WHERE d.tenant_id = $1`
	args := []any{tenantID}
	if id != "" {
		query += ` AND d.id = $2`
		args = append(args, id)
	}
	query += ` ORDER BY d.is_primary DESC, d.domain`
	rows, err := s.store.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []adminDomainRow{}
	for rows.Next() {
		var row adminDomainRow
		if rows.Scan(&row.ID, &row.Domain, &row.IsPrimary, &row.Selector, &row.Status,
			&row.Token, &row.VerifiedAt, &row.MX, &row.SPF, &row.DKIM, &row.DMARC,
			&row.DMARCPolicy, &row.CatchAll, &row.LastChecked, &row.LastError, &row.Created,
			&row.DKIMRecord, &row.DKIMKeyError, &row.MTAMode, &row.MTAMaxAge, &row.MTAVerified,
			&row.MTALastError, &row.DomainType, &row.AcceptSubdomains, &row.AllowOutbound,
			&row.RelayConnectorID, &row.RelayConnectorName, &row.MailboxCount) != nil {
			continue
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *Server) adminDomainEntry(row adminDomainRow) map[string]any {
	mailReady := (row.Status == "verified" || row.Status == "manual") && row.MX && row.SPF && row.DKIM && row.DMARC
	policy := mtaSTSPolicy{Domain: row.Domain, Mode: row.MTAMode, MaxAge: row.MTAMaxAge, MailHost: s.cfg.MailHostname}
	domainType := row.DomainType
	if domainType == "" {
		domainType = "authoritative"
	}
	entry := map[string]any{
		"id": row.ID, "domain": row.Domain, "isPrimary": row.IsPrimary, "dkimSelector": row.Selector,
		"status": row.Status, "verificationToken": row.Token, "dmarcPolicy": row.DMARCPolicy,
		"mailboxCount": row.MailboxCount, "catchAll": row.CatchAll, "lastError": row.LastError,
		"mailHostname": s.cfg.MailHostname, "dkimKeyReady": row.DKIMRecord != "", "dkimKeyError": row.DKIMKeyError,
		"mailReady": mailReady, "domainType": domainType, "acceptSubdomains": row.AcceptSubdomains,
		"allowOutbound": row.AllowOutbound, "relayConnectorId": row.RelayConnectorID,
		"relayConnectorName": row.RelayConnectorName,
		"mtaStsMode":         normalizeMTASTSMode(row.MTAMode), "mtaStsMaxAge": normalizeMTASTSMaxAge(row.MTAMaxAge),
		"mtaStsVerified": row.MTAVerified, "mtaStsLastError": row.MTALastError, "mtaStsPolicyUrl": policy.URL(),
		"checks": map[string]any{
			"verification": row.Status == "verified" || row.Status == "manual",
			"mx":           row.MX, "spf": row.SPF, "dkim": row.DKIM, "dmarc": row.DMARC,
			"mtaSts": normalizeMTASTSMode(row.MTAMode) == "none" || row.MTAVerified,
		},
		"records": domainRecordsWithMTA(row.Domain, row.Selector, row.Token, s.cfg.MailHostname,
			row.DKIMRecord, row.DMARCPolicy, row.MTAMode, row.MTAMaxAge),
	}
	if row.VerifiedAt != nil {
		entry["verifiedAt"] = formatAdminTime(*row.VerifiedAt)
	}
	if row.LastChecked != nil {
		entry["lastCheckedAt"] = formatAdminTime(*row.LastChecked)
	}
	if row.Created != nil {
		entry["createdAt"] = formatAdminTime(*row.Created)
	}
	return entry
}

func (s *Server) adminListDomains(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.adminDomainRows(r.Context(), sess.ActiveTenantID, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DOMAINS", "Could not load domains")
		return
	}
	domains := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		domains = append(domains, s.adminDomainEntry(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"domains": domains, "count": len(domains)})
}

func (s *Server) adminDomainDetail(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.adminDomainRows(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DOMAINS", "Could not load domain")
		return
	}
	if len(rows) == 0 {
		writeError(w, http.StatusNotFound, "DOMAIN_NOT_FOUND", "Domain not found")
		return
	}
	row := rows[0]
	days := portalRangeDays(r.URL.Query().Get("days"))
	analytics, err := s.adminDomainAnalytics(r.Context(), sess.ActiveTenantID, row.Domain, row.AcceptSubdomains, days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DOMAIN_ANALYTICS", "Could not load domain analytics")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"domain": s.adminDomainEntry(row), "analytics": analytics})
}

func domainEventMatch(column, domain string, subdomains bool) string {
	expr := fmt.Sprintf("lower(split_part(%s::text, '@', 2))", column)
	if subdomains {
		return "(" + expr + " = $2 OR " + expr + " LIKE '%.' || $2)"
	}
	return expr + " = $2"
}

func (s *Server) adminDomainAnalytics(ctx context.Context, tenantID, domain string, subdomains bool, days int) (map[string]any, error) {
	from := time.Now().UTC().AddDate(0, 0, -days+1).Truncate(24 * time.Hour)
	recipientMatch := domainEventMatch("recipient", strings.ToLower(domain), subdomains)
	senderMatch := domainEventMatch("sender", strings.ToLower(domain), subdomains)
	where := "tenant_id = $1 AND event_at >= $3 AND ((" + recipientMatch + ") OR (" + senderMatch + "))"

	byDay := map[string]map[string]int64{}
	if rows, err := s.store.DB.Query(ctx, `
		SELECT to_char((event_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD') AS day,
		       count(*) FILTER (WHERE direction='inbound' AND `+recipientMatch+`),
		       count(*) FILTER (WHERE direction='outbound' AND `+senderMatch+`),
		       count(*) FILTER (WHERE status IN ('sent','received') AND ((`+recipientMatch+`) OR (`+senderMatch+`))),
		       count(*) FILTER (WHERE status='deferred' AND ((`+recipientMatch+`) OR (`+senderMatch+`))),
		       count(*) FILTER (WHERE status IN ('bounced','rejected','expired') AND ((`+recipientMatch+`) OR (`+senderMatch+`)))
		FROM control.mail_events WHERE `+where+` GROUP BY 1 ORDER BY 1
	`, tenantID, strings.ToLower(domain), from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var day string
			var inbound, outbound, delivered, deferred, failed int64
			if rows.Scan(&day, &inbound, &outbound, &delivered, &deferred, &failed) == nil {
				byDay[day] = map[string]int64{"inbound": inbound, "outbound": outbound, "delivered": delivered, "deferred": deferred, "failed": failed}
			}
		}
	}
	series := make([]map[string]any, 0, days)
	var totalIn, totalOut, totalDelivered, totalDeferred, totalFailed int64
	for _, key := range portalDayKeys(from, days) {
		entry := byDay[key]
		if entry == nil {
			entry = map[string]int64{}
		}
		series = append(series, map[string]any{
			"date": key, "inbound": entry["inbound"], "outbound": entry["outbound"],
			"delivered": entry["delivered"], "deferred": entry["deferred"], "failed": entry["failed"],
		})
		totalIn += entry["inbound"]
		totalOut += entry["outbound"]
		totalDelivered += entry["delivered"]
		totalDeferred += entry["deferred"]
		totalFailed += entry["failed"]
	}
	settled := totalDelivered + totalFailed
	deliveryRate := 100.0
	if settled > 0 {
		deliveryRate = float64(totalDelivered) * 100 / float64(settled)
	}
	topSenders := []map[string]any{}
	if rows, err := s.store.DB.Query(ctx, `
		SELECT sender::text, count(*) FROM control.mail_events
		WHERE tenant_id=$1 AND event_at>=$3 AND direction='inbound' AND `+recipientMatch+`
		GROUP BY sender ORDER BY count(*) DESC, sender LIMIT 6
	`, tenantID, strings.ToLower(domain), from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var sender string
			var count int64
			if rows.Scan(&sender, &count) == nil {
				topSenders = append(topSenders, map[string]any{"email": sender, "count": count})
			}
		}
	}
	topRecipients := []map[string]any{}
	if rows, err := s.store.DB.Query(ctx, `
		SELECT recipient::text, count(*) FROM control.mail_events
		WHERE tenant_id=$1 AND event_at>=$3 AND direction='outbound' AND `+senderMatch+`
		GROUP BY recipient ORDER BY count(*) DESC, recipient LIMIT 6
	`, tenantID, strings.ToLower(domain), from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var recipient string
			var count int64
			if rows.Scan(&recipient, &count) == nil {
				topRecipients = append(topRecipients, map[string]any{"email": recipient, "count": count})
			}
		}
	}
	dmarcWhere := "tenant_id=$1 AND range_begin>=$3 AND (lower(domain::text)=$2"
	if subdomains {
		dmarcWhere += " OR lower(domain::text) LIKE '%.' || $2"
	}
	dmarcWhere += ")"
	dmarc := map[string]any{"available": false}
	var reports int
	var dmarcMessages, dmarcPass, dmarcFail int64
	if err := s.store.DB.QueryRow(ctx, `
		SELECT count(*), COALESCE(sum(messages_count),0), COALESCE(sum(pass_count),0), COALESCE(sum(fail_count),0)
		FROM public.dmarc_reports WHERE `+dmarcWhere+`
	`, tenantID, strings.ToLower(domain), from).Scan(&reports, &dmarcMessages, &dmarcPass, &dmarcFail); err == nil && reports > 0 {
		rate := 0.0
		if dmarcMessages > 0 {
			rate = float64(dmarcPass) * 100 / float64(dmarcMessages)
		}
		dmarc = map[string]any{"available": true, "reports": reports, "messages": dmarcMessages, "passed": dmarcPass, "failed": dmarcFail, "passRate": rate}
	}
	return map[string]any{
		"days": days, "series": series,
		"totals": map[string]any{"inbound": totalIn, "outbound": totalOut, "delivered": totalDelivered,
			"deferred": totalDeferred, "failed": totalFailed, "deliveryRate": deliveryRate},
		"topSenders": topSenders, "topRecipients": topRecipients, "dmarc": dmarc,
	}, nil
}

// adminRelayConnectorName validates the connector used by an internal relay
// domain. An empty connector is the Default option: unknown recipients use
// Postfix's normal outbound delivery (MX lookup) instead of a smart host.
// A named connector must belong to the tenant, be enabled and be outbound.
func (s *Server) adminRelayConnectorName(ctx context.Context, tenantID, connectorID string) (string, error) {
	connectorID = strings.TrimSpace(connectorID)
	if connectorID == "" {
		return "Default (Postfix internally)", nil
	}
	var name string
	err := s.store.DB.QueryRow(ctx, `
		SELECT name FROM mail_connectors
		WHERE id=$1 AND tenant_id=$2 AND direction='outbound' AND enabled
		  AND validation_state <> 'invalid'
	`, connectorID, tenantID).Scan(&name)
	if err != nil {
		return "", fmt.Errorf("Choose an enabled outbound connector, or keep Default so Postfix delivers unknown recipients directly")
	}
	return name, nil
}
