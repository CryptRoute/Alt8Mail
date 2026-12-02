package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
)

func (s *Server) adminLensCompliance(w http.ResponseWriter, r *http.Request) {
	tenantID := s.lensTenant(r)
	req := s.lensRequestFrom(r)
	compliance := s.buildLensCompliance(r, tenantID, req)
	writeJSON(w, http.StatusOK, map[string]any{
		"window": req.JSON(), "coverage": compliance.Coverage, "excluded": compliance.Excluded,
	})
}

func (s *Server) buildLensCompliance(r *http.Request, tenantID string, req lensRequest) lensCompliance {
	sess := s.requireAdminSession(r)
	retentionDays := 0
	if sess != nil {
		retentionDays = tenantPolicyFromSettings(sess.ActiveTenant.Settings).Mail.RetentionDays
	}
	var domains int64
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM public.mail_domains WHERE tenant_id=$1::uuid`, tenantID).Scan(&domains)
	retentionCoverage := 0.0
	if retentionDays > 0 {
		retentionCoverage = 100
	}
	coverage := []lensCoverageItem{}
	coverage = append(coverage, lensCoverageItem{
		Key: "L1", Label: "Retention coverage", Value: retentionCoverage, Unit: "percent",
		Excluded: excludedCount(retentionDays > 0, domains), Source: "tenant policy + mail domains", Drill: "policies",
	})
	var activeHolds, heldUsers int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT (SELECT count(*) FROM public.mail_legal_holds WHERE tenant_id=$1::uuid AND status='active') +
		       (SELECT count(*) FROM public.file_legal_holds WHERE tenant_id=$1::uuid AND status='active'),
		       (SELECT count(DISTINCT user_id) FROM public.mail_legal_holds WHERE tenant_id=$1::uuid AND status='active' AND user_id IS NOT NULL)
	`, tenantID).Scan(&activeHolds, &heldUsers)
	coverage = append(coverage, lensCoverageItem{
		Key: "L2", Label: "Legal-hold coverage", Value: boolPercent(activeHolds > 0 || heldUsers > 0), Unit: "percent",
		Excluded: 0, Source: "mail_legal_holds + file_legal_holds", Drill: "compliance",
	})
	var exports, exportedItems int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*), COALESCE(sum(item_count),0) FROM public.discovery_exports
		WHERE tenant_id=$1::uuid AND created_at >= $2 AND created_at < $3
	`, tenantID, req.From, req.To).Scan(&exports, &exportedItems)
	coverage = append(coverage, lensCoverageItem{
		Key: "L3", Label: "eDiscovery throughput", Value: float64(exports), Unit: "count",
		Excluded: 0, Source: "discovery_exports", Drill: "compliance",
	})
	var offboardTotal, offboardCompleted int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*), count(*) FILTER (WHERE status='completed') FROM public.user_offboarding_jobs
		WHERE tenant_id=$1::uuid AND created_at >= $2 AND created_at < $3
	`, tenantID, req.From, req.To).Scan(&offboardTotal, &offboardCompleted)
	coverage = append(coverage, lensCoverageItem{
		Key: "L4", Label: "Offboarding completeness", Value: ratioPercent(offboardCompleted, offboardTotal), Unit: "percent",
		Excluded: offboardTotal - offboardCompleted, Source: "user_offboarding_jobs", Drill: "users",
	})
	var adminChanges int64
	_ = s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FROM public.admin_audit_log WHERE tenant_id=$1::uuid AND created_at >= $2 AND created_at < $3
	`, tenantID, req.From, req.To).Scan(&adminChanges)
	coverage = append(coverage, lensCoverageItem{
		Key: "L5", Label: "Admin change log", Value: float64(adminChanges), Unit: "count",
		Excluded: 0, Source: "admin_audit_log", Drill: "audit",
	})
	return lensCompliance{Coverage: coverage, Excluded: []lensCoverageItem{}}
}

func excludedCount(covered bool, total int64) int64 {
	if covered {
		return 0
	}
	return total
}

func boolPercent(value bool) float64 {
	if value {
		return 100
	}
	return 0
}

func ratioPercent(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

func (s *Server) adminLensEvidencePack(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	tenantID := sess.ActiveTenantID
	var body struct {
		PackType string `json:"packType"`
		Window   string `json:"window"`
		Matter   string `json:"matter"`
	}
	if err := decodeJSON(w, r, &body, 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	req := s.lensRequestFrom(r)
	if body.Window != "" {
		r2 := r.Clone(r.Context())
		query := r2.URL.Query()
		query.Set("window", body.Window)
		r2.URL.RawQuery = query.Encode()
		req = s.lensRequestFrom(r2)
	}
	packType := strings.TrimSpace(body.PackType)
	if packType == "" {
		packType = "compliance"
	}
	compliance := s.buildLensCompliance(r, tenantID, req)
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey != "" {
		if existing, ok := s.findLensEvidencePack(r, tenantID, idempotencyKey); ok {
			writeJSON(w, http.StatusOK, existing)
			return
		}
	}
	manifest := map[string]any{
		"tenantId": tenantID, "packType": packType, "window": req.JSON(),
		"generatedAt": time.Now().UTC().Format(time.RFC3339), "coverage": compliance.Coverage,
	}
	if idempotencyKey != "" {
		manifest["idempotencyKey"] = idempotencyKey
	}
	content, _ := json.MarshalIndent(manifest, "", "  ")
	sum := sha256.Sum256(content)
	keyID, signature, err := s.signLensEvidence(r.Context(), content)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "EVIDENCE_SIGNING", "Could not sign the evidence pack")
		return
	}
	id := newID("pack")
	_, err = s.store.DB.Exec(r.Context(), `
		INSERT INTO public.analytics_evidence_packs
		  (id, tenant_id, pack_type, range_from, range_to, status, manifest, content, sha256, signature, key_id, size_bytes, created_by, expires_at)
		VALUES ($1,$2::uuid,$3,$4,$5,'ready',$6::jsonb,$7,$8,$9,$10,$11,$12,now()+interval '7 years')
	`, id, tenantID, packType, req.From, req.To, string(content), content, hex.EncodeToString(sum[:]), signature, keyID, len(content), sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EVIDENCE", "Could not store the evidence pack")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.export", id, "Generated a signed Lens evidence pack", map[string]any{"packType": packType})
	s.emitAnalytics(r.Context(), analytics.Event{
		OccurredAt: time.Now().UTC(), TenantID: tenantID, EventClass: analytics.ClassReport,
		EventType: "analytics.evidence_pack", SourceSystem: "analytics_evidence",
		SourceID: "lens-evidence:" + id,
		Severity: analytics.SeverityInfo, Outcome: analytics.OutcomeSuccess, ActorKind: analytics.ActorAdmin,
		FeatureKey: FeatureAnalyticsCompliance, Bytes: int64Ptr(int64(len(content))),
		Attributes: map[string]string{"packType": packType, "status": "ready",
			"bytes": strconv.Itoa(len(content)), "keyId": keyID, "sha256": hex.EncodeToString(sum[:])},
	})
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status": "ready", "jobId": id, "sha256": hex.EncodeToString(sum[:]),
		"signatureKeyId": keyID,
		"downloadUrl":    "/admin/api/analytics/evidence-packs/" + id + "/download",
	})
}

func (s *Server) findLensEvidencePack(r *http.Request, tenantID, idempotencyKey string) (map[string]any, bool) {
	var id, sha, keyID string
	err := s.store.DB.QueryRow(r.Context(), `
		SELECT id, sha256, key_id FROM public.analytics_evidence_packs
		WHERE tenant_id=$1::uuid AND manifest->>'idempotencyKey'=$2
		  AND created_at > now()-interval '24 hours'
		ORDER BY created_at DESC LIMIT 1
	`, tenantID, idempotencyKey).Scan(&id, &sha, &keyID)
	if err != nil {
		return nil, false
	}
	return map[string]any{
		"status": "ready", "jobId": id, "sha256": sha, "signatureKeyId": keyID,
		"downloadUrl": "/admin/api/analytics/evidence-packs/" + id + "/download", "reused": true,
	}, true
}

func (s *Server) signLensEvidence(ctx context.Context, content []byte) (string, string, error) {
	var sealed, public, keyID string
	err := s.store.DB.QueryRow(ctx, `
		SELECT id, private_sealed, public_key FROM public.analytics_evidence_keys ORDER BY created_at LIMIT 1
	`).Scan(&keyID, &sealed, &public)
	if err != nil {
		publicKey, privateKey, genErr := ed25519.GenerateKey(rand.Reader)
		if genErr != nil {
			return "", "", genErr
		}
		sealedPrivate, sealErr := s.sealSecuritySecret(base64.StdEncoding.EncodeToString(privateKey))
		if sealErr != nil {
			return "", "", sealErr
		}
		keyID = "lens-ed25519-v1"
		public = base64.StdEncoding.EncodeToString(publicKey)
		_, err = s.store.DB.Exec(ctx, `
			INSERT INTO public.analytics_evidence_keys (id, private_sealed, public_key)
			VALUES ($1,$2,$3) ON CONFLICT (id) DO NOTHING
		`, keyID, sealedPrivate, public)
		if err != nil {
			return "", "", err
		}
		// A concurrent request may have created the singleton key first. Always
		// sign with the stored key so every pack verifies against the published
		// public key.
		sealed = sealedPrivate
		if readErr := s.store.DB.QueryRow(ctx, `SELECT private_sealed, public_key FROM public.analytics_evidence_keys WHERE id=$1`, keyID).Scan(&sealed, &public); readErr != nil {
			return "", "", readErr
		}
	}
	plain, err := s.openSecuritySecret(sealed)
	if err != nil {
		return "", "", err
	}
	raw, err := base64.StdEncoding.DecodeString(plain)
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return "", "", fmt.Errorf("invalid evidence signing key")
	}
	signature := ed25519.Sign(ed25519.PrivateKey(raw), content)
	return keyID, base64.StdEncoding.EncodeToString(signature), nil
}

func (s *Server) analyticsLensEvidenceDownload(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id := strings.TrimSpace(r.PathValue("id"))
	var content []byte
	var sha, signature, keyID, packType string
	err := s.store.DB.QueryRow(r.Context(), `
		SELECT content, sha256, signature, key_id, pack_type FROM public.analytics_evidence_packs
		WHERE id=$1 AND tenant_id=$2::uuid
	`, id, sess.ActiveTenantID).Scan(&content, &sha, &signature, &keyID, &packType)
	if err != nil {
		writeError(w, http.StatusNotFound, "EVIDENCE_NOT_FOUND", "Evidence pack not found")
		return
	}
	filename := "alt8mail-lens-" + packType + "-" + id + ".json"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("X-Alt8Mail-SHA256", sha)
	w.Header().Set("X-Alt8Mail-Signature", signature)
	w.Header().Set("X-Alt8Mail-Key-Id", keyID)
	_, _ = w.Write(content)
	s.recordAdminAudit(r.Context(), sess, sess.User, "analytics.evidence_download", id, "Downloaded a signed Lens evidence pack", map[string]any{"packType": packType})
}

func (s *Server) adminLensEvidenceKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.DB.Query(r.Context(), `SELECT id, public_key, created_at FROM public.analytics_evidence_keys ORDER BY created_at`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EVIDENCE_KEYS", "Could not load evidence signing keys")
		return
	}
	defer rows.Close()
	keys := []map[string]any{}
	for rows.Next() {
		var id, public string
		var created time.Time
		if rows.Scan(&id, &public, &created) == nil {
			keys = append(keys, map[string]any{"id": id, "publicKey": public, "createdAt": created.UTC().Format(time.RFC3339), "algorithm": "Ed25519"})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}
