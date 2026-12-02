package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
)

func int64Ptr(value int64) *int64 { return &value }

func (s *Server) adminLensReports(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, name, cadence, format, sections, recipients, enabled, signed,
		       next_run_at, last_run_at, last_status
		FROM public.analytics_report_schedules WHERE tenant_id=$1::uuid ORDER BY created_at DESC
	`, sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "REPORTS", "Could not load Lens reports")
		return
	}
	defer rows.Close()
	reports := []lensReportSchedule{}
	for rows.Next() {
		var item lensReportSchedule
		var next time.Time
		var last *time.Time
		if err := rows.Scan(&item.ID, &item.Name, &item.Cadence, &item.Format, &item.Sections,
			&item.Recipients, &item.Enabled, &item.Signed, &next, &last, &item.LastStatus); err != nil {
			continue
		}
		item.NextRunAt = next.UTC().Format(time.RFC3339)
		if last != nil {
			item.LastRunAt = last.UTC().Format(time.RFC3339)
		}
		reports = append(reports, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

func (s *Server) adminLensCreateReport(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Name       string   `json:"name"`
		Cadence    string   `json:"cadence"`
		Format     string   `json:"format"`
		Sections   []string `json:"sections"`
		Recipients []string `json:"recipients"`
		Signed     bool     `json:"signed"`
	}
	if err := decodeJSON(w, r, &body, 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "NAME", "Enter a report name")
		return
	}
	if body.Cadence != "daily" && body.Cadence != "weekly" && body.Cadence != "monthly" {
		body.Cadence = "weekly"
	}
	if body.Format != "json" {
		body.Format = "csv"
	}
	if len(body.Recipients) == 0 {
		writeError(w, http.StatusBadRequest, "RECIPIENTS", "Add at least one recipient")
		return
	}
	validSections := map[string]bool{"security": true, "deliverability": true, "cost": true, "compliance": true}
	sections := []string{}
	for _, section := range body.Sections {
		section = strings.ToLower(strings.TrimSpace(section))
		if validSections[section] {
			sections = append(sections, section)
		}
	}
	if len(sections) == 0 {
		sections = []string{"security", "deliverability", "cost", "compliance"}
	}
	next := time.Now().UTC().AddDate(0, 0, 1)
	if body.Cadence == "weekly" {
		next = time.Now().UTC().AddDate(0, 0, 7)
	} else if body.Cadence == "monthly" {
		next = time.Now().UTC().AddDate(0, 1, 0)
	}
	id := newID("lensreport")
	_, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.analytics_report_schedules
		  (id, tenant_id, name, cadence, format, sections, recipients, enabled, signed, next_run_at, created_by)
		VALUES ($1,$2::uuid,$3,$4,$5,$6,$7,true,$8,$9,$10)
	`, id, sess.ActiveTenantID, body.Name, body.Cadence, body.Format, sections, body.Recipients, body.Signed, next, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "REPORTS", "Could not save the Lens report")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.report_schedule", id, "Created a Lens report schedule", map[string]any{"cadence": body.Cadence})
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": id, "nextRunAt": next.Format(time.RFC3339)})
}

