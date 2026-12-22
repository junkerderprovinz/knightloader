package yetishare

import (
	"context"
	"errors"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	// prio ranks a premium login above every debrid service.
	prio = 60
	// freePrio puts the free client below every debrid service (43 and up).
	freePrio = 42
)

// Resolver claims a site's file links while its backend has a premium login,
// and answers what is behind any of them.
type Resolver struct {
	Backend *Backend
}

var (
	_ resolver.Resolver    = Resolver{}
	_ resolver.LoginHoster = Resolver{}
	_ resolver.Inspector   = Resolver{}
)

func (r Resolver) site() *Site { return r.Backend.client.site }

func (r Resolver) Info() resolver.Info { return resolver.Info{ID: r.site().ID, Prio: prio} }

func (r Resolver) Domains() []string { return []string{r.site().Host} }

func (r Resolver) Match(raw string) bool {
	_, ok := r.site().Normalize(raw)
	return ok && r.Backend.Ready()
}

// LoginHost is the host whose login the resolver downloads on. The
// dispatcher ranks it at that login's row.
func (r Resolver) LoginHost() string { return r.site().Host }

// Resolve says what to fetch without asking the site. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// reads the file page when the download starts.
func (r Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := r.site().Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New(r.site().Name + ": not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect reads the file page of each link, one after the other and without
// signing in, for its name, size and whether it is still there. A link that
// is no file of the site and a page that could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	c := r.Backend.client
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		if _, ok := c.site.Normalize(raw); !ok {
			continue
		}
		if asked {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(r.Backend.inspectPause):
			}
		}
		asked = true
		switch p, err := c.Open(ctx, c.NewSession(), raw); {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil && p.Name != "":
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: p.Name, Size: p.Size}
		}
	}
	return out
}

// FreeResolver claims every file link of Site for a free download.
type FreeResolver struct {
	Site *Site
}

var _ resolver.Resolver = FreeResolver{}

func (r FreeResolver) Info() resolver.Info { return resolver.Info{ID: r.Site.FreeID(), Prio: freePrio} }

func (r FreeResolver) Match(raw string) bool {
	_, ok := r.Site.Normalize(raw)
	return ok
}

// Resolve says what to fetch without asking the site, over the one
// connection a free download gets.
func (r FreeResolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := r.Site.Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New(r.Site.Name + ": not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}
