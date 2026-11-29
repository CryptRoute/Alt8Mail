package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	traceDefaultRetentionDays = 10
	traceMaxRetentionDays     = 90
)

type traceFilterInput struct {
	Preset    string   `json:"preset"`
	Sender    []string `json:"sender"`
	Recipient []string `json:"recipient"`
	Subject   string   `json:"subject"`
	Status    string   `json:"status"`
	Direction string   `json:"direction"`
	MessageID string   `json:"messageId"`
	TraceID   string   `json:"traceId"`
	ClientIP  string   `json:"clientIp"`
	Query     string   `json:"q"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	Page      int      `json:"page,omitempty"`
	Limit     int      `json:"limit,omitempty"`
}

type traceFilters struct {
	Preset          string
	Sender          []string
	Recipient       []string
	Subject         string
	Statuses        []string
	Direction       string
	MessageID       string
	TraceID         string
	ClientIP        string
	Query           string
	From            time.Time
	To              time.Time
	Page            int
	Limit           int
	RetentionDays   int
	RetentionCutoff time.Time
	PrimaryDomain   string
}

type traceEvent struct {
	ID              int64
	EventAt         time.Time
	Sender          string
	Recipient       string
	Domain          string
	Direction       string
	Status          string
	SizeBytes       int64
	DelaySeconds    int
	QueueID         string
	MessageID       string
	TraceID         string
	Subject         string
	ClientIP        string
	ConnectorID     string
	RuleIDsJSON     string
	AuthResultsJSON string
	RecipientCount  int
	Relay           string
}

type traceQueryRecord struct {
	ID         string
	Name       string
	Visibility string
	Kind       string
	Query      []byte
	OwnerID    string
	OwnerName  string
	CreatedAt  time.Time
	LastRunAt  *time.Time
}

func (s *Server) traceRetentionDays(sess *adminSessionRecord) int {
	days := tenantPolicyFromSettings(sess.ActiveTenant.Settings).Mail.TraceRetentionDays
	if days < 1 || days > traceMaxRetentionDays {
		return traceDefaultRetentionDays
	}
	return days
}

func (s *Server) tracePrimaryDomain(ctx context.Context, tenantID string) string {
	var domain string
	_ = s.store.DB.QueryRow(ctx, `
		SELECT domain::text FROM public.mail_domains
		WHERE tenant_id=$1 AND status IN ('verified','manual')
		ORDER BY is_primary DESC, domain LIMIT 1
	`, tenantID).Scan(&domain)
	return strings.ToLower(strings.TrimSpace(domain))
}

func traceInputFromRequest(r *http.Request) traceFilterInput {
	query := r.URL.Query()
	split := func(value string) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, item := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' }) {
			item = strings.ToLower(strings.TrimSpace(item))
			if item != "" && !seen[item] && len(out) < 50 {
				seen[item] = true
				out = append(out, item)
			}
		}
		return out
	}
	page, limit := adminPageParams(r)
	return traceFilterInput{
		Preset: strings.TrimSpace(query.Get("preset")),
		Sender: split(query.Get("sender")), Recipient: split(query.Get("recipient")),
		Subject: strings.TrimSpace(query.Get("subject")), Status: strings.TrimSpace(query.Get("status")),
		Direction: strings.TrimSpace(query.Get("direction")), MessageID: strings.TrimSpace(query.Get("messageId")),
		TraceID: strings.TrimSpace(query.Get("traceId")), ClientIP: strings.TrimSpace(query.Get("clientIp")),
		Query: strings.TrimSpace(query.Get("q")), From: strings.TrimSpace(query.Get("from")),
		To: strings.TrimSpace(query.Get("to")), Page: page, Limit: limit,
	}
}

func parseTraceTime(value string, endOfDay bool) (*time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			if layout == "2006-01-02" && endOfDay {
				parsed = parsed.Add(24*time.Hour - time.Nanosecond)
			}
			parsed = parsed.UTC()
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("invalid trace time %q", value)
}

func validateTraceStatus(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sent", "received", "deferred", "bounced", "rejected", "expired":
		return true
	}
	return false
}

func validateTraceDirection(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "inbound", "outbound", "internal", "unknown":
		return true
	}
	return false
}

func (s *Server) traceFiltersFromInput(ctx context.Context, sess *adminSessionRecord, input traceFilterInput) (traceFilters, error) {
	days := s.traceRetentionDays(sess)
	now := time.Now().UTC()
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	filters := traceFilters{
		Preset: strings.ToLower(strings.TrimSpace(input.Preset)), Sender: input.Sender, Recipient: input.Recipient,
		Subject: strings.TrimSpace(input.Subject), Direction: strings.ToLower(strings.TrimSpace(input.Direction)),
		MessageID: strings.TrimSpace(input.MessageID), TraceID: strings.TrimSpace(input.TraceID),
		ClientIP: strings.TrimSpace(input.ClientIP), Query: strings.TrimSpace(input.Query),
		Page: input.Page, Limit: input.Limit, RetentionDays: days, RetentionCutoff: cutoff,
	}
	for index, value := range filters.Sender {
		filters.Sender[index] = strings.ToLower(strings.TrimSpace(value))
	}
	for index, value := range filters.Recipient {
		filters.Recipient[index] = strings.ToLower(strings.TrimSpace(value))
	}
	if filters.Page < 1 {
		filters.Page = 1
	}
	if filters.Limit < 1 {
		filters.Limit = 50
	}
	if filters.Limit > 200 {
		filters.Limit = 200
	}
	if filters.Direction != "" && !validateTraceDirection(filters.Direction) {
		return filters, fmt.Errorf("invalid trace direction")
	}
	for _, status := range strings.FieldsFunc(input.Status, func(r rune) bool { return r == ',' || r == ';' }) {
		status = strings.ToLower(strings.TrimSpace(status))
		if status == "" {
			continue
		}
		if !validateTraceStatus(status) {
			return filters, fmt.Errorf("invalid trace status")
		}
		filters.Statuses = append(filters.Statuses, status)
	}
	from, err := parseTraceTime(input.From, false)
	if err != nil {
		return filters, err
	}
	to, err := parseTraceTime(input.To, true)
	if err != nil {
		return filters, err
	}
	if from == nil {
		from = &cutoff
	}
	if to == nil {
		to = &now
	}
	filters.From = *from
	filters.To = *to
	filters.PrimaryDomain = s.tracePrimaryDomain(ctx, sess.ActiveTenantID)
	if err := s.applyTracePreset(&filters, now, cutoff, from != nil && strings.TrimSpace(input.From) != "", to != nil && strings.TrimSpace(input.To) != ""); err != nil {
		return filters, err
	}
	if filters.From.Before(cutoff) {
		filters.From = cutoff
	}
	if filters.To.After(now) {
		filters.To = now
	}
	if filters.To.Before(filters.From) {
		return filters, fmt.Errorf("trace end must be after its start")
	}
	if filters.ClientIP != "" && net.ParseIP(filters.ClientIP) == nil {
		return filters, fmt.Errorf("invalid client IP")
	}
	return filters, nil
}

func (s *Server) applyTracePreset(filters *traceFilters, now, cutoff time.Time, fromSet, toSet bool) error {
	if filters.Preset == "" {
		return nil
	}
	window := 24 * time.Hour
	switch filters.Preset {
	case "sent_primary_day", "received_primary_day":
	case "pending_delivery", "quarantined_last7", "failed_last7":
		window = 7 * 24 * time.Hour
	default:
		return fmt.Errorf("unknown trace preset")
	}
	if !fromSet {
		filters.From = now.Add(-window)
	}
	if !toSet {
		filters.To = now
	}
	if filters.From.Before(cutoff) {
		filters.From = cutoff
	}
	switch filters.Preset {
	case "sent_primary_day":
		if filters.Direction == "" {
			filters.Direction = "outbound"
		}
		if filters.PrimaryDomain != "" {
			filters.Sender = append(filters.Sender, "%@"+filters.PrimaryDomain)
		}
	case "received_primary_day":
		if filters.Direction == "" {
			filters.Direction = "inbound"
		}
		if filters.PrimaryDomain != "" {
			filters.Recipient = append(filters.Recipient, "%@"+filters.PrimaryDomain)
		}
	case "pending_delivery":
		if len(filters.Statuses) == 0 {
			filters.Statuses = []string{"deferred"}
		}
	case "quarantined_last7":
		if len(filters.Statuses) == 0 {
			filters.Statuses = []string{"rejected"}
		}
	case "failed_last7":
		if len(filters.Statuses) == 0 {
			filters.Statuses = []string{"bounced", "expired"}
		}
	}
	return nil
}

func traceWhere(filters traceFilters, tenantID string) (string, []any) {
	where := []string{"e.tenant_id=$1", "e.event_at >= $2", "e.event_at <= $3"}
	args := []any{tenantID, filters.From, filters.To}
	add := func(expr string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(expr, len(args)))
	}
	if len(filters.Sender) > 0 {
		exact := []string{}
		domains := []string{}
		for _, value := range filters.Sender {
			if strings.HasPrefix(value, "%@") {
				domains = append(domains, strings.TrimPrefix(value, "%@"))
			} else {
				exact = append(exact, value)
			}
		}
		if len(exact) > 0 {
			add("lower(e.sender::text) = ANY($%d)", exact)
		}
		for _, domain := range domains {
			add("lower(e.sender::text) LIKE $%d", "%@"+domain)
		}
	}
	if len(filters.Recipient) > 0 {
		exact := []string{}
		domains := []string{}
		for _, value := range filters.Recipient {
			if strings.HasPrefix(value, "%@") {
				domains = append(domains, strings.TrimPrefix(value, "%@"))
			} else {
				exact = append(exact, value)
			}
		}
		if len(exact) > 0 {
			add("lower(e.recipient::text) = ANY($%d)", exact)
		}
		for _, domain := range domains {
			add("lower(e.recipient::text) LIKE $%d", "%@"+domain)
		}
	}
	if filters.Subject != "" {
		add("e.subject ILIKE $%d", "%"+filters.Subject+"%")
	}
	if len(filters.Statuses) > 0 {
		add("e.status = ANY($%d)", filters.Statuses)
	}
	if filters.Direction != "" {
		add("e.direction = $%d", filters.Direction)
	}
	if filters.MessageID != "" {
		add("lower(e.message_id) = lower($%d)", filters.MessageID)
	}
	if filters.TraceID != "" {
		add("lower(e.trace_id) = lower($%d)", filters.TraceID)
	}
	if filters.ClientIP != "" {
		add("e.client_ip = $%d::inet", filters.ClientIP)
	}
	if filters.Query != "" {
		args = append(args, "%"+filters.Query+"%")
		last := len(args)
		where = append(where, fmt.Sprintf("(e.sender::text ILIKE $%d OR e.recipient::text ILIKE $%d OR e.subject ILIKE $%d OR e.queue_id ILIKE $%d OR e.message_id ILIKE $%d OR e.trace_id ILIKE $%d)", last, last, last, last, last, last))
	}
	return strings.Join(where, " AND "), args
}

const traceColumns = `
	e.id, e.event_at, e.sender::text, e.recipient::text, e.domain::text, e.direction, e.status,
	e.size_bytes, e.delay_seconds, COALESCE(e.queue_id,''), COALESCE(e.message_id,''),
	COALESCE(e.trace_id,''), COALESCE(e.subject,''), COALESCE(e.client_ip::text,''),
	COALESCE(e.connector_id,''), COALESCE(array_to_json(e.rule_ids)::text,'[]'),
	COALESCE(e.auth_results::text,'{}'), e.recipient_count, COALESCE(e.relay,'')
`
const traceSelect = traceColumns + `
FROM control.mail_events e
`

func scanTraceEvent(row interface{ Scan(...any) error }) (traceEvent, bool) {
	var event traceEvent
	if err := row.Scan(&event.ID, &event.EventAt, &event.Sender, &event.Recipient, &event.Domain,
		&event.Direction, &event.Status, &event.SizeBytes, &event.DelaySeconds, &event.QueueID,
		&event.MessageID, &event.TraceID, &event.Subject, &event.ClientIP, &event.ConnectorID,
		&event.RuleIDsJSON, &event.AuthResultsJSON, &event.RecipientCount, &event.Relay); err != nil {
		return event, false
	}
	return event, true
}

func traceRuleIDs(raw string) []string {
	out := []string{}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		out = []string{}
	}
	return out
}

func traceAuthResults(raw string) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func traceEventPayload(event traceEvent) map[string]any {
	return map[string]any{
		"id": event.ID, "eventAt": formatAdminTime(event.EventAt), "sender": event.Sender,
		"recipient": event.Recipient, "domain": event.Domain, "direction": event.Direction,
		"status": event.Status, "sizeBytes": event.SizeBytes, "delaySeconds": event.DelaySeconds,
		"queueId": event.QueueID, "messageId": event.MessageID, "traceId": event.TraceID,
		"subject": event.Subject, "clientIp": event.ClientIP, "connectorId": event.ConnectorID,
		"ruleIds": traceRuleIDs(event.RuleIDsJSON), "authResults": traceAuthResults(event.AuthResultsJSON),
		"recipientCount": event.RecipientCount, "relay": event.Relay,
	}
}

func (s *Server) writeTraceResults(w http.ResponseWriter, r *http.Request, sess *adminSessionRecord, filters traceFilters) {
	where, args := traceWhere(filters, sess.ActiveTenantID)
	var total int64
	if err := s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM control.mail_events e WHERE `+where, args...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE", "Could not count message trace events")
		return
	}
	offset := (filters.Page - 1) * filters.Limit
	queryArgs := append(append([]any{}, args...), filters.Limit, offset)
	rows, err := s.store.DB.Query(r.Context(), `SELECT `+traceSelect+` WHERE `+where+`
		ORDER BY e.event_at DESC, e.id DESC LIMIT $`+strconv.Itoa(len(queryArgs)-1)+` OFFSET $`+strconv.Itoa(len(queryArgs)), queryArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE", "Could not load message trace events")
		return
	}
	defer rows.Close()
	events := []map[string]any{}
	for rows.Next() {
		if event, ok := scanTraceEvent(rows); ok {
			events = append(events, traceEventPayload(event))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events": events, "total": total, "page": filters.Page, "limit": filters.Limit,
		"retentionDays": filters.RetentionDays, "retentionCutoff": formatAdminTime(filters.RetentionCutoff),
		"from": formatAdminTime(filters.From), "to": formatAdminTime(filters.To),
	})
}

