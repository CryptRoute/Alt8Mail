package httpapi

import (
	"testing"
	"time"
)

func dashboardTestStats(users, domains, pending, active, mfa, admins int) map[string]any {
	return map[string]any{
		"users":   map[string]any{"total": users, "active": active},
		"domains": map[string]any{"total": domains, "pending": pending},
		"posture": map[string]any{"mfaCoverage": mfa, "adminAccounts": admins},
	}
}

func TestDashboardSetupProgress(t *testing.T) {
	setup := dashboardSetupFromStats(dashboardTestStats(1, 1, 1, 1, 0, 1))
	if setup.Complete || setup.Completed != 1 || setup.Total != 5 || setup.Percent != 20 {
		t.Fatalf("fresh setup = %#v", setup)
	}
	if setup.Next != "dns" {
		t.Fatalf("next step = %q, want dns", setup.Next)
	}
	complete := dashboardSetupFromStats(dashboardTestStats(2, 1, 0, 2, 95, 2))
	if !complete.Complete || complete.Completed != 5 || complete.Percent != 100 || complete.Next != "" {
		t.Fatalf("complete setup = %#v", complete)
	}
}

func TestDashboardEffectiveTab(t *testing.T) {
	incomplete := dashboardSetupFromStats(dashboardTestStats(1, 1, 1, 1, 0, 1))
	complete := dashboardSetupFromStats(dashboardTestStats(2, 1, 0, 2, 95, 2))
	cases := []struct {
		name       string
		defaultTab string
		setup      dashboardSetup
		pref       map[string]any
		expected   string
	}{
		{"auto incomplete", "auto", incomplete, nil, "essentials"},
		{"auto complete", "auto", complete, nil, "operations"},
		{"explicit enterprise", "security", incomplete, nil, "security"},
		{"invalid falls back to auto", "not-a-tab", incomplete, nil, "essentials"},
		{"custom layout", "custom", incomplete, map[string]any{"layout": []any{"setup"}}, "custom"},
		{"custom without layout", "custom", incomplete, map[string]any{}, "essentials"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dashboardEffectiveTab(tc.defaultTab, tc.setup, tc.pref); got != tc.expected {
				t.Fatalf("effective tab = %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestDashboardSetupReminder(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	visible := dashboardSetupReminderFromValue(nil, false, now)
	if !visible.Visible {
		t.Fatal("default reminder should be visible")
	}
	dismissed := dashboardSetupReminderFromValue(map[string]any{"dismissed": true}, false, now)
	if dismissed.Visible || !dismissed.Dismissed {
		t.Fatalf("dismissed reminder = %#v", dismissed)
	}
	snoozed := dashboardSetupReminderFromValue(map[string]any{"remindAfter": now.Add(time.Hour).Format(time.RFC3339)}, false, now)
	if snoozed.Visible {
		t.Fatalf("snoozed reminder = %#v", snoozed)
	}
	expired := dashboardSetupReminderFromValue(map[string]any{"remindAfter": now.Add(-time.Hour).Format(time.RFC3339)}, false, now)
	if !expired.Visible {
		t.Fatalf("expired reminder = %#v", expired)
	}
	complete := dashboardSetupReminderFromValue(nil, true, now)
	if complete.Visible {
		t.Fatal("completed setup must not show the reminder")
	}
}
