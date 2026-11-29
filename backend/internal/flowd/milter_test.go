package flowd

import (
	"net/textproto"
	"strings"
	"testing"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailflow"
)

func TestLoopHeaderValuesAndRecipientPlan(t *testing.T) {
	headers := textproto.MIMEHeader{
		"X-Alt8Mail-Flow-Rule": {"rule-a, rule-b", "rule-c"},
	}
	values := loopHeaderValues(headers)
	for _, id := range []string{"rule-a", "rule-b", "rule-c"} {
		if !values[id] {
			t.Fatalf("loop header %q was not parsed: %#v", id, values)
		}
	}
	if !planChangesRecipients(mailflow.Plan{AddRecipients: []string{"a@example.test"}}) {
		t.Fatal("add recipients should require a loop guard")
	}
	if planChangesRecipients(mailflow.Plan{SubjectPrefix: "[x] "}) {
		t.Fatal("header-only plan should not require a loop guard")
	}
}

func TestSanitizeReply(t *testing.T) {
	value := sanitizeReply("  line one\r\nline two  ")
	if strings.ContainsAny(value, "\r\n") || !strings.HasPrefix(value, "line one") {
		t.Fatalf("sanitizeReply = %q", value)
	}
	if sanitizeReply("") == "" {
		t.Fatal("empty reply was not replaced")
	}
}

func TestBodyChunkLimit(t *testing.T) {
	session := &Session{engine: &Engine{maxBodySize: 6}}
	_, _ = session.BodyChunk([]byte("1234"), nil)
	_, _ = session.BodyChunk([]byte("56789"), nil)
	_, _ = session.BodyChunk([]byte("ignored"), nil)
	if !session.bodyTruncated || session.body.String() != "123456" {
		t.Fatalf("body cap = %q truncated=%v", session.body.String(), session.bodyTruncated)
	}
}

func TestRecipientSetIsCaseInsensitive(t *testing.T) {
	set := recipientSet([]string{"User@Example.Test", "second@example.test"})
	if !set["user@example.test"] || !set["second@example.test"] {
		t.Fatalf("recipient set = %#v", set)
	}
}

func TestRuleLoopGuard(t *testing.T) {
	headers := textproto.MIMEHeader{"X-Alt8Mail-Flow-Rule": {"rule-a"}}
	plan := mailflow.Plan{Redirect: []string{"review@example.test"}}
	if !ruleLoopGuarded(headers, "internal", "rule-a", plan) {
		t.Fatal("internal recipient change should be loop guarded")
	}
	if ruleLoopGuarded(headers, "inbound", "rule-a", plan) {
		t.Fatal("external inbound headers must not bypass rules")
	}
	if ruleLoopGuarded(headers, "internal", "rule-b", plan) {
		t.Fatal("a different rule should not be guarded")
	}
}
