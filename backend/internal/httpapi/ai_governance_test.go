package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CryptRoute/Alt8Mail/backend/internal/enterprise"
)

func TestCallAIWithImagesFallsBackToSecondaryProvider(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "primary unavailable", http.StatusServiceUnavailable)
	}))
	defer primary.Close()
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"fallback reply"}}]}`))
	}))
	defer fallback.Close()

	server := &Server{}
	server.aiGovHooks = enterprise.AIGovernanceHooks{
		Prepare: func(_ context.Context, req enterprise.AIGovernanceRequest) (enterprise.AIGovernanceResult, error) {
			primarySettings := req.Settings
			primarySettings.Endpoint = primary.URL
			primarySettings.Model = "primary-model"
			fallbackSettings := req.Settings
			fallbackSettings.Endpoint = fallback.URL
			fallbackSettings.Model = "fallback-model"
			return enterprise.AIGovernanceResult{
				System: req.System, User: req.User, Settings: primarySettings, Fallback: &fallbackSettings,
			}, nil
		},
	}
	text, err := server.callAIWithImages(context.Background(), aiSettings{
		Provider: "openai", Model: "primary-model", Endpoint: "https://primary.invalid",
		MaxTokens: 64, TimeoutSeconds: 5,
	}, "system", "user", nil, 64, 0.2)
	if err != nil {
		t.Fatalf("fallback call failed: %v", err)
	}
	if text != "fallback reply" {
		t.Fatalf("expected fallback reply, got %q", text)
	}
}

func TestCallAIWithImagesHonoursGovernanceBlock(t *testing.T) {
	called := false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"should not run"}}]}`))
	}))
	defer provider.Close()

	server := &Server{}
	server.aiGovHooks = enterprise.AIGovernanceHooks{
		Prepare: func(_ context.Context, req enterprise.AIGovernanceRequest) (enterprise.AIGovernanceResult, error) {
			return enterprise.AIGovernanceResult{
				Blocked: true, BlockReason: "blocked by policy", Guardrail: "blocked_term",
				Settings: req.Settings,
			}, nil
		},
	}
	_, err := server.callAIWithImages(context.Background(), aiSettings{
		Provider: "openai", Model: "model", Endpoint: provider.URL, MaxTokens: 64, TimeoutSeconds: 5,
	}, "system", "Project Titan", nil, 64, 0.2)
	var policyErr *aiPolicyError
	if !errors.As(err, &policyErr) {
		t.Fatalf("expected policy error, got %v", err)
	}
	if called {
		t.Fatal("provider was called for a blocked request")
	}
}

func TestCallAIWithImagesFiltersUnsafeOutput(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"unsafe text"}}]}`))
	}))
	defer provider.Close()

	server := &Server{}
	server.aiGovHooks = enterprise.AIGovernanceHooks{
		FilterOutput: func(_ context.Context, _, _, _ string) (string, string) {
			return "", "output blocked"
		},
	}
	_, err := server.callAIWithImages(context.Background(), aiSettings{
		Provider: "openai", Model: "model", Endpoint: provider.URL, MaxTokens: 64, TimeoutSeconds: 5,
	}, "system", "user", nil, 64, 0.2)
	var policyErr *aiPolicyError
	if !errors.As(err, &policyErr) {
		t.Fatalf("expected output policy error, got %v", err)
	}
}
