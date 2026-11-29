-- Connectors 1.0: tenant inbound/outbound connectors, test history and the
-- Control-owned rendered Postfix state. Generated Postfix files are never
-- hand-edited; they are rebuilt from validated rows.
BEGIN;

CREATE TABLE IF NOT EXISTS public.mail_connectors (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  direction text NOT NULL CHECK (direction IN ('inbound', 'outbound')),
  name text NOT NULL,
  use_case text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT false,
  priority integer NOT NULL DEFAULT 100 CHECK (priority >= 0 AND priority <= 100000),
  source_type text NOT NULL DEFAULT 'partner'
    CHECK (source_type IN ('office365', 'partner', 'on_prem', 'alt8mail', 'smart_host')),
  target_type text NOT NULL DEFAULT 'smart_host'
    CHECK (target_type IN ('office365', 'partner', 'on_prem', 'alt8mail', 'smart_host')),
  domains text[] NOT NULL DEFAULT '{}'::text[],
  allowed_ips inet[] NOT NULL DEFAULT '{}'::inet[],
  smart_host text NOT NULL DEFAULT '',
  port integer NOT NULL DEFAULT 587 CHECK (port >= 1 AND port <= 65535),
  tls_mode text NOT NULL DEFAULT 'required'
    CHECK (tls_mode IN ('opportunistic', 'required', 'required_with_cert')),
  auth_type text NOT NULL DEFAULT 'none'
    CHECK (auth_type IN ('none', 'basic')),
  username text NOT NULL DEFAULT '',
  secret_sealed text NOT NULL DEFAULT '',
  certificate_pem text NOT NULL DEFAULT '',
  validation_state text NOT NULL DEFAULT 'unvalidated'
    CHECK (validation_state IN ('unvalidated', 'valid', 'warning', 'invalid')),
  validation_warnings jsonb NOT NULL DEFAULT '[]'::jsonb,
  last_error text NOT NULL DEFAULT '',
  last_tested_at timestamptz,
  last_test_status text NOT NULL DEFAULT '',
  last_test_detail text NOT NULL DEFAULT '',
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS mail_connectors_tenant_name_uq
  ON public.mail_connectors (tenant_id, lower(name));
CREATE INDEX IF NOT EXISTS mail_connectors_tenant_direction_idx
  ON public.mail_connectors (tenant_id, direction, priority, created_at);
CREATE INDEX IF NOT EXISTS mail_connectors_enabled_idx
  ON public.mail_connectors (enabled, validation_state);
CREATE INDEX IF NOT EXISTS mail_connectors_domains_idx
  ON public.mail_connectors USING gin (domains);

-- One row per test attempt so the detail sheet can show exactly what the
-- remote SMTP server answered instead of only a cached status.
CREATE TABLE IF NOT EXISTS public.mail_connector_tests (
  id text PRIMARY KEY,
  connector_id text NOT NULL REFERENCES public.mail_connectors(id) ON DELETE CASCADE,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  direction text NOT NULL CHECK (direction IN ('inbound', 'outbound')),
  test_address text NOT NULL DEFAULT '',
  status text NOT NULL CHECK (status IN ('ok', 'failed')),
  smtp_response text NOT NULL DEFAULT '',
  detail text NOT NULL DEFAULT '',
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS mail_connector_tests_connector_time_idx
  ON public.mail_connector_tests (connector_id, created_at DESC);

-- Control is the only writer. It records the exact state it rendered and
-- whether Postfix accepted it, so the admin API can distinguish "saved" from
-- "applied" without ever exposing sealed credentials.
CREATE TABLE IF NOT EXISTS control.mail_connector_state (
  connector_id text PRIMARY KEY,
  tenant_id uuid NOT NULL,
  status text NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'applied', 'warning', 'error', 'disabled')),
  transport_name text NOT NULL DEFAULT '',
  checksum text NOT NULL DEFAULT '',
  detail text NOT NULL DEFAULT '',
  applied_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_connectors TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_connector_tests TO a8m_app;
GRANT SELECT ON public.mail_connectors TO alt8mail_control;
GRANT SELECT, INSERT, UPDATE, DELETE ON control.mail_connector_state TO alt8mail_control;
GRANT SELECT ON control.mail_connector_state TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0123_mail_connectors')
ON CONFLICT (version) DO NOTHING;

COMMIT;
