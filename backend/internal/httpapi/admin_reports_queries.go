package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type reportSQLBuilder struct {
	args       []any
	conditions []string
}

func (b *reportSQLBuilder) bind(value any) string {
	b.args = append(b.args, value)
	return fmt.Sprintf("$%d", len(b.args))
}

func (b *reportSQLBuilder) add(clause string, values ...any) {
	placeholders := make([]any, len(values))
	for index, value := range values {
		placeholders[index] = b.bind(value)
	}
	b.conditions = append(b.conditions, fmt.Sprintf(clause, placeholders...))
}

func (b *reportSQLBuilder) addRaw(clause string) {
	b.conditions = append(b.conditions, clause)
}

func (b *reportSQLBuilder) where() string {
	if len(b.conditions) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(b.conditions, " AND ")
}

func reportLikeFilter(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "*", "%")
	if !strings.Contains(value, "%") {
		value = "%" + value + "%"
	}
	return value
}

func addReportStatusCondition(b *reportSQLBuilder, column string, statuses []string) {
	if len(statuses) == 0 {
		return
	}
	placeholders := make([]string, 0, len(statuses))
	for _, status := range statuses {
		placeholders = append(placeholders, b.bind(status))
	}
	b.addRaw(column + " IN (" + strings.Join(placeholders, ", ") + ")")
}

func buildEventReportFilters(b *reportSQLBuilder, tenantID string, filters mailReportFilters, includeSenderRecipient bool) {
	b.add("e.tenant_id = %s", tenantID)
	b.add("e.event_at >= %s", filters.fromTime)
	b.add("e.event_at <= %s", filters.toTime)
	if includeSenderRecipient {
		if filters.Sender != "" {
			b.add("lower(e.sender::text) LIKE %s", reportLikeFilter(filters.Sender))
		}
		if filters.Recipient != "" {
			b.add("lower(e.recipient::text) LIKE %s", reportLikeFilter(filters.Recipient))
		}
	}
	if filters.Domain != "" {
		placeholder := b.bind(reportLikeFilter(filters.Domain))
		b.addRaw(fmt.Sprintf(
			"(lower(e.domain::text) LIKE %s OR split_part(lower(e.sender::text), '@', 2) LIKE %s OR split_part(lower(e.recipient::text), '@', 2) LIKE %s)",
			placeholder, placeholder, placeholder))
	}
	addReportStatusCondition(b, "lower(e.status)", reportStatusValues(filters))
	if filters.Direction != "" {
		b.add("lower(e.direction) = %s", filters.Direction)
	}
	if filters.Query != "" {
		placeholder := b.bind(reportLikeFilter(filters.Query))
		b.addRaw(fmt.Sprintf(
			"(e.subject ILIKE %s OR e.detail ILIKE %s OR e.queue_id ILIKE %s OR e.message_id ILIKE %s OR e.sender::text ILIKE %s OR e.recipient::text ILIKE %s)",
			placeholder, placeholder, placeholder, placeholder, placeholder, placeholder))
	}
}

func mailReportEventSQL(tenantID string, filters mailReportFilters, direction string, statuses []string) (string, []any) {
	b := &reportSQLBuilder{}
	buildEventReportFilters(b, tenantID, filters, true)
	if direction != "" {
		b.add("e.direction = %s", direction)
	}
	addReportStatusCondition(b, "e.status", statuses)
	limit := b.bind(filters.Limit)
	query := `
		SELECT e.event_at, e.queue_id, e.message_id, e.sender::text, e.recipient::text,
		       e.domain::text, e.direction, e.status, e.size_bytes, e.delay_seconds,
		       e.relay, e.subject, e.detail
		FROM control.mail_events e` + b.where() + `
		ORDER BY e.event_at DESC, e.id DESC
		LIMIT ` + limit
	return query, b.args
}