func (s *Server) adminLensExport(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Dataset string `json:"dataset"`
		Format  string `json:"format"`
		Window  string `json:"window"`
	}
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	if body.Dataset == "" {
		body.Dataset = "all"
	}
	if body.Format != "json" {
		body.Format = "csv"
	}
	req := s.lensRequestFrom(r)
	if body.Window != "" {
		r2 := r.Clone(r.Context())
		query := r2.URL.Query()
		query.Set("window", body.Window)
		r2.URL.RawQuery = query.Encode()
		req = s.lensRequestFrom(r2)
	}
	content, rows, err := s.buildLensExport(r.Context(), sess.ActiveTenantID, body.Dataset, body.Format, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "EXPORT", err.Error())
		return
	}
	if len(content) > 20<<20 {
		writeError(w, http.StatusRequestEntityTooLarge, "ANALYTICS_EXPORT_TOO_LARGE", "This export is too large; narrow the window")
		return
	}
	sum := sha256.Sum256(content)
	digest := hex.EncodeToString(sum[:])
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey != "" {
		var existingID string
		var existingRows int64
		if findErr := s.store.DB.QueryRow(r.Context(), `
			SELECT id, row_count FROM public.analytics_export_jobs
			WHERE tenant_id=$1::uuid AND filters->>'idempotencyKey'=$2
			  AND status='ready' AND expires_at > now()
			ORDER BY created_at DESC LIMIT 1
		`, sess.ActiveTenantID, idempotencyKey).Scan(&existingID, &existingRows); findErr == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"id": existingID, "dataset": body.Dataset, "format": body.Format, "rows": existingRows,
				"bytes": len(content), "sha256": digest, "reused": true,
				"downloadUrl": "/admin/api/analytics/export/" + existingID + "/download",
			})
			return
		}
	}
	filters, _ := json.Marshal(map[string]string{"window": req.Window, "idempotencyKey": idempotencyKey})
	id := newID("lenexport")
	_, err = s.store.DB.Exec(r.Context(), `
		INSERT INTO public.analytics_export_jobs
		  (id, tenant_id, dataset, format, status, filters, row_count, bytes, sha256, content, created_by, expires_at)
		VALUES ($1,$2::uuid,$3,$4,'ready',$5::jsonb,$6,$7,$8,$9,$10,now()+interval '7 days')
	`, id, sess.ActiveTenantID, body.Dataset, body.Format, string(filters), rows, len(content), digest, content, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT", "Could not store the export")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.export", id, "Created a Lens export", map[string]any{"dataset": body.Dataset, "format": body.Format})
	s.emitAnalytics(r.Context(), analytics.Event{
		OccurredAt: time.Now().UTC(), TenantID: sess.ActiveTenantID, EventClass: analytics.ClassReport,
		EventType: "analytics.export", SourceSystem: "analytics_export",
		SourceID: "lens-export:" + id + ":queued",
		Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeSuccess, ActorKind: analytics.ActorAdmin,
		FeatureKey: FeatureAnalyticsWarehouse, Bytes: int64Ptr(int64(len(content))),
		Attributes: map[string]string{"dataset": body.Dataset, "format": body.Format, "status": "queued",
			"rows": strconv.FormatInt(rows, 10), "bytes": strconv.Itoa(len(content))},
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": id, "dataset": body.Dataset, "format": body.Format, "rows": rows,
		"bytes": len(content), "sha256": digest,
		"downloadUrl": "/admin/api/analytics/export/" + id + "/download",
	})
}

