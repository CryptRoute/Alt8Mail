-- Roll back migration runtime fields.
BEGIN;

UPDATE public.mail_import_jobs
SET status = 'completed'
WHERE status IN ('awaiting_completion', 'paused');

ALTER TABLE public.mail_import_jobs
  DROP CONSTRAINT IF EXISTS mail_import_jobs_status_check;
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_status_check
  CHECK (status IN ('validating', 'awaiting_mapping', 'scheduled', 'queued', 'running',
                    'completed', 'failed', 'cancelled'));

DROP INDEX IF EXISTS public.mail_import_jobs_report_queue_idx;
DROP INDEX IF EXISTS public.mail_import_jobs_scheduler_due_idx;

ALTER TABLE public.mail_import_jobs
  DROP COLUMN IF EXISTS skip_verify,
  DROP COLUMN IF EXISTS last_report_sent_at,
  DROP COLUMN IF EXISTS last_report_error,
  DROP COLUMN IF EXISTS report_attempts,
  DROP COLUMN IF EXISTS last_report_attempt_at;

DELETE FROM schema_migrations WHERE version = '0117_migration_runtime';

COMMIT;
