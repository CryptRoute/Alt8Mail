package httpapi

import (
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/licensing"
	"github.com/emersion/go-imap"
)

func TestResendPayloadUsesExactSentMessage(t *testing.T) {
	now := time.Now().UTC()
	state := map[string]any{
		"attachments": map[string]any{
			"att_1": map[string]any{"id": "att_1", "name": "brief.pdf", "mime": "application/pdf", "sizeBytes": 120},
		},
	}
	message := map[string]any{
		"id": "msg_1", "folder": "sent", "date": now.Add(-time.Hour).Format(time.RFC3339),
		"from":    map[string]any{"email": "avery@example.test"},
		"to":      []any{map[string]any{"email": "one@example.test"}},
		"cc":      []any{map[string]any{"email": "two@example.test"}},
		"bcc":     []any{},
		"subject": "Quarterly plan", "bodyText": "Exact body", "bodyHtml": "<p>Exact body</p>",
		"priority": "high", "classification": "Internal", "receipt": true,
		"attachments": []any{map[string]any{"id": "att_1", "name": "brief.pdf", "mime": "application/pdf", "sizeBytes": 120}},
	}
	payload, code, detail := resendPayload(state, message, now)
	if code != "" {
		t.Fatalf("resendPayload rejected valid message: %s (%s)", code, detail)
	}
	if payload["subject"] != "Quarterly plan" || payload["bodyText"] != "Exact body" || payload["bodyHtml"] != "<p>Exact body</p>" {
		t.Fatalf("resend payload did not preserve the sent content: %#v", payload)
	}
	if payload["toText"] != "one@example.test" || payload["ccText"] != "two@example.test" {
		t.Fatalf("resend recipients = %v / %v", payload["toText"], payload["ccText"])
	}
	if payload["fromEmail"] != "avery@example.test" {
		t.Fatalf("resend fromEmail = %v", payload["fromEmail"])
	}
	attachments, _ := payload["attachments"].([]any)
	if len(attachments) != 1 {
		t.Fatalf("resend attachments = %d, want 1", len(attachments))
	}
}

func TestResendPayloadRejectsOldOrNonSentMessages(t *testing.T) {
	now := time.Now().UTC()
	message := map[string]any{
		"folder": "sent", "date": now.Add(-25 * time.Hour).Format(time.RFC3339),
		"to": []any{map[string]any{"email": "one@example.test"}}, "bodyText": "body",
	}
	if _, code, _ := resendPayload(map[string]any{}, message, now); code != "RESEND_EXPIRED" {
		t.Fatalf("old message code = %q, want RESEND_EXPIRED", code)
	}
	message["folder"] = "inbox"
	message["date"] = now.Format(time.RFC3339)
	if _, code, _ := resendPayload(map[string]any{}, message, now); code != "RESEND_UNAVAILABLE" {
		t.Fatalf("inbox message code = %q, want RESEND_UNAVAILABLE", code)
	}
}

func TestResendPayloadRejectsEncryptedMessageWithoutPlaintext(t *testing.T) {
	now := time.Now().UTC()
	message := map[string]any{
		"folder": "sent", "date": now.Format(time.RFC3339),
		"to":     []any{map[string]any{"email": "one@example.test"}},
		"crypto": map[string]any{"encrypted": true},
	}
	if _, code, _ := resendPayload(map[string]any{}, message, now); code != "RESEND_ENCRYPTED" {
		t.Fatalf("encrypted message code = %q, want RESEND_ENCRYPTED", code)
	}
}

func TestEnterpriseRecallRequiresEnterpriseEdition(t *testing.T) {
	now := time.Now()
	server := &Server{licenseNow: func() time.Time { return now }}
	if server.enterpriseEntitled(licensing.FeatureMailFlow) {
		t.Fatal("unlicensed server exposed enterprise recall")
	}
	server.license = &licensing.License{
		Version: licensing.Version, ID: "lic_recall", Edition: "business",
		Features: []string{licensing.FeatureMailFlow}, ExpiresAt: now.Add(time.Hour),
	}
	if server.enterpriseEntitled(licensing.FeatureMailFlow) {
		t.Fatal("business edition exposed enterprise recall")
	}
	server.license.Edition = "enterprise"
	if !server.enterpriseEntitled(licensing.FeatureMailFlow) {
		t.Fatal("active enterprise licence did not expose recall")
	}
	server.licenseNow = func() time.Time { return now.Add(2 * time.Hour) }
	if server.enterpriseEntitled(licensing.FeatureMailFlow) {
		t.Fatal("expired enterprise licence exposed recall")
	}
}

func TestRecallEnvelopeFromMatchesSender(t *testing.T) {
	envelope := &imap.Envelope{From: []*imap.Address{{MailboxName: "avery", HostName: "example.test"}}}
	if !recallEnvelopeFromMatches(envelope, "avery@example.test") {
		t.Fatal("matching sender was rejected")
	}
	if recallEnvelopeFromMatches(envelope, "other@example.test") {
		t.Fatal("mismatched sender was accepted")
	}
	if recallEnvelopeFromMatches(nil, "avery@example.test") {
		t.Fatal("missing envelope was accepted")
	}
}
