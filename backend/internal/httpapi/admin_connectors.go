package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/connectorcrypto"
	"github.com/CryptRoute/Alt8Mail/backend/internal/mailconnector"
	"github.com/jackc/pgx/v5"
)

func (s *Server) registerAdminConnectorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /mail-flow/connectors", s.adminRequirePermission("mailflow.read", s.adminListConnectors))
	mux.HandleFunc("POST /mail-flow/connectors", s.adminRequirePermission("mailflow.manage", s.adminCreateConnector))
	mux.HandleFunc("GET /mail-flow/connectors/{id}", s.adminRequirePermission("mailflow.read", s.adminGetConnector))
	mux.HandleFunc("PATCH /mail-flow/connectors/{id}", s.adminRequirePermission("mailflow.manage", s.adminUpdateConnector))
	mux.HandleFunc("DELETE /mail-flow/connectors/{id}", s.adminRequirePermission("mailflow.manage", s.adminDeleteConnector))
	mux.HandleFunc("POST /mail-flow/connectors/{id}/validate", s.adminRequirePermission("mailflow.manage", s.adminValidateConnector))
	mux.HandleFunc("POST /mail-flow/connectors/{id}/test", s.adminRequirePermission("mailflow.manage", s.adminTestConnector))
}

const connectorSelectColumns = `
	c.id, c.tenant_id::text, c.direction, c.name, c.use_case, c.enabled, c.priority,
	c.source_type, c.target_type, c.domains,
	ARRAY(SELECT x::text FROM unnest(c.allowed_ips) x),
	c.smart_host, c.port, c.tls_mode, c.auth_type, c.username,
	c.secret_sealed, c.certificate_pem, c.validation_state, c.validation_warnings,
	c.last_error, c.last_tested_at, c.last_test_status, c.last_test_detail,
	COALESCE(c.created_by::text, ''), c.created_at, c.updated_at,
	COALESCE(st.status, ''), st.applied_at, COALESCE(st.detail, '')`

type mailConnectorRecord struct {
	ID                 string
	TenantID           string
	Direction          string
	Name               string
	UseCase            string
	Enabled            bool
	Priority           int
	SourceType         string
	TargetType         string
	Domains            []string
	AllowedIPs         []string
	SmartHost          string
	Port               int
	TLSMode            string
	AuthType           string
	Username           string
	sealedSecret       string
	HasSecret          bool
	CertificatePEM     string
	ValidationState    string
	ValidationWarnings []string
	LastError          string
	LastTestedAt       *time.Time
	LastTestStatus     string
	LastTestDetail     string
	CreatedBy          string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	AppliedState       string
	AppliedAt          *time.Time
	AppliedDetail      string
}

type connectorScanner interface {
	Scan(dest ...any) error
}

func scanMailConnector(scanner connectorScanner) (mailConnectorRecord, error) {
	var record mailConnectorRecord
	var warningsJSON []byte
	err := scanner.Scan(&record.ID, &record.TenantID, &record.Direction, &record.Name, &record.UseCase,
		&record.Enabled, &record.Priority, &record.SourceType, &record.TargetType, &record.Domains,
		&record.AllowedIPs, &record.SmartHost, &record.Port, &record.TLSMode, &record.AuthType,
		&record.Username, &record.sealedSecret, &record.CertificatePEM, &record.ValidationState,
		&warningsJSON, &record.LastError, &record.LastTestedAt, &record.LastTestStatus,
		&record.LastTestDetail, &record.CreatedBy, &record.CreatedAt, &record.UpdatedAt,
		&record.AppliedState, &record.AppliedAt, &record.AppliedDetail)
	if err != nil {
		return record, err
	}
	_ = json.Unmarshal(warningsJSON, &record.ValidationWarnings)
	record.HasSecret = record.sealedSecret != ""
	if record.ValidationWarnings == nil {
		record.ValidationWarnings = []string{}
	}
	if record.Domains == nil {
		record.Domains = []string{}
	}
	if record.AllowedIPs == nil {
		record.AllowedIPs = []string{}
	}
	return record, nil
}

func (s *Server) loadMailConnector(ctx context.Context, tenantID, id string) (mailConnectorRecord, error) {
	return scanMailConnector(s.store.DB.QueryRow(ctx, `
		SELECT `+connectorSelectColumns+`
		FROM public.mail_connectors c
		LEFT JOIN control.mail_connector_state st ON st.connector_id = c.id
		WHERE c.id = $1 AND c.tenant_id = $2
	`, strings.TrimSpace(id), tenantID))
}

