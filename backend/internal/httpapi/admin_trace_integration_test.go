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
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
	"github.com/CryptRoute/Alt8Mail/backend/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminTraceIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_TRACE_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_TRACE_TEST_DSN to run the message trace integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA := fmt.Sprintf("00000000-0000-4931-8000-%012d", time.Now().UnixNano()%1000000000000)
	tenantB := fmt.Sprintf("00000000-0000-4932-8000-%012d", (time.Now().UnixNano()+1)%1000000000000)
	userA := fmt.Sprintf("00000000-0000-4933-8000-%012d", (time.Now().UnixNano()+2)%1000000000000)
	domainA := "trace-a-" + suffix + ".example.test"
	domainB := "trace-b-" + suffix + ".example.test"
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM control.mail_events WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB})
		_, _ = pool.Exec(ctx, `DELETE FROM public.admin_audit_log WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB})
		_, _ = pool.Exec(ctx, `DELETE FROM public.tenants WHERE id = ANY($1::uuid[])`, []string{tenantA, tenantB})
	}()
	for index, tenant := range []string{tenantA, tenantB} {
		mustExec(`INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`, tenant, "trace-"+suffix+"-"+fmt.Sprint(index), "Trace "+fmt.Sprint(index))
	}
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Trace Admin','owner')`, userA, tenantA, "admin@"+domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantA, domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantB, domainB)
	insertEvent := func(tenant, queue, message, sender, recipient, domain, direction, status, subject string, at time.Time) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO control.mail_events
			(tenant_id,event_at,source,queue_id,message_id,sender,recipient,domain,direction,status,size_bytes,subject,trace_id,client_ip,rule_ids,auth_results)
			VALUES ($1,$2,'test',$3,$4,$5,$6,$7,$8,$9,42,$10,$11,'203.0.113.9','{"rule-1"}','{"spf":"pass"}')
			RETURNING id`,
			tenant, at, queue, message, sender, recipient, domain, direction, status, subject, "trace-"+queue).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	now := time.Now().UTC()
	recentID := insertEvent(tenantA, "TRACEA1"+suffix, "<a1@example.test>", "alice@"+domainA, "bob@external.test", "external.test", "outbound", "sent", "Invoice sent", now.Add(-time.Hour))
	insertEvent(tenantA, "TRACEA2"+suffix, "<a2@example.test>", "sender@external.test", "alice@"+domainA, domainA, "inbound", "received", "Invoice received", now.Add(-2*time.Hour))
	oldID := insertEvent(tenantA, "TRACEA3"+suffix, "<a3@example.test>", "alice@"+domainA, "old@external.test", "external.test", "outbound", "sent", "Old invoice", now.Add(-7*24*time.Hour))
	insertEvent(tenantB, "TRACEB1"+suffix, "<b1@example.test>", "dave@"+domainB, "bob@external.test", "external.test", "outbound", "sent", "Invoice B", now.Add(-time.Hour))

	server := &Server{store: &store.Store{DB: pool}, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), cfg: config.Config{}}
	session := &adminSessionRecord{
		ActiveTenantID: tenantA,
		ActiveTenant:   adminTenant{ID: tenantA, Settings: json.RawMessage(`{}`)},
		User:           adminUser{ID: userA, TenantID: tenantA, Email: "admin@" + domainA, Role: "owner"},
		Permissions:    map[string]bool{"mailflow.read": true, "mailflow.trace": true, "mailflow.manage": true},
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
	query := url.Values{
		"q":         {"invoice"},
		"status":    {"sent"},
		"direction": {"outbound"},
		"from":      {now.Add(-24 * time.Hour).Format("2006-01-02")},
		"to":        {now.Format("2006-01-02")},
	}
	list := call(server.adminListTrace, http.MethodGet, "/mail-flow/trace?"+query.Encode(), nil, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"total":1`) || !strings.Contains(list.Body.String(), "TRACEA1"+suffix) || strings.Contains(list.Body.String(), "TRACEB1"+suffix) {
		t.Fatalf("filtered tenant trace = %d %s", list.Code, list.Body.String())
	}
	detail := call(server.adminGetTraceEvent, http.MethodGet, "/mail-flow/trace/"+fmt.Sprint(recentID), nil, map[string]string{"id": fmt.Sprint(recentID)})
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "trace-TRACEA1"+suffix) || !strings.Contains(detail.Body.String(), `"spf":"pass"`) {
		t.Fatalf("trace detail = %d %s", detail.Code, detail.Body.String())
	}
	session.ActiveTenantID = tenantB
	crossTenant := call(server.adminGetTraceEvent, http.MethodGet, "/mail-flow/trace/"+fmt.Sprint(recentID), nil, map[string]string{"id": fmt.Sprint(recentID)})
	if crossTenant.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant trace detail = %d %s", crossTenant.Code, crossTenant.Body.String())
	}
	session.ActiveTenantID = tenantA
	export := call(server.adminExportTrace, http.MethodGet, "/mail-flow/trace/export.csv?"+query.Encode(), nil, nil)
	if export.Code != http.StatusOK || !strings.Contains(export.Body.String(), "TRACEA1"+suffix) || strings.Contains(export.Body.String(), "TRACEB1"+suffix) {
		t.Fatalf("trace CSV export = %d %s", export.Code, export.Body.String())
	}
	retained := call(server.adminUpdateTraceSettings, http.MethodPatch, "/mail-flow/trace/settings", map[string]any{"retentionDays": 5}, nil)
	if retained.Code != http.StatusOK {
		t.Fatalf("trace retention update = %d %s", retained.Code, retained.Body.String())
	}
	var recentCount, oldCount, otherTenantCount int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM control.mail_events WHERE id=$1`, recentID).Scan(&recentCount)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM control.mail_events WHERE id=$1`, oldID).Scan(&oldCount)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM control.mail_events WHERE tenant_id=$1`, tenantB).Scan(&otherTenantCount)
	if recentCount != 1 || oldCount != 0 || otherTenantCount != 1 {
		t.Fatalf("trace retention isolation: recent=%d old=%d otherTenant=%d", recentCount, oldCount, otherTenantCount)
	}
}
