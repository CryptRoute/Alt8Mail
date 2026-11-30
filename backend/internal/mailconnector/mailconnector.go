// Package mailconnector owns the connector vocabulary shared by the tenant
// admin API and the root Control service: normalization, validation, domain
// and IP matching, and the deterministic Postfix transport name.
package mailconnector

import (
	"crypto/x509"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

const (
	DirectionInbound  = "inbound"
	DirectionOutbound = "outbound"

	TypeOffice365 = "office365"
	TypePartner   = "partner"
	TypeOnPrem    = "on_prem"
	TypeAlt8Mail  = "alt8mail"
	TypeSmartHost = "smart_host"

	TLSModeOpportunistic    = "opportunistic"
	TLSModeRequired         = "required"
	TLSModeRequiredWithCert = "required_with_cert"

	AuthNone  = "none"
	AuthBasic = "basic"

	StateUnvalidated = "unvalidated"
	StateValid       = "valid"
	StateWarning     = "warning"
	StateInvalid     = "invalid"
)

var domainPattern = regexp.MustCompile(`^(?i)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// Config is the normalized, secret-free shape validated before an admin save.
// NewSecret is only present while handling the request and is never stored.
type Config struct {
	Direction       string
	Name            string
	UseCase         string
	Enabled         bool
	Priority        int
	SourceType      string
	TargetType      string
	Domains         []string
	AllowedIPs      []string
	SmartHost       string
	Port            int
	TLSMode         string
	AuthType        string
	Username        string
	NewSecret       string
	HasStoredSecret bool
	CertificatePEM  string
}

// Prepare normalizes a connector in place and returns validation errors and
// warnings. A caller may save an invalid connector only while it stays
// disabled; enabling always requires an empty error list.
func Prepare(c *Config) (errors, warnings []string) {
	c.Direction = strings.ToLower(strings.TrimSpace(c.Direction))
	c.Name = strings.TrimSpace(c.Name)
	c.UseCase = strings.TrimSpace(c.UseCase)
	c.SourceType = normalizeType(c.SourceType)
	c.TargetType = normalizeType(c.TargetType)
	c.SmartHost = normalizeHost(c.SmartHost)
	c.TLSMode = strings.ToLower(strings.TrimSpace(c.TLSMode))
	c.AuthType = strings.ToLower(strings.TrimSpace(c.AuthType))
	c.Username = strings.TrimSpace(c.Username)
	c.CertificatePEM = strings.TrimSpace(c.CertificatePEM)

	if c.Direction == "" {
		c.Direction = DirectionOutbound
	}
	if c.Port == 0 {
		c.Port = 587
	}
	if c.TLSMode == "" {
		c.TLSMode = TLSModeRequired
	}
	if c.AuthType == "" {
		c.AuthType = AuthNone
	}
	if c.SourceType == "" {
		if c.Direction == DirectionOutbound {
			c.SourceType = TypeAlt8Mail
		} else {
			c.SourceType = TypePartner
		}
	}
	if c.TargetType == "" {
		if c.Direction == DirectionOutbound {
			c.TargetType = TypeSmartHost
		} else {
			c.TargetType = TypeAlt8Mail
		}
	}

	var normalizedDomains []string
	for _, raw := range c.Domains {
		domain := normalizeHost(raw)
		if domain == "" {
			continue
		}
		if strings.Contains(domain, "*") {
			errors = append(errors, fmt.Sprintf("%q: wildcards are not supported; subdomains of a listed domain are covered automatically", raw))
			continue
		}
		if !ValidDomain(domain) {
			errors = append(errors, fmt.Sprintf("%q is not a valid domain", raw))
			continue
		}
		if !contains(normalizedDomains, domain) {
			normalizedDomains = append(normalizedDomains, domain)
		}
	}
	c.Domains = normalizedDomains
	for i := 0; i < len(c.Domains); i++ {
		for j := i + 1; j < len(c.Domains); j++ {
			if DomainsOverlap(c.Domains[i], c.Domains[j]) {
				errors = append(errors, fmt.Sprintf("Domains %s and %s overlap; list only the broader domain", c.Domains[i], c.Domains[j]))
			}
		}
	}

	var normalizedIPs []string
	for _, raw := range c.AllowedIPs {
		normalized, err := NormalizeIPOrCIDR(raw)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%q is not a valid IP address or CIDR range", raw))
			continue
		}
		if !contains(normalizedIPs, normalized) {
			normalizedIPs = append(normalizedIPs, normalized)
		}
	}
	c.AllowedIPs = normalizedIPs
	c.SmartHost = strings.Trim(c.SmartHost, "[]")

	errors = append(errors, structuralErrors(*c)...)
	warnings = append(warnings, structuralWarnings(*c)...)
	if strings.Contains(strings.ToUpper(c.CertificatePEM), "PRIVATE KEY") {
		errors = append(errors, "Certificate bundle must contain certificates only, not a private key")
	} else if len(c.CertificatePEM) > 256<<10 {
		errors = append(errors, "Certificate bundle must be 256 KB or smaller")
	} else if len(c.CertificatePEM) > 0 {
		if _, err := CertificatePool(c.CertificatePEM); err != nil {
			errors = append(errors, "Certificate PEM is not a valid X.509 certificate bundle")
		}
	}
	if len(c.NewSecret) > 0 && (strings.ContainsAny(c.NewSecret, string([]byte{13, 10})) || len(c.NewSecret) > 1024 || strings.IndexByte(c.NewSecret, 0) >= 0) {
		errors = append(errors, "SMTP password cannot contain newlines or NUL bytes, or exceed 1024 characters")
	}
	if c.AuthType == AuthBasic && (len(c.Username) > 255 || strings.ContainsRune(c.Username, ':') || strings.IndexByte(c.Username, 13) >= 0 || strings.IndexByte(c.Username, 10) >= 0 || hasControl(c.Username)) {
		errors = append(errors, "SMTP username must be 255 characters or fewer and cannot contain a colon or control character")
	}
	return errors, warnings
}

func structuralErrors(c Config) []string {
	var errors []string
	if c.Direction != DirectionInbound && c.Direction != DirectionOutbound {
		errors = append(errors, "Choose inbound or outbound direction")
	}
	if len(c.Name) < 1 || len(c.Name) > 120 {
		errors = append(errors, "Connector name must be between 1 and 120 characters")
	} else if strings.ContainsAny(c.Name, "\r\n") {
		errors = append(errors, "Connector name cannot contain line breaks")
	}
	if len(c.UseCase) > 1000 {
		errors = append(errors, "Use case must be 1000 characters or fewer")
	}
	if !validType(c.SourceType) || !validType(c.TargetType) {
		errors = append(errors, "Choose a supported connector organization type")
	}
	if len(c.Domains) == 0 {
		errors = append(errors, "Add at least one domain")
	}
	if len(c.Domains) > 200 {
		errors = append(errors, "A connector can contain at most 200 domains")
	}
	if len(c.AllowedIPs) > 200 {
		errors = append(errors, "A connector can contain at most 200 IP addresses or ranges")
	}
	if c.Priority < 0 || c.Priority > 100000 {
		errors = append(errors, "Priority must be between 0 and 100000")
	}
	if c.TLSMode != TLSModeOpportunistic && c.TLSMode != TLSModeRequired && c.TLSMode != TLSModeRequiredWithCert {
		errors = append(errors, "Choose a supported TLS policy")
	}
	if c.AuthType != AuthNone && c.AuthType != AuthBasic {
		errors = append(errors, "Choose a supported authentication type")
	}
	switch c.Direction {
	case DirectionInbound:
		if c.TargetType != TypeAlt8Mail {
			errors = append(errors, "An inbound connector must deliver to Alt8Mail")
		}
		if c.SourceType == TypeAlt8Mail {
			errors = append(errors, "An inbound connector must originate outside Alt8Mail")
		}
		if len(c.AllowedIPs) == 0 {
			errors = append(errors, "Add at least one partner IP address or range")
		}
		if c.AuthType != AuthNone {
			errors = append(errors, "Inbound connectors use IP allowlists, not SMTP AUTH")
		}
		if strings.TrimSpace(c.SmartHost) != "" {
			errors = append(errors, "Smart host settings apply to outbound connectors only")
		}
		if c.TLSMode == TLSModeRequiredWithCert {
			errors = append(errors, "Client-certificate verification is not supported for inbound connectors; use TLS required")
		}
	case DirectionOutbound:
		if c.SourceType != TypeAlt8Mail {
			errors = append(errors, "An outbound connector must originate from Alt8Mail")
		}
		if c.TargetType == TypeAlt8Mail {
			errors = append(errors, "An outbound connector must target a partner, on-premises server or smart host")
		}
		if len(c.AllowedIPs) > 0 {
			errors = append(errors, "IP allowlists apply to inbound connectors only")
		}
		if c.SmartHost == "" {
			errors = append(errors, "Enter the smart host name or IP address")
		} else if !ValidSmartHost(c.SmartHost) && !validIP(c.SmartHost) {
			errors = append(errors, "Smart host must be a valid hostname or IP address")
		}
		if c.Port < 1 || c.Port > 65535 {
			errors = append(errors, "Port must be between 1 and 65535")
		}
		if c.AuthType == AuthBasic {
			if c.Username == "" {
				errors = append(errors, "Enter the SMTP username")
			}
			if !c.HasStoredSecret && strings.TrimSpace(c.NewSecret) == "" {
				errors = append(errors, "Enter the SMTP password")
			}
			if c.TLSMode == TLSModeOpportunistic {
				errors = append(errors, "SMTP AUTH requires TLS required or required with certificate")
			}
		}
		if c.TLSMode == TLSModeRequiredWithCert && strings.TrimSpace(c.CertificatePEM) == "" {
			errors = append(errors, "Add the remote certificate or CA bundle for certificate validation")
		}
	}
	return errors
}

func structuralWarnings(c Config) []string {
	var warnings []string
	if c.TLSMode == TLSModeOpportunistic {
		warnings = append(warnings, "Opportunistic TLS falls back to cleartext when the remote server does not offer TLS")
	}
	if c.Direction == DirectionOutbound && c.TLSMode != TLSModeRequiredWithCert && strings.TrimSpace(c.CertificatePEM) != "" {
		warnings = append(warnings, "The certificate is stored but is only used when TLS mode is required with certificate")
	}
	return warnings
}

func normalizeType(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeHost(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimSuffix(value, ".")
	value = strings.Trim(value, "[]")
	return value
}

func validType(value string) bool {
	switch value {
	case TypeOffice365, TypePartner, TypeOnPrem, TypeAlt8Mail, TypeSmartHost:
		return true
	}
	return false
}

// ValidDomain reports whether value is a DNS name suitable for a connector.
func ValidDomain(value string) bool {
	value = strings.TrimSuffix(strings.TrimSpace(value), ".")
	return len(value) <= 253 && domainPattern.MatchString(value)
}

func validIP(value string) bool {
	_, err := netip.ParseAddr(strings.TrimSpace(value))
	return err == nil
}

// NormalizeIPOrCIDR canonicalizes a single address or a masked CIDR range.
func NormalizeIPOrCIDR(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty address")
	}
	if strings.Contains(raw, "/") {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return "", err
		}
		return prefix.Masked().String(), nil
	}
	address, err := netip.ParseAddr(raw)
	if err != nil {
		return "", err
	}
	return address.String(), nil
}

// AllowedIPMatches reports whether clientIP is covered by any allowlist entry.
func AllowedIPMatches(allowed []string, clientIP string) bool {
	address, err := netip.ParseAddr(strings.TrimSpace(clientIP))
	if err != nil {
		return false
	}
	address = address.Unmap()
	for _, raw := range allowed {
		if strings.Contains(raw, "/") {
			if prefix, err := netip.ParsePrefix(raw); err == nil && prefix.Contains(address) {
				return true
			}
			continue
		}
		if candidate, err := netip.ParseAddr(raw); err == nil && candidate.Unmap() == address {
			return true
		}
	}
	return false
}

// DomainMatches applies exact-domain and subdomain semantics. A connector for
// contoso.com therefore covers mail.contoso.com without a wildcard entry.
func DomainMatches(pattern, domain string) bool {
	pattern = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(pattern)), ".")
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	if pattern == "" || domain == "" {
		return false
	}
	return domain == pattern || strings.HasSuffix(domain, "."+pattern)
}

// DomainsOverlap reports whether two connector domain scopes would compete for
// the same recipient or sender domain.
func DomainsOverlap(a, b string) bool {
	return DomainMatches(a, b) || DomainMatches(b, a)
}

// TransportName derives a stable Postfix master.cf service name from a
// connector id. The result always satisfies the smtp-[a-z0-9-]{1,24} shape
// used by System Control's generated transport blocks.
func TransportName(id string) string {
	clean := make([]rune, 0, len(id))
	for _, char := range strings.ToLower(id) {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') {
			clean = append(clean, char)
		}
		if len(clean) == 14 {
			break
		}
	}
	if len(clean) == 0 {
		return ""
	}
	return "smtp-c-" + string(clean)
}

// CertificatePool parses a PEM bundle used for required_with_cert validation.
func CertificatePool(pemText string) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(pemText)) {
		return nil, fmt.Errorf("no certificates found in PEM bundle")
	}
	return pool, nil
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

// ValidSmartHost allows a DNS name with a dot or a single-label internal host.
func ValidSmartHost(value string) bool {
	value = strings.TrimSuffix(strings.TrimSpace(value), ".")
	if ValidDomain(value) {
		return true
	}
	if len(value) < 1 || len(value) > 63 {
		return false
	}
	for _, char := range value {
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != '-' {
			return false
		}
	}
	return !strings.HasPrefix(value, "-") && !strings.HasSuffix(value, "-")
}

func hasControl(value string) bool {
	for _, char := range value {
		if char < 32 || char == 127 {
			return true
		}
	}
	return false
}
