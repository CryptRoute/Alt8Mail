// Package remotedomain contains the pure matching and merge rules for the
// outbound policy attached to a remote recipient domain. The admin API and
// delivery workers both use this package so the UI preview, MIME builder and
// milter make the same decision.
package remotedomain

import "strings"

// Rule mirrors one remote_domains row.
type Rule struct {
	ID                      string
	Name                    string
	Pattern                 string
	IsDefault               bool
	ReplyType               string
	AllowAutoReplies        bool
	AllowAutoForwarding     bool
	AllowDeliveryReports    bool
	AllowNonDeliveryReports bool
	AllowMeetingForward     bool
	RichText                string
	MIMECharset             string
	NonMIMECharset          string
	Priority                int
}

// Effective is the strictest policy shared by every recipient domain in one
// message. A single message cannot carry two charsets, so mixed charsets fall
// back to UTF-8 and mixed rich-text decisions fall back to follow-user unless
// every recipient forbids HTML or every recipient requires it.
type Effective struct {
	Matched                 bool
	ReplyType               string
	AllowAutoReplies        bool
	AllowAutoForwarding     bool
	AllowDeliveryReports    bool
	AllowNonDeliveryReports bool
	AllowMeetingForward     bool
	RichText                string
	MIMECharset             string
	NonMIMECharset          string
	RuleNames               []string
}

// Matches applies the same wildcard syntax used by mail connectors.
func Matches(pattern, domain string) bool {
	pattern = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(pattern, ".")))
	domain = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(domain, ".")))
	if pattern == "" || domain == "" {
		return false
	}
	if pattern == "*" {
		return true
	}
	if pattern == domain {
		return true
	}
	return strings.HasPrefix(pattern, "*.") && strings.HasSuffix(domain, pattern[1:])
}

// Select returns the most specific rule for a domain: exact first, then the
// longest matching wildcard. The seeded "*" row is always the fallback.
func Select(rules []Rule, domain string) (Rule, bool) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	var best Rule
	bestScore := -1
	for _, rule := range rules {
		if !Matches(rule.Pattern, domain) {
			continue
		}
		score := 0
		pattern := strings.ToLower(strings.TrimSpace(rule.Pattern))
		if pattern == domain {
			score = 1_000_000 + len(pattern)
		} else if pattern == "*" {
			score = 0
		} else {
			score = 1000 + len(pattern)
		}
		if score > bestScore {
			best = rule
			bestScore = score
		}
	}
	return best, bestScore >= 0
}

// AutoReplyAllowed reports whether an out-of-office reply may be sent to an
// external domain. "internal" means the remote recipient is outside the
// organization, so only the explicit external setting permits a reply.
func (e Effective) AutoReplyAllowed() bool {
	return e.AllowAutoReplies && e.ReplyType == "external"
}

// Merge resolves the policy for every recipient domain. A missing rule means
// the organization has no remote policy; the caller should treat the message
// as unrestricted rather than silently dropping mail.
func Merge(rules []Rule, domains []string) Effective {
	result := Effective{
		AllowAutoReplies:        true,
		AllowAutoForwarding:     true,
		AllowDeliveryReports:    true,
		AllowNonDeliveryReports: true,
		AllowMeetingForward:     true,
		RichText:                "follow_user",
	}
	seen := map[string]bool{}
	charsetMIME := ""
	charsetNonMIME := ""
	allAlways := true
	anyMatched := false
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain == "" || seen[domain] {
			continue
		}
		seen[domain] = true
		rule, ok := Select(rules, domain)
		if !ok {
			continue
		}
		anyMatched = true
		if rule.RichText != "always" {
			allAlways = false
		}
		if len(result.RuleNames) == 0 || result.RuleNames[len(result.RuleNames)-1] != rule.Name {
			result.RuleNames = append(result.RuleNames, rule.Name)
		}
		if rule.ReplyType == "none" || result.ReplyType == "" {
			result.ReplyType = rule.ReplyType
		} else if rule.ReplyType != result.ReplyType {
			// Mixed reply settings are the strictest possible outcome.
			result.ReplyType = "none"
		}
		result.AllowAutoReplies = result.AllowAutoReplies && rule.AllowAutoReplies
		result.AllowAutoForwarding = result.AllowAutoForwarding && rule.AllowAutoForwarding
		result.AllowDeliveryReports = result.AllowDeliveryReports && rule.AllowDeliveryReports
		result.AllowNonDeliveryReports = result.AllowNonDeliveryReports && rule.AllowNonDeliveryReports
		result.AllowMeetingForward = result.AllowMeetingForward && rule.AllowMeetingForward
		if rule.RichText == "never" {
			result.RichText = "never"
		}
		if charsetMIME == "" {
			charsetMIME = normalizeCharset(rule.MIMECharset)
		} else if !strings.EqualFold(charsetMIME, normalizeCharset(rule.MIMECharset)) {
			charsetMIME = ""
		}
		if charsetNonMIME == "" {
			charsetNonMIME = normalizeCharset(rule.NonMIMECharset)
		} else if !strings.EqualFold(charsetNonMIME, normalizeCharset(rule.NonMIMECharset)) {
			charsetNonMIME = ""
		}
	}
	result.Matched = anyMatched
	if anyMatched && allAlways && result.RichText != "never" {
		result.RichText = "always"
	}
	if charsetMIME == "utf-8" {
		charsetMIME = ""
	}
	if charsetNonMIME == "utf-8" {
		charsetNonMIME = ""
	}
	result.MIMECharset = charsetMIME
	result.NonMIMECharset = charsetNonMIME
	return result
}

func normalizeCharset(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "", "none", "utf8":
		return "utf-8"
	default:
		return value
	}
}
