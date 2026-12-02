package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	reportWorkerInterval        = 2 * time.Second
	reportMaintenanceInterval   = 15 * time.Minute
	reportScheduleInterval      = 30 * time.Second
	reportStaleRunAge           = 2 * time.Hour
	reportOrphanArtifactAge     = 24 * time.Hour
	reportScheduledMailMaxBytes = 20 << 20
)

// StartAdminWorkers starts the workers owned by the administration plane. The
// system and admin processes both call it; the database claim queries use
// SKIP LOCKED so running both processes never executes a report twice.
func (s *Server) StartAdminWorkers(ctx context.Context) {
	s.reportStateMu.Lock()
	if s.reportWorkersStarted {
		s.reportStateMu.Unlock()
		return
	}
	s.reportWorkersStarted = true
	if s.reportWake == nil {
		s.reportWake = make(chan struct{}, 1)
	}
	s.reportStateMu.Unlock()
	go s.reportQueueWorker(ctx)
	go s.reportMaintenanceWorker(ctx)
	go s.reportScheduleWorker(ctx)
	s.startAnalyticsWorkers(ctx)
}

func (s *Server) reportWakeChannel() chan struct{} {
	s.reportStateMu.Lock()
	defer s.reportStateMu.Unlock()
	if s.reportWake == nil {
		s.reportWake = make(chan struct{}, 1)
	}
	return s.reportWake
}

func (s *Server) wakeReportWorker() {
	channel := s.reportWakeChannel()
	select {
	case channel <- struct{}{}:
	default:
	}
}

func (s *Server) reportQueueWorker(ctx context.Context) {
	for {
		s.processQueuedReportRuns(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.reportWakeChannel():
		case <-time.After(reportWorkerInterval):
		}
	}
}

func (s *Server) processQueuedReportRuns(ctx context.Context) {
	for {
		run, ok, err := s.claimNextReportRun(ctx)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				s.logReportWarning("could not claim a mail report run", "err", err)
			}
			return
		}
		if !ok {
			return
		}
		s.executeReportRun(ctx, run)
	}
}

func (s *Server) claimNextReportRun(ctx context.Context) (mailReportRun, bool, error) {
	row := s.store.DB.QueryRow(ctx, `
		UPDATE public.mail_report_runs
		SET status='running', started_at=now()
		WHERE id = (
			SELECT id FROM public.mail_report_runs
			WHERE status='queued'
			ORDER BY created_at
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING id, tenant_id::text, report_key, filters, format, status, row_count, artifact_path,
		          artifact_bytes, COALESCE(requested_by_email, ''), COALESCE(schedule_id, ''),
		          created_at, started_at, completed_at, expires_at, error
	`)
	run, err := scanMailReportRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return run, false, nil
	}
	if err != nil {
		return run, false, err
	}
	return run, true, nil
}

func (s *Server) executeReportRun(workerCtx context.Context, run mailReportRun) {
	spec, ok := mailReportSpecByKey(run.ReportKey)
	if !ok {
		s.failReportRun(workerCtx, run, "That report is not in the catalog")
		return
	}
	var stored mailReportFilters
	if err := json.Unmarshal(run.Filters, &stored); err != nil {
		s.failReportRun(workerCtx, run, "The stored report filters are invalid")
		return
	}
	filters, err := resolveMailReportFilters(stored, spec, time.Now().UTC())
	if err != nil {
		s.failReportRun(workerCtx, run, err.Error())
		return
	}
	dir := filepath.Join(s.reportArtifactBase(), run.TenantID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		s.failReportRun(workerCtx, run, "Could not create the report artifact directory")
		return
	}
	finalPath := filepath.Join(dir, run.ID+"."+run.Format)
	tempPath := finalPath + ".tmp"
	file, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		s.failReportRun(workerCtx, run, "Could not create the report artifact")
		return
	}
	reportCtx, cancel := context.WithTimeout(workerCtx, reportRunTimeout)
	defer cancel()
	buffered := bufio.NewWriterSize(file, 256<<10)
	sink, err := newReportSink(buffered, run.Format, spec, filters, run.RequestedByEmail)
	if err == nil {
		err = s.streamMailReport(reportCtx, sink, spec, filters, run.TenantID)
	}
	if closeErr := sinkClose(sink); err == nil {
		err = closeErr
	}
	if flushErr := buffered.Flush(); err == nil {
		err = flushErr
	}
	if syncErr := file.Sync(); err == nil {
		err = syncErr
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tempPath)
		s.failReportRun(workerCtx, run, truncate(err.Error(), 900))
		return
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		_ = os.Remove(tempPath)
		s.failReportRun(workerCtx, run, "Could not publish the report artifact")
		return
	}
	_ = os.Chmod(finalPath, 0o600)
	stat, err := os.Stat(finalPath)
	if err != nil {
		s.failReportRun(workerCtx, run, "Could not inspect the report artifact")
		return
	}
	absolutePath, err := filepath.Abs(finalPath)
	if err != nil {
		absolutePath = finalPath
	}
	s.writeReportManifest(finalPath+".meta.json", spec, filters, run, sinkCount(sink))
	if err := s.completeReportRun(workerCtx, run, sinkCount(sink), absolutePath, stat.Size()); err != nil {
		s.logReportWarning("could not complete report run", "err", err, "runId", run.ID)
		return
	}
	if run.ScheduleID != "" {
		run.RowCount = sinkCount(sink)
		run.ArtifactPath = absolutePath
		run.ArtifactBytes = stat.Size()
		s.sendScheduledReportMail(workerCtx, run)
	}
}