func connectorPayload(record mailConnectorRecord, includeCertificate bool) map[string]any {
	state := record.AppliedState
	if state == "" {
		if record.Enabled {
			state = "pending"
		} else {
			state = "disabled"
		}
	}
	payload := map[string]any{
		"id": record.ID, "direction": record.Direction, "name": record.Name,
		"useCase": record.UseCase, "enabled": record.Enabled, "priority": record.Priority,
		"sourceType": record.SourceType, "targetType": record.TargetType,
		"domains": record.Domains, "allowedIps": record.AllowedIPs,
		"smartHost": record.SmartHost, "port": record.Port, "tlsMode": record.TLSMode,
		"authType": record.AuthType, "username": record.Username, "hasSecret": record.HasSecret,
		"certificateConfigured": strings.TrimSpace(record.CertificatePEM) != "",
		"validationState":       record.ValidationState, "validationWarnings": record.ValidationWarnings,
		"lastError": record.LastError, "lastTestedAt": record.LastTestedAt,
		"lastTestStatus": record.LastTestStatus, "lastTestDetail": record.LastTestDetail,
		"createdBy": record.CreatedBy, "createdAt": record.CreatedAt, "updatedAt": record.UpdatedAt,
		"appliedState": state, "appliedAt": record.AppliedAt, "appliedDetail": record.AppliedDetail,
	}
	if includeCertificate {
		payload["certificatePem"] = record.CertificatePEM
	}
	return payload
}

func (s *Server) adminListConnectors(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	query := r.URL.Query()
	page := parseIntDefault(query.Get("page"), 1)
	limit := parseIntDefault(query.Get("limit"), 50)
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	where := []string{"c.tenant_id = $1"}
	args := []any{sess.ActiveTenantID}
	position := 2
	if search := strings.TrimSpace(query.Get("q")); search != "" {
		where = append(where, fmt.Sprintf("(c.name ILIKE $%d OR c.use_case ILIKE $%d OR array_to_string(c.domains, ',') ILIKE $%d)", position, position, position))
		args = append(args, "%"+search+"%")
		position++
	}
	switch direction := strings.ToLower(strings.TrimSpace(query.Get("direction"))); direction {
	case "", "all":
	case mailconnector.DirectionInbound, mailconnector.DirectionOutbound:
		where = append(where, fmt.Sprintf("c.direction = $%d", position))
		args = append(args, direction)
		position++
	default:
		writeError(w, http.StatusBadRequest, "CONNECTOR_DIRECTION", "Unknown connector direction")
		return
	}
	switch status := strings.ToLower(strings.TrimSpace(query.Get("status"))); status {
	case "", "all":
	case "enabled":
		where = append(where, "c.enabled = true")
	case "disabled":
		where = append(where, "c.enabled = false")
	case mailconnector.StateInvalid:
		where = append(where, "c.validation_state = 'invalid'")
	case mailconnector.StateWarning:
		where = append(where, "c.validation_state = 'warning'")
	default:
		writeError(w, http.StatusBadRequest, "CONNECTOR_STATUS", "Unknown connector status filter")
		return
	}
	condition := strings.Join(where, " AND ")
	var total int64
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM public.mail_connectors c WHERE `+condition, args...).Scan(&total)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT `+connectorSelectColumns+`
		FROM public.mail_connectors c
		LEFT JOIN control.mail_connector_state st ON st.connector_id = c.id
		WHERE `+condition+`
		ORDER BY c.direction, c.priority, lower(c.name)
		LIMIT $`+fmt.Sprint(position)+` OFFSET $`+fmt.Sprint(position+1),
		append(args, limit, (page-1)*limit)...)
	if err != nil {
		writeFromError(w, err)
		return
	}
	defer rows.Close()
	connectors := []map[string]any{}
	for rows.Next() {
		record, err := scanMailConnector(rows)
		if err == nil {
			connectors = append(connectors, connectorPayload(record, false))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connectors": connectors, "total": total, "page": page, "limit": limit,
	})
}

