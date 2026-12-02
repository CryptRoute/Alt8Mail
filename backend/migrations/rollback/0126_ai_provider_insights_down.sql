BEGIN;
DROP TABLE IF EXISTS public.ai_usage_events;
ALTER TABLE public.tenant_ai_settings DROP COLUMN IF EXISTS provider_label;
ALTER TABLE public.tenant_ai_settings DROP CONSTRAINT IF EXISTS tenant_ai_settings_provider_check;
ALTER TABLE public.tenant_ai_settings
  ADD CONSTRAINT tenant_ai_settings_provider_check CHECK (provider IN ('openai', 'anthropic'));
DELETE FROM schema_migrations WHERE version = '0126_ai_provider_insights';
COMMIT;
