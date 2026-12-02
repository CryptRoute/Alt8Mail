package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
	"github.com/jackc/pgx/v5"
)

type lensDigestSchedule struct {
	ID         string
	TenantID   string
	Name       string
	Cadence    string
	Format     string
	Sections   []string
	Recipients []string
	Signed     bool
	CreatedBy  string
}

func (s *Server) analyticsReportWorker(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		s.processLensDigests(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) processLensDigests(ctx context.Context) {
	if !s.entitled(FeatureAnalytics) || !s.entitled(FeatureAnalyticsWarehouse) {
		s.pauseLensDigests(ctx)
		return
	}
	for {
		schedule, ok, err := s.claimLensDigest(ctx)
		if err != nil || !ok {
			return
		}
		s.sendLensDigest(ctx, schedule)
	}
}

// pauseLensDigests marks due schedules paused when the warehouse key lapses.
// It runs at most once per tenant per pause because last_status gates the
// update, so a lapsed license cannot produce a delivery loop or a meter storm.
func (s *Server) pauseLensDigests(ctx context.Context) {
	rows, err := s.store.DB.Query(ctx, `
		UPDATE public.analytics_report_schedules
		SET last_status='paused_plan', next_run_at=now()+interval '1 day', updated_at=now()
		WHERE enabled AND next_run_at <= now() AND last_status IS DISTINCT FROM 'paused_plan'
		RETURNING tenant_id::text
	`)
	if err != nil {
		return
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var tenantID string
		if rows.Scan(&tenantID) != nil || tenantID == "" || seen[tenantID] {
			continue
		}
		seen[tenantID] = true
		s.emitAnalytics(ctx, analytics.Event{
			OccurredAt: time.Now().UTC(), TenantID: tenantID, EventClass: analytics.ClassReport,
			EventType: "plan.limit_hit", SourceSystem: "analytics_report_worker",
			SourceID: "lens-pause:" + tenantID + ":" + time.Now().UTC().Format("20060102"),
			Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeBlocked, ActorKind: analytics.ActorSystem,
			FeatureKey: FeatureAnalyticsWarehouse, Attributes: map[string]string{
				"feature": FeatureAnalyticsWarehouse, "endpoint": "report_worker", "reason": "paused_plan",
			},
		})
	}
}

func (s *Server) claimLensDigest(ctx context.Context) (lensDigestSchedule, bool, error) {
	var item lensDigestSchedule
	err := s.store.DB.QueryRow(ctx, `
		UPDATE public.analytics_report_schedules
		SET last_run_at=now(), last_status='sending',
		    next_run_at = CASE cadence
		      WHEN 'daily' THEN now()+interval '1 day'
		      WHEN 'monthly' THEN now()+interval '1 month'
		      ELSE now()+interval '7 days' END,
		    updated_at=now()
		WHERE id = (
			SELECT id FROM public.analytics_report_schedules
			WHERE enabled AND next_run_at <= now()
			ORDER BY next_run_at FOR UPDATE SKIP LOCKED LIMIT 1
		)
		RETURNING id, tenant_id::text, name, cadence, format, sections, recipients, signed,
		          COALESCE(created_by::text,'')
	`).Scan(&item.ID, &item.TenantID, &item.Name, &item.Cadence, &item.Format, &item.Sections,
		&item.Recipients, &item.Signed, &item.CreatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, false, nil
	}
	if err != nil {
		return item, false, err
	}
	return item, true, nil
}

func (s *Server) sendLensDigest(ctx context.Context, schedule lensDigestSchedule) {
	content, rows, err := s.buildLensDigestContent(ctx, schedule)
	if err != nil {
		s.finishLensDigest(ctx, schedule, "failed", "", "", "", err.Error())
		return
	}
	sum := sha256.Sum256(content)
	keyID, signature := "", ""
	if schedule.Signed {
		var signErr error
		keyID, signature, signErr = s.signLensEvidence(ctx, content)
		if signErr != nil {
			s.finishLensDigest(ctx, schedule, "failed", "", "", "", "Could not sign the digest")
			return
		}
	}
	fromEmail, fromName, productName, err := s.noticeSenderFor(ctx, schedule.TenantID, schedule.CreatedBy)
	if err != nil {
		s.finishLensDigest(ctx, schedule, "failed", "", "", keyID, err.Error())
		return
	}
	mimeType := "text/csv"
	if schedule.Format == "json" {
		mimeType = "application/json"
	}
	attachments := []outboundAttachment{{Name: "alt8mail-lens-digest." + schedule.Format, MIMEType: mimeType, Data: content}}
	toPeople := make([]any, 0, len(schedule.Recipients))
	for _, recipient := range schedule.Recipients {
		toPeople = append(toPeople, map[string]any{"name": "", "email": recipient})
	}
	subject := "Alt8Mail Lens digest: " + schedule.Name + " (" + time.Now().UTC().Format("Jan 2, 2006") + ")"
	signatureLine := "Signature: not requested"
	htmlSigned := "Your analytics digest is attached."
	if schedule.Signed {
		signatureLine = "Signature key: " + keyID
		htmlSigned = "Your signed analytics digest is attached."
	}
	textBody := fmt.Sprintf("Your Alt8Mail Lens digest is attached.\n\nSchedule: %s\nRows: %d\nSHA-256: %s\n%s\n",
		schedule.Name, rows, hex.EncodeToString(sum[:]), signatureLine)
	htmlBody := `<!doctype html><html><body style="margin:0;background:#eef2f7;padding:28px 16px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif">` +
		`<div style="max-width:620px;margin:0 auto;background:#fff;border:1px solid #e4e9f1;border-radius:14px;padding:26px">` +
		`<div style="font-size:11px;letter-spacing:.12em;text-transform:uppercase;color:#667085">Alt8Mail Lens</div>` +
		`<h1 style="margin:8px 0 0;font-size:21px;color:#101828">` + html.EscapeString(schedule.Name) + `</h1>` +
		`<p style="margin:14px 0 0;font-size:14px;line-height:1.65;color:#475467">` + htmlSigned + ` ` +
		`It contains <b>` + strconv.FormatInt(rows, 10) + `</b> rows in ` + strings.ToUpper(schedule.Format) + ` format.</p>` +
		`<p style="margin:18px 0 0;font-size:12px;color:#667085">` + html.EscapeString(productName) + ` administration</p>` +
		`</div></body></html>`
	messageID := fmt.Sprintf("<%s@%s>", newID("lensdigest"), s.cfg.MailDomain)
	raw, err := buildMIMEMessage(map[string]any{
		"from": map[string]any{"name": fromName, "email": fromEmail},
		"to":   toPeople, "subject": subject, "bodyText": textBody, "bodyHtml": htmlBody,
		"trustedHtml": true,
	}, messageID, attachments)
	if err == nil {
		err = s.submitSMTPMessage(fromEmail, schedule.Recipients, raw)
	}
	if err != nil {
		s.finishLensDigest(ctx, schedule, "failed", "", "", keyID, err.Error())
		return
	}
	s.finishLensDigest(ctx, schedule, "sent", hex.EncodeToString(sum[:]), signature, keyID, "")
	s.emitAnalytics(ctx, analytics.Event{
		OccurredAt: time.Now().UTC(), TenantID: schedule.TenantID, EventClass: analytics.ClassReport,
		EventType: "report.delivered", SourceSystem: "analytics_report_worker",
		SourceID: "lens-report:" + schedule.ID + ":" + time.Now().UTC().Format("20060102150405"),
		Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeSuccess, ActorKind: analytics.ActorSystem,
		Attributes: map[string]string{"scheduleId": schedule.ID, "format": schedule.Format,
			"recipientCount": strconv.Itoa(len(schedule.Recipients)), "signed": strconv.FormatBool(schedule.Signed)},
	})
}

func (s *Server) finishLensDigest(ctx context.Context, schedule lensDigestSchedule, status, sha, signature, keyID, errText string) {
	_, _ = s.store.DB.Exec(ctx, `
		INSERT INTO public.analytics_report_runs
		  (id, schedule_id, tenant_id, status, content_sha256, signature, key_id, error, sent_at)
		VALUES ($1,$2,$3::uuid,$4,$5,$6,$7,$8,CASE WHEN $4='sent' THEN now() END)
	`, newID("lensrun"), schedule.ID, schedule.TenantID, status, sha, signature, keyID, truncate(errText, 500))
	_, _ = s.store.DB.Exec(ctx, `UPDATE public.analytics_report_schedules SET last_status=$2, updated_at=now() WHERE id=$1`, schedule.ID, status)
	if status == "failed" {
		s.emitAnalytics(ctx, analytics.Event{
			OccurredAt: time.Now().UTC(), TenantID: schedule.TenantID, EventClass: analytics.ClassReport,
			EventType: "report.failed", SourceSystem: "analytics_report_worker",
			SourceID: "lens-report-failed:" + schedule.ID + ":" + time.Now().UTC().Format("20060102150405"),
			Severity: analytics.SeverityHigh, Outcome: analytics.OutcomeFailure, ActorKind: analytics.ActorSystem,
			Attributes: map[string]string{"scheduleId": schedule.ID, "errorClass": "delivery"},
		})
	}
}

func (s *Server) buildLensDigestContent(ctx context.Context, schedule lensDigestSchedule) ([]byte, int64, error) {
	req := lensRequest{From: time.Now().UTC().AddDate(0, 0, -30), To: time.Now().UTC(), Window: "30d", GroupBy: "domain"}
	counts := s.lensEventCounts(ctx, schedule.TenantID, req.From, req.To)
	payload := map[string]any{"schedule": schedule.Name, "window": req.JSON(), "sections": schedule.Sections, "counts": counts}
	if containsLensSection(schedule.Sections, "cost") {
		fake := &http.Request{}
		fake = fake.WithContext(ctx)
		payload["cost"] = s.buildLensCost(fake, schedule.TenantID, req)
	}
	if containsLensSection(schedule.Sections, "compliance") {
		fake := &http.Request{}
		fake = fake.WithContext(ctx)
		payload["compliance"] = s.buildLensCompliance(fake, schedule.TenantID, req)
	}
	if schedule.Format == "json" {
		content, err := json.MarshalIndent(payload, "", "  ")
		return content, 1, err
	}
	var buffer strings.Builder
	writer := csv.NewWriter(&buffer)
	_ = writer.Write([]string{"section", "key", "value"})
	rows := int64(0)
	for eventType, count := range counts {
		_ = writer.Write([]string{"events", eventType, strconv.FormatInt(count, 10)})
		rows++
	}
	writer.Flush()
	return []byte(buffer.String()), rows, writer.Error()
}

func containsLensSection(sections []string, value string) bool {
	for _, section := range sections {
		if strings.EqualFold(section, value) {
			return true
		}
	}
	return false
}
