package mailflow

import (
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func validRule() Rule {
	return Rule{
		ID: "rule-1", TenantID: "tenant-1", Name: "Block external sender", RuleType: "transport",
		Enabled: true, Priority: 10, ValidationState: StateValid,
		Conditions: []Condition{{Field: "sender", Operator: "domain_is", Value: "external.test"}},
		Actions:    []Action{{Type: "block", Value: "External sender blocked"}},
	}
}

func TestValidateSupportedRule(t *testing.T) {
	rule := validRule()
	validation := Validate(rule)
	if validation.State != StateValid || len(validation.Errors) != 0 {
		t.Fatalf("validation = %#v", validation)
	}
	if RuleSize(rule) == 0 {
		t.Fatal("rule size was not computed")
	}
}

func TestValidateRejectsUnsupportedAndInvalidRules(t *testing.T) {
	rule := validRule()
	rule.Actions = []Action{{Type: "forward_for_approval"}}
	validation := Validate(rule)
	if validation.State != StateUnsupported || !strings.Contains(validation.Reason, "moderation") {
		t.Fatalf("unsupported action validation = %#v", validation)
	}
	rule = validRule()
	rule.Actions = []Action{{Type: "add_recipients", Recipients: []string{"not-an-email"}}}
	validation = Validate(rule)
	if validation.State != "invalid" || len(validation.Errors) == 0 {
		t.Fatalf("invalid recipient validation = %#v", validation)
	}
	rule = validRule()
	rule.Conditions = []Condition{{Field: "classification", Operator: "equals", Value: "Confidential"}}
	validation = Validate(rule)
	if validation.State != StateUnsupported || validation.Reason == "" {
		t.Fatalf("unsupported condition validation = %#v", validation)
	}
	rule = validRule()
	rule.Actions = []Action{{Type: "add_header", Header: "X-Test\r\nInjected", Value: "x"}}
	validation = Validate(rule)
	if validation.State != "invalid" {
		t.Fatalf("header injection validation = %#v", validation)
	}
}

func TestNormalizeAliases(t *testing.T) {
	rule := validRule()
	rule.Conditions = []Condition{{Field: "from", Operator: "CONTAINS", Value: " External "}}
	Normalize(&rule)
	if rule.Conditions[0].Field != "sender" || rule.Conditions[0].Operator != "contains" || rule.Conditions[0].Value != "External" {
		t.Fatalf("aliases were not normalized: %#v", rule.Conditions[0])
	}
}

func TestEvaluatePriorityStopProcessingAndActions(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	rules := []Rule{
		{
			ID: "low", TenantID: "tenant-1", Name: "low", RuleType: "transport", Enabled: true, Priority: 30,
			ValidationState: StateValid, Conditions: []Condition{{Field: "all", Operator: "always"}},
			Actions: []Action{{Type: "add_header", Header: "X-Low", Value: "1"}},
		},
		{
			ID: "high", TenantID: "tenant-1", Name: "high", RuleType: "transport", Enabled: true, Priority: 10,
			ValidationState: StateValid, Conditions: []Condition{{Field: "all", Operator: "always"}},
			Actions: []Action{{Type: "add_header", Header: "X-High", Value: "1"}},
		},
		{
			ID: "stop", TenantID: "tenant-1", Name: "stop", RuleType: "transport", Enabled: true, Priority: 20, StopProcessing: true,
			ValidationState: StateValid, Conditions: []Condition{{Field: "all", Operator: "always"}},
			Actions: []Action{{Type: "prepend_subject", SubjectPrefix: "[STOP] "}},
		},
		{
			ID: "never", TenantID: "tenant-1", Name: "never", RuleType: "transport", Enabled: true, Priority: 40,
			ValidationState: StateValid, Conditions: []Condition{{Field: "all", Operator: "always"}},
			Actions: []Action{{Type: "block"}},
		},
	}
	matches := EvaluateRules(rules, Message{TenantID: "tenant-1", From: "sender@example.test", Recipients: []string{"user@example.test"}}, now)
	if len(matches) != 2 {
		t.Fatalf("matched %d rules, want 2: %#v", len(matches), matches)
	}
	if matches[0].Rule.ID != "high" || matches[1].Rule.ID != "stop" {
		t.Fatalf("rule order = %s, %s", matches[0].Rule.ID, matches[1].Rule.ID)
	}
	if matches[1].Plan.SubjectPrefix != "[STOP] " {
		t.Fatalf("subject prefix = %q", matches[1].Plan.SubjectPrefix)
	}
}

func TestEvaluateConditionsAndExceptions(t *testing.T) {
	now := time.Now().UTC()
	rule := validRule()
	rule.Conditions = []Condition{
		{Field: "recipient", Operator: "contains", Value: "@example.test"},
		{Field: "subject", Operator: "contains", Value: "invoice"},
		{Field: "size", Operator: "greater_than", Value: "100"},
	}
	rule.Exceptions = []Condition{{Field: "sender", Operator: "equals", Value: "vip@external.test"}}
	message := Message{
		TenantID: "tenant-1", From: "sender@external.test",
		Recipients: []string{"one@example.test", "two@elsewhere.test"},
		Headers:    textproto.MIMEHeader{"Subject": {"Invoice 42"}},
		SizeBytes:  150,
	}
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 1 {
		t.Fatalf("expected a match, got %#v", matches)
	}
	message.From = "vip@external.test"
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 0 {
		t.Fatalf("exception did not suppress the rule: %#v", matches)
	}
}

func TestEvaluateRecipientNegationAndDirection(t *testing.T) {
	now := time.Now().UTC()
	rule := validRule()
	rule.Conditions = []Condition{
		{Field: "direction", Operator: "equals", Value: "outbound"},
		{Field: "recipient", Operator: "not_in_list", Values: []string{"blocked@example.test", "other@example.test"}},
	}
	message := Message{TenantID: "tenant-1", From: "sender@example.test", Recipients: []string{"one@example.test"}, Direction: "outbound"}
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 1 {
		t.Fatalf("outbound recipients should match: %#v", matches)
	}
	message.Recipients = []string{"one@example.test", "blocked@example.test"}
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 0 {
		t.Fatalf("negative recipient condition should fail when any recipient matches: %#v", matches)
	}
}

func TestEvaluateDomainPairAttachmentAndGroup(t *testing.T) {
	now := time.Now().UTC()
	rule := validRule()
	rule.Conditions = []Condition{
		{Field: "domain_pair", Operator: "different_domain"},
		{Field: "attachment", Operator: "extension_is", Value: "pdf"},
		{Field: "sender", Operator: "member_of_group", Value: "finance@example.test"},
	}
	message := Message{
		TenantID: "tenant-1", From: "sender@external.test", Recipients: []string{"user@example.test"},
		Headers: textproto.MIMEHeader{
			"Content-Type": {"multipart/mixed; boundary=b"},
		},
		Body: []byte("--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"invoice.pdf\"\r\n\r\nbody\r\n--b--\r\n"),
		GroupMember: func(group, address string) bool {
			return group == "finance@example.test" && address == "sender@external.test"
		},
	}
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 1 {
		t.Fatalf("expected attachment/group/domain match, got %#v", matches)
	}
	message.GroupMember = func(string, string) bool { return false }
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 0 {
		t.Fatalf("group exception was ignored: %#v", matches)
	}
}

func TestEvaluateBodyDecodesBase64(t *testing.T) {
	now := time.Now().UTC()
	rule := validRule()
	rule.Conditions = []Condition{{Field: "body", Operator: "contains", Value: "account number"}}
	message := Message{
		TenantID: "tenant-1", From: "sender@external.test", Recipients: []string{"user@example.test"},
		Headers: textproto.MIMEHeader{"Content-Transfer-Encoding": {"base64"}},
		Body:    []byte("YWNjb3VudCBudW1iZXI6IDEyMw=="),
	}
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 1 {
		t.Fatalf("base64 body did not match: %#v", matches)
	}
}

func TestPlanActions(t *testing.T) {
	rule := validRule()
	rule.Actions = []Action{
		{Type: "add_recipients", Recipients: []string{"audit@example.test"}},
		{Type: "redirect", Recipients: []string{"review@example.test"}},
		{Type: "prepend_subject", SubjectPrefix: "[REVIEW] "},
		{Type: "prepend_subject", SubjectPrefix: "[EXT] "},
		{Type: "add_header", Header: "X-Test", Value: "yes"},
		{Type: "disclaimer", Text: "Review required."},
		{Type: "incident_report", Severity: "high"},
		{Type: "modify_security", Value: "reviewed"},
	}
	matches := EvaluateRules([]Rule{rule}, Message{TenantID: "tenant-1", From: "sender@external.test", Recipients: []string{"user@example.test"}}, time.Now().UTC())
	if len(matches) != 1 {
		t.Fatalf("expected a match")
	}
	plan := matches[0].Plan
	if len(plan.AddRecipients) != 1 || len(plan.Redirect) != 1 || plan.SubjectPrefix != "[EXT] [REVIEW] " {
		t.Fatalf("unexpected plan: %#v", plan)
	}
	if !plan.Incident || len(plan.SecurityHeaders) != 1 || plan.Disclaimer == "" {
		t.Fatalf("missing actions: %#v", plan)
	}
	if matches[0].Result != ResultModified {
		t.Fatalf("result = %q", matches[0].Result)
	}
}

func TestInactiveAndUnsupportedRulesAreSkipped(t *testing.T) {
	now := time.Now().UTC()
	rule := validRule()
	rule.Actions = []Action{{Type: "block"}}
	rule.ValidationState = StateUnsupported
	if matches := EvaluateRules([]Rule{rule}, Message{TenantID: "tenant-1"}, now); len(matches) != 0 {
		t.Fatal("unsupported rule was evaluated")
	}
	rule.ValidationState = StateValid
	start := now.Add(time.Hour)
	rule.ActiveFrom = &start
	if matches := EvaluateRules([]Rule{rule}, Message{TenantID: "tenant-1"}, now); len(matches) != 0 {
		t.Fatal("inactive rule was evaluated")
	}
}

func TestRegexCondition(t *testing.T) {
	now := time.Now().UTC()
	rule := validRule()
	rule.Conditions = []Condition{{Field: "subject", Operator: "regex", Value: `invoice\s+\d+`}}
	message := Message{TenantID: "tenant-1", Headers: textproto.MIMEHeader{"Subject": {"INVOICE 42"}}}
	if matches := EvaluateRules([]Rule{rule}, message, now); len(matches) != 1 {
		t.Fatalf("regex did not match: %#v", matches)
	}
}
