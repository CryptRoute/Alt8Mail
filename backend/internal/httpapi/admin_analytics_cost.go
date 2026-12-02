package httpapi

import (
	"math"
	"net/http"
	"sort"
	"time"
)

func (s *Server) adminLensCost(w http.ResponseWriter, r *http.Request) {
	tenantID := s.lensTenant(r)
	req := s.lensRequestFrom(r)
	cost := s.buildLensCost(r, tenantID, req)
	writeJSON(w, http.StatusOK, map[string]any{"window": req.JSON(), "cost": cost})
}

func (s *Server) buildLensCost(r *http.Request, tenantID string, req lensRequest) lensCost {
	cost := lensCost{}
	var users, quota, used int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*), COALESCE(sum(quota_bytes),0), COALESCE(sum(used_bytes),0)
		FROM public.users WHERE tenant_id=$1::uuid AND deleted_at IS NULL
	`, tenantID).Scan(&users, &quota, &used)
	var aiCostMicros, aiRequests int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT COALESCE(cost_micros,0), COALESCE(requests,0)
		FROM public.ai_usage WHERE tenant_id=$1::uuid AND month=date_trunc('month', now())::date
	`, tenantID).Scan(&aiCostMicros, &aiRequests)
	storageMicros := storageCostMicros(used)
	totalMicros := aiCostMicros + storageMicros
	perMailbox := 0.0
	if users > 0 {
		perMailbox = float64(totalMicros) / float64(users) / 1_000_000
	}
	generated := time.Now().UTC().Format(time.RFC3339)
	cost.PerMailbox = []lensMetric{{
		ID: "C1", Name: "Cost per mailbox", Value: perMailbox, Unit: "usd", Estimated: true, SampleCount: users,
		Source: lensSource{EventTypes: []string{"ai_usage", "users"}, RollupTable: "derived", Window: "month", SampleCount: users, GeneratedAt: generated},
	}}
	domains := s.lensCostByDomain(r, tenantID, aiCostMicros)
	cost.PerDomain = domains
	util := 0.0
	if quota > 0 {
		util = float64(used) / float64(quota) * 100
	}
	cost.Utilization = []lensMetric{{
		ID: "C4", Name: "Quota utilization", Value: util, Unit: "percent", SampleCount: users,
		Source: lensSource{EventTypes: []string{"users.quota_bytes"}, RollupTable: "users", Window: "current", SampleCount: users, GeneratedAt: generated},
	}}
	var avgDailyBytes int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT COALESCE(avg(bytes_sum),0)::bigint FROM public.analytics_daily
		WHERE tenant_id=$1::uuid AND event_type IN ('mail.delivered','mail.accepted') AND bucket_start >= current_date - 30
	`, tenantID).Scan(&avgDailyBytes)
	forecast := float64(used) + float64(avgDailyBytes)*90*0.2
	cost.StorageForecast = []lensMetric{{
		ID: "C3", Name: "Storage forecast · 90 days", Value: forecast, Unit: "bytes", Estimated: true, SampleCount: 30,
		Source: lensSource{EventTypes: []string{"analytics_daily.bytes_sum"}, RollupTable: "analytics_daily", Window: "30d", SampleCount: 30, GeneratedAt: generated},
	}}
	cost.AISpend = s.lensAISpend(r, tenantID, aiCostMicros, generated)
	savedMinutes := s.lensAISavedMinutes(r, tenantID)
	cost.AISavedTime = []lensMetric{{
		ID: "C6", Name: "AI saved-time estimate", Value: savedMinutes / 60, Unit: "hours", Estimated: true, SampleCount: aiRequests,
		Source: lensSource{EventTypes: []string{"ai_usage_events"}, RollupTable: "ai_usage_events", Window: "month", SampleCount: aiRequests, GeneratedAt: generated},
	}}
	var budgetCents int64
	_ = s.store.DB.QueryRow(r.Context(), `SELECT COALESCE(monthly_budget_cents,0) FROM public.tenant_ai_settings WHERE tenant_id=$1::uuid`, tenantID).Scan(&budgetCents)
	burn := 0.0
	if budgetCents > 0 {
		burn = float64(aiCostMicros) / float64(budgetCents*10000) * 100
	}
	cost.BudgetBurn = []lensMetric{{
		ID: "C7", Name: "AI budget burn", Value: burn, Unit: "percent", SampleCount: aiRequests,
		Source: lensSource{EventTypes: []string{"ai_usage_events"}, RollupTable: "ai_usage", Window: "month", SampleCount: aiRequests, GeneratedAt: generated},
	}}
	var near int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FROM public.users WHERE tenant_id=$1::uuid AND deleted_at IS NULL AND quota_bytes > 0
		  AND used_bytes::float8 / quota_bytes::float8 >= 0.8
	`, tenantID).Scan(&near)
	cost.QuotaNear = []lensMetric{{
		ID: "C8", Name: "Users above 80% quota", Value: float64(near), Unit: "count", SampleCount: users,
		Source: lensSource{EventTypes: []string{"users.used_bytes"}, RollupTable: "users", Window: "current", SampleCount: users, GeneratedAt: generated},
	}}
	return cost
}

