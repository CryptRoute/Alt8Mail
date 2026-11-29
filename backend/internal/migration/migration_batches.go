package migration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const migrationBatchSelect = `
	j.id, j.tenant_id::text, j.created_by, COALESCE(j.created_by_user::text,''), j.protocol, j.host,
	j.port, j.security, j.status, j.options, j.total_items, j.validated_items, j.completed_items,
	j.failed_items, j.imported_messages, j.current_item, j.last_error, j.created_at, j.started_at,
	j.completed_at, j.batch_name, COALESCE(j.endpoint_id,''), COALESCE(e.name,''), j.migration_path,
	j.migration_type, j.configuration, j.schedule_mode, j.scheduled_start_at, j.scheduled_end_at,
	j.timezone, COALESCE(array_to_json(j.report_recipients)::text,'[]'), j.end_mode, j.started_by, j.completed_by
FROM mail_import_jobs j
LEFT JOIN migration_endpoints e ON e.id = j.endpoint_id AND e.tenant_id = j.tenant_id
`

type migrationBatchRecord struct {
	ID               string
	TenantID         string
	CreatedBy        string
	CreatedByID      string
	Protocol         string
	Host             string
	Port             int
	Security         string
	Status           string
	Options          []byte
	Total            int
	Validated        int
	Completed        int
	Failed           int
	Messages         int64
	Current          string
	LastError        string
	CreatedAt        time.Time
	StartedAt        *time.Time
	CompletedAt      *time.Time
	BatchName        string
	EndpointID       string
	EndpointName     string
	MigrationPath    string
	MigrationType    string
	Configuration    []byte
	ScheduleMode     string
	ScheduledStartAt *time.Time
	ScheduledEndAt   *time.Time
	Timezone         string
	ReportRecipients []string
	EndMode          string
	StartedBy        string
	CompletedBy      string
}

func scanMigrationBatch(row interface{ Scan(...any) error }) (migrationBatchRecord, bool) {
	var batch migrationBatchRecord
	var options, configuration []byte
	var recipientsJSON string
	if err := row.Scan(&batch.ID, &batch.TenantID, &batch.CreatedBy, &batch.CreatedByID, &batch.Protocol,
		&batch.Host, &batch.Port, &batch.Security, &batch.Status, &options, &batch.Total,
		&batch.Validated, &batch.Completed, &batch.Failed, &batch.Messages, &batch.Current,
		&batch.LastError, &batch.CreatedAt, &batch.StartedAt, &batch.CompletedAt,
		&batch.BatchName, &batch.EndpointID, &batch.EndpointName, &batch.MigrationPath,
		&batch.MigrationType, &configuration, &batch.ScheduleMode, &batch.ScheduledStartAt,
		&batch.ScheduledEndAt, &batch.Timezone, &recipientsJSON, &batch.EndMode,
		&batch.StartedBy, &batch.CompletedBy); err != nil {
		return batch, false
	}
	batch.Options = options
	batch.Configuration = configuration
	batch.ReportRecipients = []string{}
	_ = json.Unmarshal([]byte(recipientsJSON), &batch.ReportRecipients)
	return batch, true
}

func (m Module) migrationBatchByID(ctx context.Context, tenantID, id string) (migrationBatchRecord, error) {
	batch, ok := scanMigrationBatch(m.host.DB().QueryRow(ctx,
		`SELECT `+migrationBatchSelect+` WHERE j.id=$1 AND j.tenant_id=$2`, id, tenantID))
	if !ok {
		return batch, fmt.Errorf("not found")
	}
	return batch, nil
}

func (m Module) migrationBatchPayload(batch migrationBatchRecord) map[string]any {
	name := batch.BatchName
	if strings.TrimSpace(name) == "" {
		name = batch.Host
	}
	configuration := json.RawMessage(`{}`)
	if len(batch.Configuration) > 0 {
		configuration = json.RawMessage(batch.Configuration)
	}
	progress := 0
	if batch.Total > 0 {
		progress = (batch.Completed + batch.Failed) * 100 / batch.Total
	}
	payload := map[string]any{
		"id": batch.ID, "name": name, "batchName": batch.BatchName,
		"endpointId": batch.EndpointID, "endpointName": batch.EndpointName,
		"migrationPath": batch.MigrationPath, "migrationType": batch.MigrationType,
		"protocol": batch.Protocol, "host": batch.Host, "port": batch.Port,
		"security": batch.Security, "status": batch.Status, "progress": progress,
		"total": batch.Total, "validated": batch.Validated, "completed": batch.Completed,
		"failed": batch.Failed, "importedMessages": batch.Messages,
		"currentItem": batch.Current, "lastError": batch.LastError,
		"configuration": configuration, "scheduleMode": batch.ScheduleMode,
		"scheduledStartAt": formatAdminTimePtr(batch.ScheduledStartAt),
		"scheduledEndAt":   formatAdminTimePtr(batch.ScheduledEndAt),
		"timezone":         batch.Timezone, "reportRecipients": batch.ReportRecipients,
		"endMode": batch.EndMode, "startedBy": batch.StartedBy, "completedBy": batch.CompletedBy,
		"createdAt": formatAdminTime(batch.CreatedAt), "startedAt": formatAdminTimePtr(batch.StartedAt),
		"completedAt": formatAdminTimePtr(batch.CompletedAt),
	}
	if batch.StartedAt != nil {
		end := time.Now()
		if batch.CompletedAt != nil {
			end = *batch.CompletedAt
		}
		seconds := int(end.Sub(*batch.StartedAt).Seconds())
		if seconds < 0 {
			seconds = 0
		}
		payload["durationSeconds"] = seconds
	}
	return payload
}

