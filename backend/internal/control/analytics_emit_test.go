package control

import (
	"testing"
	"time"
)

func TestMailAnalyticsEventShapes(t *testing.T) {
	base := mailEvent{
		EventAt: time.Now().UTC(), TenantID: "00000000-0000-4000-8000-000000000001",
		QueueID: "Q1", MessageID: "m1", Sender: "sender@example.test", Recipient: "user@example.test",
		Domain: "example.test", Direction: "inbound", Status: "sent", SizeBytes: 10, Delay: 2,
	}
	if event := mailAnalyticsEvent(base, 1); event.EventType != "mail.delivered" {
		t.Fatalf("sent mapped to %s", event.EventType)
	}
	base.Status = "deferred"
	if event := mailAnalyticsEvent(base, 2); event.EventType != "mail.deferred" || event.Outcome != "deferred" {
		t.Fatalf("deferred mapped to %#v", event)
	}
	base.Status = "bounced"
	base.Domain = ""
	if event := mailAnalyticsEvent(base, 3); event.EventType != "mail.bounced" {
		t.Fatalf("bounced mapped to %s", event.EventType)
	}
}

func TestControlAnalyticsEventShapes(t *testing.T) {
	now := time.Now().UTC()
	event := controlAnalyticsEvent(1, "root", "system.app_update_finished", "3.12.6", "corr", now)
	if event.EventType != "host.deploy" || event.CorrelationID != "corr" {
		t.Fatalf("deploy event = %#v", event)
	}
	if event.Validate() != nil {
		t.Fatalf("deploy event invalid: %v", event.Validate())
	}
	restart := controlAnalyticsEvent(2, "root", "system.service_restart", "", "", now)
	if restart.EventType != "host.service_restart" {
		t.Fatalf("restart event = %#v", restart)
	}
	if err := restart.Validate(); err != nil {
		t.Fatal(err)
	}
}
