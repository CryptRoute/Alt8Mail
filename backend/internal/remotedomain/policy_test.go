package remotedomain

import "testing"

func TestSelectPrefersExactThenWildcard(t *testing.T) {
	rules := []Rule{
		{Name: "default", Pattern: "*", IsDefault: true, ReplyType: "external", AllowAutoReplies: true, AllowAutoForwarding: true, AllowDeliveryReports: true, AllowNonDeliveryReports: true, AllowMeetingForward: true, RichText: "follow_user"},
		{Name: "partner", Pattern: "*.partner.com", ReplyType: "none", AllowAutoReplies: false, AllowAutoForwarding: false, AllowDeliveryReports: false, AllowNonDeliveryReports: false, AllowMeetingForward: false, RichText: "never"},
		{Name: "exact", Pattern: "mail.partner.com", ReplyType: "external", AllowAutoReplies: true, AllowAutoForwarding: true, AllowDeliveryReports: true, AllowNonDeliveryReports: true, AllowMeetingForward: true, RichText: "always"},
	}
	if got, ok := Select(rules, "mail.partner.com"); !ok || got.Name != "exact" {
		t.Fatalf("exact rule not preferred: %#v %v", got, ok)
	}
	if got, ok := Select(rules, "eu.mail.partner.com"); !ok || got.Name != "partner" {
		t.Fatalf("wildcard rule not selected: %#v %v", got, ok)
	}
	if got, ok := Select(rules, "example.net"); !ok || got.Name != "default" {
		t.Fatalf("default rule not selected: %#v %v", got, ok)
	}
}

func TestMergeIsStrictestForMultiRecipientMail(t *testing.T) {
	rules := []Rule{
		{Name: "default", Pattern: "*", ReplyType: "external", AllowAutoReplies: true, AllowAutoForwarding: true, AllowDeliveryReports: true, AllowNonDeliveryReports: true, AllowMeetingForward: true, RichText: "follow_user"},
		{Name: "strict", Pattern: "strict.test", ReplyType: "none", AllowAutoReplies: false, AllowAutoForwarding: false, AllowDeliveryReports: false, AllowNonDeliveryReports: false, AllowMeetingForward: false, RichText: "never", MIMECharset: "iso-8859-1"},
	}
	policy := Merge(rules, []string{"other.test", "strict.test"})
	if !policy.Matched || policy.ReplyType != "none" || policy.AutoReplyAllowed() {
		t.Fatalf("strict reply policy not merged: %#v", policy)
	}
	if policy.AllowAutoForwarding || policy.AllowDeliveryReports || policy.AllowMeetingForward {
		t.Fatalf("strict report/forward policy not merged: %#v", policy)
	}
	if policy.RichText != "never" || policy.MIMECharset != "" {
		t.Fatalf("format policy should be conservative when charsets differ: %#v", policy)
	}
}

func TestInternalReplyTypeSuppressesRemoteAutoReply(t *testing.T) {
	policy := Merge([]Rule{{Name: "internal", Pattern: "example.test", ReplyType: "internal", AllowAutoReplies: true}}, []string{"example.test"})
	if policy.AutoReplyAllowed() {
		t.Fatal("internal reply type must not send an out-of-office reply to an external domain")
	}
}
