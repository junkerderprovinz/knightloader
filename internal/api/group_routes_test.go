package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/store"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// groupRefused are the routes a member of the group is refused on purpose. A
// route on neither this list nor groupRoutes fails
// TestEveryRouteIsDecidedForTheGroup, so whoever adds one decides.
var groupRefused = []string{
	// What the Security page says beside the sign-in, and the MCP clients
	// and their tokens.
	"GET /api/system/access",
	"GET /api/mcp",
	"POST /api/mcp/clients",
	"DELETE /api/mcp/clients/{id}",

	// The key of the data folder and what opens it.
	"GET /api/key",
	"PUT /api/key/password",
	"POST /api/key/codes",

	// The phrase, the group and the relay.
	"DELETE /api/connect",
	"GET /api/connect",
	"POST /api/connect/activate",
	"POST /api/connect/join",
	"POST /api/connect/reveal",
	"DELETE /api/connect/dropped-instances",
	"/api/instances/{name}/{rest...}",
	"GET /api/relay/config",
	"PUT /api/relay/config",

	// Hoster accounts, logins, servers and connections.
	"GET /api/accounts",
	"POST /api/accounts",
	"GET /api/accounts/catalogue",
	"POST /api/accounts/enabled",
	"POST /api/accounts/label",
	"POST /api/accounts/test",
	"POST /api/accounts/verify",
	"POST /api/connections/import",
	"POST /api/connections/test",
	"GET /api/hosterauth/hosts",
	"GET /api/hosterauth/logins",
	"POST /api/hosterauth/logins",
	"POST /api/hosterauth/logins/enabled",
	"POST /api/hosterauth/logins/remove",
	"GET /api/hostheaders",
	"POST /api/hostheaders",
	"DELETE /api/hostheaders/{id}",
	"GET /api/usenet/servers",
	"POST /api/usenet/servers",
	"POST /api/usenet/servers/test",
	"DELETE /api/usenet/servers/{id}",
	"GET /api/usenet/indexers",
	"POST /api/usenet/indexers",
	"POST /api/usenet/indexers/test",
	"DELETE /api/usenet/indexers/{id}",
	"GET /api/vpn",
	"POST /api/vpn/{id}/connect",
	"POST /api/vpn/disconnect",
	"PUT /api/vpn/routes",
	"DELETE /api/vpn/{id}",
	"POST /api/vpn/{id}/configs",
	"PUT /api/vpn/{id}/configs/{config}",
	"POST /api/vpn/{id}/configs/{config}/use",
	"DELETE /api/vpn/{id}/configs/{config}",
	"GET /api/sitelogins",
	"POST /api/sitelogins/{id}/add",
	"POST /api/sitelogins/{id}/begin",
	"POST /api/sitelogins/{id}/check",
	"POST /api/sitelogins/{id}/remove",
	// The sign-in browser signs in on the owner's behalf and streams what
	// the owner types.
	"GET /api/signinbrowser",
	"POST /api/signinbrowser/{id}/open",
	"GET /api/signinbrowser/stream",
	"POST /api/signinbrowser/close",

	// Settings and everything configured through them.
	"GET /api/settings",
	"PATCH /api/settings",
	"PUT /api/settings",
	"GET /api/settings/defaults",
	"GET /api/features",
	"PUT /api/features/{id}",
	// Taking the Click'n'Load port over is a choice made on the instance that
	// takes it, never asked of it from the group.
	"POST /api/cnl/takeover",
	"GET /api/folders",
	"POST /api/folders",
	"GET /api/fileowner",
	"POST /api/fileowner/check",
	"POST /api/jdimport/apply",
	"POST /api/jdimport/read",
	"GET /api/options",
	"GET /api/reconnect",
	"POST /api/reconnect",
	"POST /api/reconnect/import",
	"GET /api/reconnect/router",
	"GET /api/resolvers/priority",
	"POST /api/resolvers/priority",
	"GET /api/rules/grammar",
	"POST /api/rules/preview",
	"GET /api/schedule",
	"PUT /api/schedule",
	"DELETE /api/schedule/suspend",
	"PUT /api/schedule/suspend",
	"GET /api/torrents/crossseed/log",
	"POST /api/torrents/crossseed/test",
	"GET /api/torrents/interfaces",
	"POST /api/torrents/portmap",
	"POST /api/torrents/qbittorrent/test",
	"GET /api/torrents/trackers",
	"GET /api/uistate",
	"PUT /api/uistate",
	"GET /api/ytdlp/formats",
	"GET /api/ytdlp/preset",
	"POST /api/ytdlp/preset",

	// What this instance runs: scripts, event programs and targets, media
	// hooks, the After download stations, the idle command and the tools.
	"GET /api/scripts",
	"POST /api/scripts",
	"GET /api/scripts/triggers",
	"DELETE /api/scripts/{id}",
	"PUT /api/scripts/{id}",
	"POST /api/scripts/{id}/run",
	"GET /api/eventprograms",
	"GET /api/eventprograms/placeholders",
	"GET /api/eventtargets",
	"GET /api/eventtargets/placeholders",
	"POST /api/eventtargets/test",
	"GET /api/afterdownload",
	"GET /api/fortress",
	"POST /api/fortress/join",
	"POST /api/fortress/phrase/show",
	"POST /api/fortress/phrase",
	"PUT /api/fortress/device",
	"PUT /api/fortress/permissions",
	"DELETE /api/fortress",
	"POST /api/fortress/step-out",
	"POST /api/fortress/rejoin",
	"POST /api/fortress/open/{id}",
	"GET /api/fortress/members/{id}/status",
	"DELETE /api/fortress/members/{id}",
	"GET /api/afterdownload/engines/{id}/targets",
	"POST /api/afterdownload/jobs",
	"GET /api/mediahooks",
	"POST /api/mediahooks",
	"DELETE /api/mediahooks/{id}",
	"POST /api/mediahooks/{id}/test",
	"GET /api/playback",
	"POST /api/playback/servers",
	"DELETE /api/playback/servers/{id}",
	"POST /api/playback/servers/{id}/test",
	"GET /api/idle-action",
	"GET /api/idle-action/actions",
	"POST /api/idle-action/cancel",
	"POST /api/idle-action/check",
	"POST /api/idle-action/run",
	"GET /api/mediatools",
	"GET /api/mediatools/ytdlp/latest",
	"POST /api/mediatools/ytdlp/update",
	"GET /api/components/update",
	"POST /api/components/update",
	"GET /api/components/kit",
	"GET /api/components/qbittorrent",
	"POST /api/components/qbittorrent/start",

	// The system: backups, restore, restart, maintenance, diagnostics and the
	// readings of this machine.
	"POST /api/system/backup",
	"PUT /api/system/backup-password",
	"GET /api/system/backups",
	"GET /api/system/backups/{name}",
	"GET /api/system/deployment",
	"GET /api/system/maintenance",
	"POST /api/system/maintenance",
	"POST /api/system/quit",
	"POST /api/system/restart",
	"POST /api/system/restore",
	"POST /api/system/restore/check",
	"GET /api/system/update-check",
	"GET /api/system/update-install",
	"POST /api/system/update-install",
	"POST /api/system/update-restart",
	"GET /api/diagnostics",
	"GET /api/diagnostics/log",
	"GET /api/diagnostics/logfile",
	"GET /api/diagnostics/logfile/{gen}",
	"POST /api/diagnostics/startup",
	"GET /api/diagnostics/task/{id}",
	"GET /api/selftest",
	"POST /api/selftest",
	"GET /api/selftest/request",
	"GET /api/diskspace",
	"GET /api/health",
	"GET /api/health/detail",
	"GET /api/metrics",
	"GET /api/help",
	"GET /api/stats/speed/day",
	"GET /api/stats/torrents",
	"GET /api/stats/volume",
	"GET /api/stats/volume/usage",
	"GET /api/ws",

	// Work the phone and the extension do not do: uploads, the history, the
	// holding area served apart from the task list, cleanup by class,
	// starting or stopping an unpacking, and the web interface's own captcha
	// calls.
	"POST /api/containers",
	"POST /api/torrents/parse",
	"DELETE /api/history",
	"GET /api/history",
	"GET /api/collector/filtered",
	"GET /api/cleanup/{class}",
	"POST /api/cleanup/{class}",
	"POST /api/extract/start",
	"POST /api/extract/{id}/abort",
	"POST /api/activity/{kind}/abort",
	"POST /api/captcha/test",
	"POST /api/captcha/{id}/unanswerable",
	"DELETE /api/captcha/{id}/unanswerable",
	"GET /api/captcha/{id}/widget",
	"GET /api/captcha/phone",
	"GET /api/hosters/icon",
	"GET /api/hosters/icons",
	"GET /api/browser-extension/version",
	"GET /api/browser-extension.xpi",
	"GET /api/browser-extension.zip",

	// The doors other programs use, each with its own credential, and the
	// sockets members arrive through.
	"GET /api/qbittorrent/api/v2/{call...}",
	"POST /api/qbittorrent/api/v2/{call...}",
	"GET /api/sabnzbd/api",
	"POST /api/sabnzbd/api",
	"/dav/{path...}",
	"GET /dav/{path...}",
	"OPTIONS /dav/{path...}",
	"PROPFIND /dav/{path...}",
	"/mcp",
	"POST /api/group/call",
	"GET /relay/connect",
	"GET /relay/bridge",
	"GET /relay/ygg",
}