func (s *Server) analyticsLensExportDownload(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id := strings.TrimSpace(r.PathValue("id"))
	var content []byte
	var format, sha, dataset string
	err := s.store.DB.QueryRow(r.Context(), `
		SELECT content, format, sha256, dataset FROM public.analytics_export_jobs
		WHERE id=$1 AND tenant_id=$2::uuid AND status='ready' AND expires_at > now()
	`, id, sess.ActiveTenantID).Scan(&content, &format, &sha, &dataset)
	if err != nil {
		writeError(w, http.StatusNotFound, "EXPORT_NOT_FOUND", "Export not found or expired")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="alt8mail-lens-`+id+`.`+format+`"`)
	w.Header().Set("X-Alt8Mail-SHA256", sha)
	_, _ = w.Write(content)
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.export_download", id, "Downloaded a Lens export", map[string]any{"dataset": dataset, "format": format})
	s.emitAnalytics(r.Context(), analytics.Event{
		OccurredAt: time.Now().UTC(), TenantID: sess.ActiveTenantID, EventClass: analytics.ClassReport,
		EventType: "analytics.export", SourceSystem: "analytics_export",
		SourceID: "lens-export:" + id + ":downloaded",
		Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeSuccess, ActorKind: analytics.ActorAdmin,
		FeatureKey: FeatureAnalyticsWarehouse, Bytes: int64Ptr(int64(len(content))),
		Attributes: map[string]string{"dataset": dataset, "format": format, "status": "downloaded",
			"bytes": strconv.Itoa(len(content)), "sha256": sha},
	})
}

func (s *Server) buildLensExport(ctx context.Context, tenantID, dataset, format string, req lensRequest) ([]byte, int64, error) {
	payload := map[string]any{}
	switch dataset {
	case "security", "all":
		payload["security"] = s.lensEventCounts(ctx, tenantID, req.From, req.To)
		if dataset == "security" {
			break
		}
		fallthrough
	case "deliverability":
		payload["deliverability"] = s.lensEventCountsByDomain(ctx, tenantID, req.From, req.To)
		if dataset == "deliverability" {
			break
		}
		fallthrough
	case "cost":
		payload["cost"] = s.buildLensCostFromRequest(ctx, tenantID, req)
		if dataset == "cost" {
			break
		}
		fallthrough
	case "compliance":
		payload["compliance"] = s.buildLensComplianceForExport(ctx, tenantID, req)
	default:
		return nil, 0, fmt.Errorf("unknown export dataset")
	}
	payload["window"] = req.JSON()
	payload["generatedAt"] = time.Now().UTC().Format(time.RFC3339)
	if format == "json" {
		content, err := json.MarshalIndent(payload, "", "  ")
		return content, 1, err
	}
	var buffer strings.Builder
	writer := csv.NewWriter(&buffer)
	_ = writer.Write([]string{"section", "key", "value"})
	rows := int64(0)
	for section, value := range payload {
		switch typed := value.(type) {
		case map[string]int64:
			for key, count := range typed {
				_ = writer.Write([]string{section, key, strconv.FormatInt(count, 10)})
				rows++
			}
		case map[string]map[string]int64:
			for domain, counts := range typed {
				for eventType, count := range counts {
					_ = writer.Write([]string{section, domain + "." + eventType, strconv.FormatInt(count, 10)})
					rows++
				}
			}
		default:
			raw, _ := json.Marshal(value)
			_ = writer.Write([]string{section, "summary", string(raw)})
			rows++
		}
	}
	writer.Flush()
	return []byte(buffer.String()), rows, writer.Error()
}

func (s *Server) buildLensCostFromRequest(ctx context.Context, tenantID string, req lensRequest) lensCost {
	r := &http.Request{}
	r = r.WithContext(ctx)
	return s.buildLensCost(r, tenantID, req)
}

func (s *Server) buildLensComplianceForExport(ctx context.Context, tenantID string, req lensRequest) lensCompliance {
	r := &http.Request{}
	r = r.WithContext(ctx)
	return s.buildLensCompliance(r, tenantID, req)
}

func (s *Server) adminLensBenchmarks(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	metric := strings.TrimSpace(r.URL.Query().Get("metric"))
	if metric == "" {
		metric = "mail_volume"
	}
	req := s.lensRequestFrom(r)
	var enabled bool
	_ = s.store.DB.QueryRow(r.Context(), `SELECT enabled FROM public.analytics_benchmark_consent WHERE tenant_id=$1::uuid`, sess.ActiveTenantID).Scan(&enabled)
	if !enabled {
		writeJSON(w, http.StatusOK, map[string]any{
			"window": req.JSON(), "metric": metric, "percentile": nil,
			"cohort":     map[string]any{"edition": "enterprise", "seatBand": "all", "region": "all", "tenants": 0},
			"suppressed": true, "suppressionReason": "opt_in_required",
		})
		return
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT tenant_id::text,
		       CASE $2
		         WHEN 'threat_ratio' THEN COALESCE(sum(count) FILTER (WHERE event_type='security.report.reviewed'),0)::float8
		                                  / NULLIF(sum(count) FILTER (WHERE event_type='mail.delivered'),0) * 10000
		         WHEN 'ai_spend' THEN COALESCE(sum(cost_micros_sum),0)::float8
		         WHEN 'mail_volume' THEN COALESCE(sum(count) FILTER (WHERE event_type='mail.delivered'),0)::float8
		         ELSE COALESCE(sum(count) FILTER (WHERE event_type='mail.delivered'),0)::float8
		       END
		FROM public.analytics_daily
		WHERE bucket_start >= $1
		GROUP BY tenant_id
	`, req.From, metric)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "BENCHMARK", "Could not compute the benchmark")
		return
	}
	defer rows.Close()
	values := []float64{}
	current := 0.0
	for rows.Next() {
		var tenant string
		var value *float64
		if rows.Scan(&tenant, &value) == nil && value != nil {
			values = append(values, *value)
			if tenant == sess.ActiveTenantID {
				current = *value
			}
		}
	}
	cohortSize := len(values)
	if cohortSize < 20 {
		writeJSON(w, http.StatusOK, map[string]any{
			"window": req.JSON(), "metric": metric, "percentile": nil,
			"cohort":     map[string]any{"edition": "enterprise", "seatBand": "all", "region": "all", "tenants": cohortSize},
			"suppressed": true, "suppressionReason": "cohort_too_small",
		})
		return
	}
	sort.Float64s(values)
	position := sort.Search(len(values), func(i int) bool { return values[i] >= current })
	percentile := float64(position) / float64(len(values)-1) * 100
	writeJSON(w, http.StatusOK, map[string]any{
		"window": req.JSON(), "metric": metric, "percentile": math.Round(percentile),
		"cohort":     map[string]any{"edition": "enterprise", "seatBand": "all", "region": "all", "tenants": cohortSize},
		"suppressed": false,
	})
}

