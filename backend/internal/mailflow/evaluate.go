package mailflow

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Plan struct {
	AddRecipients    []string `json:"addRecipients,omitempty"`
	Redirect         []string `json:"redirect,omitempty"`
	SaveCopy         []string `json:"saveCopy,omitempty"`
	BlockReason      string   `json:"blockReason,omitempty"`
	Discard          bool     `json:"discard,omitempty"`
	QuarantineReason string   `json:"quarantineReason,omitempty"`
	AddHeaders       []Header `json:"addHeaders,omitempty"`
	ReplaceHeaders   []Header `json:"replaceHeaders,omitempty"`
	SubjectPrefix    string   `json:"subjectPrefix,omitempty"`
	Disclaimer       string   `json:"disclaimer,omitempty"`
	Incident         bool     `json:"incident,omitempty"`
	IncidentSeverity string   `json:"incidentSeverity,omitempty"`
	SecurityHeaders  []Header `json:"securityHeaders,omitempty"`
	Summary          []string `json:"summary,omitempty"`
}

func (p Plan) Empty() bool {
	return len(p.AddRecipients) == 0 && len(p.Redirect) == 0 && len(p.SaveCopy) == 0 &&
		p.BlockReason == "" && !p.Discard && p.QuarantineReason == "" &&
		len(p.AddHeaders) == 0 && len(p.ReplaceHeaders) == 0 && p.SubjectPrefix == "" &&
		p.Disclaimer == "" && !p.Incident && len(p.SecurityHeaders) == 0
}

func (p Plan) ActionSummary() string {
	return strings.Join(p.Summary, ",")
}

type Message struct {
	TenantID    string
	From        string
	Recipients  []string
	Headers     textproto.MIMEHeader
	Body        []byte
	SizeBytes   int64
	Direction   string
	Attachments []string
	GroupMember func(group, address string) bool
}

type Match struct {
	Rule     Rule          `json:"rule"`
	Plan     Plan          `json:"plan"`
	Result   string        `json:"result"`
	Duration time.Duration `json:"durationMs"`
}

func (m Match) ActionSummary() string {
	if summary := m.Plan.ActionSummary(); summary != "" {
		return summary
	}
	return "match"
}

// EvaluateRules returns the rules that matched in deterministic order. The
// caller applies the plans to the message; this function never changes mail.
func EvaluateRules(rules []Rule, message Message, now time.Time) []Match {
	ordered := append([]Rule(nil), rules...)
	SortRules(ordered)
	message.Attachments = ensureAttachments(message)
	matches := []Match{}
	for _, rule := range ordered {
		if !ruleIsActive(rule, now) {
			continue
		}
		started := time.Now()
		if !ruleMatches(rule, message) {
			continue
		}
		plan := Plan{}
		applyActions(rule.Actions, &plan)
		result := planResult(plan)
		matches = append(matches, Match{
			Rule: rule, Plan: plan, Result: result, Duration: time.Since(started),
		})
		if plan.BlockReason != "" || plan.Discard || rule.StopProcessing {
			break
		}
	}
	return matches
}

func ruleIsActive(rule Rule, now time.Time) bool {
	if !rule.Enabled {
		return false
	}
	if rule.ValidationState == StateUnsupported {
		return false
	}
	now = now.UTC()
	if rule.ActiveFrom != nil && now.Before(rule.ActiveFrom.UTC()) {
		return false
	}
	if rule.ActiveTo != nil && now.After(rule.ActiveTo.UTC()) {
		return false
	}
	return true
}

func ruleMatches(rule Rule, message Message) bool {
	if len(rule.Conditions) == 0 {
		return false
	}
	for _, condition := range rule.Conditions {
		if !evaluateCondition(condition, message) {
			return false
		}
	}
	for _, condition := range rule.Exceptions {
		if evaluateCondition(condition, message) {
			return false
		}
	}
	return true
}

