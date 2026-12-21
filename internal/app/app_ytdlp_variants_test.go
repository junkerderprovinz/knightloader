package app

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/watch"
)

// tasksSharingURL returns copies of every row of a family, which all share the
// link's exact URL. Copies taken under a.mu, since the probe goroutine writes
// these fields and live pointers would let a reader see half a rename.
func tasksSharingURL(a *App, url string) []core.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []core.Task
	for _, x := range a.tasks {
		if x.URL == url {
			out = append(out, *x)
		}
	}
	return out
}

// With no preset saved, a bare paste becomes five enabled rows sharing one URL
// and package.
func TestExpandYtdlpVariantsCreatesAllFiveRowsWithDefaultPreset(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Never Gonna Give You Up"
	wireYtdlp(a, fake)

	const url = "https://youtube.com/watch?v=dQw4w9WgXcQ"
	created := a.AddLinks([]string{url}, "")
	if len(created) != 1 {
		t.Fatalf("AddLinks created %d tasks, want 1 (the sibling rows are not staged through this same path)", len(created))
	}

	waitFor(t, "expandYtdlpVariants to add the four sibling rows", func() bool {
		return len(tasksSharingURL(a, url)) == 5
	})

	family := tasksSharingURL(a, url)
	seen := map[ytdlp.Variant]bool{}
	for _, x := range family {
		if x.URL != url {
			t.Errorf("sibling URL = %q, want every row to share %q", x.URL, url)
		}
		if x.Package != family[0].Package {
			t.Errorf("sibling package = %q, want every row in the same package %q", x.Package, family[0].Package)
		}
		if !x.Enabled {
			t.Errorf("row %q started disabled, want every row enabled under the default preset", x.Variant)
		}
		kind, _ := variantDecode(x.Variant)
		seen[kind] = true
	}
	for _, v := range ytdlp.Variants() {
		if !seen[v] {
			t.Errorf("no row was created for variant %q", v)
		}
	}
}

// Variants a saved preset leaves out are still staged as rows, but set aside
// and switched off.
func TestExpandYtdlpVariantsRespectsASavedHosterPreset(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Some Video"
	// A source with a 720p track keeps the preset's cap once the probe
	// resolves it; one without any would turn it into best.
	fake.formats = probeUpTo720
	wireYtdlp(a, fake)

	if err := a.SetHosterPreset("youtube.com", ytdlp.HosterPreset{
		Variants:    []ytdlp.Variant{ytdlp.VariantVideo, ytdlp.VariantAudio, ytdlp.VariantSubtitle},
		Quality:     ytdlp.Quality720p,
		AudioFormat: "mp3",
	}); err != nil {
		t.Fatalf("SetHosterPreset: %v", err)
	}

	const url = "https://youtube.com/watch?v=preseeded00"
	created := a.AddLinks([]string{url}, "")
	if len(created) != 1 {
		t.Fatalf("AddLinks created %d tasks, want 1", len(created))
	}

	waitForProbedFamily(t, a, url)

	for _, x := range tasksSharingURL(a, url) {
		kind, sub := variantDecode(x.Variant)
		switch kind {
		case ytdlp.VariantVideo:
			if !x.Enabled {
				t.Error("video row disabled, want it enabled per the saved preset")
			}
			if sub != string(ytdlp.Quality720p) {
				t.Errorf("video row's own quality = %q, want the saved preset's %q", sub, ytdlp.Quality720p)
			}
		case ytdlp.VariantAudio:
			if !x.Enabled {
				t.Error("audio row disabled, want it enabled per the saved preset")
			}
			if sub != "mp3" {
				t.Errorf("audio row's own format = %q, want the saved preset's %q", sub, "mp3")
			}
		case ytdlp.VariantSubtitle:
			if !x.Enabled {
				t.Error("subtitle row disabled, want it enabled per the saved preset")
			}
		case ytdlp.VariantThumbnail, ytdlp.VariantDescription:
			if x.Enabled {
				t.Errorf("%q row enabled, want it disabled; the saved preset leaves it out of Variants()", kind)
			}
			if !x.VariantOff {
				t.Errorf("%q row is in view, want it set aside; the saved preset leaves it out of Variants()", kind)
			}
			continue
		}
		if x.VariantOff {
			t.Errorf("%q row is set aside, want it in view; the saved preset lists it", kind)
		}
	}
}

// A link sent with a format of its own, as the extension's video button sends
// it, stages that one row in view and sets the others aside, whatever the
// host's preset lists. The preset itself stays as it was.
func TestALinksOwnFormatStandsInForThePreset(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Some Video"
	// The 1080p a link asks for outlasts the probe only on a source with a
	// 1080p track.
	fake.formats = testProbeFormats
	wireYtdlp(a, fake)
	if err := a.SetHosterPreset("youtube.com", ytdlp.HosterPreset{
		Variants: []ytdlp.Variant{ytdlp.VariantVideo, ytdlp.VariantThumbnail}, Quality: ytdlp.Quality720p, AudioFormat: "mp3",
	}); err != nil {
		t.Fatalf("SetHosterPreset: %v", err)
	}

	cases := []struct {
		format string
		on     ytdlp.Variant
		sub    string
	}{
		{"audio", ytdlp.VariantAudio, "mp3"},
		{"1080p", ytdlp.VariantVideo, "1080p"},
		{"video", ytdlp.VariantVideo, "best"},
	}
	for i, c := range cases {
		url := "https://youtube.com/watch?v=ownformat0" + string(rune('a'+i))
		if _, err := a.AddLinksWithOptions([]string{url}, "", OriginCnL, LinkBatchOptions{Format: c.format}); err != nil {
			t.Fatalf("format %q: %v", c.format, err)
		}
		waitForProbedFamily(t, a, url)
		for _, x := range tasksSharingURL(a, url) {
			kind, sub := variantDecode(x.Variant)
			if kind == c.on {
				if !x.Enabled || x.VariantOff {
					t.Errorf("format %q: the %s row is not in view", c.format, kind)
				}
				if sub != c.sub {
					t.Errorf("format %q: the %s row stores %q, want %q", c.format, kind, sub, c.sub)
				}
				continue
			}
			if x.Enabled || !x.VariantOff {
				t.Errorf("format %q: the %s row is in view, want it set aside", c.format, kind)
			}
		}
	}
	if got := a.HosterPresetFor("youtube.com"); got.Quality != ytdlp.Quality720p || len(got.Variants) != 2 {
		t.Errorf("the saved preset became %+v", got)
	}
}

func TestALinksOwnChoiceStagesThoseRowsAtThoseQualities(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Some Video"
	// The chosen 720p outlasts the probe only on a source with a 720p track.
	fake.formats = probeUpTo720
	wireYtdlp(a, fake)
	const url = "https://youtube.com/watch?v=ownchoice01"
	if _, err := a.AddLinksWithOptions([]string{url}, "", OriginCnL, LinkBatchOptions{Choice: &ytdlp.LinkChoice{
		Variants: []ytdlp.Variant{ytdlp.VariantVideo, ytdlp.VariantAudio, ytdlp.VariantSubtitle}, Quality: ytdlp.Quality720p, AudioFormat: "mp3",
	}}); err != nil {
		t.Fatal(err)
	}
	waitForProbedFamily(t, a, url)
	want := map[ytdlp.Variant]string{ytdlp.VariantVideo: "720p", ytdlp.VariantAudio: "mp3", ytdlp.VariantSubtitle: "best"}
	for _, x := range tasksSharingURL(a, url) {
		kind, sub := variantDecode(x.Variant)
		pick, chosen := want[kind]
		if chosen != (x.Enabled && !x.VariantOff) {
			t.Errorf("the %s row in view is %v, want %v", kind, x.Enabled && !x.VariantOff, chosen)
		}
		if chosen && sub != pick {
			t.Errorf("the %s row stores %q, want %q", kind, sub, pick)
		}
	}
}

func TestALinkWithAChoiceAndAFormatIsRefused(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	choice := &ytdlp.LinkChoice{Variants: []ytdlp.Variant{ytdlp.VariantVideo}}
	if _, err := a.AddLinksWithOptions([]string{"https://youtube.com/watch?v=bothsent001"}, "", OriginCnL, LinkBatchOptions{Format: "audio", Choice: choice}); err == nil {
		t.Error("a format and a choice were taken together")
	}
	if _, err := a.AddLinksWithOptions([]string{"https://youtube.com/watch?v=badchoice01"}, "", OriginCnL, LinkBatchOptions{Choice: &ytdlp.LinkChoice{}}); err == nil {
		t.Error("a choice of no rows was taken")
	}
}

// A video sent to download starts the rows it chose, with auto-confirm off,
// and the rows set aside go as the last shown one leaves the collector.
func TestAVideoSentToStartQueuesItsChosenRows(t *testing.T) {
	a, _ := wiredYtdlpApp(t, func(s *settings.Settings, _ string) { s.AutoConfirm = false })
	a.SetHalted(true)
	const url = "https://youtube.com/watch?v=startnow001"
	if _, err := a.AddLinksWithOptions([]string{url}, "", OriginCnL, LinkBatchOptions{
		Start: true, Choice: &ytdlp.LinkChoice{Variants: []ytdlp.Variant{ytdlp.VariantVideo, ytdlp.VariantThumbnail}},
	}); err != nil {
		t.Fatal(err)
	}
	rows := tasksSharingURL(a, url)
	if len(rows) != 2 {
		t.Errorf("the link kept %d rows, want the two chosen", len(rows))
	}
	for _, x := range rows {
		kind, _ := variantDecode(x.Variant)
		if kind != ytdlp.VariantVideo && kind != ytdlp.VariantThumbnail {
			t.Errorf("the %s row was kept, though it was not chosen", kind)
		}
		if x.Status != core.StatusQueued {
			t.Errorf("the chosen %s row is %s, want queued", kind, x.Status)
		}
	}
}