func (s *Server) adminLensBenchmarkConsent(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body, 16*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	_, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.analytics_benchmark_consent (tenant_id, enabled, updated_at, updated_by)
		VALUES ($1::uuid,$2,now(),$3)
		ON CONFLICT (tenant_id) DO UPDATE SET enabled=EXCLUDED.enabled, updated_at=now(), updated_by=EXCLUDED.updated_by
	`, sess.ActiveTenantID, body.Enabled, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "BENCHMARK", "Could not save benchmark consent")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.benchmark_consent", sess.ActiveTenantID, "Changed Lens benchmark consent", map[string]any{"enabled": body.Enabled})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": body.Enabled})
}

func linearForecast(points []lensSeriesPoint) (float64, float64, float64, bool) {
	if len(points) < 3 {
		return 0, 0, 0, false
	}
	var sumX, sumY, sumXY, sumXX float64
	for i, point := range points {
		x := float64(i)
		sumX += x
		sumY += point.Value
		sumXY += x * point.Value
		sumXX += x * x
	}
	n := float64(len(points))
	denom := n*sumXX - sumX*sumX
	if denom == 0 {
		return 0, 0, 0, false
	}
	slope := (n*sumXY - sumX*sumY) / denom
	intercept := (sumY - slope*sumX) / n
	last := float64(len(points) - 1)
	project := func(days int) float64 {
		value := intercept + slope*(last+float64(days))
		if value < 0 {
			return 0
		}
		return value
	}
	return project(30), project(90), slope, true
}

func (s *Server) adminLensForecasts(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	metric := strings.TrimSpace(r.URL.Query().Get("metric"))
	if metric == "" {
		metric = "mail.delivered"
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT bucket_start::text, COALESCE(sum(count),0)::float8
		FROM public.analytics_daily
		WHERE tenant_id=$1::uuid AND event_type=$2 AND bucket_start >= current_date - 90
		GROUP BY 1 ORDER BY 1
	`, sess.ActiveTenantID, metric)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "FORECAST", "Could not load the forecast")
		return
	}
	defer rows.Close()
	points := []lensSeriesPoint{}
	for rows.Next() {
		var day string
		var value float64
		if rows.Scan(&day, &value) == nil {
			points = append(points, lensSeriesPoint{Label: day, Value: value})
		}
	}
	thirty, ninety, slope, ok := linearForecast(points)
	response := []lensForecastPoint{}
	if ok {
		for _, item := range []struct {
			horizon int
			value   float64
		}{{30, thirty}, {90, ninety}} {
			buffer := math.Abs(slope) * 5
			response = append(response, lensForecastPoint{
				Metric: metric, HorizonDays: item.horizon, Projected: math.Round(item.value),
				Lower: math.Max(0, math.Round(item.value-buffer)), Upper: math.Round(item.value + buffer),
				Method: "linear", SampleCount: int64(len(points)), Estimated: true,
			})
		}
	}
	accuracy := s.evaluateLensForecasts(r, sess.ActiveTenantID, metric)
	if ok {
		for _, point := range response {
			_, _ = s.store.DB.Exec(r.Context(), `
				INSERT INTO public.analytics_forecast_snapshots
				  (id, tenant_id, metric_key, horizon_days, projected_value, lower_bound, upper_bound, sample_count, method)
				VALUES ($1,$2::uuid,$3,$4,$5,$6,$7,$8,'linear')
			`, newID("lensfc"), sess.ActiveTenantID, metric, point.HorizonDays, point.Projected, point.Lower, point.Upper, point.SampleCount)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"metric": metric, "points": response, "sampleCount": len(points), "accuracy": accuracy})
}

