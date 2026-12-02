package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// admin_portal.go contains the data contracts and handlers that back the
// redesigned customer admin portal: mail-flow telemetry, per-user mail
// activity, per-user admin audit, sign-in history, dashboard layout
// preferences and the resumable add-user draft.
//
// Everything is tenant-scoped through the active admin session. The handlers
// are additive: they do not change existing admin API contracts.

const (
	portalDefaultRangeDays = 14
	portalMaxRangeDays     = 90
	portalMaxPreference    = 64 * 1024
	portalMaxDraft         = 32 * 1024
)

var portalKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

type portalDayCount struct {
	Date      string `json:"date"`
	Inbound   int64  `json:"inbound"`
	Outbound  int64  `json:"outbound"`
	Delivered int64  `json:"delivered"`
	Deferred  int64  `json:"deferred"`
	Failed    int64  `json:"failed"`
}

type portalSignInDay struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

// adminGeoLocation resolves a sign-in IP through the optional local GeoIP
// database. Returning no map is intentional: callers render "Unavailable"
// rather than inventing a city.
func (s *Server) adminGeoLocation(ip string) map[string]any {
	if s.geoIP == nil {
		return nil
	}
	location, ok := s.geoIP.Lookup(ip)
	if !ok {
		return nil
	}
	return map[string]any{
		"city": location.City, "region": location.Region,
		"country": location.Country, "countryCode": location.CountryCode,
		"label": location.Label(),
	}
}

func portalRangeDays(raw string) int {
	days := portalDefaultRangeDays
	if parsed, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && parsed > 0 {
		days = parsed
	}
	if days > portalMaxRangeDays {
		days = portalMaxRangeDays
	}
	return days
}

func portalDayKeys(from time.Time, days int) []string {
	start := from.UTC().Truncate(24 * time.Hour)
	keys := make([]string, 0, days)
	for index := 0; index < days; index++ {
		keys = append(keys, start.AddDate(0, 0, index).Format("2006-01-02"))
	}
	return keys
}

// portalMailSeries fills every day in the window so the chart never collapses
// over a quiet weekend. Days are returned in ascending order.
func (s *Server) portalMailSeries(ctx context.Context, tenantID string, from time.Time, days int) ([]portalDayCount, map[string]any, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT to_char((event_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD') AS day,
		       count(*) FILTER (WHERE direction = 'inbound') AS inbound,
		       count(*) FILTER (WHERE direction = 'outbound') AS outbound,
		       count(*) FILTER (WHERE status IN ('sent', 'received')) AS delivered,
		       count(*) FILTER (WHERE status = 'deferred') AS deferred,
		       count(*) FILTER (WHERE status IN ('bounced', 'rejected', 'expired')) AS failed
		FROM control.mail_events
		WHERE tenant_id = $1 AND event_at >= $2
		GROUP BY 1 ORDER BY 1
	`, tenantID, from)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byDay := map[string]portalDayCount{}
	var totalInbound, totalOutbound, totalDelivered, totalDeferred, totalFailed int64
	for rows.Next() {
		var day portalDayCount
		if rows.Scan(&day.Date, &day.Inbound, &day.Outbound, &day.Delivered, &day.Deferred, &day.Failed) != nil {
			continue
		}
		byDay[day.Date] = day
		totalInbound += day.Inbound
		totalOutbound += day.Outbound
		totalDelivered += day.Delivered
		totalDeferred += day.Deferred
		totalFailed += day.Failed
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	series := make([]portalDayCount, 0, days)
	for _, key := range portalDayKeys(from, days) {
		entry := byDay[key]
		if entry.Date == "" {
			entry.Date = key
		}
		series = append(series, entry)
	}
	settled := totalDelivered + totalFailed
	deliveryRate := 100.0
	if settled > 0 {
		deliveryRate = float64(totalDelivered) * 100 / float64(settled)
	}
	totals := map[string]any{
		"inbound": totalInbound, "outbound": totalOutbound,
		"delivered": totalDelivered, "deferred": totalDeferred, "failed": totalFailed,
		"deliveryRate": deliveryRate,
	}
	return series, totals, nil
}

func (s *Server) portalSignInSeries(ctx context.Context, tenantID string, from time.Time, days int) ([]portalSignInDay, int64) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT to_char((created_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD') AS day, count(*)
		FROM audit_log
		WHERE tenant_id = $1 AND action = 'auth.login' AND created_at >= $2
		GROUP BY 1 ORDER BY 1
	`, tenantID, from)
	byDay := map[string]int64{}
	var total int64
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var day string
			var count int64
			if rows.Scan(&day, &count) == nil {
				byDay[day] = count
				total += count
			}
		}
	}
	series := make([]portalSignInDay, 0, days)
	for _, key := range portalDayKeys(from, days) {
		series = append(series, portalSignInDay{Date: key, Count: byDay[key]})
	}
	return series, total
}