func TestEveryRouteIsDecidedForTheGroup(t *testing.T) {
	t.Parallel()
	var routes []string
	for _, r := range buildRegistry(t).Routes() {
		routes = append(routes, r.pattern())
	}
	for _, r := range routes {
		allowed, refused := groupRoutes[r], slices.Contains(groupRefused, r)
		switch {
		case allowed && refused:
			t.Errorf("%s is both allowed and refused to the group", r)
		case !allowed && !refused:
			t.Errorf("%s is neither allowed nor refused to the group: add it to groupRoutes or to groupRefused", r)
		}
	}
	for r := range groupRoutes {
		if !slices.Contains(routes, r) {
			t.Errorf("groupRoutes lists %s, which is no route", r)
		}
	}
	for _, r := range groupRefused {
		if !slices.Contains(routes, r) {
			t.Errorf("groupRefused lists %s, which is no route", r)
		}
	}
	for r := range groupLimits {
		if !groupRoutes[r] {
			t.Errorf("groupLimits holds %s, which the group does not reach anyway", r)
		}
	}
}

var groupLookup struct {
	once sync.Once
	reg  *Registry
}

// groupReaches reports whether a member of the group reaches method and path
// past the route list, before any limit on what the request asks.
func groupReaches(t *testing.T, method, path string) bool {
	t.Helper()
	groupLookup.once.Do(func() {
		groupLookup.reg = buildRegistry(t)
		groupLookup.reg.lookupOnce.Do(groupLookup.reg.buildLookup)
	})
	u, err := url.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	return groupRoutes[groupLookup.reg.patternOf(method, u)]
}

// refusedForGroup reports whether an answer is the refusal a member is shown.
func refusedForGroup(status int, body []byte) bool {
	var out struct {
		Code string `json:"code"`
	}
	return status == http.StatusForbidden && json.Unmarshal(body, &out) == nil && out.Code == "ownLoginNeeded"
}

// gateOnly puts guard in front of a mux on which every route answers 204, so
// what a test sees is the guard's decision alone. reached counts the calls
// that got past it.
func gateOnly(t *testing.T, a *app.App) (http.Handler, *int) {
	t.Helper()
	reg := newRegistry()
	registerAll(reg, a)
	mux := http.NewServeMux()
	reached := new(int)
	var mu sync.Mutex
	for _, r := range reg.Routes() {
		mux.HandleFunc(r.pattern(), func(w http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			*reached++
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		})
	}
	setPassword(t, a, "a-good-password")
	return guard(a, reg, mux), reached
}

// requestPath is a path that pattern matches, every wildcard filled.
func requestPath(pattern string) (method, path string) {
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		method, path = http.MethodGet, pattern
	}
	return method, regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(path, "abc")
}

func TestAMemberReachesTheListedRoutesAndIsRefusedTheRest(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	gate, _ := gateOnly(t, a)
	for _, r := range buildRegistry(t).Routes() {
		method, path := requestPath(r.pattern())
		w := httptest.NewRecorder()
		gate.ServeHTTP(w, groupCall(method, path, "{}"))
		if groupRoutes[r.pattern()] {
			if w.Code != http.StatusNoContent {
				t.Errorf("%s answered a member %d (%s), want it let through", r.pattern(), w.Code, w.Body)
			}
			continue
		}
		if !refusedForGroup(w.Code, w.Body.Bytes()) {
			t.Errorf("%s answered a member %d (%s), want 403 with ownLoginNeeded", r.pattern(), w.Code, w.Body)
		}
	}
}

