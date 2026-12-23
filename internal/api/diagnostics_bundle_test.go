package api

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/feed"
	"github.com/junkerderprovinz/knightloader/internal/logring"
	"github.com/junkerderprovinz/knightloader/internal/proxycfg"
	"github.com/junkerderprovinz/knightloader/internal/reconnect"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
)

func init() {
	diagCPUWindow = 100 * time.Millisecond
}

// bundleMember is one file of the zip as a person reads it: a profile is
// gzipped, so it is unpacked before it is searched.
type bundleMember struct {
	name, body string
}

// fetchBundle downloads the bundle as cookie and opens it, in the order the
// zip holds its members.
func fetchBundle(t *testing.T, base, cookie string) []bundleMember {
	t.Helper()
	code, raw := call(t, cookie, http.MethodGet, base+"/api/diagnostics/bundle", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/diagnostics/bundle answered %d: %s", code, raw)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("the bundle is not a zip: %v", err)
	}
	out := make([]bundleMember, 0, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f.Name, ".pprof") {
			gz, err := gzip.NewReader(bytes.NewReader(b))
			if err != nil {
				t.Fatalf("%s is not gzipped: %v", f.Name, err)
			}
			if b, err = io.ReadAll(gz); err != nil {
				t.Fatalf("unpack %s: %v", f.Name, err)
			}
		}
		out = append(out, bundleMember{name: f.Name, body: string(b)})
	}
	return out
}

func membersByName(members []bundleMember) map[string]string {
	out := make(map[string]string, len(members))
	for _, m := range members {
		out[m.name] = m.body
	}
	return out
}

