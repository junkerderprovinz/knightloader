package app

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// mirrorClient is a hoster client of KnightLoader's own for one.example and
// two.example. Its link check answers from a table, and its backend reports
// every start.
type mirrorClient struct {
	stubBackend
	answers map[string]resolver.LinkInfo
}

const mirrorClientID = "mirrortest"

func (*mirrorClient) Info() resolver.Info { return resolver.Info{ID: mirrorClientID, Prio: 42} }

func (*mirrorClient) Match(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Hostname() == "one.example" || u.Hostname() == "two.example")
}

func (*mirrorClient) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	return resolver.Result{DirectURL: req.URL, Name: req.URL}, nil
}

func (*mirrorClient) Domains() []string { return []string{"one.example", "two.example"} }

func (c *mirrorClient) Inspect(_ context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	for i, u := range urls {
		out[i] = c.answers[u]
	}
	return out
}

// useMirrorBackend hands the mirror client's downloads to be.
func useMirrorBackend(a *App, be backend) {
	a.bmu.Lock()
	a.debrid[mirrorClientID] = be
	a.bmu.Unlock()
}

// lateMirrorApp is an instance at the default mirror policy, which needs a
// size before it calls two links one file, with the hosters' link check
// answered from a table and every start reported on the stub.
func lateMirrorApp(t *testing.T, mutate func(*settings.Settings)) (*App, *mirrorClient) {
	t.Helper()
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	stub := &mirrorClient{stubBackend: stubBackend{got: make(chan string, 16)}, answers: map[string]resolver.LinkInfo{}}
	useMirrorBackend(a, stub)
	a.Registry.Register(stub)
	s := settings.Settings{MaxConcurrent: 4, MaxPerHost: 4, MaxRetries: 3, DownloadDir: t.TempDir()}
	if mutate != nil {
		mutate(&s)
	}
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	return a, stub
}

// pasteUnsized stages a hoster link as a paste leaves it before the link
// check: the address for a name and no size. It goes through put, the check a
// paste is bound by, which has nothing to compare yet.
func pasteUnsized(t *testing.T, a *App, id, url string) {
	t.Helper()
	m, ok := a.put(&core.Task{ID: id, URL: url, Name: url, Package: "Example", Status: core.StatusCollected,
		Enabled: true, Resolver: mirrorClientID, Mode: core.ModeFree, CreatedAt: a.stamps.next()})
	if !ok {
		t.Fatalf("%s was folded at staging as a %s of %s, before anything was known about it", url, m.Verdict, m.Of.ID)
	}
}

const (
	hosterOne = "https://one.example/file/aaa"
	hosterTwo = "https://two.example/file/bbb"
)

var part04 = resolver.LinkInfo{Availability: core.AvailOnline, Name: "example.part04.rar", Size: 1 << 30}

// The size arrives from the link check, after both links were staged. Whichever
// of the two is sized first, the earlier paste stays the download, and the
// other waits as its copy whether copies are kept or not.
func TestTwoHostersOfOneFileDownloadItOnce(t *testing.T) {
	for _, keep := range []bool{false, true} {
		for _, order := range [][]string{{"a", "b"}, {"b", "a"}} {
			t.Run(fmt.Sprintf("keep=%v sized %v", keep, order), func(t *testing.T) {
				a, stub := lateMirrorApp(t, func(s *settings.Settings) { s.KeepMirrors = keep })
				pasteUnsized(t, a, "a", hosterOne)
				pasteUnsized(t, a, "b", hosterTwo)
				stub.answers[hosterOne], stub.answers[hosterTwo] = part04, part04
				for _, id := range order {
					a.inspectHosterLinks([]string{id})
				}

				if first := liveTask(a, "a"); !first.Enabled || first.MirrorOf != "" {
					t.Errorf("the first paste is enabled=%v mirrorOf=%q, want it left as the download", first.Enabled, first.MirrorOf)
				}
				if second := liveTask(a, "b"); second.Enabled || second.MirrorOf != "a" {
					t.Errorf("the second hoster's row is enabled=%v mirrorOf=%q, want it parked as a copy of a", second.Enabled, second.MirrorOf)
				}
				a.StartTasks(nil)
				if got := collect(t, stub.got, 1); !got["a"] {
					t.Fatalf("started %v, want the first paste", got)
				}
				expectNone(t, stub.got)
			})
		}
	}
}