func (s *Server) adminListTrace(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	input := traceInputFromRequest(r)
	filters, err := s.traceFiltersFromInput(r.Context(), sess, input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "TRACE_FILTER", err.Error())
		return
	}
	s.writeTraceResults(w, r, sess, filters)
}

func (s *Server) adminTraceSettings(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	days := s.traceRetentionDays(sess)
	writeJSON(w, http.StatusOK, map[string]any{
		"retentionDays": days, "defaultDays": traceDefaultRetentionDays, "maxDays": traceMaxRetentionDays,
		"retentionCutoff": formatAdminTime(time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)),
	})
}

func (s *Server) adminUpdateTraceSettings(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		RetentionDays int `json:"retentionDays"`
	}
	if !s.decodeBody(w, r, &body, 16*1024) {
		return
	}
	if body.RetentionDays < 1 || body.RetentionDays > traceMaxRetentionDays {
		writeError(w, http.StatusBadRequest, "TRACE_RETENTION", fmt.Sprintf("Trace retention must be between 1 and %d days", traceMaxRetentionDays))
		return
	}
	settings := map[string]any{}
	_ = json.Unmarshal(sess.ActiveTenant.Settings, &settings)
	mail, _ := settings["mail"].(map[string]any)
	if mail == nil {
		mail = map[string]any{}
	}
	mail["traceRetentionDays"] = body.RetentionDays
	settings["mail"] = mail
	raw, _ := json.Marshal(settings)
	if _, err := s.store.DB.Exec(r.Context(), `UPDATE tenants SET settings=$2, updated_at=now() WHERE id=$1`, sess.ActiveTenantID, raw); err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE_RETENTION", "Could not save trace retention")
		return
	}
	deleted, _ := s.store.DB.Exec(r.Context(), `
		DELETE FROM control.mail_events
		WHERE tenant_id=$1 AND event_at < now() - ($2::int || ' days')::interval
	`, sess.ActiveTenantID, body.RetentionDays)
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.trace_settings_updated", "Message trace retention",
		fmt.Sprintf("Set trace retention to %d days", body.RetentionDays), map[string]any{
			"tenantId": sess.ActiveTenantID, "retentionDays": body.RetentionDays, "deleted": deleted.RowsAffected(),
		})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "retentionDays": body.RetentionDays,
		"retentionCutoff": formatAdminTime(time.Now().UTC().Add(-time.Duration(body.RetentionDays) * 24 * time.Hour)),
		"deleted":         deleted.RowsAffected(),
	})
}