// A video sent to start again while its first send runs or is done starts no
// second download where the duplicate policy keeps copies out, and the answer
// names the row it already has. Nobody is there to answer ask, so it keeps
// the copy out too. Include downloads a finished video again, and a running
// one is folded into its row as any second paste is.
func TestAVideoSentToStartAgainIsAlreadyThere(t *testing.T) {
	for _, c := range []struct {
		policy string
		first  core.Status
		again  bool
	}{
		{"exclude", core.StatusRunning, false},
		{"exclude", core.StatusDone, false},
		{"ask", core.StatusRunning, false},
		{"ask", core.StatusDone, false},
		{"exclude-and-remove", core.StatusRunning, false},
		{"exclude-and-remove", core.StatusDone, false},
		{"include", core.StatusRunning, false},
		{"include", core.StatusDone, true},
	} {
		name := c.policy + " with the first " + string(c.first)
		a, base := wiredYtdlpApp(t, func(s *settings.Settings, _ string) { s.AutoConfirm, s.DupesOnStart = false, c.policy })
		a.SetHalted(true)
		const url = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
		send := func() LinkBatch {
			b, err := a.AddLinkBatch([]string{url}, "", OriginCnL, LinkBatchOptions{
				Start: true, Choice: &ytdlp.LinkChoice{Variants: []ytdlp.Variant{ytdlp.VariantVideo}, Quality: ytdlp.Quality360p},
			})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return b
		}
		first := send()
		if len(first.Created) != 1 {
			t.Fatalf("%s: the first send created %d rows", name, len(first.Created))
		}
		id := first.Created[0].ID
		if c.first == core.StatusDone {
			// With its name and size known, as a real download leaves it.
			finish(t, a, base, id, "Me at the zoo.mp4")
			a.mu.Lock()
			a.tasks[id].Size = 791367
			a.mu.Unlock()
		} else {
			setStatus(a, id, c.first)
		}

		again := send()
		rows := tasksSharingURL(a, url)
		if c.again {
			started := 0
			for _, x := range rows {
				if x.Status == core.StatusQueued {
					started++
				}
			}
			if len(again.Created) != 1 || started != 1 {
				t.Errorf("%s: sent again, %d rows were created and %d queued, want a second download", name, len(again.Created), started)
			}
			continue
		}
		if len(rows) != 1 {
			t.Errorf("%s: sent again, %d rows share the link, want the first alone", name, len(rows))
		}
		if len(again.Listed) != 1 || again.Listed[0].ID != id {
			t.Errorf("%s: sent again, the answer lists %d rows, want the first send's", name, len(again.Listed))
		}
	}
}

// A video sent to start again with the same pick is the same download, also
// once the probe has turned the first row's pick into the source's own track.
func TestAVideoSentAgainAfterItsPickWasResolvedIsAlreadyThere(t *testing.T) {
	a, _ := newRuleApp(t, func(s *settings.Settings, _ string) { s.AutoConfirm, s.DupesOnStart = false, "exclude" })
	fake, _ := newFakeYtdlp()
	fake.title = "Some Video"
	wireYtdlp(a, fake)
	a.SetHalted(true)
	const url = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
	send := func(start bool) LinkBatch {
		b, err := a.AddLinkBatch([]string{url}, "", OriginCnL, LinkBatchOptions{
			Start: start, KeepCollected: !start,
			Choice: &ytdlp.LinkChoice{Variants: []ytdlp.Variant{ytdlp.VariantVideo}, Quality: ytdlp.Quality360p},
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// Kept in the collector, where the probe resolves a row's pick, as it does
	// when the probe answers before the start reaches the row.
	first := send(false)
	if len(first.Created) != 1 {
		t.Fatalf("the first send created %d rows", len(first.Created))
	}
	id := first.Created[0].ID
	// A source without tracks resolves the cap to best. The send's answer is
	// copied after the probe has started, so it can already hold this pick and
	// is no measure of whether the probe has landed.
	resolved := variantEncode(ytdlp.VariantVideo, string(ytdlp.QualityBest))
	waitFor(t, "the probe resolving the row's pick", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.tasks[id].Variant == resolved
	})
	setStatus(a, id, core.StatusRunning)
	before := len(tasksSharingURL(a, url))

	again := send(true)
	if rows := tasksSharingURL(a, url); len(again.Created) != 0 || len(rows) != before {
		t.Errorf("sent again, %d rows were created and %d share the link, want none and %d", len(again.Created), len(rows), before)
	}
	if len(again.Listed) != 1 || again.Listed[0].ID != id {
		t.Errorf("sent again, the answer lists %d rows, want the first send's", len(again.Listed))
	}
}

// A video sent again with a pick of its own that the list has no row for gets
// a row for that pick, while the rows the list already has for it are not
// fetched twice, and a row of the link still in the collector is left there.
func TestAVideoSentAgainWithAnotherPickGetsARowOfItsOwn(t *testing.T) {
	video := []ytdlp.Variant{ytdlp.VariantVideo}
	both := []ytdlp.Variant{ytdlp.VariantVideo, ytdlp.VariantAudio}
	for _, c := range []struct {
		name   string
		first  core.Status
		before ytdlp.LinkChoice
		again  ytdlp.LinkChoice
		want   []string
	}{
		{"a track after the best video, done", core.StatusDone,
			ytdlp.LinkChoice{Variants: video, Quality: ytdlp.QualityBest},
			ytdlp.LinkChoice{Variants: video, Quality: ytdlp.QualityBest, VideoTrack: "720p mp4 avc1"},
			[]string{"video:720p mp4 avc1"}},
		{"a cap after the best video, running", core.StatusRunning,
			ytdlp.LinkChoice{Variants: video, Quality: ytdlp.QualityBest},
			ytdlp.LinkChoice{Variants: video, Quality: ytdlp.Quality720p},
			[]string{"video:720p"}},
		{"another audio track beside the same video", core.StatusDone,
			ytdlp.LinkChoice{Variants: both, Quality: ytdlp.QualityBest, AudioFormat: "best"},
			ytdlp.LinkChoice{Variants: both, Quality: ytdlp.QualityBest, AudioFormat: "best", AudioTrack: "opus 160k"},
			[]string{"audio:opus 160k"}},
	} {
		a, base := newRuleApp(t, func(s *settings.Settings, _ string) { s.AutoConfirm = false })
		fake, _ := newFakeYtdlp()
		fake.title = "Some Video"
		// The source has every track the picks name. Without them a probe
		// landing between two sends turns a cap into best, the same as the
		// running row, and the second send waits as a copy of it.
		fake.formats = append(slices.Clone(probeUpTo720), ytdlp.FormatEntry{FormatID: "250", Ext: "webm", Vcodec: "none", Acodec: "opus", Abr: 160, Filesize: 3500})
		wireYtdlp(a, fake)
		a.SetHalted(true)
		const url = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
		send := func(choice ytdlp.LinkChoice) LinkBatch {
			b, err := a.AddLinkBatch([]string{url}, "", OriginCnL, LinkBatchOptions{Start: true, Choice: &choice})
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			return b
		}
		first := send(c.before)
		had := map[string]bool{}
		for _, x := range tasksSharingURL(a, url) {
			had[x.ID] = true
			if c.first == core.StatusDone {
				finish(t, a, base, x.ID, "Me at the zoo "+x.ID+".mp4")
			} else {
				setStatus(a, x.ID, c.first)
			}
		}
		if len(first.Created) == 0 {
			t.Fatalf("%s: the first send created nothing", c.name)
		}

		again := send(c.again)
		if len(again.Created) == 0 {
			t.Errorf("%s: sent again with another pick, nothing was created and %d rows were listed", c.name, len(again.Listed))
			continue
		}
		var added []string
		for _, x := range tasksSharingURL(a, url) {
			if had[x.ID] {
				continue
			}
			if x.Status != core.StatusQueued {
				t.Errorf("%s: the new %s row is %s, want queued", c.name, x.Variant, x.Status)
			}
			added = append(added, x.Variant)
		}
		if !slices.Equal(added, c.want) {
			t.Errorf("%s: sent again, the new rows are %q, want %q", c.name, added, c.want)
		}

		same := send(c.again)
		if len(same.Created) != 0 || len(same.Listed) == 0 {
			t.Errorf("%s: the same pick a third time created %d rows and listed %d, want it already there", c.name, len(same.Created), len(same.Listed))
		}
	}

	a, _ := wiredYtdlpApp(t, func(s *settings.Settings, _ string) { s.AutoConfirm = false })
	a.SetHalted(true)
	const url = "https://www.youtube.com/watch?v=collected01"
	if _, err := a.AddLinksWithOptions([]string{url}, "", OriginPaste, LinkBatchOptions{Choice: &ytdlp.LinkChoice{Variants: video}}); err != nil {
		t.Fatal(err)
	}
	pasted := tasksSharingURL(a, url)
	if _, err := a.AddLinkBatch([]string{url}, "", OriginCnL, LinkBatchOptions{
		Start: true, Choice: &ytdlp.LinkChoice{Variants: video, Quality: ytdlp.Quality480p},
	}); err != nil {
		t.Fatal(err)
	}
	for _, x := range pasted {
		for _, y := range tasksSharingURL(a, url) {
			if y.ID == x.ID && y.Status != core.StatusCollected {
				t.Errorf("the pasted %s row is %s after another pick was sent to start, want it left in the collector", x.Variant, y.Status)
			}
		}
	}
}

func TestALinkWithAFormatNoRowCanMeanIsRefused(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	if _, err := a.AddLinksWithOptions([]string{"https://youtube.com/watch?v=badformat01"}, "", OriginCnL, LinkBatchOptions{Format: "8k"}); err == nil {
		t.Error("an unknown format was taken")
	}
	if n := len(tasksSharingURL(a, "https://youtube.com/watch?v=badformat01")); n != 0 {
		t.Errorf("%d rows were staged for a refused batch", n)
	}
}

// An unconfigured host answers with what a bare paste would stage.
func TestHosterPresetForReturnsTheDefaultWhenNothingWasSaved(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	got := a.HosterPresetFor("neverconfigured.example")
	want := ytdlp.DefaultHosterPreset()
	if len(got.Variants) != len(want.Variants) || got.Quality != want.Quality || got.AudioFormat != want.AudioFormat {
		t.Errorf("HosterPresetFor(unset host) = %+v, want the default %+v", got, want)
	}
}

// Saving one host's preset must not disturb another host's.
func TestSetHosterPresetPersistsAcrossHosts(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})

	if err := a.SetHosterPreset("youtube.com", ytdlp.HosterPreset{
		Variants: []ytdlp.Variant{ytdlp.VariantVideo}, Quality: ytdlp.Quality480p, AudioFormat: "best",
	}); err != nil {
		t.Fatalf("SetHosterPreset(youtube.com): %v", err)
	}
	if err := a.SetHosterPreset("vimeo.com", ytdlp.HosterPreset{
		Variants: []ytdlp.Variant{ytdlp.VariantAudio}, Quality: ytdlp.QualityBest, AudioFormat: "opus",
	}); err != nil {
		t.Fatalf("SetHosterPreset(vimeo.com): %v", err)
	}

	yt := a.HosterPresetFor("youtube.com")
	if len(yt.Variants) != 1 || yt.Variants[0] != ytdlp.VariantVideo || yt.Quality != ytdlp.Quality480p {
		t.Errorf("youtube.com preset = %+v, want the one just saved for it", yt)
	}
	vm := a.HosterPresetFor("vimeo.com")
	if len(vm.Variants) != 1 || vm.Variants[0] != ytdlp.VariantAudio || vm.AudioFormat != "opus" {
		t.Errorf("vimeo.com preset = %+v, want the one just saved for it, undisturbed by youtube.com's own save", vm)
	}
}

