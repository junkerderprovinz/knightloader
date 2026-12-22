package filehost

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
)

func TestACuratedHosterCountsUnderItsAliasDomains(t *testing.T) {
	var l List
	for _, host := range []string{"rapidgator.net", "rg.to", "www.rg.to", "ul.to", "desfichiers.com", "fboom.me", "publish2.me", "nitroflare.net"} {
		if !l.Hoster(host) {
			t.Errorf("Hoster(%q) = false, want true", host)
		}
	}
	if l.Hoster("example.com") {
		t.Error("Hoster(example.com) = true, want false")
	}
}

// A hoster's file servers hand out the file itself to a plain GET.
func TestASubdomainOfACuratedHosterIsNoHoster(t *testing.T) {
	if new(List).Hoster("pr12.rapidgator.net") {
		t.Error("a Rapidgator file server counts as a hoster page")
	}
}

func TestTheCuratedListNamesEachHosterByItsMainDomain(t *testing.T) {
	list := Curated()
	if len(list) == 0 {
		t.Fatal("the curated list is empty")
	}
	for _, host := range list {
		if main := hostalias.Canonical(host); main != host {
			t.Errorf("%q is listed under an alias of %q", host, main)
		}
	}
	if !slices.Contains(list, "rapidgator.net") {
		t.Errorf("Curated() = %v, want rapidgator.net among them", list)
	}
}

func TestAClientsDomainCountsWithItsAliasesAndSubdomainsOnlyWithAStar(t *testing.T) {
	var l List
	l.SetClients([]string{"krakenfiles.com", "*.sharepoint.com"})
	for host, want := range map[string]bool{
		"krakenfiles.com":           true,
		"www.krakenfiles.com":       true,
		"s1.krakenfiles.com":        false,
		"contoso-my.sharepoint.com": true,
		"sharepoint.com":            false,
		"workupload.com":            false,
	} {
		if got := l.Hoster(host); got != want {
			t.Errorf("Hoster(%q) = %v, want %v", host, got, want)
		}
	}
}

// A debrid service matches a hoster's subdomains as well, so they are its
// business and not a plain GET's.
func TestAServicesHostCountsWithItsSubdomains(t *testing.T) {
	var l List
	l.SetServices(map[string]bool{"listed.example": true, "mega.co.nz": true})
	for _, host := range []string{"listed.example", "dl.listed.example", "mega.nz", "eu.mega.nz"} {
		if !l.Hoster(host) {
			t.Errorf("Hoster(%q) = false, want true", host)
		}
	}
	if l.Hoster("unlisted.example") {
		t.Error("a host no service lists counts as a hoster")
	}
}

func TestSettingAgainReplacesTheLastList(t *testing.T) {
	var l List
	l.SetClients([]string{"krakenfiles.com"})
	l.SetServices(map[string]bool{"listed.example": true})
	l.SetClients(nil)
	l.SetServices(nil)
	if l.Hoster("krakenfiles.com") || l.Hoster("listed.example") {
		t.Error("a host dropped from the list still counts")
	}
}
