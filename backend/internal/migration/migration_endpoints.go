package migration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type migrationEndpointRecord struct {
	ID              string
	TenantID        string
	Name            string
	Type            string
	Host            string
	Port            int
	Security        string
	AuthType        string
	Username        string
	SecretSealed    string
	MaxConcurrent   int
	MaxIncremental  int
	Settings        []byte
	ValidationState string
	LastTestedAt    *time.Time
	LastError       string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type migrationEndpointBody struct {
	Name           *string         `json:"name"`
	Type           *string         `json:"type"`
	Host           *string         `json:"host"`
	Port           *int            `json:"port"`
	Security       *string         `json:"security"`
	AuthType       *string         `json:"authType"`
	Username       *string         `json:"username"`
	Secret         *string         `json:"secret"`
	MaxConcurrent  *int            `json:"maxConcurrent"`
	MaxIncremental *int            `json:"maxIncremental"`
	Settings       json.RawMessage `json:"settings"`
}

func (m Module) migrationEndpointByID(ctx context.Context, tenantID, id string) (migrationEndpointRecord, error) {
	var endpoint migrationEndpointRecord
	var settings []byte
	var lastTested *time.Time
	err := m.host.DB().QueryRow(ctx, `
		SELECT id, tenant_id::text, name, type, host, port, security, auth_type, username,
		       secret_sealed, max_concurrent, max_incremental, settings, validation_state,
		       last_tested_at, last_error, created_at, updated_at
		FROM migration_endpoints
		WHERE id=$1 AND tenant_id=$2
	`, id, tenantID).Scan(&endpoint.ID, &endpoint.TenantID, &endpoint.Name, &endpoint.Type,
		&endpoint.Host, &endpoint.Port, &endpoint.Security, &endpoint.AuthType, &endpoint.Username,
		&endpoint.SecretSealed, &endpoint.MaxConcurrent, &endpoint.MaxIncremental, &settings,
		&endpoint.ValidationState, &lastTested, &endpoint.LastError, &endpoint.CreatedAt, &endpoint.UpdatedAt)
	endpoint.Settings = settings
	endpoint.LastTestedAt = lastTested
	return endpoint, err
}

func (m Module) migrationEndpointPayload(endpoint migrationEndpointRecord) map[string]any {
	settings := json.RawMessage(`{}`)
	if len(endpoint.Settings) > 0 {
		settings = json.RawMessage(endpoint.Settings)
	}
	payload := map[string]any{
		"id": endpoint.ID, "name": endpoint.Name, "type": endpoint.Type,
		"host": endpoint.Host, "port": endpoint.Port, "security": endpoint.Security,
		"authType": endpoint.AuthType, "username": endpoint.Username,
		"hasSecret":     strings.TrimSpace(endpoint.SecretSealed) != "",
		"maxConcurrent": endpoint.MaxConcurrent, "maxIncremental": endpoint.MaxIncremental,
		"settings": settings, "validationState": endpoint.ValidationState,
		"lastError": endpoint.LastError, "createdAt": formatAdminTime(endpoint.CreatedAt),
		"updatedAt": formatAdminTime(endpoint.UpdatedAt),
	}
	if endpoint.LastTestedAt != nil {
		payload["lastTestedAt"] = formatAdminTime(*endpoint.LastTestedAt)
	}
	return payload
}

func normalizeMigrationEndpoint(endpoint *migrationEndpointRecord) error {
	endpoint.Name = strings.TrimSpace(endpoint.Name)
	if endpoint.Name == "" {
		return fmt.Errorf("give the endpoint a name")
	}
	if len([]rune(endpoint.Name)) > 100 {
		return fmt.Errorf("the endpoint name is too long")
	}
	endpoint.Type = strings.ToLower(strings.TrimSpace(endpoint.Type))
	switch endpoint.Type {
	case "", "imap":
		endpoint.Type = "imap"
	case "pop3", "gmail", "graph", "alt8mail":
	default:
		return fmt.Errorf("choose IMAP, POP3, Gmail, Microsoft 365 or Alt8Mail")
	}
	endpoint.Security = strings.ToLower(strings.TrimSpace(endpoint.Security))
	if endpoint.Security == "" {
		endpoint.Security = "ssl"
	}
	if endpoint.Security != "ssl" && endpoint.Security != "starttls" && endpoint.Security != "none" {
		return fmt.Errorf("security must be ssl, starttls or none")
	}
	if endpoint.Type == "gmail" || endpoint.Type == "graph" {
		if endpoint.Type == "gmail" {
			endpoint.Host = "gmail.googleapis.com"
		} else {
			endpoint.Host = "graph.microsoft.com"
		}
		endpoint.Port = 443
		endpoint.Security = "ssl"
		endpoint.AuthType = "oauth"
	} else {
		endpoint.AuthType = strings.ToLower(strings.TrimSpace(endpoint.AuthType))
		if endpoint.AuthType == "" {
			endpoint.AuthType = "password"
		}
		if endpoint.AuthType != "password" {
			return fmt.Errorf("only Gmail and Microsoft 365 endpoints use OAuth")
		}
		endpoint.Host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(endpoint.Host)), ".")
		if !validMailImportHost(endpoint.Host) {
			return fmt.Errorf("enter a valid source server hostname or IP address")
		}
		if endpoint.Port == 0 {
			switch {
			case endpoint.Type == "pop3" && endpoint.Security == "ssl":
				endpoint.Port = 995
			case endpoint.Type == "pop3":
				endpoint.Port = 110
			case endpoint.Security == "ssl":
				endpoint.Port = 993
			default:
				endpoint.Port = 143
			}
		}
		if endpoint.Port < 1 || endpoint.Port > 65535 {
			return fmt.Errorf("the port must be between 1 and 65535")
		}
		if endpoint.Security != "ssl" && ((endpoint.Type == "pop3" && endpoint.Port == 995) || (endpoint.Type != "pop3" && endpoint.Port == 993)) {
			return fmt.Errorf("port 993/995 requires SSL/TLS; use port 143 or 110 for STARTTLS")
		}
	}
	endpoint.Username = strings.TrimSpace(endpoint.Username)
	if len(endpoint.Username) > 320 {
		return fmt.Errorf("the account username is too long")
	}
	if endpoint.MaxConcurrent == 0 {
		endpoint.MaxConcurrent = 20
	}
	if endpoint.MaxConcurrent < 1 || endpoint.MaxConcurrent > 200 {
		return fmt.Errorf("max concurrent migrations must be between 1 and 200")
	}
	if endpoint.MaxIncremental == 0 {
		endpoint.MaxIncremental = 10
	}
	if endpoint.MaxIncremental < 0 || endpoint.MaxIncremental > 200 {
		return fmt.Errorf("max concurrent incremental syncs must be between 0 and 200")
	}
	if len(endpoint.Settings) == 0 {
		endpoint.Settings = []byte("{}")
	}
	var settings map[string]any
	if err := json.Unmarshal(endpoint.Settings, &settings); err != nil {
		return fmt.Errorf("endpoint settings must be a JSON object")
	}
	if settings == nil {
		endpoint.Settings = []byte("{}")
	}
	if len(endpoint.Settings) > 16*1024 {
		return fmt.Errorf("endpoint settings are too large")
	}
	return nil
}