func sinkClose(sink *reportSink) error {
	if sink == nil {
		return nil
	}
	return sink.close()
}

func sinkCount(sink *reportSink) int64 {
	if sink == nil {
		return 0
	}
	return sink.count
}

func (s *Server) failReportRun(ctx context.Context, run mailReportRun, message string) {
	message = truncate(strings.TrimSpace(message), 900)
	if _, err := s.store.DB.Exec(ctx, `
		UPDATE public.mail_report_runs
		SET status='failed', completed_at=now(), error=$2, artifact_path='', artifact_bytes=0
		WHERE id=$1
	`, run.ID, message); err != nil {
		s.logReportWarning("could not mark report run failed", "err", err, "runId", run.ID)
	}
	s.logReportWarning("mail report failed", "runId", run.ID, "report", run.ReportKey, "err", message)
}

func (s *Server) completeReportRun(ctx context.Context, run mailReportRun, rows int64, path string, size int64) error {
	_, err := s.store.DB.Exec(ctx, `
		UPDATE public.mail_report_runs
		SET status='completed', row_count=$2, artifact_path=$3, artifact_bytes=$4,
		    completed_at=now(), expires_at=now() + make_interval(days => $5::int), error=''
		WHERE id=$1
	`, run.ID, rows, path, size, s.reportRetentionDays())
	return err
}

func (s *Server) writeReportManifest(path string, spec mailReportSpec, filters mailReportFilters, run mailReportRun, rows int64) {
	manifest := map[string]any{
		"runId":       run.ID,
		"reportKey":   spec.Key,
		"reportName":  spec.Name,
		"filters":     filters,
		"columns":     spec.Columns,
		"format":      run.Format,
		"rowCount":    rows,
		"generatedAt": time.Now().UTC().Format(time.RFC3339),
		"generatedBy": run.RequestedByEmail,
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		s.logReportWarning("could not write report manifest", "err", err, "path", path)
	}
}

func (s *Server) streamMailReport(ctx context.Context, sink *reportSink, spec mailReportSpec, filters mailReportFilters, tenantID string) error {
	switch spec.Key {
	case "auto_forwarded":
		query, args := mailReportAutoForwardedSQL(tenantID, filters)
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	case "inbound_messages":
		query, args := mailReportEventSQL(tenantID, filters, "inbound", nil)
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	case "outbound_messages":
		query, args := mailReportEventSQL(tenantID, filters, "outbound", nil)
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	case "ndr_details":
		query, args := mailReportEventSQL(tenantID, filters, "", []string{"deferred", "bounced", "rejected", "expired"})
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	case "queued_deferred":
		return s.streamQueuedDeferred(ctx, sink, filters, tenantID)
	case "smtp_auth_clients":
		query, args := mailReportSMTPAuthSQL(tenantID, filters)
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	case "domain_authentication":
		query, args := mailReportDomainAuthSQL(tenantID, filters)
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	case "transport_rule_matches":
		query, args := mailReportTransportRuleSQL(tenantID, filters)
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	case "top_senders_recipients":
		query, args := mailReportTopSQL(tenantID, filters)
		_, err := s.streamReportRows(ctx, sink, query, args)
		return err
	default:
		return errors.New("That report has no query implementation")
	}
}

func (s *Server) streamReportRows(ctx context.Context, sink *reportSink, query string, args []any) (int64, error) {
	rows, err := s.store.DB.Query(ctx, query, args...)
	if err != nil {
		return sink.count, err
	}
	defer rows.Close()
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return sink.count, err
		}
		if err := sink.row(values); err != nil {
			return sink.count, err
		}
	}
	return sink.count, rows.Err()
}