func (s *Server) adminGetTraceEvent(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id, _ := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if id <= 0 {
		writeError(w, http.StatusNotFound, "TRACE_NOT_FOUND", "Trace event not found")
		return
	}
	var event traceEvent
	var rawEvent, detail, rawMessage, messageSource string
	var enrichedAt *time.Time
	err := s.store.DB.QueryRow(r.Context(), `SELECT `+traceColumns+`,
		COALESCE(e.raw,''), COALESCE(e.detail,''), COALESCE(e.raw_message,''), COALESCE(e.message_source,''), e.message_enriched_at
		FROM control.mail_events e WHERE e.id=$1 AND e.tenant_id=$2`, id, sess.ActiveTenantID).Scan(
		&event.ID, &event.EventAt, &event.Sender, &event.Recipient, &event.Domain, &event.Direction,
		&event.Status, &event.SizeBytes, &event.DelaySeconds, &event.QueueID, &event.MessageID,
		&event.TraceID, &event.Subject, &event.ClientIP, &event.ConnectorID, &event.RuleIDsJSON,
		&event.AuthResultsJSON, &event.RecipientCount, &event.Relay, &rawEvent, &detail,
		&rawMessage, &messageSource, &enrichedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "TRACE_NOT_FOUND", "Trace event not found")
		return
	}
	retentionDays := s.traceRetentionDays(sess)
	if event.EventAt.Before(time.Now().UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)) {
		writeError(w, http.StatusNotFound, "TRACE_NOT_FOUND", "Trace event is outside the retention window")
		return
	}
	timeline := []map[string]any{}
	rows, queryErr := s.store.DB.Query(r.Context(), `
		SELECT id, event_at, status, direction, relay, detail, raw
		FROM control.mail_events
		WHERE tenant_id=$1 AND (
			($2 <> '' AND queue_id=$2) OR ($3 <> '' AND message_id=$3) OR ($4 <> '' AND trace_id=$4)
		)
		ORDER BY event_at, id LIMIT 100
	`, sess.ActiveTenantID, event.QueueID, event.MessageID, event.TraceID)
	if queryErr == nil {
		for rows.Next() {
			var id int64
			var at time.Time
			var status, direction, relay, rowDetail, raw string
			if rows.Scan(&id, &at, &status, &direction, &relay, &rowDetail, &raw) == nil {
				timeline = append(timeline, map[string]any{
					"id": id, "eventAt": formatAdminTime(at), "status": status, "direction": direction,
					"relay": relay, "detail": rowDetail, "raw": raw,
				})
			}
		}
		rows.Close()
	}
	if len(timeline) == 0 {
		timeline = append(timeline, map[string]any{
			"id": event.ID, "eventAt": formatAdminTime(event.EventAt), "status": event.Status,
			"direction": event.Direction, "relay": event.Relay, "detail": detail, "raw": rawEvent,
		})
	}
	payload := traceEventPayload(event)
	payload["timeline"] = timeline
	payload["headers"] = traceHeaders(rawMessage)
	payload["rawEvent"] = rawEvent
	payload["detail"] = detail
	payload["messageSource"] = messageSource
	if enrichedAt != nil {
		payload["messageEnrichedAt"] = formatAdminTime(*enrichedAt)
	}
	payload["retentionDays"] = retentionDays
	payload["retentionCutoff"] = formatAdminTime(time.Now().UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour))
	writeJSON(w, http.StatusOK, map[string]any{"event": payload})
}

