package migration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const migrationSchedulerLockKey = "a8m-migration-scheduler"

// RunScheduler starts due batches, enforces scheduled end times, endpoint
// concurrency and delivers batch reports. One process holds the advisory lock
// at a time, so multiple core servers do not start the same batch twice.
func (m Module) RunScheduler(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	m.schedulerTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.schedulerTick(ctx)
		}
	}
}

func (m Module) schedulerTick(ctx context.Context) {
	conn, err := m.host.DB().Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, migrationSchedulerLockKey).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, migrationSchedulerLockKey)
	}()
	m.cancelExpiredBatches(ctx)
	m.startDueBatches(ctx)
	m.deliverBatchReports(ctx)
}

func (m Module) cancelExpiredBatches(ctx context.Context) {
	rows, err := m.host.DB().Query(ctx, `
		SELECT id, COALESCE(batch_name,''), COALESCE(host,'')
		FROM mail_import_jobs
		WHERE end_mode='after_time' AND scheduled_end_at IS NOT NULL AND scheduled_end_at <= now()
		  AND status IN ('validating','awaiting_mapping','scheduled','queued','running','awaiting_completion','paused')
		LIMIT 100
	`)
	if err != nil {
		return
	}
	type expired struct{ id, name, host string }
	items := []expired{}
	for rows.Next() {
		var item expired
		if rows.Scan(&item.id, &item.name, &item.host) == nil {
			items = append(items, item)
		}
	}
	rows.Close()
	for _, item := range items {
		tag, err := m.host.DB().Exec(ctx, `
			UPDATE mail_import_jobs
			SET status='cancelled', completed_by='Scheduler', completed_at=now(),
			    last_error='Scheduled end time reached', updated_at=now()
			WHERE id=$1 AND status IN ('validating','awaiting_mapping','scheduled','queued','running','awaiting_completion','paused')
		`, item.id)
		if err == nil && tag.RowsAffected() > 0 {
			m.mailImportEvent(ctx, item.id, "", "warn", "schedule", "Scheduled end time reached", item.name)
		}
	}
}

type dueBatch struct {
	ID             string
	EndpointID     string
	ScheduleMode   string
	ScheduledStart *time.Time
	ScheduledEnd   *time.Time
	Pending        int
	Ready          int
}

func (m Module) startDueBatches(ctx context.Context) {
	rows, err := m.host.DB().Query(ctx, `
		SELECT j.id, COALESCE(j.endpoint_id,''), j.schedule_mode, j.scheduled_start_at, j.scheduled_end_at,
		       (SELECT count(*) FROM mail_import_items i
		        WHERE i.job_id=j.id AND i.status IN ('pending','validating')) AS pending,
		       (SELECT count(*) FROM mail_import_items i
		        WHERE i.job_id=j.id AND i.status IN ('ready','queued') AND i.target_email <> '') AS ready
		FROM mail_import_jobs j
		WHERE j.status IN ('awaiting_mapping','scheduled','queued')
		  AND j.schedule_mode IN ('auto','after_time')
		ORDER BY COALESCE(j.scheduled_start_at, j.created_at), j.created_at
		LIMIT 200
	`)
	if err != nil {
		return
	}
	batches := []dueBatch{}
	for rows.Next() {
		var batch dueBatch
		if rows.Scan(&batch.ID, &batch.EndpointID, &batch.ScheduleMode, &batch.ScheduledStart,
			&batch.ScheduledEnd, &batch.Pending, &batch.Ready) == nil {
			batches = append(batches, batch)
		}
	}
	rows.Close()
	for _, batch := range batches {
		if batch.Pending > 0 || batch.Ready == 0 {
			continue
		}
		if batch.ScheduledEnd != nil && !batch.ScheduledEnd.After(time.Now()) {
			continue
		}
		if batch.ScheduleMode == "after_time" && batch.ScheduledStart != nil && batch.ScheduledStart.After(time.Now()) {
			_, _ = m.host.DB().Exec(ctx, `
				UPDATE mail_import_jobs SET status='scheduled', updated_at=now()
				WHERE id=$1 AND status='awaiting_mapping'
			`, batch.ID)
			continue
		}
		if !m.migrationEndpointHasCapacity(ctx, batch.EndpointID, batch.ID) {
			continue
		}
		tag, err := m.host.DB().Exec(ctx, `
			UPDATE mail_import_jobs
			SET status='queued', started_by=CASE WHEN started_by='' THEN 'Scheduler' ELSE started_by END,
			    started_at=COALESCE(started_at,now()), updated_at=now()
			WHERE id=$1 AND status IN ('awaiting_mapping','scheduled','queued')
		`, batch.ID)
		if err != nil || tag.RowsAffected() == 0 {
			continue
		}
		m.mailImportEvent(ctx, batch.ID, "", "info", "schedule", "Scheduled batch started", "")
		m.startMailImportJob(batch.ID)
	}
}

