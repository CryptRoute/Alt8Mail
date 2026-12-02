// Package geoip resolves coarse sign-in locations from a locally mounted
// MaxMind-format city database (GeoLite2-City or DB-IP City Lite). Lookups run
// in-process; Alt8Mail never sends a user's IP address to a third-party
// geolocation service. When no database is configured or the address has no
// record, callers receive no location rather than a fabricated one.
package geoip

import (
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang"
)

type Location struct {
	City        string `json:"city,omitempty"`
	Region      string `json:"region,omitempty"`
	Country     string `json:"country,omitempty"`
	CountryCode string `json:"countryCode,omitempty"`
}

func (l Location) Empty() bool {
	return l.City == "" && l.Region == "" && l.Country == "" && l.CountryCode == ""
}

func (l Location) Label() string {
	parts := []string{}
	for _, value := range []string{l.City, l.Region, l.Country} {
		if value == "" || (len(parts) > 0 && parts[len(parts)-1] == value) {
			continue
		}
		parts = append(parts, value)
	}
	return strings.Join(parts, ", ")
}

type record struct {
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
	Country struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
	Subdivisions []struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
}

// Resolver lazily opens the database so an unreadable file cannot prevent the
// server from starting. It reopens when the mounted file changes, which lets an
// operator replace the database without restarting the service.
type Resolver struct {
	path string

	mu         sync.Mutex
	reader     *maxminddb.Reader
	modTime    time.Time
	lastErrAt  time.Time
	lastErr    error
	loadedOnce bool
}

func New(path string) *Resolver {
	return &Resolver{path: strings.TrimSpace(path)}
}

func (r *Resolver) Configured() bool {
	return r != nil && r.path != ""
}

func (r *Resolver) Path() string {
	if r == nil {
		return ""
	}
	return r.path
}

func (r *Resolver) LastError() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastErr
}

func (r *Resolver) openLocked() {
	info, err := os.Stat(r.path)
	if err != nil {
		r.lastErr = err
		r.lastErrAt = time.Now()
		return
	}
	if r.reader != nil && info.ModTime().Equal(r.modTime) {
		return
	}
	reader, err := maxminddb.Open(r.path)
	if err != nil {
		r.lastErr = err
		r.lastErrAt = time.Now()
		return
	}
	if r.reader != nil {
		_ = r.reader.Close()
	}
	r.reader = reader
	r.modTime = info.ModTime()
	r.lastErr = nil
	r.loadedOnce = true
}

// Lookup returns a city-level location for a public IP address. Private,
// loopback, link-local and otherwise non-routable addresses are skipped.
func (r *Resolver) Lookup(raw string) (Location, bool) {
	if r == nil || r.path == "" {
		return Location{}, false
	}
	raw = strings.TrimSpace(raw)
	ip := net.ParseIP(raw)
	if ip == nil || !publicIP(ip) {
		return Location{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reader == nil {
		if r.loadedOnce || (!r.lastErrAt.IsZero() && time.Since(r.lastErrAt) < 30*time.Second) {
			return Location{}, false
		}
		r.openLocked()
		if r.reader == nil {
			return Location{}, false
		}
	} else if info, err := os.Stat(r.path); err == nil && !info.ModTime().Equal(r.modTime) {
		r.openLocked()
	}
	var entry record
	if err := r.reader.Lookup(ip, &entry); err != nil {
		return Location{}, false
	}
	location := Location{
		City:        englishName(entry.City.Names),
		Country:     englishName(entry.Country.Names),
		CountryCode: strings.ToUpper(strings.TrimSpace(entry.Country.ISOCode)),
	}
	if len(entry.Subdivisions) > 0 {
		location.Region = englishName(entry.Subdivisions[0].Names)
	}
	if location.Empty() {
		return Location{}, false
	}
	return location, true
}

func (r *Resolver) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reader != nil {
		err := r.reader.Close()
		r.reader = nil
		return err
	}
	return nil
}

func publicIP(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		// 0.0.0.0/8 and 240.0.0.0/4 are not usable public addresses.
		if v4[0] == 0 || v4[0] >= 240 {
			return false
		}
	}
	return true
}

func englishName(names map[string]string) string {
	if len(names) == 0 {
		return ""
	}
	if value := strings.TrimSpace(names["en"]); value != "" {
		return value
	}
	keys := make([]string, 0, len(names))
	for key := range names {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if value := strings.TrimSpace(names[key]); value != "" {
			return value
		}
	}
	return ""
}