func applyActions(actions []Action, plan *Plan) {
	for _, action := range actions {
		switch action.Type {
		case "add_recipients":
			plan.AddRecipients = appendUnique(plan.AddRecipients, action.Recipients...)
			plan.Summary = append(plan.Summary, fmt.Sprintf("add_recipients:%d", len(action.Recipients)))
		case "redirect":
			plan.Redirect = appendUnique(plan.Redirect, action.Recipients...)
			plan.Summary = append(plan.Summary, fmt.Sprintf("redirect:%d", len(action.Recipients)))
		case "save_copy":
			plan.SaveCopy = appendUnique(plan.SaveCopy, action.Recipients...)
			plan.Summary = append(plan.Summary, fmt.Sprintf("save_copy:%d", len(action.Recipients)))
		case "block":
			plan.BlockReason = action.Value
			if plan.BlockReason == "" {
				plan.BlockReason = "Blocked by an organization transport rule"
			}
			plan.Summary = append(plan.Summary, "block")
		case "discard":
			plan.Discard = true
			plan.Summary = append(plan.Summary, "discard")
		case "quarantine":
			plan.QuarantineReason = action.Value
			if plan.QuarantineReason == "" {
				plan.QuarantineReason = "Quarantined by an organization transport rule"
			}
			plan.Summary = append(plan.Summary, "quarantine")
		case "prepend_subject":
			plan.SubjectPrefix = action.SubjectPrefix + plan.SubjectPrefix
			plan.Summary = append(plan.Summary, "prepend_subject")
		case "add_header":
			plan.AddHeaders = append(plan.AddHeaders, Header{Name: action.Header, Value: action.Value})
			plan.Summary = append(plan.Summary, "add_header:"+action.Header)
		case "replace_header":
			plan.ReplaceHeaders = append(plan.ReplaceHeaders, Header{Name: action.Header, Value: action.Value})
			plan.Summary = append(plan.Summary, "replace_header:"+action.Header)
		case "disclaimer":
			plan.Disclaimer += action.Text
			plan.Summary = append(plan.Summary, "disclaimer")
		case "incident_report":
			plan.Incident = true
			plan.IncidentSeverity = action.Severity
			if plan.IncidentSeverity == "" {
				plan.IncidentSeverity = "medium"
			}
			plan.Summary = append(plan.Summary, "incident_report")
		case "modify_security":
			plan.SecurityHeaders = append(plan.SecurityHeaders, Header{Name: "X-Alt8Mail-Security", Value: action.Value})
			plan.Summary = append(plan.Summary, "modify_security")
		}
	}
}

func planResult(plan Plan) string {
	switch {
	case plan.BlockReason != "":
		return ResultRejected
	case plan.Discard:
		return ResultDiscarded
	case plan.QuarantineReason != "":
		return ResultQuarantined
	case plan.Empty():
		return ResultMatched
	default:
		return ResultModified
	}
}

func appendUnique(values []string, additions ...string) []string {
	seen := make(map[string]bool, len(values)+len(additions))
	for _, value := range values {
		seen[strings.ToLower(value)] = true
	}
	for _, addition := range additions {
		addition = strings.TrimSpace(addition)
		if addition == "" || seen[strings.ToLower(addition)] {
			continue
		}
		seen[strings.ToLower(addition)] = true
		values = append(values, addition)
	}
	return values
}

func evaluateCondition(condition Condition, message Message) bool {
	switch condition.Field {
	case "all":
		return true
	case "direction":
		return compareString(message.Direction, condition.Operator, condition.Value)
	case "sender":
		return matchAddressCondition(message.From, condition, message)
	case "recipient":
		return matchRecipients(message.Recipients, condition, message)
	case "subject":
		return matchHeaderValues(message.Headers.Values("Subject"), condition)
	case "body":
		return matchStringValues([]string{decodeBodyForSearch(message)}, condition)
	case "header":
		return matchHeaderValues(message.Headers.Values(condition.Header), condition)
	case "attachment":
		return matchAttachments(ensureAttachments(message), condition)
	case "size":
		size := message.SizeBytes
		if size <= 0 {
			size = int64(len(message.Body))
		}
		return compareNumber(float64(size), condition)
	case "recipient_count":
		return compareNumber(float64(len(message.Recipients)), condition)
	case "domain_pair":
		return matchDomainPair(message.From, message.Recipients, condition)
	case "sender_domain":
		return compareString(emailDomain(message.From), condition.Operator, condition.Value)
	case "recipient_domain":
		domains := make([]string, 0, len(message.Recipients))
		for _, recipient := range message.Recipients {
			domains = append(domains, emailDomain(recipient))
		}
		return matchDomainValues(domains, condition)
	default:
		return false
	}
}

