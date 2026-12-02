package flowd

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/textproto"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailflow"
	"github.com/CryptRoute/Alt8Mail/backend/internal/remotedomain"
	"github.com/emersion/go-milter"
)

const flowRuleHeader = "X-Alt8Mail-Flow-Rule"

type Engine struct {
	cache       *Cache
	logger      *slog.Logger
	maxBodySize int
}

func NewEngine(cache *Cache, logger *slog.Logger, maxBodyMB int) *Engine {
	if maxBodyMB < 1 {
		maxBodyMB = 8
	}
	if maxBodyMB > 64 {
		maxBodyMB = 64
	}
	return &Engine{cache: cache, logger: logger, maxBodySize: maxBodyMB << 20}
}

func (e *Engine) NewSession() *Session {
	return &Session{engine: e}
}

func (e *Engine) Server() *milter.Server {
	return &milter.Server{
		NewMilter: func() milter.Milter { return e.NewSession() },
		Actions: milter.OptAddHeader | milter.OptChangeHeader | milter.OptAddRcpt |
			milter.OptRemoveRcpt | milter.OptChangeBody | milter.OptQuarantine,
	}
}

type Session struct {
	engine        *Engine
	from          string
	recipients    []string
	headers       textproto.MIMEHeader
	body          bytes.Buffer
	bodyTruncated bool
	subject       string
	clientIP      string
}

func (s *Session) resetMessage() {
	s.from = ""
	s.recipients = nil
	s.headers = nil
	s.body.Reset()
	s.bodyTruncated = false
	s.subject = ""
}

func (s *Session) Connect(host string, family string, port uint16, addr net.IP, m *milter.Modifier) (milter.Response, error) {
	s.resetMessage()
	if addr != nil {
		s.clientIP = addr.String()
	}
	return milter.RespContinue, nil
}

