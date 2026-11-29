-- Migration 2.0 runtime: scheduler status, TLS test override and report
-- delivery bookkeeping. Existing rows keep the safe defaults.
BEGIN;

ALTER TABLE public.mail_import_jobs
  ADD COLUMN IF NOT EXISTS skip_verify boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS last_report_sent_at timestamptz,
  ADD COLUMN IF NOT EXISTS last_report_error text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS report_attempts integer NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS last_report_attempt_at timestamptz;

ALTER TABLE public.mail_import_jobs
  DROP CONSTRAINT IF EXISTS mail_import_jobs_status_check;
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_status_check
  CHECK (status IN ('validating', 'awaiting_mapping', 'scheduled', 'queued', 'running',
                    'awaiting_completion', 'paused', 'completed', 'failed', 'cancelled'));

CREATE INDEX IF NOT EXISTS mail_import_jobs_report_queue_idx
  ON public.mail_import_jobs (last_report_attempt_at, created_at)
  WHERE last_report_sent_at IS NULL
    AND cardinality(report_recipients) > 0
    AND status IN ('completed', 'failed', 'cancelled');

CREATE INDEX IF NOT EXISTS mail_import_jobs_scheduler_due_idx
  ON public.mail_import_jobs (schedule_mode, scheduled_start_at, created_at)
  WHERE status IN ('awaiting_mapping', 'scheduled', 'queued');

INSERT INTO schema_migrations (version) VALUES ('0117_migration_runtime')
ON CONFLICT (version) DO NOTHING;

COMMIT;