func (s *Server) streamQueuedDeferred(ctx context.Context, sink *reportSink, filters mailReportFilters, tenantID string) error {
	query, args := mailReportQueuedEventSQL(tenantID, filters)
	if _, err := s.streamReportRows(ctx, sink, query, args); err != nil {
		return err
	}
	if sink.count >= int64(filters.Limit) {
		return nil
	}
	domains, err := s.reportTenantDomains(ctx, tenantID)
	if err != nil || len(domains) == 0 {
		return nil
	}
	items := s.reportPostfixQueue(ctx)
	observed := time.Now().UTC()
	for _, item := range items {
		for _, recipient := range item.Recipients {
			if sink.count >= int64(filters.Limit) {
				return nil
			}
			status := "queued"
			if strings.TrimSpace(recipient.DelayReason) != "" {
				status = "deferred"
			}
			if !reportQueueItemMatches(item, recipient, status, filters, domains) {
				continue
			}
			values := []any{
				observed, "postfix queue", item.QueueID, item.Sender, recipient.Address, status,
				recipient.DelayReason, item.MessageSize, item.ArrivalTime, addressDomain(item.Sender),
			}
			if err := sink.row(values); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) reportTenantDomains(ctx context.Context, tenantID string) (map[string]bool, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT lower(domain::text) FROM public.mail_domains WHERE tenant_id=$1
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	domains := map[string]bool{}
	for rows.Next() {
		var domain string
		if rows.Scan(&domain) == nil && domain != "" {
			domains[domain] = true
		}
	}
	return domains, rows.Err()
}

func reportQueueItemMatches(item reportPostfixQueueItem, recipient reportPostfixRecipient, status string, filters mailReportFilters, domains map[string]bool) bool {
	senderDomain := addressDomain(item.Sender)
	recipientDomain := addressDomain(recipient.Address)
	if !domains[senderDomain] && !domains[recipientDomain] {
		return false
	}
	arrival := item.ArrivalTime
	if arrival.Before(filters.fromTime) || arrival.After(filters.toTime) {
		return false
	}
	if filters.Sender != "" && !reportSimpleMatch(item.Sender, filters.Sender) {
		return false
	}
	if filters.Recipient != "" && !reportSimpleMatch(recipient.Address, filters.Recipient) {
		return false
	}
	if filters.Domain != "" && !reportSimpleMatch(senderDomain, filters.Domain) && !reportSimpleMatch(recipientDomain, filters.Domain) {
		return false
	}
	if filters.Status != "" {
		matched := false
		for _, value := range reportStatusValues(filters) {
			if value == status {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if filters.Query != "" {
		needle := strings.ToLower(strings.NewReplacer("*", "", "%", "").Replace(filters.Query))
		haystack := strings.ToLower(item.QueueID + " " + item.Sender + " " + recipient.Address + " " + recipient.DelayReason)
		if needle != "" && !strings.Contains(haystack, needle) {
			return false
		}
	}
	return true
}

func reportSimpleMatch(value, filter string) bool {
	needle := strings.ToLower(strings.TrimSpace(filter))
	needle = strings.NewReplacer("*", "", "%", "").Replace(needle)
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(value), needle)
}

func addressDomain(address string) string {
	address = strings.ToLower(strings.TrimSpace(address))
	index := strings.LastIndex(address, "@")
	if index < 0 || index == len(address)-1 {
		return ""
	}
	return address[index+1:]
}

func (s *Server) reportMaintenanceWorker(ctx context.Context) {
	s.maintainReportRuns(ctx)
	ticker := time.NewTicker(reportMaintenanceInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.maintainReportRuns(ctx)
		}
	}
}

func (s *Server) maintainReportRuns(ctx context.Context) {
	s.expireReportArtifacts(ctx)
	s.failStaleReportRuns(ctx)
	s.cleanReportTemporaryFiles()
}

func (s *Server) expireReportArtifacts(ctx context.Context) {
	rows, err := s.store.DB.Query(ctx, `
		WITH expired AS (
			UPDATE public.mail_report_runs
			SET status='expired', error='Artifact expired'
			WHERE status='completed' AND expires_at IS NOT NULL AND expires_at <= now()
			RETURNING id, tenant_id::text, artifact_path
		)
		SELECT id, tenant_id, artifact_path FROM expired
	`)
	if err != nil {
		s.logReportWarning("could not expire report artifacts", "err", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, tenantID, path string
		if rows.Scan(&id, &tenantID, &path) != nil || path == "" {
			continue
		}
		if s.reportArtifactPathAllowed(tenantID, path) {
			_ = os.Remove(path)
			_ = os.Remove(path + ".meta.json")
		}
	}
}

func (s *Server) failStaleReportRuns(ctx context.Context) {
	_, err := s.store.DB.Exec(ctx, `
		UPDATE public.mail_report_runs
		SET status='failed', completed_at=now(), error='Report interrupted before completion', artifact_bytes=0
		WHERE status='running' AND started_at < now() - make_interval(secs => $1)
	`, int(reportStaleRunAge.Seconds()))
	if err != nil {
		s.logReportWarning("could not fail stale report runs", "err", err)
	}
}

func (s *Server) cleanReportTemporaryFiles() {
	base := s.reportArtifactBase()
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-reportOrphanArtifactAge)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(base, entry.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".tmp") {
				continue
			}
			info, err := file.Info()
			if err == nil && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(dir, file.Name()))
			}
		}
	}
}

