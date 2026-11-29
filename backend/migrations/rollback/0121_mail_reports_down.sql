-- Roll back Mail reports 1.0.
BEGIN;

UPDATE public.admin_roles
SET permissions = array_remove(array_remove(permissions, 'reports.read'), 'reports.run')
WHERE is_system = true AND lower(name) = 'security administrator';

UPDATE public.admin_roles
SET permissions = array_remove(permissions, 'reports.read')
WHERE is_system = true AND lower(name) = 'auditor';

REVOKE SELECT ON control.outbound_attempts FROM a8m_app;

DROP TABLE IF EXISTS public.mail_report_schedules;
DROP TABLE IF EXISTS public.mail_report_runs;

DELETE FROM schema_migrations WHERE version = '0121_mail_reports';

COMMIT;
