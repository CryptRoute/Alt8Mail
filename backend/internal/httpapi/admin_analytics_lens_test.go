package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
	"github.com/CryptRoute/Alt8Mail/backend/internal/licensing"
	"github.com/CryptRoute/Alt8Mail/backend/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLensHandlersIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_ANALYTICS_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_ANALYTICS_TEST_DSN to run the Lens handler integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := "00000000-0000-4000-8000-000000000077"
	if _, err := pool.Exec(ctx, `INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3) ON CONFLICT (id) DO NOTHING`,
		tenant, "lens-test-77", "Lens Test"); err != nil {
		t.Skipf("tenants table is not available in this test database: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2::uuid,$3,'Lens Owner','owner') ON CONFLICT (id) DO NOTHING`,
		"00000000-0000-4000-8000-000000000078", tenant, "owner@example.test"); err != nil {
		t.Fatalf("insert test user: %v", err)
	}
	defer pool.Exec(ctx, `DELETE FROM public.users WHERE id='00000000-0000-4000-8000-000000000078'`)
	defer pool.Exec(ctx, `DELETE FROM public.tenants WHERE id=$1::uuid`, tenant)
	now := time.Now().UTC()
	for _, event := range []struct {
		class, eventType, outcome, domain string
	}{
		{"mail", "mail.delivered", "success", "example.test"},
		{"mail", "mail.delivered", "success", "example.test"},
		{"mail", "mail.deferred", "deferred", "example.test"},
		{"security", "security.report.created", "success", "bad.test"},
		{"security", "security.report.reviewed", "success", "bad.test"},
		{"security", "security.block.added", "blocked", "bad.test"},
	} {
		_, err := pool.Exec(ctx, `
			INSERT INTO public.analytics_events (occurred_at, tenant_id, event_class, event_type, source_system, source_id, severity, outcome, actor_kind, domain, attributes)
			VALUES ($1,$2::uuid,$3,$4,'lens-test',$5,'info',$6,'system',$7,'{}'::jsonb)
			ON CONFLICT DO NOTHING
		`, now.Add(-time.Minute), tenant, event.class, event.eventType, event.eventType+now.Format("150405.000000000"), event.outcome, event.domain)
		if err != nil {
			t.Fatal(err)
		}
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{
		store:  &store.Store{DB: pool},
		logger: logger,
		cfg:    config.Config{SessionSecret: "lens-test-session", CSRFSecret: "lens-test-csrf"},
		license: &licensing.License{
			Version: licensing.Version, ID: "lic_lens_test", Edition: "enterprise", Seats: 50,
			IssuedAt: now.Add(-time.Hour), ExpiresAt: now.Add(24 * time.Hour),
			Features: []string{FeatureAnalytics, FeatureAnalyticsCompliance, FeatureAnalyticsBenchmarks, FeatureAnalyticsWarehouse},
		},
		licenseNow: func() time.Time { return now },
	}
	// Emit without Start so metering writes synchronously and is easy to assert.
	server.analyticsEmitter = analytics.NewEmitter(pool, logger, "lens-test-session")
	session := &adminSessionRecord{ActiveTenantID: tenant, TenantID: tenant, UserID: "00000000-0000-4000-8000-000000000078", User: adminUser{ID: "00000000-0000-4000-8000-000000000078", TenantID: tenant, Email: "owner@example.test", Name: "Lens Owner"}}
	request := func(path string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		return r.WithContext(context.WithValue(r.Context(), adminSessionContextKey{}, session))
	}
	cases := []struct {
		name string
		path string
		call http.HandlerFunc
	}{
		{"security", "/analytics/security/funnel?window=30d", server.adminLensSecurityFunnel},
		{"deliverability", "/analytics/deliverability?window=30d", server.adminLensDeliverability},
		{"cost", "/analytics/cost?window=30d", server.adminLensCost},
		{"compliance", "/analytics/compliance/coverage?window=30d", server.adminLensCompliance},
		{"changes", "/analytics/changes?window=30d", server.adminLensChanges},
		{"benchmarks", "/analytics/benchmarks?metric=mail_volume&window=30d", server.adminLensBenchmarks},
		{"forecasts", "/analytics/forecasts?metric=mail.delivered", server.adminLensForecasts},
		{"reports", "/analytics/reports", server.adminLensReports},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			tc.call(recorder, request(tc.path))
			if recorder.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", tc.path, recorder.Code, recorder.Body.String())
			}
			var payload map[string]json.RawMessage
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("%s returned invalid JSON: %v", tc.path, err)
			}
			if tc.name == "compliance" {
				var coverage []json.RawMessage
				if err := json.Unmarshal(payload["coverage"], &coverage); err != nil || len(coverage) == 0 {
					t.Fatalf("compliance coverage must be a non-empty array: %s", payload["coverage"])
				}
			}
		})
	}
	// Export and evidence-pack are write paths. Their tables come from 0129.
	export := httptest.NewRequest(http.MethodPost, "/analytics/export", strings.NewReader(`{"dataset":"security","format":"csv","window":"30d"}`))
	export.Header.Set("Content-Type", "application/json")
	export.Header.Set("Idempotency-Key", "lens-test-export-1")
	export = export.WithContext(context.WithValue(export.Context(), adminSessionContextKey{}, session))
	exportRecorder := httptest.NewRecorder()
	server.adminLensExport(exportRecorder, export)
	if exportRecorder.Code != http.StatusCreated {
		if strings.Contains(exportRecorder.Body.String(), "does not exist") {
			t.Logf("export storage migration not applied: %s", exportRecorder.Body.String())
		} else {
			t.Fatalf("export = %d %s", exportRecorder.Code, exportRecorder.Body.String())
		}
	}
	var exportPayload struct {
		ID   string `json:"id"`
		SHA  string `json:"sha256"`
		Rows int64  `json:"rows"`
	}
	_ = json.Unmarshal(exportRecorder.Body.Bytes(), &exportPayload)
	if exportPayload.ID != "" {
		repeat := httptest.NewRequest(http.MethodPost, "/analytics/export", strings.NewReader(`{"dataset":"security","format":"csv","window":"30d"}`))
		repeat.Header.Set("Content-Type", "application/json")
		repeat.Header.Set("Idempotency-Key", "lens-test-export-1")
		repeat = repeat.WithContext(context.WithValue(repeat.Context(), adminSessionContextKey{}, session))
		repeatRecorder := httptest.NewRecorder()
		server.adminLensExport(repeatRecorder, repeat)
		var repeated struct {
			ID     string `json:"id"`
			Reused bool   `json:"reused"`
		}
		_ = json.Unmarshal(repeatRecorder.Body.Bytes(), &repeated)
		if repeatRecorder.Code != http.StatusOK || repeated.ID != exportPayload.ID || !repeated.Reused {
			t.Fatalf("idempotent export = %d %s", repeatRecorder.Code, repeatRecorder.Body.String())
		}
	}
	defer pool.Exec(ctx, `DELETE FROM public.analytics_export_jobs WHERE tenant_id=$1::uuid`, tenant)
	defer pool.Exec(ctx, `DELETE FROM public.analytics_evidence_packs WHERE tenant_id=$1::uuid`, tenant)
	defer pool.Exec(ctx, `DELETE FROM public.analytics_report_runs WHERE tenant_id=$1::uuid`, tenant)
	defer pool.Exec(ctx, `DELETE FROM public.analytics_report_schedules WHERE tenant_id=$1::uuid`, tenant)
	defer pool.Exec(ctx, `DELETE FROM public.analytics_api_keys WHERE tenant_id=$1::uuid`, tenant)
	defer pool.Exec(ctx, `DELETE FROM public.analytics_benchmark_consent WHERE tenant_id=$1::uuid`, tenant)

	evidence := httptest.NewRequest(http.MethodPost, "/analytics/compliance/evidence-pack",
		strings.NewReader(`{"packType":"compliance","window":"30d"}`))
	evidence.Header.Set("Content-Type", "application/json")
	evidence.Header.Set("Idempotency-Key", "lens-test-evidence-1")
	evidence = evidence.WithContext(context.WithValue(evidence.Context(), adminSessionContextKey{}, session))
	evidenceRecorder := httptest.NewRecorder()
	server.adminLensEvidencePack(evidenceRecorder, evidence)
	if evidenceRecorder.Code != http.StatusAccepted {
		t.Fatalf("evidence pack = %d %s", evidenceRecorder.Code, evidenceRecorder.Body.String())
	}
	var evidencePayload struct {
		JobID string `json:"jobId"`
	}
	_ = json.Unmarshal(evidenceRecorder.Body.Bytes(), &evidencePayload)
	var signature, keyID string
	if err := pool.QueryRow(ctx, `SELECT signature, key_id FROM public.analytics_evidence_packs WHERE id=$1`, evidencePayload.JobID).Scan(&signature, &keyID); err != nil {
		t.Fatalf("evidence row: %v", err)
	}
	if signature == "" || keyID == "" {
		t.Fatal("evidence pack is not signed")
	}
	repeatEvidence := httptest.NewRequest(http.MethodPost, "/analytics/compliance/evidence-pack",
		strings.NewReader(`{"packType":"compliance","window":"30d"}`))
	repeatEvidence.Header.Set("Content-Type", "application/json")
	repeatEvidence.Header.Set("Idempotency-Key", "lens-test-evidence-1")
	repeatEvidence = repeatEvidence.WithContext(context.WithValue(repeatEvidence.Context(), adminSessionContextKey{}, session))
	repeatEvidenceRecorder := httptest.NewRecorder()
	server.adminLensEvidencePack(repeatEvidenceRecorder, repeatEvidence)
	var repeatedEvidence struct {
		JobID  string `json:"jobId"`
		Reused bool   `json:"reused"`
	}
	_ = json.Unmarshal(repeatEvidenceRecorder.Body.Bytes(), &repeatedEvidence)
	if repeatEvidenceRecorder.Code != http.StatusOK || repeatedEvidence.JobID != evidencePayload.JobID || !repeatedEvidence.Reused {
		t.Fatalf("idempotent evidence pack = %d %s", repeatEvidenceRecorder.Code, repeatEvidenceRecorder.Body.String())
	}

	t.Run("evidence download verifies Ed25519 signature", func(t *testing.T) {
		download := httptest.NewRequest(http.MethodGet, "/analytics/evidence-packs/"+evidencePayload.JobID+"/download", nil)
		download.SetPathValue("id", evidencePayload.JobID)
		download = download.WithContext(context.WithValue(download.Context(), adminSessionContextKey{}, session))
		recorder := httptest.NewRecorder()
		server.analyticsLensEvidenceDownload(recorder, download)
		if recorder.Code != http.StatusOK {
			t.Fatalf("evidence download = %d %s", recorder.Code, recorder.Body.String())
		}
		var publicKey string
		if err := pool.QueryRow(ctx, `SELECT public_key FROM public.analytics_evidence_keys WHERE id=$1`, recorder.Header().Get("X-Alt8Mail-Key-Id")).Scan(&publicKey); err != nil {
			t.Fatalf("public key: %v", err)
		}
		rawPublic, err := base64.StdEncoding.DecodeString(publicKey)
		if err != nil || len(rawPublic) != ed25519.PublicKeySize {
			t.Fatalf("public key shape: %v", err)
		}
		rawSignature, err := base64.StdEncoding.DecodeString(recorder.Header().Get("X-Alt8Mail-Signature"))
		if err != nil {
			t.Fatalf("signature decode: %v", err)
		}
		if !ed25519.Verify(ed25519.PublicKey(rawPublic), recorder.Body.Bytes(), rawSignature) {
			t.Fatal("evidence pack signature does not verify")
		}
		sum := sha256.Sum256(recorder.Body.Bytes())
		if recorder.Header().Get("X-Alt8Mail-SHA256") != hex.EncodeToString(sum[:]) {
			t.Fatal("evidence pack SHA-256 header does not match the body")
		}
	})

	report := httptest.NewRequest(http.MethodPost, "/analytics/reports",
		strings.NewReader(`{"name":"Weekly lens","cadence":"weekly","format":"json","recipients":["owner@example.test"],"sections":["security","cost"],"signed":true}`))
	report.Header.Set("Content-Type", "application/json")
	report = report.WithContext(context.WithValue(report.Context(), adminSessionContextKey{}, session))
	reportRecorder := httptest.NewRecorder()
	server.adminLensCreateReport(reportRecorder, report)
	if reportRecorder.Code != http.StatusCreated {
		t.Fatalf("report schedule = %d %s", reportRecorder.Code, reportRecorder.Body.String())
	}
	var reportPayload struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(reportRecorder.Body.Bytes(), &reportPayload)

	keyRequest := httptest.NewRequest(http.MethodPost, "/analytics/api-keys", strings.NewReader(`{"name":"Warehouse"}`))
	keyRequest.Header.Set("Content-Type", "application/json")
	keyRequest = keyRequest.WithContext(context.WithValue(keyRequest.Context(), adminSessionContextKey{}, session))
	keyRecorder := httptest.NewRecorder()
	server.adminLensCreateAPIKey(keyRecorder, keyRequest)
	if keyRecorder.Code != http.StatusCreated {
		t.Fatalf("api key = %d %s", keyRecorder.Code, keyRecorder.Body.String())
	}
	var keyPayload struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	_ = json.Unmarshal(keyRecorder.Body.Bytes(), &keyPayload)

	t.Run("public analytics API key lifecycle", func(t *testing.T) {
		call := func(token string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodGet, "/api/analytics/v1/summary", nil)
			r.Header.Set("Authorization", "Bearer "+token)
			recorder := httptest.NewRecorder()
			server.analyticsAPIKeyHandler(recorder, r)
			return recorder
		}
		if recorder := call(keyPayload.Token); recorder.Code != http.StatusOK ||
			!strings.Contains(recorder.Body.String(), `"tenantId"`) {
			t.Fatalf("valid key = %d %s", recorder.Code, recorder.Body.String())
		}
		var lastUsed *time.Time
		if err := pool.QueryRow(ctx, `SELECT last_used_at FROM public.analytics_api_keys WHERE id=$1`, keyPayload.ID).Scan(&lastUsed); err != nil || lastUsed == nil {
			t.Fatalf("last_used_at not recorded: %v", err)
		}
		if recorder := call("a8m_lens_" + strings.Repeat("x", 40)); recorder.Code != http.StatusUnauthorized {
			t.Fatalf("invalid key = %d", recorder.Code)
		}
		previous := server.license
		server.license = nil
		if recorder := call(keyPayload.Token); recorder.Code != http.StatusForbidden {
			t.Fatalf("unlicensed key = %d", recorder.Code)
		}
		server.license = previous
		revoke := httptest.NewRequest(http.MethodDelete, "/analytics/api-keys/"+keyPayload.ID, nil)
		revoke.SetPathValue("id", keyPayload.ID)
		revoke = revoke.WithContext(context.WithValue(revoke.Context(), adminSessionContextKey{}, session))
		revokeRecorder := httptest.NewRecorder()
		server.adminLensRevokeAPIKey(revokeRecorder, revoke)
		if revokeRecorder.Code != http.StatusOK {
			t.Fatalf("revoke key = %d %s", revokeRecorder.Code, revokeRecorder.Body.String())
		}
		if recorder := call(keyPayload.Token); recorder.Code != http.StatusUnauthorized {
			t.Fatalf("revoked key = %d", recorder.Code)
		}
	})

	t.Run("benchmark consent and k-anonymity suppression", func(t *testing.T) {
		consent := httptest.NewRequest(http.MethodPost, "/analytics/benchmarks/consent", strings.NewReader(`{"enabled":true}`))
		consent.Header.Set("Content-Type", "application/json")
		consent = consent.WithContext(context.WithValue(consent.Context(), adminSessionContextKey{}, session))
		consentRecorder := httptest.NewRecorder()
		server.adminLensBenchmarkConsent(consentRecorder, consent)
		if consentRecorder.Code != http.StatusOK {
			t.Fatalf("consent = %d %s", consentRecorder.Code, consentRecorder.Body.String())
		}
		cohort := []string{tenant}
		for i := 1; i <= 39; i++ {
			id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
			cohort = append(cohort, id)
			if _, err := pool.Exec(ctx, `INSERT INTO public.tenants (id, slug, name) VALUES ($1::uuid,$2,$3) ON CONFLICT (id) DO NOTHING`,
				id, fmt.Sprintf("lens-cohort-%02d", i), fmt.Sprintf("Cohort %02d", i)); err != nil {
				t.Fatalf("cohort tenant: %v", err)
			}
		}
		defer func() {
			for _, id := range cohort {
				_, _ = pool.Exec(ctx, `DELETE FROM public.analytics_daily WHERE tenant_id=$1::uuid`, id)
			}
			for _, id := range cohort[1:] {
				_, _ = pool.Exec(ctx, `DELETE FROM public.tenants WHERE id=$1::uuid`, id)
			}
		}()
		for _, id := range cohort {
			if _, err := pool.Exec(ctx, `
				INSERT INTO public.analytics_daily
				  (bucket_start, tenant_id, event_class, event_type, metric_key, dim_hash, count, first_at, last_at)
				VALUES (current_date, $1::uuid, 'mail', 'mail.delivered', '', '\x00'::bytea, 100, now(), now())
				ON CONFLICT DO NOTHING
			`, id); err != nil {
				t.Fatalf("cohort rollup: %v", err)
			}
		}
		benchmark := func() map[string]any {
			r := httptest.NewRequest(http.MethodGet, "/analytics/benchmarks?metric=mail_volume&window=30d", nil)
			r = r.WithContext(context.WithValue(r.Context(), adminSessionContextKey{}, session))
			recorder := httptest.NewRecorder()
			server.adminLensBenchmarks(recorder, r)
			if recorder.Code != http.StatusOK {
				t.Fatalf("benchmark = %d %s", recorder.Code, recorder.Body.String())
			}
			var payload map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("benchmark JSON: %v", err)
			}
			return payload
		}
		if payload := benchmark(); payload["suppressed"] == true {
			t.Fatalf("20-tenant cohort was suppressed: %#v", payload)
		}
		// Other test packages may have rollups in this shared disposable
		// database. Remove enough of this test's tenants to leave the global
		// cohort at exactly 19, which is the suppression boundary.
		var total int
		if err := pool.QueryRow(ctx, `SELECT count(DISTINCT tenant_id) FROM public.analytics_daily WHERE bucket_start >= current_date - 30`).Scan(&total); err != nil {
			t.Fatalf("cohort count: %v", err)
		}
		for i := 0; i < total-19 && i < len(cohort); i++ {
			if _, err := pool.Exec(ctx, `DELETE FROM public.analytics_daily WHERE tenant_id=$1::uuid`, cohort[i]); err != nil {
				t.Fatalf("shrink cohort: %v", err)
			}
		}
		if err := pool.QueryRow(ctx, `SELECT count(DISTINCT tenant_id) FROM public.analytics_daily WHERE bucket_start >= current_date - 30`).Scan(&total); err != nil {
			t.Fatalf("shrunk cohort count: %v", err)
		}
		if total >= 20 {
			t.Fatalf("could not shrink the shared cohort below 20 (tenants=%d)", total)
		}
		payload := benchmark()
		if payload["suppressed"] != true || payload["suppressionReason"] != "cohort_too_small" {
			t.Fatalf("small cohort not suppressed: %#v", payload)
		}
	})

	t.Run("digest content signing and run persistence", func(t *testing.T) {
		schedule := lensDigestSchedule{
			ID: reportPayload.ID, TenantID: tenant, Name: "Weekly lens", Cadence: "weekly", Format: "csv",
			Sections: []string{"security", "cost"}, Recipients: []string{"owner@example.test"}, Signed: true,
		}
		content, rows, err := server.buildLensDigestContent(ctx, schedule)
		if err != nil {
			t.Fatalf("digest content: %v", err)
		}
		if rows == 0 || !strings.Contains(string(content), "mail.delivered") {
			t.Fatalf("digest content is empty: rows=%d body=%s", rows, content)
		}
		sigKey, sig, err := server.signLensEvidence(ctx, content)
		if err != nil || sigKey == "" || sig == "" {
			t.Fatalf("digest signing: %v", err)
		}
		var publicKey string
		if err := pool.QueryRow(ctx, `SELECT public_key FROM public.analytics_evidence_keys WHERE id=$1`, sigKey).Scan(&publicKey); err != nil {
			t.Fatalf("digest public key: %v", err)
		}
		rawPublic, _ := base64.StdEncoding.DecodeString(publicKey)
		rawSignature, _ := base64.StdEncoding.DecodeString(sig)
		if !ed25519.Verify(ed25519.PublicKey(rawPublic), content, rawSignature) {
			t.Fatal("digest signature does not verify")
		}
		sum := sha256.Sum256(content)
		server.finishLensDigest(ctx, schedule, "sent", hex.EncodeToString(sum[:]), sig, sigKey, "")
		var status, storedSHA, storedKey string
		if err := pool.QueryRow(ctx, `
			SELECT status, content_sha256, key_id FROM public.analytics_report_runs
			WHERE schedule_id=$1 ORDER BY created_at DESC LIMIT 1
		`, schedule.ID).Scan(&status, &storedSHA, &storedKey); err != nil {
			t.Fatalf("digest run: %v", err)
		}
		if status != "sent" || storedSHA != hex.EncodeToString(sum[:]) || storedKey != sigKey {
			t.Fatalf("digest run = %s %s %s", status, storedSHA, storedKey)
		}
	})

	t.Run("digest claim is exclusive", func(t *testing.T) {
		id := newID("lensclaim")
		if _, err := pool.Exec(ctx, `
			INSERT INTO public.analytics_report_schedules
			  (id, tenant_id, name, cadence, format, sections, recipients, enabled, signed, next_run_at)
			VALUES ($1,$2::uuid,'Claim test','daily','csv',ARRAY['security'],ARRAY['owner@example.test'],true,true,now()-interval '1 minute')
		`, id, tenant); err != nil {
			t.Fatalf("claim schedule insert: %v", err)
		}
		defer pool.Exec(ctx, `DELETE FROM public.analytics_report_schedules WHERE id=$1`, id)
		claimed, ok, err := server.claimLensDigest(ctx)
		if err != nil || !ok {
			t.Fatalf("claim = %v %v", ok, err)
		}
		if claimed.ID != id {
			t.Fatalf("claimed %q, want %q", claimed.ID, id)
		}
		var status string
		if err := pool.QueryRow(ctx, `SELECT last_status FROM public.analytics_report_schedules WHERE id=$1`, id).Scan(&status); err != nil || status != "sending" {
			t.Fatalf("claimed status = %q %v", status, err)
		}
	})

	t.Run("lapsed warehouse key pauses due digests", func(t *testing.T) {
		id := newID("lenspause")
		if _, err := pool.Exec(ctx, `
			INSERT INTO public.analytics_report_schedules
			  (id, tenant_id, name, cadence, format, sections, recipients, enabled, signed, next_run_at)
			VALUES ($1,$2::uuid,'Pause test','daily','csv',ARRAY['security'],ARRAY['owner@example.test'],true,true,now()-interval '1 minute')
		`, id, tenant); err != nil {
			t.Fatalf("pause schedule insert: %v", err)
		}
		defer pool.Exec(ctx, `DELETE FROM public.analytics_report_schedules WHERE id=$1`, id)
		previous := server.license.Features
		server.license.Features = []string{FeatureAnalytics, FeatureAnalyticsCompliance, FeatureAnalyticsBenchmarks}
		server.processLensDigests(ctx)
		server.license.Features = previous
		var status string
		if err := pool.QueryRow(ctx, `SELECT last_status FROM public.analytics_report_schedules WHERE id=$1`, id).Scan(&status); err != nil {
			t.Fatalf("pause status: %v", err)
		}
		if status != "paused_plan" {
			t.Fatalf("lapsed digest status = %q, want paused_plan", status)
		}
	})

	t.Run("gate enforces seats and sub-keys and meters calls", func(t *testing.T) {
		warehouseGate := server.analyticsLensFeatureGate(FeatureAnalyticsWarehouse)(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		})
		member := &adminSessionRecord{ActiveTenantID: tenant, TenantID: tenant, UserID: "00000000-0000-4000-8000-000000000078", User: adminUser{ID: "00000000-0000-4000-8000-000000000078", TenantID: tenant, Email: "member@example.test", Name: "Member"}}
		callGate := func(sess *adminSessionRecord) *httptest.ResponseRecorder {
			r := httptest.NewRequest(http.MethodGet, "/analytics/reports", nil)
			r = r.WithContext(context.WithValue(r.Context(), adminSessionContextKey{}, sess))
			recorder := httptest.NewRecorder()
			warehouseGate(recorder, r)
			return recorder
		}
		if recorder := callGate(session); recorder.Code != http.StatusOK {
			t.Fatalf("reserved alias gate = %d %s", recorder.Code, recorder.Body.String())
		}
		var seatsAvailable bool
		_ = pool.QueryRow(ctx, `SELECT to_regclass('public.tenant_license_seats') IS NOT NULL`).Scan(&seatsAvailable)
		if seatsAvailable {
			if recorder := callGate(member); recorder.Code != http.StatusForbidden {
				t.Fatalf("unseated gate = %d %s", recorder.Code, recorder.Body.String())
			}
			if _, err := pool.Exec(ctx, `INSERT INTO public.tenant_license_seats (tenant_id, user_id) VALUES ($1::uuid,$2::uuid) ON CONFLICT DO NOTHING`,
				tenant, member.User.ID); err != nil {
				t.Fatalf("seat insert: %v", err)
			}
			defer pool.Exec(ctx, `DELETE FROM public.tenant_license_seats WHERE tenant_id=$1::uuid AND user_id=$2::uuid`, tenant, member.User.ID)
			if recorder := callGate(member); recorder.Code != http.StatusOK {
				t.Fatalf("seated gate = %d %s", recorder.Code, recorder.Body.String())
			}
		}
		previous := server.license.Features
		server.license.Features = []string{FeatureAnalytics, FeatureAnalyticsCompliance, FeatureAnalyticsBenchmarks}
		recorder := callGate(session)
		server.license.Features = previous
		if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), FeatureAnalyticsWarehouse) ||
			!strings.Contains(recorder.Body.String(), `"feature_required"`) {
			t.Fatalf("sub-key gate = %d %s", recorder.Code, recorder.Body.String())
		}
		var limitHits, apiCalls, exports, evidencePacks int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE event_type='plan.limit_hit'),
			       count(*) FILTER (WHERE event_type='analytics.api_call'),
			       count(*) FILTER (WHERE event_type='analytics.export'),
			       count(*) FILTER (WHERE event_type='analytics.evidence_pack')
			FROM public.analytics_events WHERE tenant_id=$1::uuid
		`, tenant).Scan(&limitHits, &apiCalls, &exports, &evidencePacks); err != nil {
			t.Fatalf("metering query: %v", err)
		}
		if limitHits == 0 || apiCalls == 0 || exports == 0 || evidencePacks == 0 {
			t.Fatalf("metering events missing: limit_hits=%d api_calls=%d exports=%d evidence=%d", limitHits, apiCalls, exports, evidencePacks)
		}
	})
}

func TestLensGateRequiresSubKey(t *testing.T) {
	now := time.Now()
	server := &Server{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		license: &licensing.License{
			Version: licensing.Version, ID: "lic_subkey", Edition: "enterprise", Seats: 5,
			ExpiresAt: now.Add(time.Hour), Features: []string{FeatureAnalytics},
		},
		licenseNow: func() time.Time { return now },
	}
	handler := server.analyticsLensFeatureGate(FeatureAnalyticsWarehouse)(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	r := httptest.NewRequest(http.MethodGet, "/analytics/reports", nil)
	r = r.WithContext(context.WithValue(r.Context(), adminSessionContextKey{}, &adminSessionRecord{
		ActiveTenantID: "00000000-0000-4000-8000-000000000001",
		TenantID:       "00000000-0000-4000-8000-000000000001",
		UserID:         "00000000-0000-4000-8000-000000000002",
		User:           adminUser{Email: "owner@example.test"},
	}))
	recorder := httptest.NewRecorder()
	handler(recorder, r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("sub-key gate = %d %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Error struct {
			Details struct {
				Teaser lensTeaser `json:"teaser"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("sub-key teaser JSON: %v", err)
	}
	teaser := payload.Error.Details.Teaser
	if teaser.Reason != "feature_required" || teaser.Feature != FeatureAnalyticsWarehouse {
		t.Fatalf("sub-key teaser = %#v", teaser)
	}
	if len(teaser.Locks) == 0 {
		t.Fatal("sub-key teaser has no locks")
	}
}

