package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	reportDefaultRowLimit       = 10000
	reportMaxRowLimit           = 1000000
	reportDefaultRetentionDays  = 30
	reportMaxRetentionDays      = 365
	reportRunTimeout            = 2 * time.Hour
	reportMaxSchedulesPerTenant = 50
	reportMaxScheduleRecipients = 20
	reportMaxActiveRuns         = 8
)

type mailReportColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type mailReportSpec struct {
	Key         string             `json:"key"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Category    string             `json:"category"`
	DefaultDays int                `json:"defaultDays"`
	Columns     []mailReportColumn `json:"columns"`
	Filters     []string           `json:"filters"`
}

func reportColumns(pairs ...string) []mailReportColumn {
	columns := make([]mailReportColumn, 0, len(pairs)/2)
	for index := 0; index+1 < len(pairs); index += 2 {
		columns = append(columns, mailReportColumn{Key: pairs[index], Label: pairs[index+1]})
	}
	return columns
}

var eventReportColumns = reportColumns(
	"eventAt", "Time",
	"queueId", "Queue ID",
	"messageId", "Message ID",
	"sender", "Sender",
	"recipient", "Recipient",
	"domain", "Domain",
	"direction", "Direction",
	"status", "Status",
	"sizeBytes", "Size (bytes)",
	"delaySeconds", "Delay (s)",
	"relay", "Relay",
	"subject", "Subject",
	"detail", "Detail",
)

var mailReportSpecs = []mailReportSpec{
	{
		Key: "auto_forwarded", Name: "Auto-forwarded messages", Category: "Delivery", DefaultDays: 7,
		Description: "Inbound messages delivered to users who have automatic forwarding enabled, including each configured destination.",
		Columns: append(append([]mailReportColumn{}, eventReportColumns...),
			mailReportColumn{Key: "forwardedTo", Label: "Forwarded to"},
			mailReportColumn{Key: "forwardingUser", Label: "Forwarding user"}),
		Filters: []string{"from", "to", "sender", "recipient", "domain", "status", "q", "limit"},
	},
	{
		Key: "inbound_messages", Name: "Inbound messages", Category: "Delivery", DefaultDays: 7,
		Description: "Messages accepted for your organization, with sender, recipient, status and delivery detail.",
		Columns:     eventReportColumns,
		Filters:     []string{"from", "to", "sender", "recipient", "domain", "status", "q", "limit"},
	},
	{
		Key: "outbound_messages", Name: "Outbound messages", Category: "Delivery", DefaultDays: 7,
		Description: "Messages sent from your organization, with delivery status and relay detail.",
		Columns:     eventReportColumns,
		Filters:     []string{"from", "to", "sender", "recipient", "domain", "status", "q", "limit"},
	},
	{
		Key: "ndr_details", Name: "Non-delivery and NDR details", Category: "Delivery", DefaultDays: 7,
		Description: "Bounced, rejected, expired and deferred messages, with the status and reason reported by the mail system.",
		Columns:     eventReportColumns,
		Filters:     []string{"from", "to", "sender", "recipient", "domain", "status", "q", "limit"},
	},
	{
		Key: "queued_deferred", Name: "Queued and deferred messages", Category: "Delivery", DefaultDays: 2,
		Description: "Deferred delivery events plus a live Postfix queue snapshot for your domains when the queue is reachable.",
		Columns: reportColumns(
			"observedAt", "Observed",
			"source", "Source",
			"queueId", "Queue ID",
			"sender", "Sender",
			"recipient", "Recipient",
			"status", "Status",
			"reason", "Reason",
			"sizeBytes", "Size (bytes)",
			"arrival", "Arrival",
			"domain", "Domain",
		),
		Filters: []string{"from", "to", "sender", "recipient", "domain", "status", "q", "limit"},
	},
	{
		Key: "smtp_auth_clients", Name: "SMTP AUTH clients", Category: "Access", DefaultDays: 7,
		Description: "Authenticated clients that submitted mail for your domains, including the source address, SASL user and action.",
		Columns: reportColumns(
			"attemptedAt", "Time",
			"queueId", "Queue ID",
			"sender", "Sender",
			"senderDomain", "Sender domain",
			"recipient", "Recipient",
			"sizeBytes", "Size (bytes)",
			"saslUser", "SASL user",
			"clientAddress", "Client address",
			"action", "Action",
			"reason", "Reason",
		),
		Filters: []string{"from", "to", "sender", "recipient", "domain", "status", "client", "q", "limit"},
	},
	{
		Key: "domain_authentication", Name: "Domain authentication summary", Category: "Security", DefaultDays: 30,
		Description: "DKIM and DMARC readiness for each domain, with DMARC report totals, pass rate and the top failing source.",
		Columns: reportColumns(
			"domain", "Domain",
			"status", "Domain status",
			"dmarcPolicy", "DMARC policy",
			"dkimSelector", "DKIM selector",
			"dkimVerified", "DKIM verified",
			"dmarcVerified", "DMARC verified",
			"reports", "DMARC reports",
			"messages", "Messages",
			"passed", "Passed",
			"failed", "Failed",
			"passRate", "Pass rate (%)",
			"lastReportAt", "Last report",
			"lastReporter", "Last reporter",
			"topFailingSource", "Top failing source",
			"topFailingCount", "Failing messages",
		),
		Filters: []string{"from", "to", "domain", "limit"},
	},
	{
		Key: "transport_rule_matches", Name: "Transport rule matches", Category: "Mail flow", DefaultDays: 7,
		Description: "Transport rule executions with the matching rule, action summary and delivery result.",
		Columns: reportColumns(
			"eventAt", "Time",
			"ruleName", "Rule",
			"ruleId", "Rule ID",
			"action", "Action",
			"result", "Result",
			"messageId", "Message ID",
			"queueId", "Queue ID",
			"durationMs", "Duration (ms)",
		),
		Filters: []string{"from", "to", "status", "q", "limit"},
	},
	{
		Key: "top_senders_recipients", Name: "Top senders and recipients", Category: "Usage", DefaultDays: 7,
		Description: "Highest-volume senders and recipients in the selected period, with message counts and total size.",
		Columns: reportColumns(
			"kind", "Direction",
			"address", "Address",
			"messages", "Messages",
			"bytes", "Bytes",
			"firstSeen", "First seen",
			"lastSeen", "Last seen",
		),
		Filters: []string{"from", "to", "sender", "recipient", "domain", "status", "direction", "q", "limit"},
	},
}

func mailReportSpecByKey(key string) (mailReportSpec, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, spec := range mailReportSpecs {
		if spec.Key == key {
			return spec, true
		}
	}
	return mailReportSpec{}, false
}

func mailReportName(key string) string {
	if spec, ok := mailReportSpecByKey(key); ok {
		return spec.Name
	}
	return key
}

func mailReportCategories() []string {
	categories := []string{}
	seen := map[string]bool{}
	for _, spec := range mailReportSpecs {
		if !seen[spec.Category] {
			seen[spec.Category] = true
			categories = append(categories, spec.Category)
		}
	}
	return categories
}

type mailReportFilters struct {
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Sender    string `json:"sender,omitempty"`
	Recipient string `json:"recipient,omitempty"`
	Domain    string `json:"domain,omitempty"`
	Status    string `json:"status,omitempty"`
	Direction string `json:"direction,omitempty"`
	Client    string `json:"client,omitempty"`
	Query     string `json:"q,omitempty"`
	Limit     int    `json:"limit"`

	fromTime time.Time
	toTime   time.Time
}

func (f *mailReportFilters) setResolvedTimes(from, to time.Time) {
	f.fromTime = from
	f.toTime = to
}

func normalizeMailReportFilters(input mailReportFilters, spec mailReportSpec) (mailReportFilters, error) {
	result := mailReportFilters{
		From:      strings.TrimSpace(input.From),
		To:        strings.TrimSpace(input.To),
		Sender:    strings.ToLower(strings.TrimSpace(input.Sender)),
		Recipient: strings.ToLower(strings.TrimSpace(input.Recipient)),
		Domain:    strings.ToLower(strings.TrimSpace(input.Domain)),
		Status:    "",
		Direction: strings.ToLower(strings.TrimSpace(input.Direction)),
		Client:    strings.ToLower(strings.TrimSpace(input.Client)),
		Query:     strings.TrimSpace(input.Query),
		Limit:     input.Limit,
	}
	if len(result.Sender) > 320 || len(result.Recipient) > 320 || len(result.Domain) > 255 ||
		len(result.Client) > 255 || len(result.Query) > 200 {
		return result, errors.New("A report filter is too long")
	}
	if result.From != "" {
		if _, err := parseTraceTime(result.From, false); err != nil {
			return result, errors.New("The start time is not a valid date or time")
		}
	}
	if result.To != "" {
		if _, err := parseTraceTime(result.To, true); err != nil {
			return result, errors.New("The end time is not a valid date or time")
		}
	}
	if result.Direction != "" {
		if !validateTraceDirection(result.Direction) {
			return result, errors.New("The direction filter must be inbound, outbound, internal or unknown")
		}
	}
	statuses := []string{}
	seen := map[string]bool{}
	for _, raw := range strings.FieldsFunc(input.Status, func(r rune) bool { return r == ',' || r == ';' }) {
		value := strings.ToLower(strings.TrimSpace(raw))
		if value == "" || seen[value] {
			continue
		}
		if len(value) > 40 {
			return result, errors.New("A status filter value is too long")
		}
		seen[value] = true
		statuses = append(statuses, value)
		if len(statuses) >= 20 {
			break
		}
	}
	result.Status = strings.Join(statuses, ",")
	if result.Limit <= 0 {
		result.Limit = reportDefaultRowLimit
	}
	if result.Limit > reportMaxRowLimit {
		result.Limit = reportMaxRowLimit
	}
	for key, value := range map[string]string{
		"sender": result.Sender, "recipient": result.Recipient, "domain": result.Domain,
		"status": result.Status, "direction": result.Direction, "client": result.Client, "q": result.Query,
	} {
		if value != "" && !reportFilterSupported(spec, key) {
			return result, fmt.Errorf("%s is not available for %s", key, spec.Name)
		}
	}
	if spec.Key == "" {
		return result, errors.New("Unknown report")
	}
	return result, nil
}

func reportFilterSupported(spec mailReportSpec, key string) bool {
	for _, allowed := range spec.Filters {
		if allowed == key {
			return true
		}
	}
	return false
}

func resolveMailReportFilters(input mailReportFilters, spec mailReportSpec, now time.Time) (mailReportFilters, error) {
	result := input
	if result.Limit <= 0 {
		result.Limit = reportDefaultRowLimit
	}
	if result.Limit > reportMaxRowLimit {
		result.Limit = reportMaxRowLimit
	}
	from, err := parseTraceTime(result.From, false)
	if err != nil {
		return result, err
	}
	to, err := parseTraceTime(result.To, true)
	if err != nil {
		return result, err
	}
	if from == nil {
		days := spec.DefaultDays
		if days < 1 {
			days = 7
		}
		value := now.UTC().AddDate(0, 0, -days)
		from = &value
	}
	if to == nil {
		value := now.UTC()
		to = &value
	}
	if from.After(*to) {
		return result, errors.New("The start time must be before the end time")
	}
	result.From = from.UTC().Format(time.RFC3339Nano)
	result.To = to.UTC().Format(time.RFC3339Nano)
	result.setResolvedTimes(from.UTC(), to.UTC())
	return result, nil
}

func reportStatusValues(filters mailReportFilters) []string {
	values := []string{}
	for _, raw := range strings.Split(filters.Status, ",") {
		if value := strings.TrimSpace(raw); value != "" {
			values = append(values, value)
		}
	}
	return values
}

type mailReportRun struct {
	ID               string
	TenantID         string
	ReportKey        string
	Filters          []byte
	Format           string
	Status           string
	RowCount         int64
	ArtifactPath     string
	ArtifactBytes    int64
	RequestedByEmail string
	ScheduleID       string
	CreatedAt        time.Time
	StartedAt        *time.Time
	CompletedAt      *time.Time
	ExpiresAt        *time.Time
	Error            string
}

type mailReportSchedule struct {
	ID             string
	TenantID       string
	ReportKey      string
	Filters        []byte
	Format         string
	Cadence        string
	Recipients     []string
	Enabled        bool
	NextRunAt      time.Time
	LastRunAt      *time.Time
	CreatedByEmail string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (s *Server) registerAdminReportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /reports", s.adminRequirePermission("reports.read", s.adminListReports))
	mux.HandleFunc("POST /reports/{key}/run", s.adminRequirePermission("reports.run", s.adminRunReport))
	mux.HandleFunc("GET /reports/runs", s.adminRequirePermission("reports.read", s.adminListReportRuns))
	mux.HandleFunc("GET /reports/runs/{id}", s.adminRequirePermission("reports.read", s.adminGetReportRun))
	mux.HandleFunc("GET /reports/runs/{id}/download", s.adminRequirePermission("reports.run", s.adminDownloadReportRun))
	mux.HandleFunc("GET /reports/schedules", s.adminRequirePermission("reports.read", s.adminListReportSchedules))
	mux.HandleFunc("POST /reports/schedules", s.adminRequirePermission("reports.run", s.adminCreateReportSchedule))
	mux.HandleFunc("PATCH /reports/schedules/{id}", s.adminRequirePermission("reports.run", s.adminUpdateReportSchedule))
	mux.HandleFunc("DELETE /reports/schedules/{id}", s.adminRequirePermission("reports.run", s.adminDeleteReportSchedule))
}

func (s *Server) adminListReports(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"reports":       mailReportSpecs,
		"categories":    mailReportCategories(),
		"retentionDays": s.reportRetentionDays(),
		"maxRows":       reportMaxRowLimit,
	})
}

func (s *Server) adminRunReport(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	spec, ok := mailReportSpecByKey(r.PathValue("key"))
	if !ok {
		writeError(w, http.StatusNotFound, "REPORT_NOT_FOUND", "That report is not in the catalog")
		return
	}
	var body struct {
		Filters mailReportFilters `json:"filters"`
		Format  string            `json:"format"`
	}
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_INPUT", err.Error())
		return
	}
	filters, err := normalizeMailReportFilters(body.Filters, spec)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_FILTER", err.Error())
		return
	}
	filters, err = resolveMailReportFilters(filters, spec, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_FILTER", err.Error())
		return
	}
	format, err := normalizeReportFormat(body.Format)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_FORMAT", err.Error())
		return
	}
	var activeRuns int
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FROM public.mail_report_runs
		WHERE tenant_id=$1 AND status IN ('queued', 'running')
	`, sess.ActiveTenantID).Scan(&activeRuns)
	if activeRuns >= reportMaxActiveRuns {
		writeError(w, http.StatusTooManyRequests, "REPORT_BUSY", "Wait for the organization's queued reports to finish before starting another")
		return
	}
	filtersJSON, _ := json.Marshal(filters)
	runID := newID("rpt")
	now := time.Now().UTC()
	if _, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.mail_report_runs
			(id, tenant_id, report_key, filters, format, status, requested_by, requested_by_email, created_at)
		VALUES ($1, $2, $3, $4, $5, 'queued', $6, $7, $8)
	`, runID, sess.ActiveTenantID, spec.Key, filtersJSON, format, sess.User.ID, sess.User.Email, now); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.report_run", runID,
		"Queued "+spec.Name+" as "+strings.ToUpper(format),
		map[string]any{"reportKey": spec.Key, "format": format, "filters": jsonRaw(filtersJSON)})
	s.wakeReportWorker()
	run, err := s.loadMailReportRun(r.Context(), sess.ActiveTenantID, runID)
	if err != nil {
		writeFromError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": mailReportRunPayload(run)})
}

func normalizeReportFormat(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "csv":
		return "csv", nil
	case "json":
		return "json", nil
	default:
		return "", errors.New("Choose CSV or JSON for report output")
	}
}

func (s *Server) adminListReportRuns(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	query := r.URL.Query()
	page := parseIntDefault(query.Get("page"), 1)
	limit := parseIntDefault(query.Get("limit"), 25)
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 25
	}
	reportKey := strings.ToLower(strings.TrimSpace(query.Get("report")))
	if reportKey != "" {
		if _, ok := mailReportSpecByKey(reportKey); !ok {
			writeError(w, http.StatusBadRequest, "REPORT_NOT_FOUND", "That report is not in the catalog")
			return
		}
	}
	status := strings.ToLower(strings.TrimSpace(query.Get("status")))
	if status != "" && !validReportRunStatus(status) {
		writeError(w, http.StatusBadRequest, "REPORT_STATUS", "Unknown report run status")
		return
	}
	where := []string{"tenant_id = $1"}
	args := []any{sess.ActiveTenantID}
	position := 2
	if reportKey != "" {
		where = append(where, fmt.Sprintf("report_key = $%d", position))
		args = append(args, reportKey)
		position++
	}
	if status != "" {
		where = append(where, fmt.Sprintf("status = $%d", position))
		args = append(args, status)
		position++
	}
	condition := strings.Join(where, " AND ")
	var total int64
	_ = s.store.DB.QueryRow(r.Context(), "SELECT count(*) FROM public.mail_report_runs WHERE "+condition, args...).Scan(&total)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, tenant_id::text, report_key, filters, format, status, row_count, artifact_path,
		       artifact_bytes, COALESCE(requested_by_email, ''), COALESCE(schedule_id, ''),
		       created_at, started_at, completed_at, expires_at, error
		FROM public.mail_report_runs
		WHERE `+condition+`
		ORDER BY created_at DESC
		LIMIT $`+strconv.Itoa(position)+` OFFSET $`+strconv.Itoa(position+1), append(args, limit, (page-1)*limit)...)
	if err != nil {
		writeFromError(w, err)
		return
	}
	defer rows.Close()
	runs := []map[string]any{}
	for rows.Next() {
		run, err := scanMailReportRun(rows)
		if err != nil {
			continue
		}
		runs = append(runs, mailReportRunPayload(run))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"runs": runs, "total": total, "page": page, "limit": limit,
	})
}

