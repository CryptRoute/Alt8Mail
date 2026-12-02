// Package analytics implements the Alt8Mail Lens data foundation: a typed,
// append-only event stream and the hourly/daily rollups used by paid analytics.
package analytics

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type EventClass string

const (
	ClassMail     EventClass = "mail"
	ClassSecurity EventClass = "security"
	ClassAdmin    EventClass = "admin"
	ClassAI       EventClass = "ai"
	ClassAddon    EventClass = "addon"
	ClassStorage  EventClass = "storage"
	ClassAuth     EventClass = "auth"
	ClassHost     EventClass = "host"
	ClassOps      EventClass = "ops"
	ClassReport   EventClass = "report"
)

type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

type Outcome string

const (
	OutcomeSuccess  Outcome = "success"
	OutcomeFailure  Outcome = "failure"
	OutcomeBlocked  Outcome = "blocked"
	OutcomeDeferred Outcome = "deferred"
	OutcomeUnknown  Outcome = "unknown"
)

type ActorKind string

const (
	ActorUser     ActorKind = "user"
	ActorAdmin    ActorKind = "admin"
	ActorSystem   ActorKind = "system"
	ActorService  ActorKind = "service"
	ActorExternal ActorKind = "external"
)

// Event is the single canonical lens event. Attributes are deliberately
// string-only: low-cardinality dimensions belong in the dedicated columns,
// while optional context stays allowlisted and JSON-encoded.
type Event struct {
	OccurredAt        time.Time
	TenantID          string
	EventClass        EventClass
	EventType         string
	SourceSystem      string
	SourceID          string
	CorrelationID     string
	CorrelationSource string
	Severity          Severity
	Outcome           Outcome
	ActorKind         ActorKind
	ActorID           string
	ActorEmail        string
	ActorEmailHash    string
	SubjectKind       string
	SubjectID         string
	Domain            string
	Mailbox           string
	MessageID         string
	QueueID           string
	IP                string
	UserAgent         string
	FeatureKey        string
	PlanKey           string
	Unit              string
	ValueNum          *float64
	ValueInt          *int64
	CostMicros        *int64
	DurationMS        *int
	Bytes             *int64
	SampleRate        float64
	Attributes        map[string]string
}

// EventSpec declares the minimum shape for one event type. RequiredAttributes
// are keys in Event.Attributes, not arbitrary Go fields.
type EventSpec struct {
	Class              EventClass
	RequiredAttributes []string
	DefaultSeverity    Severity
}

var taxonomy = map[string]EventSpec{
	"mail.accepted":            {ClassMail, []string{"direction", "recipientDomain"}, SeverityInfo},
	"mail.delivered":           {ClassMail, []string{"direction", "recipientDomain"}, SeverityInfo},
	"mail.deferred":            {ClassMail, []string{"direction", "recipientDomain"}, SeverityLow},
	"mail.bounced":             {ClassMail, []string{"direction", "recipientDomain", "bounceType"}, SeverityMedium},
	"mail.rejected":            {ClassMail, []string{"direction", "reasonCode"}, SeverityMedium},
	"mail.blocked":             {ClassMail, []string{"reasonCode"}, SeverityHigh},
	"mail.dlp_blocked":         {ClassMail, []string{"ruleId", "classification"}, SeverityHigh},
	"mail.recalled":            {ClassMail, []string{"scope"}, SeverityInfo},
	"security.report.created":  {ClassSecurity, []string{"reportId", "reason"}, SeverityMedium},
	"security.report.reviewed": {ClassSecurity, []string{"reportId", "decision"}, SeverityMedium},
	"security.block.added":     {ClassSecurity, []string{"scope"}, SeverityHigh},
	"security.block.removed":   {ClassSecurity, []string{"scope"}, SeverityMedium},
	"security.auth_failure":    {ClassSecurity, []string{"mechanism", "direction"}, SeverityLow},
	"security.dlp.hit":         {ClassSecurity, []string{"ruleId", "classification", "action"}, SeverityMedium},
	"security.rspamd_action":   {ClassSecurity, []string{"action"}, SeverityMedium},
	"admin.login":              {ClassAdmin, []string{"result", "method"}, SeverityInfo},
	"admin.action":             {ClassAdmin, []string{"action"}, SeverityInfo},
	"admin.user_action":        {ClassAdmin, []string{"action"}, SeverityInfo},
	"admin.role_changed":       {ClassAdmin, []string{"role"}, SeverityHigh},
	"admin.tenant_switch":      {ClassAdmin, []string{"access"}, SeverityInfo},
	"admin.export":             {ClassAdmin, []string{"exportType"}, SeverityMedium},
	"ai.request":               {ClassAI, []string{"provider", "model", "feature"}, SeverityInfo},
	"ai.error":                 {ClassAI, []string{"provider", "model", "feature", "errorClass"}, SeverityMedium},
	"ai.blocked":               {ClassAI, []string{"feature", "policy", "reasonCode"}, SeverityHigh},
	"ai.budget_threshold":      {ClassAI, []string{"threshold", "feature"}, SeverityHigh},
	"addon.event":              {ClassAddon, []string{"addonId", "eventType"}, SeverityInfo},
	"addon.failed":             {ClassAddon, []string{"addonId", "errorClass"}, SeverityMedium},
	"addon.token_refresh":      {ClassAddon, []string{"addonId", "result"}, SeverityMedium},
	"storage.sample":           {ClassStorage, []string{"volume", "usedBytes", "quotaBytes"}, SeverityInfo},
	"storage.quota_warning":    {ClassStorage, []string{"threshold"}, SeverityMedium},
	"storage.move":             {ClassStorage, []string{"operationId", "result"}, SeverityMedium},
	"auth.login":               {ClassAuth, []string{"method", "result"}, SeverityInfo},
	"auth.mfa":                 {ClassAuth, []string{"method", "result"}, SeverityInfo},
	"auth.session_revoked":     {ClassAuth, []string{"reason", "sessionKind"}, SeverityMedium},
	"auth.sso":                 {ClassAuth, []string{"protocol", "result"}, SeverityInfo},
	"host.deploy":              {ClassHost, []string{"version", "result"}, SeverityHigh},
	"host.cert_reload":         {ClassHost, []string{"host", "result"}, SeverityMedium},
	"host.service_restart":     {ClassHost, []string{"service", "result"}, SeverityMedium},
	"host.config_change":       {ClassHost, []string{"area", "result"}, SeverityHigh},
	"host.storage_sample":      {ClassHost, []string{"volume", "usedBytes", "totalBytes"}, SeverityInfo},
	"host.health":              {ClassHost, []string{"check", "result"}, SeverityInfo},
	"host.backup":              {ClassHost, []string{"backupId", "kind", "result"}, SeverityInfo},
	"host.restore":             {ClassHost, []string{"restoreId", "scope", "result"}, SeverityHigh},
	"ops.siem_delivery":        {ClassOps, []string{"source", "status"}, SeverityInfo},
	"ops.webhook_delivery":     {ClassOps, []string{"status"}, SeverityInfo},
	"ops.worker":               {ClassOps, []string{"worker", "status"}, SeverityInfo},
	"report.delivered":         {ClassReport, []string{"scheduleId", "format"}, SeverityInfo},
	"report.failed":            {ClassReport, []string{"scheduleId", "errorClass"}, SeverityHigh},
	"analytics.api_call":       {ClassReport, []string{"endpoint"}, SeverityInfo},
	"analytics.export":         {ClassReport, []string{"dataset", "status"}, SeverityInfo},
	"analytics.evidence_pack":  {ClassReport, []string{"packType", "status"}, SeverityInfo},
	"plan.limit_hit":           {ClassReport, []string{"feature", "endpoint", "reason"}, SeverityInfo},
}

