package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
	"github.com/CryptRoute/Alt8Mail/backend/internal/connectorcrypto"
	"github.com/CryptRoute/Alt8Mail/backend/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminConnectorsIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_CONNECTORS_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_CONNECTORS_TEST_DSN to run the connector admin integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA := fmt.Sprintf("00000000-0000-4921-8000-%012d", time.Now().UnixNano()%1000000000000)
	tenantB := fmt.Sprintf("00000000-0000-4922-8000-%012d", (time.Now().UnixNano()+1)%1000000000000)
	userA := fmt.Sprintf("00000000-0000-4923-8000-%012d", (time.Now().UnixNano()+2)%1000000000000)
	userB := fmt.Sprintf("00000000-0000-4924-8000-%012d", (time.Now().UnixNano()+3)%1000000000000)
	domainA := "connectors-a-" + suffix + ".example.test"
	domainB := "connectors-b-" + suffix + ".example.test"
	partnerDomain := "partner-" + suffix + ".example.test"
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM public.admin_audit_log WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB})
		_, _ = pool.Exec(ctx, `DELETE FROM public.tenants WHERE id = ANY($1::uuid[])`, []string{tenantA, tenantB})
	}()
	for index, tenant := range []string{tenantA, tenantB} {
		mustExec(`INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`, tenant, "connector-"+suffix+"-"+fmt.Sprint(index), "Connector "+fmt.Sprint(index))
	}
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Connector A','owner')`, userA, tenantA, "owner@"+domainA)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Connector B','owner')`, userB, tenantB, "owner@"+domainB)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantA, domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantB, domainB)

	key := strings.Repeat("c", 32)
	server := &Server{
		store: &store.Store{DB: pool}, logger: slog.New(slog.NewTextHandler(os.Stderr, nil)),
		cfg: config.Config{}, connectorKey: key,
	}
	sessionA := &adminSessionRecord{
		ActiveTenantID: tenantA,
		User:           adminUser{ID: userA, TenantID: tenantA, Email: "owner@" + domainA, Role: "owner"},
		Permissions:    map[string]bool{"mailflow.read": true, "mailflow.manage": true},
	}
	sessionB := &adminSessionRecord{
		ActiveTenantID: tenantB,
		User:           adminUser{ID: userB, TenantID: tenantB, Email: "owner@" + domainB, Role: "owner"},
		Permissions:    map[string]bool{"mailflow.read": true, "mailflow.manage": true},
	}
	call := func(session *adminSessionRecord, handler http.HandlerFunc, method, path string, body any, pathValues map[string]string) *httptest.ResponseRecorder {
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

	created := call(sessionA, server.adminCreateConnector, http.MethodPost, "/mail-flow/connectors", map[string]any{
		"direction": "outbound", "name": "Contoso smart host", "useCase": "Partner routing",
		"enabled": true, "targetType": "partner", "domains": []string{partnerDomain},
		"smartHost": "smtp.partner.example", "port": 587, "tlsMode": "required",
		"authType": "basic", "username": "alt8mail", "secret": "plaintext-secret",
	}, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	if strings.Contains(created.Body.String(), "plaintext-secret") {
		t.Fatal("create response leaked the plaintext secret")
	}
	var createdPayload struct {
		Connector map[string]any `json:"connector"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
		t.Fatal(err)
	}
	connectorID, _ := createdPayload.Connector["id"].(string)
	if connectorID == "" || createdPayload.Connector["hasSecret"] != true {
		t.Fatalf("created connector = %#v", createdPayload.Connector)
	}
	var sealed string
	if err := pool.QueryRow(ctx, `SELECT secret_sealed FROM public.mail_connectors WHERE id=$1 AND tenant_id=$2`, connectorID, tenantA).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if sealed == "" || strings.Contains(sealed, "plaintext-secret") {
		t.Fatalf("stored secret is not sealed: %q", sealed)
	}
	if plain, err := connectorcrypto.Open(key, sealed); err != nil || plain != "plaintext-secret" {
		t.Fatalf("sealed secret did not round-trip: %q %v", plain, err)
	}

	getA := call(sessionA, server.adminGetConnector, http.MethodGet, "/mail-flow/connectors/"+connectorID, nil, map[string]string{"id": connectorID})
	if getA.Code != http.StatusOK || !strings.Contains(getA.Body.String(), "Contoso smart host") {
		t.Fatalf("get = %d %s", getA.Code, getA.Body.String())
	}
	getB := call(sessionB, server.adminGetConnector, http.MethodGet, "/mail-flow/connectors/"+connectorID, nil, map[string]string{"id": connectorID})
	if getB.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant get = %d %s", getB.Code, getB.Body.String())
	}

	// Outbound routing is global, so an enabled connector in another tenant may
	// not claim the same recipient domain.
	conflict := call(sessionB, server.adminCreateConnector, http.MethodPost, "/mail-flow/connectors", map[string]any{
		"direction": "outbound", "name": "Conflict", "enabled": true,
		"targetType": "partner", "domains": []string{partnerDomain},
		"smartHost": "smtp.other.example", "port": 587, "tlsMode": "required", "authType": "none",
	}, nil)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("domain conflict = %d %s", conflict.Code, conflict.Body.String())
	}

	updated := call(sessionA, server.adminUpdateConnector, http.MethodPatch, "/mail-flow/connectors/"+connectorID, map[string]any{
		"enabled": false, "smartHost": "smtp2.partner.example",
	}, map[string]string{"id": connectorID})
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"enabled":false`) {
		t.Fatalf("update = %d %s", updated.Code, updated.Body.String())
	}
	var enabled bool
	var host string
	if err := pool.QueryRow(ctx, `SELECT enabled, smart_host FROM public.mail_connectors WHERE id=$1`, connectorID).Scan(&enabled, &host); err != nil {
		t.Fatal(err)
	}
	if enabled || host != "smtp2.partner.example" {
		t.Fatalf("stored connector enabled=%v host=%q", enabled, host)
	}

	validated := call(sessionA, server.adminValidateConnector, http.MethodPost, "/mail-flow/connectors/"+connectorID+"/validate", nil, map[string]string{"id": connectorID})
	if validated.Code != http.StatusOK || !strings.Contains(validated.Body.String(), `"ok":true`) {
		t.Fatalf("validate = %d %s", validated.Code, validated.Body.String())
	}

	inbound := call(sessionA, server.adminCreateConnector, http.MethodPost, "/mail-flow/connectors", map[string]any{
		"direction": "inbound", "name": "Partner inbound", "enabled": true,
		"sourceType": "partner", "domains": []string{partnerDomain},
		"allowedIps": []string{"203.0.113.0/24"}, "tlsMode": "required",
	}, nil)
	if inbound.Code != http.StatusCreated {
		t.Fatalf("inbound create = %d %s", inbound.Code, inbound.Body.String())
	}
	list := call(sessionA, server.adminListConnectors, http.MethodGet, "/mail-flow/connectors?direction=inbound", nil, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), "Partner inbound") || strings.Contains(list.Body.String(), "Contoso smart host") {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}

	deleted := call(sessionA, server.adminDeleteConnector, http.MethodDelete, "/mail-flow/connectors/"+connectorID, nil, map[string]string{"id": connectorID})
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", deleted.Code, deleted.Body.String())
	}
	var exists bool
	_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.mail_connectors WHERE id=$1)`, connectorID).Scan(&exists)
	if exists {
		t.Fatal("connector was not deleted")
	}
	var auditActions int
	if err := pool.QueryRow(ctx, `
		SELECT count(DISTINCT action) FROM public.admin_audit_log
		WHERE tenant_id=$1 AND target=$2 AND action LIKE 'admin.mail_connector_%'
	`, tenantA, connectorID).Scan(&auditActions); err != nil || auditActions < 4 {
		t.Fatalf("connector audit actions = %d err=%v", auditActions, err)
	}
}
