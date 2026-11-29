package httpapi

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
)

func TestMailReportCatalogFirstWave(t *testing.T) {
	expected := []string{
		"auto_forwarded", "inbound_messages", "outbound_messages", "ndr_details",
		"queued_deferred", "smtp_auth_clients", "domain_authentication", "top_senders_recipients",
		"transport_rule_matches",
	}
	if len(mailReportSpecs) != len(expected) {
		t.Fatalf("catalog has %d reports, want %d", len(mailReportSpecs), len(expected))
	}
	seen := map[string]bool{}
	for _, key := range expected {
		spec, ok := mailReportSpecByKey(key)
		if !ok {
			t.Fatalf("missing first-wave report %q", key)
		}
		if spec.Name == "" || spec.Description == "" || spec.Category == "" || spec.DefaultDays < 1 {
			t.Fatalf("incomplete report spec: %#v", spec)
		}
		if len(spec.Columns) == 0 || len(spec.Filters) == 0 {
			t.Fatalf("report %q has no columns or filters", key)
		}
		if seen[spec.Key] {
			t.Fatalf("duplicate report key %q", spec.Key)
		}
		seen[spec.Key] = true
	}
	if len(mailReportCategories()) < 3 {
		t.Fatalf("expected report categories, got %#v", mailReportCategories())
	}
}

func TestNormalizeAndResolveMailReportFilters(t *testing.T) {
	spec, _ := mailReportSpecByKey("top_senders_recipients")
	filters, err := normalizeMailReportFilters(mailReportFilters{
		Sender: " Owner@Example.COM ", Status: "bounced, Bounced, deferred",
		Direction: "INBOUND", Limit: reportMaxRowLimit + 50,
	}, spec)
	if err != nil {
		t.Fatal(err)
	}
	if filters.Sender != "owner@example.com" || filters.Status != "bounced,deferred" || filters.Direction != "inbound" {
		t.Fatalf("filters were not normalized: %#v", filters)
	}
	if filters.Limit != reportMaxRowLimit {
		t.Fatalf("limit = %d, want %d", filters.Limit, reportMaxRowLimit)
	}
	if _, err := normalizeMailReportFilters(mailReportFilters{Direction: "sideways"}, spec); err == nil {
		t.Fatal("invalid direction should fail")
	}
	inbound, _ := mailReportSpecByKey("inbound_messages")
	if _, err := normalizeMailReportFilters(mailReportFilters{Direction: "inbound"}, inbound); err == nil {
		t.Fatal("a filter the report does not expose should fail")
	}
	if _, err := normalizeMailReportFilters(mailReportFilters{From: "not-a-time"}, spec); err == nil {
		t.Fatal("invalid start time should fail")
	}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	resolved, err := resolveMailReportFilters(mailReportFilters{}, spec, now)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.From != now.AddDate(0, 0, -7).Format(time.RFC3339) || resolved.To != now.Format(time.RFC3339) {
		t.Fatalf("unexpected default window: %#v", resolved)
	}
	if _, err := resolveMailReportFilters(mailReportFilters{From: "2026-12-02", To: "2026-12-01"}, spec, now); err == nil {
		t.Fatal("reversed window should fail")
	}
}