func traceHeaders(raw string) map[string]string {
	headers := map[string]string{}
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	if index := strings.Index(text, "\n\n"); index >= 0 {
		text = text[:index]
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if index := strings.Index(line, ":"); index > 0 {
			key := strings.TrimSpace(line[:index])
			value := strings.TrimSpace(line[index+1:])
			if key != "" && len(headers) < 80 {
				headers[strings.ToLower(key)] = truncate(value, 1000)
			}
		}
	}
	return headers
}

func (s *Server) adminExportTrace(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	input := traceInputFromRequest(r)
	filters, err := s.traceFiltersFromInput(r.Context(), sess, input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "TRACE_FILTER", err.Error())
		return
	}
	where, args := traceWhere(filters, sess.ActiveTenantID)
	rows, err := s.store.DB.Query(r.Context(), `SELECT `+traceSelect+` WHERE `+where+`
		ORDER BY e.event_at DESC, e.id DESC`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE_EXPORT", "Could not export trace events")
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="message-trace.csv"`)
	writer := csv.NewWriter(w)
	defer writer.Flush()
	_ = writer.Write([]string{"id", "event_at", "sender", "recipient", "subject", "direction", "status",
		"size_bytes", "queue_id", "message_id", "trace_id", "client_ip", "connector_id", "relay"})
	exported := int64(0)
	for rows.Next() {
		event, ok := scanTraceEvent(rows)
		if !ok {
			continue
		}
		exported++
		_ = writer.Write([]string{
			strconv.FormatInt(event.ID, 10), formatAdminTime(event.EventAt), traceCSVSafe(event.Sender),
			traceCSVSafe(event.Recipient), traceCSVSafe(event.Subject), event.Direction, event.Status,
			strconv.FormatInt(event.SizeBytes, 10), traceCSVSafe(event.QueueID), traceCSVSafe(event.MessageID),
			traceCSVSafe(event.TraceID), traceCSVSafe(event.ClientIP), traceCSVSafe(event.ConnectorID), traceCSVSafe(event.Relay),
		})
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.trace_export", "Message trace",
		"Exported message trace CSV", map[string]any{
			"tenantId": sess.ActiveTenantID, "rows": exported, "filters": input,
		})
}

func (s *Server) adminExportTraceJSON(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	input := traceInputFromRequest(r)
	filters, err := s.traceFiltersFromInput(r.Context(), sess, input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "TRACE_FILTER", err.Error())
		return
	}
	where, args := traceWhere(filters, sess.ActiveTenantID)
	rows, err := s.store.DB.Query(r.Context(), `SELECT `+traceSelect+` WHERE `+where+`
		ORDER BY e.event_at DESC, e.id DESC`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE_EXPORT", "Could not export trace events")
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="message-trace.json"`)
	_, _ = w.Write([]byte(`{"events":[`))
	encoder := json.NewEncoder(w)
	exported := 0
	for rows.Next() {
		event, ok := scanTraceEvent(rows)
		if !ok {
			continue
		}
		if exported > 0 {
			_, _ = w.Write([]byte(`,`))
		}
		_ = encoder.Encode(traceEventPayload(event))
		exported++
	}
	_, _ = w.Write([]byte(`],"count":` + strconv.Itoa(exported) + `}`))
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.trace_export", "Message trace",
		"Exported message trace JSON", map[string]any{"tenantId": sess.ActiveTenantID, "rows": exported, "filters": input})
}