// A link from youtu.be stages with the preset saved for youtube.com, since the
// two are one site, and the gear on its package edits that preset instead of
// starting a second one for youtu.be.
func TestAPresetCoversEveryAddressOfItsSite(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Short Link"
	wireYtdlp(a, fake)
	if err := a.SetHosterPreset("youtube.com", ytdlp.HosterPreset{
		Variants: []ytdlp.Variant{ytdlp.VariantAudio}, AudioFormat: "mp3", AudioBitrate: "192",
	}); err != nil {
		t.Fatal(err)
	}

	const url = "https://youtu.be/dQw4w9WgXcQ"
	a.AddLinks([]string{url}, "")
	waitFor(t, "the family of the youtu.be link", func() bool { return len(tasksSharingURL(a, url)) == 5 })
	for _, x := range tasksSharingURL(a, url) {
		kind, sub := variantDecode(x.Variant)
		if want := kind != ytdlp.VariantAudio; x.VariantOff != want {
			t.Errorf("%s row set aside = %v, want %v as youtube.com's preset says", kind, x.VariantOff, want)
		}
		if kind == ytdlp.VariantAudio && (sub != "mp3" || x.AudioBitrate != "192") {
			t.Errorf("audio row = %q at %q, want youtube.com's mp3 at 192", sub, x.AudioBitrate)
		}
	}
	for _, host := range []string{"m.youtube.com", "music.youtube.com", "www.youtube.com"} {
		if got := a.HosterPresetFor(host); got.AudioFormat != "mp3" {
			t.Errorf("HosterPresetFor(%q) = %+v, want youtube.com's", host, got)
		}
	}
	if got := a.HosterPresetFor("vimeo.com"); got.AudioFormat != "best" {
		t.Errorf("vimeo.com took youtube.com's preset: %+v", got)
	}

	if err := a.SetHosterPreset("youtu.be", ytdlp.HosterPreset{
		Variants: []ytdlp.Variant{ytdlp.VariantAudio}, AudioFormat: "flac",
	}); err != nil {
		t.Fatal(err)
	}
	presets := a.Settings.Get().YtdlpPresets
	if len(presets) != 1 || presets["youtube.com"].AudioFormat != "flac" {
		t.Errorf("presets = %+v, want youtube.com's changed and no second one", presets)
	}
}

// The gear on an m.youtube.com package sets the site's preset when there is
// none yet, or youtube.com and youtu.be links would still start with every
// variant switched on.
func TestAPresetFirstSetFromASubdomainCoversTheSite(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	if err := a.SetHosterPreset("m.youtube.com", ytdlp.HosterPreset{
		Variants: []ytdlp.Variant{ytdlp.VariantAudio}, AudioFormat: "mp3",
	}); err != nil {
		t.Fatal(err)
	}
	if presets := a.Settings.Get().YtdlpPresets; len(presets) != 1 || presets["youtube.com"].AudioFormat != "mp3" {
		t.Errorf("presets = %+v, want one saved for youtube.com", presets)
	}
	for _, host := range []string{"youtube.com", "youtu.be", "music.youtube.com"} {
		if got := a.HosterPresetFor(host); got.AudioFormat != "mp3" {
			t.Errorf("HosterPresetFor(%q) = %+v, want the one set from m.youtube.com", host, got)
		}
	}
}

// Picking a quality re-encodes only the sub-value; a video row stays a video
// row.
func TestSetTaskOptionsVariantQualityKeepsTheRowsOwnKind(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=quality0001"
	task := putTask(t, a, core.Task{
		URL: url, Name: url, Package: "watch", Status: core.StatusCollected, Enabled: true,
		Variant: "video:best",
	})

	q := "720p"
	if err := a.SetTaskOptions([]string{task.ID}, TaskOptions{VariantQuality: &q}); err != nil {
		t.Fatalf("SetTaskOptions: %v", err)
	}

	live := snapshot(t, a, task.ID)
	kind, sub := variantDecode(live.Variant)
	if kind != ytdlp.VariantVideo {
		t.Errorf("kind = %q after a quality-only edit, want it left as %q", kind, ytdlp.VariantVideo)
	}
	if sub != "720p" {
		t.Errorf("sub-value = %q, want the newly picked %q", sub, "720p")
	}
}

// The four siblings exist before the title probe answers, so the rename guard
// in setTaskName must treat same-URL rows as family, or all five stay in the
// package "watch".
func TestExpandYtdlpVariantsFamilyStillRenamesThePackageOnceNamed(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Me at the zoo"
	wireYtdlp(a, fake)

	const url = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
	created := a.AddLinks([]string{url}, "")
	if len(created) != 1 {
		t.Fatalf("AddLinks created %d tasks, want 1", len(created))
	}

	waitFor(t, "every row in the family to pick up the resolved package", func() bool {
		family := tasksSharingURL(a, url)
		if len(family) != 5 {
			return false
		}
		for _, x := range family {
			if x.Package != "Me at the zoo" {
				return false
			}
		}
		return true
	})
}

// familyOf stages one yt-dlp link whose title probe is still outstanding and
// returns the five rows it became.
func familyOf(t *testing.T, url, title string) (*App, []core.Task) {
	t.Helper()
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	wireYtdlp(a, blockingYtdlpBackend{title: title, release: release})

	if created := a.AddLinks([]string{url}, ""); len(created) != 1 {
		t.Fatalf("AddLinks created %d tasks, want 1", len(created))
	}
	waitFor(t, "expandYtdlpVariants to add the four sibling rows", func() bool {
		return len(tasksSharingURL(a, url)) == 5
	})
	return a, tasksSharingURL(a, url)
}

func rowOf(t *testing.T, family []core.Task, want ytdlp.Variant) string {
	t.Helper()
	for _, x := range family {
		if kind, _ := variantDecode(x.Variant); kind == want {
			return x.ID
		}
	}
	t.Fatalf("no %q row in the family", want)
	return ""
}

// wiredYtdlpApp is an app whose yt-dlp links go to a fake that answers the
// title probe at once, with mutate applied to its settings.
func wiredYtdlpApp(t *testing.T, mutate func(s *settings.Settings, base string)) (*App, string) {
	t.Helper()
	a, base := newRuleApp(t, mutate)
	fake, _ := newFakeYtdlp()
	fake.title = "Some Video"
	wireYtdlp(a, fake)
	return a, base
}

