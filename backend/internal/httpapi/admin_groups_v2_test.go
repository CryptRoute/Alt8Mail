package httpapi

import (
	"strconv"
	"testing"
)

func TestNormalizeGroupAliases(t *testing.T) {
	aliases, err := normalizeGroupAliases("Sales@Example.com", []string{
		" sales@example.com ", "info@example.com", "INFO@example.com", "billing@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(aliases) != 2 || aliases[0] != "info@example.com" || aliases[1] != "billing@example.com" {
		t.Fatalf("aliases = %#v", aliases)
	}
	if _, err := normalizeGroupAliases("sales@example.com", []string{"not-an-email"}); err == nil {
		t.Fatal("invalid alias was accepted")
	}
}

func TestNormalizeGroupSettingsValues(t *testing.T) {
	if value, ok := normalizeGroupType(" Security "); !ok || value != "security" {
		t.Fatalf("type = %q ok=%v", value, ok)
	}
	if value, ok := normalizeGroupType("dynamic"); !ok || value != "dynamic" {
		t.Fatalf("dynamic type = %q ok=%v", value, ok)
	}
	if _, ok := normalizeGroupType("mailbox"); ok {
		t.Fatal("unsupported type was accepted")
	}
	if value, ok := normalizeGroupPrivacy("PUBLIC"); !ok || value != "public" {
		t.Fatalf("privacy = %q ok=%v", value, ok)
	}
	if _, ok := normalizeGroupPrivacy("hidden"); ok {
		t.Fatal("invalid privacy was accepted")
	}
	if value, ok := normalizeGroupJoinPolicy("approval"); !ok || value != "approval" {
		t.Fatalf("join policy = %q ok=%v", value, ok)
	}
	if _, ok := normalizeGroupJoinPolicy("everyone"); ok {
		t.Fatal("invalid join policy was accepted")
	}
}

func TestGroupAliasCap(t *testing.T) {
	aliases := make([]string, maxGroupAliases+1)
	for index := range aliases {
		aliases[index] = "group" + strconv.Itoa(index) + "@example.com"
	}
	if _, err := normalizeGroupAliases("sales@example.com", aliases); err == nil {
		t.Fatal("alias cap was not enforced")
	}
}
