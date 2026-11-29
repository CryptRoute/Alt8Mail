-- Roll back Connectors 1.0. Control removes its generated Postfix files on the
-- next reconcile after the table disappears, but the running Postfix instance
-- keeps the last accepted configuration until then.
BEGIN;

DROP TABLE IF EXISTS control.mail_connector_state;
DROP TABLE IF EXISTS public.mail_connector_tests;
DROP TABLE IF EXISTS public.mail_connectors;

DELETE FROM schema_migrations WHERE version = '0123_mail_connectors';

COMMIT;