func (s *Server) reportScheduleWorker(ctx context.Context) {
	s.processDueReportSchedules(ctx)
	ticker := time.NewTicker(reportScheduleInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processDueReportSchedules(ctx)
		}
	}
}

func (s *Server) processDueReportSchedules(ctx context.Context) {
	for index := 0; index < 5; index++ {
		created, err := s.createDueReportScheduleRun(ctx)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				s.logReportWarning("could not run a scheduled report", "err", err)
			}
			return
		}
		if !created {
			return
		}
	}
}

func (s *Server) createDueReportScheduleRun(ctx context.Context) (bool, error) {
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var scheduleID, tenantID, reportKey, format, cadence, createdBy, createdByEmail string
	var filtersJSON []byte
	var recipients []string
	var nextRunAt time.Time
	var lastRunAt *time.Time
	var createdAt, updatedAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT id, tenant_id::text, report_key, filters, format, cadence, recipients,
		       COALESCE(created_by::text, ''),
		       COALESCE((SELECT u.email::text FROM public.users u WHERE u.id=s.created_by), ''),
		       next_run_at, last_run_at, created_at, updated_at
		FROM public.mail_report_schedules s
		WHERE enabled AND next_run_at <= now()
		ORDER BY next_run_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`).Scan(&scheduleID, &tenantID, &reportKey, &filtersJSON, &format, &cadence, &recipients,
		&createdBy, &createdByEmail, &nextRunAt, &lastRunAt, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_ = nextRunAt
	_ = lastRunAt
	_ = createdAt
	_ = updatedAt
	spec, ok := mailReportSpecByKey(reportKey)
	if !ok {
		_, _ = tx.Exec(ctx, `
			UPDATE public.mail_report_schedules SET enabled=false, updated_at=now() WHERE id=$1
		`, scheduleID)
		if err := tx.Commit(ctx); err != nil {
			return false, err
		}
		return true, nil
	}
	var stored mailReportFilters
	if err := json.Unmarshal(filtersJSON, &stored); err != nil {
		stored = mailReportFilters{}
	}
	resolved, err := resolveMailReportFilters(stored, spec, time.Now().UTC())
	if err != nil {
		return false, err
	}
	effectiveJSON, _ := json.Marshal(resolved)
	runID := newID("rpt")
	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.mail_report_runs
			(id, tenant_id, report_key, filters, format, status, requested_by, requested_by_email, schedule_id, created_at)
		VALUES ($1, $2, $3, $4, $5, 'queued', NULLIF($6, '')::uuid, $7, $8, $9)
	`, runID, tenantID, reportKey, effectiveJSON, format, createdBy, createdByEmail, scheduleID, now); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public.mail_report_schedules
		SET last_run_at=now(), next_run_at=$2, updated_at=now()
		WHERE id=$1
	`, scheduleID, nextReportCadence(cadence, now)); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	s.recordAdminAudit(ctx, nil, adminUser{ID: createdBy, TenantID: tenantID, Email: createdByEmail},
		"admin.report_run", runID, "Queued a scheduled "+spec.Name+" report",
		map[string]any{"reportKey": reportKey, "format": format, "scheduleId": scheduleID})
	s.wakeReportWorker()
	return true, nil
}

func (s *Server) sendScheduledReportMail(ctx context.Context, run mailReportRun) {
	if run.ScheduleID == "" || run.ArtifactPath == "" {
		return
	}
	var recipients []string
	var createdBy, reportKey string
	err := s.store.DB.QueryRow(ctx, `
		SELECT s.recipients, COALESCE(s.created_by::text, ''), s.report_key
		FROM public.mail_report_schedules s
		WHERE s.id=$1 AND s.tenant_id=$2 AND s.enabled
	`, run.ScheduleID, run.TenantID).Scan(&recipients, &createdBy, &reportKey)
	if err != nil || len(recipients) == 0 {
		return
	}
	spec, ok := mailReportSpecByKey(reportKey)
	if !ok {
		return
	}
	fromEmail, fromName, productName, err := s.noticeSenderFor(ctx, run.TenantID, createdBy)
	if err != nil {
		s.logReportWarning("scheduled report mail sender unavailable", "err", err, "runId", run.ID)
		return
	}
	attachments := []outboundAttachment{}
	if stat, err := os.Stat(run.ArtifactPath); err == nil && stat.Size() <= reportScheduledMailMaxBytes {
		data, readErr := os.ReadFile(run.ArtifactPath)
		if readErr == nil {
			mimeType := "text/csv"
			if run.Format == "json" {
				mimeType = "application/json"
			}
			attachments = append(attachments, outboundAttachment{
				Name: reportArtifactFilename(run), MIMEType: mimeType, Data: data,
			})
		}
	}
	link := strings.TrimRight(s.cfg.PublicURL, "/") + "/admin/#/reports"
	subject := "Scheduled report: " + spec.Name + " (" + run.CreatedAt.UTC().Format("Jan 2, 2006") + ")"
	textBody := fmt.Sprintf("Your scheduled %s report is ready.\n\nRows: %d\nFormat: %s\nFilters: %s\n\nOpen the report history to download it:\n%s\n",
		spec.Name, run.RowCount, strings.ToUpper(run.Format), strings.TrimSpace(string(run.Filters)), link)
	htmlBody := `<!doctype html><html><body style="margin:0;background:#eef2f7;padding:28px 16px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif">` +
		`<div style="max-width:620px;margin:0 auto;background:#ffffff;border:1px solid #e4e9f1;border-radius:14px;padding:26px">` +
		`<div style="font-size:11px;letter-spacing:.12em;text-transform:uppercase;color:#667085">Scheduled report</div>` +
		`<h1 style="margin:8px 0 0;font-size:21px;line-height:1.3;color:#101828">` + html.EscapeString(spec.Name) + `</h1>` +
		`<p style="margin:14px 0 0;font-size:14px;line-height:1.65;color:#475467">Your scheduled report is ready. ` +
		`It contains <b>` + strconv.FormatInt(run.RowCount, 10) + `</b> rows in ` + strings.ToUpper(run.Format) + ` format.</p>` +
		`<div style="margin:22px 0 0"><a href="` + html.EscapeString(link) + `" style="display:inline-block;background:#2f6fed;color:#ffffff;text-decoration:none;font-size:14px;font-weight:700;padding:11px 20px;border-radius:8px">Open report history</a></div>` +
		`<p style="margin:18px 0 0;font-size:12px;color:#667085">` + html.EscapeString(productName) + ` administration</p>` +
		`</div></body></html>`
	messageID := fmt.Sprintf("<%s@%s>", newID("reportmail"), s.cfg.MailDomain)
	toPeople := make([]any, 0, len(recipients))
	for _, recipient := range recipients {
		toPeople = append(toPeople, map[string]any{"name": "", "email": recipient})
	}
	raw, err := buildMIMEMessage(map[string]any{
		"from":        map[string]any{"name": fromName, "email": fromEmail},
		"to":          toPeople,
		"subject":     subject,
		"bodyText":    textBody,
		"bodyHtml":    htmlBody,
		"trustedHtml": true,
	}, messageID, attachments)
	if err == nil {
		err = s.submitSMTPMessage(fromEmail, recipients, raw)
	}
	if err != nil {
		s.logReportWarning("scheduled report mail failed", "err", err, "runId", run.ID)
		return
	}
	s.recordAdminAudit(ctx, nil, adminUser{ID: createdBy, TenantID: run.TenantID},
		"admin.report_schedule_delivery", run.ID,
		"Emailed a scheduled "+spec.Name+" report to "+strconv.Itoa(len(recipients))+" recipient(s)",
		map[string]any{"reportKey": reportKey, "scheduleId": run.ScheduleID})
}

func (s *Server) logReportWarning(message string, args ...any) {
	if s.logger == nil {
		return
	}
	s.logger.Warn(message, args...)
}