func formatAdminTimePtr(value *time.Time) string {
	if value == nil {
		return ""
	}
	return formatAdminTime(*value)
}

type migrationBatchItemInput struct {
	Email         string          `json:"email"`
	Password      string          `json:"password"`
	NotifyEmail   string          `json:"notifyEmail"`
	TargetMode    string          `json:"targetMode"`
	TargetUserID  string          `json:"targetUserId"`
	TargetEmail   string          `json:"targetEmail"`
	TargetName    string          `json:"targetName"`
	TargetRole    string          `json:"targetRole"`
	TargetQuotaGB float64         `json:"targetQuotaGb"`
	FolderFilter  json.RawMessage `json:"folderFilter"`
	DateFrom      string          `json:"dateFrom"`
	DateTo        string          `json:"dateTo"`
}

type migrationBatchBody struct {
	Name             string                    `json:"name"`
	EndpointID       string                    `json:"endpointId"`
	Protocol         string                    `json:"protocol"`
	Host             string                    `json:"host"`
	Port             int                       `json:"port"`
	Security         string                    `json:"security"`
	Items            []migrationBatchItemInput `json:"items"`
	Options          *mailImportRequestOptions `json:"options"`
	Configuration    json.RawMessage           `json:"configuration"`
	MigrationPath    string                    `json:"migrationPath"`
	MigrationType    string                    `json:"migrationType"`
	ScheduleMode     string                    `json:"scheduleMode"`
	ScheduledStartAt string                    `json:"scheduledStartAt"`
	ScheduledEndAt   string                    `json:"scheduledEndAt"`
	Timezone         string                    `json:"timezone"`
	ReportRecipients []string                  `json:"reportRecipients"`
	EndMode          string                    `json:"endMode"`
	FolderFilter     json.RawMessage           `json:"folderFilter"`
	DateFrom         string                    `json:"dateFrom"`
	DateTo           string                    `json:"dateTo"`
}

type migrationBatchPatchBody struct {
	Name             *string         `json:"name"`
	Configuration    json.RawMessage `json:"configuration"`
	ScheduleMode     *string         `json:"scheduleMode"`
	ScheduledStartAt *string         `json:"scheduledStartAt"`
	ScheduledEndAt   *string         `json:"scheduledEndAt"`
	Timezone         *string         `json:"timezone"`
	ReportRecipients *[]string       `json:"reportRecipients"`
	EndMode          *string         `json:"endMode"`
}

func normalizeMigrationBatchSource(endpoint *migrationEndpointRecord, body migrationBatchBody) (string, string, string, int, string, string, error) {
	migrationType := strings.ToLower(strings.TrimSpace(body.MigrationType))
	if migrationType == "" {
		migrationType = strings.ToLower(strings.TrimSpace(body.Protocol))
	}
	if endpoint != nil {
		if migrationType != "" && migrationType != endpoint.Type {
			return "", "", "", 0, "", "", fmt.Errorf("the migration type must match the selected endpoint")
		}
		migrationType = endpoint.Type
		protocol := migrationType
		if protocol == "alt8mail" {
			protocol = "imap"
		}
		return protocol, endpoint.Host, endpoint.Security, endpoint.Port, migrationType, "", nil
	}
	if migrationType == "" {
		migrationType = "imap"
	}
	if migrationType == "microsoft" || migrationType == "m365" || migrationType == "outlook" {
		migrationType = "graph"
	}
	switch migrationType {
	case "imap", "pop3", "gmail", "graph", "alt8mail":
	default:
		return "", "", "", 0, "", "", fmt.Errorf("choose IMAP, POP3, Gmail, Microsoft 365 or Alt8Mail")
	}
	synthetic := migrationEndpointRecord{
		Name: "batch", Type: migrationType, Host: body.Host, Port: body.Port,
		Security: body.Security, AuthType: "password",
	}
	if err := normalizeMigrationEndpoint(&synthetic); err != nil {
		return "", "", "", 0, "", "", err
	}
	protocol := synthetic.Type
	if protocol == "alt8mail" {
		protocol = "imap"
	}
	return protocol, synthetic.Host, synthetic.Security, synthetic.Port, synthetic.Type, "", nil
}

