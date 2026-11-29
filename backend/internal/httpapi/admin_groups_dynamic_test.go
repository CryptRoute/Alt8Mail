package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeGroupDynamicFilter(t *testing.T) {
	raw := json.RawMessage(`{
		"match":"ANY",
		"conditions":[
			{"field":"department","operator":"equals","value":" Sales "},
			{"field":"orgUnitId","operator":"equals","value":"11111111-2222-4333-8444-555555555555"},
			{"field":"createdAt","operator":"after","value":"2026-01-02"}
		]
	}`)
	filter, encoded, err := normalizeGroupDynamicFilter(raw, true)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if filter.Match != "any" {
		t.Fatalf("match = %q", filter.Match)
	}
	if filter.Conditions[0].Value != "Sales" {
		t.Fatalf("text value = %q", filter.Conditions[0].Value)
	}
	if filter.Conditions[1].Value != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("org unit value = %q", filter.Conditions[1].Value)
	}
	if filter.Conditions[2].Value != "2026-01-02T00:00:00Z" {
		t.Fatalf("date value = %q", filter.Conditions[2].Value)
	}
	var decoded groupDynamicFilter
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("encoded filter is not JSON: %v", err)
	}
	if len(decoded.Conditions) != 3 {
		t.Fatalf("encoded conditions = %d", len(decoded.Conditions))
	}
}

func TestNormalizeGroupDynamicFilterRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"empty filter", `{}`, "at least one"},
		{"empty conditions", `{"match":"all","conditions":[]}`, "at least one"},
		{"unsupported field", `{"conditions":[{"field":"password","operator":"equals","value":"x"}]}`, "not supported"},
		{"unsupported operator", `{"conditions":[{"field":"department","operator":"before","value":"x"}]}`, "not supported"},
		{"empty value", `{"conditions":[{"field":"department","operator":"equals","value":" "}]}`, "choose a value"},
		{"bad role", `{"conditions":[{"field":"role","operator":"equals","value":"superuser"}]}`, "owner, admin"},
		{"bad org unit", `{"conditions":[{"field":"orgUnitId","operator":"equals","value":"not-a-uuid"}]}`, "organization unit"},
		{"bad date", `{"conditions":[{"field":"createdAt","operator":"after","value":"yesterday"}]}`, "valid date"},
		{"bad domain", `{"conditions":[{"field":"emailDomain","operator":"equals","value":"localhost"}]}`, "email domain"},
		{"unknown json field", `{"conditions":[{"field":"department","operator":"equals","value":"x","sql":"drop table users"}]}`, "invalid"},
		{"bad match", `{"match":"some","conditions":[{"field":"department","operator":"equals","value":"x"}]}`, "all or any"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := normalizeGroupDynamicFilter(json.RawMessage(tc.raw), true)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestNormalizeGroupDynamicFilterCapsConditions(t *testing.T) {
	conditions := make([]map[string]string, 0, maxGroupDynamicConditions+1)
	for i := 0; i <= maxGroupDynamicConditions; i++ {
		conditions = append(conditions, map[string]string{"field": "department", "operator": "equals", "value": "Sales"})
	}
	raw, _ := json.Marshal(map[string]any{"match": "all", "conditions": conditions})
	_, _, err := normalizeGroupDynamicFilter(raw, true)
	if err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("expected condition cap error, got %v", err)
	}
}
