package httpapi

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/CryptRoute/Alt8Mail/backend/internal/licensing"
)

const (
	FeatureRecipientScheduling = licensing.FeatureRecipientScheduling
	FeatureFollowUps           = licensing.FeatureFollowUps
	FeatureTemplateGallery     = licensing.FeatureTemplateGallery
	FeatureDeliverability      = licensing.FeatureDeliverability
	FeatureCampaignTracking    = licensing.FeatureCampaignTracking
	FeatureAITriage            = licensing.FeatureAITriage
	FeatureAIObligations       = licensing.FeatureAIObligations
	FeatureAISearch            = licensing.FeatureAISearch
	FeatureAIMeetingPrep       = licensing.FeatureAIMeetingPrep
	FeatureOfficeAI            = licensing.FeatureOfficeAI
	FeatureAIPolicyAssist      = licensing.FeatureAIPolicyAssist
	FeatureMCPGovernance       = licensing.FeatureMCPGovernance
	FeatureAIBudget            = licensing.FeatureAIBudget
	FeatureDLPAdvanced         = licensing.FeatureDLPAdvanced
	FeatureEDiscovery          = licensing.FeatureEDiscovery
	FeatureBYOK                = licensing.FeatureBYOK
	FeatureFileGovernance      = licensing.FeatureFileGovernance
	FeatureAuditExport         = licensing.FeatureAuditExport
	FeatureCRMSync             = licensing.FeatureCRMSync
	FeatureMigration           = licensing.FeatureMigration
	FeatureAnalytics           = licensing.FeatureAnalytics
	FeatureAnalyticsCompliance = licensing.FeatureAnalyticsCompliance
	FeatureAnalyticsBenchmarks = licensing.FeatureAnalyticsBenchmarks
	FeatureAnalyticsWarehouse  = licensing.FeatureAnalyticsWarehouse
	FeatureSecurityAwareness   = licensing.FeatureSecurityAwareness
	FeatureSupportOps          = licensing.FeatureSupportOps
	FeatureTransportRules      = licensing.FeatureTransportRules
	FeatureConnectors          = licensing.FeatureConnectors
	FeatureRemoteDomains       = licensing.FeatureRemoteDomains
	FeatureMailFlow            = licensing.FeatureMailFlow
	FeatureAIGovernance        = licensing.FeatureAIGovernance
)

var paidFeatureKeys = licensing.PaidFeatureKeys

func (s *Server) featureDetails(feature string) map[string]any {
	details := map[string]any{"feature": feature}
	if descriptor, ok := licensing.FeatureByKey(feature); ok {
		details["label"] = descriptor.Label
		details["group"] = descriptor.Group
	}
	if base := strings.TrimRight(strings.TrimSpace(s.cfg.LicensePortalURL), "/"); base != "" {
		details["upgradeUrl"] = base + "/upgrade?feature=" + url.QueryEscape(feature)
	}
	return details
}

func (s *Server) writeFeatureRequired(w http.ResponseWriter, feature, message string) {
	if strings.TrimSpace(message) == "" {
		message = "This capability requires a paid Alt8Mail license. Contact your administrator or upgrade the license."
	}
	writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{
		"code": "FEATURE_REQUIRED", "message": message, "details": s.featureDetails(feature),
	}})
}

func (s *Server) writeSeatRequired(w http.ResponseWriter, feature string) {
	writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{
		"code":    "LICENSE_SEAT_REQUIRED",
		"message": "This capability requires a license seat. Ask an administrator to assign one to your account, or use an owner, postmaster, administrator or admin mailbox.",
		"details": map[string]any{
			"feature": feature, "seatMode": "assigned",
			"reason": "unassigned",
		},
	}})
}

func featureGate(s *Server, feature string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.entitled(feature) {
			s.writeFeatureRequired(w, feature, "This capability ("+feature+") is not included in the active Alt8Mail license. Contact your administrator or upgrade the license.")
			return
		}
		allowed, _, err := s.seatAllowsRequest(r)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("license seat check failed", "feature", feature, "err", err)
			}
			writeError(w, http.StatusServiceUnavailable, "LICENSE_SEAT_CHECK", "Could not verify the license seat assignment")
			return
		}
		if !allowed {
			s.writeSeatRequired(w, feature)
			return
		}
		next(w, r)
	}
}

func (s *Server) userFeature(feature string, next http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(featureGate(s, feature, next))
}

func (s *Server) adminFeature(permission, feature string, next http.HandlerFunc) http.HandlerFunc {
	return s.adminRequirePermission(permission, featureGate(s, feature, next))
}

// paidAdminRoute registers an admin route only when the private paid module is
// linked and the active license contains the feature key. Community builds and
// licenses without the key return 404 rather than an advertisement of a
// capability the customer did not buy.
func (s *Server) paidAdminRoute(mux *http.ServeMux, pattern, permission, feature string, handler http.HandlerFunc) {
	if !s.enterpriseAvailable() || !s.entitled(feature) {
		return
	}
	mux.HandleFunc(pattern, s.adminFeature(permission, feature, handler))
}

func (s *Server) requireFeature(feature string) http.HandlerFunc {
	return featureGate(s, feature, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Server) missingPaidFeatures() []string {
	missing := []string{}
	for _, feature := range paidFeatureKeys {
		if !s.entitled(feature) {
			missing = append(missing, feature)
		}
	}
	return missing
}
