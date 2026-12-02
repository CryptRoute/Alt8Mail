package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailflow"
	"github.com/jackc/pgx/v5"
)

const ruleSelectColumns = `
	id, tenant_id::text, name, description, rule_type, enabled, priority, stop_processing,
	conditions, exceptions, actions, validation_state, unsupported_reason, active_from,
	active_to, size_bytes, last_executed_at, last_execution_status,
	COALESCE(created_by::text, ''), COALESCE(updated_by::text, ''), created_at, updated_at`

func (s *Server) registerAdminRuleRoutes(mux *http.ServeMux) {
	s.paidAdminRoute(mux, "GET /mail-flow/rules", "mailflow.read", FeatureTransportRules, s.adminListMailFlowRules)
	s.paidAdminRoute(mux, "POST /mail-flow/rules", "mailflow.manage", FeatureTransportRules, s.adminCreateMailFlowRule)
	s.paidAdminRoute(mux, "POST /mail-flow/rules/validate", "mailflow.manage", FeatureTransportRules, s.adminValidateMailFlowRule)
	s.paidAdminRoute(mux, "GET /mail-flow/rules/{id}", "mailflow.read", FeatureTransportRules, s.adminGetMailFlowRule)
	s.paidAdminRoute(mux, "PATCH /mail-flow/rules/{id}", "mailflow.manage", FeatureTransportRules, s.adminUpdateMailFlowRule)
	s.paidAdminRoute(mux, "DELETE /mail-flow/rules/{id}", "mailflow.manage", FeatureTransportRules, s.adminDeleteMailFlowRule)
	s.paidAdminRoute(mux, "POST /mail-flow/rules/{id}/duplicate", "mailflow.manage", FeatureTransportRules, s.adminDuplicateMailFlowRule)
	s.paidAdminRoute(mux, "POST /mail-flow/rules/{id}/move", "mailflow.manage", FeatureTransportRules, s.adminMoveMailFlowRule)
	s.paidAdminRoute(mux, "POST /mail-flow/rules/{id}/dry-run", "mailflow.manage", FeatureTransportRules, s.adminDryRunMailFlowRule)
	s.paidAdminRoute(mux, "GET /mail-flow/rules/{id}/runs", "mailflow.read", FeatureTransportRules, s.adminMailFlowRuleRuns)
}

type adminRuleScanner interface {
	Scan(dest ...any) error
}

func scanAdminRule(scanner adminRuleScanner) (mailflow.Rule, error) {
	var rule mailflow.Rule
	var conditionsJSON, exceptionsJSON, actionsJSON []byte
	var activeFrom, activeTo, lastExecuted *time.Time
	err := scanner.Scan(&rule.ID, &rule.TenantID, &rule.Name, &rule.Description, &rule.RuleType,
		&rule.Enabled, &rule.Priority, &rule.StopProcessing, &conditionsJSON, &exceptionsJSON,
		&actionsJSON, &rule.ValidationState, &rule.UnsupportedReason, &activeFrom, &activeTo,
		&rule.SizeBytes, &lastExecuted, &rule.LastExecutionStatus, &rule.CreatedBy,
		&rule.UpdatedBy, &rule.CreatedAt, &rule.UpdatedAt)
	if err != nil {
		return rule, err
	}
	if err := json.Unmarshal(conditionsJSON, &rule.Conditions); err != nil {
		return rule, err
	}
	if err := json.Unmarshal(exceptionsJSON, &rule.Exceptions); err != nil {
		return rule, err
	}
	if err := json.Unmarshal(actionsJSON, &rule.Actions); err != nil {
		return rule, err
	}
	rule.ActiveFrom = activeFrom
	rule.ActiveTo = activeTo
	rule.LastExecutedAt = lastExecuted
	return rule, nil
}

func (s *Server) loadMailFlowRule(ctx context.Context, tenantID, id string) (mailflow.Rule, error) {
	return scanAdminRule(s.store.DB.QueryRow(ctx, `
		SELECT `+ruleSelectColumns+`
		FROM public.mail_flow_rules
		WHERE id=$1 AND tenant_id=$2
	`, strings.TrimSpace(id), tenantID))
}

