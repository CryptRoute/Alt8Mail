package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// dashboardSetupStep is one item in the first-run checklist. Labels and meta
// are translated by the console runtime; keys stay stable for tests and for
// the "next step" pointer.
type dashboardSetupStep struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Meta        string `json:"meta"`
	Href        string `json:"href"`
	Action      string `json:"action"`
	Done        bool   `json:"done"`
}

type dashboardSetupReminder struct {
	Visible     bool   `json:"visible"`
	Dismissed   bool   `json:"dismissed"`
	RemindAfter string `json:"remindAfter,omitempty"`
}

type dashboardSetup struct {
	Complete  bool                   `json:"complete"`
	Completed int                    `json:"completed"`
	Total     int                    `json:"total"`
	Percent   int                    `json:"percent"`
	Next      string                 `json:"next"`
	Steps     []dashboardSetupStep   `json:"steps"`
	Reminder  dashboardSetupReminder `json:"reminder"`
}

// dashboardSetupFromStats derives the checklist from tenant state. It is
// intentionally server-side so the default tab and the coach mark agree with
// the same completion signal on every login and device.
func dashboardSetupFromStats(stats map[string]any) dashboardSetup {
	users := dashboardMap(stats["users"])
	domains := dashboardMap(stats["domains"])
	posture := dashboardMap(stats["posture"])

	totalUsers := dashboardInt(users["total"])
	activeUsers := dashboardInt(users["active"])
	totalDomains := dashboardInt(domains["total"])
	pendingDomains := dashboardInt(domains["pending"])
	mfaCoverage := dashboardInt(posture["mfaCoverage"])
	adminAccounts := dashboardInt(posture["adminAccounts"])

	steps := []dashboardSetupStep{
		{
			Key: "domain", Label: "Add a verified domain",
			Description: "Add a domain you own so mail can be routed to this organization.",
			Meta:        fmt.Sprintf("%d configured", totalDomains),
			Href:        "#/domains", Action: "Open domains",
			Done: totalDomains > 0,
		},
		{
			Key: "dns", Label: "Verify DNS and DMARC",
			Description: "Publish MX, SPF, DKIM and DMARC, then recheck the domain.",
			Meta:        dashboardPendingMeta(pendingDomains),
			Href:        "#/domains", Action: "Review DNS",
			Done: totalDomains > 0 && pendingDomains == 0,
		},
		{
			Key: "team", Label: "Invite your team",
			Description: "Create a second account or send an invitation.",
			Meta:        fmt.Sprintf("%d accounts", totalUsers),
			Href:        "#/users", Action: "Invite people",
			Done: totalUsers > 1,
		},
		{
			Key: "mfa", Label: "Reach 90% MFA coverage",
			Description: "Enroll at least 90% of active users in an authenticator.",
			Meta:        fmt.Sprintf("%d%% enrolled", mfaCoverage),
			Href:        "#/policies", Action: "Review policies",
			Done: activeUsers > 0 && mfaCoverage >= 90,
		},
		{
			Key: "delegate", Label: "Delegate administration",
			Description: "Add another owner or administrator, or assign a delegated role.",
			Meta:        fmt.Sprintf("%d administrators", adminAccounts),
			Href:        "#/roles", Action: "Review roles",
			Done: adminAccounts > 1,
		},
	}

	completed := 0
	next := ""
	for index := range steps {
		if steps[index].Done {
			completed++
		} else if next == "" {
			next = steps[index].Key
		}
	}
	percent := 0
	if len(steps) > 0 {
		percent = completed * 100 / len(steps)
	}
	return dashboardSetup{
		Complete:  completed == len(steps),
		Completed: completed,
		Total:     len(steps),
		Percent:   percent,
		Next:      next,
		Steps:     steps,
	}
}

// dashboardSetupForSession is the shared read path for GET /me/dashboard and
// POST /me/dashboard/setup so both return the same completion and reminder.
func (s *Server) dashboardSetupForSession(ctx context.Context, sess *adminSessionRecord, now time.Time) dashboardSetup {
	setup := dashboardSetup{Steps: []dashboardSetupStep{}}
	stats, err := s.adminTenantStats(ctx, sess.ActiveTenantID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("dashboard setup stats failed", "tenant", sess.ActiveTenantID, "err", err)
		}
	} else {
		setup = dashboardSetupFromStats(stats)
	}
	setup.Reminder = dashboardSetupReminderFor(sess.User.Preferences, sess.ActiveTenantID, setup.Complete, now)
	return setup
}

func dashboardPendingMeta(pending int) string {
	if pending == 0 {
		return "All verified"
	}
	return fmt.Sprintf("%d pending", pending)
}

func dashboardMap(value any) map[string]any {
	result, _ := value.(map[string]any)
	if result == nil {
		return map[string]any{}
	}
	return result
}

func dashboardInt(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		parsed, _ := typed.Int64()
		return int(parsed)
	default:
		return 0
	}
}

// dashboardSetupReminder applies the per-user dismissal and snooze state.
func dashboardSetupReminderFor(preferences json.RawMessage, tenantID string, complete bool, now time.Time) dashboardSetupReminder {
	section := adminPreferenceObject(preferences, "adminDashboardSetup")
	value, _ := section[tenantID].(map[string]any)
	return dashboardSetupReminderFromValue(value, complete, now)
}

func dashboardSetupReminderFromValue(value map[string]any, complete bool, now time.Time) dashboardSetupReminder {
	result := dashboardSetupReminder{Visible: !complete}
	if complete || value == nil {
		return result
	}
	if dismissed, _ := value["dismissed"].(bool); dismissed {
		result.Dismissed = true
		result.Visible = false
	}
	raw, _ := value["remindAfter"].(string)
	result.RemindAfter = raw
	if raw != "" {
		if until, err := time.Parse(time.RFC3339, raw); err == nil && now.Before(until) {
			result.Visible = false
		}
	}
	return result
}

var dashboardDefaultTabs = map[string]bool{
	"auto": true, "essentials": true, "operations": true, "security": true, "custom": true,
}

func normalizeDashboardDefaultTab(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if dashboardDefaultTabs[value] {
		return value
	}
	return "auto"
}

func dashboardPreferenceString(preference map[string]any, key string) string {
	value, _ := preference[key].(string)
	return strings.TrimSpace(value)
}

func dashboardHasCustomLayout(preference map[string]any) bool {
	switch layout := preference["layout"].(type) {
	case []any:
		return len(layout) > 0
	case []string:
		return len(layout) > 0
	default:
		return false
	}
}

// dashboardEffectiveTab resolves the tab shown when the dashboard opens. Auto
// keeps Pro Essentials until every setup step is complete, then switches to
// Business Mail Operations for every future login.
func dashboardEffectiveTab(defaultTab string, setup dashboardSetup, preference map[string]any) string {
	defaultTab = normalizeDashboardDefaultTab(defaultTab)
	if defaultTab == "custom" {
		if dashboardHasCustomLayout(preference) {
			return "custom"
		}
		defaultTab = "auto"
	}
	if defaultTab == "essentials" || defaultTab == "operations" || defaultTab == "security" {
		return defaultTab
	}
	if setup.Complete {
		return "operations"
	}
	return "essentials"
}