func traceCSVSafe(value string) string {
	if value == "" {
		return value
	}
	trimmed := strings.TrimLeft(value, " \t\r")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	}
	return value
}

func (s *Server) ensureDefaultTraceQueries(ctx context.Context, tenantID string) {
	defaults := []struct{ slug, name, preset string }{
		{"sent", "Sent from my primary domain (last day)", "sent_primary_day"},
		{"received", "Received by my primary domain (last day)", "received_primary_day"},
		{"pending", "Messages pending delivery to my organization", "pending_delivery"},
		{"quarantined", "Rejected or quarantined messages (last 7 days)", "quarantined_last7"},
		{"failed", "Failed messages (last 7 days)", "failed_last7"},
	}
	tenantKey := strings.ReplaceAll(tenantID, "-", "")
	for _, item := range defaults {
		query, _ := json.Marshal(map[string]any{"preset": item.preset})
		_, _ = s.store.DB.Exec(ctx, `
			INSERT INTO public.mail_trace_queries (id, tenant_id, name, visibility, kind, query)
			VALUES ($1,$2,$3,'shared','default',$4::jsonb)
			ON CONFLICT (id) DO NOTHING
		`, "trace-default-"+item.slug+"-"+tenantKey, tenantID, item.name, string(query))
	}
}