func (m Module) AdminListEndpoints(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	rows, err := m.host.DB().Query(r.Context(), `
		SELECT id, tenant_id::text, name, type, host, port, security, auth_type, username,
		       secret_sealed, max_concurrent, max_incremental, settings, validation_state,
		       last_tested_at, last_error, created_at, updated_at
		FROM migration_endpoints
		WHERE tenant_id=$1
		ORDER BY name, id
	`, sess.TenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINTS", "Could not load migration endpoints")
		return
	}
	defer rows.Close()
	endpoints := []map[string]any{}
	for rows.Next() {
		var endpoint migrationEndpointRecord
		var settings []byte
		var lastTested *time.Time
		if rows.Scan(&endpoint.ID, &endpoint.TenantID, &endpoint.Name, &endpoint.Type, &endpoint.Host,
			&endpoint.Port, &endpoint.Security, &endpoint.AuthType, &endpoint.Username, &endpoint.SecretSealed,
			&endpoint.MaxConcurrent, &endpoint.MaxIncremental, &settings, &endpoint.ValidationState,
			&lastTested, &endpoint.LastError, &endpoint.CreatedAt, &endpoint.UpdatedAt) == nil {
			endpoint.Settings = settings
			endpoint.LastTestedAt = lastTested
			endpoints = append(endpoints, m.migrationEndpointPayload(endpoint))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"endpoints": endpoints, "count": len(endpoints)})
}

