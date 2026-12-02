package httpapi

import (
	"testing"
	"time"
)

func TestAdminAnalyticsEventShapes(t *testing.T) {
	now := time.Now().UTC()
	cases := []struct {
		action    string
		wantType  string
		wantAttrs []string
	}{
		{"admin.login_failed", "admin.login", []string{"method", "result"}},
		{"admin.role_updated", "admin.role_changed", []string{"role"}},
		{"admin.tenant_switch", "admin.tenant_switch", []string{"access"}},
		{"admin.export_csv", "admin.export", []string{"exportType"}},
		{"admin.user_updated", "admin.action", []string{"action"}},
	}
	for _, tc := range cases {
		event := adminAnalyticsEvent(1, "00000000-0000-4000-8000-000000000001", "actor",
			"owner@example.test", tc.action, "target", "", "", "", now)
		if event.EventType != tc.wantType {
			t.Fatalf("%s -> %s, want %s", tc.action, event.EventType, tc.wantType)
		}
		for _, key := range tc.wantAttrs {
			if event.Attributes[key] == "" {
				t.Fatalf("%s missing attribute %s", tc.action, key)
			}
		}
		if err := event.Validate(); err != nil {
			t.Fatalf("%s failed validation: %v", tc.action, err)
		}
	}
}

func TestUserAuditAnalyticsEventShapes(t *testing.T) {
	user := userRecord{ID: "user-1", TenantID: "00000000-0000-4000-8000-000000000001", Email: "user@example.test"}
	now := time.Now().UTC()
	authEvent := userAuditAnalyticsEvent(2, user, "auth.2fa.failed", "", "", now)
	if authEvent.EventType != "auth.mfa" || authEvent.Outcome != "failure" {
		t.Fatalf("auth event = %#v", authEvent)
	}
	if err := authEvent.Validate(); err != nil {
		t.Fatal(err)
	}
	actionEvent := userAuditAnalyticsEvent(3, user, "mail.recall", "", "", now)
	if actionEvent.EventType != "admin.user_action" {
		t.Fatalf("user action event = %s", actionEvent.EventType)
	}
	if err := actionEvent.Validate(); err != nil {
		t.Fatal(err)
	}
}