// waitForProbedFamily waits until url is five rows and its probe has reached
// the video row. Only then is a pick settled, since the probe resolves it
// against the source's tracks.
func waitForProbedFamily(t *testing.T, a *App, url string) {
	t.Helper()
	waitFor(t, "the family's five rows and the probe to reach them", func() bool {
		rows := tasksSharingURL(a, url)
		if len(rows) != 5 {
			return false
		}
		for _, x := range rows {
			if kind, _ := variantDecode(x.Variant); kind == ytdlp.VariantVideo && len(x.AvailableQualities) == 0 {
				return false
			}
		}
		return true
	})
}

// fiveRows returns the rows url became, failing unless there are five.
func fiveRows(t *testing.T, a *App, url string) []core.Task {
	t.Helper()
	rows := tasksSharingURL(a, url)
	if len(rows) != 5 {
		t.Fatalf("the link became %d rows, want 5", len(rows))
	}
	return rows
}

// The add-links form's folder, passwords, priority and comment are for the
// link, and a yt-dlp link is all five of its rows.
func TestTheAddLinksFormReachesEveryRowOfAYtdlpLink(t *testing.T) {
	a, base := wiredYtdlpApp(t, func(*settings.Settings, string) {})
	dir := filepath.Join(base, "Chosen")
	prio := 2
	const url = "https://youtube.com/watch?v=formopts001"
	if _, err := a.AddLinksWithOptions([]string{url}, "", OriginPaste, LinkBatchOptions{
		Dir: dir, Password: "archivepw", DownloadPassword: "linkpw",
		Comment: "from the form", Priority: &prio, Overrule: true,
	}); err != nil {
		t.Fatal(err)
	}

	for _, x := range fiveRows(t, a, url) {
		if x.Dir != dir || x.Password != "archivepw" || x.DownloadPassword != "linkpw" {
			t.Errorf("%q row has dir %q, passwords %q and %q; want the form's %q, archivepw and linkpw",
				x.Variant, x.Dir, x.Password, x.DownloadPassword, dir)
		}
		if x.Comment != "from the form" || x.Priority != 2 {
			t.Errorf("%q row has comment %q and priority %d, want the form's", x.Variant, x.Comment, x.Priority)
		}
	}
}

// A Packagizer rule shapes the row staging creates, and the rest of a yt-dlp
// link's rows are made from that one, so they land where the rule said.
func TestEveryRowOfAYtdlpLinkTakesWhatThePackagizerDecided(t *testing.T) {
	var dir string
	a, _ := wiredYtdlpApp(t, func(s *settings.Settings, base string) {
		dir = filepath.Join(base, "Clips")
		prio, yes := 3, true
		s.Categories = []settings.Category{{ID: "clips", Name: "Clips"}}
		s.Packagizer = rules.Set{Rules: []rules.Rule{{
			Name:       "clips",
			Conditions: []rules.Condition{{Field: rules.FieldHoster, Op: rules.OpEquals, Value: "youtube.com"}},
			Action: rules.Action{
				DownloadDir: dir, Category: "clips", Comment: "a clip", Priority: &prio, AutoExtract: &yes,
			},
		}}}
	})
	const url = "https://youtube.com/watch?v=packagize01"
	a.AddLinks([]string{url}, "")

	for _, x := range fiveRows(t, a, url) {
		if x.Dir != dir || x.Category != "clips" || x.Comment != "a clip" || x.Priority != 3 {
			t.Errorf("%q row has dir %q, category %q, comment %q, priority %d; want the rule's %q, clips, a clip, 3",
				x.Variant, x.Dir, x.Category, x.Comment, x.Priority, dir)
		}
		if x.AutoExtract == nil || !*x.AutoExtract {
			t.Errorf("%q row has auto-extract %v, want the rule's on", x.Variant, x.AutoExtract)
		}
	}
}

// A Click'n'Load submission's archive password goes on every row of the link.
func TestASubmittedPasswordReachesEveryRowOfAYtdlpLink(t *testing.T) {
	a, _ := wiredYtdlpApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=cnlpass0001"
	a.AddLinksCnL([]string{url}, "CnL", []string{"secret"})

	for _, x := range fiveRows(t, a, url) {
		if x.Password != "secret" {
			t.Errorf("%q row has password %q, want the submitted secret", x.Variant, x.Password)
		}
	}
}

// A dropped job with one link names one file. For a yt-dlp link the name goes
// on the row staging handed back, not on all five, which would point them all
// at one file.
func TestADroppedJobsFileNameNamesTheStagedRowOfAYtdlpLink(t *testing.T) {
	a, _ := wiredYtdlpApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=dropname001"
	a.stageWatchJob(watch.Job{URLs: []string{url}, Filename: "clip.mkv"})

	named := 0
	for _, x := range fiveRows(t, a, url) {
		if x.Filename == "" {
			continue
		}
		named++
		if kind, _ := variantDecode(x.Variant); kind != ytdlp.VariantVideo || x.Filename != "clip.mkv" {
			t.Errorf("%q row took the file name %q, want only the video row named clip.mkv", x.Variant, x.Filename)
		}
	}
	if named != 1 {
		t.Errorf("%d rows took the job's file name, want the one staged row", named)
	}
}

// The five rows of one video share one package, so moving any one of them
// moves all five. The row moved here is not the primary.
func TestSetPackageMovesTheWholeVariantFamily(t *testing.T) {
	const url = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
	a, family := familyOf(t, url, "Me at the zoo")

	a.SetPackage([]string{rowOf(t, family, ytdlp.VariantSubtitle)}, "Zoo trip")

	for _, x := range tasksSharingURL(a, url) {
		if x.Package != "Zoo trip" {
			t.Errorf("row %q is in package %q, want the whole family in %q", x.Variant, x.Package, "Zoo trip")
		}
	}
}

// The state a real paste reaches only when the probe lands in a narrow gap, set
// up by hand: every row already carries the real name, all five sit in the
// guessed package, and only the primary is in the id list, since the siblings
// were created after the bucket was assembled. The family's own rows must not
// veto each other's rename, and the new package must reach all five.
func TestAFamilyLeavesTheURLGuessWhenOnlyThePrimaryIsInTheIdList(t *testing.T) {
	const url = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
	a, family := familyOf(t, url, "Me at the zoo")
	primary := rowOf(t, family, ytdlp.VariantVideo)

	a.mu.Lock()
	for _, x := range a.tasks {
		if x.URL == url {
			x.Name = "Me at the zoo"
			x.Package = "watch"
		}
	}
	a.mu.Unlock()

	a.regressGuessedPackages([]string{primary})

	for _, x := range tasksSharingURL(a, url) {
		if x.Package != "Me at the zoo" {
			t.Errorf("row %q stayed in %q, want the whole family re-filed under %q", x.Variant, x.Package, "Me at the zoo")
		}
	}
}

// Two unrelated YouTube links both guess the package "watch", and one resolving
// its title must not drag the other along. Only rows sharing an exact URL are
// family.
func TestACoincidentalPackageCollisionIsStillLeftAlone(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	wireYtdlp(a, blockingYtdlpBackend{title: "unused", release: release})

	const mine = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
	const theirs = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	for _, u := range []string{mine, theirs} {
		if created := a.AddLinks([]string{u}, ""); len(created) != 1 {
			t.Fatalf("AddLinks(%s) created %d tasks, want 1", u, len(created))
		}
	}
	waitFor(t, "both links to become their own five-row families", func() bool {
		return len(tasksSharingURL(a, mine)) == 5 && len(tasksSharingURL(a, theirs)) == 5
	})

	// Every bare watch page guesses "watch". The other link's rows already
	// carry a real name, so they are a resolved batch this one must not touch.
	var primary string
	a.mu.Lock()
	for _, x := range a.tasks {
		switch x.URL {
		case mine:
			x.Name, x.Package = "Me at the zoo", "watch"
			if kind, _ := variantDecode(x.Variant); kind == ytdlp.VariantVideo {
				primary = x.ID
			}
		case theirs:
			x.Name, x.Package = "Never Gonna Give You Up", "watch"
		}
	}
	a.mu.Unlock()

	a.regressGuessedPackages([]string{primary})

	for _, x := range tasksSharingURL(a, mine) {
		if x.Package != "watch" {
			t.Errorf("row %q moved to %q, want the whole batch left in %q; an unrelated link already resolved into it", x.Variant, x.Package, "watch")
		}
	}
	for _, x := range tasksSharingURL(a, theirs) {
		if x.Package != "watch" {
			t.Errorf("the other link's row %q moved to %q, want it untouched in %q", x.Variant, x.Package, "watch")
		}
	}
}

// putYtdlpFamily builds a five-row family directly, the shape
// expandYtdlpVariants produces, without the async probe so tests can call
// applyProbeFormats by hand. subs gives each kind its sub-value.
func putYtdlpFamily(t *testing.T, a *App, url string, subs map[ytdlp.Variant]string) map[ytdlp.Variant]*core.Task {
	t.Helper()
	family := map[ytdlp.Variant]*core.Task{}
	for _, v := range ytdlp.Variants() {
		family[v] = putTask(t, a, core.Task{
			URL: url, Name: "Some Title", Package: "some-package", Status: core.StatusCollected, Enabled: true,
			Variant: variantEncode(v, subs[v]),
		})
	}
	return family
}

