package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestResourceBookingPolicyDefaultsAndNormalization(t *testing.T) {
	policy, err := parseResourceBookingPolicy(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !policy.AllowRecurring || policy.BookingWindowDays != 0 || policy.MaxDurationMinutes != 0 || policy.BufferMinutes != 0 || policy.ConflictBehavior != "reject" {
		t.Fatalf("unexpected defaults: %#v", policy)
	}
	raw := json.RawMessage(`{"allowRecurring":false,"bookingWindowDays":30,"maxDurationMinutes":120,"bufferMinutes":15,"conflictBehavior":"allow"}`)
	policy, encoded, err := normalizeResourceBookingPolicy(raw)
	if err != nil {
		t.Fatal(err)
	}
	if policy.AllowRecurring || policy.BookingWindowDays != 30 || policy.MaxDurationMinutes != 120 || policy.BufferMinutes != 15 || policy.ConflictBehavior != "allow" {
		t.Fatalf("unexpected normalized policy: %#v", policy)
	}
	roundTrip, err := parseResourceBookingPolicy(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if roundTrip != policy {
		t.Fatalf("policy round trip mismatch: %#v != %#v", roundTrip, policy)
	}
	for _, invalid := range []string{
		`{"bookingWindowDays":-1}`,
		`{"bookingWindowDays":3651}`,
		`{"maxDurationMinutes":10081}`,
		`{"bufferMinutes":1441}`,
		`{"conflictBehavior":"sometimes"}`,
	} {
		if _, _, err := normalizeResourceBookingPolicy(json.RawMessage(invalid)); err == nil {
			t.Fatalf("expected %s to be rejected", invalid)
		}
	}
	if _, err := parseResourceBookingPolicy([]byte("not-json")); err == nil {
		t.Fatal("malformed stored policy must be rejected")
	}
	legacy, _, err := normalizeResourceBookingPolicy(json.RawMessage(`{"conflictBehavior":"decline"}`))
	if err != nil || legacy.ConflictBehavior != "reject" {
		t.Fatalf("legacy decline should canonicalize to reject: %#v %v", legacy, err)
	}
}

func TestResourceBookingPolicyValidation(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	policy := defaultResourceBookingPolicy()
	if err := policy.validateBooking(now, now.Add(24*time.Hour), now.Add(25*time.Hour), false, 1, 0); err != nil {
		t.Fatalf("default policy rejected a valid booking: %v", err)
	}
	if err := policy.validateBooking(now, now.Add(24*time.Hour), now.Add(25*time.Hour), false, 9, 8); err == nil || !strings.Contains(err.Error(), "holds 8") {
		t.Fatalf("capacity error = %v", err)
	}
	policy.BookingWindowDays = 7
	if err := policy.validateBooking(now, now.Add(8*24*time.Hour), now.Add(8*24*time.Hour+time.Hour), false, 1, 0); err == nil || !strings.Contains(err.Error(), "7 day") {
		t.Fatalf("booking window error = %v", err)
	}
	policy = defaultResourceBookingPolicy()
	policy.MaxDurationMinutes = 60
	if err := policy.validateBooking(now, now.Add(time.Hour), now.Add(3*time.Hour), false, 1, 0); err == nil || !strings.Contains(err.Error(), "60 minute") {
		t.Fatalf("max duration error = %v", err)
	}
	policy = defaultResourceBookingPolicy()
	policy.AllowRecurring = false
	if err := policy.validateBooking(now, now.Add(time.Hour), now.Add(2*time.Hour), true, 1, 0); err == nil || !strings.Contains(err.Error(), "recurring") {
		t.Fatalf("recurring error = %v", err)
	}
	policy = defaultResourceBookingPolicy()
	policy.BufferMinutes = 15
	if policy.bufferDuration() != 15*time.Minute {
		t.Fatalf("buffer duration = %s", policy.bufferDuration())
	}
}
