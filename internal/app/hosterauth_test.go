package app

// The hoster/debrid split, at the one place it is decided: which hosts the
// "add a login" picker offers.

import (
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
)

// pickerHosts is what the "add a login" picker offers, by id.
func pickerHosts(t *testing.T) map[string]hosterauth.Host {
	t.Helper()
	a := newQueueApp(t)
	offered := map[string]hosterauth.Host{}
	for _, h := range a.HosterHosts() {
		offered[h.ID] = h
	}
	return offered
}

// A login is only worth saving where a client of KnightLoader's own signs in
// with it, so the picker offers no other host.
func TestHosterPickerOffersOnlyHostsWithAnOwnLogin(t *testing.T) {
	offered := pickerHosts(t)
	for host := range offered {
		if !ownLogin(host) {
			t.Errorf("%s is offered as a hoster login without a client to use it", host)
		}
	}
	for _, host := range []string{"zevera.com", "premiumize.me", "facebook.com", "dropbox.com", "eweka.nl"} {
		if _, ok := offered[host]; ok {
			t.Errorf("%s is offered as a hoster login", host)
		}
	}
	if _, ok := offered["ddownload.com"]; !ok {
		t.Error("ddownload.com is missing from the picker")
	}
}

// The picker shows the name KnightLoader's own client goes by.
func TestHosterPickerNamesAHosterByItsOwnName(t *testing.T) {
	offered := pickerHosts(t)
	for host, want := range map[string]string{
		"ddownload.com": "ddownload",
		"wetafiles.com": "WetaFiles",
		"keep2share.cc": "Keep2Share",
		"turbobit.net":  "Turbobit",
	} {
		if got := offered[host].Label; got != want {
			t.Errorf("%s is named %q, want %q", host, got, want)
		}
	}
}

// A debrid service in the catalogue without a client would take a key and then
// route nothing, and a client without a catalogue entry could never get one.
func TestEveryDebridServiceInTheCatalogueHasAClient(t *testing.T) {
	built := map[string]bool{}
	for _, s := range debridServices {
		built[s.id] = true
	}
	for _, svc := range accounts.Catalogue {
		if svc.Group != accounts.GroupDebrid || svc.ID == "torbox" {
			continue
		}
		if !built[svc.ID] {
			t.Errorf("catalogue service %q has no entry in debridServices", svc.ID)
		}
		delete(built, svc.ID)
	}
	for id := range built {
		t.Errorf("debridServices builds %q, which the catalogue does not offer", id)
	}
}

// A multihoster that lists YouTube must not take it from yt-dlp, which gives
// the link its variant rows and title; TorBox's own streaming entries count
// as media sites too.
func TestDebridHostListsLeaveMediaSitesToYtdlp(t *testing.T) {
	torboxAll := map[string]bool{"rapidgator.net": true, "vk.com": true}
	torboxFiles := map[string]bool{"rapidgator.net": true}
	media := knownMediaSites(torboxAll, torboxFiles)

	listed := map[string]bool{"youtube.com": true, "youtu.be": true, "soundcloud.com": true, "vk.com": true, "katfile.com": true}
	got := withoutHosts(listed, media)
	if len(got) != 1 || !got["katfile.com"] {
		t.Errorf("routed hosts = %v, want only katfile.com", got)
	}
	if !listed["youtube.com"] {
		t.Error("withoutHosts changed the list it was given")
	}
}
