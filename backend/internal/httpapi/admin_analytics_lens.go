package httpapi

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
)

type lensWindowJSON struct {
	Kind  string `json:"kind"`
	Value string `json:"value,omitempty"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type lensSource struct {
	EventTypes  []string `json:"eventTypes"`
	RollupTable string   `json:"rollupTable"`
	Window      string   `json:"window"`
	SampleCount int64    `json:"sampleCount"`
	GeneratedAt string   `json:"generatedAt"`
}

type lensMetric struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit"`
	Estimated   bool              `json:"estimated,omitempty"`
	SampleCount int64             `json:"sampleCount"`
	Dimensions  map[string]string `json:"dimensions,omitempty"`
	Source      lensSource        `json:"sourceTooltip"`
}

type lensStage struct {
	ID               string  `json:"id"`
	Label            string  `json:"label"`
	Count            int64   `json:"count"`
	RateFromPrevious float64 `json:"rateFromPrevious"`
	RateFromStart    float64 `json:"rateFromStart"`
}

type lensAlert struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	At       string `json:"at"`
	MetricID string `json:"metricId"`
	Status   string `json:"status"`
	Drill    string `json:"drill"`
}

type lensSender struct {
	SenderDomain string  `json:"senderDomain"`
	Reports      int64   `json:"reports"`
	Confirmed    int64   `json:"confirmed"`
	Blocks       int64   `json:"blocks"`
	ReportRate   float64 `json:"reportRatePer10k"`
	TrustScore   float64 `json:"trustScore"`
	TrustDelta   float64 `json:"trustDelta"`
}

type lensSeriesPoint struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type lensScorecardRow struct {
	Domain       string  `json:"domain"`
	Delivered    int64   `json:"delivered"`
	Deferred     int64   `json:"deferred"`
	Bounced      int64   `json:"bounced"`
	Rejected     int64   `json:"rejected"`
	DeliveryRate float64 `json:"deliveryRate"`
}

type lensQueue struct {
	Depth        int64   `json:"depth"`
	Distinct     int64   `json:"distinctQueues"`
	P50AgeMin    float64 `json:"p50AgeMinutes"`
	P95AgeMin    float64 `json:"p95AgeMinutes"`
	OldestAgeMin float64 `json:"oldestAgeMinutes"`
}

type lensCost struct {
	PerMailbox      []lensMetric `json:"perMailbox"`
	PerDomain       []lensMetric `json:"perDomain"`
	StorageForecast []lensMetric `json:"storageForecast"`
	Utilization     []lensMetric `json:"utilization"`
	AISpend         []lensMetric `json:"aiSpend"`
	AISavedTime     []lensMetric `json:"aiSavedTime"`
	BudgetBurn      []lensMetric `json:"budgetBurn"`
	QuotaNear       []lensMetric `json:"quotaNearUsers"`
}

type lensCoverageItem struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	Value    float64 `json:"value"`
	Unit     string  `json:"unit"`
	Excluded int64   `json:"excluded"`
	Source   string  `json:"source"`
	Drill    string  `json:"drill"`
}

type lensCompliance struct {
	Coverage []lensCoverageItem `json:"coverage"`
	Excluded []lensCoverageItem `json:"excluded"`
}

type lensChangeStory struct {
	CorrelationID string   `json:"correlationId"`
	Source        string   `json:"source"`
	OccurredAt    string   `json:"occurredAt"`
	Title         string   `json:"title"`
	Operator      string   `json:"operator"`
	Confidence    string   `json:"confidence"`
	Events        int64    `json:"events"`
	EventTypes    []string `json:"eventTypes"`
}

type lensBenchmark struct {
	Window     lensWindowJSON `json:"window"`
	Metric     string         `json:"metric"`
	Percentile *float64       `json:"percentile"`
	Cohort     struct {
		Edition  string `json:"edition"`
		SeatBand string `json:"seatBand"`
		Region   string `json:"region"`
		Tenants  int    `json:"tenants"`
	} `json:"cohort"`
	Suppressed        bool   `json:"suppressed"`
	SuppressionReason string `json:"suppressionReason,omitempty"`
}

type lensForecastPoint struct {
	Metric      string  `json:"metric"`
	HorizonDays int     `json:"horizonDays"`
	Projected   float64 `json:"projectedValue"`
	Lower       float64 `json:"lowerBound"`
	Upper       float64 `json:"upperBound"`
	Method      string  `json:"method"`
	SampleCount int64   `json:"sampleCount"`
	Estimated   bool    `json:"estimated"`
}

type lensReportSchedule struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Cadence    string   `json:"cadence"`
	Format     string   `json:"format"`
	Sections   []string `json:"sections"`
	Recipients []string `json:"recipients"`
	Enabled    bool     `json:"enabled"`
	Signed     bool     `json:"signed"`
	NextRunAt  string   `json:"nextRunAt"`
	LastRunAt  string   `json:"lastRunAt,omitempty"`
	LastStatus string   `json:"lastStatus,omitempty"`
}

