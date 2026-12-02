-- Domain routing, remote domains and organization mail-flow settings.
-- All existing domains are seeded as authoritative, subdomain-off and
-- outbound-enabled so the feature has safe defaults before an administrator
-- changes anything.
BEGIN;

ALTER TABLE public.mail_domains
  ADD COLUMN IF NOT EXISTS domain_type text NOT NULL DEFAULT 'authoritative',
  ADD COLUMN IF NOT EXISTS accept_subdomains boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS allow_outbound boolean NOT NULL DEFAULT true,
  ADD COLUMN IF NOT EXISTS relay_connector_id text;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mail_domains_domain_type_check') THEN
    ALTER TABLE public.mail_domains
      ADD CONSTRAINT mail_domains_domain_type_check
      CHECK (domain_type IN ('authoritative', 'internal_relay'));
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mail_domains_relay_connector_fk') THEN
    ALTER TABLE public.mail_domains
      ADD CONSTRAINT mail_domains_relay_connector_fk
      FOREIGN KEY (relay_connector_id) REFERENCES public.mail_connectors(id) ON DELETE SET NULL;
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS mail_domains_relay_connector_idx
  ON public.mail_domains (relay_connector_id) WHERE relay_connector_id IS NOT NULL;

-- Remote domains describe how mail *to* external domains is handled. The
-- wildcard row is the tenant-wide default and is never editable or deletable.
CREATE TABLE IF NOT EXISTS public.remote_domains (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  pattern citext NOT NULL,
  is_default boolean NOT NULL DEFAULT false,
  reply_type text NOT NULL DEFAULT 'external'
    CHECK (reply_type IN ('none', 'external', 'internal')),
  allow_auto_replies boolean NOT NULL DEFAULT true,
  allow_auto_forwarding boolean NOT NULL DEFAULT true,
  allow_delivery_reports boolean NOT NULL DEFAULT true,
  allow_non_delivery_reports boolean NOT NULL DEFAULT true,
  allow_meeting_forward boolean NOT NULL DEFAULT false,
  rich_text text NOT NULL DEFAULT 'follow_user'
    CHECK (rich_text IN ('always', 'never', 'follow_user')),
  mime_charset text NOT NULL DEFAULT '',
  non_mime_charset text NOT NULL DEFAULT '',
  priority integer NOT NULL DEFAULT 100 CHECK (priority >= 0 AND priority <= 100000),
  notes text NOT NULL DEFAULT '',
  created_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, pattern)
);
CREATE UNIQUE INDEX IF NOT EXISTS remote_domains_default_uq
  ON public.remote_domains (tenant_id) WHERE is_default;
CREATE INDEX IF NOT EXISTS remote_domains_tenant_priority_idx
  ON public.remote_domains (tenant_id, priority, pattern);

INSERT INTO public.remote_domains (tenant_id, name, pattern, is_default, priority)
SELECT id, 'All remote domains', '*', true, 100000 FROM public.tenants
ON CONFLICT (tenant_id, pattern) DO NOTHING;

