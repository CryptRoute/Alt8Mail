package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxGroupDynamicConditions = 20

type groupDynamicCondition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

type groupDynamicFilter struct {
	Match      string                  `json:"match"`
	Conditions []groupDynamicCondition `json:"conditions"`
}

type groupDynamicFieldSpec struct {
	kind string
	ops  map[string]bool
}

var groupDynamicFields = map[string]groupDynamicFieldSpec{
	"department":   {kind: "text", ops: map[string]bool{"equals": true, "notEquals": true, "contains": true, "startsWith": true}},
	"title":        {kind: "text", ops: map[string]bool{"equals": true, "notEquals": true, "contains": true, "startsWith": true}},
	"employeeId":   {kind: "text", ops: map[string]bool{"equals": true, "notEquals": true, "contains": true, "startsWith": true}},
	"managerEmail": {kind: "text", ops: map[string]bool{"equals": true, "notEquals": true, "contains": true, "startsWith": true}},
	"emailDomain":  {kind: "domain", ops: map[string]bool{"equals": true, "notEquals": true, "contains": true, "startsWith": true}},
	"role":         {kind: "role", ops: map[string]bool{"equals": true, "notEquals": true}},
	"orgUnitId":    {kind: "orgunit", ops: map[string]bool{"equals": true, "notEquals": true}},
	"createdAt":    {kind: "date", ops: map[string]bool{"before": true, "after": true, "onOrBefore": true, "onOrAfter": true}},
}

// normalizeGroupDynamicFilter validates the allowlisted filter AST and returns
// its canonical JSON. No SQL, field names or operators are passed through
// unchecked to the database evaluator.
func normalizeGroupDynamicFilter(raw json.RawMessage, requireCondition bool) (groupDynamicFilter, []byte, error) {
	filter := groupDynamicFilter{Match: "all", Conditions: []groupDynamicCondition{}}
	if len(bytes.TrimSpace(raw)) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&filter); err != nil {
			return filter, nil, fmt.Errorf("dynamic filter is invalid")
		}
	}
	filter.Match = strings.ToLower(strings.TrimSpace(filter.Match))
	if filter.Match == "" {
		filter.Match = "all"
	}
	if filter.Match != "all" && filter.Match != "any" {
		return filter, nil, fmt.Errorf("dynamic filter match must be all or any")
	}
	if len(filter.Conditions) > maxGroupDynamicConditions {
		return filter, nil, fmt.Errorf("a dynamic group can have at most %d conditions", maxGroupDynamicConditions)
	}
	normalized := make([]groupDynamicCondition, 0, len(filter.Conditions))
	for _, condition := range filter.Conditions {
		field := strings.TrimSpace(condition.Field)
		operator := strings.TrimSpace(condition.Operator)
		spec, ok := groupDynamicFields[field]
		if !ok {
			return filter, nil, fmt.Errorf("dynamic filter field %q is not supported", field)
		}
		if !spec.ops[operator] {
			return filter, nil, fmt.Errorf("operator %q is not supported for %s", operator, field)
		}
		value, err := normalizeGroupDynamicValue(field, spec.kind, condition.Value)
		if err != nil {
			return filter, nil, err
		}
		normalized = append(normalized, groupDynamicCondition{Field: field, Operator: operator, Value: value})
	}
	filter.Conditions = normalized
	if requireCondition && len(normalized) == 0 {
		return filter, nil, fmt.Errorf("add at least one membership condition")
	}
	encoded, err := json.Marshal(filter)
	if err != nil {
		return filter, nil, fmt.Errorf("dynamic filter is invalid")
	}
	return filter, encoded, nil
}