type lensTeaser struct {
	Plan       string         `json:"plan"`
	Feature    string         `json:"feature"`
	Reason     string         `json:"reason"`
	Preview    map[string]any `json:"preview"`
	Locks      []string       `json:"locks"`
	UpgradeURL string         `json:"upgradeUrl"`
	Sample     bool           `json:"sample"`
}

type lensRequest struct {
	From    time.Time
	To      time.Time
	Window  string
	GroupBy string
	Domain  string
}

func (s *Server) registerAnalyticsLensRoutes(mux *http.ServeMux) {
	analytics := s.analyticsLensFeatureGate(FeatureAnalytics)
	compliance := s.analyticsLensFeatureGate(FeatureAnalyticsCompliance)
	warehouse := s.analyticsLensFeatureGate(FeatureAnalyticsWarehouse)
	benchmarks := s.analyticsLensFeatureGate(FeatureAnalyticsBenchmarks)
	mux.HandleFunc("GET /analytics/security/funnel", s.adminRequirePermission("analytics.read", analytics(s.adminLensSecurityFunnel)))
	mux.HandleFunc("GET /analytics/security/anomalies", s.adminRequirePermission("analytics.read", analytics(s.adminLensSecurityAnomalies)))
	mux.HandleFunc("GET /analytics/security/senders", s.adminRequirePermission("analytics.read", analytics(s.adminLensSecuritySenders)))
	mux.HandleFunc("GET /analytics/deliverability", s.adminRequirePermission("analytics.read", analytics(s.adminLensDeliverability)))
	mux.HandleFunc("GET /analytics/health", s.adminRequirePermission("analytics.read", analytics(s.adminLensHealth)))
	mux.HandleFunc("GET /analytics/changes", s.adminRequirePermission("analytics.read", analytics(s.adminLensChanges)))
	mux.HandleFunc("GET /analytics/cost", s.adminRequirePermission("analytics.read", analytics(s.adminLensCost)))
	mux.HandleFunc("GET /analytics/compliance/coverage", s.adminRequirePermission("analytics.read", compliance(s.adminLensCompliance)))
	mux.HandleFunc("POST /analytics/compliance/evidence-pack", s.adminRequirePermission("analytics.export", compliance(s.adminLensEvidencePack)))
	mux.HandleFunc("GET /analytics/evidence-packs/{id}/download", s.adminRequirePermission("analytics.export", compliance(s.analyticsLensEvidenceDownload)))
	mux.HandleFunc("GET /analytics/evidence-keys", s.adminRequirePermission("analytics.read", compliance(s.adminLensEvidenceKeys)))
	mux.HandleFunc("GET /analytics/reports", s.adminRequirePermission("analytics.read", warehouse(s.adminLensReports)))
	mux.HandleFunc("POST /analytics/reports", s.adminRequirePermission("analytics.manage", warehouse(s.adminLensCreateReport)))
	mux.HandleFunc("POST /analytics/export", s.adminRequirePermission("analytics.export", warehouse(s.adminLensExport)))
	mux.HandleFunc("GET /analytics/export/{id}/download", s.adminRequirePermission("analytics.export", warehouse(s.analyticsLensExportDownload)))
	mux.HandleFunc("GET /analytics/benchmarks", s.adminRequirePermission("analytics.read", benchmarks(s.adminLensBenchmarks)))
	mux.HandleFunc("POST /analytics/benchmarks/consent", s.adminRequirePermission("analytics.manage", benchmarks(s.adminLensBenchmarkConsent)))
	mux.HandleFunc("GET /analytics/forecasts", s.adminRequirePermission("analytics.read", analytics(s.adminLensForecasts)))
	mux.HandleFunc("GET /analytics/api-keys", s.adminRequirePermission("analytics.manage", warehouse(s.adminLensListAPIKeys)))
	mux.HandleFunc("POST /analytics/api-keys", s.adminRequirePermission("analytics.manage", warehouse(s.adminLensCreateAPIKey)))
	mux.HandleFunc("DELETE /analytics/api-keys/{id}", s.adminRequirePermission("analytics.manage", warehouse(s.adminLensRevokeAPIKey)))
}

// analyticsLensGate is the original base-feature wrapper. New routes use
// analyticsLensFeatureGate so the moat sub-keys are enforced in one place.
func (s *Server) analyticsLensGate(next http.HandlerFunc) http.HandlerFunc {
	return s.analyticsLensFeatureGate(FeatureAnalytics)(next)
}

type lensResponseRecorder struct {
	http.ResponseWriter
	status int
}

func (w *lensResponseRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *lensResponseRecorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}