// testProbeFormats is a realistic mixed format list, as in backend_test.go: two
// video-only tracks (144p, 1080p), one audio-only track and one combined
// progressive track.
var testProbeFormats = []ytdlp.FormatEntry{
	{FormatID: "160", Ext: "mp4", Vcodec: "avc1.4d400b", Acodec: "none", Height: 144, Filesize: 195278},
	{FormatID: "137", Ext: "mp4", Vcodec: "avc1.640028", Acodec: "none", Height: 1080, FilesizeApprox: 52428800},
	{FormatID: "140", Ext: "m4a", Vcodec: "none", Acodec: "mp4a.40.2", Filesize: 3145728, Abr: 129},
	{FormatID: "18", Ext: "mp4", Vcodec: "avc1.42001E", Acodec: "mp4a.40.2", Height: 360, Filesize: 8388608},
}

// A probe that answered proves the source is there, and all five rows share
// that source.
func TestApplyProbeFormatsMarksTheWholeFamilyOnline(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=online0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	for kind, task := range family {
		if live := snapshot(t, a, task.ID); live.Online != core.AvailOnline {
			t.Errorf("%q row Online = %q, want %q", kind, live.Online, core.AvailOnline)
		}
	}
}

// yt-dlp always writes .description, whatever the source.
func TestApplyProbeFormatsSetsDescriptionExt(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=ext0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantDescription].ID)
	if live.Ext != "description" {
		t.Errorf("description row Ext = %q, want %q", live.Ext, "description")
	}
}

// With a fixed --audio-format the extension is certain but the transcoded size
// is not, so Size stays unknown.
func TestApplyProbeFormatsSetsFixedAudioFormatExtNotSize(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=ext0002"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{ytdlp.VariantAudio: "mp3"})

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantAudio].ID)
	if live.Ext != "mp3" {
		t.Errorf("fixed-format audio row Ext = %q, want %q", live.Ext, "mp3")
	}
	if live.Size != 0 {
		t.Errorf("fixed-format audio row Size = %d, want 0 (transcoded size is not derivable from the source track)", live.Size)
	}
}

// "best" audio is a straight extract, so the matched track's extension and size
// are what lands on disk.
func TestApplyProbeFormatsSetsBestAudioExtAndSize(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=size0001"
	family := putYtdlpFamily(t, a, url, nil) // the audio sub-value "" means best

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantAudio].ID)
	if live.Ext != "m4a" {
		t.Errorf("best-audio row Ext = %q, want the matched track's own %q", live.Ext, "m4a")
	}
	if live.Size != 3145728 {
		t.Errorf("best-audio row Size = %d, want the audio-only entry's own filesize %d", live.Size, 3145728)
	}
}

// The audio row offers the formats the source carries, "best" first, and the
// tracks in them for the bitrate beside the format. Transcode targets such as
// flac do not appear.
func TestApplyProbeFormatsSetsTheAudioFormatsAndTracks(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=formats0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantAudio].ID)
	if want := []string{"best", "aac"}; !stringSlicesEqual(live.AvailableAudioFormats, want) {
		t.Errorf("AvailableAudioFormats = %v, want %v", live.AvailableAudioFormats, want)
	}
	if want := []string{"aac 129k"}; !stringSlicesEqual(live.AvailableAudioTracks, want) {
		t.Errorf("AvailableAudioTracks = %v, want %v", live.AvailableAudioTracks, want)
	}
}

// The audio track reports abr=129, so the bitrate menu keeps Auto, 64, 96 and
// 128 and drops 160 and above.
func TestApplyProbeFormatsSetsAvailableAudioBitrates(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=bitrates0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantAudio].ID)
	want := []string{"", "64", "96", "128"}
	got := live.AvailableAudioBitrates
	if len(got) != len(want) {
		t.Fatalf("AvailableAudioBitrates = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("AvailableAudioBitrates = %v, want %v", got, want)
			break
		}
	}
}

// A video-only and an audio-only track will be merged, and buildArgs forces
// --merge-output-format mkv for that.
func TestApplyProbeFormatsSetsVideoExtOnlyWhenAMergeWouldHappen(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=merge0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantVideo].ID)
	if live.Ext != "mkv" {
		t.Errorf("video row Ext = %q, want %q; the source has both a video-only and an audio-only track to merge", live.Ext, "mkv")
	}
}

// Without a video-only and audio-only pair, as with some very old uploads, the
// pre-muxed fallback is used and --merge-output-format has no effect.
func TestApplyProbeFormatsLeavesVideoExtUnsetWithNoMergeToPromise(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=nomerge0001"
	family := putYtdlpFamily(t, a, url, nil)
	noAdaptiveTracks := []ytdlp.FormatEntry{
		{FormatID: "18", Ext: "mp4", Vcodec: "avc1.42001E", Acodec: "mp4a.40.2", Height: 360, Filesize: 8388608},
	}

	a.applyProbeFormats(url, noAdaptiveTracks)

	live := snapshot(t, a, family[ytdlp.VariantVideo].ID)
	if live.Ext != "" {
		t.Errorf("video row Ext = %q, want it left unset; no video-only/audio-only pair exists to merge", live.Ext)
	}
}

// Both are forced conversions (--convert-thumbnails jpg, --sub-format srt).
func TestApplyProbeFormatsSetsThumbnailAndSubtitleExt(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=fixedext0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	if live := snapshot(t, a, family[ytdlp.VariantThumbnail].ID); live.Ext != "jpg" {
		t.Errorf("thumbnail row Ext = %q, want %q", live.Ext, "jpg")
	}
	if live := snapshot(t, a, family[ytdlp.VariantSubtitle].ID); live.Ext != "srt" {
		t.Errorf("subtitle row Ext = %q, want %q", live.Ext, "srt")
	}
}

// The caps offered are those that download a track of their own: 1080p and
// 144p, since under any cap between them yt-dlp merges the 144p video-only
// track rather than taking the 360p one that carries its sound.
func TestApplyProbeFormatsConstrainsVideoAvailableQualities(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=avail0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantVideo].ID)
	if want := []string{"best", "1080p", "144p"}; !slices.Equal(live.AvailableQualities, want) {
		t.Errorf("AvailableQualities = %v, want %v", live.AvailableQualities, want)
	}
}

// yt-dlp names a portrait track by its smaller side, so an upright 1080x1920
// source offers qualities up to 1080p, and a row that keyed its track by the
// height moves to the key the track has.
func TestAPortraitSourceOffersQualitiesUpToItsWidth(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=portrait01"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{ytdlp.VariantVideo: "1920p mp4 avc1"})

	a.applyProbeFormats(url, []ytdlp.FormatEntry{
		{FormatID: "137", Ext: "mp4", Vcodec: "avc1.640028", Acodec: "none", Width: 1080, Height: 1920, Filesize: 50000},
		{FormatID: "136", Ext: "mp4", Vcodec: "avc1.4d401f", Acodec: "none", Width: 720, Height: 1280, Filesize: 20000},
		{FormatID: "140", Ext: "m4a", Vcodec: "none", Acodec: "mp4a.40.2", Abr: 129, Filesize: 3000},
	})

	live := snapshot(t, a, family[ytdlp.VariantVideo].ID)
	if want := []string{"best", "1080p", "720p"}; !slices.Equal(live.AvailableQualities, want) {
		t.Errorf("AvailableQualities = %v, want %v", live.AvailableQualities, want)
	}
	if want := []string{"1080p mp4 avc1", "720p mp4 avc1"}; !slices.Equal(live.AvailableVideoTracks, want) {
		t.Errorf("AvailableVideoTracks = %v, want %v", live.AvailableVideoTracks, want)
	}
	if want := "video:1080p mp4 avc1"; live.Variant != want {
		t.Errorf("Variant = %q, want %q", live.Variant, want)
	}
	if live.Size != 50000+3000 {
		t.Errorf("Size = %d, want the 1080x1920 track and its audio", live.Size)
	}
}

// The size estimate follows the row's picked quality, not the tallest track.
// yt-dlp's bestvideo takes video-only tracks alone, so under a 360p cap it
// merges the 144p one with the audio rather than taking the pre-muxed 360p.
func TestApplyProbeFormatsSetsVideoSizeAtItsOwnQualityCap(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=size0002"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{ytdlp.VariantVideo: "360p"})

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantVideo].ID)
	if want := int64(195278 + 3145728); live.Size != want {
		t.Errorf("360p-capped video row Size = %d, want %d for the 144p track and the audio, not the 1080p track's", live.Size, want)
	}
}

// A finished row's size and extension are what its download wrote. A later
// probe of the same link, from a sibling still in the collector, must leave
// them alone while it still marks the source online.
func TestAProbeLeavesAFinishedRowAsItsDownloadLeftIt(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=finished001"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{ytdlp.VariantAudio: "mp3"})
	finished := []string{family[ytdlp.VariantAudio].ID, family[ytdlp.VariantVideo].ID}
	for _, id := range finished {
		editTask(a, id, func(x *core.Task) {
			x.Status, x.Size, x.Loaded, x.Ext = core.StatusDone, 4096, 4096, "webm"
		})
	}

	a.applyProbeFormats(url, testProbeFormats)

	for _, id := range finished {
		got := snapshot(t, a, id)
		if got.Size != 4096 || got.Ext != "webm" {
			t.Errorf("finished %q row has Size %d and Ext %q, want the 4096 bytes of webm it downloaded", got.Variant, got.Size, got.Ext)
		}
		if got.Online != core.AvailOnline {
			t.Errorf("finished %q row Online = %q, want %q", got.Variant, got.Online, core.AvailOnline)
		}
	}
}

