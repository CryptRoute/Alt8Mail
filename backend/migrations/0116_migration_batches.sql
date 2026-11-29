-- Migration 2.0: reusable source endpoints and batch metadata on the existing
-- mail_import job tables. Legacy jobs keep working without a backfill step.
BEGIN;

CREATE TABLE IF NOT EXISTS public.migration_endpoints (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  type text NOT NULL CHECK (type IN ('imap', 'pop3', 'gmail', 'graph', 'alt8mail')),
  host text NOT NULL DEFAULT '',
  port integer NOT NULL DEFAULT 0,
  security text NOT NULL DEFAULT 'ssl' CHECK (security IN ('ssl', 'starttls', 'none')),
  auth_type text NOT NULL DEFAULT 'password' CHECK (auth_type IN ('password', 'oauth')),
  username text NOT NULL DEFAULT '',
  secret_sealed text NOT NULL DEFAULT '',
  max_concurrent integer NOT NULL DEFAULT 20 CHECK (max_concurrent BETWEEN 1 AND 200),
  max_incremental integer NOT NULL DEFAULT 10 CHECK (max_incremental BETWEEN 0 AND 200),
  settings jsonb NOT NULL DEFAULT '{}'::jsonb,
  validation_state text NOT NULL DEFAULT 'untested' CHECK (validation_state IN ('untested', 'valid', 'invalid')),
  last_tested_at timestamptz,
  last_error text NOT NULL DEFAULT '',
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS migration_endpoints_tenant_idx
  ON public.migration_endpoints (tenant_id, type, name);
CREATE UNIQUE INDEX IF NOT EXISTS migration_endpoints_tenant_name_idx
  ON public.migration_endpoints (tenant_id, lower(name));

CREATE TABLE IF NOT EXISTS public.migration_endpoint_tests (
  id text PRIMARY KEY,
  endpoint_id text NOT NULL REFERENCES public.migration_endpoints(id) ON DELETE CASCADE,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  state text NOT NULL CHECK (state IN ('valid', 'invalid')),
  message text NOT NULL DEFAULT '',
  latency_ms integer NOT NULL DEFAULT 0,
  tested_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS migration_endpoint_tests_endpoint_idx
  ON public.migration_endpoint_tests (endpoint_id, created_at DESC);

ALTER TABLE public.mail_import_jobs
  DROP CONSTRAINT IF EXISTS mail_import_jobs_status_check;
ALTER TABLE public.mail_import_jobs
  DROP CONSTRAINT IF EXISTS mail_import_jobs_protocol_check;
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_protocol_check
  CHECK (protocol IN ('imap', 'pop3', 'gmail', 'graph', 'alt8mail'));
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_status_check
  CHECK (status IN ('validating', 'awaiting_mapping', 'scheduled', 'queued', 'running', 'completed', 'failed', 'cancelled'));

ALTER TABLE public.mail_import_jobs
  ADD COLUMN IF NOT EXISTS batch_name text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS endpoint_id text REFERENCES public.migration_endpoints(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS migration_path text NOT NULL DEFAULT 'to_alt8mail',
  ADD COLUMN IF NOT EXISTS migration_type text NOT NULL DEFAULT 'imap',
  ADD COLUMN IF NOT EXISTS configuration jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS schedule_mode text NOT NULL DEFAULT 'manual',
  ADD COLUMN IF NOT EXISTS scheduled_start_at timestamptz,
  ADD COLUMN IF NOT EXISTS scheduled_end_at timestamptz,
  ADD COLUMN IF NOT EXISTS timezone text NOT NULL DEFAULT 'UTC',
  ADD COLUMN IF NOT EXISTS report_recipients text[] NOT NULL DEFAULT '{}'::text[],
  ADD COLUMN IF NOT EXISTS end_mode text NOT NULL DEFAULT 'auto',
  ADD COLUMN IF NOT EXISTS started_by text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS completed_by text NOT NULL DEFAULT '';

ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_migration_path_check
  CHECK (migration_path IN ('to_alt8mail', 'from_alt8mail'));
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_migration_type_check
  CHECK (migration_type IN ('imap', 'pop3', 'gmail', 'graph', 'alt8mail'));
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_schedule_mode_check
  CHECK (schedule_mode IN ('manual', 'auto', 'after_time'));
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_end_mode_check
  CHECK (end_mode IN ('manual', 'auto', 'after_time'));
ALTER TABLE public.mail_import_jobs
  ADD CONSTRAINT mail_import_jobs_report_recipients_check
  CHECK (cardinality(report_recipients) <= 20);

CREATE INDEX IF NOT EXISTS mail_import_jobs_endpoint_idx
  ON public.mail_import_jobs (tenant_id, endpoint_id);
CREATE INDEX IF NOT EXISTS mail_import_jobs_schedule_idx
  ON public.mail_import_jobs (status, scheduled_start_at)
  WHERE status = 'scheduled';

ALTER TABLE public.mail_import_items
  ADD COLUMN IF NOT EXISTS folder_filter jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS date_from timestamptz,
  ADD COLUMN IF NOT EXISTS date_to timestamptz,
  ADD COLUMN IF NOT EXISTS incremental_state jsonb NOT NULL DEFAULT '{}'::jsonb;

UPDATE public.mail_import_jobs
SET batch_name = host
WHERE batch_name = '';

UPDATE public.mail_import_jobs
SET migration_type = protocol
WHERE protocol IN ('imap', 'pop3') AND migration_type = 'imap';

GRANT SELECT, INSERT, UPDATE, DELETE ON public.migration_endpoints TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.migration_endpoint_tests TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0116_migration_batches')
ON CONFLICT (version) DO NOTHING;

COMMIT;