func (s *Server) analyticsLensFeatureGate(feature string) func(http.HandlerFunc) http.HandlerFunc {
	if feature == "" {
		feature = FeatureAnalytics
	}
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			tenantID := s.lensTenant(r)
			if !s.entitled(FeatureAnalytics) {
				s.recordLensLimitHit(r, tenantID, FeatureAnalytics, "plan_required")
				s.writeAnalyticsTeaser(w, r, "plan_required")
				return
			}
			if feature != FeatureAnalytics && !s.entitled(feature) {
				s.recordLensLimitHit(r, tenantID, feature, "feature_required")
				s.writeAnalyticsTeaserForFeature(w, r, feature)
				return
			}
			allowed, reason, err := s.seatAllowsRequest(r)
			if err != nil || !allowed {
				s.recordLensLimitHit(r, tenantID, FeatureAnalytics, firstNonEmpty(reason, "unassigned"))
				s.writeAnalyticsTeaser(w, r, "plan_required")
				return
			}
			start := time.Now()
			recorder := &lensResponseRecorder{ResponseWriter: w}
			next(recorder, r)
			if r.Method == http.MethodGet && recorder.status == http.StatusOK && tenantID != "" {
				latency := time.Since(start).Milliseconds()
				s.emitAnalytics(r.Context(), analytics.Event{
					OccurredAt: time.Now().UTC(), TenantID: tenantID, EventClass: analytics.ClassReport,
					EventType: "analytics.api_call", SourceSystem: "analytics_gate",
					SourceID: "lens-api:" + newID("call"),
					Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeSuccess, ActorKind: analytics.ActorAdmin,
					FeatureKey: feature, DurationMS: intPtr(int(latency)),
					Attributes: map[string]string{
						"endpoint": r.URL.Path, "window": s.lensRequestFrom(r).Window,
						"feature": feature, "latencyMs": strconv.FormatInt(latency, 10),
					},
				})
			}
		}
	}
}

func (s *Server) recordLensLimitHit(r *http.Request, tenantID, feature, reason string) {
	if tenantID == "" {
		return
	}
	s.emitAnalytics(r.Context(), analytics.Event{
		OccurredAt: time.Now().UTC(), TenantID: tenantID, EventClass: analytics.ClassReport,
		EventType: "plan.limit_hit", SourceSystem: "analytics_gate",
		SourceID: "lens-limit:" + newID("hit"),
		Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeBlocked, ActorKind: analytics.ActorAdmin,
		FeatureKey: feature, Attributes: map[string]string{
			"feature": feature, "endpoint": r.URL.Path, "reason": reason,
		},
	})
}

func intPtr(value int) *int { return &value }

func lensFeatureLocks(feature string) []string {
	switch feature {
	case FeatureAnalyticsCompliance:
		return []string{"compliance", "evidence-packs", "legal-hold"}
	case FeatureAnalyticsBenchmarks:
		return []string{"benchmarks", "peer-cohorts"}
	case FeatureAnalyticsWarehouse:
		return []string{"reports", "export", "api-keys"}
	default:
		return []string{}
	}
}

func (s *Server) writeAnalyticsTeaser(w http.ResponseWriter, r *http.Request, reason string) {
	s.writeAnalyticsTeaserDetails(w, r, reason, "")
}

func (s *Server) writeAnalyticsTeaserForFeature(w http.ResponseWriter, r *http.Request, feature string) {
	s.writeAnalyticsTeaserDetails(w, r, "feature_required", feature)
}

func (s *Server) writeAnalyticsTeaserDetails(w http.ResponseWriter, r *http.Request, reason, feature string) {
	sess := s.requireAdminSession(r)
	tenantID := ""
	if sess != nil {
		tenantID = sess.ActiveTenantID
	}
	teaser := s.buildAnalyticsTeaser(r.Context(), tenantID, reason)
	if feature != "" {
		teaser.Feature = feature
		teaser.Locks = lensFeatureLocks(feature)
	}
	writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{
		"code": "ANALYTICS_PLAN_REQUIRED", "message": "Alt8Mail Lens is a paid analytics capability.",
		"details": map[string]any{"teaser": teaser},
	}})
}

func (s *Server) buildAnalyticsTeaser(ctx context.Context, tenantID, reason string) lensTeaser {
	upgrade := strings.TrimRight(s.cfg.LicensePortalURL, "/")
	if upgrade != "" {
		upgrade += "/upgrade?feature=analytics"
	}
	teaser := lensTeaser{
		Plan: "community", Feature: "analytics", Reason: reason,
		Locks:      []string{"security", "deliverability", "cost", "compliance", "benchmarks", "export"},
		UpgradeURL: upgrade, Sample: true,
	}
	kpis := []lensMetric{}
	if tenantID != "" && s.store != nil && s.store.DB != nil {
		from := time.Now().UTC().AddDate(0, 0, -30)
		totals := s.lensEventCounts(ctx, tenantID, from, time.Now().UTC())
		domain := ""
		_ = s.store.DB.QueryRow(ctx, `SELECT domain::text FROM public.mail_domains WHERE tenant_id=$1::uuid ORDER BY is_primary DESC, domain LIMIT 1`, tenantID).Scan(&domain)
		kpis = append(kpis,
			s.lensMetricFromCount("delivered", "Delivered", totals["mail.delivered"], "count", "analytics_events", "30d"),
			s.lensMetricFromCount("threats", "Confirmed threats", totals["security.report.reviewed"], "count", "analytics_events", "30d"),
			s.lensMetricFromCount("deferred", "Deferred mail", totals["mail.deferred"], "count", "analytics_events", "30d"),
		)
	}
	teaser.Preview = map[string]any{"window": lensWindowJSON{Kind: "relative", Value: "30d", From: time.Now().UTC().AddDate(0, 0, -30).Format(time.RFC3339), To: time.Now().UTC().Format(time.RFC3339)}, "kpis": kpis}
	return teaser
}

