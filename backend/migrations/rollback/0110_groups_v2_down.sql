-- Roll back Groups 2.0.
BEGIN;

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
SELECT lower(m.address::text) AS address, string_agg(target, ',') AS target
FROM control.mail_aliases m
CROSS JOIN LATERAL unnest(m.targets) AS target
WHERE m.active
GROUP BY m.id, m.address;

DROP TABLE IF EXISTS public.group_email_aliases;
DROP INDEX IF EXISTS public.groups_tenant_type_status_idx;

ALTER TABLE public.groups
  DROP CONSTRAINT IF EXISTS groups_join_leave_policy_check,
  DROP CONSTRAINT IF EXISTS groups_privacy_check,
  DROP COLUMN IF EXISTS join_leave_policy,
  DROP COLUMN IF EXISTS hidden_from_gal,
  DROP COLUMN IF EXISTS moderator_user_id,
  DROP COLUMN IF EXISTS moderated,
  DROP COLUMN IF EXISTS send_copies_to_members,
  DROP COLUMN IF EXISTS allow_external_senders,
  DROP COLUMN IF EXISTS privacy;

DELETE FROM schema_migrations WHERE version = '0110_groups_v2';

COMMIT;