type mailConnectorInput struct {
	Direction      *string   `json:"direction"`
	Name           *string   `json:"name"`
	UseCase        *string   `json:"useCase"`
	Enabled        *bool     `json:"enabled"`
	Priority       *int      `json:"priority"`
	SourceType     *string   `json:"sourceType"`
	TargetType     *string   `json:"targetType"`
	Domains        *[]string `json:"domains"`
	AllowedIPs     *[]string `json:"allowedIps"`
	SmartHost      *string   `json:"smartHost"`
	Port           *int      `json:"port"`
	TLSMode        *string   `json:"tlsMode"`
	AuthType       *string   `json:"authType"`
	Username       *string   `json:"username"`
	Secret         *string   `json:"secret"`
	ClearSecret    *bool     `json:"clearSecret"`
	CertificatePEM *string   `json:"certificatePem"`
}

func connectorConfigFromRecord(record mailConnectorRecord) mailconnector.Config {
	return mailconnector.Config{
		Direction: record.Direction, Name: record.Name, UseCase: record.UseCase,
		Enabled: record.Enabled, Priority: record.Priority,
		SourceType: record.SourceType, TargetType: record.TargetType,
		Domains: record.Domains, AllowedIPs: record.AllowedIPs, SmartHost: record.SmartHost,
		Port: record.Port, TLSMode: record.TLSMode, AuthType: record.AuthType,
		Username: record.Username, HasStoredSecret: record.HasSecret,
		CertificatePEM: record.CertificatePEM,
	}
}

func applyConnectorInput(config *mailconnector.Config, input mailConnectorInput) {
	if input.Direction != nil {
		config.Direction = *input.Direction
	}
	if input.Name != nil {
		config.Name = *input.Name
	}
	if input.UseCase != nil {
		config.UseCase = *input.UseCase
	}
	if input.Priority != nil {
		config.Priority = *input.Priority
	} else {
		config.Priority = 100
	}
	if input.SourceType != nil {
		config.SourceType = *input.SourceType
	}
	if input.TargetType != nil {
		config.TargetType = *input.TargetType
	}
	if input.Domains != nil {
		config.Domains = append([]string(nil), (*input.Domains)...)
	}
	if input.AllowedIPs != nil {
		config.AllowedIPs = append([]string(nil), (*input.AllowedIPs)...)
	}
	if input.SmartHost != nil {
		config.SmartHost = *input.SmartHost
	}
	if input.Port != nil {
		config.Port = *input.Port
	}
	if input.TLSMode != nil {
		config.TLSMode = *input.TLSMode
	}
	if input.AuthType != nil {
		config.AuthType = *input.AuthType
	}
	if input.Username != nil {
		config.Username = *input.Username
	}
	if input.Secret != nil {
		config.NewSecret = *input.Secret
	}
	if input.CertificatePEM != nil {
		config.CertificatePEM = *input.CertificatePEM
	}
}

func forceConnectorDirection(config *mailconnector.Config) {
	config.Direction = strings.ToLower(strings.TrimSpace(config.Direction))
	switch config.Direction {
	case mailconnector.DirectionInbound:
		config.TargetType = mailconnector.TypeAlt8Mail
	case mailconnector.DirectionOutbound:
		config.SourceType = mailconnector.TypeAlt8Mail
	}
}

func connectorState(errorsList, warnings []string) string {
	if len(errorsList) > 0 {
		return mailconnector.StateInvalid
	}
	if len(warnings) > 0 {
		return mailconnector.StateWarning
	}
	return mailconnector.StateValid
}

func (s *Server) sealConnectorSecret(secret string) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return "", nil
	}
	if strings.TrimSpace(s.connectorKey) == "" {
		return "", errors.New("connector credential storage is not configured; install the shared connector secret file")
	}
	return connectorcrypto.Seal(s.connectorKey, secret)
}