func validReportRunStatus(value string) bool {
	switch value {
	case "queued", "running", "completed", "failed", "expired":
		return true
	default:
		return false
	}
}

func (s *Server) adminGetReportRun(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	run, err := s.loadMailReportRun(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "REPORT_RUN_NOT_FOUND", "That report run was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": mailReportRunPayload(run)})
}

func (s *Server) adminDownloadReportRun(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	run, err := s.loadMailReportRun(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "REPORT_RUN_NOT_FOUND", "That report run was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	if run.Status == "expired" {
		writeError(w, http.StatusGone, "REPORT_EXPIRED", "That report artifact has expired")
		return
	}
	if run.Status != "completed" {
		writeError(w, http.StatusConflict, "REPORT_NOT_READY", "That report artifact is not available")
		return
	}
	if run.ExpiresAt != nil && !run.ExpiresAt.After(time.Now()) {
		writeError(w, http.StatusGone, "REPORT_EXPIRED", "That report artifact has expired")
		return
	}
	if !s.reportArtifactPathAllowed(run.TenantID, run.ArtifactPath) {
		writeError(w, http.StatusForbidden, "REPORT_ARTIFACT", "That report artifact is outside the report store")
		return
	}
	file, err := os.Open(run.ArtifactPath)
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusGone, "REPORT_EXPIRED", "That report artifact is no longer available")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || stat.IsDir() {
		writeError(w, http.StatusGone, "REPORT_EXPIRED", "That report artifact is no longer available")
		return
	}
	filename := reportArtifactFilename(run)
	w.Header().Set("Content-Type", reportArtifactContentType(run.Format))
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.report_download", run.ID,
		"Downloaded "+mailReportName(run.ReportKey)+" artifact",
		map[string]any{"reportKey": run.ReportKey, "format": run.Format, "rowCount": run.RowCount})
	http.ServeContent(w, r, filename, run.CreatedAt, file)
}