func mailReportAutoForwardedSQL(tenantID string, filters mailReportFilters) (string, []any) {
	b := &reportSQLBuilder{}
	buildEventReportFilters(b, tenantID, filters, true)
	b.addRaw("e.direction = 'inbound'")
	b.addRaw("u.deleted_at IS NULL")
	b.addRaw("lower(COALESCE(aps.state #>> '{sieve,forwarding,enabled}', 'false')) IN ('true', 't', '1')")
	b.addRaw("COALESCE(aps.state #>> '{sieve,forwarding,target}', '') <> ''")
	limit := b.bind(filters.Limit)
	query := `
		SELECT e.event_at, e.queue_id, e.message_id, e.sender::text, e.recipient::text,
		       e.domain::text, e.direction, e.status, e.size_bytes, e.delay_seconds,
		       e.relay, e.subject, e.detail,
		       COALESCE(aps.state #>> '{sieve,forwarding,target}', '') AS forwarded_to,
		       u.email::text AS forwarding_user
		FROM control.mail_events e
		JOIN public.users u
		  ON u.tenant_id = e.tenant_id AND lower(u.email::text) = lower(e.recipient::text)
		JOIN public.app_states aps
		  ON aps.user_id = u.id AND aps.tenant_id = e.tenant_id` + b.where() + `
		ORDER BY e.event_at DESC, e.id DESC
		LIMIT ` + limit
	return query, b.args
}

func mailReportQueuedEventSQL(tenantID string, filters mailReportFilters) (string, []any) {
	b := &reportSQLBuilder{}
	buildEventReportFilters(b, tenantID, filters, true)
	b.addRaw("e.status = 'deferred'")
	limit := b.bind(filters.Limit)
	query := `
		SELECT e.event_at, 'deferred event', e.queue_id, e.sender::text, e.recipient::text,
		       e.status, e.detail, e.size_bytes, e.event_at, e.domain::text
		FROM control.mail_events e` + b.where() + `
		ORDER BY e.event_at DESC, e.id DESC
		LIMIT ` + limit
	return query, b.args
}

func mailReportSMTPAuthSQL(tenantID string, filters mailReportFilters) (string, []any) {
	b := &reportSQLBuilder{}
	b.addRaw("EXISTS (SELECT 1 FROM public.mail_domains d WHERE d.tenant_id = " + b.bind(tenantID) + " AND lower(d.domain::text) = lower(a.sender_domain::text))")
	b.add("a.attempted_at >= %s", filters.fromTime)
	b.add("a.attempted_at <= %s", filters.toTime)
	if filters.Sender != "" {
		placeholder := b.bind(reportLikeFilter(filters.Sender))
		b.addRaw(fmt.Sprintf("(lower(a.sender::text) LIKE %s OR lower(a.sasl_user) LIKE %s)", placeholder, placeholder))
	}
	if filters.Recipient != "" {
		b.add("lower(a.recipient::text) LIKE %s", reportLikeFilter(filters.Recipient))
	}
	if filters.Domain != "" {
		placeholder := b.bind(reportLikeFilter(filters.Domain))
		b.addRaw(fmt.Sprintf(
			"(lower(a.sender_domain::text) LIKE %s OR split_part(lower(a.recipient::text), '@', 2) LIKE %s)",
			placeholder, placeholder))
	}
	addReportStatusCondition(b, "lower(a.action)", reportStatusValues(filters))
	if filters.Client != "" {
		b.add("lower(a.client_address) LIKE %s", reportLikeFilter(filters.Client))
	}
	if filters.Query != "" {
		placeholder := b.bind(reportLikeFilter(filters.Query))
		b.addRaw(fmt.Sprintf(
			"(a.queue_id ILIKE %s OR a.sender::text ILIKE %s OR a.recipient::text ILIKE %s OR a.sasl_user ILIKE %s OR a.client_address ILIKE %s OR a.reason ILIKE %s)",
			placeholder, placeholder, placeholder, placeholder, placeholder, placeholder))
	}
	limit := b.bind(filters.Limit)
	query := `
		SELECT a.attempted_at, a.queue_id, a.sender::text, a.sender_domain::text,
		       a.recipient::text, a.size_bytes, a.sasl_user, a.client_address, a.action, a.reason
		FROM control.outbound_attempts a` + b.where() + `
		ORDER BY a.attempted_at DESC, a.id DESC
		LIMIT ` + limit
	return query, b.args
}

