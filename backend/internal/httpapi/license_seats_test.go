package httpapi

import (
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/licensing"
)

func TestSeatExemptOperationalMailboxes(t *testing.T) {
	for _, address := range []string{"owner@example.com", "POSTMASTER@example.com", "Administrator@example.com", "admin@example.com"} {
		if !seatExemptEmail(address) {
			t.Fatalf("%s should be seat-exempt", address)
		}
	}
	for _, address := range []string{"owner2@example.com", "admin-team@example.com", "postmaster.support@example.com", "user@example.com", ""} {
		if seatExemptEmail(address) {
			t.Fatalf("%s must not be seat-exempt", address)
		}
	}
}

func TestEditionLabels(t *testing.T) {
	cases := map[string]string{
		"enterprise": "Enterprise Edition",
		"business":   "Business Edition",
		"community":  "Community Edition",
		"oss":        "Community Edition",
		"":           "Community Edition",
	}
	for edition, want := range cases {
		if got := editionLabel(edition); got != want {
			t.Fatalf("editionLabel(%q) = %q, want %q", edition, got, want)
		}
	}
}

func TestMultiTenantRequiresPaidBusinessOrEnterpriseLicense(t *testing.T) {
	now := time.Now()
	license := func(edition string, expires time.Time) *licensing.License {
		return &licensing.License{
			Version: licensing.Version, ID: "lic_multi", Edition: edition, Seats: 10,
			Features: []string{"all"}, ExpiresAt: expires,
		}
	}
	server := &Server{license: license("enterprise", now.Add(time.Hour))}
	if !server.licenseAllowsMultiTenant() {
		t.Fatal("valid Enterprise Edition must allow multiple organizations")
	}
	server.license = license("business", now.Add(time.Hour))
	if !server.licenseAllowsMultiTenant() {
		t.Fatal("valid Business Edition must allow multiple organizations")
	}
	server.license = license("community", now.Add(time.Hour))
	if server.licenseAllowsMultiTenant() {
		t.Fatal("Community Edition must stay single-tenant")
	}
	server.license = license("team", now.Add(time.Hour))
	if server.licenseAllowsMultiTenant() {
		t.Fatal("an edition other than Business or Enterprise must stay single-tenant")
	}
	server.license = license("enterprise", now.Add(-48*time.Hour))
	if server.licenseAllowsMultiTenant() {
		t.Fatal("expired license must not allow multiple organizations")
	}
	server.license = nil
	if server.licenseAllowsMultiTenant() {
		t.Fatal("unlicensed deployment must stay single-tenant")
	}
}

func TestSeatsRequireValidOrGraceLicense(t *testing.T) {
	now := time.Now()
	server := &Server{}
	if server.licenseSeatsEnabled() {
		t.Fatal("unlicensed server must not expose seats")
	}
	server.license = &licensing.License{
		Version: licensing.Version, ID: "lic_seat", Edition: "enterprise", Seats: 5,
		Features: []string{"all"}, ExpiresAt: now.Add(time.Hour), GraceDays: 2,
	}
	if !server.licenseSeatsEnabled() {
		t.Fatal("valid license must enable seats")
	}
	server.license.Edition = "community"
	if server.licenseSeatsEnabled() {
		t.Fatal("a Community Edition license must not expose assignable seats")
	}
	server.license.Edition = "enterprise"
	server.licenseNow = func() time.Time { return now.Add(3 * time.Hour) }
	if !server.licenseSeatsEnabled() {
		t.Fatal("grace-period license must keep seats enabled")
	}
	server.licenseNow = func() time.Time { return now.Add(72 * time.Hour) }
	if server.licenseSeatsEnabled() {
		t.Fatal("expired license must disable seats")
	}
}
