// Package mailflow defines the tenant transport-rule schema and the ordered
// evaluator shared by the admin API, dry-run previews and the a8m-flowd milter.
package mailflow

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	StateValid       = "valid"
	StateWarning     = "warning"
	StateUnsupported = "unsupported"

	ResultMatched      = "matched"
	ResultModified     = "modified"
	ResultRejected     = "rejected"
	ResultDiscarded    = "discarded"
	ResultQuarantined  = "quarantined"
	ResultError        = "error"
	ResultLoopGuarded  = "loop_guarded"
	MaxConditions      = 20
	MaxActions         = 20
	MaxRecipients      = 20
	MaxTextLength      = 2000
	MaxDisclaimerBytes = 10000
)

var supportedConditionFields = map[string][]string{
	"all":              {"always"},
	"direction":        {"equals", "not_equals"},
	"sender":           {"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "regex", "domain_is", "domain_in", "in_list", "not_in_list", "member_of_group"},
	"recipient":        {"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "regex", "domain_is", "domain_in", "in_list", "not_in_list", "member_of_group"},
	"subject":          {"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "regex"},
	"body":             {"contains", "not_contains", "equals", "not_equals", "regex"},
	"header":           {"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "regex"},
	"attachment":       {"has_attachment", "equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "extension_is"},
	"size":             {"greater_than", "less_than", "greater_or_equal", "less_or_equal"},
	"recipient_count":  {"greater_than", "less_than", "greater_or_equal", "less_or_equal"},
	"domain_pair":      {"same_domain", "different_domain"},
	"sender_domain":    {"equals", "not_equals", "domain_is", "in_list", "not_in_list"},
	"recipient_domain": {"equals", "not_equals", "domain_is", "domain_in", "in_list", "not_in_list"},
}

var conditionAliases = map[string]string{
	"from":                  "sender",
	"to":                    "recipient",
	"any_recipient":         "recipient",
	"message_headers":       "header",
	"message_header":        "header",
	"message_size":          "size",
	"attachment_name":       "attachment",
	"sender_recipient_pair": "domain_pair",
	"apply_to_all":          "all",
}

var unsupportedConditionFields = map[string]string{
	"classification":    "Message classification conditions are not available in this release",
	"importance":        "Importance conditions are not available in this release",
	"message_type":      "Message type conditions are not available in this release",
	"rights_protection": "Rights-protection conditions require Information Rights Management, which Alt8Mail does not support",
	"ome":               "Outlook Message Encryption conditions are not supported",
}

var supportedActions = map[string]bool{
	"add_recipients":  true,
	"redirect":        true,
	"block":           true,
	"discard":         true,
	"quarantine":      true,
	"prepend_subject": true,
	"add_header":      true,
	"replace_header":  true,
	"disclaimer":      true,
	"incident_report": true,
	"save_copy":       true,
	"modify_security": true,
}

var unsupportedActions = map[string]string{
	"forward_for_approval": "Approval workflow actions require the moderation queue, which is not enabled in this release",
	"notify_recipient":     "Standalone recipient notifications require the notification queue; use a header or incident report instead",
	"remove_header":        "Removing headers is not exposed by the milter protocol; replace the header instead",
	"modify_properties":    "Generic property modification is not supported; use a specific header action",
	"rights_protect":       "Rights protection/Information Rights Management is not supported",
	"ome":                  "Outlook Message Encryption is not supported",
}

type Rule struct {
	ID                  string      `json:"id"`
	TenantID            string      `json:"tenantId,omitempty"`
	Name                string      `json:"name"`
	Description         string      `json:"description,omitempty"`
	RuleType            string      `json:"ruleType"`
	Enabled             bool        `json:"enabled"`
	Priority            int         `json:"priority"`
	StopProcessing      bool        `json:"stopProcessing"`
	Conditions          []Condition `json:"conditions"`
	Exceptions          []Condition `json:"exceptions"`
	Actions             []Action    `json:"actions"`
	ValidationState     string      `json:"validationState"`
	UnsupportedReason   string      `json:"unsupportedReason,omitempty"`
	ActiveFrom          *time.Time  `json:"activeFrom,omitempty"`
	ActiveTo            *time.Time  `json:"activeTo,omitempty"`
	SizeBytes           int64       `json:"sizeBytes"`
	LastExecutedAt      *time.Time  `json:"lastExecutedAt,omitempty"`
	LastExecutionStatus string      `json:"lastExecutionStatus,omitempty"`
	CreatedBy           string      `json:"createdBy,omitempty"`
	UpdatedBy           string      `json:"updatedBy,omitempty"`
	CreatedAt           time.Time   `json:"createdAt,omitempty"`
	UpdatedAt           time.Time   `json:"updatedAt,omitempty"`
}

type Condition struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Value    string   `json:"value,omitempty"`
	Values   []string `json:"values,omitempty"`
	Header   string   `json:"header,omitempty"`
}

type Action struct {
	Type          string   `json:"type"`
	Recipients    []string `json:"recipients,omitempty"`
	SubjectPrefix string   `json:"subjectPrefix,omitempty"`
	Header        string   `json:"header,omitempty"`
	Value         string   `json:"value,omitempty"`
	Text          string   `json:"text,omitempty"`
	Severity      string   `json:"severity,omitempty"`
}

type Validation struct {
	State    string   `json:"state"`
	Reason   string   `json:"reason,omitempty"`
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

func (v Validation) OK() bool {
	return len(v.Errors) == 0 && v.State != StateUnsupported
}

// Normalize trims and canonicalizes a rule in place. It never fills defaults
// that would change an author's intent beyond documented aliases.
func Normalize(rule *Rule) {
	if rule == nil {
		return
	}
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Description = strings.TrimSpace(rule.Description)
	if rule.RuleType == "" {
		rule.RuleType = "transport"
	}
	for index := range rule.Conditions {
		normalizeCondition(&rule.Conditions[index])
	}
	for index := range rule.Exceptions {
		normalizeCondition(&rule.Exceptions[index])
	}
	for index := range rule.Actions {
		normalizeAction(&rule.Actions[index])
	}
	if rule.ActiveFrom != nil {
		value := rule.ActiveFrom.UTC()
		rule.ActiveFrom = &value
	}
	if rule.ActiveTo != nil {
		value := rule.ActiveTo.UTC()
		rule.ActiveTo = &value
	}
}

func normalizeCondition(condition *Condition) {
	if condition == nil {
		return
	}
	condition.Field = strings.ToLower(strings.TrimSpace(condition.Field))
	if alias, ok := conditionAliases[condition.Field]; ok {
		condition.Field = alias
	}
	condition.Operator = strings.ToLower(strings.TrimSpace(condition.Operator))
	condition.Value = strings.TrimSpace(condition.Value)
	condition.Header = strings.TrimSpace(condition.Header)
	values := make([]string, 0, len(condition.Values))
	for _, value := range condition.Values {
		value = strings.TrimSpace(value)
		if value != "" {
			values = append(values, value)
		}
	}
	condition.Values = values
	if condition.Operator == "domain_in" || condition.Operator == "in_list" || condition.Operator == "not_in_list" {
		if len(condition.Values) == 0 && condition.Value != "" {
			for _, value := range strings.FieldsFunc(condition.Value, func(r rune) bool { return r == ',' || r == ';' }) {
				if value = strings.TrimSpace(value); value != "" {
					condition.Values = append(condition.Values, value)
				}
			}
			condition.Value = ""
		}
	}
	if condition.Operator == "extension_is" {
		condition.Value = strings.TrimPrefix(strings.ToLower(condition.Value), ".")
	}
	if condition.Field == "domain_pair" {
		condition.Value = strings.ToLower(condition.Value)
	}
}

func normalizeAction(action *Action) {
	if action == nil {
		return
	}
	action.Type = strings.ToLower(strings.TrimSpace(action.Type))
	action.Header = strings.TrimSpace(action.Header)
	action.Value = strings.TrimSpace(action.Value)
	action.Text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(action.Text, "\r\n", "\n"), "\r", "\n"))
	action.SubjectPrefix = strings.TrimSpace(action.SubjectPrefix)
	action.Severity = strings.ToLower(strings.TrimSpace(action.Severity))
	recipients := make([]string, 0, len(action.Recipients))
	seen := map[string]bool{}
	for _, recipient := range action.Recipients {
		recipient = strings.ToLower(strings.TrimSpace(recipient))
		if recipient == "" || seen[recipient] {
			continue
		}
		seen[recipient] = true
		recipients = append(recipients, recipient)
	}
	action.Recipients = recipients
}

// Validate applies the strict allowlisted rule schema.
func Validate(rule Rule) Validation {
	Normalize(&rule)
	validation := Validation{State: StateValid}
	addError := func(message string) { validation.Errors = append(validation.Errors, message) }
	unsupported := func(reason string) {
		validation.State = StateUnsupported
		if validation.Reason == "" {
			validation.Reason = reason
		}
	}
	if rule.Name == "" || len(rule.Name) > 120 {
		addError("Rule name must be between 1 and 120 characters")
	}
	if rule.Description != "" && len(rule.Description) > 1000 {
		addError("Rule description must be 1000 characters or fewer")
	}
	if rule.RuleType != "" && rule.RuleType != "transport" {
		addError("Only transport rules are supported")
	}
	if rule.Priority < 0 || rule.Priority > 100000 {
		addError("Priority must be between 0 and 100000")
	}
	if rule.ActiveFrom != nil && rule.ActiveTo != nil && !rule.ActiveFrom.Before(*rule.ActiveTo) {
		addError("The activation start must be before the activation end")
	}
	if len(rule.Conditions) == 0 {
		addError("Add at least one condition")
	}
	if len(rule.Conditions) > MaxConditions {
		addError(fmt.Sprintf("A rule can have at most %d conditions", MaxConditions))
	}
	if len(rule.Exceptions) > MaxConditions {
		addError(fmt.Sprintf("A rule can have at most %d exceptions", MaxConditions))
	}
	if len(rule.Actions) == 0 {
		addError("Add at least one action")
	}
	if len(rule.Actions) > MaxActions {
		addError(fmt.Sprintf("A rule can have at most %d actions", MaxActions))
	}
	for index, condition := range rule.Conditions {
		validateCondition(condition, fmt.Sprintf("Condition %d", index+1), addError, unsupported)
	}
	for index, condition := range rule.Exceptions {
		validateCondition(condition, fmt.Sprintf("Exception %d", index+1), addError, unsupported)
	}
	for index, action := range rule.Actions {
		validateAction(action, fmt.Sprintf("Action %d", index+1), addError, unsupported)
	}
	if len(validation.Errors) > 0 {
		validation.State = "invalid"
		if validation.Reason == "" {
			validation.Reason = validation.Errors[0]
		}
		return validation
	}
	if validation.State == StateUnsupported {
		return validation
	}
	if len(validation.Warnings) > 0 {
		validation.State = StateWarning
		if validation.Reason == "" {
			validation.Reason = validation.Warnings[0]
		}
	}
	return validation
}

func validateCondition(condition Condition, label string, addError func(string), unsupported func(string)) {
	if reason, ok := unsupportedConditionFields[condition.Field]; ok {
		unsupported(reason)
		return
	}
	operators, ok := supportedConditionFields[condition.Field]
	if !ok {
		addError(label + " has an unsupported field")
		return
	}
	allowed := false
	for _, operator := range operators {
		if condition.Operator == operator {
			allowed = true
			break
		}
	}
	if !allowed {
		addError(fmt.Sprintf("%s uses an unsupported operator for %s", label, condition.Field))
		return
	}
	switch condition.Field {
	case "all", "domain_pair":
		return
	case "header":
		if !validHeaderName(condition.Header) {
			addError(label + " needs a valid header name")
		}
	case "direction":
		if condition.Value != "inbound" && condition.Value != "outbound" && condition.Value != "internal" && condition.Value != "external" {
			addError(label + " must be inbound, outbound, internal or external")
		}
	case "size", "recipient_count":
		if _, err := parseNumber(condition.Value); err != nil {
			addError(label + " needs a numeric value")
		}
	case "sender", "recipient":
		if condition.Operator == "member_of_group" {
			if !validEmail(condition.Value) && !validIdentifier(condition.Value) {
				addError(label + " needs a group email or identifier")
			}
			return
		}
	case "attachment":
		if condition.Operator == "has_attachment" {
			return
		}
	}
	if condition.Operator == "domain_in" || condition.Operator == "in_list" || condition.Operator == "not_in_list" {
		if len(condition.Values) == 0 {
			addError(label + " needs at least one value")
		}
		if len(condition.Values) > 50 {
			addError(label + " has too many values")
		}
		for _, value := range condition.Values {
			if len(value) > 320 {
				addError(label + " has a value that is too long")
			}
		}
		return
	}
	if condition.Operator == "regex" {
		if _, err := compileRegex(condition.Value); err != nil {
			addError(label + " contains an invalid regular expression")
		}
		return
	}
	if condition.Field != "all" && condition.Field != "domain_pair" && condition.Operator != "has_attachment" &&
		condition.Operator != "same_domain" && condition.Operator != "different_domain" && condition.Value == "" {
		addError(label + " needs a value")
	}
	if len(condition.Value) > MaxTextLength {
		addError(label + " has a value that is too long")
	}
}

func validateAction(action Action, label string, addError func(string), unsupported func(string)) {
	if reason, ok := unsupportedActions[action.Type]; ok {
		unsupported(reason)
		return
	}
	if !supportedActions[action.Type] {
		addError(label + " uses an unsupported action")
		return
	}
	switch action.Type {
	case "add_recipients", "redirect", "save_copy":
		if len(action.Recipients) == 0 {
			addError(label + " needs at least one recipient")
		}
		if len(action.Recipients) > MaxRecipients {
			addError(fmt.Sprintf("%s can target at most %d recipients", label, MaxRecipients))
		}
		for _, recipient := range action.Recipients {
			if !validEmail(recipient) {
				addError(label + " contains an invalid email address")
				return
			}
		}
	case "block", "discard", "quarantine":
		if len(action.Value) > 300 {
			addError(label + " reason is too long")
		}
	case "prepend_subject":
		if action.SubjectPrefix == "" || len(action.SubjectPrefix) > 200 || hasCRLF(action.SubjectPrefix) {
			addError(label + " needs a subject prefix without line breaks")
		}
	case "add_header", "replace_header":
		if !validHeaderName(action.Header) {
			addError(label + " needs a valid header name")
		}
		if action.Value == "" || len(action.Value) > 1000 || hasCRLF(action.Value) {
			addError(label + " needs a header value without line breaks")
		}
	case "disclaimer":
		if action.Text == "" || len(action.Text) > MaxDisclaimerBytes {
			addError(label + " needs disclaimer text")
		}
	case "incident_report":
		switch action.Severity {
		case "", "low", "medium", "high", "critical":
		default:
			addError(label + " severity must be low, medium, high or critical")
		}
		if len(action.Value) > 500 || hasCRLF(action.Value) {
			addError(label + " description is invalid")
		}
	case "modify_security":
		if action.Value == "" || len(action.Value) > 200 || hasCRLF(action.Value) {
			addError(label + " needs a security value without line breaks")
		}
	}
}

func validEmail(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 320 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	if err != nil || !strings.EqualFold(address.Address, value) || !strings.Contains(address.Address, "@") {
		return false
	}
	return true
}

func validIdentifier(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 120 {
		return false
	}
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_' || char == '.' || char == '@' {
			continue
		}
		return false
	}
	return true
}

func validHeaderName(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 100 {
		return false
	}
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' {
			continue
		}
		return false
	}
	return true
}

