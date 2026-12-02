BEGIN;
DROP TABLE IF EXISTS public.analytics_daily CASCADE;
DROP TABLE IF EXISTS public.analytics_hourly CASCADE;
DROP TABLE IF EXISTS public.analytics_events CASCADE;
DROP FUNCTION IF EXISTS public.analytics_events_append_only();
DROP TABLE IF EXISTS public.analytics_event_keys;
DROP TABLE IF EXISTS public.analytics_meta;
DELETE FROM schema_migrations WHERE version = '0128_analytics_foundation';
COMMIT;