func TestTheBundleCarriesNoPlantedSecret(t *testing.T) {
	key, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.NewWithKey(t.TempDir(), key)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	srv := httptest.NewServer(Handler(a))
	t.Cleanup(srv.Close)

	const (
		password     = "PLANTED-LOGIN-PASSWORD"
		routerPass   = "PLANTED-ROUTER-PASSWORD"
		proxyPass    = "PLANTED-PROXY-PASSWORD"
		feedKey      = "PLANTED-FEED-KEY"
		archivePass  = "PLANTED-ARCHIVE-PASSWORD"
		hosterUser   = "PLANTED-HOSTER-USER"
		hosterPass   = "PLANTED-HOSTER-PASSWORD"
		debridKey    = "PLANTED-DEBRID-KEY"
		loginUser    = "PLANTED-LOGIN-USER"
		loginPass    = "PLANTED-LOGIN-PASS"
		cookie       = "PLANTED-COOKIE"
		headerCookie = "PLANTED-HEADER-COOKIE"
		envValue     = "PLANTED-ENV-VALUE"
		loggedPass   = "PLANTED-LOGGED-PASSWORD"
		loggedKey    = "PLANTED-LOGGED-KEY"
	)
	withSecrets := settingsWith(func(s *settings.Settings) {
		s.Reconnect = reconnect.Config{
			Method:   reconnect.MethodHTTP,
			Username: "admin",
			Password: routerPass,
			Requests: []reconnect.Request{{
				URL:     "http://192.0.2.1/reboot",
				Headers: map[string]string{"Cookie": "sid=" + cookie},
			}},
			CheckURL: "http://192.0.2.9/ip",
		}
		s.Feeds = []feed.Subscription{{URL: "https://indexer.example/api?t=search&apikey=" + feedKey}}
		s.ArchivePasswords = []string{archivePass}
		s.Connections = []proxycfg.Entry{{
			Kind: proxycfg.KindHTTP, Host: "proxy.lan", Port: 8080,
			Username: "u", Password: proxyPass, Enabled: true,
		}}
	})
	if code, _, msg := putSettings(t, srv.URL, withSecrets); code != http.StatusOK {
		t.Fatalf("PUT /api/settings answered %d: %s", code, msg)
	}
	// After the settings, which would put the instance back on the project
	// relay.
	ownRelay(t, a, srv.URL)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/hostheaders", map[string]any{
		"id": "forum", "origin": "https://forum.example",
		"headers": []map[string]string{{"name": "Cookie", "value": "sid=" + headerCookie}},
	}); code/100 != 2 {
		t.Fatalf("storing the header profile answered %d: %s", code, raw)
	}
	if err := a.SetAccountCredential("linksnappy", "", accounts.Credential{Username: hosterUser, Password: hosterPass}); err != nil {
		t.Fatal(err)
	}
	if err := a.SetAccountCredential("realdebrid", "", accounts.Credential{APIKey: debridKey}); err != nil {
		t.Fatal(err)
	}

	if err := a.SetHosterLogin("rapidgator.net", loginUser, loginPass); err != nil {
		t.Fatal(err)
	}

	session := setPassword(t, a, password)
	pairing := activate(t, session, srv.URL)
	// The pairing moves into the fortress, so its secret is read before.
	pairingSecret := hex.EncodeToString(groupSecret(a))
	identity := memberKey(a)
	if identity == nil || pairingSecret == "" {
		t.Fatal("no member key or pairing secret after pairing")
	}
	_, fortressWords := newWords(t)
	if code, raw := call(t, session, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": fortressWords}); code != http.StatusOK {
		t.Fatalf("joining the fortress answered %d: %s", code, raw)
	}
	_, tokenSecret, err := scopedToken(a, "assistant", []apitoken.Scope{apitoken.ScopeAdmin})
	if err != nil {
		t.Fatal(err)
	}
	_, plainToken, err := a.APITokens.Create("script")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(appkey.EnvVar, key.Hex())
	t.Setenv("KL_PLANTED_TOKEN", envValue)
	log.Printf("feed: fetching https://admin:%s@indexer.example/api?apikey=%s failed", loggedPass, loggedKey)

	members := fetchBundle(t, srv.URL, session)
	planted := []string{
		key.Hex(), password, "$argon2id$", routerPass, proxyPass, feedKey, archivePass,
		hosterUser, hosterPass, debridKey, loginUser, loginPass, cookie, headerCookie, envValue, loggedPass, loggedKey,
		pairing, fortressWords, tokenSecret, plainToken,
		hex.EncodeToString(identity.Seed()), pairingSecret, hex.EncodeToString(fortressSecret(a)),
	}
	for _, m := range members {
		for _, s := range planted {
			if strings.Contains(m.body, s) {
				t.Errorf("%s carries the planted %q", m.name, s)
			}
		}
	}

	// The bundle has to see what it hides, or this test is green because the
	// members are empty.
	byName := membersByName(members)
	for member, want := range map[string]string{
		"process.json":  "KL_PLANTED_TOKEN",
		"log.txt":       "indexer.example",
		"settings.json": "192.0.2.1",
		"manifest.json": `"mcp"`,
	} {
		if !strings.Contains(byName[member], want) {
			t.Errorf("%s does not carry %q, so it proves nothing: %s", member, want, byName[member])
		}
	}
	var state struct {
		Fortress struct {
			Joined bool `json:"joined"`
		} `json:"fortress"`
		Accounts []struct {
			Service string `json:"service"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(byName["state.json"]), &state); err != nil {
		t.Fatalf("state.json: %v", err)
	}
	if !state.Fortress.Joined || len(state.Accounts) < 2 {
		t.Errorf("state.json does not show the fortress and both accounts: %s", byName["state.json"])
	}
}

// diagMemberOrder is the bundle as the manifest documents it.
var diagMemberOrder = []string{
	"summary.md", "manifest.json", "system.json", "process.json", "cpu.pprof", "cpu-top.txt",
	"goroutines.txt", "heap.txt", "tools.json", "state.json", "startup.json", "settings.json",
	"storage.json", "ownership.json", "log.txt",
}

func TestTheBundleHoldsItsMembersInTheDocumentedOrder(t *testing.T) {
	srv, _ := testServer(t)
	t.Cleanup(srv.Close)
	members := fetchBundle(t, srv.URL, "")
	names := make([]string, 0, len(members))
	for _, m := range members {
		names = append(names, m.name)
	}
	if !slices.Equal(names, diagMemberOrder) {
		t.Fatalf("the bundle holds %v, want %v", names, diagMemberOrder)
	}

	var manifest struct {
		Product   string   `json:"product"`
		Redacted  bool     `json:"redacted"`
		RemovedOn []string `json:"removedOnPurpose"`
		Files     []struct {
			Name  string `json:"name"`
			About string `json:"about"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(members[1].body), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Product != "KnightLoader" || !manifest.Redacted {
		t.Errorf("the manifest reads %+v", manifest)
	}
	listed := make([]string, 0, len(manifest.Files))
	for _, f := range manifest.Files {
		if strings.TrimSpace(f.About) == "" {
			t.Errorf("the manifest says nothing about %s", f.Name)
		}
		listed = append(listed, f.Name)
	}
	if !slices.Equal(listed, names) {
		t.Errorf("the manifest lists %v, the bundle holds %v", listed, names)
	}
	for _, want := range []string{"the pairing and fortress phrases, member keys and names", "the values of environment variables, KL_APP_KEY among them"} {
		if !slices.Contains(manifest.RemovedOn, want) {
			t.Errorf("removedOnPurpose does not say %q: %v", want, manifest.RemovedOn)
		}
	}
}

// The summary is what a person pastes into the issue, so it says the figures
// a first answer asks for.
func TestTheBundleOpensWithASummaryToPaste(t *testing.T) {
	srv, _ := testServer(t)
	t.Cleanup(srv.Close)
	summary := fetchBundle(t, srv.URL, "")[0].body
	for _, want := range []string{"## KnightLoader diagnostics", "Uptime", "CPU", "Memory", "Goroutines", "Downloads", "What looks wrong"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary.md does not say %q:\n%s", want, summary)
		}
	}
}