-- One row per tenant. The API validates the numeric ranges again; the CHECK
-- constraints protect against direct database writes.
CREATE TABLE IF NOT EXISTS public.tenant_mail_flow_settings (
  tenant_id uuid PRIMARY KEY REFERENCES public.tenants(id) ON DELETE CASCADE,
  plus_addressing boolean NOT NULL DEFAULT true,
  send_from_aliases boolean NOT NULL DEFAULT true,
  smtp_auth boolean NOT NULL DEFAULT true,
  reply_all_protection boolean NOT NULL DEFAULT true,
  reply_all_min_recipients integer NOT NULL DEFAULT 2500
    CHECK (reply_all_min_recipients BETWEEN 1000 AND 5000),
  reply_all_min_messages integer NOT NULL DEFAULT 10
    CHECK (reply_all_min_messages BETWEEN 2 AND 20),
  reply_all_block_hours integer NOT NULL DEFAULT 6
    CHECK (reply_all_block_hours BETWEEN 1 AND 24),
  message_recall boolean NOT NULL DEFAULT true,
  recall_allow_read boolean NOT NULL DEFAULT true,
  recall_alerts boolean NOT NULL DEFAULT true,
  recall_alert_scope text NOT NULL DEFAULT 'all'
    CHECK (recall_alert_scope IN ('all', 'read')),
  recall_max_age_seconds integer NOT NULL DEFAULT 31536000
    CHECK (recall_max_age_seconds BETWEEN 0 AND 31536000),
  updated_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO public.tenant_mail_flow_settings (tenant_id)
SELECT id FROM public.tenants
ON CONFLICT (tenant_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS public.mail_flow_reply_all_events (
  id bigserial PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  sender_domain text NOT NULL,
  sender text NOT NULL DEFAULT '',
  queue_id text NOT NULL DEFAULT '',
  recipient_count integer NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS mail_flow_reply_all_events_window_idx
  ON public.mail_flow_reply_all_events (tenant_id, sender_domain, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS mail_flow_reply_all_events_queue_uq
  ON public.mail_flow_reply_all_events (tenant_id, sender_domain, queue_id)
  WHERE queue_id <> '';

CREATE TABLE IF NOT EXISTS public.mail_flow_blocks (
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  sender_domain text NOT NULL,
  blocked_until timestamptz NOT NULL,
  reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, sender_domain)
);

-- One recall attempt per sent message. Per-recipient outcomes are kept in the
-- JSON payload so the sender can see exactly what happened without guessing.
CREATE TABLE IF NOT EXISTS public.message_recalls (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  sender_user_id uuid NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
  outbox_id text NOT NULL DEFAULT '',
  message_id text NOT NULL DEFAULT '',
  subject text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'complete'
    CHECK (status IN ('complete', 'partial', 'rejected')),
  recipients jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS message_recalls_sender_time_idx
  ON public.message_recalls (sender_user_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS message_recalls_message_uq
  ON public.message_recalls (tenant_id, sender_user_id, message_id)
  WHERE message_id <> '';

GRANT SELECT, INSERT, UPDATE, DELETE ON public.remote_domains TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.tenant_mail_flow_settings TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_flow_reply_all_events TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_flow_blocks TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.message_recalls TO a8m_app;
GRANT USAGE, SELECT ON SEQUENCE public.mail_flow_reply_all_events_id_seq TO a8m_app;

GRANT SELECT ON public.remote_domains TO a8m_mail;
GRANT SELECT ON public.tenant_mail_flow_settings TO a8m_mail;
GRANT SELECT ON public.mail_connectors TO a8m_mail;
GRANT SELECT ON public.remote_domains TO alt8mail_control;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.tenant_mail_flow_settings TO alt8mail_control;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_flow_reply_all_events TO alt8mail_control;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.mail_flow_blocks TO alt8mail_control;
GRANT USAGE, SELECT ON SEQUENCE public.mail_flow_reply_all_events_id_seq TO alt8mail_control;

CREATE OR REPLACE FUNCTION public.seed_tenant_mailflow_settings()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO public.tenant_mail_flow_settings (tenant_id) VALUES (NEW.id)
  ON CONFLICT (tenant_id) DO NOTHING;
  INSERT INTO public.remote_domains (tenant_id, name, pattern, is_default, priority)
  VALUES (NEW.id, 'All remote domains', '*', true, 100000)
  ON CONFLICT (tenant_id, pattern) DO NOTHING;
  RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS tenants_seed_mailflow ON public.tenants;
CREATE TRIGGER tenants_seed_mailflow
  AFTER INSERT ON public.tenants
  FOR EACH ROW EXECUTE FUNCTION public.seed_tenant_mailflow_settings();

INSERT INTO schema_migrations (version) VALUES ('0125_domain_remote_mailflow')
ON CONFLICT (version) DO NOTHING;

COMMIT;