// A copy that is sized only once the other one runs or has finished is never
// started: the file is there, or on its way, under its own name.
func TestACopySizedAfterTheOtherStartedIsNotDownloaded(t *testing.T) {
	for _, status := range []core.Status{core.StatusRunning, core.StatusDone} {
		t.Run(string(status), func(t *testing.T) {
			a, stub := lateMirrorApp(t, nil)
			pasteUnsized(t, a, "a", hosterOne)
			pasteUnsized(t, a, "b", hosterTwo)
			a.mu.Lock()
			first := a.tasks["a"]
			first.Name, first.Size, first.Status = part04.Name, part04.Size, status
			a.started["a"] = true
			if status == core.StatusDone {
				first.Loaded = part04.Size
				// As onUpdate settles it: a finished link leaves the mirror set.
				a.forgetLinkLocked(first)
			} else {
				a.active["a"] = true
			}
			a.mu.Unlock()

			stub.answers[hosterTwo] = part04
			a.inspectHosterLinks([]string{"b"})

			if second := liveTask(a, "b"); second.Enabled || second.MirrorOf != "a" {
				t.Errorf("the late copy is enabled=%v mirrorOf=%q, want it parked as a copy of a", second.Enabled, second.MirrorOf)
			}
			a.StartTasks(nil)
			expectNone(t, stub.got)
		})
	}
}

// The mirror set lets go of a finished download so the same file can be added
// again on purpose. A copy in another package is such a second download, not a
// spare.
func TestAFinishedFileInAnotherPackageLeavesANewCopyAlone(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	a.mu.Lock()
	first := a.tasks["a"]
	first.Name, first.Size, first.Loaded, first.Status = part04.Name, part04.Size, part04.Size, core.StatusDone
	a.started["a"] = true
	a.forgetLinkLocked(first)
	a.tasks["b"].Package = "Again"
	a.mu.Unlock()

	stub.answers[hosterTwo] = part04
	a.inspectHosterLinks([]string{"b"})

	if second := liveTask(a, "b"); !second.Enabled || second.MirrorOf != "" {
		t.Errorf("the new copy is enabled=%v mirrorOf=%q, want it left to download", second.Enabled, second.MirrorOf)
	}
}

// The other way round: the link check could size only the second hoster's
// link, and the first one's size comes from the backend once it runs.
func TestACopyIsParkedOnceTheRunningDownloadReportsItsSize(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	stub.answers[hosterTwo] = part04
	a.inspectHosterLinks([]string{"a", "b"})
	a.mu.Lock()
	a.tasks["a"].Status = core.StatusRunning
	a.active["a"], a.started["a"] = true, true
	a.mu.Unlock()

	a.onUpdate("a", core.Update{Status: core.StatusRunning, Name: part04.Name, Size: part04.Size})

	if second := liveTask(a, "b"); second.Enabled || second.MirrorOf != "a" {
		t.Errorf("the waiting copy is enabled=%v mirrorOf=%q, want it parked as a copy of the running download", second.Enabled, second.MirrorOf)
	}
}

// pageSizedCopy finishes a with the exact byte count of example.part04.rar and
// sizes b as an XFS hoster page shows it, in folder dir ("" for a's folder),
// and returns the parked state of b.
func pageSizedCopy(t *testing.T, figure, dir string) core.Task {
	t.Helper()
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	a.mu.Lock()
	first := a.tasks["a"]
	// 1.953125 GiB, which the page shows as "1.95 GB".
	first.Name, first.Size, first.Loaded, first.Status = part04.Name, 2097152000, 2097152000, core.StatusDone
	a.started["a"] = true
	a.forgetLinkLocked(first)
	a.tasks["b"].Dir = dir
	a.mu.Unlock()

	stub.answers[hosterTwo] = resolver.LinkInfo{Availability: core.AvailOnline, Name: part04.Name, Size: xfs.ParseSize(figure, "GB")}
	a.inspectHosterLinks([]string{"b"})
	return liveTask(a, "b")
}

// A page shows a rounded figure, the download reports the exact count, and the
// two still name one file when they would land in one folder.
func TestAPageRoundedSizeIsFoldedIntoTheExactOneInTheSameFolder(t *testing.T) {
	if b := pageSizedCopy(t, "1.95", ""); b.Enabled || b.MirrorOf != "a" {
		t.Errorf("the copy sized from the page is enabled=%v mirrorOf=%q, want it parked as a copy of a", b.Enabled, b.MirrorOf)
	}
}

