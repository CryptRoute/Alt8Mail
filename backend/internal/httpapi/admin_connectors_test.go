package httpapi

import (
	"strings"
	"testing"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailconnector"
)

func TestConnectorEnumError(t *testing.T) {
	valid := mailconnector.Config{
		Direction: mailconnector.DirectionOutbound, SourceType: mailconnector.TypeAlt8Mail,
		TargetType: mailconnector.TypePartner, TLSMode: mailconnector.TLSModeRequired,
		AuthType: mailconnector.AuthNone, Port: 587, Priority: 100,
	}
	if got := connectorEnumError(valid); got != "" {
		t.Fatalf("valid config rejected: %s", got)
	}
	cases := []struct {
		name   string
		mutate func(*mailconnector.Config)
		frag   string
	}{
		{"direction", func(c *mailconnector.Config) { c.Direction = "sideways" }, "inbound or outbound"},
		{"source", func(c *mailconnector.Config) { c.SourceType = "unknown" }, "originate from Alt8Mail"},
		{"target", func(c *mailconnector.Config) { c.TargetType = mailconnector.TypeAlt8Mail }, "target organization"},
		{"tls", func(c *mailconnector.Config) { c.TLSMode = "maybe" }, "TLS policy"},
		{"auth", func(c *mailconnector.Config) { c.AuthType = "oauth" }, "authentication"},
		{"port", func(c *mailconnector.Config) { c.Port = 0 }, "Port"},
		{"priority", func(c *mailconnector.Config) { c.Priority = -1 }, "Priority"},
	}
	for _, tc := range cases {
		config := valid
		tc.mutate(&config)
		if got := connectorEnumError(config); !strings.Contains(got, tc.frag) {
			t.Fatalf("%s: got %q, want fragment %q", tc.name, got, tc.frag)
		}
	}
}

func TestConnectorRoutingChanged(t *testing.T) {
	before := mailConnectorRecord{
		Direction: "outbound", Domains: []string{"partner.example"}, SmartHost: "smtp.example",
		Port: 587, TLSMode: "required", AuthType: "none",
	}
	after := connectorConfigFromRecord(before)
	if connectorRoutingChanged(before, after) {
		t.Fatal("unchanged connector reported a routing change")
	}
	after.SmartHost = "smtp2.example"
	if !connectorRoutingChanged(before, after) {
		t.Fatal("smart host change not detected")
	}
	after = connectorConfigFromRecord(before)
	after.NewSecret = "new-secret"
	if !connectorRoutingChanged(before, after) {
		t.Fatal("new secret not detected")
	}
}

func TestNormalizeConnectorRecipient(t *testing.T) {
	got, err := normalizeConnectorRecipient("  Validation@Example.COM ")
	if err != nil || got != "validation@example.com" {
		t.Fatalf("got %q err %v", got, err)
	}
	if _, err := normalizeConnectorRecipient("not-an-email"); err == nil {
		t.Fatal("invalid recipient accepted")
	}
}

func TestConnectorPayloadNeverIncludesSecret(t *testing.T) {
	record := mailConnectorRecord{
		ID: "conn", TenantID: "tenant", Direction: "outbound", Name: "Partner",
		HasSecret: true, sealedSecret: "sealed-value", ValidationWarnings: []string{},
	}
	payload := connectorPayload(record, true)
	if _, exists := payload["secret"]; exists {
		t.Fatal("payload contains a secret field")
	}
	if _, exists := payload["secretSealed"]; exists {
		t.Fatal("payload contains the sealed secret")
	}
	if payload["hasSecret"] != true {
		t.Fatal("payload does not expose hasSecret")
	}
	for key, value := range payload {
		if text, ok := value.(string); ok && text == "sealed-value" {
			t.Fatalf("sealed secret leaked in %s", key)
		}
	}
}

func TestConnectorStatePrecedence(t *testing.T) {
	if got := connectorState([]string{"bad"}, []string{"warn"}); got != mailconnector.StateInvalid {
		t.Fatalf("got %q", got)
	}
	if got := connectorState(nil, []string{"warn"}); got != mailconnector.StateWarning {
		t.Fatalf("got %q", got)
	}
	if got := connectorState(nil, nil); got != mailconnector.StateValid {
		t.Fatalf("got %q", got)
	}
}

func TestConnectorValidationMessageHeaders(t *testing.T) {
	message := string(connectorValidationMessage("postmaster@a.example", "user@b.example", "Partner relay", "outbound"))
	for _, want := range []string{"From: postmaster@a.example\r\n", "To: user@b.example\r\n", "Subject: Alt8Mail connector validation: Partner relay\r\n", "\r\n\r\n"} {
		if !strings.Contains(message, want) {
			t.Fatalf("message missing %q: %s", want, message)
		}
	}
	if strings.Contains(message, "\nFrom:") {
		t.Fatalf("message contains an unnormalized newline: %q", message)
	}
}
