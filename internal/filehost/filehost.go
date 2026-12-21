// Package filehost knows which hosts are file hosters: sites that answer a
// plain GET with a landing page, a countdown or a share viewer rather than the
// file. The direct download, the HTTP fallback and yt-dlp leave those hosts to
// a backend that knows the site.
package filehost

import (
	_ "embed"
	"slices"
	"strings"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
)

//go:embed curated.txt
var curatedFile string

var curated = func() []string {
	var out []string
	for line := range strings.Lines(curatedFile) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}()

var curatedSet = setOf(curated)

// Curated returns the hosters on the list built into KnightLoader, each by its
// main domain.
func Curated() []string {
	return slices.Clone(curated)
}

// List answers whether a host is a file hoster. The zero List knows the
// curated hosters. It is safe for concurrent use, as resolvers ask it from
// Match while the backends are being rewired.
type List struct {
	mu       sync.RWMutex
	clients  map[string]bool
	services map[string]bool
}

// SetClients replaces the domains KnightLoader's own clients fetch from. A
// domain counts with its alias domains, and one written "*.example.com"
// stands for the subdomains of example.com.
func (l *List) SetClients(domains []string) {
	set := setOf(domains)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clients = set
}

// SetServices replaces the hosts the wired debrid services fetch from. Each
// counts with its subdomains, which the services match as well.
func (l *List) SetServices(hosts map[string]bool) {
	set := make(map[string]bool, 2*len(hosts))
	for h := range hosts {
		if h = hostalias.Canonical(h); h != "" {
			set[h] = true
			set["*."+h] = true
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.services = set
}

// Hoster reports whether host is a file hoster.
func (l *List) Hoster(host string) bool {
	if covers(curatedSet, host) {
		return true
	}
	l.mu.RLock()
	clients, services := l.clients, l.services
	l.mu.RUnlock()
	return covers(clients, host) || covers(services, host)
}

func setOf(domains []string) map[string]bool {
	set := make(map[string]bool, len(domains))
	for _, d := range domains {
		wild := strings.HasPrefix(d, "*.")
		d = hostalias.Canonical(strings.TrimPrefix(d, "*."))
		if d == "" {
			continue
		}
		if wild {
			d = "*." + d
		}
		set[d] = true
	}
	return set
}

// covers reports whether set names host under any of its hoster's domains, or
// holds a "*." entry for a domain above it.
func covers(set map[string]bool, host string) bool {
	if len(set) == 0 {
		return false
	}
	host = hostalias.Canonical(host)
	for _, name := range hostalias.Names(host) {
		if set[name] {
			return true
		}
	}
	for parent := above(host); parent != ""; parent = above(parent) {
		for _, name := range hostalias.Names(parent) {
			if set["*."+name] {
				return true
			}
		}
	}
	return false
}

// above returns the domain host is a subdomain of, "" for a top-level one.
func above(host string) string {
	_, parent, ok := strings.Cut(host, ".")
	if !ok || !strings.Contains(parent, ".") {
		return ""
	}
	return parent
}
