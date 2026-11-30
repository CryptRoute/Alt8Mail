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

func TestAdminResourcesIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_RESOURCES_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_RESOURCES_TEST_DSN to run the resource admin integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA := fmt.Sprintf("00000000-0000-4941-8000-%012d", time.Now().UnixNano()%1000000000000)
	tenantB := fmt.Sprintf("00000000-0000-4942-8000-%012d", (time.Now().UnixNano()+1)%1000000000000)
	userA := fmt.Sprintf("00000000-0000-4943-8000-%012d", (time.Now().UnixNano()+2)%1000000000000)
	approverA := fmt.Sprintf("00000000-0000-4944-8000-%012d", (time.Now().UnixNano()+3)%1000000000000)
	userB := fmt.Sprintf("00000000-0000-4945-8000-%012d", (time.Now().UnixNano()+4)%1000000000000)
	domainA := "resources-a-" + suffix + ".example.test"
	domainB := "resources-b-" + suffix + ".example.test"
	emailA := "owner@" + domainA
	approverEmail := "approver@" + domainA
	otherResource := "other-" + suffix + "@" + domainB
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
		mustExec(`INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`, tenant, "resources-"+suffix+"-"+fmt.Sprint(index), "Resources "+fmt.Sprint(index))
	}
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Resource Owner','owner')`, userA, tenantA, emailA)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Resource Approver','member')`, approverA, tenantA, approverEmail)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Other Owner','owner')`, userB, tenantB, "owner@"+domainB)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantA, domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantB, domainB)
	mustExec(`INSERT INTO public.calendar_resources (id, tenant_id, name, email, kind, active, managed_by_tenant, created_by)
		VALUES ($1,$2,'Other room',$3,'room',true,true,$4)`, "resource-other-"+suffix, tenantB, otherResource, userB)

	server := &Server{store: &store.Store{DB: pool}, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), cfg: config.Config{}}
	session := &adminSessionRecord{
		ActiveTenantID: tenantA,
		User:           adminUser{ID: userA, TenantID: tenantA, Email: emailA, Role: "owner"},
		Permissions:    map[string]bool{"resources.read": true, "resources.manage": true},
	}
	call := func(handler http.HandlerFunc, method, path string, body any, values map[string]string) *httptest.ResponseRecorder {
		var payload []byte
		if body != nil {
			payload, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		for key, value := range values {
			req.SetPathValue(key, value)
		}
		req = req.WithContext(context.WithValue(req.Context(), adminSessionContextKey{}, session))
		recorder := httptest.NewRecorder()
		handler(recorder, req)
		return recorder
	}
	create := call(server.adminCreateResource, http.MethodPost, "/resources", map[string]any{
		"name": "Boardroom", "email": "boardroom@" + domainA, "kind": "room",
		"location": "HQ", "capacity": 12, "requiresApproval": true, "approverEmail": approverEmail,
		"bookingPolicy": map[string]any{"bookingWindowDays": 30, "maxDurationMinutes": 120, "allowRecurring": true},
	}, nil)
	if create.Code != http.StatusCreated {
		t.Fatalf("create resource = %d %s", create.Code, create.Body.String())
	}
	var created struct {
		Resource map[string]any `json:"resource"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created.Resource["id"].(string)
	if id == "" || created.Resource["status"] != "active" {
		t.Fatalf("created resource = %#v", created.Resource)
	}
	list := call(server.adminListResources, http.MethodGet, "/resources?q=Boardroom", nil, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), id) || strings.Contains(list.Body.String(), "resource-other-"+suffix) {
		t.Fatalf("tenant-scoped resource list = %d %s", list.Code, list.Body.String())
	}
	update := call(server.adminUpdateResource, http.MethodPatch, "/resources/"+id, map[string]any{
		"name": "Boardroom A", "capacity": 8, "requiresApproval": false,
	}, map[string]string{"id": id})
	if update.Code != http.StatusOK || !strings.Contains(update.Body.String(), "Boardroom A") || strings.Contains(update.Body.String(), `"requiresApproval":true`) {
		t.Fatalf("update resource = %d %s", update.Code, update.Body.String())
	}
	archive := call(server.adminBulkResources, http.MethodPost, "/resources/bulk", map[string]any{"action": "archive", "ids": []string{id}}, nil)
	if archive.Code != http.StatusOK || !strings.Contains(archive.Body.String(), `"affected":1`) {
		t.Fatalf("bulk archive resource = %d %s", archive.Code, archive.Body.String())
	}
	archived := call(server.adminListResources, http.MethodGet, "/resources?status=archived", nil, nil)
	if archived.Code != http.StatusOK || !strings.Contains(archived.Body.String(), id) {
		t.Fatalf("archived list = %d %s", archived.Code, archived.Body.String())
	}
	restore := call(server.adminBulkResources, http.MethodPost, "/resources/bulk", map[string]any{"action": "restore", "ids": []string{id}}, nil)
	if restore.Code != http.StatusOK {
		t.Fatalf("bulk restore resource = %d %s", restore.Code, restore.Body.String())
	}
	session.ActiveTenantID = tenantB
	crossTenant := call(server.adminGetResource, http.MethodGet, "/resources/"+id, nil, map[string]string{"id": id})
	if crossTenant.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant resource read = %d %s", crossTenant.Code, crossTenant.Body.String())
	}
	session.ActiveTenantID = tenantA
	deleteResp := call(server.adminDeleteResource, http.MethodDelete, "/resources/"+id, nil, map[string]string{"id": id})
	if deleteResp.Code != http.StatusOK {
		t.Fatalf("archive resource = %d %s", deleteResp.Code, deleteResp.Body.String())
	}
}