func (s *Session) Helo(name string, m *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func (s *Session) MailFrom(from string, m *milter.Modifier) (milter.Response, error) {
	s.resetMessage()
	s.from = strings.TrimSpace(from)
	return milter.RespContinue, nil
}

func (s *Session) RcptTo(rcptTo string, m *milter.Modifier) (milter.Response, error) {
	rcptTo = strings.TrimSpace(rcptTo)
	if rcptTo != "" {
		s.recipients = append(s.recipients, rcptTo)
	}
	return milter.RespContinue, nil
}

func (s *Session) Header(name string, value string, m *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func (s *Session) Headers(h textproto.MIMEHeader, m *milter.Modifier) (milter.Response, error) {
	s.headers = cloneHeaders(h)
	s.subject = s.headers.Get("Subject")
	return milter.RespContinue, nil
}

func (s *Session) BodyChunk(chunk []byte, m *milter.Modifier) (milter.Response, error) {
	if s.bodyTruncated {
		return milter.RespContinue, nil
	}
	remaining := s.engine.maxBodySize - s.body.Len()
	if remaining <= 0 {
		s.bodyTruncated = true
		return milter.RespContinue, nil
	}
	if len(chunk) > remaining {
		_, _ = s.body.Write(chunk[:remaining])
		s.bodyTruncated = true
		return milter.RespContinue, nil
	}
	_, _ = s.body.Write(chunk)
	return milter.RespContinue, nil
}

func (s *Session) Body(m *milter.Modifier) (milter.Response, error) {
	tenantID, direction, ok := s.engine.cache.ResolveMessage(s.from, s.recipients)
	if !ok {
		return milter.RespContinue, nil
	}
	headers := s.headers
	if headers == nil {
		headers = cloneHeaders(m.Headers)
	}
	if s.subject == "" {
		s.subject = headers.Get("Subject")
	}
	body := s.body.Bytes()
	message := mailflow.Message{
		TenantID: tenantID, From: s.from, Recipients: append([]string(nil), s.recipients...),
		Headers: headers, Body: body, SizeBytes: int64(len(body)), Direction: direction,
		Attachments: mailflow.AttachmentNames(headers, body),
		GroupMember: func(group, address string) bool {
			return s.engine.cache.GroupMember(context.Background(), tenantID, group, address)
		},
	}
	remotePolicy := s.engine.cache.RemotePolicy(tenantID, s.recipients)
	if remotePolicyMatched(remotePolicy) && remotePolicySuppresses(headers, body, remotePolicy) {
		return milter.RespDiscard, nil
	}
	rules := s.engine.cache.RulesForTenant(tenantID)
	matches := mailflow.EvaluateRules(rules, message, time.Now().UTC())
	if len(matches) == 0 {
		return milter.RespContinue, nil
	}
	applied := make([]mailflow.Match, 0, len(matches))
	blockReason := ""
	discard := false
	quarantineReason := ""
	for index := range matches {
		match := &matches[index]
		if ruleLoopGuarded(headers, direction, match.Rule.ID, match.Plan) {
			match.Plan.AddRecipients = nil
			match.Plan.Redirect = nil
			match.Plan.SaveCopy = nil
			match.Result = mailflow.ResultLoopGuarded
			match.Plan.Summary = append(match.Plan.Summary, "loop_guarded")
		}
		if err := s.applyPlan(match, m); err != nil {
			match.Result = mailflow.ResultError
			applied = append(applied, *match)
			if s.engine.logger != nil {
				s.engine.logger.Error("transport rule action failed", "rule", match.Rule.ID, "err", err)
			}
			s.engine.cache.RecordRunsAsync(context.Background(), applied, firstHeader(headers, "Message-ID"), macroValue(m, "i", "queue_id", "{queue_id}"))
			return milter.NewResponseStr(byte(milter.ActReplyCode), "451 4.3.0 Transport rule could not be applied"), nil
		}
		applied = append(applied, *match)
		if match.Plan.BlockReason != "" {
			blockReason = match.Plan.BlockReason
			break
		}
		if match.Plan.Discard {
			discard = true
			break
		}
		if match.Plan.QuarantineReason != "" && quarantineReason == "" {
			quarantineReason = match.Plan.QuarantineReason
		}
	}
	s.engine.cache.RecordRunsAsync(context.Background(), applied, firstHeader(headers, "Message-ID"), macroValue(m, "i", "queue_id", "{queue_id}"))
	if blockReason != "" {
		return milter.NewResponseStr(byte(milter.ActReplyCode), "550 5.7.1 "+sanitizeReply(blockReason)), nil
	}
	if discard {
		return milter.RespDiscard, nil
	}
	if quarantineReason != "" {
		if err := m.Quarantine(sanitizeReply(quarantineReason)); err != nil {
			return milter.NewResponseStr(byte(milter.ActReplyCode), "451 4.3.0 Quarantine could not be applied"), nil
		}
	}
	return milter.RespContinue, nil
}

func (s *Session) Abort(m *milter.Modifier) error {
	s.resetMessage()
	return nil
}

func (s *Session) applyPlan(match *mailflow.Match, m *milter.Modifier) error {
	plan := &match.Plan
	if planChangesRecipients(*plan) {
		if err := m.AddHeader(flowRuleHeader, match.Rule.ID); err != nil {
			return fmt.Errorf("add loop guard header: %w", err)
		}
		if s.headers == nil {
			s.headers = textproto.MIMEHeader{}
		}
		s.headers.Add(flowRuleHeader, match.Rule.ID)
	}
	if len(plan.Redirect) > 0 {
		targets := recipientSet(plan.Redirect)
		for _, recipient := range plan.Redirect {
			if !recipientSet(s.recipients)[strings.ToLower(recipient)] {
				if err := m.AddRecipient(recipient); err != nil {
					return fmt.Errorf("add redirect recipient: %w", err)
				}
			}
		}
		for _, recipient := range append([]string(nil), s.recipients...) {
			if targets[strings.ToLower(recipient)] {
				continue
			}
			if err := m.DeleteRecipient(recipient); err != nil {
				return fmt.Errorf("delete redirected recipient: %w", err)
			}
		}
		s.recipients = append([]string(nil), plan.Redirect...)
	}
	for _, recipient := range append(append([]string{}, plan.AddRecipients...), plan.SaveCopy...) {
		if recipientSet(s.recipients)[strings.ToLower(recipient)] {
			continue
		}
		if err := m.AddRecipient(recipient); err != nil {
			return fmt.Errorf("add recipient: %w", err)
		}
		s.recipients = append(s.recipients, recipient)
	}
	for _, header := range plan.AddHeaders {
		if err := m.AddHeader(header.Name, header.Value); err != nil {
			return fmt.Errorf("add header: %w", err)
		}
		if s.headers == nil {
			s.headers = textproto.MIMEHeader{}
		}
		s.headers.Add(header.Name, header.Value)
	}
	for _, header := range plan.ReplaceHeaders {
		if len(s.headers.Values(header.Name)) > 0 {
			if err := m.ChangeHeader(0, header.Name, header.Value); err != nil {
				return fmt.Errorf("replace header: %w", err)
			}
		} else if err := m.AddHeader(header.Name, header.Value); err != nil {
			return fmt.Errorf("add replacement header: %w", err)
		}
		if s.headers == nil {
			s.headers = textproto.MIMEHeader{}
		}
		s.headers.Set(header.Name, header.Value)
	}
	if plan.SubjectPrefix != "" {
		subject := s.subject
		if subject != "" {
			if err := m.ChangeHeader(0, "Subject", plan.SubjectPrefix+subject); err != nil {
				return fmt.Errorf("prepend subject: %w", err)
			}
		} else if err := m.AddHeader("Subject", plan.SubjectPrefix); err != nil {
			return fmt.Errorf("add subject: %w", err)
		}
		s.subject = plan.SubjectPrefix + subject
		if s.headers == nil {
			s.headers = textproto.MIMEHeader{}
		}
		s.headers.Set("Subject", s.subject)
	}
	if plan.Disclaimer != "" {
		if s.bodyTruncated {
			match.Result = mailflow.ResultError
			if s.engine.logger != nil {
				s.engine.logger.Warn("disclaimer skipped for oversized message", "rule", match.Rule.ID)
			}
		} else {
			body := append([]byte(nil), s.body.Bytes()...)
			if len(body) > 0 && !bytes.HasSuffix(body, []byte("\n")) {
				body = append(body, '\r', '\n')
			}
			body = append(body, []byte(strings.ReplaceAll(plan.Disclaimer, "\n", "\r\n"))...)
			body = append(body, '\r', '\n')
			if err := m.ReplaceBody(body); err != nil {
				return fmt.Errorf("apply disclaimer: %w", err)
			}
		}
	}
	if plan.Incident {
		severity := plan.IncidentSeverity
		if severity == "" {
			severity = "medium"
		}
		if err := m.AddHeader("X-Alt8Mail-Incident-Report", severity); err != nil {
			return fmt.Errorf("add incident header: %w", err)
		}
	}
	for _, header := range plan.SecurityHeaders {
		if err := m.AddHeader(header.Name, header.Value); err != nil {
			return fmt.Errorf("add security header: %w", err)
		}
	}
	return nil
}

func planChangesRecipients(plan mailflow.Plan) bool {
	return len(plan.AddRecipients) > 0 || len(plan.Redirect) > 0 || len(plan.SaveCopy) > 0
}

func ruleLoopGuarded(headers textproto.MIMEHeader, direction, ruleID string, plan mailflow.Plan) bool {
	if direction != "outbound" && direction != "internal" {
		return false
	}
	return planChangesRecipients(plan) && loopHeaderValues(headers)[ruleID]
}

func loopHeaderValues(headers textproto.MIMEHeader) map[string]bool {
	result := map[string]bool{}
	for name, values := range headers {
		if !strings.EqualFold(name, flowRuleHeader) {
			continue
		}
		for _, value := range values {
			for _, part := range strings.FieldsFunc(value, func(r rune) bool {
				return r == ',' || r == ';' || r == ' ' || r == '\t'
			}) {
				if part = strings.TrimSpace(part); part != "" {
					result[part] = true
				}
			}
		}
	}
	return result
}

func recipientSet(recipients []string) map[string]bool {
	result := make(map[string]bool, len(recipients))
	for _, recipient := range recipients {
		if recipient = strings.ToLower(strings.TrimSpace(recipient)); recipient != "" {
			result[recipient] = true
		}
	}
	return result
}

func macroValue(m *milter.Modifier, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, key := range keys {
		if value := strings.TrimSpace(m.Macros[key]); value != "" {
			return value
		}
	}
	return ""
}

func firstHeader(headers textproto.MIMEHeader, name string) string {
	if headers == nil {
		return ""
	}
	return headers.Get(name)
}

func cloneHeaders(headers textproto.MIMEHeader) textproto.MIMEHeader {
	if headers == nil {
		return textproto.MIMEHeader{}
	}
	result := make(textproto.MIMEHeader, len(headers))
	for key, values := range headers {
		copied := make([]string, len(values))
		copy(copied, values)
		result[key] = copied
	}
	return result
}

func sanitizeReply(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	if value == "" {
		value = "Blocked by an organization transport rule"
	}
	if len(value) > 300 {
		value = value[:300]
	}
	return value
}

func remotePolicyMatched(policy remotedomain.Effective) bool {
	return policy.Matched
}

// remotePolicySuppresses implements the remote-domain controls that apply to
// automatic traffic after a message has already been composed: out-of-office
// replies, Sieve forwarding, generated delivery reports and forwarded meeting
// invitations. The copy is intentionally conservative: only headers defined by
// RFC 3834 or produced by our own Sieve script trigger a suppression.
func remotePolicySuppresses(headers textproto.MIMEHeader, body []byte, policy remotedomain.Effective) bool {
	if headers == nil {
		return false
	}
	autoSubmitted := strings.ToLower(strings.TrimSpace(headers.Get("Auto-Submitted")))
	if (autoSubmitted == "auto-replied" || strings.HasPrefix(autoSubmitted, "auto-replied;")) && !policy.AutoReplyAllowed() {
		return true
	}
	if strings.HasPrefix(autoSubmitted, "auto-forwarded") && !policy.AllowAutoForwarding {
		return true
	}
	contentType := strings.ToLower(headers.Get("Content-Type"))
	if strings.Contains(contentType, "multipart/report") && strings.Contains(contentType, "delivery-status") && !policy.AllowNonDeliveryReports {
		return true
	}
	if strings.Contains(contentType, "text/calendar") && !policy.AllowMeetingForward {
		lowerBody := strings.ToLower(string(body))
		if strings.Contains(lowerBody, "method:forward") || strings.Contains(strings.ToLower(headers.Get("X-Alt8Mail-Meeting-Forward")), "true") {
			return true
		}
	}
	return false
}
