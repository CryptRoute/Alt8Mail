package httpapi

import (
	"context"
	"crypto"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/enterprise"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/crewjam/saml"
	"github.com/crewjam/saml/samlsp"
	"golang.org/x/oauth2"
)

// Admin single sign-on.
//
// The deployment already stores one identity-provider configuration for
// webmail. Admin SSO deliberately reuses that trusted configuration instead of
// creating a second, divergent IdP setup, but it has its own callback and ACS
// endpoints so an assertion minted for webmail cannot be replayed into the
// administration console. The identity provider must allow the admin callback
// shown on the Identity & SSO page in addition to the webmail redirect.
//
// The admin console never auto-provisions an administrator. The asserted email
// must already belong to an active Alt8Mail user with a home-tenant admin
// entitlement or an explicit cross-organization grant. Passwords and local
// second factors remain available; SSO is additive.

const (
	adminSSOStateTTL      = 10 * time.Minute
	adminSSOMetadataLimit = 2 << 20
	adminSSOMetadataTTL   = 15 * time.Minute
	adminSSOStateCookie   = "a8m_admin_sso_state"
)

type adminSAMLMetadataCacheEntry struct {
	data      []byte
	fetchedAt time.Time
	modTime   time.Time
}

type adminSSOStateRow struct {
	Email     string
	RequestID string
	Verifier  string
	Nonce     string
}

type adminSSOProtocolPayload struct {
	ID           string   `json:"id"`
	DisplayName  string   `json:"displayName"`
	EmailDomains []string `json:"emailDomains,omitempty"`
}

func adminSSOSafeURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return false
	}
	return true
}

func (s *Server) adminSSOBaseURL() string {
	if value := strings.TrimRight(strings.TrimSpace(s.cfg.AdminPublicURL), "/"); value != "" {
		if adminSSOSafeURL(value) {
			return value
		}
		return ""
	}
	if value := strings.TrimRight(strings.TrimSpace(s.cfg.PublicURL), "/"); value != "" {
		value += "/admin"
		if adminSSOSafeURL(value) {
			return value
		}
	}
	return ""
}

func (s *Server) adminSSOCallbackURL(protocol string) string {
	base := s.adminSSOBaseURL()
	if base == "" {
		return ""
	}
	return base + "/api/session/sso/" + protocol + "/callback"
}

func (s *Server) adminSAMLMetadataURL() string {
	base := s.adminSSOBaseURL()
	if base == "" {
		return ""
	}
	return base + "/api/session/sso/saml/metadata"
}

func (s *Server) adminSAMLAcsURL() string {
	base := s.adminSSOBaseURL()
	if base == "" {
		return ""
	}
	return base + "/api/session/sso/saml/acs"
}

func (s *Server) adminSSOConfig() enterprise.SSOConfig {
	return enterpriseHost{server: s}.SSOConfig()
}

func (s *Server) adminOIDCReady(cfg enterprise.SSOConfig) bool {
	return s.entitled("sso") &&
		strings.TrimSpace(cfg.Issuer) != "" &&
		strings.TrimSpace(cfg.ClientID) != "" &&
		strings.TrimSpace(cfg.ClientSecret) != ""
}

func (s *Server) adminSAMLReady(cfg enterprise.SSOConfig) bool {
	return cfg.SAMLEnabled &&
		(strings.TrimSpace(cfg.SAMLSPCertPEM) != "" || strings.TrimSpace(cfg.SAMLSPCertFile) != "") &&
		(strings.TrimSpace(cfg.SAMLSPKeyPEM) != "" || strings.TrimSpace(cfg.SAMLSPKeyFile) != "") &&
		(strings.TrimSpace(cfg.SAMLIDPMetadataURL) != "" || strings.TrimSpace(cfg.SAMLIDPMetadataFile) != "")
}

