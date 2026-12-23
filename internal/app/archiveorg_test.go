package app

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
	"github.com/junkerderprovinz/knightloader/internal/resolver/archiveorg"
	"github.com/junkerderprovinz/knightloader/internal/resolver/archiveorg/iatest"
)

// useArchive points the app's archive.org client at srv.
func useArchive(a *App, srv *iatest.Server) {
	c := archiveorg.NewClient(srv.URL, srv.Client())
	c.Login.Checked = a.refreshPremiumHolds
	useOwnHoster(a, &ownHoster{id: archiveorg.ResolverID, site: archiveorg.Site, normalize: archiveorg.Normalize,
		be: archiveorg.NewBackend(c, engineHandoff{a.Engine, a}, a.onUpdate), res: archiveorg.Resolver{Client: c}})
}

func archive(t *testing.T) *iatest.Server {
	srv := iatest.New(t)
	srv.Add("harbour-tapes", iatest.Item{Title: "Harbour Tapes", MediaType: "audio", Files: map[string]iatest.File{
		"side a.flac":      {Source: "original", Format: "Flac", Body: "tape a"},
		"side a.mp3":       {Source: "derivative", Format: "VBR MP3", Body: "a"},
		"notes/labels.pdf": {Source: "original", Format: "Text PDF", Body: "labels"},
	}})
	return srv
}

func TestAnArchiveItemOpensIntoItsUploadsOnTheOwnClient(t *testing.T) {
	a := newCrawlApp(t, false)
	useArchive(a, archive(t))

	const item = "https://archive.org/details/harbour-tapes"
	if got := chainIDs(a, item); len(got) == 0 || got[0] != archiveorg.ResolverID {
		t.Errorf("chain = %v, want our own client first", got)
	}
	rows := staged(t, a, a.AddLinks([]string{item}, ""), 2)
	names := []string{rows[0].Name, rows[1].Name}
	slices.Sort(names)
	if !slices.Equal(names, []string{"labels.pdf", "side a.flac"}) {
		t.Errorf("rows are named %v, want one row per uploaded file", names)
	}
	if !a.HonoursCollisionPolicy(archiveorg.ResolverID) {
		t.Error("the file the engine writes for the archive skips the collision policy")
	}
}

func TestAnArchiveLoginIsTakenAndCheckedByTheOwnClient(t *testing.T) {
	a := newCrawlApp(t, false)
	useArchive(a, archive(t))

	if !ownLogin("archive.org") {
		t.Fatal("a login for archive.org has no own client")
	}
	for password, want := range map[string]hosterauth.LoginStatus{
		iatest.Password: hosterauth.StatusActive, "wrong": hosterauth.StatusRejected,
	} {
		row, err := a.SaveHosterLogin(t.Context(), "archive.org", iatest.Email, password, "")
		if err != nil {
			t.Fatal(err)
		}
		if row.Status != want || row.Tier != "" {
			t.Errorf("password %q: the login is %q with plan %q, want %q and no plan", password, row.Status, row.Tier, want)
		}
	}
}

func TestPremiumOnlyLeavesTheArchiveAlone(t *testing.T) {
	a := newCrawlApp(t, false)
	useArchive(a, archive(t))
	const file = "https://archive.org/download/harbour-tapes/side%20a.flac"
	task := &core.Task{URL: file}
	a.mu.Lock()
	mode := a.modeForLocked(task, archiveorg.ResolverID)
	a.mu.Unlock()
	if mode != core.ModeUnknown {
		t.Errorf("mode = %q, want none, as the archive has no premium", mode)
	}
}

func TestTheArchiveHasARowOnThePriorityCardWithoutALogin(t *testing.T) {
	a := newCrawlApp(t, false)
	if !slices.Contains(priorityIDs(a), archiveorg.ResolverID) {
		t.Errorf("rows = %v, want one for the archive", priorityIDs(a))
	}
}
