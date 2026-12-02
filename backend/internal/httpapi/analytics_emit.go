package httpapi

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/analytics"
)

func (s *Server) emitAnalytics(ctx context.Context, event analytics.Event) {
	if s == nil || s.analyticsEmitter == nil {
		return
	}
	if err := s.analyticsEmitter.Emit(ctx, event); err != nil && s.logger != nil {
		s.logger.Debug("analytics event dropped", "event", event.EventType, "err", err)
	}
}

func adminAnalyticsEvent(id int64, tenantID, actorID, actorEmail, action, target, ip, ua, correlationID string, at time.Time) analytics.Event {
	lower := strings.ToLower(action)
	outcome := analytics.OutcomeSuccess
	if strings.Contains(lower, "fail") || strings.Contains(lower, "denied") || strings.Contains(lower, "blocked") {
		outcome = analytics.OutcomeFailure
	}
	eventType := "admin.action"
	attrs := map[string]string{"action": action}
	severity := analytics.SeverityInfo
	switch {
	case strings.Contains(lower, "login"):
		eventType = "admin.login"
		attrs["method"] = "password"
		attrs["result"] = string(outcome)
	case strings.Contains(lower, "role"):
		eventType = "admin.role_changed"
		attrs["role"] = firstNonEmpty(strings.TrimSpace(target), "unknown")
		severity = analytics.SeverityHigh
	case strings.Contains(lower, "tenant_switch"):
		eventType = "admin.tenant_switch"
		attrs["access"] = "switch"
	case strings.Contains(lower, "export"):
		eventType = "admin.export"
		attrs["exportType"] = action
		severity = analytics.SeverityMedium
	}
	return analytics.Event{
		OccurredAt: at, TenantID: tenantID, EventClass: analytics.ClassAdmin, EventType: eventType,
		SourceSystem: "admin_audit_log", SourceID: "admin-audit:" + strconv.FormatInt(id, 10),
		CorrelationID: correlationID, Severity: severity, Outcome: outcome,
		ActorKind: analytics.ActorAdmin, ActorID: actorID, ActorEmail: actorEmail, IP: ip, UserAgent: ua,
		Attributes: attrs,
	}
}

func userAuditAnalyticsEvent(id int64, user userRecord, action, ip, ua string, at time.Time) analytics.Event {
	lower := strings.ToLower(action)
	outcome := analytics.OutcomeSuccess
	if strings.Contains(lower, "fail") || strings.Contains(lower, "denied") || strings.Contains(lower, "blocked") {
		outcome = analytics.OutcomeFailure
	}
	if strings.HasPrefix(lower, "auth.") {
		eventType := "auth.login"
		method := "password"
		if strings.Contains(lower, "2fa") || strings.Contains(lower, "webauthn") || strings.Contains(lower, "passkey") {
			eventType = "auth.mfa"
			method = "mfa"
		}
		attrs := map[string]string{"method": method, "result": string(outcome)}
		return analytics.Event{
			OccurredAt: at, TenantID: user.TenantID, EventClass: analytics.ClassAuth, EventType: eventType,
			SourceSystem: "audit_log", SourceID: "audit:" + strconv.FormatInt(id, 10),
			Severity: analytics.SeverityInfo, Outcome: outcome,
			ActorKind: analytics.ActorUser, ActorID: user.ID, ActorEmail: user.Email, IP: ip, UserAgent: ua,
			Attributes: attrs,
		}
	}
	return analytics.Event{
		OccurredAt: at, TenantID: user.TenantID, EventClass: analytics.ClassAdmin, EventType: "admin.user_action",
		SourceSystem: "audit_log", SourceID: "audit:" + strconv.FormatInt(id, 10),
		Severity: analytics.SeverityInfo, Outcome: outcome,
		ActorKind: analytics.ActorUser, ActorID: user.ID, ActorEmail: user.Email, IP: ip, UserAgent: ua,
		Attributes: map[string]string{"action": action},
	}
}
