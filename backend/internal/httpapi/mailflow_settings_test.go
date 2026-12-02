package httpapi

import (
	"strings"
	"testing"

	"github.com/CryptRoute/Alt8Mail/backend/internal/remotedomain"
)

func TestValidRemotePattern(t *testing.T) {
	valid := []string{"partner.com", "*.partner.com", "sub.partner.com"}
	for _, pattern := range valid {
		if !validRemotePattern(pattern) {
			t.Fatalf("%q should be valid", pattern)
		}
	}
	invalid := []string{"", "*.", "partner", "bad domain.com"}
	for _, pattern := range invalid {
		if validRemotePattern(pattern) {
			t.Fatalf("%q should be invalid", pattern)
		}
	}
}

func TestBuildMIMEMessageHonorsRemotePlainTextPolicy(t *testing.T) {
	item := map[string]any{
		"from":    map[string]any{"name": "Avery", "email": "avery@example.com"},
		"to":      []any{map[string]any{"name": "Sam", "email": "sam@partner.com"}},
		"subject": "Hello", "bodyText": "Plain body", "bodyHtml": "<b>HTML body</b>",
		"remotePolicy": remotedomain.Effective{RichText: "never", AllowDeliveryReports: true},
	}
	raw, err := buildMIMEMessage(item, "<test@example.com>", nil)
	if err != nil {
		t.Fatal(err)
	}
	message := string(raw)
	if !strings.Contains(message, "Content-Type: text/plain") || strings.Contains(message, "multipart/alternative") {
		t.Fatalf("plain-text-only policy was not applied:\n%s", message)
	}
}

func TestBuildMIMEMessageSuppressesDeniedReceipts(t *testing.T) {
	item := map[string]any{
		"from":    map[string]any{"name": "Avery", "email": "avery@example.com"},
		"to":      []any{map[string]any{"name": "Sam", "email": "sam@partner.com"}},
		"subject": "Hello", "bodyText": "Body", "receipt": true, "delivery": true,
		"remotePolicy": remotedomain.Effective{RichText: "follow_user", AllowDeliveryReports: false},
	}
	raw, err := buildMIMEMessage(item, "<test@example.com>", nil)
	if err != nil {
		t.Fatal(err)
	}
	message := string(raw)
	if strings.Contains(message, "Disposition-Notification-To") || strings.Contains(message, "Return-Receipt-To") {
		t.Fatalf("denied receipt headers were emitted:\n%s", message)
	}
}