func (s *Server) adminListTraceQueries(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
	if scope == "" {
		scope = "default"
	}
	if scope != "default" && scope != "custom" && scope != "autosaved" && scope != "downloadable" {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY_SCOPE", "Choose default, custom, autosaved or downloadable")
		return
	}
	if scope == "default" {
		s.ensureDefaultTraceQueries(r.Context(), sess.ActiveTenantID)
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT q.id, q.name, q.visibility, q.kind, q.query, COALESCE(q.owner_user_id::text,''),
		       COALESCE(u.name,''), q.created_at, q.last_run_at
		FROM public.mail_trace_queries q
		LEFT JOIN public.users u ON u.id=q.owner_user_id
		WHERE q.tenant_id=$1 AND q.kind=$2
		  AND (q.kind='default' OR q.visibility='shared' OR q.owner_user_id=$3)
		ORDER BY q.created_at
	`, sess.ActiveTenantID, scope, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE_QUERIES", "Could not load saved trace queries")
		return
	}
	defer rows.Close()
	queries := []map[string]any{}
	for rows.Next() {
		record, ok := scanTraceQuery(rows)
		if ok {
			queries = append(queries, traceQueryPayload(record, sess))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"queries": queries, "scope": scope, "downloadableAvailable": false,
	})
}

func scanTraceQuery(row interface{ Scan(...any) error }) (traceQueryRecord, bool) {
	var record traceQueryRecord
	if err := row.Scan(&record.ID, &record.Name, &record.Visibility, &record.Kind, &record.Query,
		&record.OwnerID, &record.OwnerName, &record.CreatedAt, &record.LastRunAt); err != nil {
		return record, false
	}
	return record, true
}

func traceQueryPayload(record traceQueryRecord, sess *adminSessionRecord) map[string]any {
	return map[string]any{
		"id": record.ID, "name": record.Name, "visibility": record.Visibility, "kind": record.Kind,
		"query": json.RawMessage(record.Query), "ownerId": record.OwnerID, "ownerName": record.OwnerName,
		"createdAt": formatAdminTime(record.CreatedAt), "lastRunAt": formatAdminTimePtr(record.LastRunAt),
		"isDefault": record.Kind == "default", "canEdit": record.Kind != "default" &&
			(record.OwnerID == sess.User.ID || sess.can("mailflow.manage")),
	}
}

func (s *Server) adminSaveTraceQuery(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Name       string          `json:"name"`
		Visibility string          `json:"visibility"`
		Kind       string          `json:"kind"`
		Query      json.RawMessage `json:"query"`
	}
	if !s.decodeBody(w, r, &body, 128*1024) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 160 {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY", "Give the saved query a name")
		return
	}
	visibility := strings.ToLower(strings.TrimSpace(body.Visibility))
	if visibility == "" {
		visibility = "private"
	}
	if visibility != "private" && visibility != "shared" {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY", "Choose private or shared visibility")
		return
	}
	if visibility == "shared" && !sess.can("mailflow.manage") {
		writeError(w, http.StatusForbidden, "TRACE_QUERY", "Shared trace queries require mailflow.manage")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(body.Kind))
	if kind == "" {
		kind = "custom"
	}
	if kind != "custom" && kind != "autosaved" {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY", "Choose custom or autosaved query type")
		return
	}
	var query map[string]any
	if err := json.Unmarshal(body.Query, &query); err != nil {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY", "The trace query must be a JSON object")
		return
	}
	id := newID("traceq")
	if _, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.mail_trace_queries (id, tenant_id, owner_user_id, name, visibility, kind, query)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb)
	`, id, sess.ActiveTenantID, sess.User.ID, name, visibility, kind, string(body.Query)); err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE_QUERY", "Could not save the trace query")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.trace_query_saved", name, "Saved message trace query",
		map[string]any{"tenantId": sess.ActiveTenantID, "queryId": id, "visibility": visibility, "kind": kind})
	rows, _ := s.store.DB.Query(r.Context(), `
		SELECT q.id, q.name, q.visibility, q.kind, q.query, COALESCE(q.owner_user_id::text,''),
		       COALESCE(u.name,''), q.created_at, q.last_run_at
		FROM public.mail_trace_queries q LEFT JOIN public.users u ON u.id=q.owner_user_id
		WHERE q.id=$1 AND q.tenant_id=$2
	`, id, sess.ActiveTenantID)
	if rows != nil {
		defer rows.Close()
		if rows.Next() {
			if record, ok := scanTraceQuery(rows); ok {
				writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "query": traceQueryPayload(record, sess)})
				return
			}
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": id})
}