func (s *Server) lensMetricFromCount(id, name string, value int64, unit, rollup, window string) lensMetric {
	return lensMetric{
		ID: id, Name: name, Value: float64(value), Unit: unit, SampleCount: value,
		Source: lensSource{EventTypes: []string{id}, RollupTable: rollup, Window: window, SampleCount: value, GeneratedAt: time.Now().UTC().Format(time.RFC3339)},
	}
}

func (s *Server) lensSIEMHealth(r *http.Request, tenantID string) float64 {
	var delivered, total int64
	if err := s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FILTER (WHERE status='delivered'), count(*) FROM public.tenant_siem_deliveries WHERE tenant_id=$1::uuid
	`, tenantID).Scan(&delivered, &total); err != nil || total == 0 {
		return 0
	}
	return float64(delivered) / float64(total) * 100
}

func (s *Server) lensRequestFrom(r *http.Request) lensRequest {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("window")))
	now := time.Now().UTC()
	from := now.AddDate(0, 0, -7)
	window := "7d"
	switch value {
	case "24h":
		from, window = now.Add(-24*time.Hour), "24h"
	case "30d":
		from, window = now.AddDate(0, 0, -30), "30d"
	case "90d":
		from, window = now.AddDate(0, 0, -90), "90d"
	case "13m":
		from, window = now.AddDate(0, -13, 0), "13m"
	case "custom":
		if parsed, err := time.Parse(time.RFC3339, r.URL.Query().Get("from")); err == nil {
			from = parsed
			window = "custom"
		}
	}
	if toRaw := r.URL.Query().Get("to"); toRaw != "" {
		if parsed, err := time.Parse(time.RFC3339, toRaw); err == nil {
			now = parsed
		}
	}
	group := strings.TrimSpace(r.URL.Query().Get("group_by"))
	if group == "" {
		group = "domain"
	}
	return lensRequest{From: from, To: now, Window: window, GroupBy: group, Domain: strings.TrimSpace(r.URL.Query().Get("domain"))}
}

func (l lensRequest) JSON() lensWindowJSON {
	return lensWindowJSON{Kind: "relative", Value: l.Window, From: l.From.Format(time.RFC3339), To: l.To.Format(time.RFC3339)}
}

func (s *Server) lensTenant(r *http.Request) string {
	sess := s.requireAdminSession(r)
	if sess == nil {
		return ""
	}
	return sess.ActiveTenantID
}

func (s *Server) lensEventCounts(ctx context.Context, tenantID string, from, to time.Time) map[string]int64 {
	counts := map[string]int64{}
	if s.store == nil || s.store.DB == nil || tenantID == "" {
		return counts
	}
	// Warm path: daily rollups. Fall back to raw events until the first
	// rollup exists (fresh install, backfill, or a very narrow window).
	rows, err := s.store.DB.Query(ctx, `
		SELECT event_type, COALESCE(sum(count),0)::bigint
		FROM public.analytics_daily
		WHERE tenant_id=$1::uuid AND bucket_start >= $2::date AND bucket_start <= $3::date
		GROUP BY event_type
	`, tenantID, from, to)
	if err == nil {
		for rows.Next() {
			var eventType string
			var count int64
			if rows.Scan(&eventType, &count) == nil {
				counts[eventType] = count
			}
		}
		rows.Close()
		if len(counts) > 0 {
			return counts
		}
	}
	rows, err = s.store.DB.Query(ctx, `
		SELECT event_type, count(*)::bigint
		FROM public.analytics_events
		WHERE tenant_id=$1::uuid AND occurred_at >= $2 AND occurred_at < $3
		GROUP BY event_type
	`, tenantID, from, to)
	if err != nil {
		return counts
	}
	defer rows.Close()
	for rows.Next() {
		var eventType string
		var count int64
		if rows.Scan(&eventType, &count) == nil {
			counts[eventType] = count
		}
	}
	return counts
}

func (s *Server) lensEventCountsByDomain(ctx context.Context, tenantID string, from, to time.Time) map[string]map[string]int64 {
	result := map[string]map[string]int64{}
	if s.store == nil || s.store.DB == nil || tenantID == "" {
		return result
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT COALESCE(dims->>'domain',''), event_type, COALESCE(sum(count),0)::bigint
		FROM public.analytics_daily
		WHERE tenant_id=$1::uuid AND bucket_start >= $2::date AND bucket_start <= $3::date
		GROUP BY 1, 2
	`, tenantID, from, to)
	if err == nil {
		for rows.Next() {
			var domain, eventType string
			var count int64
			if rows.Scan(&domain, &eventType, &count) == nil {
				if result[domain] == nil {
					result[domain] = map[string]int64{}
				}
				result[domain][eventType] += count
			}
		}
		rows.Close()
		if len(result) > 0 {
			return result
		}
	}
	rows, err = s.store.DB.Query(ctx, `
		SELECT COALESCE(domain::text,''), event_type, count(*)::bigint
		FROM public.analytics_events
		WHERE tenant_id=$1::uuid AND occurred_at >= $2 AND occurred_at < $3
		GROUP BY 1, 2
	`, tenantID, from, to)
	if err != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var domain, eventType string
		var count int64
		if rows.Scan(&domain, &eventType, &count) != nil {
			continue
		}
		if result[domain] == nil {
			result[domain] = map[string]int64{}
		}
		result[domain][eventType] += count
	}
	return result
}

