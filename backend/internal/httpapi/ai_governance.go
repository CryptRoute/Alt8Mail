package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/CryptRoute/Alt8Mail/backend/internal/enterprise"
)

// aiPolicyError is returned by the AI path when an enterprise governance rule
// blocks the request. Handlers surface its message instead of a generic
// provider failure.
type aiPolicyError struct {
	Message   string
	Guardrail string
}

func (e *aiPolicyError) Error() string { return e.Message }

func (s *Server) writeAIError(w http.ResponseWriter, err error, fallback string) {
	var policyErr *aiPolicyError
	if errors.As(err, &policyErr) {
		message := strings.TrimSpace(policyErr.Message)
		if message == "" {
			message = "This request is blocked by the organization's AI policy."
		}
		writeError(w, http.StatusForbidden, "AI_POLICY", message)
		return
	}
	writeError(w, http.StatusBadGateway, "AI_PROVIDER", fallback)
}

func (s *Server) aiGovernanceHooks() enterprise.AIGovernanceHooks {
	s.aiGovMu.RLock()
	defer s.aiGovMu.RUnlock()
	return s.aiGovHooks
}

func (s *Server) aiFeatureAllowed(ctx context.Context, tenantID, userID, email, role, feature, folder string) (bool, string) {
	hooks := s.aiGovernanceHooks()
	if hooks.AllowFeature == nil {
		return true, ""
	}
	return hooks.AllowFeature(ctx, tenantID, userID, email, role, feature, folder)
}

func (s *Server) aiContentPolicy(ctx context.Context, tenantID, userID, email, role string) enterprise.AIContentPolicy {
	hooks := s.aiGovernanceHooks()
	if hooks.ContentPolicy == nil {
		return enterprise.AIContentPolicy{
			IncludeHeaders: true, IncludeBody: true, IncludeAttachments: true,
			IncludeThreadHistory: true, AttachmentMaxBytes: maxAIAttachmentTotalBytes,
		}
	}
	policy := hooks.ContentPolicy(ctx, tenantID, userID, email, role)
	if policy.AttachmentMaxBytes <= 0 {
		policy.AttachmentMaxBytes = maxAIAttachmentTotalBytes
	}
	return policy
}

func aiGovernanceSettings(settings aiSettings) enterprise.AISettings {
	return enterprise.AISettings{
		TenantID: settings.TenantID, Enabled: settings.Enabled, Provider: settings.Provider,
		ProviderLabel: settings.ProviderLabel, Endpoint: settings.Endpoint, Model: settings.Model,
		APIKey: settings.APIKey, MaxTokens: settings.MaxTokens, Temperature: settings.Temperature,
		SystemPrompt: settings.SystemPrompt, TimeoutSeconds: settings.TimeoutSeconds,
		MonthlyBudgetCents: settings.MonthlyBudgetCents, TriageAutoLabel: settings.TriageAutoLabel,
		TriageMinConfidence: settings.TriageMinConfidence, ObligationsAutoTask: settings.ObligationsAutoTask,
	}
}

func aiSettingsFromGovernance(settings enterprise.AISettings) aiSettings {
	return aiSettings{
		TenantID: settings.TenantID, Enabled: settings.Enabled, Provider: settings.Provider,
		ProviderLabel: settings.ProviderLabel, Endpoint: settings.Endpoint, Model: settings.Model,
		APIKey: settings.APIKey, MaxTokens: settings.MaxTokens, Temperature: settings.Temperature,
		SystemPrompt: settings.SystemPrompt, TimeoutSeconds: settings.TimeoutSeconds,
		MonthlyBudgetCents: settings.MonthlyBudgetCents, TriageAutoLabel: settings.TriageAutoLabel,
		TriageMinConfidence: settings.TriageMinConfidence, ObligationsAutoTask: settings.ObligationsAutoTask,
	}
}

func aiActorFromContext(ctx context.Context) (userID, email, role string) {
	if sess, ok := ctx.Value(sessionContextKey{}).(*sessionRecord); ok && sess != nil {
		return sess.User.ID, strings.ToLower(strings.TrimSpace(sess.User.Email)), sess.User.Role
	}
	return "", "", ""
}

func aiPolicyBlocked(reason, guardrail string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "This request is blocked by the organization's AI policy."
	}
	return &aiPolicyError{Message: reason, Guardrail: guardrail}
}
