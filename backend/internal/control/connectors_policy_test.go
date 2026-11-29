package control

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailconnector"
)

func connectorPolicyFixture() *connectorPolicySnapshot {
	return &connectorPolicySnapshot{
		byTenant: map[string][]connectorPolicyRule{
			"tenant-a": {{
				ID: "conn-a", Name: "Contoso partner",
				Domains: []string{"contoso.example"}, AllowedIPs: []string{"203.0.113.0/24"},
				TLSMode: mailconnector.TLSModeRequired,
			}},
			"tenant-b": {{
				ID: "conn-b", Name: "Fabrikam partner",
				Domains: []string{"fabrikam.example"}, AllowedIPs: []string{"198.51.100.7"},
				TLSMode: mailconnector.TLSModeOpportunistic,
			}},
		},
		domainTenant: map[string]string{
			"a.example": "tenant-a",
			"b.example": "tenant-b",
		},
		loadedAt: time.Now(),
	}
}

func policyAttrs(sender, recipient, ip, tls string) map[string]string {
	return map[string]string{
		"sender": sender, "recipient": recipient, "client_address": ip,
		"encryption_protocol": tls,
	}
}

func TestInboundConnectorAllowsPartner(t *testing.T) {
	response, cleartext, matched := evaluateInboundConnector(connectorPolicyFixture(),
		policyAttrs("buyer@contoso.example", "user@a.example", "203.0.113.9", "TLSv1.3"))
	if !matched || response != "action=DUNNO" || cleartext != nil {
		t.Fatalf("matched=%v response=%q cleartext=%v", matched, response, cleartext)
	}
	// Subdomain sender matches the configured partner domain.
	_, _, matched = evaluateInboundConnector(connectorPolicyFixture(),
		policyAttrs("buyer@mail.contoso.example", "user@a.example", "203.0.113.9", "TLSv1.3"))
	if !matched {
		t.Fatal("partner subdomain did not match")
	}
}

func TestInboundConnectorRejectsSpoofedSender(t *testing.T) {
	response, _, matched := evaluateInboundConnector(connectorPolicyFixture(),
		policyAttrs("ceo@fabrikam.example", "user@a.example", "203.0.113.9", "TLSv1.3"))
	if !matched || !strings.Contains(response, "Sender domain is not authorized") {
		t.Fatalf("matched=%v response=%q", matched, response)
	}
}

func TestInboundConnectorRejectsUnauthorizedIP(t *testing.T) {
	response, _, matched := evaluateInboundConnector(connectorPolicyFixture(),
		policyAttrs("buyer@contoso.example", "user@a.example", "192.0.2.4", "TLSv1.3"))
	if !matched || !strings.Contains(response, "client IP is not authorized") {
		t.Fatalf("matched=%v response=%q", matched, response)
	}
}

func TestInboundConnectorTLSRequiredFailsClosed(t *testing.T) {
	response, _, matched := evaluateInboundConnector(connectorPolicyFixture(),
		policyAttrs("buyer@contoso.example", "user@a.example", "203.0.113.9", ""))
	if !matched || !strings.Contains(response, "TLS is required") {
		t.Fatalf("matched=%v response=%q", matched, response)
	}
}

func TestInboundConnectorOpportunisticWarnsButAllows(t *testing.T) {
	response, cleartext, matched := evaluateInboundConnector(connectorPolicyFixture(),
		policyAttrs("buyer@fabrikam.example", "user@b.example", "198.51.100.7", ""))
	if !matched || response != "action=DUNNO" || cleartext == nil || cleartext.ID != "conn-b" {
		t.Fatalf("matched=%v response=%q cleartext=%#v", matched, response, cleartext)
	}
}

func TestInboundConnectorBypassesLocalAndAuthenticated(t *testing.T) {
	for name, attrs := range map[string]map[string]string{
		"loopback":      policyAttrs("buyer@contoso.example", "user@a.example", "127.0.0.1", ""),
		"authenticated": {"sender": "buyer@contoso.example", "recipient": "user@a.example", "client_address": "192.0.2.9", "sasl_username": "user@a.example"},
		"unknown":       policyAttrs("buyer@contoso.example", "user@unknown.example", "203.0.113.9", ""),
	} {
		if response, _, matched := evaluateInboundConnector(connectorPolicyFixture(), attrs); matched {
			t.Fatalf("%s: unexpected match %q", name, response)
		}
	}
}