func (s *Server) adminListMailFlowRules(w http.ResponseWriter, r *http.Request) {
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
	where := []string{"tenant_id = $1"}
	args := []any{sess.ActiveTenantID}
	position := 2
	if search := strings.TrimSpace(query.Get("q")); search != "" {
		where = append(where, fmt.Sprintf("(name ILIKE $%d OR description ILIKE $%d)", position, position))
		args = append(args, "%"+search+"%")
		position++
	}
	switch strings.ToLower(strings.TrimSpace(query.Get("status"))) {
	case "", "all":
	case "enabled":
		where = append(where, "enabled = true")
	case "disabled":
		where = append(where, "enabled = false")
	case "unsupported":
		where = append(where, "validation_state = 'unsupported'")
	case "warning":
		where = append(where, "validation_state = 'warning'")
	default:
		writeError(w, http.StatusBadRequest, "RULE_STATUS", "Unknown rule status filter")
		return
	}
	condition := strings.Join(where, " AND ")
	var total int64
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM public.mail_flow_rules WHERE `+condition, args...).Scan(&total)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT `+ruleSelectColumns+`
		FROM public.mail_flow_rules
		WHERE `+condition+`
		ORDER BY priority ASC, created_at ASC, id ASC
		LIMIT $`+strconv.Itoa(position)+` OFFSET $`+strconv.Itoa(position+1),
		append(args, limit, (page-1)*limit)...)
	if err != nil {
		writeFromError(w, err)
		return
	}
	defer rows.Close()
	rules := []map[string]any{}
	for rows.Next() {
		rule, err := scanAdminRule(rows)
		if err == nil {
			rules = append(rules, mailFlowRulePayload(rule))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules, "total": total, "page": page, "limit": limit})
}

type mailFlowRuleInput struct {
	Name           *string               `json:"name"`
	Description    *string               `json:"description"`
	Enabled        *bool                 `json:"enabled"`
	Priority       *int                  `json:"priority"`
	StopProcessing *bool                 `json:"stopProcessing"`
	Conditions     *[]mailflow.Condition `json:"conditions"`
	Exceptions     *[]mailflow.Condition `json:"exceptions"`
	Actions        *[]mailflow.Action    `json:"actions"`
	ActiveFrom     *string               `json:"activeFrom"`
	ActiveTo       *string               `json:"activeTo"`
}

func applyMailFlowRuleInput(rule *mailflow.Rule, input mailFlowRuleInput) error {
	if input.Name != nil {
		rule.Name = *input.Name
	}
	if input.Description != nil {
		rule.Description = *input.Description
	}
	if input.Enabled != nil {
		rule.Enabled = *input.Enabled
	}
	if input.Priority != nil {
		rule.Priority = *input.Priority
	}
	if input.StopProcessing != nil {
		rule.StopProcessing = *input.StopProcessing
	}
	if input.Conditions != nil {
		rule.Conditions = append([]mailflow.Condition(nil), (*input.Conditions)...)
	}
	if input.Exceptions != nil {
		rule.Exceptions = append([]mailflow.Condition(nil), (*input.Exceptions)...)
	}
	if input.Actions != nil {
		rule.Actions = append([]mailflow.Action(nil), (*input.Actions)...)
	}
	if input.ActiveFrom != nil {
		value, err := parseRuleTime(*input.ActiveFrom, false)
		if err != nil {
			return err
		}
		rule.ActiveFrom = value
	}
	if input.ActiveTo != nil {
		value, err := parseRuleTime(*input.ActiveTo, true)
		if err != nil {
			return err
		}
		rule.ActiveTo = value
	}
	return nil
}

func parseRuleTime(value string, endOfDay bool) (*time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := parseTraceTime(value, endOfDay)
	if err != nil {
		return nil, errors.New("The activation date is not a valid date or time")
	}
	return parsed, nil
}