func (s *Server) traceQueryByID(ctx context.Context, tenantID, id string) (traceQueryRecord, error) {
	var record traceQueryRecord
	rows, err := s.store.DB.Query(ctx, `
		SELECT q.id, q.name, q.visibility, q.kind, q.query, COALESCE(q.owner_user_id::text,''),
		       COALESCE(u.name,''), q.created_at, q.last_run_at
		FROM public.mail_trace_queries q LEFT JOIN public.users u ON u.id=q.owner_user_id
		WHERE q.id=$1 AND q.tenant_id=$2
	`, id, tenantID)
	if err != nil {
		return record, err
	}
	defer rows.Close()
	if !rows.Next() {
		return record, fmt.Errorf("not found")
	}
	record, ok := scanTraceQuery(rows)
	if !ok {
		return record, fmt.Errorf("not found")
	}
	return record, nil
}

func (s *Server) adminUpdateTraceQuery(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	record, err := s.traceQueryByID(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "TRACE_QUERY_NOT_FOUND", "Saved trace query not found")
		return
	}
	if record.Kind == "default" {
		writeError(w, http.StatusConflict, "TRACE_QUERY", "Default trace queries cannot be edited")
		return
	}
	if record.OwnerID != sess.User.ID && !sess.can("mailflow.manage") {
		writeError(w, http.StatusForbidden, "TRACE_QUERY", "You cannot edit this trace query")
		return
	}
	var body struct {
		Name       *string         `json:"name"`
		Visibility *string         `json:"visibility"`
		Query      json.RawMessage `json:"query"`
	}
	if !s.decodeBody(w, r, &body, 128*1024) {
		return
	}
	name := record.Name
	if body.Name != nil {
		name = strings.TrimSpace(*body.Name)
	}
	if name == "" || len([]rune(name)) > 160 {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY", "Give the saved query a name")
		return
	}
	visibility := record.Visibility
	if body.Visibility != nil {
		visibility = strings.ToLower(strings.TrimSpace(*body.Visibility))
	}
	if visibility != "private" && visibility != "shared" {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY", "Choose private or shared visibility")
		return
	}
	if visibility == "shared" && !sess.can("mailflow.manage") {
		writeError(w, http.StatusForbidden, "TRACE_QUERY", "Shared trace queries require mailflow.manage")
		return
	}
	query := record.Query
	if len(body.Query) > 0 {
		var parsed map[string]any
		if err := json.Unmarshal(body.Query, &parsed); err != nil {
			writeError(w, http.StatusBadRequest, "TRACE_QUERY", "The trace query must be a JSON object")
			return
		}
		query = body.Query
	}
	if _, err := s.store.DB.Exec(r.Context(), `
		UPDATE public.mail_trace_queries SET name=$3, visibility=$4, query=$5::jsonb WHERE id=$1 AND tenant_id=$2
	`, record.ID, sess.ActiveTenantID, name, visibility, string(query)); err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE_QUERY", "Could not save the trace query")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.trace_query_updated", name, "Updated message trace query",
		map[string]any{"tenantId": sess.ActiveTenantID, "queryId": record.ID})
	record.Name, record.Visibility, record.Query = name, visibility, query
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "query": traceQueryPayload(record, sess)})
}