func normalizeMigrationSchedule(mode, startRaw, endRaw, timezone, endMode string) (string, *time.Time, *time.Time, string, string, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "manual"
	}
	switch mode {
	case "manual", "auto", "after_time":
	default:
		return "", nil, nil, "", "", fmt.Errorf("schedule mode must be manual, auto or after_time")
	}
	endMode = strings.ToLower(strings.TrimSpace(endMode))
	if endMode == "" {
		endMode = "auto"
	}
	switch endMode {
	case "manual", "auto", "after_time":
	default:
		return "", nil, nil, "", "", fmt.Errorf("end mode must be manual, auto or after_time")
	}
	timezone = strings.TrimSpace(timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		return "", nil, nil, "", "", fmt.Errorf("choose a valid timezone")
	}
	parse := func(value string) (*time.Time, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, nil
		}
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return nil, fmt.Errorf("use an RFC3339 date and time")
		}
		return &parsed, nil
	}
	start, err := parse(startRaw)
	if err != nil {
		return "", nil, nil, "", "", err
	}
	end, err := parse(endRaw)
	if err != nil {
		return "", nil, nil, "", "", err
	}
	if mode == "after_time" && start == nil {
		return "", nil, nil, "", "", fmt.Errorf("choose a scheduled start time")
	}
	if endMode == "after_time" && end == nil {
		return "", nil, nil, "", "", fmt.Errorf("choose a scheduled end time")
	}
	if start != nil && end != nil && !end.After(*start) {
		return "", nil, nil, "", "", fmt.Errorf("the scheduled end must be after the start")
	}
	return mode, start, end, timezone, endMode, nil
}

func normalizeMigrationJSONObject(raw json.RawMessage, label string) ([]byte, error) {
	if len(raw) == 0 {
		return []byte("{}"), nil
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("%s must be a JSON object", label)
	}
	if value == nil {
		return []byte("{}"), nil
	}
	if len(raw) > 64*1024 {
		return nil, fmt.Errorf("%s is too large", label)
	}
	return raw, nil
}

func normalizeMigrationDateEnd(raw, label string) (*time.Time, error) {
	value, err := normalizeMigrationDate(raw, label)
	if err != nil || value == nil {
		return value, err
	}
	if strings.Contains(strings.TrimSpace(raw), "T") {
		return value, nil
	}
	end := time.Date(value.Year(), value.Month(), value.Day(), 23, 59, 59, 999999999, time.UTC)
	return &end, nil
}

func normalizeMigrationDate(raw, label string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("%s must be a date or RFC3339 timestamp", label)
}

type normalizedMigrationBatchItem struct {
	Email        string
	Password     string
	NotifyEmail  string
	TargetMode   string
	TargetUserID string
	TargetEmail  string
	TargetName   string
	TargetRole   string
	Quota        int64
	FolderFilter []byte
	DateFrom     *time.Time
	DateTo       *time.Time
}