func (s *Server) adminCreateMailFlowRule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var input mailFlowRuleInput
	if err := decodeJSON(w, r, &input, 256*1024); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_INPUT", err.Error())
		return
	}
	rule := mailflow.Rule{RuleType: "transport", Enabled: true}
	if input.Name == nil || strings.TrimSpace(*input.Name) == "" {
		writeError(w, http.StatusBadRequest, "RULE_NAME", "A rule name is required")
		return
	}
	if err := applyMailFlowRuleInput(&rule, input); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_INPUT", err.Error())
		return
	}
	mailflow.Normalize(&rule)
	validation := mailflow.Validate(rule)
	if validation.State == "invalid" {
		writeRuleValidationError(w, validation)
		return
	}
	if rule.Priority == 0 {
		rule.Priority = s.nextMailFlowRulePriority(r.Context(), sess.ActiveTenantID)
	}
	if s.mailFlowRuleNameExists(r.Context(), sess.ActiveTenantID, rule.Name, "") {
		writeError(w, http.StatusConflict, "RULE_NAME", "A rule with that name already exists")
		return
	}
	rule.ID = newID("rule")
	rule.TenantID = sess.ActiveTenantID
	rule.ValidationState = validation.State
	rule.UnsupportedReason = validation.Reason
	rule.SizeBytes = mailflow.RuleSize(rule)
	if err := s.insertMailFlowRule(r.Context(), rule, sess.User.ID); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.mailflow_rule_create", rule.ID,
		"Created transport rule "+rule.Name, map[string]any{"priority": rule.Priority, "validation": rule.ValidationState})
	s.writeMailFlowRule(w, r, sess.ActiveTenantID, rule.ID, http.StatusCreated)
}

func (s *Server) adminUpdateMailFlowRule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rule, err := s.loadMailFlowRule(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "RULE_NOT_FOUND", "That transport rule was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	var input mailFlowRuleInput
	if err := decodeJSON(w, r, &input, 256*1024); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_INPUT", err.Error())
		return
	}
	if err := applyMailFlowRuleInput(&rule, input); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_INPUT", err.Error())
		return
	}
	mailflow.Normalize(&rule)
	validation := mailflow.Validate(rule)
	if validation.State == "invalid" {
		writeRuleValidationError(w, validation)
		return
	}
	if s.mailFlowRuleNameExists(r.Context(), sess.ActiveTenantID, rule.Name, rule.ID) {
		writeError(w, http.StatusConflict, "RULE_NAME", "A rule with that name already exists")
		return
	}
	rule.ValidationState = validation.State
	rule.UnsupportedReason = validation.Reason
	rule.SizeBytes = mailflow.RuleSize(rule)
	rule.UpdatedBy = sess.User.ID
	if err := s.updateMailFlowRule(r.Context(), rule); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.mailflow_rule_update", rule.ID,
		"Updated transport rule "+rule.Name, map[string]any{"priority": rule.Priority, "validation": rule.ValidationState})
	s.writeMailFlowRule(w, r, sess.ActiveTenantID, rule.ID, http.StatusOK)
}

func (s *Server) adminGetMailFlowRule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	s.writeMailFlowRule(w, r, sess.ActiveTenantID, r.PathValue("id"), http.StatusOK)
}

