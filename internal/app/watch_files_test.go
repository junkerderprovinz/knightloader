package app

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/resolver/torrent"
	"github.com/junkerderprovinz/knightloader/internal/testenv"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
	"github.com/junkerderprovinz/knightloader/internal/watch"
)

const droppedNZB = `<?xml version="1.0" encoding="iso-8859-1" ?>
<nzb xmlns="http://www.newzbin.com/DTD/2003/nzb">
 <file poster="someone" date="1700000000" subject="Show.S01E01 [1/2] yEnc">
  <segments><segment bytes="739067" number="1">abcdef0123456789@news</segment></segments>
 </file>
</nzb>`

// readyService takes every NZB and has it ready with one file at once, or
// refuses every one with refuse.
type readyService struct {
	refuse error

	mu   sync.Mutex
	sent []string
}

func (*readyService) Slot() string        { return "torbox" }
func (*readyService) Label() string       { return "TorBox" }
func (*readyService) SubmitsPerHour() int { return 0 }
func (s *readyService) Submit(_ context.Context, name string, _ []byte) (string, error) {
	if s.refuse != nil {
		return "", s.refuse
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, name)
	return "9", nil
}
func (*readyService) Status(_ context.Context, ids []string) (map[string]usenet.Status, error) {
	out := map[string]usenet.Status{}
	for _, id := range ids {
		out[id] = usenet.Status{Phase: usenet.PhaseReady, Files: []usenet.File{{ID: "1", Name: "show.s01e01.mkv", Size: 700}}}
	}
	return out, nil
}
func (*readyService) Link(context.Context, string, string) (string, error) {
	return "https://cdn.example/show.s01e01.mkv", nil
}
func (*readyService) Delete(context.Context, string) error { return nil }

func TestADroppedTorrentIsStagedWithEveryFile(t *testing.T) {
	a := newCrawlApp(t, false)
	uri := testTorrentURI(t, "Pack", []testenv.TorrentFile{
		{Length: 900, Path: []string{"one.mkv"}},
		{Length: 12, Path: []string{"two.srt"}},
	})
	data, err := torrent.DecodeBytes(uri)
	if err != nil {
		t.Fatal(err)
	}
	job := watch.Job{File: &watch.File{Name: "Pack.torrent", Data: data}, Package: "Pack"}
	if err := a.checkWatchJob(job); err != nil {
		t.Fatalf("a valid .torrent was refused: %v", err)
	}
	a.stageWatchJob(job)

	tasks := a.Tasks()
	if len(tasks) != 1 {
		t.Fatalf("staged %d tasks, want the torrent", len(tasks))
	}
	got := tasks[0]
	if got.Resolver != "torrent" || got.Origin != OriginWatch || got.Package != "Pack" {
		t.Errorf("task = %s via %s from %s in %q", got.Name, got.Resolver, got.Origin, got.Package)
	}
	for _, f := range got.TorrentFiles {
		if !f.Selected {
			t.Errorf("%s is not selected; a dropped torrent has no one to pick files", f.Path)
		}
	}
}

func TestADamagedTorrentStaysInTheFolder(t *testing.T) {
	a := newCrawlApp(t, false)
	err := a.checkWatchJob(watch.Job{File: &watch.File{Name: "broken.torrent", Data: []byte("not bencode")}})
	if err == nil {
		t.Fatal("a file that is no torrent would be retired")
	}
}