func (s *Server) adminDeleteTraceQuery(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	record, err := s.traceQueryByID(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "TRACE_QUERY_NOT_FOUND", "Saved trace query not found")
		return
	}
	if record.Kind == "default" {
		writeError(w, http.StatusConflict, "TRACE_QUERY", "Default trace queries cannot be deleted")
		return
	}
	if record.OwnerID != sess.User.ID && !sess.can("mailflow.manage") {
		writeError(w, http.StatusForbidden, "TRACE_QUERY", "You cannot delete this trace query")
		return
	}
	if _, err := s.store.DB.Exec(r.Context(), `DELETE FROM public.mail_trace_queries WHERE id=$1 AND tenant_id=$2`, record.ID, sess.ActiveTenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "TRACE_QUERY", "Could not delete the trace query")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.trace_query_deleted", record.Name, "Deleted message trace query",
		map[string]any{"tenantId": sess.ActiveTenantID, "queryId": record.ID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminRunTraceQuery(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	record, err := s.traceQueryByID(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "TRACE_QUERY_NOT_FOUND", "Saved trace query not found")
		return
	}
	if record.Visibility == "private" && record.OwnerID != sess.User.ID {
		writeError(w, http.StatusNotFound, "TRACE_QUERY_NOT_FOUND", "Saved trace query not found")
		return
	}
	var input traceFilterInput
	if err := json.Unmarshal(record.Query, &input); err != nil {
		writeError(w, http.StatusBadRequest, "TRACE_QUERY", "Saved trace query is not valid")
		return
	}
	input.Page, input.Limit = 1, 50
	filters, err := s.traceFiltersFromInput(r.Context(), sess, input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "TRACE_FILTER", err.Error())
		return
	}
	_, _ = s.store.DB.Exec(r.Context(), `UPDATE public.mail_trace_queries SET last_run_at=now() WHERE id=$1 AND tenant_id=$2`, record.ID, sess.ActiveTenantID)
	s.writeTraceResults(w, r, sess, filters)
}

func (s *Server) registerAdminTraceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /mail-flow/trace", s.adminRequirePermission("mailflow.read", s.adminListTrace))
	mux.HandleFunc("GET /mail-flow/trace/settings", s.adminRequirePermission("mailflow.read", s.adminTraceSettings))
	mux.HandleFunc("PATCH /mail-flow/trace/settings", s.adminRequirePermission("mailflow.manage", s.adminUpdateTraceSettings))
	mux.HandleFunc("GET /mail-flow/trace/export.csv", s.adminRequirePermission("mailflow.trace", s.adminExportTrace))
	mux.HandleFunc("GET /mail-flow/trace/export.json", s.adminRequirePermission("mailflow.trace", s.adminExportTraceJSON))
	mux.HandleFunc("GET /mail-flow/trace/{id}", s.adminRequirePermission("mailflow.read", s.adminGetTraceEvent))
	mux.HandleFunc("GET /mail-flow/queries", s.adminRequirePermission("mailflow.read", s.adminListTraceQueries))
	mux.HandleFunc("POST /mail-flow/queries", s.adminRequirePermission("mailflow.trace", s.adminSaveTraceQuery))
	mux.HandleFunc("PATCH /mail-flow/queries/{id}", s.adminRequirePermission("mailflow.trace", s.adminUpdateTraceQuery))
	mux.HandleFunc("DELETE /mail-flow/queries/{id}", s.adminRequirePermission("mailflow.trace", s.adminDeleteTraceQuery))
	mux.HandleFunc("POST /mail-flow/queries/{id}/run", s.adminRequirePermission("mailflow.trace", s.adminRunTraceQuery))
}
