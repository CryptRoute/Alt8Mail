package flowd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailflow"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestFlowdCacheIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_RULES_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_RULES_TEST_DSN to run the transport rule cache integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA := fmt.Sprintf("00000000-0000-4901-8000-%012d", time.Now().UnixNano()%1000000000000)
	tenantB := fmt.Sprintf("00000000-0000-4902-8000-%012d", (time.Now().UnixNano()+1)%1000000000000)
	userA := fmt.Sprintf("00000000-0000-4903-8000-%012d", (time.Now().UnixNano()+2)%1000000000000)
	domainA := "flow-a-" + suffix + ".example.test"
	domainB := "flow-b-" + suffix + ".example.test"
	ruleID := "rule-cache-" + suffix
	groupID := fmt.Sprintf("00000000-0000-4904-8000-%012d", (time.Now().UnixNano()+4)%1000000000000)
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
		mustExec(`INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`, tenant, "flow-"+suffix+"-"+fmt.Sprint(index), "Flow "+fmt.Sprint(index))
	}
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantA, domainA)
	mustExec(`INSERT INTO public.mail_domains (tenant_id, domain, is_primary, status) VALUES ($1,$2,true,'verified')`, tenantB, domainB)
	mustExec(`INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Flow User','owner')`, userA, tenantA, "user@"+domainA)
	mustExec(`INSERT INTO public.groups (id, tenant_id, name, email, group_type, status) VALUES ($1,$2,'Finance','finance@'||$3,'security','active')`, groupID, tenantA, domainA)
	mustExec(`INSERT INTO public.group_members (group_id, user_id) VALUES ($1,$2)`, groupID, userA)
	conditions, _ := json.Marshal([]mailflow.Condition{{Field: "sender", Operator: "domain_is", Value: "external.test"}})
	actions, _ := json.Marshal([]mailflow.Action{{Type: "block", Value: "blocked"}})
	mustExec(`INSERT INTO public.mail_flow_rules
		(id, tenant_id, name, rule_type, enabled, priority, conditions, exceptions, actions, validation_state)
		VALUES ($1,$2,'Cache rule','transport',true,10,$3,'[]'::jsonb,$4,'valid')`,
		ruleID, tenantA, conditions, actions)
	mustExec(`INSERT INTO public.mail_flow_rules
		(id, tenant_id, name, rule_type, enabled, priority, conditions, exceptions, actions, validation_state)
		VALUES ($1,$2,'Disabled rule','transport',false,20,'[]'::jsonb,'[]'::jsonb,'[]'::jsonb,'valid')`,
		ruleID+"-disabled", tenantA)
	mustExec(`INSERT INTO public.mail_flow_rules
		(id, tenant_id, name, rule_type, enabled, priority, conditions, exceptions, actions, validation_state, unsupported_reason)
		VALUES ($1,$2,'Unsupported rule','transport',true,30,'[]'::jsonb,'[]'::jsonb,'[]'::jsonb,'unsupported','not supported')`,
		ruleID+"-unsupported", tenantA)

	cache := NewCache(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := cache.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	rules := cache.RulesForTenant(tenantA)
	if len(rules) != 1 || rules[0].ID != ruleID {
		t.Fatalf("cached rules = %#v", rules)
	}
	if tenant, direction, ok := cache.ResolveMessage("sender@external.test", []string{"user@" + domainA}); !ok || tenant != tenantA || direction != "inbound" {
		t.Fatalf("inbound resolve = %q %q %v", tenant, direction, ok)
	}
	if tenant, direction, ok := cache.ResolveMessage("user@"+domainA, []string{"user@" + domainA}); !ok || tenant != tenantA || direction != "internal" {
		t.Fatalf("internal resolve = %q %q %v", tenant, direction, ok)
	}
	if tenant, direction, ok := cache.ResolveMessage("user@"+domainA, []string{"user@external.test"}); !ok || tenant != tenantA || direction != "outbound" {
		t.Fatalf("outbound resolve = %q %q %v", tenant, direction, ok)
	}
	if _, _, ok := cache.ResolveMessage("sender@external.test", []string{"user@" + domainA, "user@" + domainB}); ok {
		t.Fatal("cross-tenant recipients should not resolve")
	}
	if !cache.GroupMember(ctx, tenantA, "finance@"+domainA, "user@"+domainA) {
		t.Fatal("group member was not resolved")
	}
	if cache.GroupMember(ctx, tenantA, "finance@"+domainA, "other@"+domainA) {
		t.Fatal("non-member was resolved")
	}
	matches := []mailflow.Match{{
		Rule: rules[0], Plan: mailflow.Plan{BlockReason: "blocked", Summary: []string{"block"}},
		Result: mailflow.ResultRejected, Duration: 4 * time.Millisecond,
	}}
	cache.RecordRuns(ctx, matches, "<message@example.test>", "QUEUE1")
	var runResult, action string
	if err := pool.QueryRow(ctx, `SELECT result, action FROM public.mail_flow_rule_runs WHERE rule_id=$1`, ruleID).Scan(&runResult, &action); err != nil {
		t.Fatal(err)
	}
	if runResult != mailflow.ResultRejected || action != "block" {
		t.Fatalf("recorded run = %q %q", runResult, action)
	}
	if _, err := pool.Exec(ctx, `UPDATE public.mail_flow_rule_runs SET created_at=now()-interval '31 days' WHERE rule_id=$1`, ruleID); err != nil {
		t.Fatal(err)
	}
	cache.cleanup(ctx)
	var count int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM public.mail_flow_rule_runs WHERE rule_id=$1`, ruleID).Scan(&count)
	if count != 0 {
		t.Fatalf("expired runs were not pruned: %d", count)
	}
}
