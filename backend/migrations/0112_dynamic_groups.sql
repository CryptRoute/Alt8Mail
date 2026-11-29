-- Groups 2.0: dynamic distribution groups resolved from allowlisted user
-- attributes. Filters are stored as a small JSONB AST and evaluated by the
-- same SQL function for previews and Postfix delivery.
BEGIN;

ALTER TABLE public.groups
  DROP CONSTRAINT IF EXISTS groups_group_type_check;
ALTER TABLE public.groups
  ADD CONSTRAINT groups_group_type_check
  CHECK (group_type IN ('distribution', 'security', 'shared', 'dynamic'));

ALTER TABLE public.groups
  ADD COLUMN IF NOT EXISTS dynamic_filter jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Text matching is deliberately implemented with position()/left() rather
-- than LIKE so a filter value containing % or _ is treated literally.
CREATE OR REPLACE FUNCTION public.group_dynamic_text_match(value text, operator text, needle text)
RETURNS boolean
LANGUAGE sql
IMMUTABLE
AS $$
  SELECT CASE
    WHEN COALESCE(needle, '') = '' THEN false
    WHEN operator = 'equals' THEN lower(COALESCE(value, '')) = lower(needle)
    WHEN operator = 'notEquals' THEN lower(COALESCE(value, '')) <> lower(needle)
    WHEN operator = 'contains' THEN position(lower(needle) in lower(COALESCE(value, ''))) > 0
    WHEN operator = 'startsWith' THEN left(lower(COALESCE(value, '')), length(needle)) = lower(needle)
    ELSE false
  END
$$;

-- One allowlisted condition. Unknown fields and operators evaluate to false so
-- malformed legacy JSON cannot inject SQL or accidentally match everyone.
CREATE OR REPLACE FUNCTION public.group_dynamic_condition_matches(u public.users, condition jsonb)
RETURNS boolean
LANGUAGE sql
STABLE
AS $$
  SELECT CASE condition->>'field'
    WHEN 'department' THEN public.group_dynamic_text_match(u.department, condition->>'operator', condition->>'value')
    WHEN 'title' THEN public.group_dynamic_text_match(u.title, condition->>'operator', condition->>'value')
    WHEN 'employeeId' THEN public.group_dynamic_text_match(u.employee_id, condition->>'operator', condition->>'value')
    WHEN 'managerEmail' THEN public.group_dynamic_text_match(u.manager_email::text, condition->>'operator', condition->>'value')
    WHEN 'emailDomain' THEN public.group_dynamic_text_match(split_part(lower(u.email::text), '@', 2), condition->>'operator', condition->>'value')
    WHEN 'role' THEN public.group_dynamic_text_match(u.role, condition->>'operator', condition->>'value')
    WHEN 'orgUnitId' THEN CASE
      WHEN (condition->>'value') ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN CASE condition->>'operator'
        WHEN 'equals' THEN u.org_unit_id IS NOT NULL AND u.org_unit_id = (condition->>'value')::uuid
        WHEN 'notEquals' THEN u.org_unit_id IS DISTINCT FROM (condition->>'value')::uuid
        ELSE false
      END
      ELSE false
    END
    WHEN 'createdAt' THEN CASE
      WHEN (condition->>'value') ~ '^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$' THEN CASE condition->>'operator'
        WHEN 'before' THEN u.created_at < (condition->>'value')::timestamptz
        WHEN 'after' THEN u.created_at > (condition->>'value')::timestamptz
        WHEN 'onOrBefore' THEN u.created_at <= (condition->>'value')::timestamptz
        WHEN 'onOrAfter' THEN u.created_at >= (condition->>'value')::timestamptz
        ELSE false
      END
      ELSE false
    END
    ELSE false
  END
$$;

CREATE OR REPLACE FUNCTION public.group_dynamic_matches(u public.users, filter jsonb)
RETURNS boolean
LANGUAGE sql
STABLE
AS $$
  SELECT CASE
    WHEN filter IS NULL
      OR jsonb_typeof(filter->'conditions') IS DISTINCT FROM 'array' THEN false
    WHEN jsonb_array_length(filter->'conditions') = 0 THEN false
    WHEN COALESCE(filter->>'match', 'all') = 'any' THEN
      EXISTS (
        SELECT 1 FROM jsonb_array_elements(filter->'conditions') AS condition
        WHERE public.group_dynamic_condition_matches(u, condition)
      )
    ELSE
      NOT EXISTS (
        SELECT 1 FROM jsonb_array_elements(filter->'conditions') AS condition
        WHERE NOT public.group_dynamic_condition_matches(u, condition)
      )
  END
$$;

GRANT EXECUTE ON FUNCTION public.group_dynamic_text_match(text, text, text) TO a8m_app, a8m_mail;
GRANT EXECUTE ON FUNCTION public.group_dynamic_condition_matches(public.users, jsonb) TO a8m_app, a8m_mail;
GRANT EXECUTE ON FUNCTION public.group_dynamic_matches(public.users, jsonb) TO a8m_app, a8m_mail;

-- Dynamic groups contribute their computed recipients instead of their static
-- group_members rows. The same CTE feeds primary addresses and aliases, so a
-- dynamic group works as a nested child of a static group and vice versa.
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
),
group_recipients AS (
  SELECT gm.group_id, gm.user_id
  FROM public.group_members gm
  JOIN public.groups static_group ON static_group.id = gm.group_id
  WHERE static_group.group_type <> 'dynamic'
  UNION
  SELECT g.id, u.id
  FROM public.groups g
  JOIN public.users u ON u.tenant_id = g.tenant_id
    AND u.status = 'active' AND u.deleted_at IS NULL
  JOIN public.tenants t ON t.id = g.tenant_id AND t.status = 'active'
  WHERE g.status = 'active' AND g.group_type = 'dynamic'
    AND public.group_dynamic_matches(u, g.dynamic_filter)
)
SELECT lower(g.email::text) AS address, string_agg(DISTINCT lower(u.email::text), ',') AS target
FROM public.groups g
JOIN group_tree gt ON gt.root_group_id = g.id AND gt.tenant_id = g.tenant_id
JOIN group_recipients gr ON gr.group_id = gt.group_id
JOIN public.users u ON u.id = gr.user_id AND u.tenant_id = g.tenant_id
  AND u.status = 'active' AND u.deleted_at IS NULL
JOIN public.tenants t ON t.id = g.tenant_id
WHERE g.status = 'active' AND t.status = 'active'
GROUP BY g.id, g.email
UNION ALL
SELECT lower(ga.address::text) AS address, string_agg(DISTINCT lower(u.email::text), ',') AS target
FROM public.group_email_aliases ga
JOIN public.groups g ON g.id = ga.group_id
JOIN group_tree gt ON gt.root_group_id = g.id AND gt.tenant_id = g.tenant_id
JOIN group_recipients gr ON gr.group_id = gt.group_id
JOIN public.users u ON u.id = gr.user_id AND u.tenant_id = g.tenant_id
  AND u.status = 'active' AND u.deleted_at IS NULL
JOIN public.tenants t ON t.id = g.tenant_id
WHERE ga.active AND g.status = 'active' AND t.status = 'active'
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

INSERT INTO schema_migrations (version) VALUES ('0112_dynamic_groups')
ON CONFLICT (version) DO NOTHING;

COMMIT;
