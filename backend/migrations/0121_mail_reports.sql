-- Mail reports 1.0: run history, artifacts and optional schedules.
BEGIN;

CREATE TABLE IF NOT EXISTS public.mail_report_runs (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  report_key text NOT NULL,
  filters jsonb NOT NULL DEFAULT '{}'::jsonb,
  format text NOT NULL DEFAULT 'csv'
    CHECK (format IN ('csv', 'json')),
  status text NOT NULL DEFAULT 'queued'
    CHECK (status IN ('queued', 'running', 'completed', 'failed', 'expired')),
  row_count bigint NOT NULL DEFAULT 0,
  artifact_path text NOT NULL DEFAULT '',
  artifact_bytes bigint NOT NULL DEFAULT 0,
  requested_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  requested_by_email text NOT NULL DEFAULT '',
  schedule_id text,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  completed_at timestamptz,
  expires_at timestamptz,
  error text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS mail_report_runs_tenant_time_idx
  ON public.mail_report_runs (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS mail_report_runs_tenant_report_time_idx
  ON public.mail_report_runs (tenant_id, report_key, created_at DESC);
CREATE INDEX IF NOT EXISTS mail_report_runs_status_time_idx
  ON public.mail_report_runs (status, created_at);
CREATE INDEX IF NOT EXISTS mail_report_runs_expiry_idx
  ON public.mail_report_runs (expires_at)
  WHERE status = 'completed';

CREATE TABLE IF NOT EXISTS public.mail_report_schedules (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  report_key text NOT NULL,
  filters jsonb NOT NULL DEFAULT '{}'::jsonb,
  format text NOT NULL DEFAULT 'csv'
    CHECK (format IN ('csv', 'json')),
  cadence text NOT NULL DEFAULT 'weekly'
    CHECK (cadence IN ('daily', 'weekly', 'monthly')),
  recipients text[] NOT NULL DEFAULT '{}'::text[],
  enabled boolean NOT NULL DEFAULT true,
  next_run_at timestamptz NOT NULL DEFAULT now(),
  last_run_at timestamptz,
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS mail_report_schedules_tenant_time_idx
  ON public.mail_report_schedules (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS mail_report_schedules_due_idx
  ON public.mail_report_schedules (next_run_at)
  WHERE enabled;

GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_report_runs TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_report_schedules TO a8m_app;
GRANT SELECT ON control.outbound_attempts TO a8m_app;

-- Existing tenants already have the seeded system roles. Add report access
-- without replacing custom grants.
UPDATE public.admin_roles
SET permissions = ARRAY(
      SELECT DISTINCT unnest(permissions || ARRAY['reports.read', 'reports.run'])
      ORDER BY 1
    )
WHERE is_system = true AND lower(name) = 'security administrator';

UPDATE public.admin_roles
SET permissions = ARRAY(
      SELECT DISTINCT unnest(permissions || ARRAY['reports.read'])
      ORDER BY 1
    )
WHERE is_system = true AND lower(name) = 'auditor';

INSERT INTO schema_migrations (version) VALUES ('0121_mail_reports')
ON CONFLICT (version) DO NOTHING;

COMMIT;
