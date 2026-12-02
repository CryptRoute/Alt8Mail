-- Alt8Mail Lens foundation: canonical append-only analytics events, hourly and
-- daily rollups, partition maintenance metadata and idempotency keys.
--
-- Raw events are monthly partitions. The application role may insert and read,
-- but cannot update or delete row data; retention drops detached partitions.
BEGIN;

CREATE TABLE IF NOT EXISTS public.analytics_meta (
  key text PRIMARY KEY,
  value jsonb NOT NULL DEFAULT '{}'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.analytics_event_keys (
  source_system text NOT NULL,
  source_id text NOT NULL,
  event_type text NOT NULL,
  occurred_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (source_system, source_id, event_type)
);
CREATE INDEX IF NOT EXISTS analytics_event_keys_occurred_idx
  ON public.analytics_event_keys (occurred_at);

CREATE TABLE IF NOT EXISTS public.analytics_events (
  occurred_at        timestamptz      NOT NULL,
  id                 bigint           GENERATED ALWAYS AS IDENTITY,
  tenant_id          uuid             NULL,
  event_class        text             NOT NULL,
  event_type         text             NOT NULL,
  source_system      text             NOT NULL,
  source_id          text             NULL,
  correlation_id     uuid             NULL,
  correlation_source text             NULL,
  severity           text             NOT NULL,
  outcome            text             NOT NULL,
  actor_kind         text             NOT NULL,
  actor_id           text             NULL,
  actor_email_hash   text             NULL,
  subject_kind       text             NULL,
  subject_id         text             NULL,
  domain             citext           NULL,
  mailbox            citext           NULL,
  message_id         text             NULL,
  queue_id           text             NULL,
  ip                 inet             NULL,
  user_agent         text             NULL,
  feature_key        text             NULL,
  plan_key           text             NULL,
  unit               text             NULL,
  value_num          double precision NULL,
  value_int          bigint           NULL,
  cost_micros        bigint           NULL,
  duration_ms        integer          NULL,
  bytes              bigint           NULL,
  sample_rate        numeric(5,4)     NOT NULL DEFAULT 1.0000,
  attributes         jsonb            NOT NULL DEFAULT '{}'::jsonb,
  schema_version     smallint         NOT NULL DEFAULT 1,
  ingested_at        timestamptz      NOT NULL DEFAULT now(),
  PRIMARY KEY (occurred_at, id),
  CONSTRAINT analytics_events_class_check CHECK (event_class IN (
    'mail','security','admin','ai','addon','storage','auth','host','ops','report'
  )),
  CONSTRAINT analytics_events_severity_check CHECK (severity IN (
    'info','low','medium','high','critical'
  )),
  CONSTRAINT analytics_events_outcome_check CHECK (outcome IN (
    'success','failure','blocked','deferred','unknown'
  )),
  CONSTRAINT analytics_events_actor_check CHECK (actor_kind IN (
    'user','admin','system','service','external'
  )),
  CONSTRAINT analytics_events_tenant_check CHECK (
    tenant_id IS NOT NULL OR event_class IN ('host','storage')
  ),
  CONSTRAINT analytics_events_sample_rate_check CHECK (
    sample_rate > 0 AND sample_rate <= 1
  ),
  CONSTRAINT analytics_events_value_check CHECK (
    NOT (value_num IS NOT NULL AND value_int IS NOT NULL)
  )
) PARTITION BY RANGE (occurred_at);

CREATE INDEX IF NOT EXISTS analytics_events_tenant_time_idx
  ON public.analytics_events (tenant_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS analytics_events_time_idx
  ON public.analytics_events (occurred_at DESC);
CREATE INDEX IF NOT EXISTS analytics_events_class_type_time_idx
  ON public.analytics_events (event_class, event_type, occurred_at DESC);
CREATE INDEX IF NOT EXISTS analytics_events_correlation_idx
  ON public.analytics_events (correlation_id, occurred_at DESC)
  WHERE correlation_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS analytics_events_domain_time_idx
  ON public.analytics_events (tenant_id, domain, occurred_at DESC);
CREATE INDEX IF NOT EXISTS analytics_events_source_idx
  ON public.analytics_events (source_system, source_id, event_type)
  WHERE source_id IS NOT NULL AND source_id <> '';

CREATE OR REPLACE FUNCTION public.analytics_events_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'analytics_events is append-only';
END;
$$;

DROP TRIGGER IF EXISTS analytics_events_append_only ON public.analytics_events;
CREATE TRIGGER analytics_events_append_only
  BEFORE UPDATE OR DELETE ON public.analytics_events
  FOR EACH ROW EXECUTE FUNCTION public.analytics_events_append_only();

CREATE TABLE IF NOT EXISTS public.analytics_hourly (
  bucket_start    timestamptz      NOT NULL,
  tenant_id       uuid             NOT NULL,
  event_class     text             NOT NULL,
  event_type      text             NOT NULL,
  metric_key      text             NOT NULL,
  dim_hash        bytea            NOT NULL,
  dims            jsonb            NOT NULL DEFAULT '{}'::jsonb,
  actor_hash      text             NULL,
  count           bigint           NOT NULL DEFAULT 0,
  error_count     bigint           NOT NULL DEFAULT 0,
  blocked_count   bigint           NOT NULL DEFAULT 0,
  value_sum       double precision NOT NULL DEFAULT 0,
  value_min       double precision NULL,
  value_max       double precision NULL,
  value_sq_sum    double precision NOT NULL DEFAULT 0,
  bytes_sum       bigint           NOT NULL DEFAULT 0,
  cost_micros_sum bigint           NOT NULL DEFAULT 0,
  sample_count    bigint           NOT NULL DEFAULT 0,
  first_at        timestamptz      NOT NULL,
  last_at         timestamptz      NOT NULL,
  PRIMARY KEY (tenant_id, bucket_start, event_class, event_type, metric_key, dim_hash)
) PARTITION BY RANGE (bucket_start);

CREATE TABLE IF NOT EXISTS public.analytics_daily (
  bucket_start    date             NOT NULL,
  tenant_id       uuid             NOT NULL,
  event_class     text             NOT NULL,
  event_type      text             NOT NULL,
  metric_key      text             NOT NULL,
  dim_hash        bytea            NOT NULL,
  dims            jsonb            NOT NULL DEFAULT '{}'::jsonb,
  actor_hash      text             NULL,
  count           bigint           NOT NULL DEFAULT 0,
  error_count     bigint           NOT NULL DEFAULT 0,
  blocked_count   bigint           NOT NULL DEFAULT 0,
  value_sum       double precision NOT NULL DEFAULT 0,
  value_min       double precision NULL,
  value_max       double precision NULL,
  value_sq_sum    double precision NOT NULL DEFAULT 0,
  bytes_sum       bigint           NOT NULL DEFAULT 0,
  cost_micros_sum bigint           NOT NULL DEFAULT 0,
  sample_count    bigint           NOT NULL DEFAULT 0,
  first_at        timestamptz      NOT NULL,
  last_at         timestamptz      NOT NULL,
  PRIMARY KEY (tenant_id, bucket_start, event_class, event_type, metric_key, dim_hash)
) PARTITION BY RANGE (bucket_start);

CREATE INDEX IF NOT EXISTS analytics_hourly_tenant_metric_idx
  ON public.analytics_hourly (tenant_id, event_class, event_type, bucket_start DESC);
CREATE INDEX IF NOT EXISTS analytics_daily_tenant_metric_idx
  ON public.analytics_daily (tenant_id, event_class, event_type, bucket_start DESC);

DO $$
DECLARE
  start_month date := date_trunc('month', now() - interval '2 months')::date;
  part_start date;
  part_end date;
  i integer;
BEGIN
  FOR i IN 0..15 LOOP
    part_start := (start_month + (i || ' months')::interval)::date;
    part_end := (part_start + interval '1 month')::date;
    EXECUTE format(
      'CREATE TABLE IF NOT EXISTS public.analytics_events_p%s PARTITION OF public.analytics_events FOR VALUES FROM (%L) TO (%L)',
      to_char(part_start, 'YYYYMM'),
      (part_start::timestamp AT TIME ZONE 'UTC'),
      (part_end::timestamp AT TIME ZONE 'UTC')
    );
    EXECUTE format(
      'CREATE TABLE IF NOT EXISTS public.analytics_hourly_p%s PARTITION OF public.analytics_hourly FOR VALUES FROM (%L) TO (%L)',
      to_char(part_start, 'YYYYMM'),
      (part_start::timestamp AT TIME ZONE 'UTC'),
      (part_end::timestamp AT TIME ZONE 'UTC')
    );
    EXECUTE format(
      'CREATE TABLE IF NOT EXISTS public.analytics_daily_p%s PARTITION OF public.analytics_daily FOR VALUES FROM (%L) TO (%L)',
      to_char(part_start, 'YYYYMM'), part_start, part_end
    );
  END LOOP;
END;
$$;

GRANT SELECT, INSERT ON public.analytics_events TO a8m_app;
GRANT SELECT, INSERT, DELETE ON public.analytics_event_keys TO a8m_app;
GRANT SELECT, INSERT, UPDATE ON public.analytics_meta TO a8m_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.analytics_hourly, public.analytics_daily TO a8m_app;
GRANT USAGE, SELECT ON SEQUENCE public.analytics_events_id_seq TO a8m_app;

-- The System Control service runs as a separate database role and emits
-- host.* and mail.* events. Grant the same analytics access when that role
-- exists; community installs that do not separate Control are unaffected.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'alt8mail_control') THEN
    GRANT SELECT, INSERT ON public.analytics_events TO alt8mail_control;
    GRANT SELECT, INSERT, DELETE ON public.analytics_event_keys TO alt8mail_control;
    GRANT SELECT, INSERT, UPDATE ON public.analytics_meta TO alt8mail_control;
    GRANT SELECT, INSERT, UPDATE, DELETE ON public.analytics_hourly, public.analytics_daily TO alt8mail_control;
    GRANT USAGE, SELECT ON SEQUENCE public.analytics_events_id_seq TO alt8mail_control;
  END IF;
END;
$$;

INSERT INTO schema_migrations (version) VALUES ('0128_analytics_foundation')
ON CONFLICT (version) DO NOTHING;

COMMIT;
