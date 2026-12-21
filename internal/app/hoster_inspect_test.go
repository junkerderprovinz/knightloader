package app

import (
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

func collectedLink(a *App, id, url string, mode core.DownloadMode) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tasks[id] = &core.Task{ID: id, URL: url, Name: url, Package: "Isle of Dogs", Status: core.StatusCollected, Enabled: true, Mode: mode}
}

// Links a debrid service would unlock arrive from Click'n'Load as bare
// addresses. The hoster's own client names them, sizes them and says whether
// they are there.
func TestHosterLinksTakeNameSizeAndStateFromTheirOwnClient(t *testing.T) {
	a := newOrderApp(t)
	const part1 = "https://native.example/file/aaa"
	const gone = "https://native.example/file/bbb"
	const plain = "https://example.com/holiday.zip"
	collectedLink(a, "p1", part1, core.ModePremium)
	collectedLink(a, "gone", gone, core.ModePremium)
	collectedLink(a, "plain", plain, core.ModeUnknown)
	native := &nativeClient{infos: map[string]resolver.LinkInfo{
		part1: {Availability: core.AvailOnline, Name: "isle.of.dogs.part1.rar", Size: 4 << 30},
		gone:  {Availability: core.AvailOffline, Name: "bbb"},
	}}
	a.Registry.Register(native)

	a.inspectHosterLinks([]string{"p1", "gone", "plain"})

	a.mu.Lock()
	defer a.mu.Unlock()
	if p := a.tasks["p1"]; p.Name != "isle.of.dogs.part1.rar" || p.Size != 4<<30 || p.Online != core.AvailOnline {
		t.Errorf("online part = name %q, size %d, state %q; want the client's name, its size and online", p.Name, p.Size, p.Online)
	}
	if g := a.tasks["gone"]; g.Name != gone || g.Online != core.AvailOffline {
		t.Errorf("offline part = name %q, state %q; want the address kept and offline", g.Name, g.Online)
	}
	native.mu.Lock()
	defer native.mu.Unlock()
	for _, u := range native.asked {
		if u == plain {
			t.Error("a plain file was sent to the hoster's client; it has its own HEAD probe")
		}
	}
}

// A name the link already had, from the site or a rule, stays.
func TestTheOwnClientDoesNotRenameANamedLink(t *testing.T) {
	a := newOrderApp(t)
	const part = "https://native.example/file/aaa"
	collectedLink(a, "p1", part, core.ModePremium)
	a.mu.Lock()
	a.tasks["p1"].Name = "chosen.rar"
	a.mu.Unlock()
	a.Registry.Register(&nativeClient{infos: map[string]resolver.LinkInfo{part: {Availability: core.AvailOnline, Name: "client.rar", Size: 10}}})

	a.inspectHosterLinks([]string{"p1"})

	a.mu.Lock()
	defer a.mu.Unlock()
	if got := a.tasks["p1"].Name; got != "chosen.rar" {
		t.Errorf("name = %q, want the one the link already had", got)
	}
}