func reportArtifactContentType(format string) string {
	if format == "json" {
		return "application/json; charset=utf-8"
	}
	return "text/csv; charset=utf-8"
}

func reportArtifactFilename(run mailReportRun) string {
	key := strings.ReplaceAll(run.ReportKey, "_", "-")
	for _, char := range key {
		if !(char == '-' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9') {
			key = "report"
			break
		}
	}
	return key + "-" + run.CreatedAt.UTC().Format("20060102-150405") + "." + run.Format
}

func (s *Server) loadMailReportRun(ctx context.Context, tenantID, id string) (mailReportRun, error) {
	row := s.store.DB.QueryRow(ctx, `
		SELECT id, tenant_id::text, report_key, filters, format, status, row_count, artifact_path,
		       artifact_bytes, COALESCE(requested_by_email, ''), COALESCE(schedule_id, ''),
		       created_at, started_at, completed_at, expires_at, error
		FROM public.mail_report_runs
		WHERE id = $1 AND tenant_id = $2
	`, strings.TrimSpace(id), tenantID)
	run, err := scanMailReportRun(row)
	if err != nil {
		return run, err
	}
	if run.Status == "completed" && run.ExpiresAt != nil && !run.ExpiresAt.After(time.Now()) {
		run.Status = "expired"
		run.Error = "Artifact expired"
		_, _ = s.store.DB.Exec(ctx, `
			UPDATE public.mail_report_runs
			SET status='expired', error='Artifact expired'
			WHERE id=$1 AND tenant_id=$2 AND status='completed'
		`, run.ID, tenantID)
	}
	return run, nil
}