// countingYtdlpBackend answers ProbeTitle with a fixed format list and records
// every URL it was asked about. fakeYtdlpBackend panics on a second call. The
// slice sits behind a pointer so the value receivers share one record.
type countingYtdlpBackend struct {
	formats []ytdlp.FormatEntry
	mu      *sync.Mutex
	asked   *[]string
}

func (countingYtdlpBackend) Download(string, string, map[string]string, int) {}
func (countingYtdlpBackend) Pause(string)                                    {}
func (countingYtdlpBackend) Resume(string)                                   {}
func (countingYtdlpBackend) Remove(string, bool)                             {}

func (c countingYtdlpBackend) ProbeTitle(_ context.Context, url string, _ map[string]string) (ytdlp.ProbeResult, error) {
	c.mu.Lock()
	*c.asked = append(*c.asked, url)
	c.mu.Unlock()
	return ytdlp.ProbeResult{Title: "Some Title", Formats: c.formats}, nil
}

// Rows staged without probe data have empty menus, which the picker reads as
// the full static menu, flac included. The backfill fetches what they lack.
func TestBackfillNarrowsTheMenusOfRowsStagedBeforeTheProbeExisted(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=backfill01"
	family := putYtdlpFamily(t, a, url, nil)

	// Asserted so the test cannot pass against rows that already had menus.
	if before := snapshot(t, a, family[ytdlp.VariantAudio].ID); len(before.AvailableAudioFormats) != 0 {
		t.Fatalf("the audio row starts with %v, want nothing; this test is about rows that have no menu yet", before.AvailableAudioFormats)
	}

	var asked []string
	wireYtdlp(a, countingYtdlpBackend{formats: testProbeFormats, mu: &sync.Mutex{}, asked: &asked})
	a.backfillYtdlpProbes()

	audio := snapshot(t, a, family[ytdlp.VariantAudio].ID)
	if len(audio.AvailableAudioFormats) == 0 {
		t.Fatal("the audio row still has no format menu after the backfill")
	}
	for _, f := range audio.AvailableAudioFormats {
		if f == "flac" {
			t.Errorf("AvailableAudioFormats = %v, want flac excluded; the fixture's only audio track is mp4a", audio.AvailableAudioFormats)
		}
	}
	if len(audio.AvailableAudioBitrates) == 0 {
		t.Error("the audio row has no bitrate menu after the backfill")
	}
	if video := snapshot(t, a, family[ytdlp.VariantVideo].ID); len(video.AvailableQualities) == 0 {
		t.Error("the video row has no quality menu after the backfill")
	}

	// One probe for five rows, since applyProbeFormats updates every row
	// sharing the URL.
	if len(asked) != 1 || asked[0] != url {
		t.Errorf("the backfill asked about %v, want exactly one probe for %q", asked, url)
	}
}

// The backfill runs at every boot, so already-probed rows must cost nothing.
func TestBackfillLeavesRowsThatAlreadyHaveAMenuAlone(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=backfill02"
	putYtdlpFamily(t, a, url, nil)
	a.applyProbeFormats(url, testProbeFormats)

	var asked []string
	wireYtdlp(a, countingYtdlpBackend{formats: testProbeFormats, mu: &sync.Mutex{}, asked: &asked})
	a.backfillYtdlpProbes()

	if len(asked) != 0 {
		t.Errorf("the backfill probed %v, want nothing; those rows already carry their menus", asked)
	}
}

// A stored row can hold one menu of tracks and formats mixed, which the format
// picker would list as formats. The backfill probes it again and splits it.
func TestBackfillSplitsAMenuOfTracksAndFormatsMixed(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=backfill03"
	family := putYtdlpFamily(t, a, url, nil)
	a.mu.Lock()
	a.tasks[family[ytdlp.VariantVideo].ID].AvailableQualities = []string{"best", "1080p", "144p"}
	a.tasks[family[ytdlp.VariantVideo].ID].AvailableVideoFormats = []string{"1080p mp4 avc1", "144p mp4 avc1"}
	a.tasks[family[ytdlp.VariantAudio].ID].AvailableAudioFormats = []string{"best", "m4a 129k", "aac", "m4a"}
	a.mu.Unlock()

	var asked []string
	wireYtdlp(a, countingYtdlpBackend{formats: testProbeFormats, mu: &sync.Mutex{}, asked: &asked})
	a.backfillYtdlpProbes()

	if len(asked) != 1 {
		t.Fatalf("the backfill asked about %v, want one probe for %q", asked, url)
	}
	video := snapshot(t, a, family[ytdlp.VariantVideo].ID)
	if want := []string{"best", "mp4 avc1"}; !slices.Equal(video.AvailableVideoFormats, want) {
		t.Errorf("AvailableVideoFormats = %v, want %v", video.AvailableVideoFormats, want)
	}
	if len(video.AvailableVideoTracks) == 0 {
		t.Error("the video row has no tracks after the backfill")
	}
	audio := snapshot(t, a, family[ytdlp.VariantAudio].ID)
	if want := []string{"best", "aac"}; !slices.Equal(audio.AvailableAudioFormats, want) {
		t.Errorf("AvailableAudioFormats = %v, want %v", audio.AvailableAudioFormats, want)
	}
	if want := []string{"aac 129k"}; !slices.Equal(audio.AvailableAudioTracks, want) {
		t.Errorf("AvailableAudioTracks = %v, want %v", audio.AvailableAudioTracks, want)
	}
}

// Without a kept format list, as after a restart, a new pick would go on
// showing the old pick's size. It shows none until a fresh probe measures it.
func TestAPickWithoutAKeptProbeIsMeasuredByAFreshOne(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=reprobe001"
	family := putYtdlpFamily(t, a, url, nil)
	video := family[ytdlp.VariantVideo].ID
	a.mu.Lock()
	a.tasks[video].Size = 999
	a.tasks[video].Ext = "webm"
	a.mu.Unlock()

	var asked []string
	var mu sync.Mutex
	wireYtdlp(a, countingYtdlpBackend{formats: testProbeFormats, mu: &mu, asked: &asked})
	pick := "144p mp4 avc1"
	if err := a.SetTaskOptions([]string{video}, TaskOptions{VariantQuality: &pick}); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the fresh probe's size on the row", func() bool {
		got := snapshot(t, a, video)
		return got.Size == 195278+3145728
	})
	if got := snapshot(t, a, video); got.Ext != "mp4" {
		t.Errorf("Ext = %q, want mp4, the 144p track's own container", got.Ext)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 {
		t.Errorf("probed %v, want one probe for %q", asked, url)
	}
}

// heldYtdlpBackend counts its probes and holds each until release closes.
type heldYtdlpBackend struct {
	mu      sync.Mutex
	probes  int
	release chan struct{}
}

func (*heldYtdlpBackend) Download(string, string, map[string]string, int) {}
func (*heldYtdlpBackend) Pause(string)                                    {}
func (*heldYtdlpBackend) Resume(string)                                   {}
func (*heldYtdlpBackend) Remove(string, bool)                             {}

func (b *heldYtdlpBackend) ProbeTitle(ctx context.Context, _ string, _ map[string]string) (ytdlp.ProbeResult, error) {
	b.mu.Lock()
	b.probes++
	b.mu.Unlock()
	select {
	case <-b.release:
		return ytdlp.ProbeResult{Formats: testProbeFormats}, nil
	case <-ctx.Done():
		return ytdlp.ProbeResult{}, ctx.Err()
	}
}

func (b *heldYtdlpBackend) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.probes
}

// The boot's backfill leaves a link alone while a probe of it is under way, so
// a pick measured during boot costs one yt-dlp process, not two.
func TestTheBackfillLeavesALinkAloneWhileItIsProbed(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=reprobe002"
	putYtdlpFamily(t, a, url, nil)
	b := &heldYtdlpBackend{release: make(chan struct{})}
	wireYtdlp(a, b)
	defer close(b.release)

	go a.reprobeYtdlp(url)
	waitFor(t, "the first probe to start", func() bool { return b.count() == 1 })

	done := make(chan struct{})
	go func() {
		a.backfillYtdlpProbes()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the backfill waited on a second probe of the same link")
	}
	if n := b.count(); n != 1 {
		t.Errorf("%d probes, want 1", n)
	}
}

// Thumbnail, subtitle, description and a fixed-format audio row know their
// extension without a probe, so an unreachable source still shows them.
func TestTheFourFixedExtensionsNeedNoProbe(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=fixedext01"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{ytdlp.VariantAudio: "opus"})

	// No backend wired: a box without yt-dlp.
	a.backfillYtdlpProbes()

	for v, want := range map[ytdlp.Variant]string{
		ytdlp.VariantThumbnail:   "jpg",
		ytdlp.VariantSubtitle:    "srt",
		ytdlp.VariantDescription: "description",
		ytdlp.VariantAudio:       "opus",
	} {
		if got := snapshot(t, a, family[v].ID).Ext; got != want {
			t.Errorf("%s row Ext = %q, want %q", v, got, want)
		}
	}
	// The video row cannot know: mkv depends on whether the source needs a
	// merge.
	if got := snapshot(t, a, family[ytdlp.VariantVideo].ID).Ext; got != "" {
		t.Errorf("video row Ext = %q, want it left blank until a probe answers", got)
	}
}