func mailReportDomainAuthSQL(tenantID string, filters mailReportFilters) (string, []any) {
	b := &reportSQLBuilder{}
	tenant := b.bind(tenantID)
	from := b.bind(filters.fromTime)
	to := b.bind(filters.toTime)
	domainClause := ""
	if filters.Domain != "" {
		domainClause = " AND lower(d.domain::text) LIKE " + b.bind(reportLikeFilter(filters.Domain))
	}
	limit := b.bind(filters.Limit)
	query := fmt.Sprintf(`
		SELECT d.domain::text, d.status, d.dmarc_policy, COALESCE(d.dkim_selector, ''),
		       d.dkim_verified, d.dmarc_verified,
		       COALESCE(stats.reports, 0)::bigint,
		       COALESCE(stats.messages, 0)::bigint,
		       COALESCE(stats.passed, 0)::bigint,
		       COALESCE(stats.failed, 0)::bigint,
		       CASE WHEN COALESCE(stats.messages, 0) > 0
		            THEN round(100.0 * stats.passed::numeric / stats.messages, 1)::float8 END,
		       stats.last_report_at, COALESCE(stats.last_org, ''),
		       COALESCE(top.source_ip::text, ''), COALESCE(top.hits, 0)::bigint
		FROM public.mail_domains d
		LEFT JOIN LATERAL (
			SELECT count(*)::bigint AS reports,
			       COALESCE(sum(r.messages_count), 0)::bigint AS messages,
			       COALESCE(sum(r.pass_count), 0)::bigint AS passed,
			       COALESCE(sum(r.fail_count), 0)::bigint AS failed,
			       max(r.created_at) AS last_report_at,
			       (array_agg(r.org_name ORDER BY r.created_at DESC))[1] AS last_org
			FROM public.dmarc_reports r
			WHERE r.tenant_id = d.tenant_id
			  AND lower(r.domain::text) = lower(d.domain::text)
			  AND r.created_at >= %s AND r.created_at <= %s
		) stats ON true
		LEFT JOIN LATERAL (
			SELECT rec.source_ip, sum(rec.count)::bigint AS hits
			FROM public.dmarc_records rec
			JOIN public.dmarc_reports rep ON rep.id = rec.report_id
			WHERE rep.tenant_id = d.tenant_id
			  AND lower(rep.domain::text) = lower(d.domain::text)
			  AND rep.created_at >= %s AND rep.created_at <= %s
			  AND (lower(rec.aligned_dkim) <> 'pass' OR lower(rec.aligned_spf) <> 'pass')
			GROUP BY rec.source_ip
			ORDER BY hits DESC
			LIMIT 1
		) top ON true
		WHERE d.tenant_id = %s%s
		ORDER BY d.is_primary DESC, d.domain ASC
		LIMIT %s`, from, to, from, to, tenant, domainClause, limit)
	return query, b.args
}

func mailReportTransportRuleSQL(tenantID string, filters mailReportFilters) (string, []any) {
	b := &reportSQLBuilder{}
	b.add("r.tenant_id = %s", tenantID)
	b.add("r.created_at >= %s", filters.fromTime)
	b.add("r.created_at <= %s", filters.toTime)
	addReportStatusCondition(b, "lower(r.result)", reportStatusValues(filters))
	if filters.Query != "" {
		placeholder := b.bind(reportLikeFilter(filters.Query))
		b.addRaw(fmt.Sprintf(
			"(rl.name ILIKE %s OR r.message_id ILIKE %s OR r.queue_id ILIKE %s OR r.action ILIKE %s)",
			placeholder, placeholder, placeholder, placeholder))
	}
	limit := b.bind(filters.Limit)
	query := `
		SELECT r.created_at, rl.name, r.rule_id, r.action, r.result, r.message_id, r.queue_id, r.duration_ms
		FROM public.mail_flow_rule_runs r
		JOIN public.mail_flow_rules rl ON rl.id = r.rule_id AND rl.tenant_id = r.tenant_id` + b.where() + `
		ORDER BY r.created_at DESC
		LIMIT ` + limit
	return query, b.args
}

