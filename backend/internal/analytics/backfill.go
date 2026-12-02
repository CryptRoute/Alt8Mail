package analytics

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const backfillKey = "backfill_v1"

// Backfill imports the last 30 days of existing source tables once. It is
// idempotent through analytics_event_keys and safe to retry after a failure.
func (w *Worker) Backfill(ctx context.Context) error {
	if w.db == nil || w.emitter == nil {
		return errors.New("analytics backfill requires database and emitter")
	}
	var state string
	_ = w.db.QueryRow(ctx, `SELECT COALESCE(value->>'state','') FROM public.analytics_meta WHERE key=$1`, backfillKey).Scan(&state)
	if state == "complete" {
		return nil
	}
	conn, err := w.db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, backfillAdvisoryLock).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return nil
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, backfillAdvisoryLock) //nolint:errcheck
	_, _ = w.db.Exec(ctx, `INSERT INTO public.analytics_meta (key,value,updated_at) VALUES ($1,$2::jsonb,now())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`,
		backfillKey, `{"state":"running"}`)
	since := time.Now().UTC().AddDate(0, 0, -30)
	for _, step := range []func(context.Context, time.Time) error{
		w.backfillMail,
		w.backfillAdminAudit,
		w.backfillUserAudit,
		w.backfillSecurityReports,
		w.backfillSecurityBlocks,
		w.backfillAI,
		w.backfillAddons,
		w.backfillStorage,
		w.backfillControlAudit,
	} {
		if err := step(ctx, since); err != nil {
			_, _ = w.db.Exec(ctx, `UPDATE public.analytics_meta SET value=$2::jsonb, updated_at=now() WHERE key=$1`,
				backfillKey, fmt.Sprintf(`{"state":"failed","error":%q}`, truncate(err.Error(), 300)))
			return err
		}
	}
	_, _ = w.db.Exec(ctx, `UPDATE public.analytics_meta SET value=$2::jsonb, updated_at=now() WHERE key=$1`,
		backfillKey, fmt.Sprintf(`{"state":"complete","completedAt":%q}`, time.Now().UTC().Format(time.RFC3339)))
	return nil
}

func (w *Worker) backfillMail(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "control.mail_events") {
		return nil
	}
	var lastID int64
	for {
		rows, err := w.db.Query(ctx, `
			SELECT id, event_at, status, direction, COALESCE(tenant_id::text,''), COALESCE(domain::text,''),
			       COALESCE(recipient::text,''), COALESCE(message_id,''), COALESCE(queue_id,''),
			       size_bytes, delay_seconds, COALESCE(client_ip::text,'')
			FROM control.mail_events
			WHERE id > $1 AND event_at > $2
			ORDER BY id LIMIT 500
		`, lastID, since)
		if err != nil {
			return err
		}
		batch := []Event{}
		for rows.Next() {
			var id int64
			var at time.Time
			var status, direction, tenant, domain, recipient, messageID, queueID, clientIP string
			var sizeBytes int64
			var delaySeconds int
			if err := rows.Scan(&id, &at, &status, &direction, &tenant, &domain, &recipient, &messageID, &queueID, &sizeBytes, &delaySeconds, &clientIP); err != nil {
				rows.Close()
				return err
			}
			lastID = id
			if tenant == "" {
				continue
			}
			eventType, outcome, severity := mailEventType(status)
			duration := delaySeconds * 1000
			directionValue := strings.TrimSpace(direction)
			if directionValue == "" {
				directionValue = "unknown"
			}
			domainValue := strings.TrimSpace(domain)
			if domainValue == "" {
				domainValue = "unknown"
			}
			attrs := map[string]string{"direction": directionValue, "recipientDomain": domainValue, "status": status}
			if eventType == "mail.bounced" {
				attrs["bounceType"] = "unknown"
			}
			if eventType == "mail.rejected" {
				attrs["reasonCode"] = "unknown"
			}
			batch = append(batch, Event{
				OccurredAt: at, TenantID: tenant, EventClass: ClassMail, EventType: eventType,
				SourceSystem: "control.mail_events", SourceID: "mail:" + strconv.FormatInt(id, 10),
				Severity: severity, Outcome: outcome, ActorKind: ActorSystem,
				Domain: domain, Mailbox: recipient, MessageID: messageID, QueueID: queueID, IP: clientIP,
				DurationMS: &duration, Bytes: &sizeBytes,
				Attributes: attrs,
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(batch) == 0 {
			if lastID == 0 {
				return nil
			}
			return nil
		}
		if err := w.emitter.EmitBatch(ctx, batch); err != nil {
			return err
		}
		if len(batch) < 500 {
			return nil
		}
	}
}

func mailEventType(status string) (string, Outcome, Severity) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "deferred":
		return "mail.deferred", OutcomeDeferred, SeverityLow
	case "bounced", "expired":
		return "mail.bounced", OutcomeFailure, SeverityMedium
	case "rejected":
		return "mail.rejected", OutcomeFailure, SeverityMedium
	case "sent", "received":
		return "mail.delivered", OutcomeSuccess, SeverityInfo
	default:
		return "mail.delivered", OutcomeUnknown, SeverityInfo
	}
}

