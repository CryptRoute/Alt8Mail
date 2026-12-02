package httpapi

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
)

type aiUsageSkipKey struct{}
type aiUsageFeatureKey struct{}

func withAIUsageSkip(ctx context.Context) context.Context {
	return context.WithValue(ctx, aiUsageSkipKey{}, true)
}

func withAIUsageFeature(ctx context.Context, feature string) context.Context {
	return context.WithValue(ctx, aiUsageFeatureKey{}, feature)
}

func aiUsageSkipped(ctx context.Context) bool {
	value, _ := ctx.Value(aiUsageSkipKey{}).(bool)
	return value
}

func aiUsageFeature(ctx context.Context) string {
	if feature, ok := ctx.Value(aiUsageFeatureKey{}).(string); ok && strings.TrimSpace(feature) != "" {
		return feature
	}
	return "assistant"
}

func estimateAITokens(chars int) int {
	if chars <= 0 {
		return 0
	}
	return (chars + 3) / 4
}

// recordAIUsageEvent stores a per-request analytics row. The aggregate
// ai_usage hook remains in place for enterprise budget accounting; this table
// is the console's user/domain/provider-level activity source.
func (s *Server) recordAIUsageEvent(ctx context.Context, settings aiSettings, inputChars, outputChars int, latency time.Duration, callErr error) {
	if settings.TenantID == "" || aiUsageSkipped(ctx) {
		return
	}
	userID, userEmail := "", ""
	if sess, ok := ctx.Value(sessionContextKey{}).(*sessionRecord); ok && sess != nil {
		userID = sess.User.ID
		userEmail = strings.ToLower(strings.TrimSpace(sess.User.Email))
	}
	domain := ""
	if at := strings.LastIndex(userEmail, "@"); at >= 0 {
		domain = userEmail[at+1:]
	}
	status, errorText := "ok", ""
	if callErr != nil {
		status, errorText = "error", truncate(strings.TrimSpace(callErr.Error()), 500)
	}
	provider := strings.ToLower(strings.TrimSpace(settings.Provider))
	if provider == "" {
		provider = "openai"
	}
	var userValue any
	if userID != "" {
		userValue = userID
	}
	inputTokens := estimateAITokens(inputChars)
	outputTokens := estimateAITokens(outputChars)
	var usageID int64
	err := s.store.DB.QueryRow(ctx, `
		INSERT INTO public.ai_usage_events
			(tenant_id, user_id, user_email, domain, provider, provider_label, model,
			 feature, input_tokens, output_tokens, latency_ms, status, error)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id
	`, settings.TenantID, userValue, userEmail, domain, provider,
		aiProviderName(provider, settings.ProviderLabel), strings.TrimSpace(settings.Model),
		aiUsageFeature(ctx), inputTokens, outputTokens,
		int(latency.Milliseconds()), status, errorText).Scan(&usageID)
	if err != nil {
		return
	}
	eventType := "ai.request"
	attrs := map[string]string{
		"provider": provider, "model": strings.TrimSpace(settings.Model), "feature": aiUsageFeature(ctx),
		"inputTokens": strconv.Itoa(inputTokens), "outputTokens": strconv.Itoa(outputTokens),
	}
	outcome := analytics.OutcomeSuccess
	severity := analytics.SeverityInfo
	if status == "error" {
		eventType = "ai.error"
		attrs["errorClass"] = truncate(strings.TrimSpace(errorText), 120)
		if attrs["errorClass"] == "" {
			attrs["errorClass"] = "provider_error"
		}
		outcome = analytics.OutcomeFailure
		severity = analytics.SeverityMedium
	}
	duration := int(latency.Milliseconds())
	s.emitAnalytics(ctx, analytics.Event{
		OccurredAt: time.Now().UTC(), TenantID: settings.TenantID, EventClass: analytics.ClassAI,
		EventType: eventType, SourceSystem: "ai_usage_events", SourceID: "ai-usage:" + strconv.FormatInt(usageID, 10),
		Severity: severity, Outcome: outcome, ActorKind: analytics.ActorUser, ActorID: userID,
		ActorEmail: userEmail, Domain: domain, FeatureKey: aiUsageFeature(ctx),
		DurationMS: &duration, Attributes: attrs,
	})
}