// In another folder the copy would not collide with the first, and two
// unrelated files may well share a name there.
func TestAPageRoundedSizeInAnotherFolderIsLeftAlone(t *testing.T) {
	if b := pageSizedCopy(t, "1.95", t.TempDir()); !b.Enabled || b.MirrorOf != "" {
		t.Errorf("the copy in another folder is enabled=%v mirrorOf=%q, want it left a download", b.Enabled, b.MirrorOf)
	}
}

func TestASizeBeyondThePagesRoundingIsLeftAlone(t *testing.T) {
	if b := pageSizedCopy(t, "1.85", ""); !b.Enabled || b.MirrorOf != "" {
		t.Errorf("a copy 100 MB off is enabled=%v mirrorOf=%q, want it left a download", b.Enabled, b.MirrorOf)
	}
}

// Rows saved with both sizes known, or a policy switched on later, meet the
// check when the queue gets to them: the copy that starts first keeps the file.
func TestOnlyOneOfTwoQueuedCopiesStarts(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	a.SetHalted(true)
	for _, c := range []struct{ id, url string }{{"a", hosterOne}, {"b", hosterTwo}} {
		putTask(t, a, core.Task{ID: c.id, URL: c.url, Name: part04.Name, Size: part04.Size, Package: "Example",
			Status: core.StatusQueued, Enabled: true, Resolver: mirrorClientID, Mode: core.ModeFree})
	}
	a.mu.Lock()
	a.queue = append(a.queue, "a", "b")
	a.mu.Unlock()
	a.SetHalted(false)

	got := collect(t, stub.got, 1)
	expectNone(t, stub.got)
	started, parked := "a", "b"
	if got["b"] {
		started, parked = "b", "a"
	}
	if p := liveTask(a, parked); p.Enabled || p.MirrorOf != started {
		t.Errorf("the copy left behind is enabled=%v mirrorOf=%q, want it parked as a copy of %s", p.Enabled, p.MirrorOf, started)
	}
}

// Volumes of one archive are as large as each other by construction. Each is a
// file of its own, and losing one loses the set.
func TestPartsOfOneArchiveOfEqualSizeAllDownload(t *testing.T) {
	a, stub := lateMirrorApp(t, nil)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	stub.answers[hosterOne] = resolver.LinkInfo{Availability: core.AvailOnline, Name: "example.part03.rar", Size: 1 << 30}
	stub.answers[hosterTwo] = part04
	a.inspectHosterLinks([]string{"a", "b"})

	for _, id := range []string{"a", "b"} {
		if p := liveTask(a, id); !p.Enabled || p.MirrorOf != "" {
			t.Errorf("part %s is enabled=%v mirrorOf=%q, want every part left a download", p.Name, p.Enabled, p.MirrorOf)
		}
	}
	a.StartTasks(nil)
	if got := collect(t, stub.got, 2); !got["a"] || !got["b"] {
		t.Errorf("started %v, want both parts", got)
	}
}

// A parked copy of a part never finishes. Counted as a part of the set, it
// would hold the extraction back for ever, and handed to the extractor it
// would be the same volume twice.
func TestAParkedCopyOfAPartDoesNotHoldBackTheExtraction(t *testing.T) {
	a, _ := lateMirrorApp(t, nil)
	p1 := &core.Task{ID: "1", URL: hosterOne + "1", Name: "example.part01.rar", Status: core.StatusDone, Enabled: true}
	p2 := &core.Task{ID: "2", URL: hosterOne + "2", Name: "example.part02.rar", Status: core.StatusDone, Enabled: true}
	spare := &core.Task{ID: "3", URL: hosterTwo, Name: "example.part02.rar", Status: core.StatusCollected, MirrorOf: "2"}
	a.mu.Lock()
	a.tasks[p1.ID], a.tasks[p2.ID], a.tasks[spare.ID] = p1, p2, spare
	set := a.volumeSetLocked(p2)
	target, _ := a.extractCandidateLocked(p2)
	a.mu.Unlock()
	if len(set) != 2 {
		t.Errorf("the set has %d parts, want 2: the spare copy is not a part of its own", len(set))
	}
	if target == nil || target.ID != p1.ID {
		t.Errorf("the extraction opens %v, want the first volume once both parts are here", target)
	}
}