// A path the gate cannot put a route to is never served to a member, and
// answers like a route that does not exist.
func TestAMemberGetsA404ForWhatNoRouteServes(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	gate, reached := gateOnly(t, a)
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/no-such-route"},
		{http.MethodGet, "/"},
		{http.MethodGet, "/index.html"},
		{http.MethodGet, "/api/tasks/../settings"},
		{http.MethodGet, "/api/tasks/x/../../settings"},
		{http.MethodGet, "/api//settings"},
		{http.MethodGet, "/api/tasks/"},
		{http.MethodPost, "/api/tasks"},
		{http.MethodGet, "/api/signin/v1/options"},
		{http.MethodPut, "/api/signin/v1/me/password"},
		{http.MethodPost, "/api/captcha"},
		{http.MethodGet, "/api/captcha/c1/widget/phone/again"},
	} {
		w := httptest.NewRecorder()
		gate.ServeHTTP(w, groupCall(c.method, c.path, ""))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s answered a member %d (%s), want 404", c.method, c.path, w.Code, w.Body)
		}
	}
	if *reached != 0 {
		t.Errorf("%d of those calls reached a route", *reached)
	}
}

// groupServer is an instance with a download folder and a category folder,
// reached as the group reaches it and as its owner does. The tasks in seed are
// in its list from the start, as they were saved. Its relay is off.
func groupServer(t *testing.T, seed ...*core.Task) (a *app.App, downloads, category string, member func(method, path, body string) (int, []byte), owner func(method, path, body string) (int, []byte)) {
	t.Helper()
	dir := t.TempDir()
	if len(seed) > 0 {
		st, err := store.Open(filepath.Join(dir, "knightloader.db"))
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range seed {
			if err := st.Save(task); err != nil {
				t.Fatal(err)
			}
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
	a, err := app.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	downloads, category = t.TempDir(), t.TempDir()
	s := settings.Defaults()
	s.RelayMode = settings.RelayModeOff
	s.DownloadDir = downloads
	s.Crawl = false
	s.Categories = []settings.Category{{ID: "serien", Name: "Serien", Dir: category}}
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	a.SetHalted(true)
	h := Handler(a)
	asPhone := asMember(t, a)
	member = func(method, path, body string) (int, []byte) {
		return asPhone(relay.ProxyCall{Method: method, Path: path, Body: []byte(body)})
	}
	owner = func(method, path, body string) (int, []byte) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "127.0.0.1:8080"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.Bytes()
	}
	return a, downloads, category, member, owner
}

func TestAMemberPicksOnlyAmongTheDownloadFolders(t *testing.T) {
	t.Parallel()
	a, downloads, category, member, owner := groupServer(t)
	elsewhere := t.TempDir()
	links := func(dir string) string {
		b, _ := json.Marshal(map[string]string{"links": "https://host.example/" + filepath.Base(dir) + ".bin", "dir": dir})
		return string(b)
	}
	for _, dir := range []string{
		filepath.Join(downloads, "films"),
		downloads,
		category,
		filepath.Join(downloads, "<jd:packagename>"),
	} {
		if status, body := member(http.MethodPost, "/api/links", links(dir)); status != http.StatusOK {
			t.Errorf("a member adding links into %s = %d (%s), want 200", dir, status, body)
		}
	}
	for _, dir := range []string{
		elsewhere,
		filepath.Dir(downloads),
		filepath.Join(downloads, "..", filepath.Base(elsewhere)),
		filepath.Join(downloads, "<jd:packagename>", "..", ".."),
		downloads + "-next-door",
		"relative/folder",
	} {
		if status, body := member(http.MethodPost, "/api/links", links(dir)); !refusedForGroup(status, body) {
			t.Errorf("a member adding links into %s = %d (%s), want ownLoginNeeded", dir, status, body)
		}
	}
	if status, body := owner(http.MethodPost, "/api/links", links(elsewhere)); status != http.StatusOK {
		t.Fatalf("the owner adding links into %s = %d (%s), want 200", elsewhere, status, body)
	}

	id := stage(t, a, "https://host.example/options.bin")[0].ID
	options := func(dir string) string {
		b, _ := json.Marshal(map[string]any{"ids": []string{id}, "dir": dir})
		return string(b)
	}
	if status, body := member(http.MethodPost, "/api/tasks/options", options(elsewhere)); !refusedForGroup(status, body) {
		t.Errorf("a member moving a task to %s = %d (%s), want ownLoginNeeded", elsewhere, status, body)
	}
	if status, body := member(http.MethodPost, "/api/tasks/options", options(category)); status != http.StatusNoContent {
		t.Errorf("a member moving a task to the category folder = %d (%s), want 204", status, body)
	}
	if status, body := member(http.MethodPost, "/api/tasks/options", `{"ids":["`+id+`"],"comment":"from the phone"}`); status != http.StatusNoContent {
		t.Errorf("a member changing a task without a folder = %d (%s), want 204", status, body)
	}
}

func TestAMemberRetriesAFailedDownloadButCannotRestartAFinishedOne(t *testing.T) {
	t.Parallel()
	failed := &core.Task{ID: "failed", URL: "https://host.example/film.mkv", Name: "film.mkv", Status: core.StatusError, CreatedAt: time.Now()}
	done := &core.Task{ID: "done", URL: "https://host.example/show.mkv", Name: "show.mkv", Status: core.StatusDone, CreatedAt: time.Now()}
	a, _, _, member, _ := groupServer(t, failed, done)
	if status, body := member(http.MethodPost, "/api/tasks/restart", `{"ids":["failed","done"]}`); !refusedForGroup(status, body) {
		t.Errorf("a member restarting a finished download = %d (%s), want ownLoginNeeded", status, body)
	}
	if got := a.TasksOf([]string{"done"}); len(got) != 1 || got[0].Status != core.StatusDone {
		t.Errorf("the refused restart reset the finished download: %+v", got)
	}
	if status, body := member(http.MethodPost, "/api/tasks/restart", `{"ids":["failed"]}`); status != http.StatusNoContent {
		t.Fatalf("a member retrying a failed download = %d (%s), want 204", status, body)
	}
	if got := a.TasksOf([]string{"failed"}); len(got) != 1 || got[0].Status == core.StatusError {
		t.Errorf("the failed download was not reset: %+v", got)
	}
}

func TestAnApprovedPhoneWeighsAndErasesWhatWasDownloaded(t *testing.T) {
	t.Parallel()
	film, show := downloadedFile(t, "film.mkv"), downloadedFile(t, "show.mkv")
	_, _, _, phone, _ := groupServer(t, film, show)

	if status, body := phone(http.MethodPost, "/api/tasks/disk-weight", `{"ids":["film.mkv"]}`); status != http.StatusOK || strings.TrimSpace(string(body)) != `{"bytes":6,"files":1}` {
		t.Errorf("a phone weighing a removal = %d (%s), want one file of 6 bytes", status, body)
	}
	if status, body := phone(http.MethodPost, "/api/tasks/delete", `{"ids":["film.mkv"],"files":true}`); status != http.StatusOK {
		t.Errorf("a phone deleting with files = %d (%s), want 200", status, body)
	}
	if status, body := phone(http.MethodDelete, "/api/tasks/show.mkv?files=1", ""); status >= http.StatusBadRequest {
		t.Errorf("a phone deleting one task with files = %d (%s), want it done", status, body)
	}
	for _, task := range []*core.Task{film, show} {
		if _, err := os.Stat(task.File); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there: %v", task.Name, err)
		}
	}
}

