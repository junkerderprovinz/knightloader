// Package kvs downloads from video sites built on Kernel Video Sharing, the
// script behind many tube sites, so their links need neither JDownloader nor
// yt-dlp. The video page hands its player the links of the video's
// qualities, scrambled by the site's licence code on some sites; the client
// puts them right as the player does and fetches the best quality that
// answers. The page patterns, the scrambling and the sites follow
// JDownloader's KernelVideoSharingComV2 and its subclasses (GPLv3).
//
// Each site is a Site in Sites: its domains and how its video pages are
// addressed. A debrid service that carries a site stays ahead of the client.
package kvs

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "kvs"

// prio puts the client below every debrid service (43 and up), as the other
// free clients of our own.
const prio = 42

// Resolver claims the video pages of the sites and answers what is behind
// them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

// Domains are the domains of every site.
func (r Resolver) Domains() []string {
	var out []string
	for _, s := range Sites {
		out = append(out, s.Domains...)
	}
	return out
}

func (r Resolver) Match(raw string) bool {
	_, s := r.Client.sites.page(raw)
	return s != nil
}

// Normalize writes a video page of any of the sites over https, without www,
// its query and a closing slash, so two spellings of one page compare equal.
// It reports false for anything else.
func Normalize(raw string) (string, bool) {
	page, s := defaultIndex.page(raw)
	if s == nil {
		return "", false
	}
	return strings.TrimSuffix(strings.Replace(page, "https://www.", "https://", 1), "/"), true
}

var defaultIndex = newIndex(Sites)

// Resolve says what to fetch without asking the site. It runs while the app
// holds its lock, so the name comes from Inspect, and the backend reads the
// page when the download starts.
func (r Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	page, s := r.Client.sites.page(req.URL)
	if s == nil {
		return resolver.Result{}, errors.New("kvs: not a link to a video")
	}
	return resolver.Result{DirectURL: page, Name: req.URL}, nil
}

// InspectPause spaces the page reads of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the page of each link, one after the other, for the video's
// name and whether it is still there. A link that is no video of the sites
// and a page that could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		if !r.Match(raw) {
			continue
		}
		if asked {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(InspectPause):
			}
		}
		asked = true
		name, err := r.Client.name(ctx, raw)
		switch {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil && name != "":
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: name}
		}
	}
	return out
}
