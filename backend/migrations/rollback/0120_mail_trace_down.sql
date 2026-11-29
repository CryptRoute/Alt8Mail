-- Roll back Message trace 1.0.
BEGIN;

UPDATE public.admin_roles
SET permissions = array_remove(array_remove(array_remove(permissions, 'mailflow.read'), 'mailflow.trace'), 'mailflow.manage')
WHERE is_system = true AND lower(name) = 'security administrator';

UPDATE public.admin_roles
SET permissions = array_remove(permissions, 'mailflow.read')
WHERE is_system = true AND lower(name) = 'auditor';

REVOKE DELETE ON control.mail_events FROM a8m_app;

DROP TABLE IF EXISTS public.mail_trace_queries;

DROP INDEX IF EXISTS control.control_mail_events_tenant_trace_idx;
DROP INDEX IF EXISTS control.control_mail_events_tenant_queue_idx;
DROP INDEX IF EXISTS control.control_mail_events_tenant_message_idx;
DROP INDEX IF EXISTS control.control_mail_events_tenant_recipient_idx;
DROP INDEX IF EXISTS control.control_mail_events_tenant_sender_idx;
DROP INDEX IF EXISTS control.control_mail_events_tenant_time_idx;

ALTER TABLE control.mail_events
  DROP COLUMN IF EXISTS tenant_id,
  DROP COLUMN IF EXISTS client_ip,
  DROP COLUMN IF EXISTS connector_id,
  DROP COLUMN IF EXISTS rule_ids,
  DROP COLUMN IF EXISTS trace_id,
  DROP COLUMN IF EXISTS recipient_count,
  DROP COLUMN IF EXISTS auth_results;

DELETE FROM schema_migrations WHERE version = '0120_mail_trace';

COMMIT;
