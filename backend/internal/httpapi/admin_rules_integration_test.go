package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
	"github.com/CryptRoute/Alt8Mail/backend/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminTransportRulesIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_RULES_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_RULES_TEST_DSN to run the transport rule admin integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA := fmt.Sprintf("00000000-0000-4911-8000-%012d", time.Now().UnixNano()%1000000000000)
	tenantB := fmt.Sprintf("00000000-0000-4912-8000-%012d", (time.Now().UnixNano()+1)%1000000000000)
	userA := fmt.Sprintf("00000000-0000-4913-8000-%012d", (time.Now().UnixNano()+2)%1000000000000)
	userB := fmt.Sprintf("00000000-0000-4914-8000-%012d", (time.Now().UnixNano()+3)%1000000000000)
	domainA := "rules-a-" + suffix + ".example.test"
	domainB := "rules-b-" + suffix + ".example.test"
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM public.admin_audit_log WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB})
		_, _ = pool.Exec(ctx, `DELETE FROM control.mail_events WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB})
		_, _ = pool.Exec(ctx, `DELETE FROM public.tenants WHERE id = ANY($1::uuid[])`, []string{tenantA, tenantB})
	}()
	for index, tenant := range []string{tenantA, tenantB} {
		mustExec(`INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`, tenant, "rules-"+suffix+"-"+fmt.Sprint(index), "Rules "+fmt.Sprint(index))
	}
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Rules A','owner')`, userA, tenantA, "owner@"+domainA)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Rules B','owner')`, userB, tenantB, "owner@"+domainB)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantA, domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantB, domainB)
	server := &Server{store: &store.Store{DB: pool}, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), cfg: config.Config{}}
	session := &adminSessionRecord{
		ActiveTenantID: tenantA,
		User:           adminUser{ID: userA, TenantID: tenantA, Email: "owner@" + domainA, Role: "owner"},
		Permissions:    map[string]bool{"mailflow.read": true, "mailflow.manage": true},
	}
	call := func(handler http.HandlerFunc, method, path string, body any, pathValues map[string]string) *httptest.ResponseRecorder {
		var payload []byte
		if body != nil {
			payload, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		for key, value := range pathValues {
			req.SetPathValue(key, value)
		}
		req = req.WithContext(context.WithValue(req.Context(), adminSessionContextKey{}, session))
		recorder := httptest.NewRecorder()
		handler(recorder, req)
		return recorder
	}
	ruleBody := map[string]any{
		"name": "Block external", "description": "Test", "enabled": true, "priority": 10,
		"conditions": []map[string]any{{"field": "sender", "operator": "domain_is", "value": "external.test"}},
		"actions":    []map[string]any{{"type": "block", "value": "External blocked"}},
	}
	created := call(server.adminCreateMailFlowRule, http.MethodPost, "/mail-flow/rules", ruleBody, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var createdPayload struct {
		Rule mailflowRuleResponse `json:"rule"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
		t.Fatal(err)
	}
	ruleID := createdPayload.Rule.ID
	if ruleID == "" || createdPayload.Rule.ValidationState != "valid" {
		t.Fatalf("created rule = %#v", createdPayload.Rule)
	}
	list := call(server.adminListMailFlowRules, http.MethodGet, "/mail-flow/rules?q=Block", nil, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), ruleID) {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}
	get := call(server.adminGetMailFlowRule, http.MethodGet, "/mail-flow/rules/"+ruleID, nil, map[string]string{"id": ruleID})
	if get.Code != http.StatusOK {
		t.Fatalf("get = %d %s", get.Code, get.Body.String())
	}
	updated := call(server.adminUpdateMailFlowRule, http.MethodPatch, "/mail-flow/rules/"+ruleID, map[string]any{
		"enabled": false, "actions": []map[string]any{{"type": "add_header", "header": "X-Rules-Test", "value": "yes"}},
	}, map[string]string{"id": ruleID})
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), "X-Rules-Test") {
		t.Fatalf("update = %d %s", updated.Code, updated.Body.String())
	}
	second := call(server.adminCreateMailFlowRule, http.MethodPost, "/mail-flow/rules", map[string]any{
		"name": "Second rule", "enabled": true, "priority": 50,
		"conditions": []map[string]any{{"field": "all", "operator": "always"}},
		"actions":    []map[string]any{{"type": "add_header", "header": "X-Second", "value": "yes"}},
	}, nil)
	if second.Code != http.StatusCreated {
		t.Fatalf("second create = %d %s", second.Code, second.Body.String())
	}
	moved := call(server.adminMoveMailFlowRule, http.MethodPost, "/mail-flow/rules/"+ruleID+"/move", map[string]any{"direction": "down"}, map[string]string{"id": ruleID})
	if moved.Code != http.StatusOK {
		t.Fatalf("move = %d %s", moved.Code, moved.Body.String())
	}
	duplicated := call(server.adminDuplicateMailFlowRule, http.MethodPost, "/mail-flow/rules/"+ruleID+"/duplicate", map[string]any{}, map[string]string{"id": ruleID})
	if duplicated.Code != http.StatusCreated || !strings.Contains(duplicated.Body.String(), `"enabled":false`) {
		t.Fatalf("duplicate = %d %s", duplicated.Code, duplicated.Body.String())
	}
	validated := call(server.adminValidateMailFlowRule, http.MethodPost, "/mail-flow/rules/validate", map[string]any{
		"name": "Bad", "conditions": []map[string]any{{"field": "sender", "operator": "domain_is", "value": "external.test"}},
		"actions": []map[string]any{{"type": "forward_for_approval"}},
	}, nil)
	if validated.Code != http.StatusOK || !strings.Contains(validated.Body.String(), "unsupported") {
		t.Fatalf("validate = %d %s", validated.Code, validated.Body.String())
	}
	unsupported := call(server.adminCreateMailFlowRule, http.MethodPost, "/mail-flow/rules", map[string]any{
		"name": "Unsupported draft", "enabled": true,
		"conditions": []map[string]any{{"field": "all", "operator": "always"}},
		"actions":    []map[string]any{{"type": "forward_for_approval"}},
	}, nil)
	if unsupported.Code != http.StatusCreated || !strings.Contains(unsupported.Body.String(), "unsupported") {
		t.Fatalf("unsupported create = %d %s", unsupported.Code, unsupported.Body.String())
	}
	invalid := call(server.adminCreateMailFlowRule, http.MethodPost, "/mail-flow/rules", map[string]any{
		"name": "", "conditions": []map[string]any{{"field": "all", "operator": "always"}}, "actions": []map[string]any{{"type": "block"}},
	}, nil)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid create = %d %s", invalid.Code, invalid.Body.String())
	}
	dry := call(server.adminDryRunMailFlowRule, http.MethodPost, "/mail-flow/rules/"+ruleID+"/dry-run", map[string]any{
		"from": "sender@external.test", "recipients": []string{"user@" + domainA}, "subject": "Hello", "body": "Body",
	}, map[string]string{"id": ruleID})
	if dry.Code != http.StatusOK || !strings.Contains(dry.Body.String(), `"matched":1`) {
		t.Fatalf("dry run = %d %s", dry.Code, dry.Body.String())
	}
	mustExec(`INSERT INTO control.mail_events
		(tenant_id, event_at, source, queue_id, message_id, sender, recipient, domain, direction, status, subject)
		VALUES ($1, now(), 'test', $2, $3, 'sender@external.test', $4, $5, 'inbound', 'sent', 'Recent invoice')`,
		tenantA, "RULEQ"+suffix, "<rule@example.test>", "user@"+domainA, domainA)
	recent := call(server.adminDryRunMailFlowRule, http.MethodPost, "/mail-flow/rules/"+ruleID+"/dry-run", map[string]any{}, map[string]string{"id": ruleID})
	if recent.Code != http.StatusOK || !strings.Contains(recent.Body.String(), "recent_events") {
		t.Fatalf("recent dry run = %d %s", recent.Code, recent.Body.String())
	}
	runID := "rule-run-" + suffix
	mustExec(`INSERT INTO public.mail_flow_rule_runs
		(id, tenant_id, rule_id, message_id, queue_id, action, result, duration_ms)
		VALUES ($1,$2,$3,'<run@example.test>','QUEUE1','add_header','modified',3)`, runID, tenantA, ruleID)
	runs := call(server.adminMailFlowRuleRuns, http.MethodGet, "/mail-flow/rules/"+ruleID+"/runs", nil, map[string]string{"id": ruleID})
	if runs.Code != http.StatusOK || !strings.Contains(runs.Body.String(), runID) {
		t.Fatalf("runs = %d %s", runs.Code, runs.Body.String())
	}
	session.ActiveTenantID = tenantB
	crossTenant := call(server.adminGetMailFlowRule, http.MethodGet, "/mail-flow/rules/"+ruleID, nil, map[string]string{"id": ruleID})
	if crossTenant.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant get = %d", crossTenant.Code)
	}
	session.ActiveTenantID = tenantA
	deleted := call(server.adminDeleteMailFlowRule, http.MethodDelete, "/mail-flow/rules/"+ruleID, nil, map[string]string{"id": ruleID})
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", deleted.Code, deleted.Body.String())
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM public.admin_audit_log WHERE tenant_id=$1 AND action LIKE 'admin.mailflow_rule_%'`, tenantA).Scan(&audits)
	if audits < 5 {
		t.Fatalf("expected rule audit events, got %d", audits)
	}
}

type mailflowRuleResponse struct {
	ID              string `json:"id"`
	ValidationState string `json:"validationState"`
	Enabled         bool   `json:"enabled"`
}