func (m Module) AdminCreateEndpoint(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	var body migrationEndpointBody
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	endpoint := migrationEndpointRecord{
		TenantID: sess.TenantID, Name: valueOrZero(body.Name), Type: valueOrZero(body.Type),
		Host: valueOrZero(body.Host), Security: valueOrZero(body.Security), AuthType: valueOrZero(body.AuthType),
		Username: valueOrZero(body.Username), Settings: body.Settings,
	}
	if body.Port != nil {
		endpoint.Port = *body.Port
	}
	if body.MaxConcurrent != nil {
		endpoint.MaxConcurrent = *body.MaxConcurrent
	}
	if body.MaxIncremental != nil {
		endpoint.MaxIncremental = *body.MaxIncremental
	}
	if err := normalizeMigrationEndpoint(&endpoint); err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_ENDPOINT", err.Error())
		return
	}
	secret := ""
	if body.Secret != nil {
		secret = *body.Secret
		if strings.TrimSpace(secret) == "" {
			secret = ""
		}
		if len(secret) > 8*1024 {
			writeError(w, http.StatusBadRequest, "MIGRATION_ENDPOINT", "The endpoint credential is too large")
			return
		}
	}
	sealed := ""
	if secret != "" {
		var err error
		sealed, err = m.host.SealSecret(secret)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not protect the endpoint credential")
			return
		}
	}
	endpoint.SecretSealed = sealed
	endpoint.ID = newID("migep")
	if _, err := m.host.DB().Exec(r.Context(), `
		INSERT INTO migration_endpoints (id, tenant_id, name, type, host, port, security, auth_type,
		       username, secret_sealed, max_concurrent, max_incremental, settings, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14)
	`, endpoint.ID, endpoint.TenantID, endpoint.Name, endpoint.Type, endpoint.Host, endpoint.Port,
		endpoint.Security, endpoint.AuthType, endpoint.Username, endpoint.SecretSealed,
		endpoint.MaxConcurrent, endpoint.MaxIncremental, string(endpoint.Settings), sess.UserID); err != nil {
		if migrationUniqueViolation(err) {
			writeError(w, http.StatusConflict, "MIGRATION_ENDPOINT_EXISTS", "An endpoint with that name already exists")
		} else {
			writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not create the endpoint")
		}
		return
	}
	m.host.AuditAdmin(r, "admin.migration_endpoint_created", endpoint.Name, "Created a migration endpoint", map[string]any{
		"tenantId": sess.TenantID, "endpointId": endpoint.ID, "type": endpoint.Type,
	})
	saved, err := m.migrationEndpointByID(r.Context(), sess.TenantID, endpoint.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not load the endpoint")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "endpoint": m.migrationEndpointPayload(saved)})
}

