package analytics

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultQueueSize = 2048
	defaultBatchSize = 250
	defaultFlush     = time.Second
	emitTimeout      = 200 * time.Millisecond
	insertTimeout    = 5 * time.Second
)

var ErrEmitterQueueFull = errors.New("analytics emitter queue full")

// Emitter is a bounded, best-effort writer for analytics events. It never
// blocks a mail, auth or admin request for more than emitTimeout.
type Emitter struct {
	db      *pgxpool.Pool
	logger  *slog.Logger
	pepper  []byte
	queue   chan Event
	started atomic.Bool
	once    sync.Once
	dropped atomic.Int64
	wg      sync.WaitGroup
}

func NewEmitter(db *pgxpool.Pool, logger *slog.Logger, configSecret string) *Emitter {
	pepper := sha256.Sum256([]byte("alt8mail-analytics\x00" + configSecret))
	return &Emitter{db: db, logger: logger, pepper: pepper[:]}
}

// Start launches the batch writer. Calling Start more than once is harmless.
func (e *Emitter) Start(ctx context.Context) {
	if e == nil {
		return
	}
	e.once.Do(func() {
		e.queue = make(chan Event, defaultQueueSize)
		e.started.Store(true)
		e.wg.Add(1)
		go e.loop(ctx)
	})
}

func (e *Emitter) loop(ctx context.Context) {
	defer e.wg.Done()
	ticker := time.NewTicker(defaultFlush)
	defer ticker.Stop()
	batch := make([]Event, 0, defaultBatchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		events := append([]Event(nil), batch...)
		batch = batch[:0]
		flushCtx, cancel := context.WithTimeout(context.Background(), insertTimeout)
		defer cancel()
		if err := e.EmitBatch(flushCtx, events); err != nil {
			e.dropped.Add(int64(len(events)))
			if e.logger != nil {
				e.logger.Warn("analytics event batch failed", "count", len(events), "err", err)
			}
		}
	}
	for {
		select {
		case <-ctx.Done():
			for {
				select {
				case event := <-e.queue:
					batch = append(batch, event)
				default:
					flush()
					return
				}
			}
		case <-ticker.C:
			flush()
		case event, ok := <-e.queue:
			if !ok {
				flush()
				return
			}
			batch = append(batch, event)
			if len(batch) >= defaultBatchSize {
				flush()
			}
		}
	}
}

// Emit queues an event. Before Start it falls back to a synchronous write so
// unit tests and command modes behave predictably.
func (e *Emitter) Emit(ctx context.Context, event Event) error {
	if e == nil {
		return nil
	}
	if err := event.Validate(); err != nil {
		return err
	}
	event = e.prepare(event)
	if !e.started.Load() {
		writeCtx, cancel := context.WithTimeout(ctx, emitTimeout)
		defer cancel()
		return e.EmitBatch(writeCtx, []Event{event})
	}
	select {
	case e.queue <- event:
		return nil
	default:
		e.dropped.Add(1)
		return ErrEmitterQueueFull
	}
}

// EmitBatch validates and writes events synchronously. It is used by the
// backfill and by the emitter worker; duplicate source keys are ignored.
func (e *Emitter) EmitBatch(ctx context.Context, events []Event) error {
	if e == nil || len(events) == 0 {
		return nil
	}
	if e.db == nil {
		return errors.New("analytics emitter has no database")
	}
	prepared := make([]Event, 0, len(events))
	for _, event := range events {
		if err := event.Validate(); err != nil {
			return err
		}
		prepared = append(prepared, e.prepare(event))
	}
	tx, err := e.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	batch := &pgx.Batch{}
	for _, event := range prepared {
		batch.Queue(eventInsertSQL,
			event.OccurredAt, nullableUUID(event.TenantID), string(event.EventClass), event.EventType,
			event.SourceSystem, event.SourceID, nullableUUID(event.CorrelationID),
			nullableString(event.CorrelationSource), string(event.Severity), string(event.Outcome),
			string(event.ActorKind), nullableString(event.ActorID), nullableString(event.ActorEmailHash),
			nullableString(event.SubjectKind), nullableString(event.SubjectID), nullableString(event.Domain),
			nullableString(event.Mailbox), nullableString(event.MessageID), nullableString(event.QueueID),
			nullableString(event.IP), nullableString(event.UserAgent), nullableString(event.FeatureKey),
			nullableString(event.PlanKey), nullableString(event.Unit), event.ValueNum, event.ValueInt,
			event.CostMicros, event.DurationMS, event.Bytes, event.SampleRate, event.AttributesJSON(),
		)
	}
	results := tx.SendBatch(ctx, batch)
	for range prepared {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			return err
		}
	}
	if err := results.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *Emitter) prepare(event Event) Event {
	if event.SampleRate == 0 {
		event.SampleRate = 1
	}
	email := strings.ToLower(strings.TrimSpace(event.ActorEmail))
	if email != "" {
		sum := sha256.Sum256(append(append([]byte(nil), e.pepper...), []byte(email)...))
		event.ActorEmailHash = hex.EncodeToString(sum[:])
	}
	return event
}

func (e *Emitter) Dropped() int64 {
	if e == nil {
		return 0
	}
	return e.dropped.Load()
}

func (e *Emitter) Pepper() []byte {
	if e == nil {
		return nil
	}
	return e.pepper
}

// AttributesJSON is the single JSON encoder for event attributes. It uses a
// typed string map, never an interface{} payload.
func (e Event) AttributesJSON() []byte {
	if len(e.Attributes) == 0 {
		return []byte(`{}`)
	}
	raw, err := json.Marshal(e.Attributes)
	if err != nil {
		return []byte(`{}`)
	}
	return raw
}

const eventInsertSQL = `
WITH dedupe AS (
  INSERT INTO public.analytics_event_keys (source_system, source_id, event_type, occurred_at)
  SELECT $5, $6, $4, $1
  WHERE $6 <> ''
  ON CONFLICT (source_system, source_id, event_type) DO NOTHING
  RETURNING 1
)
INSERT INTO public.analytics_events (
  occurred_at, tenant_id, event_class, event_type, source_system, source_id,
  correlation_id, correlation_source, severity, outcome, actor_kind, actor_id,
  actor_email_hash, subject_kind, subject_id, domain, mailbox, message_id,
  queue_id, ip, user_agent, feature_key, plan_key, unit, value_num, value_int,
  cost_micros, duration_ms, bytes, sample_rate, attributes
)
SELECT $1, $2::uuid, $3, $4, $5, $6, $7::uuid, $8, $9, $10, $11, $12, $13, $14, $15,
       $16, $17, $18, $19, $20::inet, $21, $22, $23, $24, $25, $26, $27,
       $28, $29, $30, $31::jsonb
WHERE $6 = '' OR EXISTS (SELECT 1 FROM dedupe)
`

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func nullableUUID(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}