// downloadedFile is a finished download of six bytes whose file is on disk.
// Its id is its name.
func downloadedFile(t *testing.T, name string) *core.Task {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, []byte("frames"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &core.Task{ID: name, URL: "https://host.example/" + name, Name: name, Dir: filepath.Dir(file), File: file,
		Size: 6, Loaded: 6, Status: core.StatusDone, CreatedAt: time.Now()}
}

func TestOnlyAPhoneOfTheGroupErasesWhatWasDownloaded(t *testing.T) {
	t.Parallel()
	film := downloadedFile(t, "film.mkv")
	a, _, _, _, _ := groupServer(t, film)
	for _, kind := range []member.Kind{member.KindInstance, member.KindExtension} {
		call := signedBody(t, a, "other-"+string(kind), kind)
		if status, body := call(http.MethodPost, "/api/tasks/delete", []byte(`{"ids":["film.mkv"],"files":true}`)); !refusedForGroup(status, body) {
			t.Errorf("%s deleting with files = %d (%s), want ownLoginNeeded", kind, status, body)
		}
		if status, body := call(http.MethodDelete, "/api/tasks/film.mkv?files=1", nil); !refusedForGroup(status, body) {
			t.Errorf("%s deleting one task with files = %d (%s), want ownLoginNeeded", kind, status, body)
		}
	}
	if _, err := os.Stat(film.File); err != nil {
		t.Errorf("the file is gone after the refusals: %v", err)
	}
}

func TestRemovingARowKeepsItsFileUnlessTheOwnerSaysSo(t *testing.T) {
	t.Parallel()
	a, downloads, _, member, _ := groupServer(t)
	id := putFile(t, a, downloads, "film.mkv", []byte("frames"))
	file := filepath.Join(downloads, "film.mkv")

	if status, body := member(http.MethodPost, "/api/tasks/delete", `{"ids":["`+id+`"],"files":false}`); status != http.StatusOK {
		t.Fatalf("a member removing the row = %d (%s), want 200", status, body)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("removing the row took the file: %v", err)
	}

	// Erasing files needs a password of its own, so the owner signs in first.
	setPassword(t, a, "a-good-password")
	other := putFile(t, a, downloads, "other.mkv", []byte("frames"))
	r := httptest.NewRequest(http.MethodPost, "/api/tasks/delete", strings.NewReader(`{"ids":["`+other+`"],"files":true}`))
	r.Host = "127.0.0.1:8080"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Cookie", signIn(t, a, "a-good-password"))
	w := httptest.NewRecorder()
	Handler(a).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("the owner deleting with files = %d (%s), want 200", w.Code, w.Body.Bytes())
	}
}

// The ids of the devices the tests name: another instance of the group and
// two phones.
var (
	instanceB  = idAs("instance-b", member.KindInstance)
	phoneMine  = idAs("phone-mine", member.KindMobile)
	phoneOther = idAs("phone-other", member.KindMobile)
)

// keyOf is the member key a test names by label.
func keyOf(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte(label))
	return ed25519.NewKeyFromSeed(seed[:])
}

// idAs is the id keyOf(label) makes for a device of kind.
func idAs(label string, kind member.Kind) string {
	return member.ID(kind, keyOf(label).Public().(ed25519.PublicKey))
}

// identityAs is keyOf(label) as the member key of a device of kind.
func identityAs(label string, kind member.Kind) *member.Identity {
	id, err := member.FromSeed(kind, keyOf(label).Seed())
	if err != nil {
		panic(err)
	}
	return &id
}

// signedFor is call to target as requestID, signed by key in whatever name
// the call gives, the way a device that holds the words could sign it. A nil
// key leaves it unsigned.
func signedFor(key ed25519.PrivateKey, requestID, target string, call relay.ProxyCall) relay.ProxyCall {
	call.ID, call.Sent = requestID, time.Now().Unix()
	if key != nil {
		call.Key = key.Public().(ed25519.PublicKey)
		call.Sig = ed25519.Sign(key, relay.CallMessage(federation.Signing, target, call))
	}
	return call
}

func TestAMemberNeverReachesTheSignIn(t *testing.T) {
	t.Parallel()
	a, _, _, member, _ := groupServer(t)
	if status, body := member(http.MethodPut, "/api/signin/v1/me/password", `{"next":"set by a member"}`); status != http.StatusNotFound {
		t.Errorf("a member setting the first password = %d (%s), want 404", status, body)
	}
	if closed(a) {
		t.Error("a member of the group gave the instance its first password")
	}
	if status, _ := member(http.MethodGet, "/api/signin/v1/options", ""); status != http.StatusNotFound {
		t.Errorf("a member reading the sign-in = %d, want 404", status)
	}
}