func (s *Server) adminCreateConnector(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var input mailConnectorInput
	if err := decodeJSON(w, r, &input, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	config := mailconnector.Config{}
	applyConnectorInput(&config, input)
	forceConnectorDirection(&config)
	errorsList, warnings := mailconnector.Prepare(&config)
	if errorsList == nil {
		errorsList = []string{}
	}
	if enumError := connectorEnumError(config); enumError != "" {
		writeError(w, http.StatusBadRequest, "CONNECTOR_INVALID", enumError)
		return
	}
	enabled := false
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	if enabled && len(errorsList) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{
			"code": "CONNECTOR_INVALID", "message": "Fix the connector validation errors before enabling it",
			"details": map[string]any{"validationErrors": errorsList, "validationWarnings": warnings},
		}})
		return
	}
	sealed := ""
	if config.AuthType == mailconnector.AuthBasic {
		var err error
		sealed, err = s.sealConnectorSecret(config.NewSecret)
		if err != nil {
			writeError(w, http.StatusBadRequest, "CONNECTOR_SECRET", err.Error())
			return
		}
	}
	if warnings == nil {
		warnings = []string{}
	}
	warningsJSON, _ := json.Marshal(warnings)
	id := newID("conn")
	err := s.withConnectorLock(r.Context(), func(tx pgx.Tx) error {
		if enabled {
			conflict, err := connectorDomainConflict(r.Context(), tx, sess.ActiveTenantID, config.Direction, "", config.Domains)
			if err != nil {
				return err
			}
			if conflict != "" {
				return fail(http.StatusConflict, "CONNECTOR_DOMAIN_CONFLICT", conflict)
			}
		}
		_, err := tx.Exec(r.Context(), `
			INSERT INTO public.mail_connectors
			  (id, tenant_id, direction, name, use_case, enabled, priority, source_type, target_type,
			   domains, allowed_ips, smart_host, port, tls_mode, auth_type, username, secret_sealed,
			   certificate_pem, validation_state, validation_warnings, last_error, created_by, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::text[],$11::inet[],$12,$13,$14,$15,$16,$17,$18,$19,$20::jsonb,$21,$22,now())
		`, id, sess.ActiveTenantID, config.Direction, config.Name, config.UseCase, enabled,
			config.Priority, config.SourceType, config.TargetType, connectorArray(config.Domains), connectorArray(config.AllowedIPs),
			config.SmartHost, config.Port, config.TLSMode, config.AuthType, config.Username,
			sealed, config.CertificatePEM, connectorState(errorsList, warnings), warningsJSON,
			strings.Join(errorsList, "; "), sess.User.ID)
		return err
	})
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "CONNECTOR_NAME", "A connector with this name already exists")
			return
		}
		var apiErr *apiError
		if !errors.As(err, &apiErr) {
			s.logger.Warn("connector create failed", "err", err)
		}
		writeFromError(w, err)
		return
	}
	record, err := s.loadMailConnector(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, adminUser{}, "admin.mail_connector_created", id,
		"Created "+config.Direction+" connector "+config.Name,
		map[string]any{"direction": config.Direction, "domains": config.Domains, "enabled": enabled})
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok": true, "connector": connectorPayload(record, true),
		"validationErrors": errorsList, "validationWarnings": warnings, "applyPending": enabled,
	})
}

func (s *Server) adminGetConnector(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	record, err := s.loadMailConnector(r.Context(), sess.ActiveTenantID, connectorPathID(r))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Connector not found")
			return
		}
		writeFromError(w, err)
		return
	}
	tests, _ := s.connectorTestRuns(r.Context(), sess.ActiveTenantID, record.ID, 8)
	deliveries, _ := s.connectorRecentDeliveries(r.Context(), sess.ActiveTenantID, record, 10)
	audit, _ := s.connectorAuditEvents(r.Context(), sess.ActiveTenantID, record.ID, 8)
	writeJSON(w, http.StatusOK, map[string]any{
		"connector": connectorPayload(record, true), "tests": tests,
		"recentDeliveries": deliveries, "audit": audit,
	})
}

