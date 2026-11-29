-- Roll back nested groups.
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

DROP TABLE IF EXISTS public.group_nested_members;

DELETE FROM schema_migrations WHERE version = '0111_groups_nested';

COMMIT;
