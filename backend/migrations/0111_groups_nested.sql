-- Groups 2.0: nested group membership and recursive Postfix expansion.
BEGIN;

CREATE TABLE IF NOT EXISTS public.group_nested_members (
  parent_group_id uuid NOT NULL REFERENCES public.groups(id) ON DELETE CASCADE,
  child_group_id uuid NOT NULL REFERENCES public.groups(id) ON DELETE CASCADE,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  added_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  added_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (parent_group_id, child_group_id),
  CHECK (parent_group_id <> child_group_id)
);
CREATE INDEX IF NOT EXISTS group_nested_members_child_idx
  ON public.group_nested_members (child_group_id);
CREATE INDEX IF NOT EXISTS group_nested_members_tenant_idx
  ON public.group_nested_members (tenant_id, parent_group_id);

-- Expand each active group through its nested-group tree, then collect the
-- direct user memberships of every group in that tree. The depth cap is a
-- second line of defence behind the application's cycle check; UNION also
-- collapses repeated paths so a malformed legacy row cannot create duplicate
-- delivery targets.
CREATE OR REPLACE VIEW public.postfix_alias_targets AS
WITH RECURSIVE group_tree AS (
  SELECT g.id AS root_group_id, g.id AS group_id, g.tenant_id, 0 AS depth
  FROM public.groups g
  WHERE g.status = 'active'
  UNION
  SELECT gt.root_group_id, gn.child_group_id, gt.tenant_id, gt.depth + 1
  FROM group_tree gt
  JOIN public.group_nested_members gn
    ON gn.parent_group_id = gt.group_id AND gn.tenant_id = gt.tenant_id
  JOIN public.groups child
    ON child.id = gn.child_group_id AND child.tenant_id = gt.tenant_id AND child.status = 'active'
  WHERE gt.depth < 10
)
SELECT lower(g.email::text) AS address, string_agg(DISTINCT u.email::text, ',') AS target
FROM public.groups g
JOIN group_tree gt ON gt.root_group_id = g.id AND gt.tenant_id = g.tenant_id
JOIN public.group_members gm ON gm.group_id = gt.group_id
JOIN public.users u ON u.id = gm.user_id AND u.tenant_id = g.tenant_id
JOIN public.tenants t ON t.id = g.tenant_id
WHERE g.status = 'active' AND u.status = 'active' AND u.deleted_at IS NULL AND t.status = 'active'
GROUP BY g.id, g.email
UNION ALL
SELECT lower(ga.address::text) AS address, string_agg(DISTINCT u.email::text, ',') AS target
FROM public.group_email_aliases ga
JOIN public.groups g ON g.id = ga.group_id
JOIN group_tree gt ON gt.root_group_id = g.id AND gt.tenant_id = g.tenant_id
JOIN public.group_members gm ON gm.group_id = gt.group_id
JOIN public.users u ON u.id = gm.user_id AND u.tenant_id = g.tenant_id
JOIN public.tenants t ON t.id = g.tenant_id
WHERE ga.active AND g.status = 'active' AND u.status = 'active' AND u.deleted_at IS NULL AND t.status = 'active'
GROUP BY ga.id, ga.address
UNION ALL
SELECT lower(a.email::text) AS address, u.email::text AS target
FROM public.user_aliases a
JOIN public.users u ON u.id = a.user_id
JOIN public.tenants t ON t.id = u.tenant_id
WHERE a.active AND u.status = 'active' AND u.deleted_at IS NULL AND t.status = 'active'
UNION ALL
SELECT lower(m.address::text) AS address, string_agg(target, ',') AS target
FROM control.mail_aliases m
CROSS JOIN LATERAL unnest(m.targets) AS target
WHERE m.active
GROUP BY m.id, m.address;

GRANT SELECT, INSERT, UPDATE, DELETE ON public.group_nested_members TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0111_groups_nested')
ON CONFLICT (version) DO NOTHING;

COMMIT;