func TestReportCSVFormulaEscaping(t *testing.T) {
	cases := map[string]string{
		"=1+1": "'=1+1", "+SUM(A1)": "'+SUM(A1)", "-2+3": "'-2+3",
		"@cmd": "'@cmd", "\tx": "'\tx", " =cmd": "' =cmd", " -2+3": "' -2+3", "normal": "normal", "": "",
	}
	for input, expected := range cases {
		if got := escapeReportCSV(input); got != expected {
			t.Fatalf("escapeReportCSV(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestReportSinkHeaderOnlyCSVIsValid(t *testing.T) {
	spec, _ := mailReportSpecByKey("inbound_messages")
	filters, _ := resolveMailReportFilters(mailReportFilters{}, spec, time.Now().UTC())
	var buffer bytes.Buffer
	sink, err := newReportSink(&buffer, "csv", spec, filters, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.close(); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(bytes.NewReader(buffer.Bytes())).ReadAll()
	if err != nil {
		t.Fatalf("header-only CSV is invalid: %v", err)
	}
	if len(records) != 1 || len(records[0]) != len(spec.Columns) {
		t.Fatalf("header-only CSV = %#v", records)
	}
	for index, column := range spec.Columns {
		if records[0][index] != column.Label {
			t.Fatalf("header %d = %q, want %q", index, records[0][index], column.Label)
		}
	}
}

func TestReportSinkJSONIncludesMetadataAndRows(t *testing.T) {
	spec, _ := mailReportSpecByKey("domain_authentication")
	filters, _ := resolveMailReportFilters(mailReportFilters{Domain: "example.test"}, spec, time.Now().UTC())
	var buffer bytes.Buffer
	sink, err := newReportSink(&buffer, "json", spec, filters, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.row([]any{"example.test", "verified", "reject", "s1", true, true, int64(2), int64(10), int64(9), int64(1), 90.0, nil, "reporter", "203.0.113.9", int64(1)}); err != nil {
		t.Fatal(err)
	}
	if err := sink.close(); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Report struct {
			Key string `json:"key"`
		} `json:"report"`
		Filters mailReportFilters `json:"filters"`
		Rows    []map[string]any  `json:"rows"`
	}
	if err := json.Unmarshal(buffer.Bytes(), &payload); err != nil {
		t.Fatalf("JSON artifact is invalid: %v\n%s", err, buffer.String())
	}
	if payload.Report.Key != spec.Key || payload.Filters.Domain != "example.test" || len(payload.Rows) != 1 {
		t.Fatalf("unexpected JSON artifact: %#v", payload)
	}
}

func TestReportArtifactPathAllowed(t *testing.T) {
	base := t.TempDir()
	server := &Server{cfg: config.Config{ReportDir: base}}
	allowed := filepath.Join(base, "tenant-a", "rpt_1.csv")
	blocked := filepath.Join(base, "tenant-b", "rpt_1.csv")
	outside := filepath.Join(t.TempDir(), "rpt_1.csv")
	for _, path := range []string{allowed, blocked, outside} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !server.reportArtifactPathAllowed("tenant-a", allowed) {
		t.Fatal("own tenant artifact was rejected")
	}
	if server.reportArtifactPathAllowed("tenant-a", blocked) || server.reportArtifactPathAllowed("tenant-a", outside) {
		t.Fatal("cross-tenant or outside artifact was allowed")
	}
	if server.reportArtifactPathAllowed("tenant-a", "") {
		t.Fatal("empty artifact path was allowed")
	}
}

func TestReportSQLKeepsTenantFirstAndBoundValues(t *testing.T) {
	spec, _ := mailReportSpecByKey("inbound_messages")
	filters, err := resolveMailReportFilters(mailReportFilters{Sender: "x' OR 1=1", Domain: "example.test"}, spec, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	type builder func(string, mailReportFilters) (string, []any)
	queries := map[string]builder{
		"auto_forwarded": mailReportAutoForwardedSQL,
		"inbound_messages": func(tenant string, filters mailReportFilters) (string, []any) {
			return mailReportEventSQL(tenant, filters, "inbound", nil)
		},
		"outbound_messages": func(tenant string, filters mailReportFilters) (string, []any) {
			return mailReportEventSQL(tenant, filters, "outbound", nil)
		},
		"ndr_details": func(tenant string, filters mailReportFilters) (string, []any) {
			return mailReportEventSQL(tenant, filters, "", []string{"bounced"})
		},
		"queued_deferred_events": mailReportQueuedEventSQL,
		"smtp_auth_clients":      mailReportSMTPAuthSQL,
		"domain_authentication":  mailReportDomainAuthSQL,
		"top_senders_recipients": mailReportTopSQL,
	}
	for name, build := range queries {
		query, args := build("tenant-a", filters)
		if len(args) == 0 || args[0] != "tenant-a" {
			t.Fatalf("%s did not bind the tenant first: %#v", name, args)
		}
		if strings.Contains(query, "1=1") {
			t.Fatalf("%s embedded an untrusted filter in SQL: %s", name, query)
		}
		if !strings.Contains(query, "tenant_id") {
			t.Fatalf("%s has no tenant condition: %s", name, query)
		}
	}
}

func TestReportScheduleCadenceAndLimits(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	if nextReportCadence("daily", now) != now.AddDate(0, 0, 1) {
		t.Fatal("daily cadence is wrong")
	}
	if nextReportCadence("weekly", now) != now.AddDate(0, 0, 7) {
		t.Fatal("weekly cadence is wrong")
	}
	if nextReportCadence("monthly", now) != now.AddDate(0, 1, 0) {
		t.Fatal("monthly cadence is wrong")
	}
	if _, err := normalizeReportCadence("hourly"); err == nil {
		t.Fatal("unsupported cadence should fail")
	}
	recipients, err := normalizeReportRecipients([]string{"Ops@Example.test", "ops@example.test", "security@example.test"})
	if err != nil || len(recipients) != 2 {
		t.Fatalf("recipients = %#v, err = %v", recipients, err)
	}
	if _, err := normalizeReportRecipients([]string{"not-an-email"}); err == nil {
		t.Fatal("invalid recipient should fail")
	}
}