func (m Module) normalizeMigrationBatchItems(ctx context.Context, tenantID string, r *http.Request, raw []migrationBatchItemInput, batchFolder []byte, batchFrom, batchTo *time.Time) ([]normalizedMigrationBatchItem, error) {
	plain := make([]mailImportItemInput, 0, len(raw))
	byEmail := map[string]migrationBatchItemInput{}
	for _, item := range raw {
		plain = append(plain, mailImportItemInput{Email: item.Email, Password: item.Password, NotifyEmail: item.NotifyEmail})
		email, err := normalizeMailImportEmail(item.Email)
		if err == nil {
			byEmail[email] = item
		}
	}
	normalized, err := normalizeMailImportItems(plain)
	if err != nil {
		return nil, err
	}
	out := make([]normalizedMigrationBatchItem, 0, len(normalized))
	canAssignAdmin := m.host.AdminCan(r, "roles.manage")
	for index, item := range normalized {
		source := byEmail[item.Email]
		mode := strings.ToLower(strings.TrimSpace(source.TargetMode))
		if mode == "" {
			mode = "new"
		}
		if mode != "existing" && mode != "new" {
			return nil, fmt.Errorf("row %d: target mode must be existing or new", index+1)
		}
		role := strings.ToLower(strings.TrimSpace(source.TargetRole))
		if !validUserRole(role) {
			role = "member"
		}
		if (role == "owner" || role == "admin") && !canAssignAdmin {
			role = "member"
		}
		quota := int64(source.TargetQuotaGB * 1024 * 1024 * 1024)
		if quota == 0 {
			quota = 16 * 1024 * 1024 * 1024
		}
		if quota < minImportQuotaByte {
			quota = minImportQuotaByte
		}
		if quota > maxImportQuotaByte {
			quota = maxImportQuotaByte
		}
		entry := normalizedMigrationBatchItem{
			Email: item.Email, Password: item.Password, NotifyEmail: item.NotifyEmail,
			TargetMode: mode, TargetName: strings.TrimSpace(source.TargetName), TargetRole: role, Quota: quota,
			FolderFilter: batchFolder, DateFrom: batchFrom, DateTo: batchTo,
		}
		if entry.TargetName == "" {
			local, _ := splitEmail(item.Email)
			entry.TargetName = strings.ReplaceAll(local, ".", " ")
			if entry.TargetName == "" {
				entry.TargetName = "Migrated mailbox"
			}
		}
		if len(source.FolderFilter) > 0 {
			entry.FolderFilter, err = normalizeMigrationJSONObject(source.FolderFilter, "folder filter")
			if err != nil {
				return nil, fmt.Errorf("row %d: %s", index+1, err.Error())
			}
		}
		if strings.TrimSpace(source.DateFrom) != "" {
			entry.DateFrom, err = normalizeMigrationDate(source.DateFrom, "date from")
			if err != nil {
				return nil, fmt.Errorf("row %d: %s", index+1, err.Error())
			}
		}
		if strings.TrimSpace(source.DateTo) != "" {
			entry.DateTo, err = normalizeMigrationDateEnd(source.DateTo, "date to")
			if err != nil {
				return nil, fmt.Errorf("row %d: %s", index+1, err.Error())
			}
		}
		if entry.DateFrom != nil && entry.DateTo != nil && entry.DateTo.Before(*entry.DateFrom) {
			return nil, fmt.Errorf("row %d: the end date must be after the start date", index+1)
		}
		if mode == "existing" {
			userID := strings.TrimSpace(source.TargetUserID)
			targetEmail := strings.TrimSpace(source.TargetEmail)
			if userID == "" && targetEmail == "" {
				return nil, fmt.Errorf("row %d: choose an existing destination user", index+1)
			}
			if err := m.host.DB().QueryRow(ctx, `
				SELECT id::text, email::text, name FROM users
				WHERE tenant_id=$1 AND deleted_at IS NULL AND status='active'
				  AND (($2 <> '' AND id::text=$2) OR ($2 = '' AND lower(email::text)=lower($3)))
			`, tenantID, userID, targetEmail).Scan(&entry.TargetUserID, &entry.TargetEmail, &entry.TargetName); err != nil {
				return nil, fmt.Errorf("row %d: choose an active destination user", index+1)
			}
		} else {
			entry.TargetEmail = strings.TrimSpace(source.TargetEmail)
			if entry.TargetEmail == "" {
				entry.TargetEmail = item.Email
			}
			email, normalizeErr := normalizeMailImportEmail(entry.TargetEmail)
			if normalizeErr != nil {
				return nil, fmt.Errorf("row %d: enter a valid destination email", index+1)
			}
			_, domain := splitEmail(email)
			if !m.host.DomainVerified(ctx, tenantID, domain) {
				return nil, fmt.Errorf("row %d: destination domain %s is not verified", index+1, domain)
			}
			entry.TargetEmail = email
		}
		out = append(out, entry)
	}
	return out, nil
}

func normalizeMigrationRecipients(values []string) ([]string, error) {
	if len(values) > 20 {
		return nil, fmt.Errorf("add at most 20 report recipients")
	}
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		email, err := normalizeMailImportEmail(value)
		if err != nil {
			return nil, fmt.Errorf("report recipient %q is invalid", value)
		}
		if !seen[email] {
			seen[email] = true
			out = append(out, email)
		}
	}
	return out, nil
}