func matchAddressCondition(address string, condition Condition, message Message) bool {
	if condition.Operator == "member_of_group" {
		return message.GroupMember != nil && message.GroupMember(condition.Value, address)
	}
	return matchStringValues([]string{address}, condition)
}

func matchRecipients(recipients []string, condition Condition, message Message) bool {
	if condition.Operator == "member_of_group" {
		if message.GroupMember == nil {
			return false
		}
		for _, recipient := range recipients {
			if message.GroupMember(condition.Value, recipient) {
				return true
			}
		}
		return false
	}
	negative := isNegativeOperator(condition.Operator)
	if negative {
		for _, recipient := range recipients {
			if matchStringValues([]string{recipient}, condition) == false {
				return false
			}
		}
		return len(recipients) > 0
	}
	for _, recipient := range recipients {
		if matchStringValues([]string{recipient}, condition) {
			return true
		}
	}
	return false
}

func isNegativeOperator(operator string) bool {
	return operator == "not_equals" || operator == "not_contains" || operator == "not_in_list"
}

func matchHeaderValues(values []string, condition Condition) bool {
	if len(values) == 0 {
		values = []string{""}
	}
	return matchStringValues(values, condition)
}

func matchStringValues(values []string, condition Condition) bool {
	if len(values) == 0 {
		values = []string{""}
	}
	negative := isNegativeOperator(condition.Operator)
	if negative {
		for _, value := range values {
			if !compareString(value, condition.Operator, condition.Value, condition.Values...) {
				return false
			}
		}
		return true
	}
	for _, value := range values {
		if compareString(value, condition.Operator, condition.Value, condition.Values...) {
			return true
		}
	}
	return false
}

func matchDomainValues(values []string, condition Condition) bool {
	if len(values) == 0 {
		values = []string{""}
	}
	negative := isNegativeOperator(condition.Operator)
	if negative {
		for _, value := range values {
			if !compareString(value, condition.Operator, condition.Value, condition.Values...) {
				return false
			}
		}
		return true
	}
	for _, value := range values {
		if compareString(value, condition.Operator, condition.Value, condition.Values...) {
			return true
		}
	}
	return false
}

func matchAttachments(attachments []string, condition Condition) bool {
	if condition.Operator == "has_attachment" {
		return len(attachments) > 0
	}
	negative := isNegativeOperator(condition.Operator)
	if negative {
		for _, attachment := range attachments {
			if attachmentMatches(attachment, condition) {
				return false
			}
		}
		return true
	}
	for _, attachment := range attachments {
		if attachmentMatches(attachment, condition) {
			return true
		}
	}
	return false
}

func attachmentMatches(attachment string, condition Condition) bool {
	if condition.Operator == "extension_is" {
		extension := ""
		if index := strings.LastIndex(attachment, "."); index >= 0 {
			extension = strings.TrimPrefix(strings.ToLower(attachment[index:]), ".")
		}
		return extension != "" && extension == strings.ToLower(condition.Value)
	}
	return compareString(attachment, condition.Operator, condition.Value, condition.Values...)
}

func matchDomainPair(sender string, recipients []string, condition Condition) bool {
	senderDomain := emailDomain(sender)
	for _, recipient := range recipients {
		recipientDomain := emailDomain(recipient)
		if senderDomain == "" || recipientDomain == "" {
			continue
		}
		same := strings.EqualFold(senderDomain, recipientDomain)
		if condition.Operator == "same_domain" && same {
			return true
		}
		if condition.Operator == "different_domain" && !same {
			return true
		}
	}
	return false
}