func (s *Server) adminSSOProtocols(cfg enterprise.SSOConfig) []adminSSOProtocolPayload {
	protocols := []adminSSOProtocolPayload{}
	if s.adminOIDCReady(cfg) {
		name := strings.TrimSpace(cfg.DisplayName)
		if name == "" {
			name = "Single sign-on"
		}
		protocols = append(protocols, adminSSOProtocolPayload{ID: "oidc", DisplayName: name, EmailDomains: append([]string(nil), cfg.EmailDomains...)})
	}
	if s.adminSAMLReady(cfg) {
		name := strings.TrimSpace(cfg.SAMLDisplayName)
		if name == "" {
			name = "SAML single sign-on"
		}
		protocols = append(protocols, adminSSOProtocolPayload{ID: "saml", DisplayName: name, EmailDomains: append([]string(nil), cfg.SAMLEmailDomains...)})
	}
	return protocols
}

func (s *Server) adminSSOPublicConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.adminSSOConfig()
	protocols := s.adminSSOProtocols(cfg)
	base := s.adminSSOBaseURL()
	enabled := len(protocols) > 0 && base != ""
	payload := map[string]any{
		"enabled":    enabled,
		"protocols":  protocols,
		"configured": len(protocols) > 0,
	}
	if enabled {
		payload["oidcCallbackUrl"] = s.adminSSOCallbackURL("oidc")
		payload["samlAcsUrl"] = s.adminSAMLAcsURL()
		payload["samlMetadataUrl"] = s.adminSAMLMetadataURL()
	}
	if base == "" && len(protocols) > 0 {
		payload["error"] = "Set ALT8MAIL_ADMIN_URL or ALT8MAIL_PUBLIC_URL before using admin single sign-on."
	}
	writeJSON(w, http.StatusOK, payload)
}

func adminSSOEmailDomainAllowed(email string, domains []string) bool {
	if len(domains) == 0 {
		return true
	}
	at := strings.LastIndex(email, "@")
	if at < 0 || at == len(email)-1 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	for _, allowed := range domains {
		allowed = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(allowed)), "@")
		if allowed != "" && domain == allowed {
			return true
		}
	}
	return false
}

func adminSSOEmailValid(email string) bool {
	email = strings.TrimSpace(email)
	at := strings.LastIndex(email, "@")
	return at > 0 && at < len(email)-1 && !strings.ContainsAny(email, " \t\r\n<>") && strings.Contains(email[at+1:], ".")
}

func adminSSOMFARequired(policy adminTenantPolicy) bool {
	return policy.Security.MFAEnforcement == "admins" || policy.Security.MFAEnforcement == "all"
}

