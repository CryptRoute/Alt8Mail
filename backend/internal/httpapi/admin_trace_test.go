package httpapi

import (
	"strings"
	"testing"
	"time"
)

func TestTraceWhereParameterizesUntrustedValues(t *testing.T) {
	filters := traceFilters{
		Sender: []string{"owner@example.com", "%@example.com"}, Recipient: []string{"to@example.com"},
		Subject: "invoice' OR 1=1 --", Statuses: []string{"sent"}, Direction: "outbound",
		MessageID: "<message@example.com>", TraceID: "trace-1", Query: "queue' OR true",
		From: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	}
	where, args := traceWhere(filters, "tenant-1")
	for _, raw := range []string{"invoice'", "1=1", "queue'", "true"} {
		if strings.Contains(where, raw) {
			t.Fatalf("SQL contains untrusted value %q: %s", raw, where)
		}
	}
	if len(args) < 8 {
		t.Fatalf("expected bound filter args, got %#v", args)
	}
	if args[0] != "tenant-1" {
		t.Fatalf("tenant must be the first bound value: %#v", args)
	}
}

func TestParseTraceTime(t *testing.T) {
	value, err := parseTraceTime("2026-11-29", true)
	if err != nil || value == nil || value.Hour() != 23 || value.Minute() != 59 {
		t.Fatalf("date-only end = %v %v", value, err)
	}
	value, err = parseTraceTime("2026-11-29T13:45:00Z", false)
	if err != nil || value == nil || value.Hour() != 13 {
		t.Fatalf("rfc3339 = %v %v", value, err)
	}
	if _, err := parseTraceTime("not-a-time", false); err == nil {
		t.Fatal("invalid time should fail")
	}
}

func TestTraceHeadersStopsAtBody(t *testing.T) {
	raw := "Message-ID: <one@example.com>\r\nSubject: Test\r\n\r\nBody with Subject: not a header\r\n"
	headers := traceHeaders(raw)
	if headers["message-id"] != "<one@example.com>" || headers["subject"] != "Test" {
		t.Fatalf("headers = %#v", headers)
	}
	if _, ok := headers["body with subject"]; ok {
		t.Fatalf("body line leaked into headers: %#v", headers)
	}
}