// TestNamingItselfWithoutAKeyDoesNotMakeAnApprovedInstance plays the whole
// attack: whoever holds the words names a fresh id without a key, then signs
// as an instance under it, and tries to take a phone out and make this
// instance leave its group.
func TestNamingItselfWithoutAKeyDoesNotMakeAnApprovedInstance(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	const secret = "abababababababababababababababab"
	if err := a.Accounts.Set(federation.SeedAccount, secret); err != nil {
		t.Fatal(err)
	}
	if err := a.Federation.SetJoined(time.Now()); err != nil {
		t.Fatal(err)
	}
	phone := signedMember(t, a, "phone-mine", member.KindMobile)
	evilID := idAs("evil", member.KindInstance)
	if status, body := deviceAs(t, a, evilID, "", nil)(http.MethodGet, "/api/tasks"); status != http.StatusForbidden || refusalCode(body) != "memberUnsigned" {
		t.Errorf("the unsigned call naming a fresh id = %d (%s), want 403 memberUnsigned", status, body)
	}
	evil := deviceAs(t, a, evilID, member.KindInstance, keyOf("evil"))
	if status, body := evil(http.MethodGet, "/api/tasks"); status != http.StatusForbidden || refusalCode(body) != "memberPending" {
		t.Errorf("its signed call as an instance = %d (%s), want 403 memberPending", status, body)
	}
	if status, body := evil(http.MethodDelete, "/api/connect/apps/"+phoneMine); status != http.StatusForbidden {
		t.Errorf("it removing a phone = %d (%s), want 403", status, body)
	}
	self := groupID(a)
	if status, body := evil(http.MethodDelete, "/api/connect/members/"+self); status != http.StatusForbidden {
		t.Errorf("it taking this instance out = %d (%s), want 403", status, body)
	}
	time.Sleep(100 * time.Millisecond)
	if got, _ := a.Accounts.Get(federation.SeedAccount); got != secret {
		t.Fatal("the instance left its group on the word of a device nobody approved")
	}
	if status, _ := phone(http.MethodGet, "/api/tasks"); status != http.StatusOK {
		t.Errorf("the approved phone afterwards = %d, want 200", status)
	}
}

func TestOnlyTheOwnerOrAnApprovedInstanceTakesAPhoneOut(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	if err := a.Federation.SetJoined(time.Now()); err != nil {
		t.Fatal(err)
	}
	phone := signedMember(t, a, "phone-mine", member.KindMobile)
	unsigned := deviceAs(t, a, "phone-other", "", nil)
	if status, body := unsigned(http.MethodDelete, "/api/connect/apps/"+phoneOther); status != http.StatusForbidden || refusalCode(body) != "memberUnsigned" {
		t.Errorf("an unsigned member removing a phone = %d (%s), want 403 memberUnsigned", status, body)
	}
	if status, body := phone(http.MethodDelete, "/api/connect/apps/"+phoneOther); status != http.StatusForbidden || refusalCode(body) != "decisionNotFromInstance" {
		t.Errorf("an approved phone removing a phone = %d (%s), want 403 decisionNotFromInstance", status, body)
	}
	if removedHere(t, a, phoneOther) {
		t.Fatal("a phone or an unsigned member took a phone out of the group")
	}

	instance := signedMember(t, a, "instance-b", member.KindInstance)
	if status, body := instance(http.MethodDelete, "/api/connect/apps/"+phoneOther); status != http.StatusNoContent {
		t.Fatalf("an approved instance passing a removal on = %d (%s), want 204", status, body)
	}
	if !removedHere(t, a, phoneOther) {
		t.Fatal("the removal an approved instance passed on was not recorded")
	}
	if status, body := owner(http.MethodDelete, "/api/connect/apps/"+phoneMine, ""); status != http.StatusNoContent {
		t.Fatalf("the owner removing a phone = %d (%s), want 204", status, body)
	}
	if status, _ := phone(http.MethodGet, "/api/tasks"); status != http.StatusGone {
		t.Errorf("the phone the owner removed = %d, want 410", status)
	}
	if status, body := owner(http.MethodDelete, "/api/connect/apps/"+instanceB, ""); status != http.StatusConflict || refusalCode(body) != "memberIsInstance" {
		t.Errorf("the owner removing an instance as a phone = %d (%s), want 409 memberIsInstance", status, body)
	}
}

func TestOnlyAnApprovedInstanceReadsTheRoster(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	if err := a.Federation.SetJoined(time.Now()); err != nil {
		t.Fatal(err)
	}
	phone := signedMember(t, a, "phone-mine", member.KindMobile)
	if status, body := phone(http.MethodGet, "/api/group/roster"); status != http.StatusForbidden || refusalCode(body) != "rosterNotForInstance" {
		t.Errorf("a phone reading the roster = %d (%s), want 403 rosterNotForInstance", status, body)
	}
	if status, body := owner(http.MethodGet, "/api/group/roster", ""); status != http.StatusForbidden {
		t.Errorf("the owner's page reading the roster = %d (%s), want 403", status, body)
	}

	instance := signedMember(t, a, "instance-b", member.KindInstance)
	status, body := instance(http.MethodGet, "/api/group/roster")
	var r federation.LegacyRoster
	if status != http.StatusOK || json.Unmarshal(body, &r) != nil {
		t.Fatalf("an approved instance reading the roster = %d (%s), want 200 and a roster", status, body)
	}
}