func (s *Server) saveAdminSSOState(ctx context.Context, state, protocol, email, requestID, verifier, nonce string) error {
	_, _ = s.store.DB.Exec(ctx, `DELETE FROM admin_sso_requests WHERE expires_at < now() - interval '1 hour'`)
	_, err := s.store.DB.Exec(ctx, `
		INSERT INTO admin_sso_requests (state_hash, protocol, email, request_id, verifier, nonce, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, hashToken(state), protocol, email, requestID, verifier, nonce, time.Now().Add(adminSSOStateTTL))
	return err
}

func (s *Server) consumeAdminSSOState(ctx context.Context, state, protocol string) (adminSSOStateRow, error) {
	var row adminSSOStateRow
	if strings.TrimSpace(state) == "" || len(state) > 256 {
		return row, errors.New("missing SSO state")
	}
	err := s.store.DB.QueryRow(ctx, `
		UPDATE admin_sso_requests SET consumed_at = now()
		WHERE state_hash = $1 AND protocol = $2 AND consumed_at IS NULL AND expires_at > now()
		RETURNING email::text, request_id, verifier, nonce
	`, hashToken(state), protocol).Scan(&row.Email, &row.RequestID, &row.Verifier, &row.Nonce)
	if err != nil {
		return row, errors.New("SSO state is invalid, expired or already used")
	}
	return row, nil
}

func (s *Server) setAdminSSOStateCookie(w http.ResponseWriter, state string) {
	sameSite := http.SameSiteLaxMode
	if s.cfg.CookieSecure {
		// The SAML ACS is a cross-site POST from the identity provider; a
		// SameSite=None cookie is required for the browser to return it. It is
		// only safe with Secure, which production validation enforces.
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name: adminSSOStateCookie, Value: hashToken(state), Path: "/",
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: sameSite,
		MaxAge: int(adminSSOStateTTL.Seconds()),
	})
}

func (s *Server) clearAdminSSOStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: adminSSOStateCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) adminSSOStateCookieMatches(r *http.Request, state string) bool {
	cookie, err := r.Cookie(adminSSOStateCookie)
	if err != nil || cookie.Value == "" || state == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(hashToken(state))) == 1
}

func (s *Server) adminSSOError(w http.ResponseWriter, r *http.Request, message string) {
	base := s.adminSSOBaseURL()
	if base == "" {
		writeError(w, http.StatusBadRequest, "SSO", message)
		return
	}
	target := base + "/?ssoError=" + url.QueryEscape(message)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) adminSSOSuccess(w http.ResponseWriter, r *http.Request) {
	base := s.adminSSOBaseURL()
	if base == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	http.Redirect(w, r, base+"/#/overview", http.StatusSeeOther)
}

// adminSSOUser verifies that the asserted email maps to an active account that
// can enter at least one organization. It returns the user and their entry
// tenant policy so every protocol applies the same account, IP and MFA rules.
func (s *Server) adminSSOUser(r *http.Request, email string) (adminUser, string, adminTenantPolicy, error) {
	const noAccess = "This account does not have access to the administration console"
	user, err := s.adminUserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return adminUser{}, "", adminTenantPolicy{}, errors.New(noAccess)
	}
	if user.Status != "active" || user.DeletedAt != nil {
		return user, "", adminTenantPolicy{}, errors.New(noAccess)
	}
	activeTenantID, permissions, err := s.adminEntryTenant(r.Context(), user)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("admin SSO entry tenant resolution failed", "email", email, "err", err)
		}
		return user, "", adminTenantPolicy{}, errors.New(noAccess)
	}
	if activeTenantID == "" || len(permissions) == 0 {
		return user, "", adminTenantPolicy{}, errors.New(noAccess)
	}
	tenant, err := s.adminTenantByID(r.Context(), activeTenantID)
	if err != nil {
		return user, "", adminTenantPolicy{}, errors.New(noAccess)
	}
	policy := tenantPolicyFromSettings(tenant.Settings)
	if !user.IsSystemAdmin && !adminIPAllowed(policy.Security.AllowedIPRanges, clientIP(r)) {
		return user, "", policy, errors.New("This network is not allowed to access the administration console")
	}
	return user, activeTenantID, policy, nil
}

func (s *Server) adminSSOStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Protocol string `json:"protocol"`
	}
	if err := decodeJSON(w, r, &body, 32*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if !adminSSOEmailValid(email) {
		writeError(w, http.StatusBadRequest, "EMAIL_REQUIRED", "Enter your work email to continue with single sign-on")
		return
	}
	cfg := s.adminSSOConfig()
	protocol := strings.ToLower(strings.TrimSpace(body.Protocol))
	if protocol == "" {
		if s.adminOIDCReady(cfg) {
			protocol = "oidc"
		} else if s.adminSAMLReady(cfg) {
			protocol = "saml"
		}
	}
	ip := clientIP(r)
	host := enterpriseHost{server: s}
	var limitAllowed func(string) bool
	var limitFail func(string)
	switch protocol {
	case "oidc":
		if !s.adminOIDCReady(cfg) {
			writeError(w, http.StatusBadRequest, "SSO_DISABLED", "Single sign-on is not configured")
			return
		}
		if !adminSSOEmailDomainAllowed(email, cfg.EmailDomains) {
			writeError(w, http.StatusForbidden, "SSO_DOMAIN", "That email domain is not allowed for single sign-on")
			return
		}
		limitAllowed, limitFail = host.SSORateLimitAllow, host.SSORateLimitFail
	case "saml":
		if !s.adminSAMLReady(cfg) {
			writeError(w, http.StatusBadRequest, "SSO_DISABLED", "SAML single sign-on is not configured")
			return
		}
		if !adminSSOEmailDomainAllowed(email, cfg.SAMLEmailDomains) {
			writeError(w, http.StatusForbidden, "SSO_DOMAIN", "That email domain is not allowed for single sign-on")
			return
		}
		limitAllowed, limitFail = host.SAMLRateLimitAllow, host.SAMLRateLimitFail
	default:
		writeError(w, http.StatusBadRequest, "SSO_PROTOCOL", "Choose a supported single sign-on protocol")
		return
	}
	if !limitAllowed(ip) {
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many single sign-on attempts. Try again later.")
		return
	}
	user, _, _, err := s.adminSSOUser(r, email)
	if err != nil {
		limitFail(ip)
		s.recordAdminAudit(r.Context(), nil, user, "admin.login_denied", email, "Admin SSO account check failed", map[string]any{"protocol": protocol, "ip": ip})
		writeError(w, http.StatusForbidden, "NOT_ADMIN", err.Error())
		return
	}
	state := randomToken(32)
	switch protocol {
	case "oidc":
		redirectURL := s.adminSSOCallbackURL("oidc")
		if redirectURL == "" {
			writeError(w, http.StatusInternalServerError, "SSO_URL", "Admin single sign-on needs a public admin URL")
			return
		}
		provider, err := s.adminOIDCProvider(r.Context(), cfg)
		if err != nil {
			limitFail(ip)
			if s.logger != nil {
				s.logger.Warn("admin OIDC discovery failed", "err", err)
			}
			writeError(w, http.StatusBadGateway, "SSO_PROVIDER", "The identity provider could not be reached")
			return
		}
		verifier := oauth2.GenerateVerifier()
		nonce := randomToken(24)
		if err := s.saveAdminSSOState(r.Context(), state, "oidc", email, "", verifier, nonce); err != nil {
			limitFail(ip)
			writeError(w, http.StatusInternalServerError, "SSO_STATE", "Could not start single sign-on")
			return
		}
		s.setAdminSSOStateCookie(w, state)
		oauthConfig := oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret,
			Endpoint: provider.Endpoint(), RedirectURL: redirectURL,
			Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
		}
		authURL := oauthConfig.AuthCodeURL(state,
			oauth2.S256ChallengeOption(verifier),
			oauth2.SetAuthURLParam("nonce", nonce),
			oauth2.SetAuthURLParam("login_hint", email),
		)
		if !adminSSOSafeURL(authURL) {
			limitFail(ip)
			writeError(w, http.StatusBadGateway, "SSO_PROVIDER", "The identity provider returned an invalid authorization URL")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"url": authURL, "protocol": "oidc"})
	case "saml":
		sp, err := s.adminSAMLServiceProvider(cfg)
		if err != nil {
			limitFail(ip)
			if s.logger != nil {
				s.logger.Warn("admin SAML start failed", "err", err)
			}
			writeError(w, http.StatusBadGateway, "SSO_PROVIDER", "SAML single sign-on is not available. Check the identity provider metadata.")
			return
		}
		ssoURL := sp.GetSSOBindingLocation(saml.HTTPRedirectBinding)
		if ssoURL == "" {
			limitFail(ip)
			writeError(w, http.StatusBadGateway, "SSO_BINDING", "The identity provider does not offer the SAML HTTP-Redirect binding")
			return
		}
		request, err := sp.MakeAuthenticationRequest(ssoURL, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
		if err != nil {
			limitFail(ip)
			writeError(w, http.StatusInternalServerError, "SSO_REQUEST", "Could not create the SAML sign-in request")
			return
		}
		if err := s.saveAdminSSOState(r.Context(), state, "saml", email, request.ID, "", ""); err != nil {
			limitFail(ip)
			writeError(w, http.StatusInternalServerError, "SSO_STATE", "Could not start single sign-on")
			return
		}
		s.setAdminSSOStateCookie(w, state)
		destination, err := request.Redirect(state, sp)
		if err != nil {
			limitFail(ip)
			writeError(w, http.StatusInternalServerError, "SSO_REQUEST", "Could not build the SAML redirect")
			return
		}
		if !adminSSOSafeURL(destination.String()) {
			limitFail(ip)
			writeError(w, http.StatusBadGateway, "SSO_PROVIDER", "The identity provider returned an invalid sign-in URL")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"url": destination.String(), "protocol": "saml"})
	}
}

func (s *Server) adminOIDCProvider(ctx context.Context, cfg enterprise.SSOConfig) (*oidc.Provider, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	return oidc.NewProvider(oidc.ClientContext(ctx, client), cfg.Issuer)
}

type adminOIDCClaims struct {
	Email             string          `json:"email"`
	EmailVerified     *bool           `json:"email_verified"`
	Name              string          `json:"name"`
	PreferredUsername string          `json:"preferred_username"`
	AMR               json.RawMessage `json:"amr"`
	ACR               string          `json:"acr"`
}

func adminClaimIsStringList(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil && single != "" {
		return []string{single}
	}
	return nil
}

func adminOIDCAssertsMFA(claims adminOIDCClaims) bool {
	for _, method := range adminClaimIsStringList(claims.AMR) {
		switch strings.ToLower(strings.TrimSpace(method)) {
		case "mfa", "otp", "hwk", "swk", "fido", "totp", "sms", "tel":
			return true
		}
	}
	acr := strings.ToLower(claims.ACR)
	for _, marker := range []string{"mfa", "multi-factor", "multifactor", "urn:oasis:names:tc:saml:2.0:ac:classes:time", "urn:oasis:names:tc:saml:2.0:ac:classes:mobiletwofactor"} {
		if strings.Contains(acr, marker) {
			return true
		}
	}
	return false
}

func (s *Server) adminSSOOIDCCallback(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	host := enterpriseHost{server: s}
	cfg := s.adminSSOConfig()
	if !s.adminOIDCReady(cfg) {
		s.adminSSOError(w, r, "Single sign-on is not configured")
		return
	}
	if !host.SSORateLimitAllow(ip) {
		s.adminSSOError(w, r, "Too many single sign-on attempts. Try again later.")
		return
	}
	fail := func(message string) {
		host.SSORateLimitFail(ip)
		s.clearAdminSSOStateCookie(w)
		s.adminSSOError(w, r, message)
	}
	if providerError := strings.TrimSpace(r.URL.Query().Get("error")); providerError != "" {
		fail("The identity provider did not complete sign-in")
		return
	}
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if state == "" || code == "" {
		fail("The identity provider response is incomplete")
		return
	}
	if !s.adminSSOStateCookieMatches(r, state) {
		fail("This sign-in request did not originate in this browser")
		return
	}
	row, err := s.consumeAdminSSOState(r.Context(), state, "oidc")
	if err != nil {
		fail(err.Error())
		return
	}
	provider, err := s.adminOIDCProvider(r.Context(), cfg)
	if err != nil {
		fail("The identity provider could not be reached")
		return
	}
	oauthConfig := oauth2.Config{
		ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret,
		Endpoint: provider.Endpoint(), RedirectURL: s.adminSSOCallbackURL("oidc"),
		Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
	}
	token, err := oauthConfig.Exchange(r.Context(), code, oauth2.VerifierOption(row.Verifier))
	if err != nil {
		fail("The identity provider could not complete the sign-in exchange")
		return
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		fail("The identity provider did not return an identity token")
		return
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}).Verify(r.Context(), rawIDToken)
	if err != nil {
		fail("The identity provider returned an invalid identity token")
		return
	}
	if idToken.Nonce != row.Nonce {
		fail("The identity provider response did not match this sign-in request")
		return
	}
	var claims adminOIDCClaims
	if err := idToken.Claims(&claims); err != nil {
		fail("The identity provider returned unreadable identity claims")
		return
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" {
		// Several providers expose the sign-in name only as preferred_username.
		// It is still bound to the exact email the flow was started for and to
		// the allowed-domain list below.
		email = strings.ToLower(strings.TrimSpace(claims.PreferredUsername))
	}
	if !adminSSOEmailValid(email) || email != strings.ToLower(strings.TrimSpace(row.Email)) {
		fail("The identity provider signed in a different account than the one requested")
		return
	}
	if !adminSSOEmailDomainAllowed(email, cfg.EmailDomains) {
		fail("That email domain is not allowed for single sign-on")
		return
	}
	if claims.EmailVerified == nil {
		// A configured domain allowlist is an acceptable proof of ownership
		// when the provider omits email_verified. Without either, the email is
		// unverified and must not be trusted for administrator access.
		if len(cfg.EmailDomains) == 0 || !adminSSOEmailDomainAllowed(email, cfg.EmailDomains) {
			fail("The identity provider did not verify the email address")
			return
		}
	} else if !*claims.EmailVerified {
		fail("The identity provider did not verify the email address")
		return
	}
	user, _, policy, err := s.adminSSOUser(r, email)
	if err != nil {
		s.recordAdminAudit(r.Context(), nil, user, "admin.login_denied", email, "Admin SSO account check failed", map[string]any{"protocol": "oidc", "ip": ip})
		fail(err.Error())
		return
	}
	mfaEvidence := adminOIDCAssertsMFA(claims)
	if adminSSOMFARequired(policy) && !mfaEvidence {
		s.recordAdminAudit(r.Context(), nil, user, "admin.login_denied", email, "Admin SSO did not assert a second factor", map[string]any{"protocol": "oidc", "ip": ip})
		fail("Your organization requires multi-factor authentication, but the identity provider did not assert a second factor")
		return
	}
	if _, err := s.createAdminSession(w, r, user, "OIDC single sign-on", mfaEvidence); err != nil {
		if errors.Is(err, errAdminIPNotAllowed) {
			fail("This network is not allowed to access the administration console")
			return
		}
		if s.logger != nil {
			s.logger.Error("create admin SSO session", "err", err)
		}
		fail("Could not create an admin session")
		return
	}
	host.ResetSSORateLimit(ip)
	s.clearAdminSSOStateCookie(w)
	s.adminSSOSuccess(w, r)
}

func (s *Server) adminSAMLServiceProvider(cfg enterprise.SSOConfig) (*saml.ServiceProvider, error) {
	base := s.adminSSOBaseURL()
	if base == "" {
		return nil, errors.New("admin public URL is not configured")
	}
	metadataURL, err := url.Parse(s.adminSAMLMetadataURL())
	if err != nil {
		return nil, err
	}
	acsURL, err := url.Parse(s.adminSAMLAcsURL())
	if err != nil {
		return nil, err
	}
	certPEM := cfg.SAMLSPCertPEM
	keyPEM := cfg.SAMLSPKeyPEM
	if strings.TrimSpace(certPEM) == "" && cfg.SAMLSPCertFile != "" {
		data, err := os.ReadFile(cfg.SAMLSPCertFile)
		if err != nil {
			return nil, fmt.Errorf("read SAML SP certificate: %w", err)
		}
		certPEM = string(data)
	}
	if strings.TrimSpace(keyPEM) == "" && cfg.SAMLSPKeyFile != "" {
		data, err := os.ReadFile(cfg.SAMLSPKeyFile)
		if err != nil {
			return nil, fmt.Errorf("read SAML SP key: %w", err)
		}
		keyPEM = string(data)
	}
	if strings.TrimSpace(certPEM) == "" || strings.TrimSpace(keyPEM) == "" {
		return nil, errors.New("SAML SP certificate or key is missing")
	}
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		return nil, fmt.Errorf("parse SAML SP key pair: %w", err)
	}
	certificate, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("parse SAML SP certificate: %w", err)
	}
	signer, ok := pair.PrivateKey.(crypto.Signer)
	if !ok {
		return nil, errors.New("SAML SP key cannot sign requests")
	}
	metadata, err := s.adminSAMLIDPMetadata(cfg)
	if err != nil {
		return nil, err
	}
	idpMetadata, err := samlsp.ParseMetadata(metadata)
	if err != nil {
		return nil, fmt.Errorf("parse SAML IdP metadata: %w", err)
	}
	return &saml.ServiceProvider{
		EntityID:    metadataURL.String(),
		Key:         signer,
		Certificate: certificate,
		MetadataURL: *metadataURL,
		AcsURL:      *acsURL,
		IDPMetadata: idpMetadata,
	}, nil
}

func (s *Server) adminSAMLIDPMetadata(cfg enterprise.SSOConfig) ([]byte, error) {
	file := strings.TrimSpace(cfg.SAMLIDPMetadataFile)
	metadataURL := strings.TrimSpace(cfg.SAMLIDPMetadataURL)
	key := ""
	var modTime time.Time
	if file != "" {
		info, err := os.Stat(file)
		if err != nil {
			return nil, fmt.Errorf("read SAML IdP metadata: %w", err)
		}
		key = "file:" + file
		modTime = info.ModTime()
	} else {
		if metadataURL == "" {
			return nil, errors.New("SAML IdP metadata URL is not configured")
		}
		key = "url:" + metadataURL
	}
	s.samlMetadataMu.Lock()
	if entry, ok := s.samlMetadataCache[key]; ok &&
		time.Since(entry.fetchedAt) < adminSSOMetadataTTL &&
		(file == "" || entry.modTime.Equal(modTime)) {
		data := append([]byte(nil), entry.data...)
		s.samlMetadataMu.Unlock()
		return data, nil
	}
	s.samlMetadataMu.Unlock()

	data, err := s.fetchAdminSAMLIDPMetadata(cfg)
	if err != nil {
		return nil, err
	}
	s.samlMetadataMu.Lock()
	if s.samlMetadataCache == nil {
		s.samlMetadataCache = map[string]adminSAMLMetadataCacheEntry{}
	}
	s.samlMetadataCache[key] = adminSAMLMetadataCacheEntry{
		data: append([]byte(nil), data...), fetchedAt: time.Now(), modTime: modTime,
	}
	s.samlMetadataMu.Unlock()
	return data, nil
}

func (s *Server) fetchAdminSAMLIDPMetadata(cfg enterprise.SSOConfig) ([]byte, error) {
	if strings.TrimSpace(cfg.SAMLIDPMetadataFile) != "" {
		data, err := os.ReadFile(cfg.SAMLIDPMetadataFile)
		if err != nil {
			return nil, fmt.Errorf("read SAML IdP metadata: %w", err)
		}
		if len(data) > adminSSOMetadataLimit {
			return nil, errors.New("SAML IdP metadata is too large")
		}
		return data, nil
	}
	metadataURL := strings.TrimSpace(cfg.SAMLIDPMetadataURL)
	if metadataURL == "" {
		return nil, errors.New("SAML IdP metadata URL is not configured")
	}
	parsed, err := url.Parse(metadataURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, errors.New("SAML IdP metadata URL is invalid")
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, metadataURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/samlmetadata+xml, application/xml, text/xml")
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch SAML IdP metadata: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch SAML IdP metadata: HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, adminSSOMetadataLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read SAML IdP metadata: %w", err)
	}
	if len(data) > adminSSOMetadataLimit {
		return nil, errors.New("SAML IdP metadata is too large")
	}
	return data, nil
}

func (s *Server) adminSAMLMetadata(w http.ResponseWriter, r *http.Request) {
	cfg := s.adminSSOConfig()
	if !s.adminSAMLReady(cfg) {
		http.NotFound(w, r)
		return
	}
	sp, err := s.adminSAMLServiceProvider(cfg)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("admin SAML metadata unavailable", "err", err)
		}
		http.Error(w, "SAML metadata is unavailable", http.StatusServiceUnavailable)
		return
	}
	body, err := xml.MarshalIndent(sp.Metadata(), "", "  ")
	if err != nil {
		http.Error(w, "SAML metadata could not be generated", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/samlmetadata+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(body)
}

func adminSAMLAttributeEmail(assertion *saml.Assertion, configured string) string {
	configured = strings.ToLower(strings.TrimSpace(configured))
	known := map[string]bool{
		"email": true, "mail": true, "emailaddress": true,
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress": true,
		"urn:oid:0.9.2342.19200300.100.1.3":                                  true,
		"urn:oid:1.2.840.113549.1.9.1":                                       true,
	}
	match := func(name, friendly string) bool {
		name = strings.ToLower(strings.TrimSpace(name))
		friendly = strings.ToLower(strings.TrimSpace(friendly))
		if configured == "" {
			return known[name] || known[friendly]
		}
		return name == configured || friendly == configured
	}
	for _, statement := range assertion.AttributeStatements {
		for _, attribute := range statement.Attributes {
			if !match(attribute.Name, attribute.FriendlyName) {
				continue
			}
			for _, value := range attribute.Values {
				email := strings.ToLower(strings.TrimSpace(value.Value))
				if adminSSOEmailValid(email) {
					return email
				}
			}
		}
	}
	if configured == "" && assertion.Subject != nil && assertion.Subject.NameID != nil {
		email := strings.ToLower(strings.TrimSpace(assertion.Subject.NameID.Value))
		if adminSSOEmailValid(email) {
			return email
		}
	}
	return ""
}

func adminSAMLAssertsMFA(assertion *saml.Assertion, contexts []string) bool {
	allowed := map[string]bool{}
	for _, value := range contexts {
		if value = strings.TrimSpace(value); value != "" {
			allowed[value] = true
		}
	}
	for _, statement := range assertion.AuthnStatements {
		reference := ""
		if statement.AuthnContext.AuthnContextClassRef != nil {
			reference = strings.TrimSpace(statement.AuthnContext.AuthnContextClassRef.Value)
		}
		if reference == "" {
			continue
		}
		if allowed[reference] {
			return true
		}
		lower := strings.ToLower(reference)
		for _, marker := range []string{"mfa", "multi-factor", "multifactor", "mobiletwofactor", "time"} {
			if strings.Contains(lower, marker) {
				return true
			}
		}
	}
	return false
}

func (s *Server) adminSSOSAMLCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.adminSSOError(w, r, "The SAML response must use HTTP POST")
		return
	}
	ip := clientIP(r)
	host := enterpriseHost{server: s}
	cfg := s.adminSSOConfig()
	if !s.adminSAMLReady(cfg) {
		s.adminSSOError(w, r, "SAML single sign-on is not configured")
		return
	}
	if !host.SAMLRateLimitAllow(ip) {
		s.adminSSOError(w, r, "Too many single sign-on attempts. Try again later.")
		return
	}
	fail := func(message string) {
		host.SAMLRateLimitFail(ip)
		s.clearAdminSSOStateCookie(w)
		s.adminSSOError(w, r, message)
	}
	r.Body = http.MaxBytesReader(w, r.Body, adminSSOMetadataLimit)
	if err := r.ParseForm(); err != nil {
		fail("The SAML response could not be read")
		return
	}
	state := r.FormValue("RelayState")
	if !s.adminSSOStateCookieMatches(r, state) {
		fail("This sign-in request did not originate in this browser")
		return
	}
	row, err := s.consumeAdminSSOState(r.Context(), state, "saml")
	if err != nil {
		fail(err.Error())
		return
	}
	if row.RequestID == "" {
		fail("The SAML response did not match a sign-in request")
		return
	}
	sp, err := s.adminSAMLServiceProvider(cfg)
	if err != nil {
		fail("SAML single sign-on is not available")
		return
	}
	assertion, err := sp.ParseResponse(r, []string{row.RequestID})
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("admin SAML response rejected", "err", err)
		}
		fail("The SAML response could not be verified")
		return
	}
	email := adminSAMLAttributeEmail(assertion, cfg.SAMLEmailAttribute)
	if !adminSSOEmailValid(email) || email != strings.ToLower(strings.TrimSpace(row.Email)) {
		fail("The identity provider signed in a different account than the one requested")
		return
	}
	if !adminSSOEmailDomainAllowed(email, cfg.SAMLEmailDomains) {
		fail("That email domain is not allowed for single sign-on")
		return
	}
	user, _, policy, err := s.adminSSOUser(r, email)
	if err != nil {
		s.recordAdminAudit(r.Context(), nil, user, "admin.login_denied", email, "Admin SSO account check failed", map[string]any{"protocol": "saml", "ip": ip})
		fail(err.Error())
		return
	}
	mfaEvidence := adminSAMLAssertsMFA(assertion, cfg.SAMLMFAContexts)
	if adminSSOMFARequired(policy) && !mfaEvidence {
		s.recordAdminAudit(r.Context(), nil, user, "admin.login_denied", email, "Admin SSO did not assert a second factor", map[string]any{"protocol": "saml", "ip": ip})
		fail("Your organization requires multi-factor authentication, but the identity provider did not assert a second factor")
		return
	}
	if _, err := s.createAdminSession(w, r, user, "SAML single sign-on", mfaEvidence); err != nil {
		if errors.Is(err, errAdminIPNotAllowed) {
			fail("This network is not allowed to access the administration console")
			return
		}
		if s.logger != nil {
			s.logger.Error("create admin SAML session", "err", err)
		}
		fail("Could not create an admin session")
		return
	}
	host.ResetSAMLRateLimit(ip)
	s.clearAdminSSOStateCookie(w)
	s.adminSSOSuccess(w, r)
}
