-- Roll back migration batches to the legacy job model.
BEGIN;

UPDATE public.mail_import_jobs
SET status = 'queued'
WHERE status = 'scheduled';

UPDATE public.mail_import_jobs
SET protocol = 'imap'
WHERE protocol IN ('gmail', 'graph', 'alt8mail');

ALTER TABLE public.mail_import_jobs
  DROP CONSTRAINT IF EXISTS mail_import_jobs_status_check;
ALTER TABLE public.mail_import_jobs
  DROP CONSTRAINT IF EXISTS mail_import_jobs_protocol_check;
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_protocol_check
  CHECK (protocol IN ('imap', 'pop3'));
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_status_check
  CHECK (status IN ('validating', 'awaiting_mapping', 'queued', 'running', 'completed', 'failed', 'cancelled'));

ALTER TABLE public.mail_import_jobs
  DROP COLUMN IF EXISTS batch_name,
  DROP COLUMN IF EXISTS endpoint_id,
  DROP COLUMN IF EXISTS migration_path,
  DROP COLUMN IF EXISTS migration_type,
  DROP COLUMN IF EXISTS configuration,
  DROP COLUMN IF EXISTS schedule_mode,
  DROP COLUMN IF EXISTS scheduled_start_at,
  DROP COLUMN IF EXISTS scheduled_end_at,
  DROP COLUMN IF EXISTS timezone,
  DROP COLUMN IF EXISTS report_recipients,
  DROP COLUMN IF EXISTS end_mode,
  DROP COLUMN IF EXISTS started_by,
  DROP COLUMN IF EXISTS completed_by;

ALTER TABLE public.mail_import_items
  DROP COLUMN IF EXISTS folder_filter,
  DROP COLUMN IF EXISTS date_from,
  DROP COLUMN IF EXISTS date_to,
  DROP COLUMN IF EXISTS incremental_state;

DROP TABLE IF EXISTS public.migration_endpoint_tests;
DROP TABLE IF EXISTS public.migration_endpoints;

DELETE FROM schema_migrations WHERE version = '0116_migration_batches';

COMMIT;