func (s *Server) adminUpdateConnector(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id := connectorPathID(r)
	current, err := s.loadMailConnector(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Connector not found")
			return
		}
		writeFromError(w, err)
		return
	}
	var input mailConnectorInput
	if err := decodeJSON(w, r, &input, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	config := connectorConfigFromRecord(current)
	applyConnectorInput(&config, input)
	if input.Priority == nil {
		config.Priority = current.Priority
	}
	if input.Direction != nil && strings.TrimSpace(*input.Direction) != "" &&
		!strings.EqualFold(strings.TrimSpace(*input.Direction), current.Direction) {
		writeError(w, http.StatusBadRequest, "CONNECTOR_DIRECTION", "A connector's direction cannot be changed after creation")
		return
	}
	config.Direction = current.Direction
	forceConnectorDirection(&config)

	clearSecret := input.ClearSecret != nil && *input.ClearSecret
	sealed := ""
	if clearSecret || config.AuthType == mailconnector.AuthNone {
		config.HasStoredSecret = false
	} else if config.NewSecret != "" {
		sealed, err = s.sealConnectorSecret(config.NewSecret)
		if err != nil {
			writeError(w, http.StatusBadRequest, "CONNECTOR_SECRET", err.Error())
			return
		}
		config.HasStoredSecret = true
	}
	errorsList, warnings := mailconnector.Prepare(&config)
	if errorsList == nil {
		errorsList = []string{}
	}
	if enumError := connectorEnumError(config); enumError != "" {
		writeError(w, http.StatusBadRequest, "CONNECTOR_INVALID", enumError)
		return
	}
	enabled := current.Enabled
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	if enabled && len(errorsList) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{
			"code": "CONNECTOR_INVALID", "message": "Fix the connector validation errors before enabling it",
			"details": map[string]any{"validationErrors": errorsList, "validationWarnings": warnings},
		}})
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	warningsJSON, _ := json.Marshal(warnings)
	resetTest := connectorRoutingChanged(current, config)
	err = s.withConnectorLock(r.Context(), func(tx pgx.Tx) error {
		if enabled {
			conflict, err := connectorDomainConflict(r.Context(), tx, sess.ActiveTenantID, config.Direction, id, config.Domains)
			if err != nil {
				return err
			}
			if conflict != "" {
				return fail(http.StatusConflict, "CONNECTOR_DOMAIN_CONFLICT", conflict)
			}
		}
		_, err := tx.Exec(r.Context(), `
			UPDATE public.mail_connectors SET
			  name=$3, use_case=$4, enabled=$5, priority=$6, source_type=$7, target_type=$8,
			  domains=$9::text[], allowed_ips=$10::inet[], smart_host=$11, port=$12, tls_mode=$13, auth_type=$14,
			  username=$15, secret_sealed=$16, certificate_pem=$17, validation_state=$18,
			  validation_warnings=$19::jsonb, last_error=$20,
			  last_tested_at=CASE WHEN $21 THEN NULL ELSE last_tested_at END,
			  last_test_status=CASE WHEN $21 THEN '' ELSE last_test_status END,
			  last_test_detail=CASE WHEN $21 THEN '' ELSE last_test_detail END,
			  updated_at=now()
			WHERE id=$1 AND tenant_id=$2
		`, id, sess.ActiveTenantID, config.Name, config.UseCase, enabled, config.Priority,
			config.SourceType, config.TargetType, connectorArray(config.Domains), connectorArray(config.AllowedIPs), config.SmartHost,
			config.Port, config.TLSMode, config.AuthType, config.Username, connectorSecretValue(current, config, sealed, clearSecret),
			config.CertificatePEM, connectorState(errorsList, warnings), warningsJSON,
			strings.Join(errorsList, "; "), resetTest)
		return err
	})
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "CONNECTOR_NAME", "A connector with this name already exists")
			return
		}
		var apiErr *apiError
		if !errors.As(err, &apiErr) {
			s.logger.Warn("connector update failed", "err", err)
		}
		writeFromError(w, err)
		return
	}
	record, err := s.loadMailConnector(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, adminUser{}, "admin.mail_connector_updated", id,
		"Updated "+record.Direction+" connector "+record.Name,
		map[string]any{"direction": record.Direction, "domains": record.Domains, "enabled": enabled})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "connector": connectorPayload(record, true),
		"validationErrors": errorsList, "validationWarnings": warnings, "applyPending": enabled,
	})
}

// connectorSecretValue keeps the existing sealed value unless the caller
// supplied a new secret, cleared it, or switched authentication off.
func connectorSecretValue(current mailConnectorRecord, config mailconnector.Config, sealed string, clear bool) string {
	if clear || config.AuthType == mailconnector.AuthNone {
		return ""
	}
	if sealed != "" {
		return sealed
	}
	return current.sealedSecret
}