func (s *Server) adminLensSecurityFunnel(w http.ResponseWriter, r *http.Request) {
	tenantID := s.lensTenant(r)
	req := s.lensRequestFrom(r)
	totals := s.lensEventCounts(r.Context(), tenantID, req.From, req.To)
	inbound := totals["mail.delivered"]
	reported := totals["security.report.created"]
	confirmed := totals["security.report.reviewed"]
	blocked := totals["security.block.added"]
	contained := blocked
	stages := []lensStage{
		lensStage{ID: "delivered", Label: "Inbound delivered", Count: inbound},
		lensStage{ID: "reported", Label: "User reported", Count: reported},
		lensStage{ID: "confirmed", Label: "Confirmed", Count: confirmed},
		lensStage{ID: "blocked", Label: "Blocked", Count: blocked},
		lensStage{ID: "contained", Label: "Contained", Count: contained},
	}
	for i := range stages {
		if i > 0 && stages[i-1].Count > 0 {
			stages[i].RateFromPrevious = float64(stages[i].Count) / float64(stages[i-1].Count)
		}
		if stages[0].Count > 0 {
			stages[i].RateFromStart = float64(stages[i].Count) / float64(stages[0].Count)
		}
	}
	ratio := 0.0
	if inbound > 0 {
		ratio = float64(confirmed) / float64(inbound) * 10000
	}
	ttdP50, ttdP95, ttdSample := s.lensDurationPercentiles(r.Context(), tenantID, req.From, req.To, true)
	ttcP50, ttcP95, ttcSample := s.lensDurationPercentiles(r.Context(), tenantID, req.From, req.To, false)
	kpis := []lensMetric{
		s.lensMetricFromCount("S2", "Threat ratio / 10k", int64(math.Round(ratio)), "ratio", "analytics_hourly", req.Window),
		{ID: "S3-p50", Name: "Time to detect · p50", Value: ttdP50, Unit: "minutes", SampleCount: ttdSample, Source: lensSource{EventTypes: []string{"security.report.created", "mail.delivered"}, RollupTable: "analytics_events", Window: req.Window, SampleCount: ttdSample, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}},
		{ID: "S3-p95", Name: "Time to detect · p95", Value: ttdP95, Unit: "minutes", SampleCount: ttdSample, Source: lensSource{EventTypes: []string{"security.report.created", "mail.delivered"}, RollupTable: "analytics_events", Window: req.Window, SampleCount: ttdSample, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}},
		{ID: "S4-p50", Name: "Time to contain · p50", Value: ttcP50, Unit: "minutes", SampleCount: ttcSample, Source: lensSource{EventTypes: []string{"security.report.created", "security.block.added"}, RollupTable: "analytics_events", Window: req.Window, SampleCount: ttcSample, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}},
		{ID: "S4-p95", Name: "Time to contain · p95", Value: ttcP95, Unit: "minutes", SampleCount: ttcSample, Source: lensSource{EventTypes: []string{"security.report.created", "security.block.added"}, RollupTable: "analytics_events", Window: req.Window, SampleCount: ttcSample, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}},
		s.lensMetricFromCount("S1-confirmed", "Confirmed threats", confirmed, "count", "analytics_events", req.Window),
		s.lensMetricFromCount("S1-blocked", "Blocked senders", blocked, "count", "analytics_events", req.Window),
	}
	alerts := s.lensSecurityAlerts(r.Context(), tenantID, req)
	dlpHits := totals["security.dlp.hit"] + totals["mail.dlp_blocked"]
	dlpEfficacy := 0.0
	if dlpHits > 0 {
		dlpEfficacy = float64(totals["mail.dlp_blocked"]) / float64(dlpHits) * 100
	}
	siemHealth := s.lensSIEMHealth(r, tenantID)
	writeJSON(w, http.StatusOK, map[string]any{
		"window": req.JSON(), "stages": stages, "kpis": kpis, "alerts": alerts,
		"blocklistHits": s.lensMetricFromCount("S9", "Blocklist hits", totals["security.block.added"]+totals["mail.blocked"], "count", "analytics_events", req.Window),
		"dlpEfficacy":   dlpEfficacy, "siemHealth": siemHealth,
		"sourceTooltip": lensSource{EventTypes: []string{"mail.delivered", "security.report.created", "security.report.reviewed", "security.block.added", "mail.dlp_blocked"}, RollupTable: "analytics_events", Window: req.Window, SampleCount: inbound, GeneratedAt: time.Now().UTC().Format(time.RFC3339)},
	})
}