// The switch that releases a parked copy is only offered while copies are
// kept, so a copy parked late with copies switched off stays where it is when
// the download dies.
func TestALateCopyIsNotReleasedWhileCopiesAreNotKept(t *testing.T) {
	a, stub := lateMirrorApp(t, func(s *settings.Settings) { s.MirrorFailover = true })
	a.SetHalted(true)
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	stub.answers[hosterOne], stub.answers[hosterTwo] = part04, part04
	a.inspectHosterLinks([]string{"a", "b"})
	if liveTask(a, "b").MirrorOf != "a" {
		t.Fatal("the second hoster's row was not parked, so this test is not looking at a late copy")
	}
	killTask(t, a, "a", true, "rapidgator: error code 7731")
	if released := releasedMirror(t, a); released != nil {
		t.Errorf("released %s with copies switched off", released.ID)
	}
}

// removalSpy is a backend that deletes a removed transfer's file by its own
// record, as the download library does, and notes whether each removal asked
// for that.
type removalSpy struct {
	stubBackend
	mu      sync.Mutex
	wrote   map[string]string
	removed map[string]bool
}

func (s *removalSpy) Remove(id string, deleteFiles bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removed[id] = deleteFiles
	if deleteFiles {
		_ = os.Remove(s.wrote[id])
	}
}

func (s *removalSpy) removals() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.removed)
}

const copySize = 4096

// runningCopies starts a and b, two hosters' links pasted before either was
// sized, and gives each a file of the full length in the download folder, as
// the library reserves it. edit adjusts b before either learns its size.
func runningCopies(t *testing.T, files map[string]string, edit func(b *core.Task), mutate ...func(*settings.Settings)) (*App, *removalSpy) {
	t.Helper()
	a, _ := lateMirrorApp(t, func(s *settings.Settings) {
		for _, m := range mutate {
			m(s)
		}
	})
	spy := &removalSpy{stubBackend: stubBackend{got: make(chan string, 16)}, wrote: map[string]string{}, removed: map[string]bool{}}
	useMirrorBackend(a, spy)
	dir := a.Settings.Get().DownloadDir
	pasteUnsized(t, a, "a", hosterOne)
	pasteUnsized(t, a, "b", hosterTwo)
	a.mu.Lock()
	for id, name := range files {
		spy.wrote[id] = fileBytes(t, filepath.Join(dir, name), copySize)
		a.tasks[id].Status = core.StatusRunning
		a.active[id], a.started[id] = true, true
	}
	if edit != nil {
		edit(a.tasks["b"])
	}
	a.mu.Unlock()
	return a, spy
}

// learnSize is the backend reporting the name, the size and the file it writes.
func learnSize(a *App, spy *removalSpy, id string, loaded int64) {
	a.onUpdate(id, core.Update{Status: core.StatusRunning, Name: part04.Name, Size: copySize, Loaded: loaded, File: spy.wrote[id]})
}

func transferring(a *App) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Sorted(maps.Keys(a.active))
}

// Both copies started before either was sized, so neither could be parked
// then. Once they are known to be one file, the one further along keeps it, and
// the other stops and takes its partial file with it rather than land beside
// the first as "name (2)".
func TestTheRunningCopyWithFewerBytesStopsOnceBothAreKnownToBeOneFile(t *testing.T) {
	for _, order := range [][]string{{"a", "b"}, {"b", "a"}} {
		t.Run(fmt.Sprintf("sized %v", order), func(t *testing.T) {
			a, spy := runningCopies(t, map[string]string{"a": "example.part04.rar", "b": "example.part04 (2).rar"}, nil)
			loaded := map[string]int64{"a": 3000, "b": 1000}
			for _, id := range order {
				learnSize(a, spy, id, loaded[id])
			}
			if b := liveTask(a, "b"); b.Enabled || b.MirrorOf != "a" {
				t.Fatalf("the copy with fewer bytes is enabled=%v mirrorOf=%q, want it parked as a copy of a", b.Enabled, b.MirrorOf)
			}
			if got := transferring(a); !slices.Equal(got, []string{"a"}) {
				t.Errorf("transferring %v, want only a", got)
			}
			waitFor(t, "the stopped copy's partial file to go", func() bool { return !fileExists(spy.wrote["b"]) })
			if got := spy.removals(); len(got) != 1 || !got["b"] {
				t.Errorf("the backend was asked to remove %v, want b with its files", got)
			}
			if !fileExists(spy.wrote["a"]) {
				t.Error("the file of the copy that keeps the download is gone")
			}
			saved, err := a.Store.All()
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range saved {
				if s.ID == "b" && (s.Enabled || s.MirrorOf != "a") {
					t.Errorf("the stored copy is enabled=%v mirrorOf=%q, want it saved as parked", s.Enabled, s.MirrorOf)
				}
			}
		})
	}
}

