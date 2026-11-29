package control

import (
	"context"
	"testing"
	"time"
)

func TestParseLineEnrichesTraceFields(t *testing.T) {
	ingestor := &logIngestor{}
	domains := map[string]string{"example.com": "tenant-1"}
	line := "Jan  2 15:04:05 mail postfix/smtp[123]: ABC123: to=<user@example.com>, relay=mx.example.com[203.0.113.5]:25, delay=0.12, status=sent (250 ok) message-id=<message-1@example.com> client=unknown[198.51.100.7] connector=smtp rule_ids=rule-a,rule-b trace_id=trace-1 auth=pass"
	event, ok := ingestor.parseLine(context.Background(), line, domains, time.Date(2026, 1, 2, 15, 5, 0, 0, time.Local), "mail.log")
	if !ok {
		t.Fatal("line was not parsed")
	}
	if event.TenantID != "tenant-1" {
		t.Fatalf("tenant = %q", event.TenantID)
	}
	if event.MessageID != "message-1@example.com" {
		t.Fatalf("message id = %q", event.MessageID)
	}
	if event.ClientIP != "198.51.100.7" {
		t.Fatalf("client ip = %q", event.ClientIP)
	}
	if event.ConnectorID != "smtp" || event.TraceID != "trace-1" {
		t.Fatalf("connector/trace = %q/%q", event.ConnectorID, event.TraceID)
	}
	if len(event.RuleIDs) != 2 || event.TraceID != "trace-1" {
		t.Fatalf("rule ids = %#v", event.RuleIDs)
	}
	if event.Direction != "inbound" {
		t.Fatalf("direction = %q", event.Direction)
	}
}

func TestParseLineChoosesSenderTenantForOutbound(t *testing.T) {
	ingestor := &logIngestor{}
	domains := map[string]string{"example.com": "tenant-1", "other.test": "tenant-2"}
	line := "Jan  2 15:04:05 mail postfix/smtp[123]: DEF456: from=<owner@example.com>, to=<user@other.test>, relay=mx.other.test[203.0.113.8]:25, delay=0.12, status=sent (250 ok)"
	event, ok := ingestor.parseLine(context.Background(), line, domains, time.Date(2026, 1, 2, 15, 5, 0, 0, time.Local), "mail.log")
	if !ok {
		t.Fatal("line was not parsed")
	}
	if event.TenantID != "tenant-1" {
		t.Fatalf("outbound tenant = %q", event.TenantID)
	}
}
