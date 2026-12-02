package analytics

import (
	"context"
	"encoding/json"
	"time"
)

type PartitionHealth struct {
	Parent  string `json:"parent"`
	Name    string `json:"name"`
	Month   string `json:"month"`
	Current bool   `json:"current"`
}

type Health struct {
	EventCount24h    int64             `json:"eventCount24h"`
	LastEventAt      *time.Time        `json:"lastEventAt,omitempty"`
	LastHourlyBucket *time.Time        `json:"lastHourlyBucket,omitempty"`
	HourlyLagSeconds int64             `json:"hourlyLagSeconds"`
	BackfillState    string            `json:"backfillState"`
	BackfillError    string            `json:"backfillError,omitempty"`
	DroppedEvents    int64             `json:"droppedEvents"`
	Partitions       []PartitionHealth `json:"partitions"`
}

func (w *Worker) Health(ctx context.Context) (Health, error) {
	health := Health{DroppedEvents: w.emitter.Dropped()}
	var lastEvent *time.Time
	if err := w.db.QueryRow(ctx, `
		SELECT count(*), max(occurred_at) FROM public.analytics_events
		WHERE occurred_at > now() - interval '24 hours'
	`).Scan(&health.EventCount24h, &lastEvent); err != nil {
		return health, err
	}
	health.LastEventAt = lastEvent
	var lastHour *time.Time
	if err := w.db.QueryRow(ctx, `SELECT max(bucket_start) FROM public.analytics_hourly`).Scan(&lastHour); err != nil {
		return health, err
	}
	health.LastHourlyBucket = lastHour
	if lastHour != nil {
		lag := time.Since(lastHour.UTC()).Seconds()
		if lag > 0 {
			health.HourlyLagSeconds = int64(lag)
		}
	}
	var raw []byte
	if err := w.db.QueryRow(ctx, `SELECT value FROM public.analytics_meta WHERE key=$1`, backfillKey).Scan(&raw); err == nil {
		var meta struct {
			State string `json:"state"`
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &meta)
		health.BackfillState = meta.State
		health.BackfillError = meta.Error
	}
	rows, err := w.db.Query(ctx, `
		SELECT p.relname, c.relname
		FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid
		JOIN pg_class p ON p.oid = i.inhparent
		WHERE p.relname IN ('analytics_events','analytics_hourly','analytics_daily')
		ORDER BY p.relname, c.relname
	`)
	if err != nil {
		return health, err
	}
	defer rows.Close()
	currentMonth := time.Now().UTC().Format("200601")
	for rows.Next() {
		var parent, name string
		if err := rows.Scan(&parent, &name); err != nil {
			continue
		}
		month := ""
		if match := partitionSuffix.FindStringSubmatch(name); len(match) == 2 {
			month = match[1]
		}
		health.Partitions = append(health.Partitions, PartitionHealth{
			Parent: parent, Name: name, Month: month, Current: month == currentMonth,
		})
	}
	return health, rows.Err()
}
