-- Message trace 1.0: tenant-scoped mail events, trace queries and indexes.
BEGIN;

ALTER TABLE control.mail_events
  ADD COLUMN IF NOT EXISTS tenant_id uuid REFERENCES public.tenants(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS message_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS client_ip inet,
  ADD COLUMN IF NOT EXISTS connector_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS rule_ids text[] NOT NULL DEFAULT '{}'::text[],
  ADD COLUMN IF NOT EXISTS trace_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS recipient_count integer NOT NULL DEFAULT 1,
  ADD COLUMN IF NOT EXISTS auth_results jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Resolve legacy rows from the sender/recipient domain. Inbound events belong
-- to the recipient tenant; outbound events belong to the sender tenant.
WITH mapped AS (
  SELECT e.id,
         (SELECT md.tenant_id FROM public.mail_domains md
          WHERE lower(md.domain::text)=split_part(lower(e.sender::text), '@', 2)
          LIMIT 1) AS sender_tenant,
         (SELECT md.tenant_id FROM public.mail_domains md
          WHERE lower(md.domain::text)=split_part(lower(e.recipient::text), '@', 2)
          LIMIT 1) AS recipient_tenant
  FROM control.mail_events e
  WHERE e.tenant_id IS NULL
)
UPDATE control.mail_events e
SET tenant_id = CASE
  WHEN e.direction='inbound' THEN COALESCE(m.recipient_tenant, m.sender_tenant)
  WHEN e.direction='outbound' THEN COALESCE(m.sender_tenant, m.recipient_tenant)
  ELSE COALESCE(m.recipient_tenant, m.sender_tenant)
END
FROM mapped m
WHERE e.id=m.id;

CREATE INDEX IF NOT EXISTS control_mail_events_tenant_time_idx
  ON control.mail_events (tenant_id, event_at DESC);
CREATE INDEX IF NOT EXISTS control_mail_events_tenant_sender_idx
  ON control.mail_events (tenant_id, sender, event_at DESC);
CREATE INDEX IF NOT EXISTS control_mail_events_tenant_recipient_idx
  ON control.mail_events (tenant_id, recipient, event_at DESC);
CREATE INDEX IF NOT EXISTS control_mail_events_tenant_message_idx
  ON control.mail_events (tenant_id, message_id);
CREATE INDEX IF NOT EXISTS control_mail_events_tenant_queue_idx
  ON control.mail_events (tenant_id, queue_id);
CREATE INDEX IF NOT EXISTS control_mail_events_tenant_trace_idx
  ON control.mail_events (tenant_id, trace_id);

CREATE TABLE IF NOT EXISTS public.mail_trace_queries (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  owner_user_id uuid REFERENCES public.users(id) ON DELETE SET NULL,
  name text NOT NULL,
  visibility text NOT NULL DEFAULT 'private'
    CHECK (visibility IN ('private', 'shared')),
  kind text NOT NULL DEFAULT 'custom'
    CHECK (kind IN ('default', 'custom', 'autosaved', 'downloadable')),
  query jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_run_at timestamptz
);
CREATE INDEX IF NOT EXISTS mail_trace_queries_tenant_kind_idx
  ON public.mail_trace_queries (tenant_id, kind, created_at);
CREATE INDEX IF NOT EXISTS mail_trace_queries_owner_idx
  ON public.mail_trace_queries (tenant_id, owner_user_id);

GRANT USAGE ON SCHEMA control TO a8m_app;
GRANT SELECT, DELETE ON control.mail_events TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_trace_queries TO a8m_app;

-- Seed the five default queries for existing tenants. New tenants are seeded
-- lazily by the trace API when the default scope is opened.
INSERT INTO public.mail_trace_queries (id, tenant_id, name, visibility, kind, query)
SELECT 'trace-default-sent-' || replace(t.id::text, '-', ''), t.id,
       'Sent from my primary domain (last day)', 'shared', 'default', '{"preset":"sent_primary_day"}'::jsonb
FROM public.tenants t ON CONFLICT (id) DO NOTHING;
INSERT INTO public.mail_trace_queries (id, tenant_id, name, visibility, kind, query)
SELECT 'trace-default-received-' || replace(t.id::text, '-', ''), t.id,
       'Received by my primary domain (last day)', 'shared', 'default', '{"preset":"received_primary_day"}'::jsonb
FROM public.tenants t ON CONFLICT (id) DO NOTHING;
INSERT INTO public.mail_trace_queries (id, tenant_id, name, visibility, kind, query)
SELECT 'trace-default-pending-' || replace(t.id::text, '-', ''), t.id,
       'Messages pending delivery to my organization', 'shared', 'default', '{"preset":"pending_delivery"}'::jsonb
FROM public.tenants t ON CONFLICT (id) DO NOTHING;
INSERT INTO public.mail_trace_queries (id, tenant_id, name, visibility, kind, query)
SELECT 'trace-default-quarantined-' || replace(t.id::text, '-', ''), t.id,
       'Rejected or quarantined messages (last 7 days)', 'shared', 'default', '{"preset":"quarantined_last7"}'::jsonb
FROM public.tenants t ON CONFLICT (id) DO NOTHING;
INSERT INTO public.mail_trace_queries (id, tenant_id, name, visibility, kind, query)
SELECT 'trace-default-failed-' || replace(t.id::text, '-', ''), t.id,
       'Failed messages (last 7 days)', 'shared', 'default', '{"preset":"failed_last7"}'::jsonb
FROM public.tenants t ON CONFLICT (id) DO NOTHING;

UPDATE public.admin_roles
SET permissions = ARRAY(
      SELECT DISTINCT unnest(permissions || ARRAY['mailflow.read', 'mailflow.trace', 'mailflow.manage'])
      ORDER BY 1
    )
WHERE is_system = true AND lower(name) = 'security administrator';

UPDATE public.admin_roles
SET permissions = ARRAY(
      SELECT DISTINCT unnest(permissions || ARRAY['mailflow.read'])
      ORDER BY 1
    )
WHERE is_system = true AND lower(name) = 'auditor';

INSERT INTO schema_migrations (version) VALUES ('0120_mail_trace')
ON CONFLICT (version) DO NOTHING;

COMMIT;
