-- Resources 1.0: tenant-managed rooms and equipment with booking policy,
-- delegates and a small booking-event ledger for utilization history.
BEGIN;

ALTER TABLE public.calendar_resources
  ADD COLUMN IF NOT EXISTS managed_by_tenant boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS booking_policy jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS delegates_user_ids uuid[] NOT NULL DEFAULT '{}'::uuid[],
  ADD COLUMN IF NOT EXISTS last_booked_at timestamptz,
  ADD COLUMN IF NOT EXISTS archived_at timestamptz;

CREATE INDEX IF NOT EXISTS calendar_resources_managed_idx
  ON public.calendar_resources (tenant_id, kind, active)
  WHERE managed_by_tenant AND active;

CREATE TABLE IF NOT EXISTS public.resource_booking_events (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  resource_id text NOT NULL REFERENCES public.calendar_resources(id) ON DELETE CASCADE,
  event_id text REFERENCES public.calendar_events(id) ON DELETE SET NULL,
  status text NOT NULL CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled')),
  actor_user_id uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS resource_booking_events_resource_idx
  ON public.resource_booking_events (resource_id, created_at DESC);
CREATE INDEX IF NOT EXISTS resource_booking_events_tenant_idx
  ON public.resource_booking_events (tenant_id, created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.resource_booking_events TO a8m_app;

-- Existing tenants already have the seeded system roles; add the new read and
-- manage permissions without replacing any custom grants.
UPDATE public.admin_roles
SET permissions = ARRAY(
      SELECT DISTINCT unnest(permissions || ARRAY['resources.read', 'resources.manage'])
      ORDER BY 1
    )
WHERE is_system = true AND lower(name) = 'user administrator';

UPDATE public.admin_roles
SET permissions = ARRAY(
      SELECT DISTINCT unnest(permissions || ARRAY['resources.read'])
      ORDER BY 1
    )
WHERE is_system = true AND lower(name) = 'auditor';

INSERT INTO schema_migrations (version) VALUES ('0118_resources_admin')
ON CONFLICT (version) DO NOTHING;

COMMIT;
