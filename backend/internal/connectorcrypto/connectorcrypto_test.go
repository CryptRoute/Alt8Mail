package connectorcrypto

import (
	"strings"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	key := strings.Repeat("k", 32)
	sealed, err := Seal(key, "smtp-password-123")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if strings.Contains(sealed, "smtp-password-123") {
		t.Fatal("sealed value contains plaintext")
	}
	got, err := Open(key, sealed)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got != "smtp-password-123" {
		t.Fatalf("got %q", got)
	}
	if _, err := Open(strings.Repeat("x", 32), sealed); err == nil {
		t.Fatal("wrong key opened sealed value")
	}
}

func TestSealRejectsWeakKey(t *testing.T) {
	if _, err := Seal("short", "value"); err == nil {
		t.Fatal("weak key accepted")
	}
}