func (s *Server) lensDurationPercentiles(ctx context.Context, tenantID string, from, to time.Time, detect bool) (float64, float64, int64) {
	if s.store == nil || s.store.DB == nil {
		return 0, 0, 0
	}
	var p50, p95 *float64
	var sample int64
	var err error
	if detect {
		err = s.store.DB.QueryRow(ctx, `
			SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (r.created_at - e.occurred_at))/60.0),
			       percentile_cont(0.95) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (r.created_at - e.occurred_at))/60.0),
			       count(*)
			FROM public.security_reports r
			JOIN public.analytics_events e ON e.tenant_id=r.tenant_id AND e.message_id=r.message_id AND e.event_type='mail.delivered'
			WHERE r.tenant_id=$1::uuid AND r.created_at >= $2 AND r.created_at < $3
		`, tenantID, from, to).Scan(&p50, &p95, &sample)
	} else {
		err = s.store.DB.QueryRow(ctx, `
			SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (b.t - r.created_at))/60.0),
			       percentile_cont(0.95) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (b.t - r.created_at))/60.0),
			       count(*)
			FROM public.security_reports r
			JOIN LATERAL (
				SELECT min(occurred_at) AS t FROM public.analytics_events
				WHERE tenant_id=r.tenant_id AND event_type='security.block.added' AND occurred_at >= r.created_at
			) b ON b.t IS NOT NULL
			WHERE r.tenant_id=$1::uuid AND r.created_at >= $2 AND r.created_at < $3
		`, tenantID, from, to).Scan(&p50, &p95, &sample)
	}
	if err != nil || p50 == nil {
		return 0, 0, sample
	}
	value95 := 0.0
	if p95 != nil {
		value95 = *p95
	}
	return *p50, value95, sample
}