func hasCRLF(value string) bool {
	return strings.ContainsAny(value, "\r\n")
}

func parseNumber(value string) (float64, error) {
	number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0, err
	}
	if number < 0 {
		return 0, fmt.Errorf("negative")
	}
	return number, nil
}

var (
	regexCacheMu sync.RWMutex
	regexCache   = map[string]*regexp.Regexp{}
)

func compileRegex(value string) (*regexp.Regexp, error) {
	regexCacheMu.RLock()
	compiled, ok := regexCache[value]
	regexCacheMu.RUnlock()
	if ok {
		return compiled, nil
	}
	compiled, err := regexp.Compile("(?i)" + value)
	if err != nil {
		return nil, err
	}
	regexCacheMu.Lock()
	regexCache[value] = compiled
	regexCacheMu.Unlock()
	return compiled, nil
}

// RuleSize returns the serialized size used by the admin list.
func RuleSize(rule Rule) int64 {
	encoded, err := json.Marshal(struct {
		Conditions []Condition `json:"conditions"`
		Exceptions []Condition `json:"exceptions"`
		Actions    []Action    `json:"actions"`
	}{rule.Conditions, rule.Exceptions, rule.Actions})
	if err != nil {
		return 0
	}
	return int64(len(encoded))
}

// SortRules orders rules deterministically by priority, creation time and ID.
func SortRules(rules []Rule) {
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].Priority != rules[j].Priority {
			return rules[i].Priority < rules[j].Priority
		}
		if !rules[i].CreatedAt.Equal(rules[j].CreatedAt) {
			return rules[i].CreatedAt.Before(rules[j].CreatedAt)
		}
		return rules[i].ID < rules[j].ID
	})
}