type reportRunScanner interface {
	Scan(dest ...any) error
}

func scanMailReportRun(row reportRunScanner) (mailReportRun, error) {
	var run mailReportRun
	err := row.Scan(&run.ID, &run.TenantID, &run.ReportKey, &run.Filters, &run.Format, &run.Status,
		&run.RowCount, &run.ArtifactPath, &run.ArtifactBytes, &run.RequestedByEmail, &run.ScheduleID,
		&run.CreatedAt, &run.StartedAt, &run.CompletedAt, &run.ExpiresAt, &run.Error)
	return run, err
}

func mailReportRunPayload(run mailReportRun) map[string]any {
	downloadable := run.Status == "completed" && run.ArtifactPath != "" &&
		(run.ExpiresAt == nil || run.ExpiresAt.After(time.Now()))
	return map[string]any{
		"id":            run.ID,
		"reportKey":     run.ReportKey,
		"reportName":    mailReportName(run.ReportKey),
		"format":        run.Format,
		"status":        run.Status,
		"rowCount":      run.RowCount,
		"artifactBytes": run.ArtifactBytes,
		"filters":       jsonRaw(run.Filters),
		"requestedBy":   run.RequestedByEmail,
		"scheduleId":    run.ScheduleID,
		"createdAt":     run.CreatedAt.UTC().Format(time.RFC3339),
		"startedAt":     reportTimePayload(run.StartedAt),
		"completedAt":   reportTimePayload(run.CompletedAt),
		"expiresAt":     reportTimePayload(run.ExpiresAt),
		"error":         run.Error,
		"downloadable":  downloadable,
	}
}

