-- Roll back Transport rules 1.0.
BEGIN;

DROP TABLE IF EXISTS public.mail_flow_rule_dry_runs;
DROP TABLE IF EXISTS public.mail_flow_rule_runs;
DROP TABLE IF EXISTS public.mail_flow_rules;

DELETE FROM schema_migrations WHERE version = '0122_mail_flow_rules';

COMMIT;
