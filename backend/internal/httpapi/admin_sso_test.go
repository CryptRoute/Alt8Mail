package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
	"github.com/CryptRoute/Alt8Mail/backend/internal/enterprise"
	"github.com/crewjam/saml"
)

func TestAdminSSOEmailDomainAllowed(t *testing.T) {
	cases := []struct {
		email   string
		domains []string
		want    bool
	}{
		{"admin@example.com", nil, true},
		{"admin@example.com", []string{"example.com"}, true},
		{"ADMIN@EXAMPLE.COM", []string{"example.com"}, true},
		{"admin@sub.example.com", []string{"example.com"}, false},
		{"admin@evil.com", []string{"example.com"}, false},
		{"not-an-email", []string{"example.com"}, false},
	}
	for _, tc := range cases {
		if got := adminSSOEmailDomainAllowed(tc.email, tc.domains); got != tc.want {
			t.Fatalf("adminSSOEmailDomainAllowed(%q, %v) = %v, want %v", tc.email, tc.domains, got, tc.want)
		}
	}
}

func TestAdminSSOEmailValid(t *testing.T) {
	for _, email := range []string{"admin@example.com", "first.last@sub.example.org"} {
		if !adminSSOEmailValid(email) {
			t.Fatalf("expected %q to be valid", email)
		}
	}
	for _, email := range []string{"", "admin", "@example.com", "admin@", "admin @example.com", "admin@example"} {
		if adminSSOEmailValid(email) {
			t.Fatalf("expected %q to be rejected", email)
		}
	}
}

func TestAdminOIDCClaimsMFA(t *testing.T) {
	raw := json.RawMessage(`["pwd","otp"]`)
	claims := adminOIDCClaims{AMR: raw}
	if !adminOIDCAssertsMFA(claims) {
		t.Fatal("expected an OTP authenticator method to satisfy MFA")
	}
	if adminOIDCAssertsMFA(adminOIDCClaims{AMR: json.RawMessage(`["pwd"]`)}) {
		t.Fatal("password-only AMR must not satisfy MFA")
	}
	if !adminOIDCAssertsMFA(adminOIDCClaims{ACR: "urn:example:mfa"}) {
		t.Fatal("expected an MFA ACR to satisfy MFA")
	}
}

func TestAdminSAMLAttributeEmail(t *testing.T) {
	assertion := &saml.Assertion{
		AttributeStatements: []saml.AttributeStatement{{
			Attributes: []saml.Attribute{{
				Name:   "urn:oid:0.9.2342.19200300.100.1.3",
				Values: []saml.AttributeValue{{Value: "Admin@Example.com"}},
			}},
		}},
	}
	if got := adminSAMLAttributeEmail(assertion, ""); got != "admin@example.com" {
		t.Fatalf("email = %q, want admin@example.com", got)
	}
	if got := adminSAMLAttributeEmail(assertion, "email"); got != "" {
		t.Fatalf("configured attribute mismatch should not fall back to the subject, got %q", got)
	}
	subjectOnly := &saml.Assertion{Subject: &saml.Subject{NameID: &saml.NameID{Value: "Admin@Example.com"}}}
	if got := adminSAMLAttributeEmail(subjectOnly, ""); got != "admin@example.com" {
		t.Fatalf("subject fallback = %q, want admin@example.com", got)
	}
	if got := adminSAMLAttributeEmail(subjectOnly, "email"); got != "" {
		t.Fatalf("a configured attribute must not fall back to the subject, got %q", got)
	}
}

func TestAdminSAMLAssertsMFA(t *testing.T) {
	assertion := &saml.Assertion{
		AuthnStatements: []saml.AuthnStatement{{
			AuthnContext: saml.AuthnContext{
				AuthnContextClassRef: &saml.AuthnContextClassRef{Value: "urn:oasis:names:tc:SAML:2.0:ac:classes:MobileTwoFactorContract"},
			},
		}},
	}
	if !adminSAMLAssertsMFA(assertion, nil) {
		t.Fatal("expected a mobile two-factor context to satisfy MFA")
	}
	plain := &saml.Assertion{
		AuthnStatements: []saml.AuthnStatement{{
			AuthnContext: saml.AuthnContext{
				AuthnContextClassRef: &saml.AuthnContextClassRef{Value: "urn:oasis:names:tc:SAML:2.0:ac:classes:Password"},
			},
		}},
	}
	if adminSAMLAssertsMFA(plain, nil) {
		t.Fatal("password context must not satisfy MFA")
	}
	if !adminSAMLAssertsMFA(plain, []string{"urn:oasis:names:tc:SAML:2.0:ac:classes:Password"}) {
		t.Fatal("an explicitly allowed context should satisfy the policy")
	}
}

func TestMergeGrantPermissions(t *testing.T) {
	got := mergeGrantPermissions(
		[]string{"users.read", "system.tenants.manage", "users.read", "not.a.permission"},
		[]string{"audit.read", "tenant.read"},
	)
	want := []string{"audit.read", "tenant.read", "users.read"}
	if len(got) != len(want) {
		t.Fatalf("permissions = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("permissions = %v, want %v", got, want)
		}
	}
}

func TestAdminSSOStateCookieMatchesBrowser(t *testing.T) {
	server := &Server{cfg: config.Config{}}
	state := "state-value"
	recorder := httptest.NewRecorder()
	server.setAdminSSOStateCookie(recorder, state)
	response := recorder.Result()
	cookies := response.Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected a state cookie")
	}
	request := httptest.NewRequest("GET", "/admin/api/session/sso/oidc/callback?state="+state, nil)
	request.AddCookie(cookies[0])
	if !server.adminSSOStateCookieMatches(request, state) {
		t.Fatal("expected the matching browser state cookie to be accepted")
	}
	if server.adminSSOStateCookieMatches(request, "another-state") {
		t.Fatal("a different state must not match the browser cookie")
	}
}

func TestAdminSSOSafeURL(t *testing.T) {
	for _, value := range []string{"https://admin.example.com", "http://127.0.0.1:8081/admin"} {
		if !adminSSOSafeURL(value) {
			t.Fatalf("expected %q to be a safe redirect", value)
		}
	}
	for _, value := range []string{"", "javascript:alert(1)", "data:text/html,x", "//evil.example.com", "not a url"} {
		if adminSSOSafeURL(value) {
			t.Fatalf("expected %q to be rejected", value)
		}
	}
}

func TestAdminSAMLMetadataCache(t *testing.T) {
	var calls int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/samlmetadata+xml")
		_, _ = w.Write([]byte(`<EntityDescriptor entityID="https://idp.example.test"/>`))
	}))
	defer upstream.Close()
	server := &Server{}
	cfg := enterprise.SSOConfig{SAMLIDPMetadataURL: upstream.URL}
	first, err := server.adminSAMLIDPMetadata(cfg)
	if err != nil {
		t.Fatal(err)
	}
	second, err := server.adminSAMLIDPMetadata(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("cached metadata changed: %q vs %q", first, second)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("upstream fetched %d times, want 1", got)
	}
}