func specFor(eventType string) (EventSpec, bool) {
	spec, ok := taxonomy[eventType]
	return spec, ok
}

// Validate rejects malformed events before they reach Postgres. The taxonomy is
// intentionally explicit so a typo cannot silently create a new event class.
func (e Event) Validate() error {
	if e.OccurredAt.IsZero() {
		return errors.New("analytics event occurred_at is required")
	}
	spec, ok := specFor(e.EventType)
	if !ok {
		return fmt.Errorf("unknown analytics event type %q", e.EventType)
	}
	if e.EventClass != spec.Class {
		return fmt.Errorf("event %q belongs to class %q, got %q", e.EventType, spec.Class, e.EventClass)
	}
	if strings.TrimSpace(e.SourceSystem) == "" {
		return errors.New("analytics event source_system is required")
	}
	if !validSeverity(e.Severity) {
		return fmt.Errorf("invalid analytics severity %q", e.Severity)
	}
	if !validOutcome(e.Outcome) {
		return fmt.Errorf("invalid analytics outcome %q", e.Outcome)
	}
	if !validActor(e.ActorKind) {
		return fmt.Errorf("invalid analytics actor kind %q", e.ActorKind)
	}
	if strings.TrimSpace(e.TenantID) == "" && e.EventClass != ClassHost && e.EventClass != ClassStorage {
		return errors.New("analytics event tenant_id is required outside host/storage events")
	}
	if e.SampleRate == 0 {
		e.SampleRate = 1
	}
	if e.SampleRate < 0 || e.SampleRate > 1 {
		return fmt.Errorf("invalid analytics sample_rate %v", e.SampleRate)
	}
	if e.ValueNum != nil && e.ValueInt != nil {
		return errors.New("analytics event cannot set both value_num and value_int")
	}
	for _, key := range spec.RequiredAttributes {
		if strings.TrimSpace(e.Attributes[key]) == "" {
			return fmt.Errorf("event %q requires attribute %q", e.EventType, key)
		}
	}
	return nil
}

func validSeverity(value Severity) bool {
	switch value {
	case SeverityInfo, SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical:
		return true
	default:
		return false
	}
}

func validOutcome(value Outcome) bool {
	switch value {
	case OutcomeSuccess, OutcomeFailure, OutcomeBlocked, OutcomeDeferred, OutcomeUnknown:
		return true
	default:
		return false
	}
}

func validActor(value ActorKind) bool {
	switch value {
	case ActorUser, ActorAdmin, ActorSystem, ActorService, ActorExternal:
		return true
	default:
		return false
	}
}

// EventTypes returns a copy of the canonical taxonomy for tests and the health
// endpoint.
func EventTypes() []string {
	types := make([]string, 0, len(taxonomy))
	for eventType := range taxonomy {
		types = append(types, eventType)
	}
	return types
}
