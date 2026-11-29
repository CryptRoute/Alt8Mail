package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// resourceBookingPolicy is the tenant-editable booking rule set for a room or
// piece of equipment. Zero-valued limits mean "no limit". Existing user
// resources keep working with the defaults below.
type resourceBookingPolicy struct {
	AllowRecurring     bool   `json:"allowRecurring"`
	BookingWindowDays  int    `json:"bookingWindowDays"`
	MaxDurationMinutes int    `json:"maxDurationMinutes"`
	BufferMinutes      int    `json:"bufferMinutes"`
	ConflictBehavior   string `json:"conflictBehavior"`
}

type resourceBookingPolicyInput struct {
	AllowRecurring     *bool   `json:"allowRecurring"`
	BookingWindowDays  *int    `json:"bookingWindowDays"`
	MaxDurationMinutes *int    `json:"maxDurationMinutes"`
	BufferMinutes      *int    `json:"bufferMinutes"`
	ConflictBehavior   *string `json:"conflictBehavior"`
}

const (
	resourceMaxBookingWindowDays  = 3650
	resourceMaxDurationMinutes    = 10080
	resourceMaxBufferMinutes      = 1440
	resourceDefaultConflictAction = "reject"
)

func defaultResourceBookingPolicy() resourceBookingPolicy {
	return resourceBookingPolicy{
		AllowRecurring:   true,
		ConflictBehavior: resourceDefaultConflictAction,
	}
}

// parseResourceBookingPolicy decodes stored policy JSON and fills defaults for
// fields added in later releases.
func parseResourceBookingPolicy(raw []byte) (resourceBookingPolicy, error) {
	policy := defaultResourceBookingPolicy()
	if len(strings.TrimSpace(string(raw))) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return policy, nil
	}
	var input resourceBookingPolicyInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return policy, fmt.Errorf("booking policy must be a JSON object")
	}
	return applyResourceBookingPolicyInput(policy, input)
}

// normalizeResourceBookingPolicy validates an admin write and returns the
// canonical JSON that is stored on the resource row.
func normalizeResourceBookingPolicy(raw json.RawMessage) (resourceBookingPolicy, []byte, error) {
	policy := defaultResourceBookingPolicy()
	if len(strings.TrimSpace(string(raw))) == 0 || strings.TrimSpace(string(raw)) == "null" {
		encoded, _ := json.Marshal(policy)
		return policy, encoded, nil
	}
	var input resourceBookingPolicyInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return policy, nil, fmt.Errorf("booking policy must be a JSON object")
	}
	policy, err := applyResourceBookingPolicyInput(policy, input)
	if err != nil {
		return policy, nil, err
	}
	encoded, _ := json.Marshal(policy)
	return policy, encoded, nil
}

func applyResourceBookingPolicyInput(policy resourceBookingPolicy, input resourceBookingPolicyInput) (resourceBookingPolicy, error) {
	if input.AllowRecurring != nil {
		policy.AllowRecurring = *input.AllowRecurring
	}
	if input.BookingWindowDays != nil {
		policy.BookingWindowDays = *input.BookingWindowDays
	}
	if input.MaxDurationMinutes != nil {
		policy.MaxDurationMinutes = *input.MaxDurationMinutes
	}
	if input.BufferMinutes != nil {
		policy.BufferMinutes = *input.BufferMinutes
	}
	if input.ConflictBehavior != nil {
		policy.ConflictBehavior = strings.ToLower(strings.TrimSpace(*input.ConflictBehavior))
	}
	if policy.ConflictBehavior == "" {
		policy.ConflictBehavior = resourceDefaultConflictAction
	}
	if policy.ConflictBehavior == "decline" {
		policy.ConflictBehavior = "reject"
	}
	if policy.ConflictBehavior == "permit" {
		policy.ConflictBehavior = "allow"
	}
	if policy.ConflictBehavior != "reject" && policy.ConflictBehavior != "allow" {
		return policy, fmt.Errorf("conflict behavior must be reject or allow")
	}
	if policy.BookingWindowDays < 0 || policy.BookingWindowDays > resourceMaxBookingWindowDays {
		return policy, fmt.Errorf("booking window must be between 0 and %d days", resourceMaxBookingWindowDays)
	}
	if policy.MaxDurationMinutes < 0 || policy.MaxDurationMinutes > resourceMaxDurationMinutes {
		return policy, fmt.Errorf("maximum duration must be between 0 and %d minutes", resourceMaxDurationMinutes)
	}
	if policy.BufferMinutes < 0 || policy.BufferMinutes > resourceMaxBufferMinutes {
		return policy, fmt.Errorf("buffer must be between 0 and %d minutes", resourceMaxBufferMinutes)
	}
	return policy, nil
}

// validateBooking checks the event-level policy before a resource is attached.
// capacity is ignored when zero (equipment and unlimited rooms).
func (policy resourceBookingPolicy) validateBooking(now, startsAt, endsAt time.Time, recurring bool, attendeeCount, capacity int) error {
	if !endsAt.After(startsAt) {
		return fmt.Errorf("event end must be after its start")
	}
	if capacity > 0 && attendeeCount > capacity {
		return fmt.Errorf("this room holds %d people and the event has %d attendees", capacity, attendeeCount)
	}
	if policy.BookingWindowDays > 0 && startsAt.After(now.Add(time.Duration(policy.BookingWindowDays)*24*time.Hour)) {
		return fmt.Errorf("this resource can only be booked %d day(s) ahead", policy.BookingWindowDays)
	}
	if policy.MaxDurationMinutes > 0 && endsAt.Sub(startsAt) > time.Duration(policy.MaxDurationMinutes)*time.Minute {
		return fmt.Errorf("this resource can be booked for at most %d minute(s)", policy.MaxDurationMinutes)
	}
	if !policy.AllowRecurring && recurring {
		return fmt.Errorf("recurring bookings are not allowed for this resource")
	}
	if policy.BufferMinutes < 0 || policy.BufferMinutes > resourceMaxBufferMinutes {
		return fmt.Errorf("booking buffer is invalid")
	}
	return nil
}

func (policy resourceBookingPolicy) bufferDuration() time.Duration {
	return time.Duration(policy.BufferMinutes) * time.Minute
}
