package httpapi

import (
	"context"
	"net/http"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
)

// startAnalyticsWorkers is deliberately started by StartAdminWorkers. Both the
// system and admin processes call that function; the database advisory locks
// in the worker make duplicate starts harmless.
func (s *Server) startAnalyticsWorkers(ctx context.Context) {
	if s == nil || s.analyticsEmitter == nil || s.store == nil || s.store.DB == nil {
		return
	}
	s.analyticsStarted.Do(func() {
		s.analyticsEmitter.Start(ctx)
		s.analyticsWorker = analytics.NewWorker(
			s.store.DB, s.logger, s.analyticsEmitter, s.analyticsEmitter.Pepper(),
			func() bool { return s.entitled(FeatureAnalytics) },
		)
		s.analyticsWorker.Start(ctx)
		go s.analyticsReportWorker(ctx)
	})
}

func (s *Server) adminAnalyticsHealth(w http.ResponseWriter, r *http.Request) {
	if s.analyticsWorker == nil {
		writeError(w, http.StatusServiceUnavailable, "ANALYTICS_UNAVAILABLE", "The analytics foundation is not running")
		return
	}
	health, err := s.analyticsWorker.Health(r.Context())
	if err != nil {
		s.logger.Warn("analytics health query failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "ANALYTICS_UNAVAILABLE", "The analytics foundation is not available")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"analytics": health})
}
