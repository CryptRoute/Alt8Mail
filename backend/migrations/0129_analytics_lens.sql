-- Alt8Mail Lens Phase 1–5 storage: evidence packs, scheduled digests, export
-- jobs, scoped analytics API keys, benchmark consent and forecast snapshots.
BEGIN;

CREATE TABLE IF NOT EXISTS public.analytics_evidence_keys (
  id text PRIMARY KEY,
  private_sealed text NOT NULL,
  public_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.analytics_evidence_packs (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  pack_type text NOT NULL DEFAULT 'compliance',
  range_from timestamptz NOT NULL,
  range_to timestamptz NOT NULL,
  status text NOT NULL DEFAULT 'ready' CHECK (status IN ('queued', 'ready', 'failed')),
  manifest jsonb NOT NULL DEFAULT '{}'::jsonb,
  content bytea NOT NULL DEFAULT ''::bytea,
  sha256 text NOT NULL DEFAULT '',
  signature text NOT NULL DEFAULT '',
  key_id text NOT NULL DEFAULT '',
  size_bytes bigint NOT NULL DEFAULT 0,
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz
);
CREATE INDEX IF NOT EXISTS analytics_evidence_packs_tenant_idx
  ON public.analytics_evidence_packs (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS public.analytics_report_schedules (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  cadence text NOT NULL DEFAULT 'weekly' CHECK (cadence IN ('daily', 'weekly', 'monthly')),
  format text NOT NULL DEFAULT 'csv' CHECK (format IN ('csv', 'json')),
  sections text[] NOT NULL DEFAULT '{}'::text[],
  recipients text[] NOT NULL DEFAULT '{}'::text[],
  enabled boolean NOT NULL DEFAULT true,
  signed boolean NOT NULL DEFAULT true,
  next_run_at timestamptz NOT NULL DEFAULT now(),
  last_run_at timestamptz,
  last_status text NOT NULL DEFAULT '',
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS analytics_report_schedules_due_idx
  ON public.analytics_report_schedules (next_run_at) WHERE enabled;

CREATE TABLE IF NOT EXISTS public.analytics_report_runs (
  id text PRIMARY KEY,
  schedule_id text REFERENCES public.analytics_report_schedules(id) ON DELETE SET NULL,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sending', 'sent', 'failed')),
  content_sha256 text NOT NULL DEFAULT '',
  signature text NOT NULL DEFAULT '',
  key_id text NOT NULL DEFAULT '',
  error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  sent_at timestamptz
);
CREATE INDEX IF NOT EXISTS analytics_report_runs_tenant_idx
  ON public.analytics_report_runs (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS public.analytics_export_jobs (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  dataset text NOT NULL,
  format text NOT NULL DEFAULT 'csv' CHECK (format IN ('csv', 'json')),
  status text NOT NULL DEFAULT 'ready' CHECK (status IN ('queued', 'ready', 'failed', 'expired')),
  filters jsonb NOT NULL DEFAULT '{}'::jsonb,
  row_count bigint NOT NULL DEFAULT 0,
  bytes bigint NOT NULL DEFAULT 0,
  sha256 text NOT NULL DEFAULT '',
  content bytea NOT NULL DEFAULT ''::bytea,
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '7 days'
);
CREATE INDEX IF NOT EXISTS analytics_export_jobs_tenant_idx
  ON public.analytics_export_jobs (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS public.analytics_api_keys (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  prefix text NOT NULL,
  secret_hash text NOT NULL,
  scopes text[] NOT NULL DEFAULT '{}'::text[],
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS analytics_api_keys_prefix_idx
  ON public.analytics_api_keys (prefix) WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS public.analytics_benchmark_consent (
  tenant_id uuid PRIMARY KEY REFERENCES public.tenants(id) ON DELETE CASCADE,
  enabled boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now(),
  updated_by uuid REFERENCES public.users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS public.analytics_forecast_snapshots (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  metric_key text NOT NULL,
  horizon_days integer NOT NULL,
  projected_value double precision NOT NULL,
  lower_bound double precision NOT NULL,
  upper_bound double precision NOT NULL,
  sample_count bigint NOT NULL,
  method text NOT NULL DEFAULT 'linear',
  generated_at timestamptz NOT NULL DEFAULT now(),
  actual_value double precision,
  evaluated_at timestamptz
);
CREATE INDEX IF NOT EXISTS analytics_forecast_snapshots_tenant_idx
  ON public.analytics_forecast_snapshots (tenant_id, metric_key, generated_at DESC);

UPDATE public.admin_roles
SET permissions = ARRAY(
  SELECT DISTINCT unnest(permissions || ARRAY['analytics.read', 'analytics.export'])
  ORDER BY 1
)
WHERE is_system = true AND lower(name) = 'security administrator';

UPDATE public.admin_roles
SET permissions = ARRAY(
  SELECT DISTINCT unnest(permissions || ARRAY['analytics.read'])
  ORDER BY 1
)
WHERE is_system = true AND lower(name) IN ('auditor', 'user administrator');

GRANT SELECT, INSERT, UPDATE, DELETE ON
  public.analytics_evidence_keys,
  public.analytics_evidence_packs,
  public.analytics_report_schedules,
  public.analytics_report_runs,
  public.analytics_export_jobs,
  public.analytics_api_keys,
  public.analytics_benchmark_consent,
  public.analytics_forecast_snapshots
TO a8m_app;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'alt8mail_control') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON
      public.analytics_evidence_keys,
      public.analytics_evidence_packs,
      public.analytics_report_schedules,
      public.analytics_report_runs,
      public.analytics_export_jobs,
      public.analytics_api_keys,
      public.analytics_benchmark_consent,
      public.analytics_forecast_snapshots
    TO alt8mail_control;
  END IF;
END;
$$;

INSERT INTO schema_migrations (version) VALUES ('0129_analytics_lens')
ON CONFLICT (version) DO NOTHING;

COMMIT;
