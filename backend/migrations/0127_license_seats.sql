-- Explicit license seat assignment.
--
-- A paid feature is available to a user only when the active license contains
-- the feature key AND the user holds a seat in the licensed scope. Unseated
-- users keep the Community feature set. The reserved owner@, postmaster@,
-- administrator@ and admin@ mailboxes are never assigned a seat and always
-- receive licensed benefits while a paid license is valid or in grace.
BEGIN;

CREATE TABLE IF NOT EXISTS public.tenant_license_seats (
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
  assigned_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  assigned_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, user_id)
);

CREATE INDEX IF NOT EXISTS tenant_license_seats_user_idx
  ON public.tenant_license_seats (user_id);
CREATE INDEX IF NOT EXISTS tenant_license_seats_tenant_idx
  ON public.tenant_license_seats (tenant_id, assigned_at);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.tenant_license_seats TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0127_license_seats')
ON CONFLICT (version) DO NOTHING;

COMMIT;