func (s *Server) adminDeleteConnector(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id := connectorPathID(r)
	record, err := s.loadMailConnector(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Connector not found")
			return
		}
		writeFromError(w, err)
		return
	}
	tag, err := s.store.DB.Exec(r.Context(), `DELETE FROM public.mail_connectors WHERE id=$1 AND tenant_id=$2`, id, sess.ActiveTenantID)
	if err != nil {
		writeFromError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Connector not found")
		return
	}
	s.recordAdminAudit(r.Context(), sess, adminUser{}, "admin.mail_connector_deleted", id,
		"Deleted "+record.Direction+" connector "+record.Name,
		map[string]any{"direction": record.Direction, "domains": record.Domains, "enabled": record.Enabled})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminValidateConnector(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id := connectorPathID(r)
	record, err := s.loadMailConnector(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Connector not found")
			return
		}
		writeFromError(w, err)
		return
	}
	config := connectorConfigFromRecord(record)
	errorsList, warnings := mailconnector.Prepare(&config)
	if errorsList == nil {
		errorsList = []string{}
	}
	if warnings == nil {
		warnings = []string{}
	}
	warningsJSON, _ := json.Marshal(warnings)
	state := connectorState(errorsList, warnings)
	// Validation is the safety gate for an already-enabled connector. If the
	// saved configuration no longer passes, take it out of routing instead of
	// leaving an enabled row that Control will silently skip.
	enabled := record.Enabled && len(errorsList) == 0
	_, err = s.store.DB.Exec(r.Context(), `
		UPDATE public.mail_connectors
		SET validation_state=$3, validation_warnings=$4::jsonb, last_error=$5, enabled=$6, updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, id, sess.ActiveTenantID, state, warningsJSON, strings.Join(errorsList, "; "), enabled)
	if err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, adminUser{}, "admin.mail_connector_validated", id,
		"Validated connector "+record.Name, map[string]any{"state": state})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": len(errorsList) == 0, "validationState": state,
		"validationErrors": errorsList, "validationWarnings": warnings, "enabled": enabled,
	})
}

func (s *Server) withConnectorLock(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('a8m-connector-routing'))`); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func connectorDomainConflict(ctx context.Context, tx pgx.Tx, tenantID, direction, excludeID string, domains []string) (string, error) {
	query := `
		SELECT id::text, name, domains FROM public.mail_connectors
		WHERE direction=$1 AND id<>$2 AND enabled
	`
	args := []any{direction, excludeID}
	if direction == mailconnector.DirectionInbound {
		query += ` AND tenant_id=$3`
		args = append(args, tenantID)
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		var existing []string
		if rows.Scan(&id, &name, &existing) != nil {
			continue
		}
		for _, left := range existing {
			for _, right := range domains {
				if mailconnector.DomainsOverlap(left, right) {
					if direction == mailconnector.DirectionOutbound {
						return fmt.Sprintf("Domain %s is already routed by another enabled outbound connector", right), nil
					}
					return fmt.Sprintf("Domain %s is already used by the enabled connector %s", right, name), nil
				}
			}
		}
	}
	return "", rows.Err()
}

func connectorRoutingChanged(before mailConnectorRecord, after mailconnector.Config) bool {
	if before.Direction != after.Direction || before.SmartHost != after.SmartHost ||
		before.Port != after.Port || before.TLSMode != after.TLSMode ||
		before.AuthType != after.AuthType || before.Username != after.Username ||
		before.CertificatePEM != after.CertificatePEM || after.NewSecret != "" ||
		len(before.Domains) != len(after.Domains) {
		return true
	}
	for i := range before.Domains {
		if before.Domains[i] != after.Domains[i] {
			return true
		}
	}
	for i := range before.AllowedIPs {
		if i >= len(after.AllowedIPs) || before.AllowedIPs[i] != after.AllowedIPs[i] {
			return true
		}
	}
	return len(before.AllowedIPs) != len(after.AllowedIPs)
}