func reportTimePayload(value *time.Time) any {
	if value == nil || value.IsZero() {
		return nil
	}
	return value.UTC().Format(time.RFC3339)
}

func (s *Server) reportArtifactBase() string {
	base := strings.TrimSpace(s.cfg.ReportDir)
	if base == "" {
		base = "./data/reports"
	}
	return base
}

func (s *Server) reportArtifactPathAllowed(tenantID, path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	base, err := filepath.Abs(s.reportArtifactBase())
	if err != nil {
		return false
	}
	target, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	// Report files are created by the service, but resolving symlinks keeps a
	// local write into the report directory from turning a download into a read
	// of an arbitrary file.
	if resolvedBase, err := filepath.EvalSymlinks(base); err == nil {
		if resolvedTarget, err := filepath.EvalSymlinks(target); err == nil {
			base = resolvedBase
			target = resolvedTarget
		}
	}
	relative, err := filepath.Rel(base, target)
	if err != nil || relative == "." || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return false
	}
	tenantDir := filepath.Join(base, tenantID)
	tenantRelative, err := filepath.Rel(tenantDir, target)
	if err != nil || tenantRelative == "." || tenantRelative == ".." ||
		strings.HasPrefix(tenantRelative, ".."+string(os.PathSeparator)) {
		return false
	}
	return true
}