// adminPortalDashboard returns the real telemetry the dashboard widgets need.
// Tenant statistics (users, storage, posture, license) already arrive through
// /bootstrap; this endpoint adds the time series and ranked lists that the
// overview previously did not expose.
func (s *Server) adminPortalDashboard(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	days := portalRangeDays(r.URL.Query().Get("days"))
	from := time.Now().UTC().AddDate(0, 0, -days+1).Truncate(24 * time.Hour)

	series, totals, err := s.portalMailSeries(r.Context(), sess.ActiveTenantID, from, days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DASHBOARD", "Could not load mail flow telemetry")
		return
	}
	signIns, signInTotal := s.portalSignInSeries(r.Context(), sess.ActiveTenantID, from, days)

	topMailboxes := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT id::text, email::text, name, initials, COALESCE(color, ''), used_bytes, quota_bytes
		FROM users
		WHERE tenant_id = $1 AND deleted_at IS NULL
		ORDER BY used_bytes DESC, name
		LIMIT 6
	`, sess.ActiveTenantID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, email, name, initials, color string
			var used, quota int64
			if rows.Scan(&id, &email, &name, &initials, &color, &used, &quota) == nil {
				topMailboxes = append(topMailboxes, map[string]any{
					"id": id, "email": email, "name": name, "initials": initials,
					"color": color, "usedBytes": used, "quotaBytes": quota,
				})
			}
		}
	}

	recentMail := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, event_at, sender::text, recipient::text, direction, status, subject
		FROM control.mail_events
		WHERE tenant_id = $1
		ORDER BY event_at DESC, id DESC
		LIMIT 8
	`, sess.ActiveTenantID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var eventAt time.Time
			var sender, recipient, direction, status, subject string
			if rows.Scan(&id, &eventAt, &sender, &recipient, &direction, &status, &subject) == nil {
				recentMail = append(recentMail, map[string]any{
					"id": id, "eventAt": formatAdminTime(eventAt), "sender": sender,
					"recipient": recipient, "direction": direction, "status": status, "subject": subject,
				})
			}
		}
	}

	quarantine := map[string]any{"held": 0, "reportsPending": 0, "confirmed": 0, "blocksWeek": 0}
	var held, reportsPending, confirmed int
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*)
		FROM mail_messages m
		JOIN users u ON u.id = m.user_id
		JOIN tenants t ON t.id = u.tenant_id
		WHERE u.tenant_id = $1 AND u.deleted_at IS NULL AND t.status = 'active' AND m.folder = 'spam'
	`, sess.ActiveTenantID).Scan(&held)
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FILTER (WHERE status = 'pending'),
		       count(*) FILTER (WHERE status = 'confirmed')
		FROM public.security_reports WHERE tenant_id = $1
	`, sess.ActiveTenantID).Scan(&reportsPending, &confirmed)
	var blocksWeek int
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FROM public.security_block_events e
		JOIN public.mail_domains d ON d.domain = e.recipient_domain AND d.tenant_id = $1
		WHERE e.blocked_at > now() - interval '7 days'
	`, sess.ActiveTenantID).Scan(&blocksWeek)
	quarantine["held"] = held
	quarantine["reportsPending"] = reportsPending
	quarantine["confirmed"] = confirmed
	quarantine["blocksWeek"] = blocksWeek

	quarantineItems := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT m.id, COALESCE(NULLIF(m.subject, ''), '(no subject)'), m.from_name, m.from_email::text, m.sent_at
		FROM mail_messages m
		JOIN users u ON u.id = m.user_id
		JOIN tenants t ON t.id = u.tenant_id
		WHERE u.tenant_id = $1 AND u.deleted_at IS NULL AND t.status = 'active' AND m.folder = 'spam'
		ORDER BY m.sent_at DESC LIMIT 4
	`, sess.ActiveTenantID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, subject, fromName, fromEmail string
			var sentAt time.Time
			if rows.Scan(&id, &subject, &fromName, &fromEmail, &sentAt) == nil {
				quarantineItems = append(quarantineItems, map[string]any{
					"id": id, "subject": subject, "fromName": fromName, "fromEmail": fromEmail,
					"sentAt": formatAdminTime(sentAt),
				})
			}
		}
	}

	domains := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT domain::text, status, is_primary, mx_verified, spf_verified, dkim_verified, dmarc_verified, COALESCE(dmarc_policy, '')
		FROM mail_domains WHERE tenant_id = $1 ORDER BY is_primary DESC, domain LIMIT 8
	`, sess.ActiveTenantID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var domain, status, dmarcPolicy string
			var primary, mx, spf, dkim, dmarc bool
			if rows.Scan(&domain, &status, &primary, &mx, &spf, &dkim, &dmarc, &dmarcPolicy) == nil {
				domains = append(domains, map[string]any{
					"domain": domain, "status": status, "isPrimary": primary,
					"mx": mx, "spf": spf, "dkim": dkim, "dmarc": dmarc, "dmarcPolicy": dmarcPolicy,
				})
			}
		}
	}

	recentSignIns := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT actor, COALESCE(host(ip), ''), user_agent, created_at
		FROM audit_log
		WHERE tenant_id = $1 AND action = 'auth.login'
		ORDER BY created_at DESC, id DESC LIMIT 6
	`, sess.ActiveTenantID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var actor, ip, userAgent string
			var created time.Time
			if rows.Scan(&actor, &ip, &userAgent, &created) == nil {
				entry := map[string]any{
					"actor": actor, "ip": ip, "device": describeSessionDevice(userAgent),
					"result": "allowed", "createdAt": formatAdminTime(created),
				}
				if location := s.adminGeoLocation(ip); location != nil {
					entry["location"] = location
				}
				recentSignIns = append(recentSignIns, entry)
			}
		}
	}

	recentAudit, _ := s.adminAuditEntries(r.Context(), sess.ActiveTenantID, "", "", 8, 0)
	writeJSON(w, http.StatusOK, map[string]any{
		"days":            days,
		"generatedAt":     time.Now().UTC().Format(time.RFC3339),
		"mailFlow":        map[string]any{"series": series, "totals": totals},
		"signIns":         map[string]any{"series": signIns, "total": signInTotal},
		"topMailboxes":    topMailboxes,
		"recentMail":      recentMail,
		"quarantine":      quarantine,
		"quarantineItems": quarantineItems,
		"domains":         domains,
		"recentSignIns":   recentSignIns,
		"recentAudit":     recentAudit,
	})
}

