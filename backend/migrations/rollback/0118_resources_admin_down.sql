-- Roll back the Resources 1.0 administration fields.
BEGIN;

DROP TABLE IF EXISTS public.resource_booking_events;

DROP INDEX IF EXISTS public.calendar_resources_managed_idx;

ALTER TABLE public.calendar_resources
  DROP COLUMN IF EXISTS managed_by_tenant,
  DROP COLUMN IF EXISTS description,
  DROP COLUMN IF EXISTS booking_policy,
  DROP COLUMN IF EXISTS delegates_user_ids,
  DROP COLUMN IF EXISTS last_booked_at,
  DROP COLUMN IF EXISTS archived_at;

UPDATE public.admin_roles
SET permissions = array_remove(array_remove(permissions, 'resources.read'), 'resources.manage')
WHERE is_system = true AND lower(name) = 'user administrator';

UPDATE public.admin_roles
SET permissions = array_remove(permissions, 'resources.read')
WHERE is_system = true AND lower(name) = 'auditor';

DELETE FROM schema_migrations WHERE version = '0118_resources_admin';

COMMIT;