func mailReportTopSQL(tenantID string, filters mailReportFilters) (string, []any) {
	b := &reportSQLBuilder{}
	buildEventReportFilters(b, tenantID, filters, false)
	sender := b.bind(reportLikeFilter(filters.Sender))
	recipient := b.bind(reportLikeFilter(filters.Recipient))
	limit := b.bind(filters.Limit)
	query := `
		WITH base AS (
			SELECT e.sender, e.recipient, e.size_bytes, e.event_at
			FROM control.mail_events e` + b.where() + `
		), activity AS (
			SELECT 'sender' AS kind, sender::text AS address, count(*)::bigint AS messages,
			       COALESCE(sum(size_bytes), 0)::bigint AS bytes,
			       min(event_at) AS first_seen, max(event_at) AS last_seen
			FROM base
			WHERE (` + sender + `::text = '' OR lower(sender::text) LIKE ` + sender + `)
			GROUP BY sender
			UNION ALL
			SELECT 'recipient' AS kind, recipient::text AS address, count(*)::bigint AS messages,
			       COALESCE(sum(size_bytes), 0)::bigint AS bytes,
			       min(event_at) AS first_seen, max(event_at) AS last_seen
			FROM base
			WHERE (` + recipient + `::text = '' OR lower(recipient::text) LIKE ` + recipient + `)
			GROUP BY recipient
		)
		SELECT kind, address, messages, bytes, first_seen, last_seen
		FROM activity
		WHERE address <> ''
		ORDER BY messages DESC, address ASC
		LIMIT ` + limit
	return query, b.args
}

/* ------------------------------------------------------------
   Postfix queue snapshot
------------------------------------------------------------ */

type reportPostfixRecipient struct {
	Address     string
	DelayReason string
}

type reportPostfixQueueItem struct {
	QueueID     string
	Sender      string
	MessageSize int64
	ArrivalTime time.Time
	Recipients  []reportPostfixRecipient
}

func (s *Server) reportPostfixQueue(ctx context.Context) []reportPostfixQueueItem {
	queueCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	command := exec.CommandContext(queueCtx, "postqueue", "-j")
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil
	}
	if err := command.Start(); err != nil {
		return nil
	}
	items := []reportPostfixQueueItem{}
	limited := false
	totalRecipients := 0
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var raw struct {
			QueueID     string `json:"queue_id"`
			ArrivalTime int64  `json:"arrival_time"`
			MessageSize int64  `json:"message_size"`
			Sender      string `json:"sender"`
			Recipients  []struct {
				Address     string `json:"address"`
				DelayReason string `json:"delay_reason"`
			} `json:"recipients"`
		}
		if json.Unmarshal([]byte(line), &raw) != nil || strings.TrimSpace(raw.QueueID) == "" {
			continue
		}
		item := reportPostfixQueueItem{
			QueueID: raw.QueueID, Sender: raw.Sender, MessageSize: raw.MessageSize,
			ArrivalTime: time.Unix(raw.ArrivalTime, 0).UTC(),
		}
		for _, recipient := range raw.Recipients {
			if strings.TrimSpace(recipient.Address) == "" {
				continue
			}
			item.Recipients = append(item.Recipients, reportPostfixRecipient{
				Address: recipient.Address, DelayReason: recipient.DelayReason,
			})
		}
		if len(item.Recipients) > 0 {
			items = append(items, item)
			totalRecipients += len(item.Recipients)
		}
		if len(items) >= 10000 || totalRecipients >= 50000 {
			limited = true
			break
		}
	}
	_ = scanner.Err()
	if limited {
		_ = stdout.Close()
	}
	_ = command.Wait()
	return items
}