func (s *Server) reportRetentionDays() int {
	days := s.cfg.ReportRetentionDays
	if days < 1 || days > reportMaxRetentionDays {
		return reportDefaultRetentionDays
	}
	return days
}

/* ------------------------------------------------------------
   Scheduled reports
------------------------------------------------------------ */

func (s *Server) adminListReportSchedules(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT s.id, s.tenant_id::text, s.report_key, s.filters, s.format, s.cadence,
		       s.recipients, s.enabled, s.next_run_at, s.last_run_at,
		       COALESCE(u.email::text, ''), s.created_at, s.updated_at
		FROM public.mail_report_schedules s
		LEFT JOIN public.users u ON u.id = s.created_by
		WHERE s.tenant_id = $1
		ORDER BY s.created_at DESC
	`, sess.ActiveTenantID)
	if err != nil {
		writeFromError(w, err)
		return
	}
	defer rows.Close()
	schedules := []map[string]any{}
	for rows.Next() {
		schedule, err := scanMailReportSchedule(rows)
		if err == nil {
			schedules = append(schedules, mailReportSchedulePayload(schedule))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedules": schedules})
}

type mailReportScheduleInput struct {
	ReportKey  string            `json:"reportKey"`
	Filters    mailReportFilters `json:"filters"`
	Format     string            `json:"format"`
	Cadence    string            `json:"cadence"`
	Recipients []string          `json:"recipients"`
	Enabled    *bool             `json:"enabled"`
	NextRunAt  string            `json:"nextRunAt"`
}

func (s *Server) adminCreateReportSchedule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body mailReportScheduleInput
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_SCHEDULE", err.Error())
		return
	}
	spec, ok := mailReportSpecByKey(body.ReportKey)
	if !ok {
		writeError(w, http.StatusBadRequest, "REPORT_NOT_FOUND", "Choose a report from the catalog")
		return
	}
	filters, err := normalizeMailReportFilters(body.Filters, spec)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_FILTER", err.Error())
		return
	}
	format, err := normalizeReportFormat(body.Format)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_FORMAT", err.Error())
		return
	}
	cadence, err := normalizeReportCadence(body.Cadence)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_CADENCE", err.Error())
		return
	}
	recipients, err := normalizeReportRecipients(body.Recipients)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_RECIPIENTS", err.Error())
		return
	}
	nextRun, err := reportNextRunAt(cadence, time.Now().UTC(), body.NextRunAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_NEXT_RUN", err.Error())
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	var count int
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FROM public.mail_report_schedules WHERE tenant_id=$1
	`, sess.ActiveTenantID).Scan(&count)
	if count >= reportMaxSchedulesPerTenant {
		writeError(w, http.StatusBadRequest, "REPORT_SCHEDULE_LIMIT", "This organization has reached its scheduled report limit")
		return
	}
	filtersJSON, _ := json.Marshal(filters)
	scheduleID := newID("rpts")
	now := time.Now().UTC()
	if _, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.mail_report_schedules
			(id, tenant_id, report_key, filters, format, cadence, recipients, enabled,
			 next_run_at, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
	`, scheduleID, sess.ActiveTenantID, spec.Key, filtersJSON, format, cadence, recipients,
		enabled, nextRun, sess.User.ID, now); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.report_schedule_create", scheduleID,
		"Created a scheduled "+spec.Name+" report",
		map[string]any{"reportKey": spec.Key, "cadence": cadence, "format": format, "recipients": len(recipients)})
	schedule, err := s.loadReportSchedule(r.Context(), sess.ActiveTenantID, scheduleID)
	if err != nil {
		writeFromError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"schedule": mailReportSchedulePayload(schedule)})
}

type mailReportSchedulePatch struct {
	Filters    *mailReportFilters `json:"filters"`
	Format     *string            `json:"format"`
	Cadence    *string            `json:"cadence"`
	Recipients *[]string          `json:"recipients"`
	Enabled    *bool              `json:"enabled"`
	NextRunAt  *string            `json:"nextRunAt"`
}

func (s *Server) adminUpdateReportSchedule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	schedule, err := s.loadReportSchedule(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "REPORT_SCHEDULE_NOT_FOUND", "That scheduled report was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	var body mailReportSchedulePatch
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "REPORT_SCHEDULE", err.Error())
		return
	}
	spec, ok := mailReportSpecByKey(schedule.ReportKey)
	if !ok {
		writeError(w, http.StatusBadRequest, "REPORT_NOT_FOUND", "That report is no longer in the catalog")
		return
	}
	var filters mailReportFilters
	_ = json.Unmarshal(schedule.Filters, &filters)
	if body.Filters != nil {
		filters, err = normalizeMailReportFilters(*body.Filters, spec)
		if err != nil {
			writeError(w, http.StatusBadRequest, "REPORT_FILTER", err.Error())
			return
		}
	}
	format := schedule.Format
	if body.Format != nil {
		format, err = normalizeReportFormat(*body.Format)
		if err != nil {
			writeError(w, http.StatusBadRequest, "REPORT_FORMAT", err.Error())
			return
		}
	}
	cadence := schedule.Cadence
	if body.Cadence != nil {
		cadence, err = normalizeReportCadence(*body.Cadence)
		if err != nil {
			writeError(w, http.StatusBadRequest, "REPORT_CADENCE", err.Error())
			return
		}
	}
	recipients := schedule.Recipients
	if body.Recipients != nil {
		recipients, err = normalizeReportRecipients(*body.Recipients)
		if err != nil {
			writeError(w, http.StatusBadRequest, "REPORT_RECIPIENTS", err.Error())
			return
		}
	}
	enabled := schedule.Enabled
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	nextRun := schedule.NextRunAt
	if body.NextRunAt != nil {
		nextRun, err = reportNextRunAt(cadence, time.Now().UTC(), *body.NextRunAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "REPORT_NEXT_RUN", err.Error())
			return
		}
	} else if body.Cadence != nil && enabled {
		nextRun = nextReportCadence(cadence, time.Now().UTC())
	}
	filtersJSON, _ := json.Marshal(filters)
	if _, err := s.store.DB.Exec(r.Context(), `
		UPDATE public.mail_report_schedules
		SET filters=$3, format=$4, cadence=$5, recipients=$6, enabled=$7, next_run_at=$8, updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, schedule.ID, sess.ActiveTenantID, filtersJSON, format, cadence, recipients, enabled, nextRun); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.report_schedule_update", schedule.ID,
		"Updated a scheduled "+spec.Name+" report",
		map[string]any{"cadence": cadence, "enabled": enabled, "recipients": len(recipients)})
	updated, err := s.loadReportSchedule(r.Context(), sess.ActiveTenantID, schedule.ID)
	if err != nil {
		writeFromError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedule": mailReportSchedulePayload(updated)})
}