func storageCostMicros(bytes int64) int64 {
	const microsPerGB = int64(100_000) // $0.10 per GB-month
	return bytes * microsPerGB / (1024 * 1024 * 1024)
}

func (s *Server) lensCostByDomain(r *http.Request, tenantID string, aiCostMicros int64) []lensMetric {
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT split_part(email::text,'@',2) AS domain, count(*)::bigint,
		       COALESCE(sum(used_bytes),0)::bigint, COALESCE(sum(quota_bytes),0)::bigint
		FROM public.users WHERE tenant_id=$1::uuid AND deleted_at IS NULL
		GROUP BY 1 ORDER BY 3 DESC LIMIT 20
	`, tenantID)
	if err != nil {
		return []lensMetric{}
	}
	defer rows.Close()
	type row struct {
		domain             string
		users, used, quota int64
	}
	items := []row{}
	var totalUsed int64
	for rows.Next() {
		var item row
		if rows.Scan(&item.domain, &item.users, &item.used, &item.quota) == nil {
			items = append(items, item)
			totalUsed += item.used
		}
	}
	metrics := []lensMetric{}
	for _, item := range items {
		share := 0.0
		if totalUsed > 0 {
			share = float64(item.used) / float64(totalUsed)
		}
		domainAI := float64(aiCostMicros) * share
		total := float64(storageCostMicros(item.used)) + domainAI
		perMailbox := 0.0
		if item.users > 0 {
			perMailbox = total / float64(item.users) / 1_000_000
		}
		metrics = append(metrics, lensMetric{
			ID: "C2", Name: "Cost per domain mailbox", Value: perMailbox, Unit: "usd", Estimated: true, SampleCount: item.users,
			Dimensions: map[string]string{"domain": item.domain},
			Source:     lensSource{EventTypes: []string{"users.used_bytes", "ai_usage"}, RollupTable: "derived", Window: "month", SampleCount: item.users, GeneratedAt: time.Now().UTC().Format(time.RFC3339)},
		})
	}
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].Dimensions["domain"] < metrics[j].Dimensions["domain"] })
	return metrics
}

func (s *Server) lensAISpend(r *http.Request, tenantID string, totalMicros int64, generated string) []lensMetric {
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT COALESCE(feature,'assistant'), COALESCE(sum(input_tokens+output_tokens),0)::bigint
		FROM public.ai_usage_events WHERE tenant_id=$1::uuid AND created_at >= date_trunc('month', now())
		GROUP BY 1 ORDER BY 2 DESC
	`, tenantID)
	if err != nil {
		return []lensMetric{}
	}
	defer rows.Close()
	type item struct {
		feature string
		tokens  int64
	}
	items := []item{}
	var totalTokens int64
	for rows.Next() {
		var value item
		if rows.Scan(&value.feature, &value.tokens) == nil {
			items = append(items, value)
			totalTokens += value.tokens
		}
	}
	metrics := []lensMetric{}
	for _, value := range items {
		share := 0.0
		if totalTokens > 0 {
			share = float64(value.tokens) / float64(totalTokens)
		}
		metrics = append(metrics, lensMetric{
			ID: "C5", Name: "AI spend by feature", Value: float64(totalMicros) * share / 1_000_000, Unit: "usd", Estimated: true, SampleCount: value.tokens,
			Dimensions: map[string]string{"feature": value.feature},
			Source:     lensSource{EventTypes: []string{"ai_usage_events"}, RollupTable: "ai_usage_events", Window: "month", SampleCount: value.tokens, GeneratedAt: generated},
		})
	}
	return metrics
}

func (s *Server) lensAISavedMinutes(r *http.Request, tenantID string) float64 {
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT COALESCE(feature,'assistant'), count(*)::bigint
		FROM public.ai_usage_events WHERE tenant_id=$1::uuid AND created_at >= date_trunc('month', now())
		GROUP BY 1
	`, tenantID)
	if err != nil {
		return 0
	}
	defer rows.Close()
	coefficients := map[string]float64{"compose": 2.5, "summary": 1.5, "translation": 1.2, "reply": 2.0, "assistant": 1.0}
	total := 0.0
	for rows.Next() {
		var feature string
		var count int64
		if rows.Scan(&feature, &count) == nil {
			coefficient := coefficients[feature]
			if coefficient == 0 {
				coefficient = 1
			}
			total += float64(count) * coefficient
		}
	}
	return math.Round(total*10) / 10
}