func (m Module) AdminListBatches(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	page, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("page")))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	where := `j.tenant_id=$1`
	args := []any{sess.TenantID}
	if status != "" && status != "all" {
		if status == "active" {
			where += ` AND j.status IN ('validating','awaiting_mapping','queued','running','awaiting_completion','paused')`
		} else {
			args = append(args, status)
			where += fmt.Sprintf(` AND j.status=$%d`, len(args))
		}
	}
	var total int
	if err := m.host.DB().QueryRow(r.Context(), `SELECT count(*) FROM mail_import_jobs j WHERE `+where, args...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCHES", "Could not load migration batches")
		return
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := m.host.DB().Query(r.Context(), `SELECT `+migrationBatchSelect+` WHERE `+where+
		fmt.Sprintf(` ORDER BY j.created_at DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCHES", "Could not load migration batches")
		return
	}
	defer rows.Close()
	batches := []map[string]any{}
	for rows.Next() {
		if batch, ok := scanMigrationBatch(rows); ok {
			batches = append(batches, m.migrationBatchPayload(batch))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batches": batches, "count": len(batches), "total": total, "page": page, "limit": limit,
	})
}

func (m Module) AdminCreateBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	var body migrationBatchBody
	if err := decodeJSON(w, r, &body, 8*1024*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	path := strings.ToLower(strings.TrimSpace(body.MigrationPath))
	if path == "" {
		path = "to_alt8mail"
	}
	if path != "to_alt8mail" {
		writeError(w, http.StatusBadRequest, "MIGRATION_PATH", "Migration from Alt8Mail is not available yet")
		return
	}
	var endpoint *migrationEndpointRecord
	if strings.TrimSpace(body.EndpointID) != "" {
		record, err := m.migrationEndpointByID(r.Context(), sess.TenantID, strings.TrimSpace(body.EndpointID))
		if err != nil {
			writeError(w, http.StatusBadRequest, "MIGRATION_ENDPOINT", "Choose an endpoint in this organization")
			return
		}
		endpoint = &record
	}
	protocol, host, security, port, migrationType, _, err := normalizeMigrationBatchSource(endpoint, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_SOURCE", err.Error())
		return
	}
	skipVerify := false
	if endpoint != nil {
		skipVerify = migrationEndpointSkipVerify(endpoint.Settings)
	}
	options := mailImportRequestBody{Options: body.Options}.normalizedOptions()
	optionsJSON, _ := json.Marshal(options)
	configuration, err := normalizeMigrationJSONObject(body.Configuration, "configuration")
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_CONFIG", err.Error())
		return
	}
	folderFilter, err := normalizeMigrationJSONObject(body.FolderFilter, "folder filter")
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_CONFIG", err.Error())
		return
	}
	dateFrom, err := normalizeMigrationDate(body.DateFrom, "date from")
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_CONFIG", err.Error())
		return
	}
	dateTo, err := normalizeMigrationDateEnd(body.DateTo, "date to")
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_CONFIG", err.Error())
		return
	}
	if dateFrom != nil && dateTo != nil && dateTo.Before(*dateFrom) {
		writeError(w, http.StatusBadRequest, "MIGRATION_CONFIG", "The end date must be after the start date")
		return
	}
	items, err := m.normalizeMigrationBatchItems(r.Context(), sess.TenantID, r, body.Items, folderFilter, dateFrom, dateTo)
	if err != nil {
		writeError(w, http.StatusBadRequest, "IMPORT_ROW", err.Error())
		return
	}
	scheduleMode, startAt, endAt, timezone, endMode, err := normalizeMigrationSchedule(
		body.ScheduleMode, body.ScheduledStartAt, body.ScheduledEndAt, body.Timezone, body.EndMode)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_SCHEDULE", err.Error())
		return
	}
	recipients, err := normalizeMigrationRecipients(body.ReportRecipients)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_REPORT", err.Error())
		return
	}
	batchName := strings.TrimSpace(body.Name)
	if batchName == "" {
		batchName = host
	}
	if len([]rune(batchName)) > 100 {
		writeError(w, http.StatusBadRequest, "MIGRATION_BATCH", "The batch name is too long")
		return
	}
	jobID := newID("mimp")
	tx, err := m.host.DB().Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not create the migration batch")
		return
	}
	defer tx.Rollback(r.Context())
	endpointID := ""
	if endpoint != nil {
		endpointID = endpoint.ID
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO mail_import_jobs (id, tenant_id, created_by, created_by_user, protocol, host, port,
		       security, status, options, total_items, batch_name, endpoint_id, migration_path,
		       migration_type, configuration, schedule_mode, scheduled_start_at, scheduled_end_at,
		       timezone, report_recipients, end_mode, skip_verify)
		VALUES ($1,$2,$3,NULLIF($4,'')::uuid,$5,$6,$7,$8,'validating',$9::jsonb,$10,$11,NULLIF($12,''),
		        $13,$14,$15::jsonb,$16,$17,$18,$19,$20,$21,$22)
	`, jobID, sess.TenantID, sess.Name, sess.UserID, protocol, host, port, security,
		string(optionsJSON), len(items), batchName, endpointID, path, migrationType,
		string(configuration), scheduleMode, startAt, endAt, timezone, recipients, endMode, skipVerify); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not create the migration batch")
		return
	}
	for index, item := range items {
		sealed, sealErr := m.host.SealSecret(item.Password)
		if sealErr != nil {
			writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not protect the mailbox credentials")
			return
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO mail_import_items (id, job_id, tenant_id, source_email, source_password,
			       notify_email, target_mode, target_user_id, target_email, target_name, target_role,
			       target_quota_bytes, status, folder_filter, date_from, date_to)
			VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::uuid,$9,$10,$11,$12,'pending',$13::jsonb,$14,$15)
			ON CONFLICT (job_id, source_email) DO NOTHING
		`, newID("mimpi"), jobID, sess.TenantID, item.Email, sealed, item.NotifyEmail,
			item.TargetMode, item.TargetUserID, item.TargetEmail, item.TargetName, item.TargetRole,
			item.Quota, string(item.FolderFilter), item.DateFrom, item.DateTo); err != nil {
			writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", fmt.Sprintf("Could not queue row %d", index+1))
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not save the migration batch")
		return
	}
	m.host.AuditAdmin(r, "admin.migration_batch_created", batchName, "Created a migration batch", map[string]any{
		"tenantId": sess.TenantID, "batchId": jobID, "mailboxes": len(items), "type": migrationType,
	})
	m.mailImportEvent(r.Context(), jobID, "", "info", "batch", "Migration batch created",
		fmt.Sprintf("%d mailbox(es) · %s", len(items), host))
	m.startMailImportJob(jobID)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, jobID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not load the migration batch")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "batch": m.migrationBatchPayload(batch)})
}

func (m Module) AdminGetBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	items := []map[string]any{}
	rows, err := m.host.DB().Query(r.Context(), `
		SELECT id, source_email::text, notify_email::text, target_mode, COALESCE(target_user_id::text,''),
		       target_email::text, target_name, target_role, target_quota_bytes, status, auth_error,
		       imported_messages, total_messages, error, folder_filter, date_from, date_to
		FROM mail_import_items WHERE job_id=$1 AND tenant_id=$2 ORDER BY created_at, id
	`, batch.ID, sess.TenantID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, source, notify, mode, targetUser, targetEmail, targetName, role, status, authError, itemError string
			var quota, imported, total int64
			var folderFilter []byte
			var dateFrom, dateTo *time.Time
			if rows.Scan(&id, &source, &notify, &mode, &targetUser, &targetEmail, &targetName, &role,
				&quota, &status, &authError, &imported, &total, &itemError, &folderFilter, &dateFrom, &dateTo) == nil {
				items = append(items, map[string]any{
					"id": id, "sourceEmail": source, "notifyEmail": notify, "targetMode": mode,
					"targetUserId": targetUser, "targetEmail": targetEmail, "targetName": targetName,
					"targetRole": role, "targetQuotaBytes": quota, "status": status, "authError": authError,
					"importedMessages": imported, "totalMessages": total, "error": itemError,
					"folderFilter": json.RawMessage(folderFilter),
					"dateFrom":     formatAdminTimePtr(dateFrom), "dateTo": formatAdminTimePtr(dateTo),
				})
			}
		}
	}
	events := []map[string]any{}
	eventRows, eventErr := m.host.DB().Query(r.Context(), `
		SELECT e.id, COALESCE(e.item_id,''), COALESCE(i.source_email::text,''), e.level, e.stage,
		       e.message, e.detail, e.created_at
		FROM mail_import_events e
		LEFT JOIN mail_import_items i ON i.id=e.item_id
		WHERE e.job_id=$1 ORDER BY e.created_at, e.id LIMIT 500
	`, batch.ID)
	if eventErr == nil {
		defer eventRows.Close()
		for eventRows.Next() {
			var id, itemID, source, level, stage, message, detail string
			var createdAt time.Time
			if eventRows.Scan(&id, &itemID, &source, &level, &stage, &message, &detail, &createdAt) == nil {
				events = append(events, map[string]any{
					"id": id, "itemId": itemID, "sourceEmail": source, "level": level,
					"stage": stage, "message": message, "detail": detail, "createdAt": formatAdminTime(createdAt),
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch": m.migrationBatchPayload(batch), "items": items, "events": events,
	})
}

func (m Module) AdminUpdateBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	if batch.Status == "running" || batch.Status == "completed" {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch can no longer be edited")
		return
	}
	var body migrationBatchPatchBody
	if err := decodeJSON(w, r, &body, 256*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	name := batch.BatchName
	if body.Name != nil {
		name = strings.TrimSpace(*body.Name)
	}
	if len([]rune(name)) > 100 {
		writeError(w, http.StatusBadRequest, "MIGRATION_BATCH", "The batch name is too long")
		return
	}
	configuration := batch.Configuration
	if body.Configuration != nil {
		configuration, err = normalizeMigrationJSONObject(body.Configuration, "configuration")
		if err != nil {
			writeError(w, http.StatusBadRequest, "MIGRATION_CONFIG", err.Error())
			return
		}
	}
	mode := batch.ScheduleMode
	startRaw := formatAdminTimePtr(batch.ScheduledStartAt)
	endRaw := formatAdminTimePtr(batch.ScheduledEndAt)
	timezone := batch.Timezone
	endMode := batch.EndMode
	if body.ScheduleMode != nil {
		mode = *body.ScheduleMode
	}
	if body.ScheduledStartAt != nil {
		startRaw = *body.ScheduledStartAt
	}
	if body.ScheduledEndAt != nil {
		endRaw = *body.ScheduledEndAt
	}
	if body.Timezone != nil {
		timezone = *body.Timezone
	}
	if body.EndMode != nil {
		endMode = *body.EndMode
	}
	mode, startAt, endAt, timezone, endMode, err := normalizeMigrationSchedule(mode, startRaw, endRaw, timezone, endMode)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_SCHEDULE", err.Error())
		return
	}
	recipients := batch.ReportRecipients
	if body.ReportRecipients != nil {
		recipients, err = normalizeMigrationRecipients(*body.ReportRecipients)
		if err != nil {
			writeError(w, http.StatusBadRequest, "MIGRATION_REPORT", err.Error())
			return
		}
	}
	if _, err := m.host.DB().Exec(r.Context(), `
		UPDATE mail_import_jobs
		SET batch_name=$3, configuration=$4::jsonb, schedule_mode=$5, scheduled_start_at=$6,
		    scheduled_end_at=$7, timezone=$8, report_recipients=$9, end_mode=$10, updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, batch.ID, sess.TenantID, name, string(configuration), mode, startAt, endAt, timezone, recipients, endMode); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not update the migration batch")
		return
	}
	m.host.AuditAdmin(r, "admin.migration_batch_updated", name, "Updated a migration batch", map[string]any{
		"tenantId": sess.TenantID, "batchId": batch.ID,
	})
	saved, _ := m.migrationBatchByID(r.Context(), sess.TenantID, batch.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "batch": m.migrationBatchPayload(saved)})
}