func TestLinearForecast(t *testing.T) {
	points := []lensSeriesPoint{{Label: "1", Value: 10}, {Label: "2", Value: 20}, {Label: "3", Value: 30}}
	thirty, ninety, slope, ok := linearForecast(points)
	if !ok || slope <= 0 || thirty <= 0 || ninety <= thirty {
		t.Fatalf("forecast = %v %v %v %v", thirty, ninety, slope, ok)
	}
}

func TestLensWindowParsing(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/analytics/security/funnel?window=30d&group_by=domain", nil)
	req := (&Server{}).lensRequestFrom(r)
	if req.Window != "30d" || req.GroupBy != "domain" || req.To.Before(req.From) {
		t.Fatalf("window = %#v", req)
	}
}

func TestLensGateReturnsStructuredTeaser(t *testing.T) {
	server := &Server{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	handler := server.analyticsLensGate(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	r := httptest.NewRequest(http.MethodGet, "/analytics/security/funnel", nil)
	r = r.WithContext(context.WithValue(r.Context(), adminSessionContextKey{}, &adminSessionRecord{ActiveTenantID: "00000000-0000-4000-8000-000000000001"}))
	recorder := httptest.NewRecorder()
	handler(recorder, r)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "ANALYTICS_PLAN_REQUIRED") {
		t.Fatalf("gate = %d %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"teaser"`) {
		t.Fatalf("gate did not include a teaser: %s", recorder.Body.String())
	}
}
