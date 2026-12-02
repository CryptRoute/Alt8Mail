package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
)

// analyticsAPIKeyHandler is the scoped read API for Lens exports and warehouse
// jobs. Keys are tenant-bound, hashed at rest and audited through last_used_at.
func (s *Server) analyticsAPIKeyHandler(w http.ResponseWriter, r *http.Request) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(header, "Bearer ") {
		writeError(w, http.StatusUnauthorized, "API_KEY_REQUIRED", "Provide a Lens API key")
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if len(token) < 16 || s.store == nil || s.store.DB == nil {
		writeError(w, http.StatusUnauthorized, "API_KEY_REQUIRED", "Provide a Lens API key")
		return
	}
	sum := sha256.Sum256([]byte(token))
	var id, tenantID, storedHash string
	err := s.store.DB.QueryRow(r.Context(), `
		SELECT id, tenant_id::text, secret_hash FROM public.analytics_api_keys
		WHERE prefix=$1 AND revoked_at IS NULL
	`, token[:16]).Scan(&id, &tenantID, &storedHash)
	if err != nil || subtle.ConstantTimeCompare([]byte(storedHash), []byte(hex.EncodeToString(sum[:]))) != 1 {
		writeError(w, http.StatusUnauthorized, "API_KEY_INVALID", "That Lens API key is invalid or revoked")
		return
	}
	if !s.entitled(FeatureAnalytics) || !s.entitled(FeatureAnalyticsWarehouse) {
		writeError(w, http.StatusForbidden, "ANALYTICS_PLAN_REQUIRED", "Alt8Mail Lens is not enabled on this deployment")
		return
	}
	start := time.Now()
	_, _ = s.store.DB.Exec(r.Context(), `UPDATE public.analytics_api_keys SET last_used_at=now() WHERE id=$1`, id)
	now := time.Now().UTC()
	counts := s.lensEventCounts(r.Context(), tenantID, now.AddDate(0, 0, -30), now)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenantId": tenantID, "window": lensWindowJSON{Kind: "relative", Value: "30d", From: now.AddDate(0, 0, -30).Format(time.RFC3339), To: now.Format(time.RFC3339)},
		"counts": counts, "generatedAt": now.Format(time.RFC3339),
	})
	latency := time.Since(start).Milliseconds()
	s.emitAnalytics(r.Context(), analytics.Event{
		OccurredAt: time.Now().UTC(), TenantID: tenantID, EventClass: analytics.ClassReport,
		EventType: "analytics.api_call", SourceSystem: "analytics_api_key",
		SourceID: "lens-api-key:" + newID("call"),
		Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeSuccess, ActorKind: analytics.ActorService,
		FeatureKey: FeatureAnalyticsWarehouse, DurationMS: intPtr(int(latency)),
		Attributes: map[string]string{
			"endpoint": "/api/analytics/v1/summary", "window": "30d",
			"feature": FeatureAnalyticsWarehouse, "latencyMs": strconv.FormatInt(latency, 10),
		},
	})
}
