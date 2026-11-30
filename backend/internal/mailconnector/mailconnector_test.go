package mailconnector

import (
	"strings"
	"testing"
)

func validOutbound() Config {
	return Config{
		Direction:  DirectionOutbound,
		Name:       "Partner relay",
		UseCase:    "Route partner mail",
		SourceType: TypeAlt8Mail,
		TargetType: TypePartner,
		Domains:    []string{"partner.example"},
		SmartHost:  "smtp.partner.example",
		Port:       587,
		TLSMode:    TLSModeRequired,
		AuthType:   AuthBasic,
		Username:   "alt8mail",
		NewSecret:  "secret-value",
	}
}

func TestPrepareValidOutbound(t *testing.T) {
	config := validOutbound()
	config.Domains = []string{"Partner.Example.", "partner.example"}
	errors, warnings := Prepare(&config)
	if len(errors) != 0 {
		t.Fatalf("unexpected errors: %v", errors)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(config.Domains) != 1 || config.Domains[0] != "partner.example" {
		t.Fatalf("domains not normalized: %#v", config.Domains)
	}
	if config.SourceType != TypeAlt8Mail || config.TargetType != TypePartner {
		t.Fatalf("types not normalized: %#v", config)
	}
}

func TestPrepareRejectsAuthWithoutTLS(t *testing.T) {
	config := validOutbound()
	config.TLSMode = TLSModeOpportunistic
	errors, warnings := Prepare(&config)
	if len(warnings) == 0 {
		t.Fatal("expected opportunistic TLS warning")
	}
	if !containsError(errors, "SMTP AUTH requires TLS") {
		t.Fatalf("expected auth/TLS error, got %v", errors)
	}
}

func TestPrepareRequiresIPSForInbound(t *testing.T) {
	config := Config{
		Direction:  DirectionInbound,
		Name:       "Contoso partner",
		SourceType: TypePartner,
		TargetType: TypeAlt8Mail,
		Domains:    []string{"contoso.example"},
		TLSMode:    TLSModeRequired,
		AuthType:   AuthNone,
	}
	errors, _ := Prepare(&config)
	if !containsError(errors, "at least one partner IP") {
		t.Fatalf("expected IP allowlist error, got %v", errors)
	}
	config.AllowedIPs = []string{"198.51.100.0/24"}
	errors, _ = Prepare(&config)
	if len(errors) != 0 {
		t.Fatalf("unexpected errors: %v", errors)
	}
}

func TestPrepareRejectsInboundClientCert(t *testing.T) {
	config := Config{
		Direction:  DirectionInbound,
		Name:       "Contoso partner",
		SourceType: TypePartner,
		TargetType: TypeAlt8Mail,
		Domains:    []string{"contoso.example"},
		AllowedIPs: []string{"198.51.100.4"},
		TLSMode:    TLSModeRequiredWithCert,
		AuthType:   AuthNone,
	}
	errors, _ := Prepare(&config)
	if !containsError(errors, "Client-certificate verification") {
		t.Fatalf("expected client certificate error, got %v", errors)
	}
}

func TestDomainMatchesAndOverlap(t *testing.T) {
	if !DomainMatches("contoso.example", "mail.contoso.example") {
		t.Fatal("subdomain should match")
	}
	if DomainMatches("contoso.example", "notcontoso.example") {
		t.Fatal("suffix without dot boundary matched")
	}
	if !DomainsOverlap("contoso.example", "mail.contoso.example") {
		t.Fatal("overlap not detected")
	}
	if DomainsOverlap("contoso.example", "fabrikam.example") {
		t.Fatal("unrelated domains overlap")
	}
}

func TestAllowedIPMatches(t *testing.T) {
	allowed := []string{"203.0.113.0/24", "2001:db8::1"}
	if !AllowedIPMatches(allowed, "203.0.113.42") {
		t.Fatal("CIDR did not match")
	}
	if !AllowedIPMatches(allowed, "2001:db8::1") {
		t.Fatal("IPv6 did not match")
	}
	if AllowedIPMatches(allowed, "198.51.100.1") {
		t.Fatal("unexpected match")
	}
}

func TestTransportName(t *testing.T) {
	name := TransportName("conn_01234567-89ab-cdef")
	if name != "smtp-c-conn0123456789" {
		t.Fatalf("got %q", name)
	}
	if len(name) > 24 {
		t.Fatalf("transport name too long: %q", name)
	}
}

func containsError(errors []string, fragment string) bool {
	for _, item := range errors {
		if strings.Contains(item, fragment) {
			return true
		}
	}
	return false
}

func TestPrepareAllowsInternalSmartHost(t *testing.T) {
	config := validOutbound()
	config.SmartHost = "mailhost"
	errors, _ := Prepare(&config)
	if len(errors) != 0 {
		t.Fatalf("single-label smart host rejected: %v", errors)
	}
}

func TestPrepareRejectsWildcardDomain(t *testing.T) {
	config := validOutbound()
	config.Domains = []string{"*.partner.example"}
	errors, _ := Prepare(&config)
	if !containsError(errors, "wildcards are not supported") {
		t.Fatalf("wildcard domain accepted: %v", errors)
	}
}

func TestPrepareRejectsOverlappingDomains(t *testing.T) {
	config := validOutbound()
	config.Domains = []string{"partner.example", "mail.partner.example"}
	errors, _ := Prepare(&config)
	if !containsError(errors, "overlap") {
		t.Fatalf("overlapping domains accepted: %v", errors)
	}
}

func TestPrepareRejectsPrivateKeyInCertificateField(t *testing.T) {
	config := validOutbound()
	config.TLSMode = TLSModeRequiredWithCert
	config.CertificatePEM = "-----BEGIN PRIVATE KEY-----\nMIIE\n-----END PRIVATE KEY-----"
	errors, _ := Prepare(&config)
	if !containsError(errors, "not a private key") {
		t.Fatalf("private key accepted: %v", errors)
	}
}

func TestPrepareRejectsControlCharactersInCredentials(t *testing.T) {
	config := validOutbound()
	config.NewSecret = "secret\x00value"
	errors, _ := Prepare(&config)
	if !containsError(errors, "NUL") {
		t.Fatalf("NUL password accepted: %v", errors)
	}
	config = validOutbound()
	config.Username = "user\tname"
	errors, _ = Prepare(&config)
	if !containsError(errors, "control character") {
		t.Fatalf("control character in username accepted: %v", errors)
	}
}
