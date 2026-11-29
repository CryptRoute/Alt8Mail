-- Durable outbox for resource approval emails. Notification rows are written
-- inside the calendar transaction; this worker sends them after commit.
BEGIN;

CREATE TABLE IF NOT EXISTS public.resource_approval_mail_queue (
  id text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
  event_id text REFERENCES public.calendar_events(id) ON DELETE CASCADE,
  resource_id text REFERENCES public.calendar_resources(id) ON DELETE CASCADE,
  resource_name text NOT NULL DEFAULT '',
  actor_user_id uuid REFERENCES public.users(id) ON DELETE SET NULL,
  attempts integer NOT NULL DEFAULT 0,
  last_attempt_at timestamptz,
  sent_at timestamptz,
  last_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, event_id, resource_id)
);

CREATE INDEX IF NOT EXISTS resource_approval_mail_queue_pending_idx
  ON public.resource_approval_mail_queue (created_at)
  WHERE sent_at IS NULL;

GRANT SELECT, INSERT, UPDATE, DELETE ON public.resource_approval_mail_queue TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0119_resource_approval_mail')
ON CONFLICT (version) DO NOTHING;

COMMIT;