func (m Module) AdminGetEndpoint(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	endpoint, err := m.migrationEndpointByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_ENDPOINT_NOT_FOUND", "Migration endpoint not found")
		return
	}
	tests := []map[string]any{}
	rows, err := m.host.DB().Query(r.Context(), `
		SELECT state, message, latency_ms, created_at
		FROM migration_endpoint_tests
		WHERE endpoint_id=$1 AND tenant_id=$2
		ORDER BY created_at DESC LIMIT 10
	`, endpoint.ID, sess.TenantID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var state, message string
			var latency int
			var createdAt time.Time
			if rows.Scan(&state, &message, &latency, &createdAt) == nil {
				tests = append(tests, map[string]any{
					"state": state, "message": message, "latencyMs": latency, "testedAt": formatAdminTime(createdAt),
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"endpoint": m.migrationEndpointPayload(endpoint), "tests": tests})
}

func (m Module) AdminUpdateEndpoint(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	endpoint, err := m.migrationEndpointByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_ENDPOINT_NOT_FOUND", "Migration endpoint not found")
		return
	}
	var body migrationEndpointBody
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	resetValidation := false
	if body.Name != nil {
		endpoint.Name = *body.Name
	}
	if body.Type != nil {
		resetValidation = resetValidation || endpoint.Type != strings.ToLower(strings.TrimSpace(*body.Type))
		endpoint.Type = *body.Type
	}
	if body.Host != nil {
		resetValidation = resetValidation || endpoint.Host != strings.TrimSpace(*body.Host)
		endpoint.Host = *body.Host
	}
	if body.Port != nil {
		resetValidation = resetValidation || endpoint.Port != *body.Port
		endpoint.Port = *body.Port
	}
	if body.Security != nil {
		resetValidation = resetValidation || endpoint.Security != strings.TrimSpace(*body.Security)
		endpoint.Security = *body.Security
	}
	if body.AuthType != nil {
		resetValidation = resetValidation || endpoint.AuthType != strings.TrimSpace(*body.AuthType)
		endpoint.AuthType = *body.AuthType
	}
	if body.Username != nil {
		resetValidation = resetValidation || endpoint.Username != strings.TrimSpace(*body.Username)
		endpoint.Username = *body.Username
	}
	if body.MaxConcurrent != nil {
		endpoint.MaxConcurrent = *body.MaxConcurrent
	}
	if body.MaxIncremental != nil {
		endpoint.MaxIncremental = *body.MaxIncremental
	}
	if body.Settings != nil {
		endpoint.Settings = body.Settings
	}
	if err := normalizeMigrationEndpoint(&endpoint); err != nil {
		writeError(w, http.StatusBadRequest, "MIGRATION_ENDPOINT", err.Error())
		return
	}
	if body.Secret != nil {
		secret := *body.Secret
		if strings.TrimSpace(secret) == "" {
			secret = ""
		}
		if len(secret) > 8*1024 {
			writeError(w, http.StatusBadRequest, "MIGRATION_ENDPOINT", "The endpoint credential is too large")
			return
		}
		sealed := ""
		if secret != "" {
			sealed, err = m.host.SealSecret(secret)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not protect the endpoint credential")
				return
			}
		}
		endpoint.SecretSealed = sealed
		resetValidation = true
	}
	validationState := endpoint.ValidationState
	lastError := endpoint.LastError
	if resetValidation {
		validationState = "untested"
		lastError = ""
	}
	if _, err := m.host.DB().Exec(r.Context(), `
		UPDATE migration_endpoints
		SET name=$3, type=$4, host=$5, port=$6, security=$7, auth_type=$8, username=$9,
		    secret_sealed=$10, max_concurrent=$11, max_incremental=$12, settings=$13::jsonb,
		    validation_state=$14, last_error=$15, last_tested_at=CASE WHEN $14='untested' THEN NULL ELSE last_tested_at END,
		    updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, endpoint.ID, sess.TenantID, endpoint.Name, endpoint.Type, endpoint.Host, endpoint.Port,
		endpoint.Security, endpoint.AuthType, endpoint.Username, endpoint.SecretSealed,
		endpoint.MaxConcurrent, endpoint.MaxIncremental, string(endpoint.Settings),
		validationState, lastError); err != nil {
		if migrationUniqueViolation(err) {
			writeError(w, http.StatusConflict, "MIGRATION_ENDPOINT_EXISTS", "An endpoint with that name already exists")
		} else {
			writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not update the endpoint")
		}
		return
	}
	m.host.AuditAdmin(r, "admin.migration_endpoint_updated", endpoint.Name, "Updated a migration endpoint", map[string]any{
		"tenantId": sess.TenantID, "endpointId": endpoint.ID,
	})
	saved, _ := m.migrationEndpointByID(r.Context(), sess.TenantID, endpoint.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "endpoint": m.migrationEndpointPayload(saved)})
}

func (m Module) AdminDeleteEndpoint(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	endpoint, err := m.migrationEndpointByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_ENDPOINT_NOT_FOUND", "Migration endpoint not found")
		return
	}
	var batches int
	if err := m.host.DB().QueryRow(r.Context(), `
		SELECT count(*) FROM mail_import_jobs WHERE tenant_id=$1 AND endpoint_id=$2
	`, sess.TenantID, endpoint.ID).Scan(&batches); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not check endpoint usage")
		return
	}
	if batches > 0 {
		writeError(w, http.StatusConflict, "MIGRATION_ENDPOINT_IN_USE", "This endpoint is used by existing migration batches")
		return
	}
	if _, err := m.host.DB().Exec(r.Context(), `DELETE FROM migration_endpoints WHERE id=$1 AND tenant_id=$2`, endpoint.ID, sess.TenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not delete the endpoint")
		return
	}
	m.host.AuditAdmin(r, "admin.migration_endpoint_deleted", endpoint.Name, "Deleted a migration endpoint", map[string]any{
		"tenantId": sess.TenantID, "endpointId": endpoint.ID,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (m Module) AdminTestEndpoint(w http.ResponseWriter, r *http.Request) {
	sess, _ := m.host.Principal(r)
	endpoint, err := m.migrationEndpointByID(r.Context(), sess.TenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "MIGRATION_ENDPOINT_NOT_FOUND", "Migration endpoint not found")
		return
	}
	state := "invalid"
	message := "Add an account username and credential before testing"
	latency := 0
	started := time.Now()
	if strings.TrimSpace(endpoint.Username) != "" && strings.TrimSpace(endpoint.SecretSealed) != "" {
		secret, openErr := m.host.OpenSecret(endpoint.SecretSealed)
		if openErr != nil {
			message = "The stored endpoint credential could not be read"
		} else {
			protocol := endpoint.Type
			if protocol == "alt8mail" {
				protocol = "imap"
			}
			job := mailImportJobRecord{
				Protocol: protocol, Host: endpoint.Host, Port: endpoint.Port,
				Security: endpoint.Security, SkipVerify: migrationEndpointSkipVerify(endpoint.Settings),
			}
			if testErr := m.validateSourceLogin(job, endpoint.Username, secret); testErr != nil {
				message = truncate(sanitizeMailText(testErr.Error()), 500)
			} else {
				state = "valid"
				message = "Connection and credentials verified"
			}
		}
	}
	latency = int(time.Since(started).Milliseconds())
	testID := newID("migeptest")
	if _, err := m.host.DB().Exec(r.Context(), `
		INSERT INTO migration_endpoint_tests (id, endpoint_id, tenant_id, state, message, latency_ms, tested_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, testID, endpoint.ID, sess.TenantID, state, message, latency, sess.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not record the endpoint test")
		return
	}
	if _, err := m.host.DB().Exec(r.Context(), `
		UPDATE migration_endpoints
		SET validation_state=$3, last_tested_at=now(), last_error=$4, updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, endpoint.ID, sess.TenantID, state, message); err != nil {
		writeError(w, http.StatusInternalServerError, "MIGRATION_ENDPOINT", "Could not update the endpoint status")
		return
	}
	m.host.AuditAdmin(r, "admin.migration_endpoint_tested", endpoint.Name, "Tested a migration endpoint", map[string]any{
		"tenantId": sess.TenantID, "endpointId": endpoint.ID, "state": state,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": state == "valid", "state": state, "message": message, "latencyMs": latency,
		"testedAt": formatAdminTime(time.Now().UTC()),
	})
}

func migrationEndpointSkipVerify(settings []byte) bool {
	var values map[string]any
	if len(settings) == 0 || json.Unmarshal(settings, &values) != nil {
		return false
	}
	value, _ := values["skipVerify"].(bool)
	return value
}

func valueOrZero(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func migrationUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "duplicate key") || strings.Contains(message, "unique constraint")
}
