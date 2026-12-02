package geoip

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnconfiguredResolverReturnsNothing(t *testing.T) {
	resolver := New("")
	if resolver.Configured() {
		t.Fatal("an empty path must not be reported as configured")
	}
	if _, ok := resolver.Lookup("8.8.8.8"); ok {
		t.Fatal("an unconfigured resolver must not return a location")
	}
}

func TestMissingDatabaseReturnsNothing(t *testing.T) {
	resolver := New(t.TempDir() + "/missing.mmdb")
	if _, ok := resolver.Lookup("8.8.8.8"); ok {
		t.Fatal("a missing database must not return a location")
	}
	if resolver.LastError() == nil {
		t.Fatal("expected the missing database error to be retained")
	}
}

func TestPrivateAndInvalidAddressesAreSkipped(t *testing.T) {
	resolver := New(t.TempDir() + "/missing.mmdb")
	for _, address := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.2", "::1", "fe80::1", "not-an-ip", ""} {
		if _, ok := resolver.Lookup(address); ok {
			t.Fatalf("expected %q to be skipped", address)
		}
	}
}

func TestLocationLabel(t *testing.T) {
	location := Location{City: "Lagos", Region: "Lagos", Country: "Nigeria"}
	if got := location.Label(); got != "Lagos, Nigeria" {
		t.Fatalf("label = %q, want Lagos, Nigeria", got)
	}
	if (Location{}).Empty() != true {
		t.Fatal("zero location should be empty")
	}
}

func TestBundledGeoLite2City(t *testing.T) {
	path := filepath.Join("..", "..", "..", "assets", "geoip", "GeoLite2-City.mmdb")
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join("..", "..", "..", "data", "geoip", "GeoLite2-City.mmdb")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("bundled GeoLite2 database not present: %v", err)
	}
	resolver := New(path)
	location, ok := resolver.Lookup("8.8.8.8")
	if !ok {
		t.Fatal("expected a location for 8.8.8.8 from the bundled database")
	}
	if location.CountryCode == "" || location.Country == "" {
		t.Fatalf("expected a country for 8.8.8.8, got %#v", location)
	}
	t.Logf("8.8.8.8 -> %s (%s)", location.Label(), location.CountryCode)
}
