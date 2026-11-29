package migration

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeMigrationEndpointDefaults(t *testing.T) {
	endpoint := migrationEndpointRecord{Name: "Old mail", Type: "imap", Host: "mail.example.com"}
	if err := normalizeMigrationEndpoint(&endpoint); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if endpoint.Port != 993 || endpoint.Security != "ssl" || endpoint.AuthType != "password" {
		t.Fatalf("unexpected defaults: %#v", endpoint)
	}
	if endpoint.MaxConcurrent != 20 || endpoint.MaxIncremental != 10 {
		t.Fatalf("unexpected limits: %#v", endpoint)
	}

	pop3 := migrationEndpointRecord{Name: "POP", Type: "pop3", Host: "pop.example.com", Security: "starttls"}
	if err := normalizeMigrationEndpoint(&pop3); err != nil {
		t.Fatalf("pop3 normalize: %v", err)
	}
	if pop3.Port != 110 {
		t.Fatalf("pop3 port = %d", pop3.Port)
	}

	gmail := migrationEndpointRecord{Name: "Gmail", Type: "gmail", AuthType: "password"}
	if err := normalizeMigrationEndpoint(&gmail); err != nil {
		t.Fatalf("gmail normalize: %v", err)
	}
	if gmail.Host != "gmail.googleapis.com" || gmail.Port != 443 || gmail.AuthType != "oauth" {
		t.Fatalf("gmail endpoint = %#v", gmail)
	}
}

func TestNormalizeMigrationEndpointRejectsBadSettings(t *testing.T) {
	tests := []migrationEndpointRecord{
		{Name: "", Type: "imap", Host: "mail.example.com"},
		{Name: "oops", Type: "imap", Host: "mail.example.com", AuthType: "oauth"},
		{Name: "oops", Type: "imap", Host: "bad host"},
		{Name: "oops", Type: "imap", Host: "mail.example.com", Security: "none", Port: 993},
		{Name: "oops", Type: "imap", Host: "mail.example.com", Settings: []byte(`[]`)},
	}
	for _, endpoint := range tests {
		if err := normalizeMigrationEndpoint(&endpoint); err == nil {
			t.Fatalf("accepted bad endpoint %#v", endpoint)
		}
	}
}

func TestNormalizeMigrationSchedule(t *testing.T) {
	mode, start, end, timezone, endMode, err := normalizeMigrationSchedule(
		"after_time", "2026-12-01T09:00:00Z", "2026-12-01T17:00:00Z", "Europe/London", "after_time")
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	if mode != "after_time" || endMode != "after_time" || timezone != "Europe/London" || start == nil || end == nil {
		t.Fatalf("unexpected schedule: %#v %#v %#v %q %q", mode, start, end, timezone, endMode)
	}
	bad := []struct {
		mode, start, end, timezone, endMode string
	}{
		{"after_time", "", "", "UTC", "auto"},
		{"auto", "2026-12-01T09:00:00Z", "2026-12-01T08:00:00Z", "UTC", "auto"},
		{"manual", "", "", "Mars/Olympus", "auto"},
		{"sometimes", "", "", "UTC", "auto"},
	}
	for _, tc := range bad {
		if _, _, _, _, _, err := normalizeMigrationSchedule(tc.mode, tc.start, tc.end, tc.timezone, tc.endMode); err == nil {
			t.Fatalf("accepted bad schedule %#v", tc)
		}
	}
}

func TestNormalizeMigrationBatchSource(t *testing.T) {
	endpoint := migrationEndpointRecord{Type: "alt8mail", Host: "mail.example.com", Port: 993, Security: "ssl"}
	protocol, host, security, port, migrationType, _, err := normalizeMigrationBatchSource(&endpoint, migrationBatchBody{})
	if err != nil {
		t.Fatalf("endpoint source: %v", err)
	}
	if protocol != "imap" || host != "mail.example.com" || security != "ssl" || port != 993 || migrationType != "alt8mail" {
		t.Fatalf("unexpected endpoint source: %q %q %q %d %q", protocol, host, security, port, migrationType)
	}

	protocol, host, security, port, migrationType, _, err = normalizeMigrationBatchSource(nil, migrationBatchBody{
		Protocol: "imap", Host: "old.example.com", Security: "starttls",
	})
	if err != nil {
		t.Fatalf("inline source: %v", err)
	}
	if protocol != "imap" || host != "old.example.com" || security != "starttls" || port != 143 || migrationType != "imap" {
		t.Fatalf("unexpected inline source: %q %q %q %d %q", protocol, host, security, port, migrationType)
	}

	if _, _, _, _, _, _, err := normalizeMigrationBatchSource(&endpoint, migrationBatchBody{MigrationType: "imap"}); err == nil {
		t.Fatal("mismatched endpoint type was accepted")
	}
}

func TestNormalizeMigrationBatchJSONAndRecipients(t *testing.T) {
	raw, err := normalizeMigrationJSONObject(json.RawMessage(`{"folders":{"include":["INBOX"]}}`), "configuration")
	if err != nil || !json.Valid(raw) {
		t.Fatalf("configuration: %v %s", err, raw)
	}
	if got, _ := normalizeMigrationJSONObject(json.RawMessage(`null`), "configuration"); string(got) != `{}` {
		t.Fatalf("null configuration = %s", got)
	}
	if _, err := normalizeMigrationJSONObject(json.RawMessage(`[]`), "configuration"); err == nil {
		t.Fatal("array configuration was accepted")
	}
	if recipients, err := normalizeMigrationRecipients([]string{" Owner@Example.com ", "owner@example.com"}); err != nil || len(recipients) != 1 {
		t.Fatalf("recipients = %#v err=%v", recipients, err)
	}
	if _, err := normalizeMigrationRecipients([]string{"not-an-email"}); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("bad recipient error = %v", err)
	}
	if _, err := normalizeMigrationDate("2026-12-01", "date from"); err != nil {
		t.Fatalf("date: %v", err)
	}
	if _, err := normalizeMigrationDate("yesterday", "date from"); err == nil {
		t.Fatal("bad date was accepted")
	}
}