func (s *Server) writeMailFlowRule(w http.ResponseWriter, r *http.Request, tenantID, id string, status int) {
	rule, err := s.loadMailFlowRule(r.Context(), tenantID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "RULE_NOT_FOUND", "That transport rule was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	stats, recent := s.mailFlowRuleStats(r.Context(), tenantID, id)
	writeJSON(w, status, map[string]any{"rule": mailFlowRulePayload(rule), "stats": stats, "recentRuns": recent})
}

func (s *Server) adminDeleteMailFlowRule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rule, err := s.loadMailFlowRule(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "RULE_NOT_FOUND", "That transport rule was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	if _, err := s.store.DB.Exec(r.Context(), `
		DELETE FROM public.mail_flow_rules WHERE id=$1 AND tenant_id=$2
	`, rule.ID, sess.ActiveTenantID); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.mailflow_rule_delete", rule.ID,
		"Deleted transport rule "+rule.Name, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminDuplicateMailFlowRule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rule, err := s.loadMailFlowRule(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "RULE_NOT_FOUND", "That transport rule was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	rule.ID = newID("rule")
	rule.Name = s.uniqueMailFlowRuleName(r.Context(), sess.ActiveTenantID, rule.Name+" copy")
	rule.Enabled = false
	rule.Priority = s.nextMailFlowRulePriority(r.Context(), sess.ActiveTenantID)
	rule.LastExecutedAt = nil
	rule.LastExecutionStatus = ""
	rule.CreatedBy = sess.User.ID
	rule.UpdatedBy = sess.User.ID
	rule.CreatedAt = time.Time{}
	rule.UpdatedAt = time.Time{}
	rule.SizeBytes = mailflow.RuleSize(rule)
	if err := s.insertMailFlowRule(r.Context(), rule, sess.User.ID); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.mailflow_rule_duplicate", rule.ID,
		"Duplicated transport rule "+rule.Name, map[string]any{"sourceRuleId": r.PathValue("id")})
	s.writeMailFlowRule(w, r, sess.ActiveTenantID, rule.ID, http.StatusCreated)
}

func (s *Server) adminMoveMailFlowRule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Direction string `json:"direction"`
	}
	if err := decodeJSON(w, r, &body, 8*1024); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_INPUT", err.Error())
		return
	}
	direction := strings.ToLower(strings.TrimSpace(body.Direction))
	if direction != "up" && direction != "down" {
		writeError(w, http.StatusBadRequest, "RULE_MOVE", "Choose up or down")
		return
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id FROM public.mail_flow_rules
		WHERE tenant_id=$1
		ORDER BY priority ASC, created_at ASC, id ASC
	`, sess.ActiveTenantID)
	if err != nil {
		writeFromError(w, err)
		return
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	target := r.PathValue("id")
	index := -1
	for i, id := range ids {
		if id == target {
			index = i
			break
		}
	}
	if index < 0 {
		writeError(w, http.StatusNotFound, "RULE_NOT_FOUND", "That transport rule was not found")
		return
	}
	swap := index - 1
	if direction == "down" {
		swap = index + 1
	}
	if swap < 0 || swap >= len(ids) {
		writeError(w, http.StatusBadRequest, "RULE_ORDER", "That rule is already at the edge of the order")
		return
	}
	ids[index], ids[swap] = ids[swap], ids[index]
	tx, err := s.store.DB.Begin(r.Context())
	if err != nil {
		writeFromError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	for i, id := range ids {
		if _, err := tx.Exec(r.Context(), `
			UPDATE public.mail_flow_rules SET priority=$2, updated_at=now() WHERE id=$1 AND tenant_id=$3
		`, id, (i+1)*10, sess.ActiveTenantID); err != nil {
			writeFromError(w, err)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeFromError(w, err)
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.mailflow_rule_move", target,
		"Moved transport rule "+direction, map[string]any{"direction": direction})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminValidateMailFlowRule(w http.ResponseWriter, r *http.Request) {
	var input mailFlowRuleInput
	if err := decodeJSON(w, r, &input, 256*1024); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_INPUT", err.Error())
		return
	}
	rule := mailflow.Rule{RuleType: "transport", Enabled: true}
	if err := applyMailFlowRuleInput(&rule, input); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_INPUT", err.Error())
		return
	}
	mailflow.Normalize(&rule)
	validation := mailflow.Validate(rule)
	writeJSON(w, http.StatusOK, map[string]any{"validation": validation, "rule": rule})
}

type ruleDryRunInput struct {
	From        string         `json:"from"`
	Recipients  []string       `json:"recipients"`
	Subject     string         `json:"subject"`
	Body        string         `json:"body"`
	Headers     map[string]any `json:"headers"`
	SizeBytes   int64          `json:"sizeBytes"`
	Attachments []string       `json:"attachments"`
	Direction   string         `json:"direction"`
}

func (s *Server) adminDryRunMailFlowRule(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rule, err := s.loadMailFlowRule(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "RULE_NOT_FOUND", "That transport rule was not found")
		return
	}
	if err != nil {
		writeFromError(w, err)
		return
	}
	if rule.ValidationState == mailflow.StateUnsupported {
		writeError(w, http.StatusUnprocessableEntity, "RULE_UNSUPPORTED", rule.UnsupportedReason)
		return
	}
	var input ruleDryRunInput
	if err := decodeJSON(w, r, &input, 2<<20); err != nil {
		writeError(w, http.StatusBadRequest, "RULE_DRY_RUN", err.Error())
		return
	}
	if len(input.Body) > 2<<20 {
		writeError(w, http.StatusBadRequest, "RULE_DRY_RUN", "The dry-run message is too large")
		return
	}
	preview := rule
	preview.Enabled = true
	preview.ValidationState = mailflow.StateValid
	preview.UnsupportedReason = ""
	sample := map[string]any{"mode": "recent_events"}
	result := map[string]any{}
	matched := 0
	if hasRuleDryRunSample(input) {
		sample = map[string]any{"mode": "sample", "from": input.From, "recipients": input.Recipients, "subject": input.Subject, "sizeBytes": input.SizeBytes, "attachments": input.Attachments}
		headers := mailflowHeaders(input.Headers)
		if len(headers.Values("Subject")) == 0 && input.Subject != "" {
			headers.Set("Subject", input.Subject)
		}
		message := mailflow.Message{
			TenantID: sess.ActiveTenantID, From: input.From, Recipients: cleanRuleRecipients(input.Recipients),
			Headers: headers, Body: []byte(input.Body), SizeBytes: input.SizeBytes,
			Direction: input.Direction, Attachments: append([]string(nil), input.Attachments...),
			GroupMember: func(group, address string) bool {
				return s.mailFlowGroupMember(r.Context(), sess.ActiveTenantID, group, address)
			},
		}
		if message.SizeBytes <= 0 {
			message.SizeBytes = int64(len(input.Body))
		}
		if message.Direction == "" {
			message.Direction = s.mailFlowDirection(r.Context(), sess.ActiveTenantID, input.From, message.Recipients)
		}
		if message.Attachments == nil {
			message.Attachments = mailflow.AttachmentNames(headers, message.Body)
		}
		matches := mailflow.EvaluateRules([]mailflow.Rule{preview}, message, time.Now().UTC())
		matched = len(matches)
		if matched > 0 {
			result["match"] = matches[0]
		} else {
			result["match"] = nil
		}
	} else {
		rows, err := s.store.DB.Query(r.Context(), `
			SELECT event_at, sender::text, recipient::text, subject, size_bytes, direction, status
			FROM control.mail_events
			WHERE tenant_id=$1 AND event_at > now()-interval '7 days'
			ORDER BY event_at DESC
			LIMIT 50
		`, sess.ActiveTenantID)
		if err != nil {
			writeFromError(w, err)
			return
		}
		recent := []map[string]any{}
		scanned := 0
		for rows.Next() {
			var eventAt time.Time
			var sender, recipient, subject, direction, status string
			var sizeBytes int64
			if rows.Scan(&eventAt, &sender, &recipient, &subject, &sizeBytes, &direction, &status) != nil {
				continue
			}
			scanned++
			headers := textproto.MIMEHeader{}
			if subject != "" {
				headers.Set("Subject", subject)
			}
			message := mailflow.Message{
				TenantID: sess.ActiveTenantID, From: sender, Recipients: []string{recipient},
				Headers: headers, SizeBytes: sizeBytes, Direction: direction,
				GroupMember: func(group, address string) bool {
					return s.mailFlowGroupMember(r.Context(), sess.ActiveTenantID, group, address)
				},
			}
			matches := mailflow.EvaluateRules([]mailflow.Rule{preview}, message, time.Now().UTC())
			if len(matches) == 0 {
				continue
			}
			matched++
			recent = append(recent, map[string]any{
				"eventAt": eventAt.UTC().Format(time.RFC3339), "sender": sender, "recipient": recipient,
				"subject": subject, "sizeBytes": sizeBytes, "direction": direction, "status": status,
				"action": matches[0].ActionSummary(), "result": matches[0].Result,
			})
		}
		rows.Close()
		result["mode"] = "recent_events"
		result["scanned"] = scanned
		result["matches"] = recent
	}
	sampleJSON, _ := json.Marshal(sample)
	resultJSON, _ := json.Marshal(result)
	dryRunID := newID("ruleDry")
	_, _ = s.store.DB.Exec(r.Context(), `
		INSERT INTO public.mail_flow_rule_dry_runs
			(id, tenant_id, rule_id, actor_id, sample, matched, result)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, dryRunID, sess.ActiveTenantID, rule.ID, sess.User.ID, sampleJSON, matched, resultJSON)
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.mailflow_rule_dry_run", rule.ID,
		"Dry-ran transport rule "+rule.Name, map[string]any{"matched": matched, "dryRunId": dryRunID})
	writeJSON(w, http.StatusOK, map[string]any{
		"dryRunId": dryRunID, "matched": matched, "result": result, "validation": mailflow.Validate(preview),
	})
}

func hasRuleDryRunSample(input ruleDryRunInput) bool {
	return input.From != "" || len(input.Recipients) > 0 || input.Subject != "" || input.Body != "" ||
		len(input.Headers) > 0 || input.SizeBytes > 0 || len(input.Attachments) > 0
}

func cleanRuleRecipients(values []string) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			continue
		}
		seen[strings.ToLower(value)] = true
		result = append(result, value)
	}
	return result
}

func mailflowHeaders(values map[string]any) textproto.MIMEHeader {
	headers := textproto.MIMEHeader{}
	for name, raw := range values {
		if !validRuleHeaderName(name) {
			continue
		}
		switch typed := raw.(type) {
		case string:
			headers.Add(name, typed)
		case []any:
			for _, value := range typed {
				if text, ok := value.(string); ok {
					headers.Add(name, text)
				}
			}
		case []string:
			for _, value := range typed {
				headers.Add(name, value)
			}
		}
	}
	return headers
}

func validRuleHeaderName(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 100 {
		return false
	}
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' {
			continue
		}
		return false
	}
	return true
}

func (s *Server) mailFlowDirection(ctx context.Context, tenantID, from string, recipients []string) string {
	senderLocal := false
	recipientLocal := false
	rows, err := s.store.DB.Query(ctx, `
		SELECT lower(domain::text) FROM public.mail_domains
		WHERE tenant_id=$1 AND status IN ('verified', 'manual')
	`, tenantID)
	if err == nil {
		domains := map[string]bool{}
		for rows.Next() {
			var domain string
			if rows.Scan(&domain) == nil {
				domains[domain] = true
			}
		}
		rows.Close()
		senderLocal = domains[ruleEmailDomain(from)]
		for _, recipient := range recipients {
			if domains[ruleEmailDomain(recipient)] {
				recipientLocal = true
			}
		}
	}
	if senderLocal && recipientLocal {
		return "internal"
	}
	if senderLocal {
		return "outbound"
	}
	return "inbound"
}

func (s *Server) mailFlowGroupMember(ctx context.Context, tenantID, group, address string) bool {
	group = strings.TrimSpace(group)
	address = strings.ToLower(strings.TrimSpace(address))
	if group == "" || address == "" {
		return false
	}
	var allowed bool
	err := s.store.DB.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM public.groups g
			JOIN public.group_members gm ON gm.group_id=g.id
			JOIN public.users u ON u.id=gm.user_id
			WHERE g.tenant_id=$1 AND g.status='active'
			  AND (lower(g.email::text)=lower($2) OR g.id::text=$2)
			  AND lower(u.email::text)=lower($3)
		)
	`, tenantID, group, address).Scan(&allowed)
	return err == nil && allowed
}

func (s *Server) adminMailFlowRuleRuns(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	if _, err := s.loadMailFlowRule(r.Context(), sess.ActiveTenantID, r.PathValue("id")); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "RULE_NOT_FOUND", "That transport rule was not found")
		return
	} else if err != nil {
		writeFromError(w, err)
		return
	}
	page := parseIntDefault(r.URL.Query().Get("page"), 1)
	limit := parseIntDefault(r.URL.Query().Get("limit"), 25)
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 25
	}
	var total int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FROM public.mail_flow_rule_runs WHERE tenant_id=$1 AND rule_id=$2
	`, sess.ActiveTenantID, r.PathValue("id")).Scan(&total)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, message_id, queue_id, action, result, duration_ms, created_at
		FROM public.mail_flow_rule_runs
		WHERE tenant_id=$1 AND rule_id=$2
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, sess.ActiveTenantID, r.PathValue("id"), limit, (page-1)*limit)
	if err != nil {
		writeFromError(w, err)
		return
	}
	defer rows.Close()
	runs := []map[string]any{}
	for rows.Next() {
		var id, messageID, queueID, action, result string
		var duration int
		var created time.Time
		if rows.Scan(&id, &messageID, &queueID, &action, &result, &duration, &created) == nil {
			runs = append(runs, map[string]any{
				"id": id, "messageId": messageID, "queueId": queueID, "action": action,
				"result": result, "durationMs": duration, "createdAt": created.UTC().Format(time.RFC3339),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs, "total": total, "page": page, "limit": limit})
}

func (s *Server) mailFlowRuleStats(ctx context.Context, tenantID, ruleID string) (map[string]any, []map[string]any) {
	stats := map[string]any{"runs": 0, "modified": 0, "rejected": 0, "lastRunAt": nil}
	var runs, modified, rejected int64
	var lastRun *time.Time
	_ = s.store.DB.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE result='modified'),
		       count(*) FILTER (WHERE result IN ('rejected','discarded','quarantined')),
		       max(created_at)
		FROM public.mail_flow_rule_runs
		WHERE tenant_id=$1 AND rule_id=$2 AND created_at > now()-interval '30 days'
	`, tenantID, ruleID).Scan(&runs, &modified, &rejected, &lastRun)
	stats["runs"] = runs
	stats["modified"] = modified
	stats["rejected"] = rejected
	if lastRun != nil {
		stats["lastRunAt"] = lastRun.UTC().Format(time.RFC3339)
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT message_id, queue_id, action, result, duration_ms, created_at
		FROM public.mail_flow_rule_runs
		WHERE tenant_id=$1 AND rule_id=$2
		ORDER BY created_at DESC LIMIT 10
	`, tenantID, ruleID)
	recent := []map[string]any{}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var messageID, queueID, action, result string
			var duration int
			var created time.Time
			if rows.Scan(&messageID, &queueID, &action, &result, &duration, &created) == nil {
				recent = append(recent, map[string]any{
					"messageId": messageID, "queueId": queueID, "action": action, "result": result,
					"durationMs": duration, "createdAt": created.UTC().Format(time.RFC3339),
				})
			}
		}
	}
	return stats, recent
}

func (s *Server) nextMailFlowRulePriority(ctx context.Context, tenantID string) int {
	var priority int
	_ = s.store.DB.QueryRow(ctx, `
		SELECT COALESCE(max(priority), 0) + 10 FROM public.mail_flow_rules WHERE tenant_id=$1
	`, tenantID).Scan(&priority)
	if priority < 10 {
		priority = 10
	}
	return priority
}

func (s *Server) mailFlowRuleNameExists(ctx context.Context, tenantID, name, exceptID string) bool {
	var exists bool
	_ = s.store.DB.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM public.mail_flow_rules
			WHERE tenant_id=$1 AND lower(name)=lower($2) AND ($3 = '' OR id <> $3)
		)
	`, tenantID, strings.TrimSpace(name), exceptID).Scan(&exists)
	return exists
}