func compareNumber(value float64, condition Condition) bool {
	expected, err := strconv.ParseFloat(strings.TrimSpace(condition.Value), 64)
	if err != nil {
		return false
	}
	switch condition.Operator {
	case "greater_than":
		return value > expected
	case "less_than":
		return value < expected
	case "greater_or_equal":
		return value >= expected
	case "less_or_equal":
		return value <= expected
	default:
		return false
	}
}

func compareString(value, operator, expected string, lists ...string) bool {
	rawExpected := strings.TrimSpace(expected)
	value = strings.ToLower(strings.TrimSpace(value))
	expected = strings.ToLower(rawExpected)
	switch operator {
	case "equals":
		return value == expected
	case "not_equals":
		return value != expected
	case "contains":
		return strings.Contains(value, expected)
	case "not_contains":
		return !strings.Contains(value, expected)
	case "starts_with":
		return strings.HasPrefix(value, expected)
	case "ends_with":
		return strings.HasSuffix(value, expected)
	case "regex":
		compiled, err := compileRegex(rawExpected)
		return err == nil && compiled.MatchString(value)
	case "domain_is":
		return emailDomain(value) == expected || strings.TrimPrefix(expected, "@") == emailDomain(value)
	case "domain_in", "in_list", "not_in_list":
		matched := false
		for _, candidate := range lists {
			candidate = strings.ToLower(strings.TrimSpace(candidate))
			if candidate == "" {
				continue
			}
			if emailDomain(value) == candidate || value == candidate {
				matched = true
				break
			}
		}
		if operator == "not_in_list" {
			return !matched
		}
		return matched
	default:
		return false
	}
}

func emailDomain(address string) string {
	address = strings.ToLower(strings.TrimSpace(address))
	index := strings.LastIndex(address, "@")
	if index < 0 || index == len(address)-1 {
		return ""
	}
	return address[index+1:]
}

func ensureAttachments(message Message) []string {
	if message.Attachments != nil {
		return message.Attachments
	}
	return AttachmentNames(message.Headers, message.Body)
}

func decodeBodyForSearch(message Message) string {
	return decodePartBody(message.Headers, message.Body)
}

func decodePartBody(headers textproto.MIMEHeader, body []byte) string {
	encoding := strings.ToLower(strings.TrimSpace(headers.Get("Content-Transfer-Encoding")))
	switch encoding {
	case "base64":
		cleaned := strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, string(body))
		if decoded, err := base64.StdEncoding.DecodeString(cleaned); err == nil {
			return string(decoded)
		}
	case "quoted-printable":
		if decoded, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(body))); err == nil {
			return string(decoded)
		}
	}
	return string(body)
}

// AttachmentNames extracts attachment filenames from common MIME layouts.
// It is deliberately bounded and never returns message content.
func AttachmentNames(headers textproto.MIMEHeader, body []byte) []string {
	names := []string{}
	parseAttachmentPart(headers, body, &names, 0)
	return uniqueNames(names)
}

func parseAttachmentPart(headers textproto.MIMEHeader, body []byte, names *[]string, depth int) {
	if depth > 4 || len(*names) >= 100 {
		return
	}
	disposition := headers.Get("Content-Disposition")
	filename := ""
	if disposition != "" {
		if _, params, err := mime.ParseMediaType(disposition); err == nil {
			filename = params["filename"]
		}
	}
	mediaType, params, _ := mime.ParseMediaType(headers.Get("Content-Type"))
	if filename == "" {
		filename = params["name"]
	}
	if filename != "" {
		if decoded, err := new(mime.WordDecoder).DecodeHeader(filename); err == nil {
			filename = decoded
		}
		if filename = strings.TrimSpace(filename); filename != "" {
			*names = append(*names, filename)
		}
	}
	if !strings.HasPrefix(strings.ToLower(mediaType), "multipart/") || params["boundary"] == "" {
		return
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			return
		}
		partBody, readErr := io.ReadAll(io.LimitReader(part, 4<<20))
		_ = part.Close()
		if readErr != nil {
			return
		}
		parseAttachmentPart(part.Header, partBody, names, depth+1)
	}
}

func uniqueNames(names []string) []string {
	result := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, name)
	}
	return result
}
