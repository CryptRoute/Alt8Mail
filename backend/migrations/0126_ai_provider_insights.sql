-- AI provider catalog and per-request usage analytics.
BEGIN;

ALTER TABLE public.tenant_ai_settings
  DROP CONSTRAINT IF EXISTS tenant_ai_settings_provider_check;

ALTER TABLE public.tenant_ai_settings
  ADD CONSTRAINT tenant_ai_settings_provider_check
  CHECK (provider IN (
    'openai', 'anthropic', 'google', 'azure', 'deepseek', 'mistral',
    'groq', 'together', 'xai', 'openrouter', 'custom'
  ));

ALTER TABLE public.tenant_ai_settings
  ADD COLUMN IF NOT EXISTS provider_label text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS public.ai_usage_events (
  id bigserial PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES public.tenants(id) ON DELETE CASCADE,
  user_id uuid REFERENCES public.users(id) ON DELETE SET NULL,
  user_email citext NOT NULL DEFAULT '',
  domain citext NOT NULL DEFAULT '',
  provider text NOT NULL DEFAULT '',
  provider_label text NOT NULL DEFAULT '',
  model text NOT NULL DEFAULT '',
  feature text NOT NULL DEFAULT 'assistant',
  input_tokens integer NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
  output_tokens integer NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
  latency_ms integer NOT NULL DEFAULT 0 CHECK (latency_ms >= 0),
  status text NOT NULL DEFAULT 'ok' CHECK (status IN ('ok', 'error')),
  error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS ai_usage_events_tenant_time_idx
  ON public.ai_usage_events (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ai_usage_events_user_time_idx
  ON public.ai_usage_events (tenant_id, user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ai_usage_events_domain_time_idx
  ON public.ai_usage_events (tenant_id, domain, created_at DESC);
CREATE INDEX IF NOT EXISTS ai_usage_events_provider_time_idx
  ON public.ai_usage_events (tenant_id, provider, model, created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON public.ai_usage_events TO a8m_app;
GRANT USAGE, SELECT ON SEQUENCE public.ai_usage_events_id_seq TO a8m_app;

INSERT INTO schema_migrations (version) VALUES ('0126_ai_provider_insights')
ON CONFLICT (version) DO NOTHING;

COMMIT;
