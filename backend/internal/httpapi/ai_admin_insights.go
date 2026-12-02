package httpapi

import (
	"net/http"
	"strings"
	"time"
)

// adminTestAIConnection validates an unsaved provider configuration. Nothing is
// persisted, so the setup wizard can prove connectivity before Save & Enable.
func (s *Server) adminTestAIConnection(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Provider      string  `json:"provider"`
		ProviderLabel string  `json:"providerLabel"`
		Endpoint      string  `json:"endpoint"`
		Model         string  `json:"model"`
		APIKey        string  `json:"apiKey"`
		MaxTokens     int     `json:"maxTokens"`
		Temperature   float64 `json:"temperature"`
		Timeout       int     `json:"timeoutSeconds"`
	}
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	current, err := s.aiSettingsFor(r.Context(), sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "AI_CONFIG", "Could not load AI settings")
		return
	}
	provider := strings.ToLower(strings.TrimSpace(body.Provider))
	if provider == "" {
		provider = current.Provider
	}
	if !validAIProviderCode(provider) {
		writeError(w, http.StatusBadRequest, "AI_PROVIDER", "Choose a supported AI provider")
		return
	}
	endpoint := strings.TrimSpace(body.Endpoint)
	if endpoint == "" {
		endpoint = aiProviderDefaultEndpoint(provider)
	}
	if provider == "custom" && endpoint == "" {
		writeError(w, http.StatusBadRequest, "AI_ENDPOINT", "Enter the API endpoint for your custom provider")
		return
	}
	if errors := validateAIEndpoint(endpoint); len(errors) > 0 {
		writeError(w, http.StatusBadRequest, "AI_ENDPOINT", strings.Join(errors, "; "))
		return
	}
	model := strings.TrimSpace(body.Model)
	if model == "" {
		writeError(w, http.StatusBadRequest, "AI_MODEL", "Choose or enter a model before testing")
		return
	}
	key := strings.TrimSpace(body.APIKey)
	if key == "" {
		key = current.APIKey
	}
	if key == "" {
		writeError(w, http.StatusBadRequest, "AI_KEY", "Enter the provider API key before testing")
		return
	}
	settings := aiSettings{
		TenantID: sess.ActiveTenantID, Enabled: true, Provider: provider,
		ProviderLabel: strings.TrimSpace(body.ProviderLabel), Endpoint: endpoint,
		Model: model, APIKey: key, MaxTokens: 64, Temperature: 0,
		TimeoutSeconds: body.Timeout, SystemPrompt: current.SystemPrompt,
	}
	if settings.TimeoutSeconds < 5 || settings.TimeoutSeconds > 120 {
		settings.TimeoutSeconds = 30
	}
	ctx := withAIUsageSkip(r.Context())
	start := time.Now()
	reply, callErr := s.callAI(ctx, settings, "You are a connectivity test. Reply exactly as instructed.",
		"Reply with exactly: Alt8Mail AI connection OK.", 32, 0)
	if callErr != nil {
		writeError(w, http.StatusBadGateway, "AI_TEST", "AI provider test failed: "+callErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "reply": truncate(reply, 500), "latencyMs": time.Since(start).Milliseconds(),
		"provider": provider, "providerLabel": aiProviderName(provider, body.ProviderLabel), "model": model,
	})
}