func (s *Server) uniqueMailFlowRuleName(ctx context.Context, tenantID, base string) string {
	name := strings.TrimSpace(base)
	if name == "" {
		name = "Rule copy"
	}
	if len(name) > 110 {
		name = strings.TrimSpace(name[:110])
	}
	for index := 1; index < 100; index++ {
		candidate := name
		if index > 1 {
			candidate = fmt.Sprintf("%s %d", name, index)
		}
		if len(candidate) > 120 {
			candidate = strings.TrimSpace(candidate[:120])
		}
		if !s.mailFlowRuleNameExists(ctx, tenantID, candidate, "") {
			return candidate
		}
	}
	return name + " " + newID("copy")
}

func (s *Server) insertMailFlowRule(ctx context.Context, rule mailflow.Rule, actorID string) error {
	conditions, _ := json.Marshal(rule.Conditions)
	exceptions, _ := json.Marshal(rule.Exceptions)
	actions, _ := json.Marshal(rule.Actions)
	_, err := s.store.DB.Exec(ctx, `
		INSERT INTO public.mail_flow_rules
			(id, tenant_id, name, description, rule_type, enabled, priority, stop_processing,
			 conditions, exceptions, actions, validation_state, unsupported_reason, active_from,
			 active_to, size_bytes, created_by, updated_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$17)
	`, rule.ID, rule.TenantID, rule.Name, rule.Description, "transport", rule.Enabled,
		rule.Priority, rule.StopProcessing, conditions, exceptions, actions, rule.ValidationState,
		rule.UnsupportedReason, rule.ActiveFrom, rule.ActiveTo, rule.SizeBytes, actorID)
	return err
}