func (m Module) migrationEndpointHasCapacity(ctx context.Context, endpointID, batchID string) bool {
	if strings.TrimSpace(endpointID) == "" {
		return true
	}
	var maxConcurrent, maxIncremental int
	if err := m.host.DB().QueryRow(ctx, `
		SELECT max_concurrent, max_incremental FROM migration_endpoints WHERE id=$1
	`, endpointID).Scan(&maxConcurrent, &maxIncremental); err != nil {
		return false
	}
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	var active, incrementalActive int
	_ = m.host.DB().QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status IN ('queued','running')),
		       count(*) FILTER (WHERE status IN ('queued','running')
		                        AND COALESCE((configuration->>'incremental')::boolean, false))
		FROM mail_import_jobs
		WHERE endpoint_id=$1 AND id<>$2
		  AND status IN ('queued','running')
	`, endpointID, batchID).Scan(&active, &incrementalActive)
	var currentIncremental bool
	_ = m.host.DB().QueryRow(ctx, `
		SELECT COALESCE((configuration->>'incremental')::boolean, false)
		FROM mail_import_jobs WHERE id=$1
	`, batchID).Scan(&currentIncremental)
	if active >= maxConcurrent {
		return false
	}
	if currentIncremental && maxIncremental > 0 && incrementalActive >= maxIncremental {
		return false
	}
	return true
}

func (m Module) deliverBatchReports(ctx context.Context) {
	rows, err := m.host.DB().Query(ctx, `
		SELECT id, tenant_id::text, COALESCE(batch_name,''), COALESCE(last_error,''),
		       COALESCE(created_by_user::text,''), COALESCE(array_to_json(report_recipients)::text,'[]'), status
		FROM mail_import_jobs
		WHERE status IN ('completed','failed','cancelled')
		  AND cardinality(report_recipients) > 0
		  AND last_report_sent_at IS NULL
		  AND report_attempts < 3
		  AND (last_report_attempt_at IS NULL OR last_report_attempt_at < now()-interval '10 minutes')
		ORDER BY completed_at NULLS LAST, created_at
		LIMIT 10
	`)
	if err != nil {
		return
	}
	type reportJob struct {
		ID, TenantID, Name, LastError, PreferredUser string
		Recipients                                   []string
		Status                                       string
	}
	jobs := []reportJob{}
	for rows.Next() {
		var job reportJob
		var recipientsJSON string
		if rows.Scan(&job.ID, &job.TenantID, &job.Name, &job.LastError, &job.PreferredUser, &recipientsJSON, &job.Status) == nil {
			_ = json.Unmarshal([]byte(recipientsJSON), &job.Recipients)
			jobs = append(jobs, job)
		}
	}
	rows.Close()
	for _, job := range jobs {
		m.deliverBatchReport(ctx, job.ID, job.TenantID, job.Name, job.LastError, job.PreferredUser, job.Recipients, job.Status)
	}
}

func (m Module) deliverBatchReport(ctx context.Context, jobID, tenantID, name, lastError, preferredUser string, recipients []string, status string) {
	fidelity, err := m.buildMigrationFidelity(ctx, tenantID, jobID)
	sent := 0
	errorText := ""
	if err != nil {
		errorText = truncate(err.Error(), 500)
	} else {
		raw, _ := json.Marshal(fidelity)
		reportID := newID("migreport")
		_, err = m.host.DB().Exec(ctx, `
			INSERT INTO migration_reports (id, tenant_id, job_id, source_counts, target_counts, fidelity, created_by)
			VALUES ($1,$2,$3,'{}'::jsonb,$4::jsonb,$5::jsonb,NULL)
		`, reportID, tenantID, jobID,
			json.RawMessage(fmt.Sprintf(`{"totals":%s}`, mustJSON(fidelity["totals"]))), raw)
		if err != nil {
			errorText = truncate(err.Error(), 500)
		} else {
			subject := "Mailbox migration report: " + name
			body := migrationReportBody(name, status, lastError, fidelity)
			for _, recipient := range recipients {
				if strings.TrimSpace(recipient) == "" {
					continue
				}
				if sendErr := m.host.SendMigrationReport(ctx, tenantID, preferredUser, recipient, subject, body); sendErr != nil {
					errorText = truncate(sendErr.Error(), 500)
				} else {
					sent++
				}
			}
		}
	}
	if sent > 0 {
		_, _ = m.host.DB().Exec(ctx, `
			UPDATE mail_import_jobs
			SET last_report_sent_at=now(), last_report_attempt_at=now(), last_report_error=$2, updated_at=now()
			WHERE id=$1
		`, jobID, errorText)
		m.mailImportEvent(ctx, jobID, "", "info", "report", "Migration report emailed", fmt.Sprintf("%d recipient(s)", sent))
		return
	}
	_, _ = m.host.DB().Exec(ctx, `
		UPDATE mail_import_jobs
		SET last_report_attempt_at=now(), report_attempts=report_attempts+1, last_report_error=$2, updated_at=now()
		WHERE id=$1
	`, jobID, errorText)
	if errorText != "" {
		m.mailImportEvent(ctx, jobID, "", "warn", "report", "Migration report delivery failed", errorText)
	}
}

func migrationReportBody(name, status, lastError string, fidelity map[string]any) string {
	totals, _ := fidelity["totals"].(map[string]any)
	var builder strings.Builder
	fmt.Fprintf(&builder, "Migration batch: %s\n", name)
	fmt.Fprintf(&builder, "Status: %s\n", status)
	fmt.Fprintf(&builder, "Messages imported: %v\n", totals["importedMessages"])
	fmt.Fprintf(&builder, "Target messages: %v\n", totals["targetMessages"])
	fmt.Fprintf(&builder, "Attachments: %v\n", totals["attachments"])
	fmt.Fprintf(&builder, "Calendar events: %v\n", totals["calendarEvents"])
	if lastError != "" {
		fmt.Fprintf(&builder, "Last error: %s\n", lastError)
	}
	builder.WriteString("\nOpen the Alt8Mail admin console for the per-mailbox report.")
	return builder.String()
}
