-- Groups 2.0: tenant-managed group settings and secondary addresses.
BEGIN;

ALTER TABLE public.groups
  ADD COLUMN IF NOT EXISTS privacy text NOT NULL DEFAULT 'private',
  ADD COLUMN IF NOT EXISTS allow_external_senders boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS send_copies_to_members boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS moderated boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS moderator_user_id uuid REFERENCES public.users(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS hidden_from_gal boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS join_leave_policy text NOT NULL DEFAULT 'closed';

DO $$
BEGIN
  ALTER TABLE public.groups
    ADD CONSTRAINT groups_privacy_check CHECK (privacy IN ('public', 'private'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
  ALTER TABLE public.groups
    ADD CONSTRAINT groups_join_leave_policy_check
    CHECK (join_leave_policy IN ('closed', 'open', 'approval'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE INDEX IF NOT EXISTS groups_tenant_type_status_idx
  ON public.groups (tenant_id, group_type, status);

CREATE TABLE IF NOT EXISTS public.group_email_aliases (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  group_id uuid NOT NULL REFERENCES public.groups(id) ON DELETE CASCADE,
  address citext NOT NULL UNIQUE,
  active boolean NOT NULL DEFAULT true,
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS group_email_aliases_group_idx
  ON public.group_email_aliases (group_id, active);

-- Group aliases participate in Postfix expansion exactly like the primary
-- group address. The view remains the single source of truth for Postfix.
CREATE OR REPLACE VIEW public.postfix_alias_targets AS
SELECT lower(a.email::text) AS address, u.email::text AS target
FROM public.user_aliases a
JOIN public.users u ON u.id = a.user_id
JOIN public.tenants t ON t.id = u.tenant_id
WHERE a.active AND u.status = 'active' AND u.deleted_at IS NULL AND t.status = 'active'
UNION ALL
SELECT lower(g.email::text) AS address, string_agg(u.email::text, ',') AS target
FROM public.groups g
JOIN public.group_members gm ON gm.group_id = g.id
JOIN public.users u ON u.id = gm.user_id
JOIN public.tenants t ON t.id = g.tenant_id
WHERE g.status = 'active' AND u.status = 'active' AND u.deleted_at IS NULL AND t.status = 'active'
GROUP BY g.id, g.email
UNION ALL
SELECT lower(ga.address::text) AS address, string_agg(u.email::text, ',') AS target
FROM public.group_email_aliases ga
JOIN public.groups g ON g.id = ga.group_id
JOIN public.group_members gm ON gm.group_id = g.id
JOIN public.users u ON u.id = gm.user_id
JOIN public.tenants t ON t.id = g.tenant_id
WHERE ga.active AND g.status = 'active' AND u.status = 'active' AND u.deleted_at IS NULL AND t.status = 'active'
GROUP BY ga.id, ga.address
UNION ALL
SELECT lower(m.address::text) AS address, string_agg(target, ',') AS target
FROM control.mail_aliases m
CROSS JOIN LATERAL unnest(m.targets) AS target
WHERE m.active
GROUP BY m.id, m.address;

GRANT SELECT, INSERT, UPDATE, DELETE ON public.group_email_aliases TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0110_groups_v2')
ON CONFLICT (version) DO NOTHING;

COMMIT;