// A "best" audio row the probe resolved to m4a keeps it.
func TestAResolvedExtensionSurvivesTheFixedTable(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=fixedext02"
	family := putYtdlpFamily(t, a, url, nil)
	a.applyProbeFormats(url, testProbeFormats)

	before := snapshot(t, a, family[ytdlp.VariantAudio].ID).Ext
	if before != "m4a" {
		t.Fatalf("the probe left Ext = %q, want m4a; the fixture's only audio track is mp4a", before)
	}
	a.applyFixedVariantExts()
	if after := snapshot(t, a, family[ytdlp.VariantAudio].ID).Ext; after != before {
		t.Errorf("Ext went from %q to %q, want the probed answer kept", before, after)
	}
}

// The video row offers the formats its tracks come in and every distinct
// track beside the height caps, so a container or codec can be picked, not
// only a height.
func TestApplyProbeFormatsListsTheVideoFormatsAndTracks(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=tracks0001"
	family := putYtdlpFamily(t, a, url, nil)

	a.applyProbeFormats(url, testProbeFormats)

	live := snapshot(t, a, family[ytdlp.VariantVideo].ID)
	if want := []string{"best", "mp4 avc1"}; !stringSlicesEqual(live.AvailableVideoFormats, want) {
		t.Errorf("AvailableVideoFormats = %v, want %v", live.AvailableVideoFormats, want)
	}
	if want := []string{"1080p mp4 avc1", "360p mp4 avc1", "144p mp4 avc1"}; !stringSlicesEqual(live.AvailableVideoTracks, want) {
		t.Errorf("AvailableVideoTracks = %v, want %v", live.AvailableVideoTracks, want)
	}
}

// A pick made after the probe is a different file, so the row's extension and
// size follow it without asking the host again, and going back to the cap
// puts back the merge's mkv.
func TestPickingAVideoTrackGivesTheRowThatTracksFile(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=tracks0002"
	family := putYtdlpFamily(t, a, url, nil)
	a.applyProbeFormats(url, testProbeFormats)
	video := family[ytdlp.VariantVideo].ID

	pick := func(q string) core.Task {
		t.Helper()
		if err := a.SetTaskOptions([]string{video}, TaskOptions{VariantQuality: &q}); err != nil {
			t.Fatalf("SetTaskOptions(%q): %v", q, err)
		}
		return snapshot(t, a, video)
	}

	// Only pre-muxed at 360p: nothing to merge, the track's own container.
	if got := pick("360p mp4 avc1"); got.Ext != "mp4" || got.Size != 8388608 {
		t.Errorf("360p mp4 avc1: Ext %q Size %d, want mp4 and the pre-muxed track's 8388608", got.Ext, got.Size)
	}
	// Video-only at 1080p, merged with the m4a track into its own mp4.
	if got := pick("1080p mp4 avc1"); got.Ext != "mp4" || got.Size != 52428800+3145728 {
		t.Errorf("1080p mp4 avc1: Ext %q Size %d, want mp4 and the 1080p track and the audio together", got.Ext, got.Size)
	}
	if got := pick("best"); got.Ext != "mkv" {
		t.Errorf("best: Ext %q, want mkv for the merge", got.Ext)
	}
}

// A video sent again for another track of a height the link already has
// writes its codec beside the height, so the two files do not share a name,
// and a best pick keeps the plain name.
func TestASecondTrackOfOneHeightNamesItsCodec(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=nametag0001"
	first := putTask(t, a, core.Task{URL: url, Name: "Clip", Status: core.StatusDone, Enabled: true, Variant: "video:720p mp4 avc1"})
	if tag := a.ytdlpOptionsForTask(first.ID).NameTag; tag != "" {
		t.Errorf("a track alone is tagged %q, want the plain name", tag)
	}
	second := putTask(t, a, core.Task{URL: url, Name: "Clip", Status: core.StatusCollected, Enabled: true, Variant: "video:720p mp4 av1"})
	if tag := a.ytdlpOptionsForTask(second.ID).NameTag; tag != "av1" {
		t.Errorf("a second 720p track is tagged %q, want av1", tag)
	}
	best := putTask(t, a, core.Task{URL: url, Name: "Clip", Status: core.StatusCollected, Enabled: true, Variant: "video:best"})
	if tag := a.ytdlpOptionsForTask(best.ID).NameTag; tag != "" {
		t.Errorf("a best pick is tagged %q, want the plain name", tag)
	}
	const other = "https://youtube.com/watch?v=nametag0002"
	putTask(t, a, core.Task{URL: other, Name: "Clip", Status: core.StatusCollected, VariantOff: true, Variant: "video:720p mp4 avc1"})
	lone := putTask(t, a, core.Task{URL: other, Name: "Clip", Status: core.StatusCollected, Enabled: true, Variant: "video:720p mp4 vp9"})
	if tag := a.ytdlpOptionsForTask(lone.ID).NameTag; tag != "" {
		t.Errorf("a track beside a row set aside, or another video's, is tagged %q, want the plain name", tag)
	}
}

func TestPickingAnAudioTrackGivesTheRowThatTracksFile(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=tracks0003"
	family := putYtdlpFamily(t, a, url, nil)
	a.applyProbeFormats(url, testProbeFormats)
	audio := family[ytdlp.VariantAudio].ID

	q := "aac 129k"
	if err := a.SetTaskOptions([]string{audio}, TaskOptions{VariantQuality: &q}); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, a, audio); got.Ext != "m4a" || got.Size != 3145728 {
		t.Errorf("aac 129k: Ext %q Size %d, want m4a and the track's 3145728", got.Ext, got.Size)
	}
	q = "mp3"
	if err := a.SetTaskOptions([]string{audio}, TaskOptions{VariantQuality: &q}); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, a, audio); got.Ext != "mp3" || got.Size != 0 {
		t.Errorf("mp3: Ext %q Size %d, want mp3 and an unknown size for a conversion", got.Ext, got.Size)
	}
}

// What the row stores is what yt-dlp is asked for: a track as a track, a
// height as a cap.
func TestAPickReachesYtdlpAsTheKindOfPickItIs(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=tracks0004"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{
		ytdlp.VariantVideo: "1080p60 webm vp9",
		ytdlp.VariantAudio: "opus 160k",
	})
	capped := putTask(t, a, core.Task{URL: url + "x", Status: core.StatusCollected, Enabled: true, Variant: "video:720p"})

	if o := a.ytdlpOptionsForTask(family[ytdlp.VariantVideo].ID); o.VideoPick != "1080p60 webm vp9" {
		t.Errorf("video row VideoPick = %q, want the picked track", o.VideoPick)
	}
	if o := a.ytdlpOptionsForTask(family[ytdlp.VariantAudio].ID); o.AudioTrack != "opus 160k" || o.AudioFormat == "opus 160k" {
		t.Errorf("audio row AudioTrack = %q AudioFormat = %q, want the track as a track", o.AudioTrack, o.AudioFormat)
	}
	if o := a.ytdlpOptionsForTask(capped.ID); o.Quality != ytdlp.Quality720p || o.VideoPick != "" {
		t.Errorf("capped row Quality = %q VideoPick = %q, want the 720p cap and no track", o.Quality, o.VideoPick)
	}
}

// rowByKind is the family row of one kind, copied under a.mu.
func rowByKind(t *testing.T, a *App, url string, kind ytdlp.Variant) core.Task {
	t.Helper()
	for _, x := range tasksSharingURL(a, url) {
		if k, _ := variantDecode(x.Variant); k == kind {
			return x
		}
	}
	t.Fatalf("no %q row for %s", kind, url)
	return core.Task{}
}

// A host preset's formats reach a new link's rows before anything is known
// about the link, and yt-dlp is asked for them as they are.
func TestAPresetsFormatsReachANewLinkBeforeItsProbeAnswers(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	wireYtdlp(a, blockingYtdlpBackend{title: "Some Video", release: release})
	if err := a.SetHosterPreset("youtube.com", ytdlp.HosterPreset{
		Variants:    ytdlp.Variants(),
		VideoFormat: "mp4 avc1", Quality: ytdlp.Quality720p,
		AudioFormat: "aac", AudioBitrate: "128",
	}); err != nil {
		t.Fatal(err)
	}

	const url = "https://youtube.com/watch?v=presetfmt01"
	a.AddLinks([]string{url}, "")
	waitFor(t, "expandYtdlpVariants to add the four sibling rows", func() bool {
		return len(tasksSharingURL(a, url)) == 5
	})

	video, audio := rowByKind(t, a, url, ytdlp.VariantVideo), rowByKind(t, a, url, ytdlp.VariantAudio)
	if video.Variant != "video:mp4 avc1 720p" {
		t.Errorf("video row Variant = %q, want the preset's container capped at its quality", video.Variant)
	}
	if audio.Variant != "audio:aac" || audio.AudioBitrate != "128" || audio.Ext != "m4a" {
		t.Errorf("audio row = %q at %q kbit/s, Ext %q; want the preset's aac at 128 and its m4a extension",
			audio.Variant, audio.AudioBitrate, audio.Ext)
	}
	if o := a.ytdlpOptionsForTask(video.ID); o.VideoPick != "mp4 avc1 720p" {
		t.Errorf("VideoPick = %q, want the preset's wish passed on as it is", o.VideoPick)
	}
}