func TestConnectorNexthop(t *testing.T) {
	for host, want := range map[string]string{
		"smtp.partner.example": "[smtp.partner.example]:587",
		"203.0.113.7":          "[203.0.113.7]:587",
		"2001:db8::1":          "[2001:db8::1]:587",
	} {
		if got := connectorNexthop(host, 587); got != want {
			t.Fatalf("connectorNexthop(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestConnectorChecksumChangesWithRouting(t *testing.T) {
	row := connectorRow{ID: "conn", Direction: "outbound", SmartHost: "smtp.example", Port: 587}
	first := connectorChecksum(row)
	row.SmartHost = "smtp2.example"
	if connectorChecksum(row) == first {
		t.Fatal("checksum did not change")
	}
}

func TestPolicyTLSActive(t *testing.T) {
	if !policyTLSActive(map[string]string{"encryption_protocol": "TLSv1.3"}) {
		t.Fatal("TLSv1.3 not recognized")
	}
	if policyTLSActive(map[string]string{"encryption_protocol": "none"}) {
		t.Fatal("cleartext recognized as TLS")
	}
	if policyTLSActive(nil) {
		t.Fatal("empty attrs recognized as TLS")
	}
}

func TestConnectorTransportMapsValuePreservesOperatorMaps(t *testing.T) {
	managed := "hash:/etc/postfix/connector_transport"
	if got := connectorTransportMapsValue("", managed, true); got != managed {
		t.Fatalf("empty add = %q", got)
	}
	if got := connectorTransportMapsValue("hash:/etc/postfix/custom", managed, true); got != managed+" hash:/etc/postfix/custom" {
		t.Fatalf("preserve add = %q", got)
	}
	if got := connectorTransportMapsValue(managed+" hash:/etc/postfix/custom", managed, false); got != "hash:/etc/postfix/custom" {
		t.Fatalf("remove = %q", got)
	}
}

func TestWriteMasterConnectorBlock(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/master.cf"
	if err := os.WriteFile(path, []byte("smtp      inet  n       -       y       -       -       smtpd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	server := &Server{cfg: Config{PostfixDir: dir}}
	changed, err := server.writeMasterConnectorBlock(context.Background(), []string{
		"smtp-c-test unix - - n - - smtp\n    -o smtp_tls_security_level=encrypt",
	})
	if err != nil || !changed {
		t.Fatalf("write changed=%v err=%v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	text := string(raw)
	if !strings.Contains(text, connectorMasterBegin) || !strings.Contains(text, "smtp-c-test unix") {
		t.Fatalf("master.cf missing connector block: %s", text)
	}
	changed, err = server.writeMasterConnectorBlock(context.Background(), nil)
	if err != nil || !changed {
		t.Fatalf("remove changed=%v err=%v", changed, err)
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), connectorMasterBegin) {
		t.Fatalf("connector block was not removed: %s", raw)
	}
	if !strings.Contains(string(raw), "smtp      inet") {
		t.Fatalf("unrelated master.cf content was removed: %s", raw)
	}
}

func TestCleanupConnectorFilesKeepsActive(t *testing.T) {
	dir := t.TempDir()
	activeSASL := filepath.Join(dir, "connector-active.sasl")
	activeDB := activeSASL + ".db"
	staleSASL := filepath.Join(dir, "connector-stale.sasl")
	activeCert := filepath.Join(dir, "connector-active.crt")
	staleCert := filepath.Join(dir, "connector-stale.crt")
	for _, path := range []string{activeSASL, activeDB, staleSASL, activeCert, staleCert} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cleanupConnectorFiles(dir, map[string]bool{activeSASL: true}, map[string]bool{activeCert: true})
	for path, want := range map[string]bool{
		activeSASL: true, activeDB: true, activeCert: true, staleSASL: false, staleCert: false,
	} {
		_, err := os.Stat(path)
		if want && err != nil {
			t.Fatalf("active file %s removed", path)
		}
		if !want && err == nil {
			t.Fatalf("stale file %s kept", path)
		}
	}
}