func normalizeGroupDynamicValue(field, kind, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("choose a value for %s", field)
	}
	switch kind {
	case "text":
		if len(value) > 200 {
			return "", fmt.Errorf("the value for %s is too long", field)
		}
		return value, nil
	case "domain":
		value = strings.ToLower(strings.TrimPrefix(value, "@"))
		if !validMailDomain(value) {
			return "", fmt.Errorf("enter a valid email domain")
		}
		return value, nil
	case "role":
		value = strings.ToLower(value)
		switch value {
		case "owner", "admin", "member", "readonly":
			return value, nil
		}
		return "", fmt.Errorf("choose owner, admin, member or readonly")
	case "orgunit":
		parsed, err := uuid.Parse(value)
		if err != nil {
			return "", fmt.Errorf("choose an organization unit")
		}
		return parsed.String(), nil
	case "date":
		for _, layout := range []string{"2006-01-02", time.RFC3339} {
			if parsed, err := time.Parse(layout, value); err == nil {
				return parsed.UTC().Format(time.RFC3339), nil
			}
		}
		return "", fmt.Errorf("choose a valid date")
	}
	return "", fmt.Errorf("dynamic filter field %q is not supported", field)
}

// groupDynamicPreview uses the same SQL evaluator as Postfix delivery, so a
// preview and send-time expansion cannot disagree.
func (s *Server) groupDynamicPreview(ctx context.Context, tenantID string, filter groupDynamicFilter, limit int) (int, []map[string]any, error) {
	if limit < 1 || limit > 25 {
		limit = 10
	}
	encoded, err := json.Marshal(filter)
	if err != nil {
		return 0, nil, err
	}
	const where = `
		u.tenant_id = $1 AND u.status = 'active' AND u.deleted_at IS NULL
		AND t.status = 'active'
		AND public.group_dynamic_matches(u, $2::jsonb)`
	var count int
	if err := s.store.DB.QueryRow(ctx, `
		SELECT count(*)
		FROM public.users u
		JOIN public.tenants t ON t.id = u.tenant_id
		WHERE `+where, tenantID, string(encoded)).Scan(&count); err != nil {
		return 0, nil, err
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT u.id::text, u.email::text, u.name, u.department, u.title
		FROM public.users u
		JOIN public.tenants t ON t.id = u.tenant_id
		WHERE `+where+`
		ORDER BY u.name, u.email
		LIMIT $3`, tenantID, string(encoded), limit)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	users := []map[string]any{}
	for rows.Next() {
		var id, email, name, department, title string
		if rows.Scan(&id, &email, &name, &department, &title) == nil {
			users = append(users, map[string]any{
				"id": id, "email": email, "name": name, "department": department, "title": title,
			})
		}
	}
	return count, users, rows.Err()
}

func (s *Server) adminPreviewDynamicGroup(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Filter json.RawMessage `json:"filter"`
	}
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	filter, _, err := normalizeGroupDynamicFilter(body.Filter, true)
	if err != nil {
		writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", err.Error())
		return
	}
	count, users, err := s.groupDynamicPreview(r.Context(), sess.ActiveTenantID, filter, 10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DYNAMIC_PREVIEW", "Could not preview dynamic membership")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": count, "users": users})
}

func (s *Server) adminPreviewSavedDynamicGroup(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var groupType string
	var raw []byte
	err := s.store.DB.QueryRow(r.Context(), `
		SELECT group_type, dynamic_filter
		FROM groups
		WHERE id = $1 AND tenant_id = $2
	`, r.PathValue("id"), sess.ActiveTenantID).Scan(&groupType, &raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
		} else {
			writeError(w, http.StatusInternalServerError, "DYNAMIC_PREVIEW", "Could not load the group")
		}
		return
	}
	if groupType != "dynamic" {
		writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", "This group is not a dynamic distribution group")
		return
	}
	filter, _, err := normalizeGroupDynamicFilter(raw, true)
	if err != nil {
		writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", err.Error())
		return
	}
	count, users, err := s.groupDynamicPreview(r.Context(), sess.ActiveTenantID, filter, 10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DYNAMIC_PREVIEW", "Could not preview dynamic membership")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": count, "users": users})
}
