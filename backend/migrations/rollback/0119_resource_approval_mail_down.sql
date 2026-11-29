-- Roll back the resource approval mail outbox.
BEGIN;

DROP TABLE IF EXISTS public.resource_approval_mail_queue;

DELETE FROM schema_migrations WHERE version = '0119_resource_approval_mail';

COMMIT;