func (s *Server) adminDeleteReportSchedule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	schedule, err := s.loadReportSchedule(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "REPORT_SCHEDULE_NOT_FOUND", "That scheduled report was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	if _, err := s.store.DB.Exec(r.Context(), `
		DELETE FROM public.mail_report_schedules WHERE id=$1 AND tenant_id=$2
	`, schedule.ID, sess.ActiveTenantID); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.report_schedule_delete", schedule.ID,
		"Deleted a scheduled "+mailReportName(schedule.ReportKey)+" report", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) loadReportSchedule(ctx context.Context, tenantID, id string) (mailReportSchedule, error) {
	row := s.store.DB.QueryRow(ctx, `
		SELECT s.id, s.tenant_id::text, s.report_key, s.filters, s.format, s.cadence,
		       s.recipients, s.enabled, s.next_run_at, s.last_run_at,
		       COALESCE(u.email::text, ''), s.created_at, s.updated_at
		FROM public.mail_report_schedules s
		LEFT JOIN public.users u ON u.id = s.created_by
		WHERE s.id = $1 AND s.tenant_id = $2
	`, strings.TrimSpace(id), tenantID)
	return scanMailReportSchedule(row)
}

func scanMailReportSchedule(row reportRunScanner) (mailReportSchedule, error) {
	var schedule mailReportSchedule
	err := row.Scan(&schedule.ID, &schedule.TenantID, &schedule.ReportKey, &schedule.Filters,
		&schedule.Format, &schedule.Cadence, &schedule.Recipients, &schedule.Enabled,
		&schedule.NextRunAt, &schedule.LastRunAt, &schedule.CreatedByEmail,
		&schedule.CreatedAt, &schedule.UpdatedAt)
	return schedule, err
}

func mailReportSchedulePayload(schedule mailReportSchedule) map[string]any {
	return map[string]any{
		"id":         schedule.ID,
		"reportKey":  schedule.ReportKey,
		"reportName": mailReportName(schedule.ReportKey),
		"filters":    jsonRaw(schedule.Filters),
		"format":     schedule.Format,
		"cadence":    schedule.Cadence,
		"recipients": schedule.Recipients,
		"enabled":    schedule.Enabled,
		"nextRunAt":  schedule.NextRunAt.UTC().Format(time.RFC3339),
		"lastRunAt":  reportTimePayload(schedule.LastRunAt),
		"createdBy":  schedule.CreatedByEmail,
		"createdAt":  schedule.CreatedAt.UTC().Format(time.RFC3339),
		"updatedAt":  schedule.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func normalizeReportCadence(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "weekly":
		return "weekly", nil
	case "daily":
		return "daily", nil
	case "monthly":
		return "monthly", nil
	default:
		return "", errors.New("Choose daily, weekly or monthly cadence")
	}
}

func normalizeReportRecipients(values []string) ([]string, error) {
	result := []string{}
	seen := map[string]bool{}
	for _, raw := range values {
		email := strings.ToLower(strings.TrimSpace(raw))
		if email == "" || seen[email] {
			continue
		}
		if !calendarEmailPattern.MatchString(email) {
			return nil, errors.New("One of the notification recipients is not a valid email address")
		}
		seen[email] = true
		result = append(result, email)
		if len(result) > reportMaxScheduleRecipients {
			return nil, fmt.Errorf("A schedule can notify at most %d recipients", reportMaxScheduleRecipients)
		}
	}
	return result, nil
}

func nextReportCadence(cadence string, from time.Time) time.Time {
	from = from.UTC()
	switch cadence {
	case "daily":
		return from.AddDate(0, 0, 1)
	case "monthly":
		return from.AddDate(0, 1, 0)
	default:
		return from.AddDate(0, 0, 7)
	}
}

func reportNextRunAt(cadence string, now time.Time, raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nextReportCadence(cadence, now), nil
	}
	parsed, err := parseTraceTime(raw, false)
	if err != nil || parsed == nil {
		return time.Time{}, errors.New("The next run time is not a valid date or time")
	}
	if parsed.Before(now.Add(-time.Minute)) {
		return time.Time{}, errors.New("The next run time must be in the future")
	}
	return parsed.UTC(), nil
}

/* ------------------------------------------------------------
   Artifact writer
------------------------------------------------------------ */

type reportSink struct {
	format  string
	writer  io.Writer
	csv     *csv.Writer
	columns []mailReportColumn
	count   int64
	first   bool
}

func newReportSink(writer io.Writer, format string, spec mailReportSpec, filters mailReportFilters, generatedBy string) (*reportSink, error) {
	sink := &reportSink{format: format, writer: writer, columns: spec.Columns, first: true}
	if format == "csv" {
		sink.csv = csv.NewWriter(writer)
		labels := make([]string, 0, len(spec.Columns))
		for _, column := range spec.Columns {
			labels = append(labels, column.Label)
		}
		if err := sink.csv.Write(labels); err != nil {
			return nil, err
		}
		return sink, nil
	}
	meta := map[string]any{
		"report": map[string]any{
			"key": spec.Key, "name": spec.Name, "description": spec.Description, "category": spec.Category,
		},
		"filters":     filters,
		"columns":     spec.Columns,
		"generatedAt": time.Now().UTC().Format(time.RFC3339),
		"generatedBy": generatedBy,
	}
	encoded, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	// The metadata object is already closed; replace its final brace with the
	// streaming rows array so large reports never accumulate in memory.
	if len(encoded) < 2 {
		return nil, errors.New("could not encode report metadata")
	}
	if _, err := writer.Write(encoded[:len(encoded)-1]); err != nil {
		return nil, err
	}
	if _, err := io.WriteString(writer, `,"rows":[`); err != nil {
		return nil, err
	}
	return sink, nil
}

func (sink *reportSink) row(values []any) error {
	if len(values) != len(sink.columns) {
		return fmt.Errorf("report returned %d values for %d columns", len(values), len(sink.columns))
	}
	if sink.format == "csv" {
		record := make([]string, len(values))
		for index, value := range values {
			record[index] = escapeReportCSV(reportCellString(value))
		}
		if err := sink.csv.Write(record); err != nil {
			return err
		}
		sink.count++
		return nil
	}
	record := make(map[string]any, len(values))
	for index, value := range values {
		record[sink.columns[index].Key] = reportJSONValue(value)
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if !sink.first {
		if _, err := io.WriteString(sink.writer, ","); err != nil {
			return err
		}
	}
	sink.first = false
	if _, err := sink.writer.Write(encoded); err != nil {
		return err
	}
	sink.count++
	return nil
}

func (sink *reportSink) close() error {
	if sink.format == "csv" {
		sink.csv.Flush()
		return sink.csv.Error()
	}
	_, err := io.WriteString(sink.writer, "]}\n")
	return err
}

func reportJSONValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case time.Time:
		return typed.UTC().Format(time.RFC3339)
	case []byte:
		return string(typed)
	case [16]byte:
		return formatReportUUID(typed)
	default:
		return typed
	}
}

func reportCellString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case time.Time:
		return typed.UTC().Format(time.RFC3339)
	case []byte:
		return string(typed)
	case [16]byte:
		return formatReportUUID(typed)
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case int:
		return strconv.Itoa(typed)
	case int16:
		return strconv.FormatInt(int64(typed), 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return fmt.Sprint(typed)
	}
}

func formatReportUUID(value [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[0:4], value[4:6], value[6:8], value[8:10], value[10:16])
}

// escapeReportCSV prevents a spreadsheet from evaluating a cell as a formula.
// Artifacts can contain attacker-controlled subjects, addresses and reasons.
func escapeReportCSV(value string) string {
	if value == "" {
		return value
	}
	if value[0] == '\t' || value[0] == '\r' {
		return "'" + value
	}
	trimmed := strings.TrimLeft(value, " \t\r")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}
