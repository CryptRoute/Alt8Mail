BEGIN;

DROP TABLE IF EXISTS public.message_recalls;
DROP TABLE IF EXISTS public.mail_flow_blocks;
DROP TABLE IF EXISTS public.mail_flow_reply_all_events;
DROP TABLE IF EXISTS public.tenant_mail_flow_settings;
DROP TABLE IF EXISTS public.remote_domains;

ALTER TABLE public.mail_domains
  DROP CONSTRAINT IF EXISTS mail_domains_relay_connector_fk,
  DROP CONSTRAINT IF EXISTS mail_domains_domain_type_check,
  DROP COLUMN IF EXISTS relay_connector_id,
  DROP COLUMN IF EXISTS allow_outbound,
  DROP COLUMN IF EXISTS accept_subdomains,
  DROP COLUMN IF EXISTS domain_type;

DROP INDEX IF EXISTS public.mail_domains_relay_connector_idx;

DROP TRIGGER IF EXISTS tenants_seed_mailflow ON public.tenants;
DROP FUNCTION IF EXISTS public.seed_tenant_mailflow_settings();

DELETE FROM schema_migrations WHERE version = '0125_domain_remote_mailflow';

COMMIT;
