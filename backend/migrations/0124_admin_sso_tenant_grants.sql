-- Admin SSO state and cross-organization administrator access.
--
-- Admin SSO shares the deployment identity provider configured for webmail,
-- but uses its own short-lived, single-use state rows so an OIDC nonce/PKCE
-- verifier or a SAML request ID never has to travel in a cookie. The state is
-- random, stored only as a SHA-256 hash, and consumed atomically at callback.
--
-- A tenant grant is an explicit, auditable statement by one organization that
-- a named user outside that organization may administer it. It is independent
-- of the user's home-tenant role and can be time-limited.
BEGIN;

-- Existing sessions are conservative: false until the administrator signs in
-- again with a second factor. A cross-organization switch checks this flag
-- against the target organization's MFA policy.
ALTER TABLE public.admin_sessions
  ADD COLUMN IF NOT EXISTS mfa_verified boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS public.admin_sso_requests (
  state_hash text PRIMARY KEY,
  protocol text NOT NULL CHECK (protocol IN ('oidc', 'saml')),
  email citext NOT NULL DEFAULT '',
  request_id text NOT NULL DEFAULT '',
  verifier text NOT NULL DEFAULT '',
  nonce text NOT NULL DEFAULT '',
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS admin_sso_requests_expiry_idx
  ON public.admin_sso_requests (expires_at);

CREATE TABLE IF NOT EXISTS public.admin_tenant_grants (
  user_id uuid NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  role_id uuid REFERENCES public.admin_roles(id) ON DELETE SET NULL,
  permissions text[] NOT NULL DEFAULT '{}',
  granted_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, tenant_id)
);

CREATE INDEX IF NOT EXISTS admin_tenant_grants_tenant_idx
  ON public.admin_tenant_grants (tenant_id, expires_at);
CREATE INDEX IF NOT EXISTS admin_tenant_grants_user_idx
  ON public.admin_tenant_grants (user_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.admin_sso_requests, public.admin_tenant_grants TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0124_admin_sso_tenant_grants')
ON CONFLICT (version) DO NOTHING;

COMMIT;
