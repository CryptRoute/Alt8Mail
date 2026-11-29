-- Transport rules 1.0: tenant rules, execution telemetry and dry runs.
BEGIN;

CREATE TABLE IF NOT EXISTS public.mail_flow_rules (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  rule_type text NOT NULL DEFAULT 'transport'
    CHECK (rule_type IN ('transport')),
  enabled boolean NOT NULL DEFAULT true,
  priority integer NOT NULL DEFAULT 0,
  stop_processing boolean NOT NULL DEFAULT false,
  conditions jsonb NOT NULL DEFAULT '[]'::jsonb,
  exceptions jsonb NOT NULL DEFAULT '[]'::jsonb,
  actions jsonb NOT NULL DEFAULT '[]'::jsonb,
  validation_state text NOT NULL DEFAULT 'valid'
    CHECK (validation_state IN ('valid', 'warning', 'unsupported')),
  unsupported_reason text NOT NULL DEFAULT '',
  active_from timestamptz,
  active_to timestamptz,
  size_bytes bigint NOT NULL DEFAULT 0,
  last_executed_at timestamptz,
  last_execution_status text NOT NULL DEFAULT '',
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  updated_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, name)
);
CREATE UNIQUE INDEX IF NOT EXISTS mail_flow_rules_tenant_name_lower_idx
  ON public.mail_flow_rules (tenant_id, lower(name));
CREATE INDEX IF NOT EXISTS mail_flow_rules_tenant_priority_idx
  ON public.mail_flow_rules (tenant_id, priority, created_at);
CREATE INDEX IF NOT EXISTS mail_flow_rules_tenant_updated_idx
  ON public.mail_flow_rules (tenant_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS public.mail_flow_rule_runs (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  rule_id text NOT NULL REFERENCES public.mail_flow_rules(id) ON DELETE CASCADE,
  message_id text NOT NULL DEFAULT '',
  queue_id text NOT NULL DEFAULT '',
  action text NOT NULL DEFAULT '',
  result text NOT NULL DEFAULT 'matched'
    CHECK (result IN ('matched', 'modified', 'rejected', 'discarded', 'quarantined', 'error', 'loop_guarded')),
  duration_ms integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS mail_flow_rule_runs_tenant_time_idx
  ON public.mail_flow_rule_runs (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS mail_flow_rule_runs_rule_time_idx
  ON public.mail_flow_rule_runs (rule_id, created_at DESC);
CREATE INDEX IF NOT EXISTS mail_flow_rule_runs_retention_idx
  ON public.mail_flow_rule_runs (created_at);

CREATE TABLE IF NOT EXISTS public.mail_flow_rule_dry_runs (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  rule_id text NOT NULL REFERENCES public.mail_flow_rules(id) ON DELETE CASCADE,
  actor_id uuid REFERENCES public.users(id) ON DELETE SET NULL,
  sample jsonb NOT NULL DEFAULT '{}'::jsonb,
  matched integer NOT NULL DEFAULT 0,
  result jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS mail_flow_rule_dry_runs_rule_time_idx
  ON public.mail_flow_rule_dry_runs (rule_id, created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_flow_rules TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_flow_rule_runs TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_flow_rule_dry_runs TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0122_mail_flow_rules')
ON CONFLICT (version) DO NOTHING;

COMMIT;