// Once the probe answers, the preset's format and quality become the link's
// own nearest track, and its size is known.
func TestAProbeTurnsAPresetsFormatsIntoTheLinksTracks(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Some Video"
	fake.formats = testProbeFormats
	wireYtdlp(a, fake)
	if err := a.SetHosterPreset("youtube.com", ytdlp.HosterPreset{
		Variants:    ytdlp.Variants(),
		VideoFormat: "mp4 avc1", Quality: ytdlp.Quality720p,
		AudioFormat: "aac", AudioBitrate: "128",
	}); err != nil {
		t.Fatal(err)
	}

	const url = "https://youtube.com/watch?v=presetfmt02"
	a.AddLinks([]string{url}, "")
	// Both rows, since the boot's backfill can probe the link while its rows
	// are still being added and resolve the video row before the audio row
	// exists. The link's own probe follows and resolves the rest.
	waitFor(t, "the probe to resolve the video and audio rows' picks", func() bool {
		rows := tasksSharingURL(a, url)
		return len(rows) == 5 &&
			rowByKind(t, a, url, ytdlp.VariantVideo).Variant != "video:mp4 avc1 720p" &&
			rowByKind(t, a, url, ytdlp.VariantAudio).Variant != "audio:aac"
	})

	// Under 720p the mp4 avc1 tracks are 360p (pre-muxed) and 144p.
	if video := rowByKind(t, a, url, ytdlp.VariantVideo); video.Variant != "video:360p mp4 avc1" || video.Size != 8388608 {
		t.Errorf("video row = %q, Size %d; want the 360p track and its 8388608 bytes", video.Variant, video.Size)
	}
	if audio := rowByKind(t, a, url, ytdlp.VariantAudio); audio.Variant != "audio:aac 129k" || audio.AudioBitrate != "" || audio.Size != 3145728 {
		t.Errorf("audio row = %q at %q, Size %d; want the 129k track, no bitrate of its own, 3145728 bytes",
			audio.Variant, audio.AudioBitrate, audio.Size)
	}
}

// A link without the preset's format keeps the preset's quality on the video
// row, and its audio is converted to the preset's format.
func TestAPresetFormatTheLinkLacksFallsBackToTheQuality(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=presetfmt03"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{
		ytdlp.VariantVideo: "webm vp9 1080p",
		ytdlp.VariantAudio: "opus",
	})
	editTask(a, family[ytdlp.VariantAudio].ID, func(x *core.Task) { x.AudioBitrate = "160" })

	a.applyProbeFormats(url, testProbeFormats)

	if video := snapshot(t, a, family[ytdlp.VariantVideo].ID); video.Variant != "video:1080p" {
		t.Errorf("video row Variant = %q, want the 1080p cap the preset asked for", video.Variant)
	}
	audio := snapshot(t, a, family[ytdlp.VariantAudio].ID)
	if audio.Variant != "audio:opus" || audio.AudioBitrate != "160" || audio.Ext != "opus" || audio.Size != 0 {
		t.Errorf("audio row = %q at %q, Ext %q, Size %d; want a conversion to opus at 160 of unknown size",
			audio.Variant, audio.AudioBitrate, audio.Ext, audio.Size)
	}
}

// A row stored with AAC under its file's name, "m4a", at 128 kbit/s reads as
// the AAC track nearest 128 once probed. Choosing AAC again with no bitrate
// then keeps its best track rather than being pulled back to the old bitrate.
func TestAnM4aRowBecomesTheNearestAacTrack(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=oldm4a00001"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{ytdlp.VariantAudio: "m4a"})
	audio := family[ytdlp.VariantAudio].ID
	editTask(a, audio, func(x *core.Task) { x.AudioBitrate = "128" })

	a.applyProbeFormats(url, testProbeFormats)
	if got := snapshot(t, a, audio); got.Variant != "audio:aac 129k" || got.AudioBitrate != "" || got.Ext != "m4a" {
		t.Errorf("audio row = %q at %q, Ext %q; want aac 129k with no bitrate of its own, in m4a",
			got.Variant, got.AudioBitrate, got.Ext)
	}

	format, none := "aac", ""
	if err := a.SetTaskOptions([]string{audio}, TaskOptions{VariantQuality: &format, AudioBitrate: &none}); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, a, audio); got.Variant != "audio:aac" || got.Size != 3145728 {
		t.Errorf("audio row = %q, Size %d; want AAC's best track, 3145728 bytes", got.Variant, got.Size)
	}
}

// A picked track stored as "m4a 129k" takes the name the pickers list it by
// at the next probe, and stays the track it was.
func TestAnM4aTrackTakesItsAacName(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=oldm4a00002"
	family := putYtdlpFamily(t, a, url, map[ytdlp.Variant]string{ytdlp.VariantAudio: "m4a 129k"})
	audio := family[ytdlp.VariantAudio].ID

	a.applyProbeFormats(url, testProbeFormats)
	if got := snapshot(t, a, audio); got.Variant != "audio:aac 129k" || got.Ext != "m4a" || got.Size != 3145728 {
		t.Errorf("audio row = %q, Ext %q, Size %d; want aac 129k in m4a, 3145728 bytes", got.Variant, got.Ext, got.Size)
	}
	if o := a.ytdlpOptionsForTask(audio); o.AudioTrack != "aac 129k" {
		t.Errorf("the row asks yt-dlp for track %q, want aac 129k", o.AudioTrack)
	}
}

// youtubeProbe is how a YouTube probe answers: each height is listed first as
// an HLS copy whose size is only the estimate ProbeTitle made from its bitrate,
// then as direct downloads with an exact size. format_id marked the av1 and
// opus pair yt-dlp picks by default.
var youtubeProbe = []ytdlp.FormatEntry{
	{FormatID: "140", Ext: "m4a", Vcodec: "none", Acodec: "mp4a.40.2", Abr: 129.502, Filesize: 3449447, Protocol: "https"},
	{FormatID: "251", Ext: "webm", Vcodec: "none", Acodec: "opus", Abr: 128.93, Filesize: 3433755, Protocol: "https", Default: true},
	{FormatID: "270", Ext: "mp4", Vcodec: "avc1.640028", Acodec: "none", Height: 1080, FPS: 25, FilesizeApprox: 124814970, Protocol: "m3u8_native"},
	{FormatID: "137", Ext: "mp4", Vcodec: "avc1.640028", Acodec: "none", Height: 1080, FPS: 25, Filesize: 80911999, Protocol: "https"},
	{FormatID: "625", Ext: "mp4", Vcodec: "vp09.00.50.08", Acodec: "none", Height: 2160, FPS: 25, FilesizeApprox: 509008150, Protocol: "m3u8_native"},
	{FormatID: "313", Ext: "webm", Vcodec: "vp9", Acodec: "none", Height: 2160, FPS: 25, Filesize: 358608461, Protocol: "https"},
	{FormatID: "401", Ext: "mp4", Vcodec: "av01.0.12M.08", Acodec: "none", Height: 2160, FPS: 25, Filesize: 240334643, Protocol: "https", Default: true},
}

// The size is the pair yt-dlp downloads, the direct copy of a track over the
// HLS one listed first, and it follows every change of format and quality.
func TestAYoutubeLinkShowsTheSizeOfWhatItDownloads(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const url = "https://youtube.com/watch?v=dQw4w9WgXcQ"
	family := putYtdlpFamily(t, a, url, nil)
	video, audio := family[ytdlp.VariantVideo].ID, family[ytdlp.VariantAudio].ID

	a.applyProbeFormats(url, youtubeProbe)

	if got := snapshot(t, a, video); got.Ext != "mkv" || got.Size != 240334643+3433755 {
		t.Errorf("best video: Ext %q Size %d, want mkv and the av1 and opus pair together", got.Ext, got.Size)
	}
	if got := snapshot(t, a, audio); got.Ext != "opus" || got.Size != 3433755 {
		t.Errorf("best audio: Ext %q Size %d, want the opus track yt-dlp picks", got.Ext, got.Size)
	}

	pick := func(id, v string) core.Task {
		t.Helper()
		if err := a.SetTaskOptions([]string{id}, TaskOptions{VariantQuality: &v}); err != nil {
			t.Fatalf("SetTaskOptions(%q): %v", v, err)
		}
		return snapshot(t, a, id)
	}
	// The direct download of 1080p mp4 avc1, not its larger HLS estimate,
	// with the m4a track that keeps the merge in mp4.
	if got := pick(video, "1080p mp4 avc1"); got.Ext != "mp4" || got.Size != 80911999+3449447 {
		t.Errorf("1080p mp4 avc1: Ext %q Size %d, want mp4 and %d", got.Ext, got.Size, 80911999+3449447)
	}
	// yt-dlp merges vp9 into mkv, whatever container the host served it in.
	if got := pick(video, "2160p mp4 vp9"); got.Ext != "mkv" || got.Size != 509008150+3449447 {
		t.Errorf("2160p mp4 vp9, only on HLS: Ext %q Size %d, want mkv, its estimate and the audio, %d", got.Ext, got.Size, 509008150+3449447)
	}
	if got := pick(audio, "aac"); got.Ext != "m4a" || got.Size != 3449447 {
		t.Errorf("aac: Ext %q Size %d, want the AAC track's 3449447 in m4a", got.Ext, got.Size)
	}
}

func setStatus(a *App, id string, s core.Status) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tasks[id].Status = s
}
