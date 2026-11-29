package migration

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxMigrationCSVRows  = 500
	maxMigrationCSVBytes = 4 << 20
)

var migrationCSVHeaders = map[string]bool{
	"email": true, "source_email": true, "password": true, "notify_email": true,
	"target_mode": true, "target_user_id": true, "target_email": true,
	"target_name": true, "target_role": true, "target_quota_gb": true,
}

type migrationCSVRow struct {
	Email         string  `json:"email"`
	NotifyEmail   string  `json:"notifyEmail"`
	TargetMode    string  `json:"targetMode"`
	TargetUserID  string  `json:"targetUserId"`
	TargetEmail   string  `json:"targetEmail"`
	TargetName    string  `json:"targetName"`
	TargetRole    string  `json:"targetRole"`
	TargetQuotaGB float64 `json:"targetQuotaGb"`
	HasPassword   bool    `json:"hasPassword"`
}

func trimMigrationCSVBOM(value string) string {
	return strings.TrimPrefix(value, string([]byte{0xEF, 0xBB, 0xBF}))
}

func normalizeMigrationCSVHeader(value string) string {
	value = strings.ToLower(strings.TrimSpace(trimMigrationCSVBOM(value)))
	value = strings.ReplaceAll(value, "-", "_")
	value = strings.ReplaceAll(value, " ", "_")
	switch value {
	case "source", "source_email", "mailbox", "mailbox_email":
		return "email"
	case "mail_password", "source_password", "token":
		return "password"
	case "notify", "notification_email", "notify_email":
		return "notify_email"
	case "targetmode", "target_mode":
		return "target_mode"
	case "targetuserid", "target_user_id":
		return "target_user_id"
	case "targetemail", "target_email":
		return "target_email"
	case "targetname", "target_name":
		return "target_name"
	case "targetrole", "target_role":
		return "target_role"
	case "targetquotagb", "target_quota_gb", "quota_gb":
		return "target_quota_gb"
	}
	return value
}

func (m Module) AdminValidateMigrationCSV(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CSV                 string `json:"csv"`
		AllowUnknownColumns bool   `json:"allowUnknownColumns"`
	}
	if err := decodeJSON(w, r, &body, maxMigrationCSVBytes); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	raw := trimMigrationCSVBOM(body.CSV)
	if len(raw) > maxMigrationCSVBytes {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "The CSV file is too large")
		return
	}
	if !utf8.ValidString(raw) {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "The CSV file must be UTF-8 text")
		return
	}
	if strings.TrimSpace(raw) == "" {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "The CSV file is empty")
		return
	}
	reader := csv.NewReader(strings.NewReader(raw))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "The CSV file could not be parsed: "+err.Error())
		return
	}
	if len(records) == 0 {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "The CSV file has no header row")
		return
	}
	headers := make([]string, len(records[0]))
	seenHeaders := map[string]bool{}
	unknown := []string{}
	for index, header := range records[0] {
		normalized := normalizeMigrationCSVHeader(header)
		headers[index] = normalized
		if !migrationCSVHeaders[normalized] {
			unknown = append(unknown, strings.TrimSpace(header))
			continue
		}
		if seenHeaders[normalized] {
			writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "The CSV file has a duplicate "+normalized+" column")
			return
		}
		seenHeaders[normalized] = true
	}
	if len(unknown) > 0 && !body.AllowUnknownColumns {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "Unknown CSV columns: "+strings.Join(unknown, ", ")+". Enable the unknown-columns option to ignore them.")
		return
	}
	if !seenHeaders["email"] || !seenHeaders["password"] {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", "The CSV file needs email and password columns")
		return
	}
	if len(records)-1 > maxMigrationCSVRows {
		writeError(w, http.StatusBadRequest, "MIGRATION_CSV", fmt.Sprintf("Add at most %d mailboxes in one batch", maxMigrationCSVRows))
		return
	}
	rows := []migrationCSVRow{}
	errors := []string{}
	seenEmails := map[string]bool{}
	for rowIndex, record := range records[1:] {
		if len(record) == 0 || (len(record) == 1 && strings.TrimSpace(record[0]) == "") {
			continue
		}
		values := map[string]string{}
		for index, header := range headers {
			if index < len(record) && migrationCSVHeaders[header] {
				values[header] = strings.TrimSpace(record[index])
			}
		}
		email := strings.TrimSpace(strings.ToLower(values["email"]))
		if _, err := normalizeMailImportEmail(email); err != nil {
			errors = append(errors, fmt.Sprintf("row %d: enter a valid email address", rowIndex+2))
			continue
		}
		if seenEmails[email] {
			errors = append(errors, fmt.Sprintf("row %d: duplicates mailbox %s", rowIndex+2, email))
			continue
		}
		if strings.TrimSpace(values["password"]) == "" {
			errors = append(errors, fmt.Sprintf("row %d: mailbox password or OAuth token is required", rowIndex+2))
			continue
		}
		seenEmails[email] = true
		quota, _ := strconv.ParseFloat(values["target_quota_gb"], 64)
		rows = append(rows, migrationCSVRow{
			Email: email, NotifyEmail: strings.TrimSpace(values["notify_email"]),
			TargetMode:    strings.ToLower(strings.TrimSpace(values["target_mode"])),
			TargetUserID:  strings.TrimSpace(values["target_user_id"]),
			TargetEmail:   strings.TrimSpace(values["target_email"]),
			TargetName:    strings.TrimSpace(values["target_name"]),
			TargetRole:    strings.ToLower(strings.TrimSpace(values["target_role"])),
			TargetQuotaGB: quota, HasPassword: true,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": len(errors) == 0, "rows": rows, "errors": errors,
		"total": len(rows), "unknownColumns": unknown,
	})
}