func TestTheBundleNamesEnvironmentVariablesWithoutTheirValues(t *testing.T) {
	t.Setenv("KL_DIAG_PROBE", "value-that-stays-at-home")
	srv, _ := testServer(t)
	t.Cleanup(srv.Close)
	members := fetchBundle(t, srv.URL, "")
	if !strings.Contains(membersByName(members)["process.json"], "KL_DIAG_PROBE") {
		t.Fatal("process.json does not name the variable")
	}
	for _, m := range members {
		if strings.Contains(m.body, "value-that-stays-at-home") {
			t.Errorf("%s carries the value of an environment variable", m.name)
		}
	}
}

// spinUntil keeps a CPU busy, so the profile has something to find.
func spinUntil(stop <-chan struct{}) int {
	n := 0
	for {
		select {
		case <-stop:
			return n
		default:
			n++
		}
	}
}

func TestTheBundleCarriesWhatTheProcessSpendsItsTimeOn(t *testing.T) {
	srv, _ := testServer(t)
	t.Cleanup(srv.Close)
	stop := make(chan struct{})
	go spinUntil(stop)
	members := membersByName(fetchBundle(t, srv.URL, ""))
	close(stop)
	if !strings.Contains(members["cpu-top.txt"], "spinUntil") {
		t.Errorf("cpu-top.txt does not name the busy function: %s", members["cpu-top.txt"])
	}
	for member, want := range map[string]string{
		"cpu-top.txt":    "flat",
		"goroutines.txt": "goroutine profile: total",
		"heap.txt":       "heap profile",
		"process.json":   `"gomaxprocs"`,
		"system.json":    `"interfaces"`,
		"tools.json":     `"ytdlp"`,
		"state.json":     `"lan"`,
		"settings.json":  `"archivePasswordCount"`,
		"storage.json":   `"storeBytes"`,
		"ownership.json": `"ownership"`,
	} {
		if !strings.Contains(members[member], want) {
			t.Errorf("%s does not carry %s: %s", member, want, members[member])
		}
	}
}

func TestTheBundleShipsNoDataFolder(t *testing.T) {
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	for _, m := range fetchBundle(t, srv.URL, "") {
		for _, spelling := range spellingsInJSON(t, a.DataDir) {
			if strings.Contains(m.body, spelling) {
				t.Errorf("%s carries the data folder as %q", m.name, spelling)
			}
		}
	}
}

func TestTheBundleCarriesEveryLineTheRingKeeps(t *testing.T) {
	srv, _ := testServer(t)
	t.Cleanup(srv.Close)
	filler := strings.Repeat("x", 4096)
	for i := range logring.Capacity + 100 {
		log.Printf("ring line %04d %s", i, filler)
	}
	oldest := logring.Lines()[0]
	for _, m := range fetchBundle(t, srv.URL, "") {
		if m.name != "log.txt" {
			continue
		}
		if !strings.Contains(m.body, oldest[:40]) {
			t.Errorf("log.txt lost the oldest kept line %q", oldest[:40])
		}
		if strings.Contains(m.body, "older output dropped") {
			t.Error("log.txt was cut short")
		}
		return
	}
	t.Fatal("the bundle has no log.txt")
}

