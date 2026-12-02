BEGIN;

DROP TABLE IF EXISTS public.admin_tenant_grants;
DROP TABLE IF EXISTS public.admin_sso_requests;
ALTER TABLE public.admin_sessions DROP COLUMN IF EXISTS mfa_verified;

DELETE FROM schema_migrations WHERE version = '0124_admin_sso_tenant_grants';

COMMIT;
