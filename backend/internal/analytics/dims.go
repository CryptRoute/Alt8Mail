package analytics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// BuildDims returns the low-cardinality dimensions and their stable hash. Raw
// mailbox addresses are hashed; domains are lowercased. The tenant is not part
// of the hash because every rollup row already carries tenant_id.
func BuildDims(event Event, pepper []byte) (map[string]string, []byte) {
	dims := map[string]string{}
	add := func(key, value string) {
		value = strings.TrimSpace(value)
		if value != "" {
			dims[key] = value
		}
	}
	add("domain", strings.ToLower(event.Domain))
	add("feature", event.FeatureKey)
	add("plan", event.PlanKey)
	add("severity", string(event.Severity))
	add("outcome", string(event.Outcome))
	add("actor", event.ActorEmailHash)
	if event.Mailbox != "" {
		add("mailbox", hashValue(event.Mailbox, pepper))
	}
	add("queue", event.QueueID)
	for _, key := range []string{"orgUnit", "model", "provider", "endpoint", "service", "region", "direction", "reason", "ruleId"} {
		add(key, event.Attributes[key])
	}
	canonical, _ := json.Marshal(dims)
	sum := sha256.Sum256(canonical)
	return dims, sum[:]
}

func hashValue(value string, pepper []byte) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	sum := sha256.Sum256(append(append([]byte(nil), pepper...), []byte(value)...))
	return hex.EncodeToString(sum[:])
}