func (s *Server) adminGetAIInsights(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	days := parseIntDefault(r.URL.Query().Get("days"), 30)
	if days < 1 {
		days = 1
	}
	if days > 90 {
		days = 90
	}
	from := time.Now().UTC().AddDate(0, 0, -days+1).Truncate(24 * time.Hour)
	tenantID := sess.ActiveTenantID

	var requests, inputTokens, outputTokens, activeUsers, successful, averageLatency int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*), COALESCE(sum(input_tokens),0), COALESCE(sum(output_tokens),0),
		       count(DISTINCT COALESCE(user_id::text, NULLIF(user_email::text, ''))),
		       count(*) FILTER (WHERE status='ok'),
		       COALESCE(round(avg(latency_ms)),0)
		FROM public.ai_usage_events
		WHERE tenant_id=$1 AND created_at >= $2
	`, tenantID, from).Scan(&requests, &inputTokens, &outputTokens, &activeUsers, &successful, &averageLatency)

	series := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT to_char((created_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD') AS day,
		       count(*), COALESCE(sum(input_tokens),0), COALESCE(sum(output_tokens),0),
		       count(*) FILTER (WHERE status='error')
		FROM public.ai_usage_events
		WHERE tenant_id=$1 AND created_at >= $2
		GROUP BY 1 ORDER BY 1
	`, tenantID, from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var day string
			var count, in, out, errors int64
			if rows.Scan(&day, &count, &in, &out, &errors) == nil {
				series = append(series, map[string]any{
					"date": day, "requests": count, "inputTokens": in, "outputTokens": out, "errors": errors,
				})
			}
		}
	}

	providers := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT provider, provider_label, model, count(*),
		       COALESCE(sum(input_tokens),0), COALESCE(sum(output_tokens),0), COALESCE(round(avg(latency_ms)),0)
		FROM public.ai_usage_events
		WHERE tenant_id=$1 AND created_at >= $2
		GROUP BY provider, provider_label, model
		ORDER BY count(*) DESC, provider, model LIMIT 12
	`, tenantID, from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var provider, label, model string
			var count, in, out, latency int64
			if rows.Scan(&provider, &label, &model, &count, &in, &out, &latency) == nil {
				providers = append(providers, map[string]any{
					"provider": provider, "providerLabel": firstNonEmpty(label, aiProviderName(provider, "")),
					"model": model, "requests": count, "inputTokens": in, "outputTokens": out, "latencyMs": latency,
				})
			}
		}
	}

	users := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT user_email::text, domain::text, count(*),
		       COALESCE(sum(input_tokens),0), COALESCE(sum(output_tokens),0)
		FROM public.ai_usage_events
		WHERE tenant_id=$1 AND created_at >= $2 AND user_email::text <> ''
		GROUP BY user_email, domain
		ORDER BY count(*) DESC, user_email LIMIT 10
	`, tenantID, from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var email, domain string
			var count, in, out int64
			if rows.Scan(&email, &domain, &count, &in, &out) == nil {
				users = append(users, map[string]any{
					"email": email, "domain": domain, "requests": count, "inputTokens": in, "outputTokens": out,
				})
			}
		}
	}

	domains := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT domain::text, count(*), count(DISTINCT COALESCE(user_id::text, NULLIF(user_email::text, ''))),
		       COALESCE(sum(input_tokens+output_tokens),0)
		FROM public.ai_usage_events
		WHERE tenant_id=$1 AND created_at >= $2 AND domain::text <> ''
		GROUP BY domain ORDER BY count(*) DESC, domain LIMIT 10
	`, tenantID, from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var domain string
			var count, usersCount, tokens int64
			if rows.Scan(&domain, &count, &usersCount, &tokens) == nil {
				domains = append(domains, map[string]any{
					"domain": domain, "requests": count, "users": usersCount, "tokens": tokens,
				})
			}
		}
	}

	recent := []map[string]any{}
	if rows, err := s.store.DB.Query(r.Context(), `
		SELECT user_email::text, provider, provider_label, model, feature,
		       input_tokens, output_tokens, latency_ms, status, created_at
		FROM public.ai_usage_events
		WHERE tenant_id=$1 AND created_at >= $2
		ORDER BY created_at DESC LIMIT 20
	`, tenantID, from); err == nil {
		defer rows.Close()
		for rows.Next() {
			var email, provider, label, model, feature, status string
			var input, output, latency int
			var created time.Time
			if rows.Scan(&email, &provider, &label, &model, &feature, &input, &output, &latency, &status, &created) == nil {
				recent = append(recent, map[string]any{
					"userEmail": email, "provider": provider,
					"providerLabel": firstNonEmpty(label, aiProviderName(provider, "")), "model": model,
					"feature": feature, "inputTokens": input, "outputTokens": output,
					"latencyMs": latency, "status": status, "createdAt": created.UTC().Format(time.RFC3339),
				})
			}
		}
	}

	successRate := 0.0
	if requests > 0 {
		successRate = float64(successful) * 100 / float64(requests)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"days": days,
		"totals": map[string]any{
			"requests": requests, "inputTokens": inputTokens, "outputTokens": outputTokens,
			"tokens": inputTokens + outputTokens, "activeUsers": activeUsers,
			"successRate": successRate, "averageLatencyMs": averageLatency,
		},
		"series": series, "providers": providers, "users": users, "domains": domains, "recent": recent,
	})
}

func (s *Server) getAIConfig(w http.ResponseWriter, r *http.Request) {
	sess := s.requireSessionFromContext(r)
	writeJSON(w, http.StatusOK, map[string]any{"ai": s.aiPublicConfig(r.Context(), sess.User.TenantID)})
}