func (s *Server) lensSecurityAlerts(ctx context.Context, tenantID string, req lensRequest) []lensAlert {
	alerts := []lensAlert{}
	if s.store == nil || s.store.DB == nil {
		return alerts
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT date_trunc('day', occurred_at)::date, count(*)::bigint
		FROM public.analytics_events
		WHERE tenant_id=$1::uuid AND event_class='admin' AND occurred_at >= now()-interval '28 days'
		GROUP BY 1 ORDER BY 1
	`, tenantID)
	if err != nil {
		return alerts
	}
	defer rows.Close()
	values := map[string]int64{}
	for rows.Next() {
		var day time.Time
		var count int64
		if rows.Scan(&day, &count) == nil {
			values[day.UTC().Format("2006-01-02")] = count
		}
	}
	today := time.Now().UTC().Format("2006-01-02")
	var sum, days int64
	for day, count := range values {
		if day == today {
			continue
		}
		sum += count
		days++
	}
	if days > 0 {
		average := float64(sum) / float64(days)
		if current := float64(values[today]); current >= 5 && current > average*3 {
			alerts = append(alerts, lensAlert{
				ID: "admin-anomaly", Severity: "high", Title: "Admin action rate is unusually high",
				Summary: fmt.Sprintf("%s actions today vs %.1f/day baseline", strconv.FormatInt(int64(current), 10), average),
				At:      time.Now().UTC().Format(time.RFC3339), MetricID: "S8", Status: "open", Drill: "audit",
			})
		}
	}
	return alerts
}

func (s *Server) adminLensSecurityAnomalies(w http.ResponseWriter, r *http.Request) {
	req := s.lensRequestFrom(r)
	alerts := s.lensSecurityAlerts(r.Context(), s.lensTenant(r), req)
	writeJSON(w, http.StatusOK, map[string]any{"window": req.JSON(), "alerts": alerts})
}

func (s *Server) adminLensSecuritySenders(w http.ResponseWriter, r *http.Request) {
	tenantID := s.lensTenant(r)
	req := s.lensRequestFrom(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT sender_domain::text, count(*)::bigint,
		       count(*) FILTER (WHERE status='confirmed')::bigint,
		       count(*) FILTER (WHERE status='dismissed')::bigint
		FROM public.security_reports
		WHERE tenant_id=$1::uuid AND created_at >= $2 AND created_at < $3
		GROUP BY 1 ORDER BY 2 DESC LIMIT 25
	`, tenantID, req.From, req.To)
	senders := []lensSender{}
	if err == nil {
		defer rows.Close()
		blocked := s.lensEventCounts(r.Context(), tenantID, req.From, req.To)["security.block.added"]
		for rows.Next() {
			var domain string
			var reports, confirmed, dismissed int64
			if rows.Scan(&domain, &reports, &confirmed, &dismissed) != nil {
				continue
			}
			senders = append(senders, lensSender{
				SenderDomain: domain, Reports: reports, Confirmed: confirmed,
				Blocks: blocked, ReportRate: float64(reports) * 10000 / 1000,
				TrustScore: math.Min(100, float64(reports)*10),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"window": req.JSON(), "senders": senders})
}

func (s *Server) adminLensDeliverability(w http.ResponseWriter, r *http.Request) {
	tenantID := s.lensTenant(r)
	req := s.lensRequestFrom(r)
	totals := s.lensEventCounts(r.Context(), tenantID, req.From, req.To)
	accepted := totals["mail.delivered"] + totals["mail.deferred"] + totals["mail.bounced"] + totals["mail.rejected"]
	delivered := totals["mail.delivered"]
	rate := 0.0
	if accepted > 0 {
		rate = float64(delivered) / float64(accepted) * 100
	}
	rows := []lensScorecardRow{}
	byDomain := s.lensEventCountsByDomain(r.Context(), tenantID, req.From, req.To)
	for domain, counts := range byDomain {
		domainDelivered := counts["mail.delivered"]
		domainAccepted := domainDelivered + counts["mail.deferred"] + counts["mail.bounced"] + counts["mail.rejected"]
		domainRate := 0.0
		if domainAccepted > 0 {
			domainRate = float64(domainDelivered) / float64(domainAccepted) * 100
		}
		rows = append(rows, lensScorecardRow{
			Domain: domain, Delivered: domainDelivered, Deferred: counts["mail.deferred"],
			Bounced: counts["mail.bounced"], Rejected: counts["mail.rejected"], DeliveryRate: domainRate,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Delivered > rows[j].Delivered })
	if len(rows) > 10 {
		rows = rows[:10]
	}
	queue := s.lensQueue(r.Context(), tenantID, req.From, req.To)
	authHealth := s.lensAuthHealth(r.Context(), tenantID)
	writeJSON(w, http.StatusOK, map[string]any{
		"window": req.JSON(), "deliveryRate": rate, "accepted": accepted, "delivered": delivered,
		"deferred": totals["mail.deferred"], "bounced": totals["mail.bounced"], "rejected": totals["mail.rejected"],
		"scorecard": rows, "queue": queue, "authHealth": authHealth,
		"blocklistHits": s.lensMetricFromCount("O4", "Blocklist hits", totals["mail.blocked"]+totals["mail.rejected"], "count", "analytics_events", "7d"),
		"outboundCaps":  s.lensMetricFromCount("O8", "Outbound cap hits", s.lensOutboundCapHits(r.Context(), tenantID, req.From, req.To), "count", "analytics_events", "7d"),
	})
}

func (s *Server) lensOutboundCapHits(ctx context.Context, tenantID string, from, to time.Time) int64 {
	var count int64
	_ = s.store.DB.QueryRow(ctx, `
		SELECT count(*) FROM public.analytics_events
		WHERE tenant_id=$1::uuid AND event_type='mail.rejected' AND occurred_at >= $2 AND occurred_at < $3
		  AND COALESCE(attributes->>'reasonCode','') ILIKE '%cap%'
	`, tenantID, from, to).Scan(&count)
	return count
}

func (s *Server) lensQueue(ctx context.Context, tenantID string, from, to time.Time) lensQueue {
	var queue lensQueue
	_ = s.store.DB.QueryRow(ctx, `
		SELECT count(*)::bigint, count(DISTINCT queue_id)::bigint,
		       COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY duration_ms),0)::float8 / 60000.0,
		       COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms),0)::float8 / 60000.0,
		       COALESCE(max(duration_ms),0)::float8 / 60000.0
		FROM public.analytics_events
		WHERE tenant_id=$1::uuid AND event_type='mail.deferred' AND occurred_at >= $2 AND occurred_at < $3
	`, tenantID, from, to).Scan(&queue.Depth, &queue.Distinct, &queue.P50AgeMin, &queue.P95AgeMin, &queue.OldestAgeMin)
	return queue
}

func (s *Server) lensAuthHealth(ctx context.Context, tenantID string) []lensMetric {
	metrics := []lensMetric{}
	var total, mx, spf, dkim, dmarc int64
	err := s.store.DB.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE mx_verified),
		       count(*) FILTER (WHERE spf_verified),
		       count(*) FILTER (WHERE dkim_verified),
		       count(*) FILTER (WHERE dmarc_verified)
		FROM public.mail_domains WHERE tenant_id=$1::uuid
	`, tenantID).Scan(&total, &mx, &spf, &dkim, &dmarc)
	if err != nil {
		return metrics
	}
	percent := func(value int64) float64 {
		if total == 0 {
			return 0
		}
		return float64(value) / float64(total) * 100
	}
	for _, item := range []struct {
		id, label string
		value     int64
	}{{"O3-mx", "MX verified", mx}, {"O3-spf", "SPF verified", spf}, {"O3-dkim", "DKIM verified", dkim}, {"O3-dmarc", "DMARC verified", dmarc}} {
		metrics = append(metrics, lensMetric{ID: item.id, Name: item.label, Value: percent(item.value), Unit: "percent", SampleCount: total, Source: lensSource{EventTypes: []string{"mail_domains"}, RollupTable: "mail_domains", Window: "current", SampleCount: total, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}})
	}
	return metrics
}

func (s *Server) adminLensHealth(w http.ResponseWriter, r *http.Request) {
	tenantID := s.lensTenant(r)
	req := s.lensRequestFrom(r)
	metrics := []lensMetric{}
	var samples, addonEvents, addonFailed int64
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM public.analytics_events WHERE tenant_id=$1::uuid AND event_type='host.storage_sample' AND occurred_at >= $2`, tenantID, req.From).Scan(&samples)
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE Event_type='addon.event'), count(*) FILTER (WHERE event_type='addon.failed') FROM public.analytics_events WHERE tenant_id=$1::uuid AND occurred_at >= $2`, tenantID, req.From).Scan(&addonEvents, &addonFailed)
	_ = addonEvents
	var workerEvents int64
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM public.analytics_events WHERE tenant_id=$1::uuid AND event_type='ops.worker' AND occurred_at >= $2`, tenantID, req.From).Scan(&workerEvents)
	metrics = append(metrics,
		lensMetric{ID: "O7", Name: "Add-on failures", Value: float64(addonFailed), Unit: "count", SampleCount: addonFailed, Source: lensSource{EventTypes: []string{"addon.failed"}, RollupTable: "analytics_events", Window: req.Window, SampleCount: addonFailed, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}},
		lensMetric{ID: "O5", Name: "Worker health observations", Value: float64(workerEvents), Unit: "count", SampleCount: workerEvents, Source: lensSource{EventTypes: []string{"ops.worker"}, RollupTable: "analytics_events", Window: req.Window, SampleCount: workerEvents, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}},
	)
	var used, total int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT COALESCE((attributes->>'usedBytes')::bigint,0), COALESCE((attributes->>'totalBytes')::bigint,0)
		FROM public.analytics_events
		WHERE tenant_id=$1::uuid AND event_type='host.storage_sample'
		ORDER BY occurred_at DESC LIMIT 1
	`, tenantID).Scan(&used, &total)
	headroom := 0.0
	if total > 0 {
		headroom = float64(total-used) / float64(total) * 100
	}
	metrics = append(metrics, lensMetric{ID: "O6", Name: "Storage headroom", Value: headroom, Unit: "percent", SampleCount: samples, Estimated: true, Source: lensSource{EventTypes: []string{"host.storage_sample"}, RollupTable: "analytics_events", Window: "latest", SampleCount: samples, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}})
	writeJSON(w, http.StatusOK, map[string]any{"window": req.JSON(), "metrics": metrics, "workers": []lensMetric{}, "resources": []lensMetric{}, "addons": metrics})
}

func (s *Server) adminLensChanges(w http.ResponseWriter, r *http.Request) {
	tenantID := s.lensTenant(r)
	req := s.lensRequestFrom(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT COALESCE(correlation_id::text,''), COALESCE(correlation_source,''),
		       min(occurred_at), count(*)::bigint, array_agg(DISTINCT event_type),
		       COALESCE(actor_email_hash,'')
		FROM public.analytics_events
		WHERE tenant_id=$1::uuid AND event_class='host' AND occurred_at >= $2 AND occurred_at < $3
		GROUP BY correlation_id, correlation_source, actor_email_hash
		ORDER BY min(occurred_at) DESC LIMIT 25
	`, tenantID, req.From, req.To)
	stories := []lensChangeStory{}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var correlationID, source, actor string
			var at time.Time
			var count int64
			var types []string
			if rows.Scan(&correlationID, &source, &at, &count, &types, &actor) != nil {
				continue
			}
			confidence := "exact"
			if correlationID == "" {
				confidence = "temporal"
			}
			stories = append(stories, lensChangeStory{
				CorrelationID: correlationID, Source: source, OccurredAt: at.Format(time.RFC3339),
				Title: "Control-plane change", Operator: actor, Confidence: confidence,
				Events: count, EventTypes: types,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"window": req.JSON(), "stories": stories})
}