// In another package the same file is a download of its own, as it is once
// the first copy has finished.
func TestRunningCopiesInTwoPackagesBothKeepDownloading(t *testing.T) {
	a, spy := runningCopies(t, map[string]string{"a": "example.part04.rar", "b": "again/example.part04.rar"},
		func(b *core.Task) { b.Package = "Again" })
	learnSize(a, spy, "a", 3000)
	learnSize(a, spy, "b", 1000)

	if b := liveTask(a, "b"); !b.Enabled || b.MirrorOf != "" {
		t.Errorf("the copy in another package is enabled=%v mirrorOf=%q, want it left a download", b.Enabled, b.MirrorOf)
	}
	if got := transferring(a); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("transferring %v, want both", got)
	}
	if got := spy.removals(); len(got) != 0 {
		t.Errorf("the backend was asked to remove %v", got)
	}
}

func TestAForcedRunningCopyIsNeverStopped(t *testing.T) {
	a, spy := runningCopies(t, map[string]string{"a": "example.part04.rar", "b": "example.part04 (2).rar"},
		func(b *core.Task) { b.Forced = true })
	learnSize(a, spy, "a", 3000)
	learnSize(a, spy, "b", 1000)

	if b := liveTask(a, "b"); !b.Enabled || b.MirrorOf != "" {
		t.Errorf("the forced copy is enabled=%v mirrorOf=%q, want it left a download", b.Enabled, b.MirrorOf)
	}
	if got := transferring(a); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("transferring %v, want both", got)
	}
	if !fileExists(spy.wrote["b"]) {
		t.Error("the forced copy's file was deleted")
	}
}

// Both backends reported one path. It is the file of the copy that keeps the
// download, so stopping the other leaves it alone.
func TestStoppingARunningCopySparesTheFileTheOtherRecorded(t *testing.T) {
	a, spy := runningCopies(t, map[string]string{"a": "example.part04.rar", "b": "example.part04.rar"}, nil)
	learnSize(a, spy, "a", 3000)
	learnSize(a, spy, "b", 1000)

	if b := liveTask(a, "b"); b.Enabled || b.MirrorOf != "a" {
		t.Fatalf("the copy with fewer bytes is enabled=%v mirrorOf=%q, want it parked as a copy of a", b.Enabled, b.MirrorOf)
	}
	waitFor(t, "the stopped copy's transfer to be removed", func() bool { _, asked := spy.removals()["b"]; return asked })
	if spy.removals()["b"] {
		t.Error("the backend was told to delete b's file, which is the path a recorded")
	}
	if !fileExists(spy.wrote["a"]) {
		t.Error("the file of the copy that keeps the download was deleted")
	}
	if got := liveTask(a, "b").File; got != "" {
		t.Errorf("the parked copy still records %q, which would keep that file from going with a", got)
	}
}

// A copy stopped this way is a spare like any other, so it takes over when
// the download it gave way to dies and failover is switched on.
func TestAStoppedCopyTakesOverWhenTheOtherDies(t *testing.T) {
	a, spy := runningCopies(t, map[string]string{"a": "example.part04.rar", "b": "example.part04 (2).rar"}, nil,
		func(s *settings.Settings) { s.KeepMirrors, s.MirrorFailover = true, true })
	learnSize(a, spy, "a", 3000)
	learnSize(a, spy, "b", 1000)
	waitFor(t, "the stopped copy's transfer to be removed", func() bool { _, asked := spy.removals()["b"]; return asked })

	killTask(t, a, "a", true, "rapidgator: error code 7731")

	if released := releasedMirror(t, a); released == nil || released.ID != "b" {
		t.Fatalf("released %v, want the stopped copy b", released)
	}
	if got := collect(t, spy.got, 1); !got["b"] {
		t.Errorf("started %v, want b", got)
	}
}