func (m Module) AdminStartBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	if batch.Status != "queued" && batch.Status != "scheduled" {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "Map the mailboxes and wait for validation before starting")
		return
	}
	var ready int
	if err := m.host.DB().QueryRow(r.Context(), `
		SELECT count(*) FROM mail_import_items
		WHERE job_id=$1 AND status IN ('ready','queued')
	`, batch.ID).Scan(&ready); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_STATE", "Could not check mailbox readiness")
		return
	}
	if ready == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "Map and validate at least one mailbox before starting")
		return
	}
	if !m.migrationEndpointHasCapacity(r.Context(), batch.EndpointID, batch.ID) {
		writeError(w, http.StatusConflict, "MIGRATION_CONCURRENCY", "This endpoint is already at its concurrency limit")
		return
	}
	tag, err := m.host.DB().Exec(r.Context(), `
		UPDATE mail_import_jobs
		SET status='queued', started_by=$3, started_at=COALESCE(started_at,now()), updated_at=now()
		WHERE id=$1 AND tenant_id=$2 AND status IN ('queued','scheduled')
	`, batch.ID, sess.TenantID, sess.Name)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch cannot be started")
		return
	}
	m.startMailImportJob(batch.ID)
	m.mailImportEvent(r.Context(), batch.ID, "", "info", "schedule", "Migration batch started manually", "Started by "+sess.Name)
	m.host.AuditAdmin(r, "admin.migration_batch_started", batch.BatchName, "Started a migration batch", map[string]any{
		"tenantId": sess.TenantID, "batchId": batch.ID,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "queued"})
}

