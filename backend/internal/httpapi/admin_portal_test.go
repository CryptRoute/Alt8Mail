package httpapi

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPortalRangeDays(t *testing.T) {
	cases := map[string]int{
		"":     portalDefaultRangeDays,
		"7":    7,
		"0":    portalDefaultRangeDays,
		"-3":   portalDefaultRangeDays,
		"abc":  portalDefaultRangeDays,
		"9999": portalMaxRangeDays,
		"90":   90,
	}
	for input, want := range cases {
		if got := portalRangeDays(input); got != want {
			t.Fatalf("portalRangeDays(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestPortalDayKeys(t *testing.T) {
	from := time.Date(2026, time.November, 18, 13, 45, 0, 0, time.UTC)
	keys := portalDayKeys(from, 3)
	want := []string{"2026-11-18", "2026-11-19", "2026-11-20"}
	if len(keys) != len(want) {
		t.Fatalf("got %d keys, want %d", len(keys), len(want))
	}
	for index := range want {
		if keys[index] != want[index] {
			t.Fatalf("key %d = %q, want %q", index, keys[index], want[index])
		}
	}
}

func TestPortalKeyPattern(t *testing.T) {
	valid := []string{"mail-flow", "open-work", "risk-queue", "custom_2"}
	invalid := []string{"", "-bad", "Has Space", "UPPER", "widgets!"}
	for _, value := range valid {
		if !portalKeyPattern.MatchString(value) {
			t.Fatalf("expected %q to be a valid preference key", value)
		}
	}
	for _, value := range invalid {
		if portalKeyPattern.MatchString(value) {
			t.Fatalf("expected %q to be rejected as a preference key", value)
		}
	}
}

func TestAdminPreferenceObject(t *testing.T) {
	raw := json.RawMessage(`{"language":"de","adminDashboard":{"t1":{"preset":"custom","layout":["signal"]}}}`)
	section := adminPreferenceObject(raw, "adminDashboard")
	tenant, ok := section["t1"].(map[string]any)
	if !ok {
		t.Fatal("expected the tenant dashboard preference")
	}
	if tenant["preset"] != "custom" {
		t.Fatalf("preset = %v, want custom", tenant["preset"])
	}
	missing := adminPreferenceObject(raw, "missing")
	if len(missing) != 0 {
		t.Fatalf("expected an empty object for a missing section, got %#v", missing)
	}
}
