package analytics

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var partitionSuffix = regexp.MustCompile(`_p(\d{6})$`)

func (w *Worker) runRetention(ctx context.Context) {
	if err := w.RunRetention(ctx); err != nil && w.logger != nil {
		w.logger.Warn("analytics retention failed", "err", err)
	}
}

// RunRetention drops whole monthly partitions that are older than the active
// window. Partition granularity is deliberate: row deletes are forbidden by
// the append-only trigger, and dropping a partition is atomic.
func (w *Worker) RunRetention(ctx context.Context) error {
	if w.db == nil {
		return errors.New("analytics worker has no database")
	}
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, retentionAdvisoryLock).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return nil
	}
	paid := w.paid()
	rawCutoff := time.Now().UTC().AddDate(0, 0, -communityRawDays)
	rollupCutoff := time.Now().UTC().AddDate(0, 0, -communityRollupDays)
	if paid {
		rawCutoff = time.Now().UTC().AddDate(0, 0, -paidRawDays)
		rollupCutoff = time.Now().UTC().AddDate(0, -paidRollupMonths, 0)
	}
	if err := dropPartitionsBefore(ctx, tx, "analytics_events", rawCutoff); err != nil {
		return err
	}
	if err := dropPartitionsBefore(ctx, tx, "analytics_hourly", rollupCutoff); err != nil {
		return err
	}
	if err := dropPartitionsBefore(ctx, tx, "analytics_daily", rollupCutoff); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.analytics_event_keys WHERE occurred_at < now() - interval '7 days'`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func dropPartitionsBefore(ctx context.Context, tx pgx.Tx, parent string, cutoff time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT c.relname
		FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid
		JOIN pg_class p ON p.oid = i.inhparent
		WHERE p.relname = $1 AND c.relname LIKE $2
		ORDER BY c.relname
	`, parent, parent+"_p%")
	if err != nil {
		return err
	}
	partitions := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			partitions = append(partitions, name)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, name := range partitions {
		month, ok := partitionMonth(name)
		if !ok {
			continue
		}
		partEnd := month.AddDate(0, 1, 0)
		if !partEnd.Before(cutoff) {
			continue
		}
		if err := dropPartition(ctx, tx, parent, name); err != nil {
			return err
		}
	}
	return nil
}

func partitionMonth(name string) (time.Time, bool) {
	match := partitionSuffix.FindStringSubmatch(name)
	if len(match) != 2 {
		return time.Time{}, false
	}
	value := match[1]
	year := 0
	month := 0
	if _, err := fmt.Sscanf(value, "%4d%2d", &year, &month); err != nil {
		return time.Time{}, false
	}
	if year < 2000 || month < 1 || month > 12 {
		return time.Time{}, false
	}
	return time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC), true
}

func dropPartition(ctx context.Context, tx pgx.Tx, parent, partition string) error {
	parent = strings.TrimSpace(parent)
	partition = strings.TrimSpace(partition)
	if parent == "" || partition == "" {
		return errors.New("invalid partition drop")
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`ALTER TABLE public.%s DETACH PARTITION public.%s`, pgxIdentifier(parent), pgxIdentifier(partition))); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS public.%s`, pgxIdentifier(partition)))
	return err
}

// pgxIdentifier quotes a known identifier from pg_class. The regexp guard is a
// second line of defence; callers never accept user input here.
func pgxIdentifier(value string) string {
	if !regexp.MustCompile(`^[a-z0-9_]+$`).MatchString(value) {
		return "invalid_identifier"
	}
	return value
}