func (m Module) AdminExportMigrationCSV(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id != "" {
		var exists bool
		if err := m.host.DB().QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM mail_import_jobs WHERE id=$1 AND tenant_id=$2)
		`, id, sess.TenantID).Scan(&exists); err != nil || !exists {
			writeError(w, http.StatusNotFound, "MIGRATION_BATCH_NOT_FOUND", "Migration batch not found")
			return
		}
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer := csv.NewWriter(w)
	defer writer.Flush()
	if id == "" {
		w.Header().Set("Content-Disposition", `attachment; filename="migration-batches.csv"`)
		_ = writer.Write([]string{"id", "name", "type", "status", "total", "completed", "failed", "imported_messages", "created_at"})
		rows, err := m.host.DB().Query(r.Context(), `
			SELECT id, COALESCE(NULLIF(batch_name,''), host), migration_type, status, total_items,
			       completed_items, failed_items, imported_messages, created_at
			FROM mail_import_jobs WHERE tenant_id=$1 ORDER BY created_at DESC
		`, sess.TenantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "MIGRATION_CSV", "Could not export migration batches")
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id, name, migrationType, status string
			var total, completed, failed int
			var messages int64
			var createdAt time.Time
			if rows.Scan(&id, &name, &migrationType, &status, &total, &completed, &failed, &messages, &createdAt) == nil {
				_ = writer.Write([]string{
					csvSafe(id), csvSafe(name), csvSafe(migrationType), csvSafe(status),
					strconv.Itoa(total), strconv.Itoa(completed), strconv.Itoa(failed),
					strconv.FormatInt(messages, 10), formatAdminTime(createdAt),
				})
			}
		}
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="migration-`+sanitizeCSVFilename(id)+`.csv"`)
	_ = writer.Write([]string{"source_email", "target_mode", "target_email", "status", "imported_messages", "total_messages", "notify_email", "error"})
	rows, err := m.host.DB().Query(r.Context(), `
		SELECT source_email::text, target_mode, target_email::text, status, imported_messages, total_messages,
		       notify_email::text, error
		FROM mail_import_items WHERE job_id=$1 AND tenant_id=$2 ORDER BY created_at, id
	`, id, sess.TenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_CSV", "Could not export the migration batch")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var source, mode, target, status, notify, itemError string
		var imported, total int64
		if rows.Scan(&source, &mode, &target, &status, &imported, &total, &notify, &itemError) == nil {
			_ = writer.Write([]string{
				csvSafe(source), csvSafe(mode), csvSafe(target), csvSafe(status),
				strconv.FormatInt(imported, 10), strconv.FormatInt(total, 10), csvSafe(notify), csvSafe(itemError),
			})
		}
	}
}

func csvSafe(value string) string {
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

func sanitizeCSVFilename(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, value)
	if value == "" {
		return "batch"
	}
	return value
}