func (m Module) AdminPauseBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	tag, err := m.host.DB().Exec(r.Context(), `
		UPDATE mail_import_jobs SET status='paused', updated_at=now()
		WHERE id=$1 AND tenant_id=$2 AND status IN ('queued','running')
	`, batch.ID, sess.TenantID)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch cannot be paused")
		return
	}
	m.mailImportEvent(r.Context(), batch.ID, "", "info", "pause", "Migration paused", "Stops after the current message")
	m.host.AuditAdmin(r, "admin.migration_batch_paused", batch.BatchName, "Paused a migration batch", map[string]any{"tenantId": sess.TenantID, "batchId": batch.ID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "paused"})
}

func (m Module) AdminResumeBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	var ready int
	if err := m.host.DB().QueryRow(r.Context(), `
		SELECT count(*) FROM mail_import_items WHERE job_id=$1 AND status IN ('ready','queued','running')
	`, batch.ID).Scan(&ready); err != nil || ready == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch has no mailbox ready to resume")
		return
	}
	if !m.migrationEndpointHasCapacity(r.Context(), batch.EndpointID, batch.ID) {
		writeError(w, http.StatusConflict, "MIGRATION_CONCURRENCY", "This endpoint is already at its concurrency limit")
		return
	}
	tag, err := m.host.DB().Exec(r.Context(), `
		UPDATE mail_import_jobs SET status='queued', updated_at=now()
		WHERE id=$1 AND tenant_id=$2 AND status='paused'
	`, batch.ID, sess.TenantID)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch is not paused")
		return
	}
	m.mailImportEvent(r.Context(), batch.ID, "", "info", "pause", "Migration resumed", "")
	m.host.AuditAdmin(r, "admin.migration_batch_resumed", batch.BatchName, "Resumed a migration batch", map[string]any{"tenantId": sess.TenantID, "batchId": batch.ID})
	m.startMailImportJob(batch.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "queued"})
}

func (m Module) AdminCompleteBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	if batch.Status != "awaiting_completion" {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch is not waiting for completion")
		return
	}
	var active int
	if err := m.host.DB().QueryRow(r.Context(), `
		SELECT count(*) FROM mail_import_items
		WHERE job_id=$1 AND status NOT IN ('completed','failed','skipped','auth_failed')
	`, batch.ID).Scan(&active); err != nil || active > 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "Wait for every mailbox to reach a terminal state")
		return
	}
	tag, err := m.host.DB().Exec(r.Context(), `
		UPDATE mail_import_jobs
		SET status='completed', completed_by=$3, completed_at=now(), updated_at=now()
		WHERE id=$1 AND tenant_id=$2 AND status='awaiting_completion'
	`, batch.ID, sess.TenantID, sess.Name)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch cannot be completed")
		return
	}
	m.mailImportEvent(r.Context(), batch.ID, "", "info", "complete", "Migration batch completed manually", "Completed by "+sess.Name)
	m.host.AuditAdmin(r, "admin.migration_batch_completed", batch.BatchName, "Completed a migration batch", map[string]any{
		"tenantId": sess.TenantID, "batchId": batch.ID,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "completed"})
}