func TestADroppedNZBGoesToTheUsenetAccount(t *testing.T) {
	a := newCrawlApp(t, false)
	svc := &readyService{}
	a.SetUsenetServices(svc)
	job := watch.Job{File: &watch.File{Name: "Show.S01E01.nzb", Data: []byte(droppedNZB)}, Package: "Show.S01E01"}
	if err := a.checkWatchJob(job); err != nil {
		t.Fatalf("an .nzb was refused with an account set up: %v", err)
	}
	a.stageWatchJob(job)

	waitFor(t, "the .nzb's file to be staged", func() bool { return len(a.Tasks()) == 1 })
	got := a.Tasks()[0]
	if got.Resolver != usenet.ResolverID || got.Name != "show.s01e01.mkv" || got.Origin != OriginWatch {
		t.Errorf("task = %s via %s from %s", got.Name, got.Resolver, got.Origin)
	}
	if got.Package != "Show.S01E01" {
		t.Errorf("package = %q, want the file's base name", got.Package)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if len(svc.sent) != 1 || svc.sent[0] != "Show.S01E01" {
		t.Errorf("the account got %v, want the one .nzb under its name", svc.sent)
	}
}

func TestADroppedNZBWithoutAnAccountIsReadForLinks(t *testing.T) {
	a := newCrawlApp(t, false)
	links := watch.Job{File: &watch.File{Name: "list.nzb", Data: []byte("<links><a>https://host.example/one.bin</a></links>")}, Package: "list"}
	if err := a.checkWatchJob(links); err != nil {
		t.Fatalf("an .nzb holding a link was refused: %v", err)
	}
	a.stageWatchJob(links)
	if tasks := a.Tasks(); len(tasks) != 1 || tasks[0].URL != "https://host.example/one.bin" {
		t.Fatalf("tasks = %+v, want the link inside", tasks)
	}

	real := watch.Job{File: &watch.File{Name: "Show.nzb", Data: []byte(droppedNZB)}}
	if err := a.checkWatchJob(real); !errors.Is(err, ErrNZBNeedsUsenet) {
		t.Errorf("a real .nzb with no account answered %v, want it refused with the reason", err)
	}
}

func TestADroppedContainerThatDoesNotOpenHereStaysInTheFolder(t *testing.T) {
	a := newCrawlApp(t, false)
	for name, data := range map[string]string{
		"Links.ccf": "encrypted bytes",
		// A build without the DLC key cannot open one.
		"Links.dlc": strings.Repeat("QUJD", 30),
	} {
		err := a.checkWatchJob(watch.Job{File: &watch.File{Name: name, Data: []byte(data)}})
		if err == nil {
			t.Errorf("%s: err = %v, want the file refused with the reason", name, err)
		}
	}
}

func TestADroppedContainerThatDoesNotOpenIsListedAsSkipped(t *testing.T) {
	a := newCrawlApp(t, false)

	a.stageWatchJob(watch.Job{File: &watch.File{Name: "Links.CCF", Data: []byte("encrypted bytes")}, Package: "Links"})
	skipped := a.SkippedLinks()
	if len(skipped) != 1 || skipped[0].Kind != "container" {
		t.Fatalf("skipped = %+v, want the container listed with the reason it does not open", skipped)
	}
	if n := len(a.Tasks()); n != 0 {
		t.Errorf("staged %d tasks", n)
	}
}

func TestADroppedPlainContainerIsReadHere(t *testing.T) {
	a := newCrawlApp(t, false)
	job := watch.Job{File: &watch.File{Name: "list.dlc", Data: []byte("https://host.example/one.bin\n")}, Package: "list"}
	if err := a.checkWatchJob(job); err != nil {
		t.Fatalf("a link list named .dlc was refused: %v", err)
	}
	a.stageWatchJob(job)
	if tasks := a.Tasks(); len(tasks) != 1 {
		t.Fatalf("staged %d tasks, want the link in the list", len(tasks))
	}
}

// sampleCCF is a CCF 1.0 holding https://host.example/one.bin.
const sampleCCF = "b7732a47bf700eb6674cdeb6e3f49a208da4c42f4d174f63cb390b6a9545d142c3d3b3357c413e6c9eaccb9ea1af341c119e74d85b09724fcde11f5e4c0b15b822e8584c46f4e7fb0530ec69c697ca0afb8c2f934e41c95d7b3510b0a162599ede4bb664dd238f21d255c9c773d8344d5b3450b1ff477b30855633053bcf371a0d85278938f502425e1e3e674bdadc4aa80e7b493beb7a583b13743065fd26b6"

func TestADroppedCCFIsReadHere(t *testing.T) {
	a := newCrawlApp(t, false)
	data, _ := hex.DecodeString(sampleCCF)
	job := watch.Job{File: &watch.File{Name: "Links.ccf", Data: data}, Package: "Links"}
	if err := a.checkWatchJob(job); err != nil {
		t.Fatalf("a CCF that opens here was refused: %v", err)
	}
	a.stageWatchJob(job)
	tasks := a.Tasks()
	if len(tasks) != 1 || tasks[0].URL != "https://host.example/one.bin" || tasks[0].Origin != OriginWatch {
		t.Fatalf("tasks = %+v, want the link inside the CCF, from the watched folder", tasks)
	}
}

// dropAndWatch drops a CCF into a fresh folder and watches it the way the
// app does.
func dropAndWatch(t *testing.T, a *App) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "Links.ccf")
	data, _ := hex.DecodeString(sampleCCF)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := watch.New(watch.Options{
		Folders: []watch.Folder{{Dir: dir}}, Interval: 10 * time.Millisecond,
		OnJob: a.onWatchIntake, Check: a.checkWatchJob,
	})
	if err != nil {
		t.Fatal(err)
	}
	w.Start()
	t.Cleanup(func() { _ = w.Close() })
	return path
}

func TestADroppedContainerIsRetiredOnceOpened(t *testing.T) {
	a := newCrawlApp(t, false)
	path := dropAndWatch(t, a)
	waitFor(t, "the container to be retired", func() bool {
		_, err := os.Stat(path + ".done")
		return err == nil
	})
	if n := len(a.Tasks()); n != 1 {
		t.Errorf("staged %d tasks, want the link inside", n)
	}
}

func TestADroppedContainerOpenedDuringShutdownIsTakenAgainNextStart(t *testing.T) {
	a := newCrawlApp(t, false)
	a.cancel()

	path := dropAndWatch(t, a)
	waitFor(t, "the container to be taken", func() bool {
		_, err := os.Stat(path + ".opening")
		return err == nil
	})
	a.wg.Wait()
	if _, err := os.Stat(path + ".done"); err == nil {
		t.Fatal("the container was retired although the process was going down while it opened")
	}
	if _, err := os.Stat(path + ".opening"); err != nil {
		t.Errorf("the container is not parked for the next start: %v", err)
	}
}
