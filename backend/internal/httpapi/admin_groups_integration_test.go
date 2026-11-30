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

func TestAdminGroupsIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_GROUPS_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_GROUPS_TEST_DSN to run the group admin integration test")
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
	userA1 := fmt.Sprintf("00000000-0000-4923-8000-%012d", (time.Now().UnixNano()+2)%1000000000000)
	userA2 := fmt.Sprintf("00000000-0000-4924-8000-%012d", (time.Now().UnixNano()+3)%1000000000000)
	userB := fmt.Sprintf("00000000-0000-4925-8000-%012d", (time.Now().UnixNano()+4)%1000000000000)
	domainA := "groups-a-" + suffix + ".example.test"
	domainB := "groups-b-" + suffix + ".example.test"
	emailA1 := "alice@" + domainA
	emailA2 := "bob@" + domainA
	emailB := "dave@" + domainB
	parentA := fmt.Sprintf("00000000-0000-4926-8000-%012d", (time.Now().UnixNano()+5)%1000000000000)
	childA := fmt.Sprintf("00000000-0000-4927-8000-%012d", (time.Now().UnixNano()+6)%1000000000000)
	groupB := fmt.Sprintf("00000000-0000-4928-8000-%012d", (time.Now().UnixNano()+7)%1000000000000)
	dynamicA := fmt.Sprintf("00000000-0000-4929-8000-%012d", (time.Now().UnixNano()+8)%1000000000000)
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM public.tenants WHERE id = ANY($1::uuid[])`, []string{tenantA, tenantB})
	}()
	for index, tenant := range []string{tenantA, tenantB} {
		mustExec(`INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`, tenant, "groups-"+suffix+"-"+fmt.Sprint(index), "Groups "+fmt.Sprint(index))
	}
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role, status, department) VALUES ($1,$2,$3,'Alice','member','active','Engineering')`, userA1, tenantA, emailA1)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role, status, department) VALUES ($1,$2,$3,'Bob','member','active','Sales')`, userA2, tenantA, emailA2)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role, status, department) VALUES ($1,$2,$3,'Dave','member','active','Engineering')`, userB, tenantB, emailB)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantA, domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantB, domainB)
	mustExec(`INSERT INTO public.groups (id, tenant_id, name, email, group_type, status) VALUES ($1,$2,'Parent','parent@'||$3,'distribution','active')`, parentA, tenantA, domainA)
	mustExec(`INSERT INTO public.groups (id, tenant_id, name, email, group_type, status) VALUES ($1,$2,'Child','child@'||$3,'distribution','active')`, childA, tenantA, domainA)
	mustExec(`INSERT INTO public.groups (id, tenant_id, name, email, group_type, status) VALUES ($1,$2,'Other tenant','other@'||$3,'distribution','active')`, groupB, tenantB, domainB)
	mustExec(`INSERT INTO public.group_members (group_id, user_id, member_role) VALUES ($1,$2,'owner')`, parentA, userA2)
	mustExec(`INSERT INTO public.group_members (group_id, user_id, member_role) VALUES ($1,$2,'member')`, childA, userA1)
	mustExec(`INSERT INTO public.group_nested_members (parent_group_id, child_group_id, tenant_id) VALUES ($1,$2,$3)`, parentA, childA, tenantA)
	mustExec(`INSERT INTO public.groups (id, tenant_id, name, email, group_type, status, dynamic_filter)
		VALUES ($1,$2,'Engineering','engineering@'||$3,'dynamic','active','{"match":"all","conditions":[{"field":"department","operator":"contains","value":"Eng"}]}'::jsonb)`,
		dynamicA, tenantA, domainA)

	server := &Server{store: &store.Store{DB: pool}, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), cfg: config.Config{}}
	session := &adminSessionRecord{
		ActiveTenantID: tenantA,
		User:           adminUser{ID: userA1, TenantID: tenantA, Email: emailA1, Role: "owner"},
		Permissions:    map[string]bool{"groups.read": true, "groups.manage": true},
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

	list := call(server.adminListGroups, http.MethodGet, "/groups", nil, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), parentA) || strings.Contains(list.Body.String(), groupB) {
		t.Fatalf("tenant-scoped group list = %d %s", list.Code, list.Body.String())
	}
	detail := call(server.adminGetGroup, http.MethodGet, "/groups/"+parentA, nil, map[string]string{"id": parentA})
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), emailA2) || !strings.Contains(detail.Body.String(), childA) {
		t.Fatalf("group detail with nested membership = %d %s", detail.Code, detail.Body.String())
	}
	// The delivery view must expand the nested child plus the direct parent members.
	var targets string
	if err := pool.QueryRow(ctx, `SELECT target FROM public.postfix_alias_targets WHERE address=lower($1)`, "parent@"+domainA).Scan(&targets); err != nil {
		t.Fatal(err)
	}
	expanded := map[string]bool{}
	for _, value := range strings.Split(targets, ",") {
		expanded[strings.TrimSpace(value)] = true
	}
	if !expanded[emailA1] || !expanded[emailA2] || expanded[emailB] {
		t.Fatalf("postfix nested expansion = %q", targets)
	}
	cycle := call(server.adminAddGroupNested, http.MethodPost, "/groups/"+childA+"/nested", map[string]any{"groupId": parentA}, map[string]string{"id": childA})
	if cycle.Code != http.StatusBadRequest || !strings.Contains(cycle.Body.String(), "GROUP_CYCLE") {
		t.Fatalf("cycle was not rejected: %d %s", cycle.Code, cycle.Body.String())
	}
	crossTenant := call(server.adminAddGroupNested, http.MethodPost, "/groups/"+parentA+"/nested", map[string]any{"groupId": groupB}, map[string]string{"id": parentA})
	if crossTenant.Code != http.StatusBadRequest || !strings.Contains(crossTenant.Body.String(), "Choose a group in this organization") {
		t.Fatalf("cross-tenant nested add = %d %s", crossTenant.Code, crossTenant.Body.String())
	}
	dynamic := call(server.adminGetGroup, http.MethodGet, "/groups/"+dynamicA, nil, map[string]string{"id": dynamicA})
	if dynamic.Code != http.StatusOK || !strings.Contains(dynamic.Body.String(), `"dynamicCount":1`) || !strings.Contains(dynamic.Body.String(), emailA1) || strings.Contains(dynamic.Body.String(), emailB) {
		t.Fatalf("dynamic group preview = %d %s", dynamic.Code, dynamic.Body.String())
	}
	// The evaluator is the same function used at delivery time; a tenant-B user
	// must never be selected even when the attribute matches.
	var dynamicMatches int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.users u WHERE u.tenant_id=$1 AND public.group_dynamic_matches(u,'{"match":"all","conditions":[{"field":"department","operator":"contains","value":"Eng"}]}'::jsonb)`, tenantB).Scan(&dynamicMatches); err != nil {
		t.Fatal(err)
	}
	if dynamicMatches != 1 {
		t.Fatalf("dynamic evaluator tenant count = %d", dynamicMatches)
	}
	session.ActiveTenantID = tenantB
	crossRead := call(server.adminGetGroup, http.MethodGet, "/groups/"+parentA, nil, map[string]string{"id": parentA})
	if crossRead.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant group read = %d %s", crossRead.Code, crossRead.Body.String())
	}
}