func (s *Server) updateMailFlowRule(ctx context.Context, rule mailflow.Rule) error {
	conditions, _ := json.Marshal(rule.Conditions)
	exceptions, _ := json.Marshal(rule.Exceptions)
	actions, _ := json.Marshal(rule.Actions)
	_, err := s.store.DB.Exec(ctx, `
		UPDATE public.mail_flow_rules
		SET name=$3, description=$4, enabled=$5, priority=$6, stop_processing=$7,
		    conditions=$8, exceptions=$9, actions=$10, validation_state=$11,
		    unsupported_reason=$12, active_from=$13, active_to=$14, size_bytes=$15,
		    updated_by=$16, updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, rule.ID, rule.TenantID, rule.Name, rule.Description, rule.Enabled, rule.Priority,
		rule.StopProcessing, conditions, exceptions, actions, rule.ValidationState,
		rule.UnsupportedReason, rule.ActiveFrom, rule.ActiveTo, rule.SizeBytes, rule.UpdatedBy)
	return err
}

func writeRuleValidationError(w http.ResponseWriter, validation mailflow.Validation) {
	message := validation.Reason
	if message == "" && len(validation.Errors) > 0 {
		message = strings.Join(validation.Errors, "; ")
	}
	if message == "" {
		message = "The transport rule is invalid"
	}
	payload := map[string]any{"error": map[string]any{"code": "RULE_INVALID", "message": message}, "validation": validation}
	writeJSON(w, http.StatusBadRequest, payload)
}

func mailFlowRulePayload(rule mailflow.Rule) map[string]any {
	return map[string]any{
		"id": rule.ID, "tenantId": rule.TenantID, "name": rule.Name, "description": rule.Description,
		"ruleType": rule.RuleType, "enabled": rule.Enabled, "priority": rule.Priority,
		"stopProcessing": rule.StopProcessing, "conditions": rule.Conditions,
		"exceptions": rule.Exceptions, "actions": rule.Actions,
		"validationState": rule.ValidationState, "unsupportedReason": rule.UnsupportedReason,
		"activeFrom": ruleTimePayload(rule.ActiveFrom), "activeTo": ruleTimePayload(rule.ActiveTo),
		"sizeBytes": rule.SizeBytes, "lastExecutedAt": ruleTimePayload(rule.LastExecutedAt),
		"lastExecutionStatus": rule.LastExecutionStatus, "createdBy": rule.CreatedBy,
		"updatedBy": rule.UpdatedBy, "createdAt": rule.CreatedAt.UTC().Format(time.RFC3339),
		"updatedAt": rule.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func ruleTimePayload(value *time.Time) any {
	if value == nil || value.IsZero() {
		return nil
	}
	return value.UTC().Format(time.RFC3339)
}

func ruleEmailDomain(address string) string {
	address = strings.ToLower(strings.TrimSpace(address))
	index := strings.LastIndex(address, "@")
	if index < 0 || index == len(address)-1 {
		return ""
	}
	return address[index+1:]
}
