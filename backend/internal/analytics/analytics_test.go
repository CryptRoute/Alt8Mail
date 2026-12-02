package analytics

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEventValidate(t *testing.T) {
	now := time.Now().UTC()
	valid := Event{
		OccurredAt: now, TenantID: "00000000-0000-4000-8000-000000000001",
		EventClass: ClassMail, EventType: "mail.delivered", SourceSystem: "test",
		Severity: SeverityInfo, Outcome: OutcomeSuccess, ActorKind: ActorSystem,
		Attributes: map[string]string{"direction": "inbound", "recipientDomain": "example.test"},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	cases := []struct {
		name string
		edit func(*Event)
	}{
		{"unknown type", func(e *Event) { e.EventType = "mail.typo" }},
		{"wrong class", func(e *Event) { e.EventClass = ClassSecurity }},
		{"missing tenant", func(e *Event) { e.TenantID = "" }},
		{"missing source", func(e *Event) { e.SourceSystem = "" }},
		{"bad severity", func(e *Event) { e.Severity = "urgent" }},
		{"bad outcome", func(e *Event) { e.Outcome = "maybe" }},
		{"bad actor", func(e *Event) { e.ActorKind = "robot" }},
		{"missing required attr", func(e *Event) { delete(e.Attributes, "direction") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			event := valid
			event.Attributes = map[string]string{"direction": "inbound", "recipientDomain": "example.test"}
			tc.edit(&event)
			if err := event.Validate(); err == nil {
				t.Fatalf("%s should be rejected", tc.name)
			}
		})
	}
	host := valid
	host.TenantID = ""
	host.EventClass = ClassHost
	host.EventType = "host.config_change"
	host.Attributes = map[string]string{"area": "dns", "result": "success"}
	if err := host.Validate(); err != nil {
		t.Fatalf("host event should allow no tenant: %v", err)
	}
}

func TestLensMeteringTaxonomy(t *testing.T) {
	base := Event{
		OccurredAt: time.Now().UTC(), TenantID: "00000000-0000-4000-8000-000000000001",
		EventClass: ClassReport, SourceSystem: "lens-test", SourceID: "taxonomy-1",
		Severity: SeverityInfo, Outcome: OutcomeSuccess, ActorKind: ActorAdmin,
	}
	cases := []struct {
		eventType string
		attrs     map[string]string
	}{
		{"analytics.api_call", map[string]string{"endpoint": "/analytics/security/funnel"}},
		{"analytics.export", map[string]string{"dataset": "security", "status": "queued"}},
		{"analytics.evidence_pack", map[string]string{"packType": "compliance", "status": "ready"}},
		{"plan.limit_hit", map[string]string{"feature": "analytics_warehouse", "endpoint": "/analytics/reports", "reason": "feature_required"}},
	}
	for _, tc := range cases {
		event := base
		event.EventType = tc.eventType
		event.Attributes = tc.attrs
		if err := event.Validate(); err != nil {
			t.Fatalf("%s rejected: %v", tc.eventType, err)
		}
	}
}

func TestBuildDimsIsStableAndHashesMailbox(t *testing.T) {
	pepper := []byte("test-pepper")
	event := Event{
		Domain: "EXAMPLE.TEST", Mailbox: "Alice@Example.Test", FeatureKey: "summary",
		PlanKey: "enterprise", Severity: SeverityInfo, Outcome: OutcomeSuccess,
		QueueID: "Q1", Attributes: map[string]string{"model": "gpt", "provider": "openai"},
	}
	first, firstHash := BuildDims(event, pepper)
	_, secondHash := BuildDims(event, pepper)
	if string(firstHash) != string(secondHash) {
		t.Fatal("dimension hash is not stable")
	}
	if first["domain"] != "example.test" {
		t.Fatalf("domain = %q", first["domain"])
	}
	if first["mailbox"] == "" || first["mailbox"] == "alice@example.test" {
		t.Fatal("mailbox must be hashed, not stored raw")
	}
	if strings.Contains(strings.Join(mapValues(first), ","), "alice") {
		t.Fatal("raw mailbox leaked into dimensions")
	}
}

func TestPartitionMonth(t *testing.T) {
	month, ok := partitionMonth("analytics_events_p202612")
	if !ok || month.Format("2006-01") != "2026-12" {
		t.Fatalf("partitionMonth = %v, %v", month, ok)
	}
	if _, ok := partitionMonth("analytics_events_default"); ok {
		t.Fatal("default partition must not be treated as monthly")
	}
}

func mapValues(values map[string]string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	return result
}

// TestAnalyticsDialectIntegration is skipped unless a disposable PostgreSQL
// database with migration 0128 applied is available. CI sets this explicitly.
func TestAnalyticsDialectIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_ANALYTICS_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_ANALYTICS_TEST_DSN to run the analytics integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := "00000000-0000-4000-8000-000000000042"
	now := time.Now().UTC().Truncate(time.Hour)
	emitter := NewEmitter(pool, nil, "integration-secret")
	events := []Event{
		{OccurredAt: now.Add(2 * time.Minute), TenantID: tenant, EventClass: ClassMail, EventType: "mail.delivered",
			SourceSystem: "test", SourceID: "integration:1", Severity: SeverityInfo, Outcome: OutcomeSuccess,
			ActorKind: ActorSystem, Domain: "example.test", Attributes: map[string]string{"direction": "inbound", "recipientDomain": "example.test"}},
		{OccurredAt: now.Add(3 * time.Minute), TenantID: tenant, EventClass: ClassMail, EventType: "mail.delivered",
			SourceSystem: "test", SourceID: "integration:2", Severity: SeverityInfo, Outcome: OutcomeSuccess,
			ActorKind: ActorSystem, Domain: "example.test", Bytes: int64Ptr(2048),
			Attributes: map[string]string{"direction": "inbound", "recipientDomain": "example.test"}},
		{OccurredAt: now.Add(4 * time.Minute), TenantID: tenant, EventClass: ClassMail, EventType: "mail.deferred",
			SourceSystem: "test", SourceID: "integration:3", Severity: SeverityLow, Outcome: OutcomeDeferred,
			ActorKind: ActorSystem, Domain: "example.test", Attributes: map[string]string{"direction": "outbound", "recipientDomain": "partner.test"}},
	}
	if err := emitter.EmitBatch(ctx, events); err != nil {
		t.Fatal(err)
	}
	// Replaying the same source ids must not duplicate raw events.
	if err := emitter.EmitBatch(ctx, events); err != nil {
		t.Fatal(err)
	}
	var rawCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.analytics_events WHERE tenant_id=$1::uuid`, tenant).Scan(&rawCount); err != nil {
		t.Fatal(err)
	}
	if rawCount != len(events) {
		t.Fatalf("raw count = %d, want %d", rawCount, len(events))
	}
	if _, err := pool.Exec(ctx, `UPDATE public.analytics_events SET severity='low' WHERE tenant_id=$1::uuid`, tenant); err == nil {
		t.Fatal("append-only trigger did not reject UPDATE")
	}
	worker := NewWorker(pool, nil, emitter, emitter.Pepper(), func() bool { return false })
	if err := worker.EnsurePartitions(ctx); err != nil {
		t.Fatalf("ensure partitions: %v", err)
	}
	if err := worker.RollupHours(ctx, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := worker.RollupDays(ctx, now, now); err != nil {
		t.Fatal(err)
	}
	var hourly, daily int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(count),0) FROM public.analytics_hourly WHERE tenant_id=$1::uuid`, tenant).Scan(&hourly); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(count),0) FROM public.analytics_daily WHERE tenant_id=$1::uuid`, tenant).Scan(&daily); err != nil {
		t.Fatal(err)
	}
	if hourly != int64(len(events)) || daily != int64(len(events)) {
		t.Fatalf("hourly=%d daily=%d, want %d", hourly, daily, len(events))
	}
	health, err := worker.Health(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if health.EventCount24h < int64(len(events)) {
		t.Fatalf("health event count = %d", health.EventCount24h)
	}
	if len(health.Partitions) == 0 {
		t.Fatal("health reported no analytics partitions")
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS public.analytics_events_p202001 PARTITION OF public.analytics_events FOR VALUES FROM ('2020-01-01 00:00:00+00') TO ('2020-02-01 00:00:00+00')`); err != nil {
		t.Fatal(err)
	}
	if err := worker.RunRetention(ctx); err != nil {
		t.Fatal(err)
	}
	var oldPartition bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.analytics_events_p202001') IS NOT NULL`).Scan(&oldPartition); err != nil {
		t.Fatal(err)
	}
	if oldPartition {
		t.Fatal("retention did not drop an expired partition")
	}

	// Backfill the smallest source shape and prove the run-once marker is
	// idempotent. Other source tables are intentionally absent in this DB.
	if _, err := pool.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS control`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS control.mail_events (
			id bigserial PRIMARY KEY, event_at timestamptz NOT NULL, status text NOT NULL,
			direction text NOT NULL, tenant_id uuid, domain citext, recipient citext,
			message_id text, queue_id text, size_bytes bigint NOT NULL DEFAULT 0,
			delay_seconds integer NOT NULL DEFAULT 0, client_ip inet
		)`); err != nil {
		t.Fatal(err)
	}
	backfillTenant := fmt.Sprintf("00000000-0000-4000-8000-%012d", time.Now().UnixNano()%1000000000000)
	if _, err := pool.Exec(ctx, `DELETE FROM public.analytics_meta WHERE key=$1`, backfillKey); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO control.mail_events (event_at,status,direction,tenant_id,domain,recipient) VALUES ($1,'sent','inbound',$2::uuid,'example.test','user@example.test')`, now, backfillTenant); err != nil {
		t.Fatal(err)
	}
	if err := worker.Backfill(ctx); err != nil {
		t.Fatal(err)
	}
	if err := worker.Backfill(ctx); err != nil {
		t.Fatal(err)
	}
	var backfilled int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.analytics_events WHERE tenant_id=$1::uuid`, backfillTenant).Scan(&backfilled); err != nil {
		t.Fatal(err)
	}
	if backfilled != 1 {
		t.Fatalf("backfilled events = %d, want 1", backfilled)
	}
}

func int64Ptr(value int64) *int64 { return &value }