func TestOnlyAnApprovedInstanceMakesThisInstanceLeaveTheGroup(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	const secret = "abababababababababababababababab"
	if err := a.Accounts.Set(federation.SeedAccount, secret); err != nil {
		t.Fatal(err)
	}
	self := groupID(a)
	phone := signedMember(t, a, "phone-mine", member.KindMobile)
	unsigned := deviceAs(t, a, "phone-other", "", nil)
	if status, body := unsigned(http.MethodDelete, "/api/connect/members/"+self); status != http.StatusForbidden || refusalCode(body) != "memberUnsigned" {
		t.Errorf("an unsigned member asking this instance to leave = %d (%s), want 403 memberUnsigned", status, body)
	}
	if status, body := phone(http.MethodDelete, "/api/connect/members/"+self); status != http.StatusForbidden || refusalCode(body) != "decisionNotFromInstance" {
		t.Errorf("an approved phone asking this instance to leave = %d (%s), want 403 decisionNotFromInstance", status, body)
	}
	if status, body := phone(http.MethodDelete, "/api/connect"); !refusedForGroup(status, body) {
		t.Errorf("a member leaving the group for this instance = %d (%s), want ownLoginNeeded", status, body)
	}
	if status, body := owner(http.MethodDelete, "/api/connect/members/"+self, ""); status != http.StatusBadRequest {
		t.Errorf("the owner removing this instance as another = %d (%s), want 400", status, body)
	}
	if got, _ := a.Accounts.Get(federation.SeedAccount); got != secret {
		t.Fatalf("the phrase is %q after those calls, want it kept", got)
	}

	instance := signedMember(t, a, "instance-b", member.KindInstance)
	if status, body := instance(http.MethodDelete, "/api/connect/members/"+self); status != http.StatusNoContent {
		t.Fatalf("an approved instance taking this one out = %d (%s), want 204", status, body)
	}
	// Leaving ends with group.json written anew, which the test waits for so
	// nothing is still writing to its folder when it is removed.
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, _ := a.Accounts.Get(federation.SeedAccount)
		if st, _ := a.Federation.Joined(false, time.Now()); got == "" && st.JoinedAt.IsZero() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the instance kept its phrase after an approved instance took it out of the group")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestARemovalThatArrivesDuringAResetDoesNotEndTheNewGroup has another
// instance take this one out while a reset holds every session change: the
// reset puts the instance in a group of its own, and the removal, which was
// meant for the old group, must not make it leave that one.
func TestARemovalThatArrivesDuringAResetDoesNotEndTheNewGroup(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	if err := a.Accounts.Set(federation.SeedAccount, "abababababababababababababababab"); err != nil {
		t.Fatal(err)
	}
	instance := signedMember(t, a, "instance-b", member.KindInstance)
	self := groupID(a)

	resetting, renew := make(chan struct{}), make(chan struct{})
	reset := make(chan error, 1)
	// A reset holds what ends KnightLoader's own ways in while it renews
	// the group, as signInEnded does.
	go func() {
		a.Ending.Lock()
		close(resetting)
		<-renew
		_, err := renewGroup(a)
		a.Ending.Unlock()
		reset <- err
	}()
	<-resetting
	if status, body := instance(http.MethodDelete, "/api/connect/members/"+self); status != http.StatusNoContent {
		t.Fatalf("the instance taking this one out = %d (%s), want 204", status, body)
	}
	time.Sleep(100 * time.Millisecond)
	if got, _ := a.Accounts.Get(federation.SeedAccount); got == "" {
		t.Error("the instance left its group while a reset was under way")
	}
	close(renew)
	if err := <-reset; err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got, _ := a.Accounts.Get(federation.SeedAccount); got == "" {
		t.Error("a removal meant for the group before the reset made the instance leave the new one")
	}
}

// TestClosingWaitsForTheLeaveOfAnInstanceTakenOut holds the leave back behind
// a reset while the app shuts down. Close waits for it, since the leave writes
// the phrase, the member key and the group file, and a closed app writes
// nothing.
func TestClosingWaitsForTheLeaveOfAnInstanceTakenOut(t *testing.T) {
	t.Parallel()
	const secret = "abababababababababababababababab"
	for _, c := range []struct {
		name    string
		takeOut func(t *testing.T, a *app.App)
	}{
		{"by an instance on an older release", func(t *testing.T, a *app.App) {
			instance := signedMember(t, a, "instance-b", member.KindInstance)
			if status, body := instance(http.MethodDelete, "/api/connect/members/"+groupID(a)); status != http.StatusNoContent {
				t.Fatalf("the instance taking this one out = %d (%s), want 204", status, body)
			}
		}},
		{"through the group", func(t *testing.T, a *app.App) {
			seed, _ := hex.DecodeString(secret)
			heard := make(chan struct{})
			// kit/group runs OnRemoved on a goroutine of its own.
			go func() {
				leaveWhenTakenOut(a, seed)()
				close(heard)
			}()
			select {
			case <-heard:
			case <-time.After(time.Second):
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, _, _, _, _ := groupServer(t)
			if err := a.Accounts.Set(federation.SeedAccount, secret); err != nil {
				t.Fatal(err)
			}
			// A reset holds what ends KnightLoader's own ways in, which the
			// leave waits for.
			a.Ending.Lock()
			c.takeOut(t, a)
			closed := make(chan struct{})
			go func() {
				a.Close()
				close(closed)
			}()
			select {
			case <-closed:
				t.Error("Close returned while the leave was still waiting for the reset")
			case <-time.After(200 * time.Millisecond):
			}
			a.Ending.Unlock()
			<-closed
			accounts := filepath.Join(a.DataDir, "accounts.json")
			before, _ := os.ReadFile(accounts)
			time.Sleep(200 * time.Millisecond)
			if after, _ := os.ReadFile(accounts); !bytes.Equal(before, after) {
				t.Error("the leave wrote accounts.json after Close returned")
			}
		})
	}
}

func TestTheOwnerTakesAnotherInstanceOutButNotAPhoneThatWay(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	if err := a.Federation.SetJoined(time.Now()); err != nil {
		t.Fatal(err)
	}
	instance := signedMember(t, a, "instance-b", member.KindInstance)
	phone := signedMember(t, a, "phone-mine", member.KindMobile)
	if status, body := owner(http.MethodDelete, "/api/connect/members/"+phoneMine, ""); status != http.StatusConflict || refusalCode(body) != "memberIsApp" {
		t.Errorf("the owner removing a phone as an instance = %d (%s), want 409 memberIsApp", status, body)
	}
	if status, body := phone(http.MethodGet, "/api/tasks"); status != http.StatusOK {
		t.Errorf("the phone after the refused removal = %d (%s), want 200", status, body)
	}
	if status, body := owner(http.MethodDelete, "/api/connect/members/"+instanceB, ""); status != http.StatusNoContent {
		t.Fatalf("the owner removing another instance = %d (%s), want 204", status, body)
	}
	if status, body := instance(http.MethodGet, "/api/tasks"); status != http.StatusGone {
		t.Errorf("the removed instance's key = %d (%s), want 410", status, body)
	}
}

// TestAMemberSeesNoCredentialsInWhatItReads plants a password of every kind a
// task or a peer carries, in links that name a file and in links that name
// none, whose address is then the task's name, and in a failure. It checks that
// the owner reads each of them somewhere, and then reads every route the group
// may GET, and the answer to adding links, as a member.
func TestAMemberSeesNoCredentialsInWhatItReads(t *testing.T) {
	t.Parallel()
	a, _, _, member, owner := groupServer(t, &core.Task{
		ID:          "failed",
		URL:         "https://host.example/?passkey=FAILEDLEAK",
		Name:        "https://host.example/?passkey=FAILEDLEAK",
		Status:      core.StatusError,
		Enabled:     true,
		CreatedAt:   time.Now(),
		Error:       `Get "https://u:ERRORLEAK@host.example/?apikey=ERRORKEYLEAK": dial tcp: connection refused`,
		ErrorParams: map[string]string{"url": "https://host.example/?auth=PARAMLEAK"},
	})
	torrent := func(hash string) string {
		return "magnet:?xt=urn:btih:" + strings.Repeat(hash, 40) + "&dn=film&tr=https%3A%2F%2Ftracker.example%2FPASSKEYLEAK%2Fannounce"
	}
	links := func(who string) []string {
		return []string{
			"https://user:s3cr'et@host.example/" + who + ".zip?id=7&passkey=QUERYLEAK",
			"https://host.example/?who=" + who + "&passkey=NOFILELEAK",
			"https://user:NOFILEPW@" + who + ".host.example/",
		}
	}
	created, err := a.AddLinksWithOptions(append(links("staged"), torrent("0")), "Batch", app.OriginPaste, app.LinkBatchOptions{
		Password:         "ARCHIVELEAK",
		DownloadPassword: "DOWNLOADLEAK",
		Source:           "https://reader:SOURCELEAK@page.example/thread",
	})
	if err != nil || len(created) != 4 {
		t.Fatalf("staging the links: %v, %d tasks", err, len(created))
	}
	leaks := []string{
		"s3cr", "QUERYLEAK", "NOFILELEAK", "NOFILEPW", "FAILEDLEAK", "ERRORLEAK", "ERRORKEYLEAK", "PARAMLEAK",
		"PASSKEYLEAK", "ARCHIVELEAK", "DOWNLOADLEAK", "SOURCELEAK",
	}
	id := created[0].ID

	// Each caller adds links of its own, or the second would only add
	// duplicates and get an empty answer.
	read := func(call func(method, path, body string) (int, []byte), who, hash string) map[string]string {
		out := map[string]string{}
		for pattern := range groupRoutes {
			method, path := requestPath(pattern)
			if method != http.MethodGet {
				continue
			}
			path = strings.ReplaceAll(path, "abc", id)
			_, body := call(method, path, "")
			out[pattern] = string(body)
		}
		add, _ := json.Marshal(map[string]string{"links": strings.Join(append(links(who), torrent(hash)), "\n"), "password": "ARCHIVELEAK"})
		_, body := call(http.MethodPost, "/api/links", string(add))
		out["POST /api/links"] = string(body)
		return out
	}

	seen := map[string]bool{}
	for _, body := range read(owner, "owner", "a") {
		for _, leak := range leaks {
			seen[leak] = seen[leak] || strings.Contains(body, leak)
		}
	}
	for _, leak := range leaks {
		if !seen[leak] {
			t.Fatalf("the owner does not read %q anywhere, so this test proves nothing", leak)
		}
	}
	answers := read(member, "member", "b")
	for route, body := range answers {
		for _, leak := range leaks {
			if strings.Contains(body, leak) {
				t.Errorf("%s answered a member with %q", route, leak)
			}
		}
	}
	if added := answers["POST /api/links"]; !strings.Contains(added, "member.host.example") {
		t.Errorf("adding links as a member answered %s, want the new tasks", added)
	}

	var tasks []core.Task
	_, body := member(http.MethodGet, "/api/tasks", "")
	if err := json.Unmarshal(body, &tasks); err != nil || len(tasks) == 0 {
		t.Fatalf("GET /api/tasks for a member = %s", body)
	}
	if !bytes.Contains(body, []byte("host.example/staged.zip")) || !bytes.Contains(body, []byte("https://tracker.example")) ||
		!bytes.Contains(body, []byte("https://staged.host.example/")) {
		t.Errorf("the redacted list lost what names the file, the host or the tracker: %s", body)
	}
}

func TestAMemberReadsTheSpeedHistory(t *testing.T) {
	t.Parallel()
	_, _, _, member, _ := groupServer(t)
	code, body := member(http.MethodGet, "/api/stats/speed", "")
	if code != http.StatusOK {
		t.Fatalf("GET /api/stats/speed answered a member %d (%s)", code, body)
	}
	var got struct {
		Recent []int64 `json:"recent"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("the speed history a member reads does not decode: %v (%s)", err, body)
	}
}

// listedGroup is a group whose members are what it holds, and which nobody
// in it answers.
type listedGroup []group.Member

func (l listedGroup) Members() []group.Member { return l }
func (listedGroup) RelayConnected() bool      { return true }
func (listedGroup) Close() error              { return nil }
func (listedGroup) Call(context.Context, string, string, string, []byte) (int, []byte, error) {
	return http.StatusNotFound, nil, nil
}

// readAsPhone reads path from a as an approved phone of its group reads it.
func readAsPhone(t *testing.T, a *app.App, path string, out any) {
	t.Helper()
	w := httptest.NewRecorder()
	a.SelfServeHandler().ServeHTTP(w, groupCall(http.MethodGet, path, ""))
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s answered a member %d (%s)", path, w.Code, w.Body.Bytes())
	}
	if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
		t.Fatalf("the answer to %s does not decode: %v (%s)", path, err, w.Body.Bytes())
	}
}

func TestAMemberListsThePhonesAndBrowsersOfTheGroup(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	browser := idAs("browser-mine", member.KindExtension)
	seen := time.Now().Add(-time.Hour)
	a.Federation.SetGroup(listedGroup{
		{ID: phoneMine, Kind: member.KindMobile, Name: "Pixel 8", State: group.StateApproved, Relay: true},
		{ID: browser, Kind: member.KindExtension, Name: "Firefox", State: group.StateApproved, LastSeen: seen},
		{ID: phoneOther, Kind: member.KindMobile, Name: "Old phone", State: group.StatePending, Relay: true},
		{ID: instanceB, Kind: member.KindInstance, Name: "Bottich", State: group.StateApproved, Relay: true},
	})
	var got struct {
		Apps []map[string]any `json:"apps"`
	}
	readAsPhone(t, a, "/api/group/apps", &got)
	if len(got.Apps) != 3 {
		t.Fatalf("apps = %v, want the two phones and the extension", got.Apps)
	}
	byID := map[string]map[string]any{}
	for _, entry := range got.Apps {
		keys := make([]string, 0, len(entry))
		for k := range entry {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if want := []string{"approved", "connected", "deployment", "id", "lastSeen", "name"}; !slices.Equal(keys, want) {
			t.Errorf("an entry carries %v, want exactly %v", keys, want)
		}
		id, _ := entry["id"].(string)
		byID[id] = entry
	}
	if p := byID[phoneMine]; p == nil || p["connected"] != true || p["approved"] != true || p["deployment"] != string(member.KindMobile) {
		t.Errorf("the phone = %v, want it connected and approved", p)
	}
	if p := byID[phoneOther]; p == nil || p["approved"] != false {
		t.Errorf("the phone that waits = %v, want it listed and not approved", p)
	}
	if b := byID[browser]; b == nil || b["connected"] != false || b["approved"] != true || b["deployment"] != string(member.KindExtension) {
		t.Errorf("the extension = %v, want it approved and not connected", b)
	}
	if at, _ := byID[browser]["lastSeen"].(float64); int64(at) != seen.Unix() {
		t.Errorf("the extension was last seen at %v, want %d", byID[browser]["lastSeen"], seen.Unix())
	}
	if first, _ := got.Apps[len(got.Apps)-1]["id"].(string); first != browser {
		t.Errorf("apps = %v, want the connected ones first", got.Apps)
	}
}

// A phone names its version and whether it shows a Turnstile on every call,
// and its row says what to update to while it is older than the server needs.
func TestAPhoneRowNamesTheVersionToUpdateTo(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	caller := idAs("phone-member", member.KindMobile)
	a.Federation.SetGroup(listedGroup{
		{ID: caller, Kind: member.KindMobile, Name: "Pixel 8", State: group.StateApproved, Relay: true},
	})
	// Read as the owner's page reads it, since a read as the phone is a call
	// of its own.
	row := func() map[string]any {
		w := httptest.NewRecorder()
		a.SelfServeHandler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/group/apps", nil))
		var got struct {
			Apps []map[string]any `json:"apps"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Apps) != 1 {
			t.Fatalf("GET /api/group/apps answered %d %s", w.Code, w.Body.Bytes())
		}
		return got.Apps[0]
	}

	var tasks any
	readAsPhone(t, a, "/api/tasks?appVersion=2.9.10", &tasks)
	if r := row(); r["version"] != "2.9.10" || r["update"] != app.MinPhoneApp {
		t.Errorf("the row of a 2.9.10 phone = %v, want its version and %s to update to", r, app.MinPhoneApp)
	}

	readAsPhone(t, a, "/api/tasks?appVersion="+app.MinPhoneApp+"&appSystem=Android+16&appCan=turnstile", &tasks)
	if r := row(); r["version"] != app.MinPhoneApp || r["update"] != nil {
		t.Errorf("the row of a current phone = %v, want no update", r)
	}
	if r := row(); r["system"] != "Android 16" {
		t.Errorf("the row of a phone on Android 16 = %v, want its system", r)
	}
	if seen, ok := a.AppSeen(caller); !ok || !seen.Turnstile {
		t.Errorf("the phone's Turnstile was not kept: %+v", seen)
	}

	readAsPhone(t, a, "/api/tasks", &tasks)
	if r := row(); r["version"] != nil || r["update"] != app.MinPhoneApp {
		t.Errorf("the row of a phone that names no version = %v, want %s to update to", r, app.MinPhoneApp)
	}
}

// rosterOf is what GET /api/group/apps tells a member about the instances of
// the group.
type rosterOf struct {
	Members []groupMember `json:"members"`
	Away    []awayMember  `json:"away"`
}

func TestAMemberHearsOfADesktopAppOfTheGroupThatWasClosed(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	desktop := idAs("zathallia", member.KindInstance)
	open := group.Member{ID: desktop, Kind: member.KindInstance, Name: "Zathallia", Deployment: "desktop", State: group.StateApproved, Relay: true}
	a.Federation.SetGroup(listedGroup{open})
	var got rosterOf
	readAsPhone(t, a, "/api/group/apps", &got)
	if len(got.Members) != 1 || got.Members[0].ID != desktop || !got.Members[0].Relay || len(got.Away) != 0 {
		t.Fatalf("while the desktop app is open: %+v, want it a member and nothing away", got)
	}

	closed := open
	closed.Relay, closed.LastSeen = false, time.Now().Add(-time.Hour)
	a.Federation.SetGroup(listedGroup{closed})
	got = rosterOf{}
	readAsPhone(t, a, "/api/group/apps", &got)
	if len(got.Members) != 0 || len(got.Away) != 1 || got.Away[0].ID != desktop || got.Away[0].Name != "Zathallia" ||
		got.Away[0].Deployment != "desktop" || got.Away[0].LastSeen != closed.LastSeen.Unix() {
		t.Fatalf("after it was closed: %+v, want the desktop app away", got)
	}

	waiting := closed
	waiting.State = group.StatePending
	a.Federation.SetGroup(listedGroup{waiting})
	got = rosterOf{}
	readAsPhone(t, a, "/api/group/apps", &got)
	if len(got.Away) != 0 {
		t.Fatalf("away = %+v, want no card for an instance nobody approved", got.Away)
	}
}

func TestAMemberHearsOfAnInstanceThisOneReachesOnlyOnItsNetwork(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	nas := idAs("nas", member.KindInstance)
	a.Federation.SetGroup(listedGroup{{ID: nas, Kind: member.KindInstance, Name: "NAS", Deployment: "container", State: group.StateApproved, Direct: true}})
	var got rosterOf
	readAsPhone(t, a, "/api/group/apps", &got)
	if len(got.Members) != 1 || got.Members[0].ID != nas || got.Members[0].Name != "NAS" || got.Members[0].Deployment != "container" ||
		!got.Members[0].Direct || got.Members[0].Relay {
		t.Fatalf("members = %+v, want the instance on this network", got.Members)
	}
	if len(got.Away) != 0 {
		t.Fatalf("away = %+v, want none while it is reachable", got.Away)
	}
}

// removedHere reports whether a's group took member id out.
func removedHere(t *testing.T, a *app.App, id string) bool {
	t.Helper()
	_, gone := groupOf(t, a).Roster().Removed[id]
	return gone
}

func TestAMemberAnswersAConflictAnyWay(t *testing.T) {
	t.Parallel()
	_, _, _, member, _ := groupServer(t)

	for _, keep := range []string{"existing", "new", "both"} {
		status, body := member(http.MethodPost, "/api/tasks/x/conflict", `{"keep":"`+keep+`"}`)
		if status != http.StatusConflict {
			t.Errorf("a member keeping %s = %d (%s), want it to reach the task, which is not waiting", keep, status, body)
		}
	}
}
