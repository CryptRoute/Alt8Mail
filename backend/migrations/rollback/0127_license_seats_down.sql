BEGIN;
DROP TABLE IF EXISTS public.tenant_license_seats;
DELETE FROM schema_migrations WHERE version = '0127_license_seats';
COMMIT;