func (w *Worker) backfillAdminAudit(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "public.admin_audit_log") {
		return nil
	}
	var lastID int64
	for {
		rows, err := w.db.Query(ctx, `
			SELECT id, COALESCE(tenant_id::text,''), COALESCE(actor_id::text,''), actor_email::text,
			       action, COALESCE(target,''), COALESCE(ip::text,''), COALESCE(user_agent,''), created_at,
			       COALESCE(metadata->>'correlationId','')
			FROM public.admin_audit_log WHERE id > $1 AND created_at > $2 ORDER BY id LIMIT 500
		`, lastID, since)
		if err != nil {
			return err
		}
		batch := []Event{}
		for rows.Next() {
			var id int64
			var tenant, actorID, actorEmail, action, target, ip, ua, correlationID string
			var at time.Time
			if err := rows.Scan(&id, &tenant, &actorID, &actorEmail, &action, &target, &ip, &ua, &at, &correlationID); err != nil {
				rows.Close()
				return err
			}
			lastID = id
			if tenant == "" {
				continue
			}
			eventType, attrs, severity, outcome := adminEventShape(action)
			batch = append(batch, Event{
				OccurredAt: at, TenantID: tenant, EventClass: ClassAdmin, EventType: eventType,
				SourceSystem: "admin_audit_log", SourceID: "admin-audit:" + strconv.FormatInt(id, 10),
				CorrelationID: correlationID, Severity: severity, Outcome: outcome,
				ActorKind: ActorAdmin, ActorID: actorID, ActorEmail: actorEmail, IP: ip, UserAgent: ua,
				Attributes: attrs,
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(batch) == 0 {
			return nil
		}
		if err := w.emitter.EmitBatch(ctx, batch); err != nil {
			return err
		}
		if len(batch) < 500 {
			return nil
		}
	}
}

func adminEventShape(action string) (string, map[string]string, Severity, Outcome) {
	lower := strings.ToLower(action)
	outcome := OutcomeSuccess
	if strings.Contains(lower, "fail") || strings.Contains(lower, "denied") || strings.Contains(lower, "blocked") {
		outcome = OutcomeFailure
	}
	attrs := map[string]string{"action": action}
	switch {
	case strings.Contains(lower, "login"):
		attrs["method"] = "password"
		attrs["result"] = string(outcome)
		return "admin.login", attrs, SeverityInfo, outcome
	case strings.Contains(lower, "role"):
		attrs["role"] = action
		if strings.TrimSpace(action) == "" {
			attrs["role"] = "unknown"
		}
		return "admin.role_changed", attrs, SeverityHigh, outcome
	case strings.Contains(lower, "tenant_switch"):
		attrs["access"] = "switch"
		return "admin.tenant_switch", attrs, SeverityInfo, outcome
	case strings.Contains(lower, "export"):
		attrs["exportType"] = action
		return "admin.export", attrs, SeverityMedium, outcome
	default:
		return "admin.action", attrs, SeverityInfo, outcome
	}
}

func (w *Worker) backfillUserAudit(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "public.audit_log") {
		return nil
	}
	var lastID int64
	for {
		rows, err := w.db.Query(ctx, `
			SELECT id, COALESCE(tenant_id::text,''), COALESCE(user_id::text,''), action, created_at
			FROM public.audit_log WHERE id > $1 AND created_at > $2 ORDER BY id LIMIT 500
		`, lastID, since)
		if err != nil {
			return err
		}
		batch := []Event{}
		for rows.Next() {
			var id int64
			var tenant, userID, action string
			var at time.Time
			if err := rows.Scan(&id, &tenant, &userID, &action, &at); err != nil {
				rows.Close()
				return err
			}
			lastID = id
			if tenant == "" {
				continue
			}
			eventType := "admin.user_action"
			attrs := map[string]string{"action": action}
			outcome := OutcomeSuccess
			severity := SeverityInfo
			if strings.HasPrefix(strings.ToLower(action), "auth.") {
				eventType = "auth.login"
				attrs = map[string]string{"method": "password", "result": "success"}
				if strings.Contains(strings.ToLower(action), "fail") {
					attrs["result"] = "failure"
					outcome = OutcomeFailure
				}
				severity = SeverityInfo
			}
			batch = append(batch, Event{
				OccurredAt: at, TenantID: tenant, EventClass: ClassAuth, EventType: eventType,
				SourceSystem: "audit_log", SourceID: "audit:" + strconv.FormatInt(id, 10),
				Severity: severity, Outcome: outcome, ActorKind: ActorUser, ActorID: userID,
				Attributes: attrs,
			})
			if eventType == "admin.user_action" {
				batch[len(batch)-1].EventClass = ClassAdmin
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(batch) == 0 {
			return nil
		}
		if err := w.emitter.EmitBatch(ctx, batch); err != nil {
			return err
		}
		if len(batch) < 500 {
			return nil
		}
	}
}

func (w *Worker) backfillSecurityReports(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "public.security_reports") {
		return nil
	}
	rows, err := w.db.Query(ctx, `
		SELECT id, tenant_id::text, sender_domain::text, reason, status, created_at, reviewed_at, message_id
		FROM public.security_reports WHERE created_at > $1 ORDER BY created_at
	`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch := []Event{}
	for rows.Next() {
		var id, tenant, domain, reason, status, messageID string
		var created time.Time
		var reviewed *time.Time
		if err := rows.Scan(&id, &tenant, &domain, &reason, &status, &created, &reviewed, &messageID); err != nil {
			return err
		}
		batch = append(batch, Event{
			OccurredAt: created, TenantID: tenant, EventClass: ClassSecurity, EventType: "security.report.created",
			SourceSystem: "security_reports", SourceID: "security-report:" + id + ":created",
			Severity: SeverityMedium, Outcome: OutcomeSuccess, ActorKind: ActorSystem,
			Domain: domain, MessageID: messageID,
			Attributes: map[string]string{"reportId": id, "reason": reason},
		})
		if status != "pending" && reviewed != nil {
			batch = append(batch, Event{
				OccurredAt: *reviewed, TenantID: tenant, EventClass: ClassSecurity, EventType: "security.report.reviewed",
				SourceSystem: "security_reports", SourceID: "security-report:" + id + ":reviewed",
				Severity: SeverityMedium, Outcome: OutcomeSuccess, ActorKind: ActorSystem,
				Domain: domain, MessageID: messageID,
				Attributes: map[string]string{"reportId": id, "decision": status},
			})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	return w.emitter.EmitBatch(ctx, batch)
}

func (w *Worker) backfillSecurityBlocks(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "public.security_block_events") {
		return nil
	}
	rows, err := w.db.Query(ctx, `
		SELECT e.id, e.sender_email::text, e.recipient_domain, e.blocked_at, COALESCE(d.tenant_id::text,'')
		FROM public.security_block_events e
		LEFT JOIN public.mail_domains d ON d.domain = e.recipient_domain
		WHERE e.blocked_at > $1 ORDER BY e.id
	`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch := []Event{}
	for rows.Next() {
		var id int64
		var sender, domain, tenant string
		var at time.Time
		if err := rows.Scan(&id, &sender, &domain, &at, &tenant); err != nil {
			return err
		}
		if tenant == "" {
			continue
		}
		batch = append(batch, Event{
			OccurredAt: at, TenantID: tenant, EventClass: ClassSecurity, EventType: "security.block.added",
			SourceSystem: "security_block_events", SourceID: "security-block:" + strconv.FormatInt(id, 10),
			Severity: SeverityHigh, Outcome: OutcomeBlocked, ActorKind: ActorSystem,
			Domain: domain, Attributes: map[string]string{"scope": "address", "sender": sender},
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	return w.emitter.EmitBatch(ctx, batch)
}

func (w *Worker) backfillAI(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "public.ai_usage_events") {
		return nil
	}
	rows, err := w.db.Query(ctx, `
		SELECT id, tenant_id::text, COALESCE(user_id::text,''), user_email::text, domain::text,
		       provider, model, feature, input_tokens, output_tokens, latency_ms, status, COALESCE(error,''), created_at
		FROM public.ai_usage_events WHERE created_at > $1 ORDER BY id
	`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch := []Event{}
	for rows.Next() {
		var id int64
		var tenant, userID, userEmail, domain, provider, model, feature, status, errorText string
		var inputTokens, outputTokens, latency int
		var at time.Time
		if err := rows.Scan(&id, &tenant, &userID, &userEmail, &domain, &provider, &model, &feature,
			&inputTokens, &outputTokens, &latency, &status, &errorText, &at); err != nil {
			return err
		}
		if tenant == "" {
			continue
		}
		outcome := OutcomeSuccess
		severity := SeverityInfo
		eventType := "ai.request"
		if status == "error" {
			outcome = OutcomeFailure
			severity = SeverityMedium
			eventType = "ai.error"
		}
		duration := latency
		attrs := map[string]string{
			"provider": provider, "model": model, "feature": feature,
			"inputTokens": strconv.Itoa(inputTokens), "outputTokens": strconv.Itoa(outputTokens),
		}
		if status == "error" {
			attrs["errorClass"] = truncate(errorText, 120)
			if attrs["errorClass"] == "" {
				attrs["errorClass"] = "provider_error"
			}
		}
		batch = append(batch, Event{
			OccurredAt: at, TenantID: tenant, EventClass: ClassAI, EventType: eventType,
			SourceSystem: "ai_usage_events", SourceID: "ai-usage:" + strconv.FormatInt(id, 10),
			Severity: severity, Outcome: outcome, ActorKind: ActorUser, ActorID: userID, ActorEmail: userEmail,
			Domain: domain, FeatureKey: feature, DurationMS: &duration,
			Attributes: attrs,
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	return w.emitter.EmitBatch(ctx, batch)
}

func (w *Worker) backfillAddons(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "public.addon_events") {
		return nil
	}
	rows, err := w.db.Query(ctx, `
		SELECT id, tenant_id::text, addon_id, event_type, status, error, created_at
		FROM public.addon_events WHERE created_at > $1 ORDER BY created_at
	`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch := []Event{}
	for rows.Next() {
		var id, tenant, addonID, eventType, status, errorText string
		var at time.Time
		if err := rows.Scan(&id, &tenant, &addonID, &eventType, &status, &errorText, &at); err != nil {
			return err
		}
		if tenant == "" {
			continue
		}
		if strings.TrimSpace(eventType) == "" {
			eventType = "unknown"
		}
		eventName := "addon.event"
		attrs := map[string]string{"addonId": addonID, "eventType": eventType}
		severity := SeverityInfo
		outcome := OutcomeSuccess
		if status == "failed" {
			eventName = "addon.failed"
			errorClass := truncate(strings.TrimSpace(errorText), 120)
			if errorClass == "" {
				errorClass = "unknown"
			}
			attrs = map[string]string{"addonId": addonID, "eventType": eventType, "errorClass": errorClass}
			severity = SeverityMedium
			outcome = OutcomeFailure
		}
		batch = append(batch, Event{
			OccurredAt: at, TenantID: tenant, EventClass: ClassAddon, EventType: eventName,
			SourceSystem: "addon_events", SourceID: "addon:" + id, Severity: severity, Outcome: outcome,
			ActorKind: ActorSystem, Attributes: attrs,
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	return w.emitter.EmitBatch(ctx, batch)
}

func (w *Worker) backfillStorage(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "control.storage_samples") {
		return nil
	}
	rows, err := w.db.Query(ctx, `
		SELECT volume_id::text, sampled_at, total_bytes, used_bytes, free_bytes
		FROM control.storage_samples WHERE sampled_at > $1 ORDER BY sampled_at
	`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch := []Event{}
	for rows.Next() {
		var volume string
		var at time.Time
		var total, used, free int64
		if err := rows.Scan(&volume, &at, &total, &used, &free); err != nil {
			return err
		}
		batch = append(batch, Event{
			OccurredAt: at, EventClass: ClassHost, EventType: "host.storage_sample",
			SourceSystem: "control.storage_samples",
			SourceID:     "storage:" + volume + ":" + at.UTC().Format(time.RFC3339Nano),
			Severity:     SeverityInfo, Outcome: OutcomeSuccess, ActorKind: ActorSystem,
			Bytes: &used,
			Attributes: map[string]string{
				"volume": volume, "usedBytes": strconv.FormatInt(used, 10),
				"totalBytes": strconv.FormatInt(total, 10), "freeBytes": strconv.FormatInt(free, 10),
			},
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	return w.emitter.EmitBatch(ctx, batch)
}

func (w *Worker) backfillControlAudit(ctx context.Context, since time.Time) error {
	if !tableExists(ctx, w.db, "control.audit_log") {
		return nil
	}
	rows, err := w.db.Query(ctx, `
		SELECT id, actor_email::text, action, target, created_at
		FROM control.audit_log WHERE created_at > $1 ORDER BY id
	`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch := []Event{}
	for rows.Next() {
		var id int64
		var actorEmail, action, target string
		var at time.Time
		if err := rows.Scan(&id, &actorEmail, &action, &target, &at); err != nil {
			return err
		}
		if strings.TrimSpace(target) == "" {
			target = "unknown"
		}
		eventType := "host.config_change"
		attrs := map[string]string{"area": action, "result": "success"}
		lower := strings.ToLower(action)
		if strings.Contains(lower, "deploy") || strings.Contains(lower, "update") {
			eventType = "host.deploy"
			attrs = map[string]string{"version": target, "result": "success"}
		} else if strings.Contains(lower, "cert") {
			eventType = "host.cert_reload"
			attrs = map[string]string{"host": target, "result": "success"}
		} else if strings.Contains(lower, "restart") {
			eventType = "host.service_restart"
			attrs = map[string]string{"service": target, "result": "success"}
		}
		batch = append(batch, Event{
			OccurredAt: at, EventClass: ClassHost, EventType: eventType,
			SourceSystem: "control.audit_log", SourceID: "control-audit:" + strconv.FormatInt(id, 10),
			Severity: SeverityInfo, Outcome: OutcomeSuccess, ActorKind: ActorAdmin, ActorEmail: actorEmail,
			Attributes: attrs,
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	return w.emitter.EmitBatch(ctx, batch)
}

func tableExists(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, name string) bool {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, name).Scan(&exists); err != nil {
		return false
	}
	return exists
}

func truncate(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}