func (s *Server) evaluateLensForecasts(r *http.Request, tenantID, metric string) []lensMetric {
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, horizon_days, projected_value, generated_at
		FROM public.analytics_forecast_snapshots
		WHERE tenant_id=$1::uuid AND metric_key=$2 AND actual_value IS NULL
		  AND generated_at <= now() - (horizon_days || ' days')::interval
		ORDER BY generated_at LIMIT 50
	`, tenantID, metric)
	if err != nil {
		return []lensMetric{}
	}
	type pending struct {
		id        string
		horizon   int
		projected float64
		at        time.Time
	}
	items := []pending{}
	for rows.Next() {
		var value pending
		if rows.Scan(&value.id, &value.horizon, &value.projected, &value.at) == nil {
			items = append(items, value)
		}
	}
	rows.Close()
	for _, item := range items {
		var actual float64
		if err := s.store.DB.QueryRow(r.Context(), `
			SELECT COALESCE(sum(count),0)::float8 FROM public.analytics_daily
			WHERE tenant_id=$1::uuid AND event_type=$2 AND bucket_start >= $3::date AND bucket_start < ($3::date + $4::int)
		`, tenantID, metric, item.at, item.horizon).Scan(&actual); err == nil {
			_, _ = s.store.DB.Exec(r.Context(), `
				UPDATE public.analytics_forecast_snapshots SET actual_value=$2, evaluated_at=now() WHERE id=$1
			`, item.id, actual)
		}
	}
	var mape float64
	var samples int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT COALESCE(avg(abs(projected_value-actual_value)/NULLIF(actual_value,0))*100,0), count(*)
		FROM public.analytics_forecast_snapshots
		WHERE tenant_id=$1::uuid AND metric_key=$2 AND actual_value IS NOT NULL
	`, tenantID, metric).Scan(&mape, &samples)
	if samples == 0 {
		return []lensMetric{}
	}
	return []lensMetric{{ID: "P2", Name: "Forecast accuracy (MAPE)", Value: math.Round(mape*10) / 10, Unit: "percent", SampleCount: samples,
		Source: lensSource{EventTypes: []string{"analytics_daily"}, RollupTable: "analytics_forecast_snapshots", Window: "90d", SampleCount: samples, GeneratedAt: time.Now().UTC().Format(time.RFC3339)}}}
}

func (s *Server) adminLensListAPIKeys(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT id, name, prefix, scopes, created_at, last_used_at, revoked_at
		FROM public.analytics_api_keys WHERE tenant_id=$1::uuid ORDER BY created_at DESC
	`, sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "API_KEYS", "Could not load analytics API keys")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, prefix string
		var scopes []string
		var created time.Time
		var lastUsed, revoked *time.Time
		if rows.Scan(&id, &name, &prefix, &scopes, &created, &lastUsed, &revoked) == nil {
			item := map[string]any{"id": id, "name": name, "prefix": prefix, "scopes": scopes, "createdAt": created.UTC().Format(time.RFC3339)}
			if lastUsed != nil {
				item["lastUsedAt"] = lastUsed.UTC().Format(time.RFC3339)
			}
			if revoked != nil {
				item["revokedAt"] = revoked.UTC().Format(time.RFC3339)
			}
			items = append(items, item)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": items})
}

func (s *Server) adminLensCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body, 16*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "NAME", "Enter a key name")
		return
	}
	raw := "a8m_lens_" + randomToken(32)
	prefix := raw[:16]
	sum := sha256.Sum256([]byte(raw))
	id := newID("lenskey")
	_, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.analytics_api_keys (id, tenant_id, name, prefix, secret_hash, scopes, created_by)
		VALUES ($1,$2::uuid,$3,$4,$5,$6,$7)
	`, id, sess.ActiveTenantID, body.Name, prefix, hex.EncodeToString(sum[:]), []string{"analytics.read"}, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "API_KEYS", "Could not create the analytics API key")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.api_key_created", id, "Created a Lens API key", map[string]any{"prefix": prefix})
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": body.Name, "prefix": prefix, "token": raw, "scopes": []string{"analytics.read"}})
}

func (s *Server) adminLensRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	tag, err := s.store.DB.Exec(r.Context(), `
		UPDATE public.analytics_api_keys SET revoked_at=now() WHERE id=$1 AND tenant_id=$2::uuid AND revoked_at IS NULL
	`, strings.TrimSpace(r.PathValue("id")), sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "API_KEYS", "Could not revoke the analytics API key")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.api_key_revoked", strings.TrimSpace(r.PathValue("id")), "Revoked a Lens API key", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