func (m Module) AdminCancelBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	tag, err := m.host.DB().Exec(r.Context(), `
		UPDATE mail_import_jobs
		SET status='cancelled', completed_by=$3, completed_at=now(), updated_at=now()
		WHERE id=$1 AND tenant_id=$2 AND status IN ('validating','awaiting_mapping','scheduled','queued','running','awaiting_completion','paused')
	`, r.PathValue("id"), sess.TenantID, sess.Name)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch cannot be cancelled")
		return
	}
	m.mailImportEvent(r.Context(), r.PathValue("id"), "", "warn", "cancel", "Migration batch cancelled", "Cancelled by "+sess.Name)
	m.host.AuditAdmin(r, "admin.migration_batch_cancelled", r.PathValue("id"), "Cancelled a migration batch", map[string]any{
		"tenantId": sess.TenantID, "batchId": r.PathValue("id"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "cancelled"})
}

func (m Module) AdminRetryFailedBatch(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	if batch.Status != "failed" && batch.Status != "cancelled" && batch.Status != "awaiting_completion" && batch.Status != "completed" {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "Only failed, cancelled, completed or awaiting-completion batches can retry failed mailboxes")
		return
	}
	tx, err := m.host.DB().Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not retry the migration batch")
		return
	}
	defer tx.Rollback(r.Context())
	var tag pgconn.CommandTag
	if batch.Status == "cancelled" {
		// A cancelled batch is resumable: every mailbox that did not finish is
		// queued again, while its cursor and destination account are kept.
		tag, err = tx.Exec(r.Context(), `
			UPDATE mail_import_items
			SET status='pending', error='', auth_error='', completed_at=NULL, updated_at=now()
			WHERE job_id=$1 AND status IN ('failed','auth_failed','skipped','queued','ready','running')
		`, batch.ID)
	} else {
		tag, err = tx.Exec(r.Context(), `
			UPDATE mail_import_items
			SET status=CASE WHEN status='failed' AND target_email<>'' THEN 'queued' ELSE 'pending' END,
			    error='', auth_error='', completed_at=NULL, updated_at=now()
			WHERE job_id=$1 AND status IN ('failed','auth_failed')
		`, batch.ID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not queue failed mailboxes")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "MIGRATION_STATE", "This migration batch has no unfinished or failed mailboxes")
		return
	}
	var pending int
	_ = tx.QueryRow(r.Context(), `SELECT count(*) FROM mail_import_items WHERE job_id=$1 AND status='pending'`, batch.ID).Scan(&pending)
	status := "queued"
	if pending > 0 {
		status = "validating"
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE mail_import_jobs
		SET status=$2, failed_items=0, last_error='', completed_at=NULL, completed_by='', last_report_sent_at=NULL, last_report_attempt_at=NULL, last_report_error='', report_attempts=0, updated_at=now()
		WHERE id=$1
	`, batch.ID, status); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not retry the migration batch")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_BATCH", "Could not retry the migration batch")
		return
	}
	m.startMailImportJob(batch.ID)
	eventMessage := "Failed mailboxes queued for retry"
	if batch.Status == "cancelled" {
		eventMessage = "Cancelled migration resumed"
	}
	m.mailImportEvent(r.Context(), batch.ID, "", "info", "retry", eventMessage, "Resumed by "+sess.Name)
	m.host.AuditAdmin(r, "admin.migration_batch_retried", batch.BatchName, "Retried failed mailboxes", map[string]any{
		"tenantId": sess.TenantID, "batchId": batch.ID,
	})
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "status": status})
}

func (m Module) AdminBatchReport(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	batch, err := m.migrationBatchByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
		return
	}
	fidelity, err := m.buildMigrationFidelity(r.Context(), sess.TenantID, batch.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_REPORT", "Could not build the migration report")
		return
	}
	raw, _ := json.Marshal(fidelity)
	reportID := newID("migreport")
	if _, err := m.host.DB().Exec(r.Context(), `
		INSERT INTO migration_reports (id, tenant_id, job_id, source_counts, target_counts, fidelity, created_by)
		VALUES ($1,$2,$3,'{}'::jsonb,$4::jsonb,$5::jsonb,$6)
	`, reportID, sess.TenantID, batch.ID,
		json.RawMessage(fmt.Sprintf(`{"totals":%s}`, mustJSON(fidelity["totals"]))), raw, sess.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_REPORT", "Could not save the migration report")
		return
	}
	m.host.AuditAdmin(r, "admin.migration_report_generated", batch.ID, "Generated a migration batch report", map[string]any{
		"tenantId": sess.TenantID, "batchId": batch.ID, "reportId": reportID,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"reportId": reportID, "fidelity": fidelity, "generatedAt": formatAdminTime(time.Now().UTC()),
	})
}