func (s *Server) connectorTestRuns(ctx context.Context, tenantID, connectorID string, limit int) ([]map[string]any, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT id, test_address, status, smtp_response, detail, created_at
		FROM public.mail_connector_tests
		WHERE connector_id=$1 AND tenant_id=$2
		ORDER BY created_at DESC LIMIT $3
	`, connectorID, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []map[string]any{}
	for rows.Next() {
		var id, address, status, response, detail string
		var created time.Time
		if rows.Scan(&id, &address, &status, &response, &detail, &created) == nil {
			runs = append(runs, map[string]any{
				"id": id, "testAddress": address, "status": status,
				"smtpResponse": response, "detail": detail, "createdAt": created,
			})
		}
	}
	return runs, rows.Err()
}

func (s *Server) connectorRecentDeliveries(ctx context.Context, tenantID string, record mailConnectorRecord, limit int) ([]map[string]any, error) {
	if len(record.Domains) == 0 {
		return []map[string]any{}, nil
	}
	direction := "outbound"
	column := "lower(e.recipient::text)"
	if record.Direction == mailconnector.DirectionInbound {
		direction = "inbound"
		column = "lower(e.sender::text)"
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT e.event_at, e.sender::text, e.recipient::text, e.status, e.queue_id,
		       COALESCE(e.detail,'')
		FROM control.mail_events e
		WHERE e.tenant_id=$1 AND e.direction=$2
		  AND (e.connector_id=$3 OR EXISTS (
		        SELECT 1 FROM unnest($4::text[]) AS d(domain)
		        WHERE `+column+` = domain OR `+column+` LIKE '%.' || domain))
		ORDER BY e.event_at DESC LIMIT $5
	`, tenantID, direction, record.ID, record.Domains, limit)
	if err != nil {
		return []map[string]any{}, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var at time.Time
		var sender, recipient, status, queueID, detail string
		if rows.Scan(&at, &sender, &recipient, &status, &queueID, &detail) == nil {
			items = append(items, map[string]any{
				"at": at, "sender": sender, "recipient": recipient, "status": status,
				"queueId": queueID, "detail": detail,
			})
		}
	}
	return items, nil
}

func normalizeConnectorRecipient(value string) (string, error) {
	parsed, err := mail.ParseAddress(strings.TrimSpace(value))
	if err != nil || !strings.Contains(parsed.Address, "@") {
		return "", errors.New("Enter a valid recipient email address")
	}
	return strings.ToLower(parsed.Address), nil
}

func connectorEnumError(config mailconnector.Config) string {
	switch config.Direction {
	case mailconnector.DirectionInbound, mailconnector.DirectionOutbound:
	default:
		return "Choose inbound or outbound direction"
	}
	switch config.Direction {
	case mailconnector.DirectionInbound:
		switch config.SourceType {
		case mailconnector.TypeOffice365, mailconnector.TypePartner, mailconnector.TypeOnPrem, mailconnector.TypeAlt8Mail, mailconnector.TypeSmartHost:
		default:
			return "Choose a supported source organization type"
		}
		if config.TargetType != mailconnector.TypeAlt8Mail {
			return "An inbound connector must deliver to Alt8Mail"
		}
	case mailconnector.DirectionOutbound:
		if config.SourceType != mailconnector.TypeAlt8Mail {
			return "An outbound connector must originate from Alt8Mail"
		}
		switch config.TargetType {
		case mailconnector.TypeOffice365, mailconnector.TypePartner, mailconnector.TypeOnPrem, mailconnector.TypeSmartHost:
		default:
			return "Choose a supported target organization type"
		}
	}
	switch config.TLSMode {
	case mailconnector.TLSModeOpportunistic, mailconnector.TLSModeRequired, mailconnector.TLSModeRequiredWithCert:
	default:
		return "Choose a supported TLS policy"
	}
	switch config.AuthType {
	case mailconnector.AuthNone, mailconnector.AuthBasic:
	default:
		return "Choose a supported authentication type"
	}
	if config.Port < 1 || config.Port > 65535 {
		return "Port must be between 1 and 65535"
	}
	if config.Priority < 0 || config.Priority > 100000 {
		return "Priority must be between 0 and 100000"
	}
	return ""
}

func connectorPathID(r *http.Request) string {
	return strings.TrimSpace(r.PathValue("id"))
}

func connectorArray(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func (s *Server) connectorAuditEvents(ctx context.Context, tenantID, connectorID string, limit int) ([]map[string]any, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT action, actor_email::text, detail, created_at
		FROM public.admin_audit_log
		WHERE tenant_id=$1 AND target=$2 AND action LIKE 'admin.mail_connector_%'
		ORDER BY created_at DESC LIMIT $3
	`, tenantID, connectorID, limit)
	if err != nil {
		return []map[string]any{}, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var action, actor, detail string
		var created time.Time
		if rows.Scan(&action, &actor, &detail, &created) == nil {
			items = append(items, map[string]any{
				"action": action, "actor": actor, "detail": detail, "createdAt": created,
			})
		}
	}
	return items, rows.Err()
}
