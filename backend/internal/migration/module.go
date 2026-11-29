package migration

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	core "github.com/CryptRoute/Alt8Mail/backend/internal/enterprise"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Host is the subset of the core administration host used by the migration
// engine. The core owns route registration, permissions and worker startup.
type Host interface {
	DB() *pgxpool.Pool
	Logger() *slog.Logger

	Principal(r *http.Request) (core.Principal, bool)
	AdminCan(r *http.Request, permission string) bool
	AuditAdmin(r *http.Request, action, target, detail string, metadata map[string]any)

	SealSecret(value string) (string, error)
	OpenSecret(value string) (string, error)
	LocalIMAPConfig(email string) (string, *tls.Config, string, string, error)
	ProvisionImportedUser(ctx context.Context, req core.MailImportProvisionRequest) (string, string, string, error)
	ReissueImportedUserCredentials(ctx context.Context, userID, email string) (string, string, error)
	SendMigrationNotice(ctx context.Context, tenantID, preferredUserID, to, name, mailbox, password string) error
	SendMigrationReport(ctx context.Context, tenantID, preferredUserID, to, subject, body string) error
	ImportScan(ctx context.Context, data []byte) (bool, error)
	DomainVerified(ctx context.Context, tenantID, domain string) bool
}

// AdminCreate handles POST /mail-import/jobs.
func (m Module) AdminCreate(w http.ResponseWriter, r *http.Request) {
	m.adminMailImportCreate(w, r)
}

// AdminList handles GET /mail-import/jobs.
func (m Module) AdminList(w http.ResponseWriter, r *http.Request) {
	m.adminMailImportJobs(w, r)
}

// AdminGet handles GET /mail-import/jobs/{id}.
func (m Module) AdminGet(w http.ResponseWriter, r *http.Request) {
	m.adminMailImportJob(w, r)
}

// AdminMap handles PUT /mail-import/jobs/{id}/mapping.
func (m Module) AdminMap(w http.ResponseWriter, r *http.Request) {
	m.adminMailImportMapping(w, r)
}

// AdminCancel handles POST /mail-import/jobs/{id}/cancel.
func (m Module) AdminCancel(w http.ResponseWriter, r *http.Request) {
	m.adminMailImportCancel(w, r)
}

// AdminFidelity handles GET /mail-import/jobs/{id}/fidelity.
func (m Module) AdminFidelity(w http.ResponseWriter, r *http.Request) {
	m.adminMigrationFidelity(w, r)
}

// RunRecovery resumes jobs left in an active state by a previous process.
func (m Module) RunRecovery(ctx context.Context) {
	m.mailImportRecoveryWorker(ctx)
}

func newID(prefix string) string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return prefix + "_" + base64.RawURLEncoding.EncodeToString(buf)
}

func formatAdminTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}

func stateBool(m map[string]any, key string) bool {
	value, _ := m[key].(bool)
	return value
}

func stateInt(m map[string]any, key string) int64 {
	switch value := m[key].(type) {
	case float64:
		return int64(value)
	case int64:
		return value
	case int:
		return int64(value)
	case uint32:
		return int64(value)
	case int32:
		return int64(value)
	case uint:
		return int64(value)
	case json.Number:
		parsed, _ := value.Int64()
		return parsed
	}
	return 0
}

func splitEmail(email string) (string, string) {
	email = strings.ToLower(strings.TrimSpace(email))
	index := strings.LastIndex(email, "@")
	if index <= 0 || index == len(email)-1 {
		return "", ""
	}
	return email[:index], email[index+1:]
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	payload, err := json.Marshal(body)
	if err != nil {
		http.Error(w, "internal encoding error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}
