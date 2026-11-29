package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
	"github.com/CryptRoute/Alt8Mail/backend/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMailReportsIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_REPORTS_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_REPORTS_TEST_DSN to run the mail reports integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA := fmt.Sprintf("00000000-0000-4811-8000-%012d", time.Now().UnixNano()%1000000000000)
	tenantB := fmt.Sprintf("00000000-0000-4812-8000-%012d", (time.Now().UnixNano()+1)%1000000000000)
	tenantEmpty := fmt.Sprintf("00000000-0000-4813-8000-%012d", (time.Now().UnixNano()+2)%1000000000000)
	userA := fmt.Sprintf("00000000-0000-4814-8000-%012d", (time.Now().UnixNano()+3)%1000000000000)
	userB := fmt.Sprintf("00000000-0000-4815-8000-%012d", (time.Now().UnixNano()+4)%1000000000000)
	domainA := "reports-a-" + suffix + ".example.test"
	domainB := "reports-b-" + suffix + ".example.test"
	emailA := "user@" + domainA
	emailB := "user@" + domainB
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec failed: %v", err)
		}
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM public.admin_audit_log WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB, tenantEmpty})
		_, _ = pool.Exec(ctx, `DELETE FROM control.mail_events WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB, tenantEmpty})
		_, _ = pool.Exec(ctx, `DELETE FROM control.outbound_attempts WHERE sender_domain = ANY($1::citext[])`, []string{domainA, domainB})
		_, _ = pool.Exec(ctx, `DELETE FROM public.tenants WHERE id = ANY($1::uuid[])`, []string{tenantA, tenantB, tenantEmpty})
	}()

	for index, tenant := range []string{tenantA, tenantB, tenantEmpty} {
		mustExec(`INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`,
			tenant, "reports-"+suffix+"-"+fmt.Sprint(index), "Reports Test "+fmt.Sprint(index))
	}
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Reports A','owner')`, userA, tenantA, emailA)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Reports B','owner')`, userB, tenantB, emailB)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, dkim_selector, status, dkim_verified, dmarc_verified, dmarc_policy)
		VALUES ($1,$2,true,'a8m','verified',true,true,'reject')`, tenantA, domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, dkim_selector, status, dkim_verified, dmarc_verified, dmarc_policy)
		VALUES ($1,$2,true,'a8m','verified',true,true,'reject')`, tenantB, domainB)
	mustExec(`INSERT INTO public.app_states (user_id, tenant_id, state) VALUES ($1,$2,$3::jsonb)`,
		userA, tenantA, `{"sieve":{"forwarding":{"enabled":true,"target":"archive@external.test"}}}`)

	insertEvent := func(tenant, queueID, messageID, sender, recipient, domain, direction, status, detail string) {
		mustExec(`INSERT INTO control.mail_events
			(tenant_id, event_at, source, queue_id, message_id, sender, recipient, domain, direction, status, size_bytes, detail, subject)
			VALUES ($1, now(), 'test', $2, $3, $4, $5, $6, $7, $8, 512, $9, 'Reports fixture')`,
			tenant, queueID, messageID, sender, recipient, domain, direction, status, detail)
	}
	aSentQueue := "A" + suffix
	aDeferredQueue := "B" + suffix
	bSentQueue := "C" + suffix
	insertEvent(tenantA, aSentQueue, "<a-sent@example.test>", "sender-a@external.test", emailA, domainA, "inbound", "sent", "")
	insertEvent(tenantA, aDeferredQueue, "<a-deferred@example.test>", "sender-a@external.test", emailA, domainA, "inbound", "deferred", "connect to mx failed")
	insertEvent(tenantB, bSentQueue, "<b-sent@example.test>", "sender-b@external.test", emailB, domainB, "inbound", "sent", "")

	mustExec(`INSERT INTO control.outbound_attempts
		(attempted_at, queue_id, sender, sender_domain, recipient, size_bytes, sasl_user, client_address, action, reason)
		VALUES (now(), $1, $2, $3, 'to@external.test', 500, 'smtp-user-a', '203.0.113.10', 'permit', '')`,
		"SMTPA"+suffix, emailA, domainA)
	mustExec(`INSERT INTO control.outbound_attempts
		(attempted_at, queue_id, sender, sender_domain, recipient, size_bytes, sasl_user, client_address, action, reason)
		VALUES (now(), $1, $2, $3, 'to@external.test', 500, 'smtp-user-b', '203.0.113.11', 'reject', 'blocked')`,
		"SMTPB"+suffix, emailB, domainB)

	reportID := "dmarc-" + suffix
	mustExec(`INSERT INTO public.dmarc_reports
		(id, tenant_id, domain, report_id, org_name, range_begin, range_end, policy, records_count, messages_count, pass_count, fail_count)
		VALUES ($1,$2,$3,$4,'reporter.example',now()-interval '1 day',now(),'reject',2,10,9,1)`,
		reportID, tenantA, domainA, "rid-"+suffix)
	mustExec(`INSERT INTO public.dmarc_records
		(report_id, source_ip, count, disposition, dkim_result, spf_result, header_from, aligned_dkim, aligned_spf)
		VALUES ($1,'203.0.113.20',9,'none','pass','pass',$2,'pass','pass')`, reportID, domainA)
	mustExec(`INSERT INTO public.dmarc_records
		(report_id, source_ip, count, disposition, dkim_result, spf_result, header_from, aligned_dkim, aligned_spf)
		VALUES ($1,'203.0.113.21',1,'quarantine','fail','fail',$2,'fail','fail')`, reportID, domainA)

	server := &Server{
		store:  &store.Store{DB: pool},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		cfg:    config.Config{ReportDir: t.TempDir(), ReportRetentionDays: 30, PublicURL: "https://reports.example.test", MailDomain: "reports.example.test"},
	}
	runReport := func(tenant, email, key string, input mailReportFilters) (mailReportRun, []byte) {
		t.Helper()
		spec, ok := mailReportSpecByKey(key)
		if !ok {
			t.Fatalf("missing report %q", key)
		}
		filters, err := normalizeMailReportFilters(input, spec)
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := resolveMailReportFilters(filters, spec, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(resolved)
		run := mailReportRun{
			ID: newID("rpt"), TenantID: tenant, ReportKey: key, Filters: encoded,
			Format: "csv", Status: "queued", RequestedByEmail: email,
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO public.mail_report_runs (id, tenant_id, report_key, filters, format, status, requested_by_email, started_at)
			VALUES ($1,$2,$3,$4,'csv','running',$5,now())
		`, run.ID, tenant, key, encoded, email); err != nil {
			t.Fatal(err)
		}
		server.executeReportRun(ctx, run)
		loaded, err := server.loadMailReportRun(ctx, tenant, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.Status != "completed" {
			t.Fatalf("%s failed: %s", key, loaded.Error)
		}
		data, err := os.ReadFile(loaded.ArtifactPath)
		if err != nil {
			t.Fatal(err)
		}
		return loaded, data
	}

	// Every first-wave report must produce a valid header-only CSV when the
	// tenant has no source rows.
	for _, spec := range mailReportSpecs {
		run, data := runReport(tenantEmpty, "", spec.Key, mailReportFilters{})
		if run.RowCount != 0 {
			t.Fatalf("%s returned %d rows for an empty tenant", spec.Key, run.RowCount)
		}
		records, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
		if err != nil {
			t.Fatalf("%s header-only CSV is invalid: %v", spec.Key, err)
		}
		if len(records) != 1 || len(records[0]) != len(spec.Columns) {
			t.Fatalf("%s header-only CSV = %#v", spec.Key, records)
		}
	}

	aRun, aData := runReport(tenantA, "admin@example.test", "inbound_messages", mailReportFilters{})
	if aRun.RowCount != 2 {
		t.Fatalf("tenant A inbound rows = %d, want 2", aRun.RowCount)
	}
	aText := string(aData)
	if !strings.Contains(aText, domainA) || strings.Contains(aText, domainB) {
		t.Fatalf("tenant A report leaked or missed rows: %s", aText)
	}
	bRun, bData := runReport(tenantB, "admin@example.test", "inbound_messages", mailReportFilters{})
	if bRun.RowCount != 1 || strings.Contains(string(bData), domainA) {
		t.Fatalf("tenant B isolation failed: rows=%d data=%s", bRun.RowCount, bData)
	}

	filtered, filteredData := runReport(tenantA, "admin@example.test", "inbound_messages", mailReportFilters{Sender: "sender-a@external.test", Status: "sent"})
	if filtered.RowCount != 1 || !strings.Contains(string(filteredData), aSentQueue) || strings.Contains(string(filteredData), aDeferredQueue) {
		t.Fatalf("filters were not applied: rows=%d data=%s", filtered.RowCount, filteredData)
	}
	var storedFilters mailReportFilters
	if err := json.Unmarshal(filtered.Filters, &storedFilters); err != nil || storedFilters.Sender != "sender-a@external.test" || storedFilters.From == "" {
		t.Fatalf("run metadata did not record filters: %#v err=%v", storedFilters, err)
	}

	forwarded, forwardedData := runReport(tenantA, "admin@example.test", "auto_forwarded", mailReportFilters{Status: "sent"})
	if forwarded.RowCount != 1 || !strings.Contains(string(forwardedData), "archive@external.test") {
		t.Fatalf("auto-forward report = %d %s", forwarded.RowCount, forwardedData)
	}
	ndr, _ := runReport(tenantA, "admin@example.test", "ndr_details", mailReportFilters{})
	if ndr.RowCount != 1 {
		t.Fatalf("NDR rows = %d, want 1", ndr.RowCount)
	}
	queued, _ := runReport(tenantA, "admin@example.test", "queued_deferred", mailReportFilters{})
	if queued.RowCount < 1 {
		t.Fatalf("queued/deferred rows = %d", queued.RowCount)
	}
	smtpRun, _ := runReport(tenantA, "admin@example.test", "smtp_auth_clients", mailReportFilters{})
	if smtpRun.RowCount != 1 || strings.Contains(string(mustRead(t, smtpRun.ArtifactPath)), "smtp-user-b") {
		t.Fatalf("SMTP AUTH isolation failed: rows=%d", smtpRun.RowCount)
	}
	authRun, authData := runReport(tenantA, "admin@example.test", "domain_authentication", mailReportFilters{})
	if authRun.RowCount != 1 || !strings.Contains(string(authData), domainA) || !strings.Contains(string(authData), "203.0.113.21") {
		t.Fatalf("domain authentication report = %d %s", authRun.RowCount, authData)
	}
	topRun, topData := runReport(tenantA, "admin@example.test", "top_senders_recipients", mailReportFilters{})
	if topRun.RowCount < 2 || strings.Contains(string(topData), domainB) {
		t.Fatalf("top sender/recipient report = %d %s", topRun.RowCount, topData)
	}

	// Artifact download is tenant-scoped, requires a completed run, and writes
	// an audit event.
	session := &adminSessionRecord{
		ActiveTenantID: tenantA,
		User:           adminUser{ID: userA, TenantID: tenantA, Email: "admin@example.test", Role: "owner"},
		Permissions:    map[string]bool{"reports.read": true, "reports.run": true},
	}
	download := func(tenant string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/reports/runs/"+aRun.ID+"/download", nil)
		request.SetPathValue("id", aRun.ID)
		session.ActiveTenantID = tenant
		request = request.WithContext(context.WithValue(request.Context(), adminSessionContextKey{}, session))
		recorder := httptest.NewRecorder()
		server.adminDownloadReportRun(recorder, request)
		return recorder
	}
	recorder := download(tenantA)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "Sender") {
		t.Fatalf("download = %d %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Header().Get("Content-Disposition"), ".csv") {
		t.Fatalf("download content disposition = %q", recorder.Header().Get("Content-Disposition"))
	}
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.admin_audit_log WHERE action='admin.report_download' AND target=$1`, aRun.ID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("download audit count = %d err=%v", auditCount, err)
	}
	if cross := download(tenantB); cross.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant download = %d", cross.Code)
	}
	if _, err := pool.Exec(ctx, `UPDATE public.mail_report_runs SET expires_at=now()-interval '1 hour' WHERE id=$1`, aRun.ID); err != nil {
		t.Fatal(err)
	}
	if expired := download(tenantA); expired.Code != http.StatusGone {
		t.Fatalf("expired download = %d", expired.Code)
	}

	// The maintenance worker must mark expired runs and remove their files.
	cleanupRun, _ := runReport(tenantA, "admin@example.test", "top_senders_recipients", mailReportFilters{})
	if _, err := pool.Exec(ctx, `UPDATE public.mail_report_runs SET expires_at=now()-interval '1 hour' WHERE id=$1`, cleanupRun.ID); err != nil {
		t.Fatal(err)
	}
	server.maintainReportRuns(ctx)
	var cleanupStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM public.mail_report_runs WHERE id=$1`, cleanupRun.ID).Scan(&cleanupStatus); err != nil {
		t.Fatal(err)
	}
	if cleanupStatus != "expired" {
		t.Fatalf("cleanup status = %q", cleanupStatus)
	}
	if _, err := os.Stat(cleanupRun.ArtifactPath); !os.IsNotExist(err) {
		t.Fatalf("expired artifact still exists: %v", err)
	}

	// The queue worker must claim a queued run, write the artifact and mark it
	// completed without a request goroutine.
	workerSpec, _ := mailReportSpecByKey("inbound_messages")
	workerFilters, _ := normalizeMailReportFilters(mailReportFilters{}, workerSpec)
	workerFilters, _ = resolveMailReportFilters(workerFilters, workerSpec, time.Now().UTC())
	workerFiltersJSON, _ := json.Marshal(workerFilters)
	workerRunID := newID("rpt")
	if _, err := pool.Exec(ctx, `
		INSERT INTO public.mail_report_runs (id, tenant_id, report_key, filters, format, status, requested_by_email)
		VALUES ($1,$2,'inbound_messages',$3,'csv','queued','admin@example.test')
	`, workerRunID, tenantEmpty, workerFiltersJSON); err != nil {
		t.Fatal(err)
	}
	server.processQueuedReportRuns(ctx)
	workerRun, err := server.loadMailReportRun(ctx, tenantEmpty, workerRunID)
	if err != nil || workerRun.Status != "completed" {
		t.Fatalf("queue worker run = %#v err=%v", workerRun, err)
	}

	// A due schedule creates a run and advances its next run time.
	scheduleID := newID("rpts")
	if _, err := pool.Exec(ctx, `
		INSERT INTO public.mail_report_schedules
			(id, tenant_id, report_key, filters, format, cadence, recipients, enabled, next_run_at, created_by)
		VALUES ($1,$2,'inbound_messages','{"limit":100}'::jsonb,'csv','daily','{}',true,now()-interval '1 minute',$3)
	`, scheduleID, tenantA, userA); err != nil {
		t.Fatal(err)
	}
	server.processDueReportSchedules(ctx)
	server.processQueuedReportRuns(ctx)
	var scheduledRunID, scheduledStatus string
	if err := pool.QueryRow(ctx, `
		SELECT id, status FROM public.mail_report_runs WHERE schedule_id=$1 ORDER BY created_at DESC LIMIT 1
	`, scheduleID).Scan(&scheduledRunID, &scheduledStatus); err != nil {
		t.Fatal(err)
	}
	if scheduledStatus != "completed" {
		t.Fatalf("scheduled run status = %q", scheduledStatus)
	}
	var nextRun time.Time
	if err := pool.QueryRow(ctx, `SELECT next_run_at FROM public.mail_report_schedules WHERE id=$1`, scheduleID).Scan(&nextRun); err != nil {
		t.Fatal(err)
	}
	if !nextRun.After(time.Now()) {
		t.Fatalf("schedule next run was not advanced: %v", nextRun)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
