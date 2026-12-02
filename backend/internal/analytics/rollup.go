package analytics

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	rollupAdvisoryLock    int64 = 0x4C454E53
	retentionAdvisoryLock int64 = 0x4C454E54
	backfillAdvisoryLock  int64 = 0x4C454E55
	rollupInterval              = time.Minute
	retentionInterval           = time.Hour
	rollupLookback              = 6 * time.Hour
	dailyLookback               = 3 * 24 * time.Hour
	communityRawDays            = 7
	paidRawDays                 = 90
	communityRollupDays         = 30
	paidRollupMonths            = 13
)

type Worker struct {
	db      *pgxpool.Pool
	logger  *slog.Logger
	emitter *Emitter
	pepper  []byte
	paid    func() bool
	once    sync.Once
}

func NewWorker(db *pgxpool.Pool, logger *slog.Logger, emitter *Emitter, pepper []byte, paid func() bool) *Worker {
	if paid == nil {
		paid = func() bool { return false }
	}
	return &Worker{db: db, logger: logger, emitter: emitter, pepper: pepper, paid: paid}
}

// Start runs the rollup, daily, retention and backfill loops. All mutation
// phases use transaction-scoped advisory locks so both the system and admin
// processes can start the worker safely.
func (w *Worker) Start(ctx context.Context) {
	if w == nil || w.db == nil {
		return
	}
	w.once.Do(func() {
		go w.run(ctx)
	})
}

func (w *Worker) run(ctx context.Context) {
	w.runOnce(ctx)
	rollupTicker := time.NewTicker(rollupInterval)
	defer rollupTicker.Stop()
	retentionTicker := time.NewTicker(retentionInterval)
	defer retentionTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-rollupTicker.C:
			w.runOnce(ctx)
		case <-retentionTicker.C:
			w.runRetention(ctx)
		}
	}
}

func (w *Worker) runOnce(ctx context.Context) {
	if err := w.EnsurePartitions(ctx); err != nil && w.logger != nil {
		w.logger.Warn("analytics partition maintenance failed", "err", err)
	}
	if err := w.RollupHours(ctx, time.Now().UTC().Add(-rollupLookback), time.Now().UTC()); err != nil && w.logger != nil {
		w.logger.Warn("analytics hourly rollup failed", "err", err)
	}
	if err := w.RollupDays(ctx, time.Now().UTC().Add(-dailyLookback), time.Now().UTC()); err != nil && w.logger != nil {
		w.logger.Warn("analytics daily rollup failed", "err", err)
	}
	w.runRetention(ctx)
	if err := w.Backfill(ctx); err != nil && w.logger != nil {
		w.logger.Warn("analytics backfill failed", "err", err)
	}
}

func (w *Worker) EnsurePartitions(ctx context.Context) error {
	if w.db == nil {
		return errors.New("analytics worker has no database")
	}
	start := time.Now().UTC().AddDate(0, -2, 0)
	start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := ensurePartitions(ctx, tx, "analytics_events", start, 16, false); err != nil {
		return err
	}
	if err := ensurePartitions(ctx, tx, "analytics_hourly", start, 16, false); err != nil {
		return err
	}
	if err := ensurePartitions(ctx, tx, "analytics_daily", start, 16, true); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ensurePartitions(ctx context.Context, tx pgx.Tx, parent string, start time.Time, months int, dateColumn bool) error {
	for i := 0; i < months; i++ {
		partStart := start.AddDate(0, i, 0)
		partEnd := partStart.AddDate(0, 1, 0)
		table := "public." + parent + "_p" + partStart.Format("200601")
		var sql string
		if dateColumn {
			sql = fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s PARTITION OF public.%s FOR VALUES FROM ('%s') TO ('%s')",
				table, parent, partStart.Format("2006-01-02"), partEnd.Format("2006-01-02"))
		} else {
			sql = fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s PARTITION OF public.%s FOR VALUES FROM ('%s') TO ('%s')",
				table, parent, partStart.Format("2006-01-02 00:00:00+00"), partEnd.Format("2006-01-02 00:00:00+00"))
		}
		if _, err := tx.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}