func (s *Server) adminUserMailActivity(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	user, err := s.adminUserByID(r.Context(), r.PathValue("id"))
	if err != nil || user.TenantID != sess.ActiveTenantID {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
		return
	}
	days := portalRangeDays(r.URL.Query().Get("days"))
	from := time.Now().UTC().AddDate(0, 0, -days+1).Truncate(24 * time.Hour)
	email := strings.ToLower(user.Email)

	var inbound, outbound, delivered, deferred, failed int64
	err = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FILTER (WHERE direction = 'inbound' AND recipient = $2),
		       count(*) FILTER (WHERE direction = 'outbound' AND sender = $2),
		       count(*) FILTER (WHERE status IN ('sent', 'received') AND (sender = $2 OR recipient = $2)),
		       count(*) FILTER (WHERE status = 'deferred' AND (sender = $2 OR recipient = $2)),
		       count(*) FILTER (WHERE status IN ('bounced', 'rejected', 'expired') AND (sender = $2 OR recipient = $2))
		FROM control.mail_events
		WHERE tenant_id = $1 AND event_at >= $3 AND (sender = $2 OR recipient = $2)
	`, sess.ActiveTenantID, email, from).Scan(&inbound, &outbound, &delivered, &deferred, &failed)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MAIL_ACTIVITY", "Could not load mail activity")
		return
	}
	settled := delivered + failed
	deliveryRate := 100.0
	if settled > 0 {
		deliveryRate = float64(delivered) * 100 / float64(settled)
	}

	byDay := map[string][2]int64{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT to_char((event_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD') AS day,
		       count(*) FILTER (WHERE direction = 'inbound' AND recipient = $2),
		       count(*) FILTER (WHERE direction = 'outbound' AND sender = $2)
		FROM control.mail_events
		WHERE tenant_id = $1 AND event_at >= $3 AND (sender = $2 OR recipient = $2)
		GROUP BY 1
	`, sess.ActiveTenantID, email, from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var day string
			var in, out int64
			if rows.Scan(&day, &in, &out) == nil {
				byDay[day] = [2]int64{in, out}
			}
		}
	}
	series := make([]map[string]any, 0, days)
	for _, key := range portalDayKeys(from, days) {
		counts := byDay[key]
		series = append(series, map[string]any{"date": key, "inbound": counts[0], "outbound": counts[1]})
	}

	recent := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, event_at, sender::text, recipient::text, direction, status, subject, size_bytes
		FROM control.mail_events
		WHERE tenant_id = $1 AND (sender = $2 OR recipient = $2)
		ORDER BY event_at DESC, id DESC
		LIMIT 20
	`, sess.ActiveTenantID, email); err == nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var eventAt time.Time
			var sender, recipient, direction, status, subject string
			var size int64
			if rows.Scan(&id, &eventAt, &sender, &recipient, &direction, &status, &subject, &size) == nil {
				recent = append(recent, map[string]any{
					"id": id, "eventAt": formatAdminTime(eventAt), "sender": sender,
					"recipient": recipient, "direction": direction, "status": status,
					"subject": subject, "sizeBytes": size,
				})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"days": days, "from": from.Format(time.RFC3339),
		"user":    map[string]any{"id": user.ID, "email": user.Email, "name": user.Name},
		"inbound": inbound, "outbound": outbound, "delivered": delivered,
		"deferred": deferred, "failed": failed, "deliveryRate": deliveryRate,
		"storage": map[string]any{"usedBytes": user.UsedBytes, "quotaBytes": user.QuotaBytes},
		"series":  series, "recent": recent,
	})
}

func (s *Server) adminUserAudit(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	user, err := s.adminUserByID(r.Context(), r.PathValue("id"))
	if err != nil || user.TenantID != sess.ActiveTenantID {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
		return
	}
	limit := 20
	if parsed, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && parsed > 0 && parsed <= 100 {
		limit = parsed
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, COALESCE(actor_email::text, ''), action, target, detail, created_at
		FROM admin_audit_log
		WHERE tenant_id = $1 AND (
			target ILIKE $2 OR metadata->>'userId' = $3 OR metadata->>'email' ILIKE $2
		)
		ORDER BY created_at DESC, id DESC
		LIMIT $4
	`, sess.ActiveTenantID, "%"+user.Email+"%", user.ID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "USER_AUDIT", "Could not load administrator activity")
		return
	}
	defer rows.Close()
	entries := []map[string]any{}
	for rows.Next() {
		var id int64
		var actor, action, target, detail string
		var created time.Time
		if rows.Scan(&id, &actor, &action, &target, &detail, &created) == nil {
			entries = append(entries, map[string]any{
				"id": id, "actor": actor, "action": action, "target": target,
				"detail": detail, "createdAt": formatAdminTime(created),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "count": len(entries)})
}

func (s *Server) adminUserSignInHistory(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	user, err := s.adminUserByID(r.Context(), r.PathValue("id"))
	if err != nil || user.TenantID != sess.ActiveTenantID {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
		return
	}
	limit := 20
	if parsed, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && parsed > 0 && parsed <= 100 {
		limit = parsed
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, action, COALESCE(host(ip), ''), user_agent, detail, created_at
		FROM audit_log
		WHERE tenant_id = $1 AND user_id = $2 AND action LIKE 'auth.%'
		ORDER BY created_at DESC, id DESC
		LIMIT $3
	`, sess.ActiveTenantID, user.ID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SIGN_INS", "Could not load sign-in history")
		return
	}
	defer rows.Close()
	entries := []map[string]any{}
	for rows.Next() {
		var id int64
		var action, ip, userAgent, detail string
		var created time.Time
		if rows.Scan(&id, &action, &ip, &userAgent, &detail, &created) == nil {
			entry := map[string]any{
				"id": id, "action": action, "ip": ip, "device": describeSessionDevice(userAgent),
				"detail": detail, "result": "allowed", "createdAt": formatAdminTime(created),
			}
			if location := s.adminGeoLocation(ip); location != nil {
				entry["location"] = location
			}
			entries = append(entries, entry)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "count": len(entries)})
}

// setAdminPreference atomically writes one JSONB path on the administrator's
// preferences object. Using jsonb_set avoids clobbering language, theme or
// other per-user settings saved by another tab.
func (s *Server) setAdminPreference(ctx context.Context, userID string, path []string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.store.DB.Exec(ctx, `
		UPDATE users
		SET preferences = jsonb_set(COALESCE(preferences, '{}'::jsonb), $2::text[], $3::jsonb, true),
		    updated_at = now()
		WHERE id = $1
	`, userID, path, encoded)
	return err
}

func (s *Server) removeAdminPreference(ctx context.Context, userID string, path []string) error {
	_, err := s.store.DB.Exec(ctx, `
		UPDATE users
		SET preferences = COALESCE(preferences, '{}'::jsonb) #- $2::text[],
		    updated_at = now()
		WHERE id = $1
	`, userID, path)
	return err
}

func adminPreferenceObject(raw json.RawMessage, key string) map[string]any {
	stored := map[string]any{}
	_ = json.Unmarshal(raw, &stored)
	section, _ := stored[key].(map[string]any)
	if section == nil {
		section = map[string]any{}
	}
	return section
}

// GET /me/dashboard
func (s *Server) adminGetDashboardPreference(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	section := adminPreferenceObject(sess.User.Preferences, "adminDashboard")
	value, _ := section[sess.ActiveTenantID].(map[string]any)
	if value == nil {
		value = map[string]any{}
	}
	defaultTab := normalizeDashboardDefaultTab(dashboardPreferenceString(value, "defaultTab"))
	setup := s.dashboardSetupForSession(r.Context(), sess, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"dashboard": value, "defaultTab": defaultTab,
		"effectiveTab": dashboardEffectiveTab(defaultTab, setup, value),
		"setup":        setup,
	})
}

// PUT /me/dashboard
func (s *Server) adminPutDashboardPreference(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Preset     string   `json:"preset"`
		Layout     []string `json:"layout"`
		Hidden     []string `json:"hidden"`
		DefaultTab string   `json:"defaultTab"`
	}
	if err := decodeJSON(w, r, &body, portalMaxPreference); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	allowedPresets := map[string]bool{"essentials": true, "operations": true, "security": true, "custom": true}
	if !allowedPresets[body.Preset] {
		writeError(w, http.StatusBadRequest, "DASHBOARD_PRESET", "Choose a valid dashboard preset")
		return
	}
	section := adminPreferenceObject(sess.User.Preferences, "adminDashboard")
	current, _ := section[sess.ActiveTenantID].(map[string]any)
	defaultTab := dashboardPreferenceString(current, "defaultTab")
	if candidate := strings.ToLower(strings.TrimSpace(body.DefaultTab)); candidate != "" {
		if !dashboardDefaultTabs[candidate] {
			writeError(w, http.StatusBadRequest, "DASHBOARD_DEFAULT_TAB", "Choose a valid default dashboard tab")
			return
		}
		defaultTab = candidate
	}
	defaultTab = normalizeDashboardDefaultTab(defaultTab)
	validate := func(values []string) ([]string, bool) {
		if len(values) > 40 {
			return nil, false
		}
		result := make([]string, 0, len(values))
		seen := map[string]bool{}
		for _, value := range values {
			value = strings.TrimSpace(value)
			if !portalKeyPattern.MatchString(value) || seen[value] {
				continue
			}
			seen[value] = true
			result = append(result, value)
		}
		return result, true
	}
	layout, ok := validate(body.Layout)
	if !ok {
		writeError(w, http.StatusBadRequest, "DASHBOARD_LAYOUT", "The dashboard layout is too large")
		return
	}
	hidden, ok := validate(body.Hidden)
	if !ok {
		writeError(w, http.StatusBadRequest, "DASHBOARD_HIDDEN", "The hidden widget list is too large")
		return
	}
	value := map[string]any{
		"preset": body.Preset, "layout": layout, "hidden": hidden, "defaultTab": defaultTab,
		"updatedAt": time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.setAdminPreference(r.Context(), sess.User.ID, []string{"adminDashboard", sess.ActiveTenantID}, value); err != nil {
		writeError(w, http.StatusInternalServerError, "DASHBOARD", "Could not save the dashboard layout")
		return
	}
	setup := s.dashboardSetupForSession(r.Context(), sess, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"dashboard": value, "defaultTab": defaultTab,
		"effectiveTab": dashboardEffectiveTab(defaultTab, setup, value),
		"setup":        setup,
	})
}

// POST /me/dashboard/setup
func (s *Server) adminPutDashboardSetup(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(w, r, &body, 16*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action != "dismiss" && action != "remind_later" && action != "reset" {
		writeError(w, http.StatusBadRequest, "DASHBOARD_SETUP_ACTION", "Choose dismiss, remind_later or reset")
		return
	}
	section := adminPreferenceObject(sess.User.Preferences, "adminDashboardSetup")
	value, _ := section[sess.ActiveTenantID].(map[string]any)
	if value == nil {
		value = map[string]any{}
	}
	now := time.Now().UTC()
	switch action {
	case "dismiss":
		value["dismissed"] = true
		value["remindAfter"] = ""
	case "remind_later":
		value["dismissed"] = false
		value["remindAfter"] = now.Add(24 * time.Hour).Format(time.RFC3339)
	case "reset":
		if err := s.removeAdminPreference(r.Context(), sess.User.ID, []string{"adminDashboardSetup", sess.ActiveTenantID}); err != nil {
			writeError(w, http.StatusInternalServerError, "DASHBOARD_SETUP", "Could not reset the setup guide")
			return
		}
		value = map[string]any{}
	}
	if action != "reset" {
		value["updatedAt"] = now.Format(time.RFC3339)
		if err := s.setAdminPreference(r.Context(), sess.User.ID, []string{"adminDashboardSetup", sess.ActiveTenantID}, value); err != nil {
			writeError(w, http.StatusInternalServerError, "DASHBOARD_SETUP", "Could not save the setup guide state")
			return
		}
	}
	setup := s.dashboardSetupForSession(r.Context(), sess, now)
	setup.Reminder = dashboardSetupReminderFromValue(value, setup.Complete, now)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "setup": setup})
}

// GET /me/user-draft
func (s *Server) adminGetUserDraft(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	section := adminPreferenceObject(sess.User.Preferences, "adminUserDraft")
	value, _ := section[sess.ActiveTenantID].(map[string]any)
	if value == nil {
		value = map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": value})
}

// PUT /me/user-draft
func (s *Server) adminPutUserDraft(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Draft map[string]any `json:"draft"`
	}
	if err := decodeJSON(w, r, &body, portalMaxDraft); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	allowed := map[string]string{
		"name": "text", "username": "text", "domain": "text", "role": "text",
		"status": "text", "title": "text", "department": "text", "employeeId": "text",
		"managerEmail": "text", "quotaGb": "number", "orgUnitId": "text",
		"aliases": "text", "sendWelcome": "bool",
	}
	clean := map[string]any{}
	for key, value := range body.Draft {
		kind, ok := allowed[key]
		if !ok {
			continue
		}
		switch kind {
		case "text":
			text, ok := value.(string)
			if !ok || len(text) > 1000 {
				writeError(w, http.StatusBadRequest, "USER_DRAFT", "A draft field is too long")
				return
			}
			clean[key] = strings.TrimSpace(text)
		case "number":
			number, ok := value.(float64)
			if !ok || number < 0 || number > 1024 {
				writeError(w, http.StatusBadRequest, "USER_DRAFT", "The storage quota in the draft is invalid")
				return
			}
			clean[key] = number
		case "bool":
			boolean, ok := value.(bool)
			if !ok {
				writeError(w, http.StatusBadRequest, "USER_DRAFT", "A draft field has the wrong type")
				return
			}
			clean[key] = boolean
		}
	}
	value := map[string]any{"fields": clean, "updatedAt": time.Now().UTC().Format(time.RFC3339)}
	if err := s.setAdminPreference(r.Context(), sess.User.ID, []string{"adminUserDraft", sess.ActiveTenantID}, value); err != nil {
		writeError(w, http.StatusInternalServerError, "USER_DRAFT", "Could not save the user draft")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": value})
}

// DELETE /me/user-draft
func (s *Server) adminDeleteUserDraft(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	if err := s.removeAdminPreference(r.Context(), sess.User.ID, []string{"adminUserDraft", sess.ActiveTenantID}); err != nil {
		writeError(w, http.StatusInternalServerError, "USER_DRAFT", "Could not discard the user draft")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
