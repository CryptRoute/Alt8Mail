package httpapi

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readAdminAsset(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("../../../admin/" + name)
	if err != nil {
		t.Fatalf("read admin/%s: %v", name, err)
	}
	return string(raw)
}

// TestCommunityNavKeepsEnterpriseSurfacesLocked protects the marketing rule:
// Community Edition must render the same navigation as Enterprise. Paid and
// feature-gated items stay visible, carry a lock, and route to the enterprise
// showcase instead of disappearing from the rail.
func TestCommunityNavKeepsEnterpriseSurfacesLocked(t *testing.T) {
	index := readAdminAsset(t, "index.html")
	admin := readAdminAsset(t, "admin.js")
	shell := readAdminAsset(t, "portal-shell.js")
	showcase := readAdminAsset(t, "enterprise-showcase.js")

	expected := map[string]string{
		"remote-domains": "remote_domains",
		"mail-flow":      "mail_flow",
		"connectors":     "connectors",
		"rules":          "transport_rules",
		"ai-governance":  "ai_governance",
	}
	anchor := regexp.MustCompile(`<a[^>]*class="[^"]*nav-link[^"]*"[^>]*data-view="([^"]+)"[^>]*data-enterprise-only="([^"]+)"`)
	seen := map[string]string{}
	for _, match := range anchor.FindAllStringSubmatch(index, -1) {
		seen[match[1]] = match[2]
	}
	for view, feature := range expected {
		if seen[view] != feature {
			t.Fatalf("Community nav lost %s (%s); found enterprise-only link: %q", view, feature, seen[view])
		}
	}
	trace := regexp.MustCompile(`<a[^>]*data-view="trace"[^>]*>`)
	if match := trace.FindString(index); strings.Contains(match, "data-enterprise-only") {
		t.Fatal("Message trace is a Community surface and must not be edition-gated")
	}

	for _, want := range []string{
		`const feature = element.dataset.enterpriseOnly || "";`,
		`const lens = view === "analytics";`,
		`const locked = Boolean(`,
		`(paid && !state.enterprise)`,
		`|| (feature && !featureEntitled)`,
		`|| (lens && !lensEntitled)`,
		`element.classList.toggle("nav-locked", locked);`,
	} {
		if !strings.Contains(admin, want) {
			t.Fatalf("admin.js no longer locks unavailable nav items; missing %q", want)
		}
	}
	for _, stale := range []string{
		`!entitled ||`,
		`paid && !showPaidDiscovery`,
	} {
		if strings.Contains(admin, stale) {
			t.Fatalf("admin.js still hides enterprise nav items instead of locking them; found %q", stale)
		}
	}

	for _, want := range []string{
		`if (link.hidden || link.classList.contains("nav-locked")) {`,
		`!link.classList.contains("nav-locked")`,
		`if (!link || link.hidden || link.classList.contains("nav-locked")) return;`,
	} {
		if !strings.Contains(shell, want) {
			t.Fatalf("portal-shell.js can pin a locked enterprise item; missing %q", want)
		}
	}

	if !strings.Contains(showcase, `const label = feature?.label || enterpriseViewTitles[view] || "";`) {
		t.Fatal("enterprise showcase does not name a locked surface when no license catalog is loaded")
	}
}