// RollupHours rebuilds hourly buckets in [from, to). Late events are caught by
// the lookback; the upsert replaces the bucket rather than adding to it.
func (w *Worker) RollupHours(ctx context.Context, from, to time.Time) error {
	if w.db == nil {
		return errors.New("analytics worker has no database")
	}
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, rollupAdvisoryLock).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return nil
	}
	rows, err := tx.Query(ctx, hourlyAggregateSQL, from.Truncate(time.Hour), to.Truncate(time.Hour).Add(time.Hour))
	if err != nil {
		return err
	}
	rollups := []hourlyRollup{}
	for rows.Next() {
		var bucket time.Time
		var eventClass, eventType, tenantID string
		var domain, feature, plan, actorHash, orgUnit, model, provider, queue, endpoint, service, severity, outcome string
		var count, errorCount, blockedCount, bytesSum, costSum, sampleCount int64
		var valueSum, valueSqSum float64
		var valueMin, valueMax *float64
		var firstAt, lastAt time.Time
		if err := rows.Scan(&bucket, &eventClass, &eventType, &tenantID, &domain, &feature, &plan, &actorHash,
			&orgUnit, &model, &provider, &queue, &endpoint, &service, &severity, &outcome,
			&count, &errorCount, &blockedCount, &valueSum, &valueMin, &valueMax, &valueSqSum,
			&bytesSum, &costSum, &sampleCount, &firstAt, &lastAt); err != nil {
			return err
		}
		dims := map[string]string{}
		addDim(dims, "domain", strings.ToLower(domain))
		addDim(dims, "feature", feature)
		addDim(dims, "plan", plan)
		addDim(dims, "actor", actorHash)
		addDim(dims, "orgUnit", orgUnit)
		addDim(dims, "model", model)
		addDim(dims, "provider", provider)
		addDim(dims, "queue", queue)
		addDim(dims, "endpoint", endpoint)
		addDim(dims, "service", service)
		addDim(dims, "severity", severity)
		addDim(dims, "outcome", outcome)
		dimHash := hashDims(dims)
		rollups = append(rollups, hourlyRollup{
			BucketStart: bucket, TenantID: tenantID, EventClass: eventClass, EventType: eventType,
			MetricKey: eventType, DimHash: dimHash, Dims: dims, ActorHash: actorHash,
			Count: count, ErrorCount: errorCount, BlockedCount: blockedCount,
			ValueSum: valueSum, ValueMin: valueMin, ValueMax: valueMax, ValueSqSum: valueSqSum,
			BytesSum: bytesSum, CostMicrosSum: costSum, SampleCount: sampleCount,
			FirstAt: firstAt, LastAt: lastAt,
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, rollup := range rollups {
		if err := upsertHourly(ctx, tx, rollup); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func addDim(dims map[string]string, key, value string) {
	value = strings.TrimSpace(value)
	if value != "" {
		dims[key] = value
	}
}

func hashDims(dims map[string]string) []byte {
	event := Event{Attributes: map[string]string{}}
	for key, value := range dims {
		switch key {
		case "domain":
			event.Domain = value
		case "feature":
			event.FeatureKey = value
		case "plan":
			event.PlanKey = value
		case "severity":
			event.Severity = Severity(value)
		case "outcome":
			event.Outcome = Outcome(value)
		case "actor":
			event.ActorEmailHash = value
		case "queue":
			event.QueueID = value
		default:
			event.Attributes[key] = value
		}
	}
	_, hash := BuildDims(event, nil)
	return hash
}

type hourlyRollup struct {
	BucketStart   time.Time
	TenantID      string
	EventClass    string
	EventType     string
	MetricKey     string
	DimHash       []byte
	Dims          map[string]string
	ActorHash     string
	Count         int64
	ErrorCount    int64
	BlockedCount  int64
	ValueSum      float64
	ValueMin      *float64
	ValueMax      *float64
	ValueSqSum    float64
	BytesSum      int64
	CostMicrosSum int64
	SampleCount   int64
	FirstAt       time.Time
	LastAt        time.Time
}

func upsertHourly(ctx context.Context, tx pgx.Tx, row hourlyRollup) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO public.analytics_hourly (
			bucket_start, tenant_id, event_class, event_type, metric_key, dim_hash, dims, actor_hash,
			count, error_count, blocked_count, value_sum, value_min, value_max, value_sq_sum,
			bytes_sum, cost_micros_sum, sample_count, first_at, last_at
		) VALUES ($1,$2::uuid,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		ON CONFLICT (tenant_id, bucket_start, event_class, event_type, metric_key, dim_hash)
		DO UPDATE SET dims=EXCLUDED.dims, actor_hash=EXCLUDED.actor_hash,
			count=EXCLUDED.count, error_count=EXCLUDED.error_count, blocked_count=EXCLUDED.blocked_count,
			value_sum=EXCLUDED.value_sum, value_min=EXCLUDED.value_min, value_max=EXCLUDED.value_max,
			value_sq_sum=EXCLUDED.value_sq_sum, bytes_sum=EXCLUDED.bytes_sum,
			cost_micros_sum=EXCLUDED.cost_micros_sum, sample_count=EXCLUDED.sample_count,
			first_at=EXCLUDED.first_at, last_at=EXCLUDED.last_at
	`, row.BucketStart, row.TenantID, row.EventClass, row.EventType, row.MetricKey, row.DimHash,
		mustJSON(row.Dims), row.ActorHash, row.Count, row.ErrorCount, row.BlockedCount,
		row.ValueSum, row.ValueMin, row.ValueMax, row.ValueSqSum, row.BytesSum,
		row.CostMicrosSum, row.SampleCount, row.FirstAt, row.LastAt)
	return err
}

func mustJSON(value map[string]string) []byte {
	if len(value) == 0 {
		return []byte(`{}`)
	}
	return Event{Attributes: value}.AttributesJSON()
}

// RollupDays rebuilds daily buckets from hourly rollups.
func (w *Worker) RollupDays(ctx context.Context, from, to time.Time) error {
	if w.db == nil {
		return errors.New("analytics worker has no database")
	}
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	_, err = tx.Exec(ctx, `
		INSERT INTO public.analytics_daily (
			bucket_start, tenant_id, event_class, event_type, metric_key, dim_hash, dims, actor_hash,
			count, error_count, blocked_count, value_sum, value_min, value_max, value_sq_sum,
			bytes_sum, cost_micros_sum, sample_count, first_at, last_at
		)
		SELECT (bucket_start AT TIME ZONE 'UTC')::date, tenant_id, event_class, event_type, metric_key, dim_hash, dims, actor_hash,
			sum(count), sum(error_count), sum(blocked_count), sum(value_sum), min(value_min), max(value_max),
			sum(value_sq_sum), sum(bytes_sum), sum(cost_micros_sum), sum(sample_count),
			min(first_at), max(last_at)
		FROM public.analytics_hourly
		WHERE bucket_start >= $1 AND bucket_start < $2
		GROUP BY (bucket_start AT TIME ZONE 'UTC')::date, tenant_id, event_class, event_type, metric_key, dim_hash, dims, actor_hash
		ON CONFLICT (tenant_id, bucket_start, event_class, event_type, metric_key, dim_hash)
		DO UPDATE SET dims=EXCLUDED.dims, actor_hash=EXCLUDED.actor_hash,
			count=EXCLUDED.count, error_count=EXCLUDED.error_count, blocked_count=EXCLUDED.blocked_count,
			value_sum=EXCLUDED.value_sum, value_min=EXCLUDED.value_min, value_max=EXCLUDED.value_max,
			value_sq_sum=EXCLUDED.value_sq_sum, bytes_sum=EXCLUDED.bytes_sum,
			cost_micros_sum=EXCLUDED.cost_micros_sum, sample_count=EXCLUDED.sample_count,
			first_at=EXCLUDED.first_at, last_at=EXCLUDED.last_at
	`, start, end)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const hourlyAggregateSQL = `
SELECT date_trunc('hour', occurred_at, 'UTC') AS bucket,
       event_class, event_type,
       COALESCE(tenant_id::text, ''),
       COALESCE(domain::text, ''),
       COALESCE(feature_key, ''),
       COALESCE(plan_key, ''),
       COALESCE(actor_email_hash, ''),
       COALESCE(attributes->>'orgUnit', ''),
       COALESCE(attributes->>'model', ''),
       COALESCE(attributes->>'provider', ''),
       COALESCE(attributes->>'queue', ''),
       COALESCE(attributes->>'endpoint', ''),
       COALESCE(attributes->>'service', ''),
       COALESCE(severity, ''),
       COALESCE(outcome, ''),
       count(*)::bigint,
       count(*) FILTER (WHERE outcome = 'failure')::bigint,
       count(*) FILTER (WHERE outcome = 'blocked')::bigint,
       COALESCE(sum(value_num), 0)::double precision,
       min(value_num)::double precision,
       max(value_num)::double precision,
       COALESCE(sum(value_num * value_num), 0)::double precision,
       COALESCE(sum(bytes), 0)::bigint,
       COALESCE(sum(cost_micros), 0)::bigint,
       count(*)::bigint,
       min(occurred_at), max(occurred_at)
FROM public.analytics_events
WHERE occurred_at >= $1 AND occurred_at < $2 AND tenant_id IS NOT NULL
GROUP BY 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16
ORDER BY 1
`