func TestTheBundleGoesToAPairedPhoneAlone(t *testing.T) {
	gate, reached := gateOnly(t, testApp(t))
	const path = "/api/diagnostics/bundle"
	w := httptest.NewRecorder()
	gate.ServeHTTP(w, groupCall(http.MethodGet, path, ""))
	if w.Code != http.StatusNoContent {
		t.Errorf("a paired phone got %d (%s), want the bundle", w.Code, w.Body)
	}
	instance := httptest.NewRequest(http.MethodGet, path, nil)
	instance.Host = "127.0.0.1:8080"
	c := group.Caller{ID: idAs("office", member.KindInstance), Kind: member.KindInstance}
	w = httptest.NewRecorder()
	gate.ServeHTTP(w, instance.WithContext(context.WithValue(instance.Context(), memberCallKey{}, c)))
	if !refusedForGroup(w.Code, w.Body.Bytes()) {
		t.Errorf("another instance of the group got %d (%s), want 403 with ownLoginNeeded", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	gate.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("a visitor without a session got %d, want 401", w.Code)
	}
	if *reached != 1 {
		t.Errorf("%d calls reached the route, want the phone's alone", *reached)
	}
}

func TestAPublicAddressIsHidden(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.10.10/24": "192.168.10.10/24",
		"172.17.0.3/16":    "172.17.0.3/16",
		"fe80::1/64":       "fe80::1/64",
		"fd00::5/64":       "fd00::5/64",
		"203.0.113.7/24":   "public IPv4/24",
		"2001:db8::7/64":   "public IPv6/64",
	} {
		if got := shownAddress(in); got != want {
			t.Errorf("shownAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTheTopListCountsFlatAndCumulativeTime(t *testing.T) {
	top := topFunctions([]profileSample{
		{stack: []string{"main.spin", "main.run"}, nanos: 300},
		{stack: []string{"main.spin", "main.run"}, nanos: 100},
		{stack: []string{"runtime.gcBgMarkWorker"}, nanos: 100},
		{stack: []string{"main.run"}, nanos: 0},
	}, 30)
	if len(top) != 3 || top[0].name != "main.spin" || top[0].flat != 400 || top[0].cum != 400 {
		t.Fatalf("top = %+v, want main.spin first with 400 flat", top)
	}
	var run topFunc
	for _, f := range top {
		if f.name == "main.run" {
			run = f
		}
	}
	if run.flat != 0 || run.cum != 400 {
		t.Errorf("main.run = %+v, want 0 flat and 400 cumulative", run)
	}
}

func TestTheProcessFileReadsTheKernelsCounters(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no /proc on this system")
	}
	p := readProcSelf()
	if p.threads == 0 || p.rssBytes == 0 {
		t.Errorf("readProcSelf = %+v, want threads and resident memory", p)
	}
}

func TestTheBundleNamesTheChildThatUsesTheCPU(t *testing.T) {
	dir := t.TempDir()
	was := procDir
	procDir = dir
	t.Cleanup(func() { procDir = was })
	me := os.Getpid()
	write := func(pid, parent int, name string, user, system int) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, strconv.Itoa(pid)), 0o700); err != nil {
			t.Fatal(err)
		}
		stat := fmt.Sprintf("%d (%s) S %d 1 1 0 -1 0 0 0 0 0 %d %d 0 0 20 0 1 0 5", pid, name, parent, user, system)
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(pid), "stat"), []byte(stat), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(me, 1, "knightloader", 50, 50)
	write(me+1, me, "qbittorrent-nox", 1000, 0)
	write(me+2, me+1, "helper (x)", 10, 0)
	write(me+3, 1, "someone else", 0, 0)
	before := readChildren()
	write(me+1, me, "qbittorrent-nox", 1700, 300)
	write(me+2, me+1, "helper (x)", 60, 0)
	write(me+3, 1, "someone else", 900, 0)
	write(me+4, me, "ffmpeg", 25, 0)

	got := childrenCPU(before, readChildren(), 5)
	want := []childCPU{
		{Name: "qbittorrent-nox", PID: me + 1, Percent: 200},
		{Name: "helper (x)", PID: me + 2, Percent: 10},
		{Name: "ffmpeg", PID: me + 4, Percent: 5},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("children = %+v, want %+v", got, want)
	}

	f := diagFacts{cpu: cpuReading{Children: got}}
	if text := f.summaryText(); !strings.Contains(text, "- Programs it started: qbittorrent-nox 200.0 %, helper (x) 10.0 %, ffmpeg 5.0 %\n") ||
		!strings.Contains(text, "- qbittorrent-nox used 200.0 % CPU while no download ran.\n") {
		t.Errorf("the summary does not name the busy child:\n%s", text)
	}
}

func TestAHomeFolderIsMaskedInAPath(t *testing.T) {
	home := string(os.PathSeparator) + "home" + string(os.PathSeparator) + "knight"
	m := pathMask{home: home, data: home + string(os.PathSeparator) + ".knightloader"}
	for in, want := range map[string]string{
		home + string(os.PathSeparator) + ".knightloader" + string(os.PathSeparator) + "yt-dlp": "<data>" + string(os.PathSeparator) + "yt-dlp",
		home + string(os.PathSeparator) + "Downloads":                                           "~" + string(os.PathSeparator) + "Downloads",
		"/media/knight/USB":     "/media/<user>/USB",
		"/run/media/knight/USB": "/run/media/<user>/USB",
		"/downloads":            "/downloads",
	} {
		if got := m.apply(in); got != want {
			t.Errorf("mask(%q) = %q, want %q", in, got, want)
		}
	}
}
