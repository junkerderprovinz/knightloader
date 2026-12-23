package app

import (
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/kvs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
)

// ownNames name the hosters whose client code carries no name.
var ownNames = map[string]string{
	"alfafile.net":    "Alfafile",
	"archive.org":     "archive.org",
	"filecat.net":     "FileCat",
	"filefactory.com": "FileFactory",
	"filer.net":       "Filer.net",
	"gigapeta.com":    "GigaPeta",
	"hitfile.net":     "Hitfile",
	"icerbox.com":     "Icerbox",
	"k2s.cc":          "Keep2Share",
	"turbobit.net":    "Turbobit",
	"upstore.net":     "Upstore",
	"webshare.cz":     "Webshare.cz",
}

// clientName is the name the client behind res goes by, "" where its code
// has none.
func clientName(res resolver.Resolver, be backend) string {
	if r, ok := res.(xfs.Resolver); ok {
		return r.Site.Name
	}
	if r, ok := res.(yetishare.Resolver); ok {
		return r.Backend.Client().Site().Name
	}
	if hb, ok := be.(*hoster.Backend); ok {
		return hb.Name
	}
	return ""
}

// hosterNames maps every domain of a hoster KnightLoader has a client for to
// the hoster's name. The KVS sites are left out, since their client's name is
// the script's.
func (a *App) hosterNames() map[string]string {
	out := map[string]string{}
	for host, name := range ownNames {
		for _, n := range hostalias.Names(host) {
			out[n] = name
		}
	}
	for _, res := range a.Registry.List() {
		hc, ok := res.(resolver.HosterClient)
		if !ok || res.Info().ID == kvs.ResolverID {
			continue
		}
		name := clientName(res, a.backendFor(res.Info().ID))
		if name == "" {
			continue
		}
		for _, d := range hc.Domains() {
			if strings.HasPrefix(d, "*.") {
				continue
			}
			for _, n := range hostalias.Names(d) {
				out[n] = name
			}
		}
	}
	return out
}
