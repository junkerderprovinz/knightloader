package kvs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// testSite is a KVS site served by the test server, whose links name it by
// its address.
var testSite = &Site{Domains: []string{"127.0.0.1"}}

const videoBody = "not really a video"

// playlist makes a video path of the server answer with an HLS playlist.
const playlist = -1

// server serves the pages in testdata as a KVS site would, and the videos
// behind get_file. A video path in refuse answers with that status.
type server struct {
	*httptest.Server
	mu      sync.Mutex
	refuse  map[string]int
	asked   []string
	referer map[string]string
	// cdn sends get_file on to a download server of the site's own.
	cdn bool
}

func newServer(t *testing.T) *server {
	t.Helper()
	s := &server{refuse: map[string]int{}, referer: map[string]string{}}
	pages := map[string]string{
		"/videos/42/sample-clip/":  "video.html",
		"/embed/7/":                "embed.html",
		"/videos/8/another-clip/":  "page-with-embed.html",
		"/videos/9/plain-player/":  "sources.html",
		"/videos/1/removed-clip/":  "gone.html",
		"/videos/2/private-clip/":  "private.html",
		"/videos/11/streamed-clip": "hls.html",
		"/videos/12/linked-clip/":  "links.html",
		"/videos/13/relayed-clip/": "okru.html",
	}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.Method+" "+r.URL.Path)
		code := s.refuse[r.URL.Path]
		s.referer[r.URL.Path] = r.Header.Get("Referer")
		s.mu.Unlock()
		switch {
		case s.cdn && strings.HasPrefix(r.URL.Path, "/get_file/"):
			http.Redirect(w, r, "/cdn"+r.URL.RequestURI(), http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/cdn/get_file/"):
			w.Header().Set("Content-Type", "video/mp4")
			w.Write([]byte(videoBody))
		case r.URL.Path == "/videos/5/moved-clip/":
			http.Redirect(w, r, "/", http.StatusFound)
		case r.URL.Path == "/fb.do":
			s.videoHost(t, w, r)
		case strings.HasPrefix(r.URL.Path, "/get_stream/"):
			// The site's relay answers only once a browser's player has
			// handed it the links of the video host.
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			w.Write([]byte("error"))
		case strings.HasPrefix(r.URL.Path, "/okcdn/") && code != 0:
			http.Error(w, "no", code)
		case strings.HasPrefix(r.URL.Path, "/okcdn/"):
			w.Header().Set("Content-Type", "video/mp4")
			w.Write([]byte(videoBody))
		case strings.HasPrefix(r.URL.Path, "/get_file/") && code == playlist:
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			w.Write([]byte("#EXTM3U\n#EXT-X-VERSION:3\n"))
		case strings.HasPrefix(r.URL.Path, "/get_file/") && code != 0:
			http.Error(w, "no", code)
		case strings.HasPrefix(r.URL.Path, "/get_file/"):
			w.Header().Set("Content-Type", "video/mp4")
			w.Write([]byte(videoBody))
		case pages[r.URL.Path] != "":
			b, err := os.ReadFile("testdata/" + pages[r.URL.Path])
			if err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(strings.ReplaceAll(string(b), "{{site}}", s.URL)))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *server) client() *Client {
	c := NewClient([]*Site{testSite}, s.Client())
	c.videoAPI = s.URL + "/fb.do"
	return c
}

// relaySession is what the page's sealed session key opens to with its key.
const relaySession = "-s-71253yEZI1-712hI.95i38fcl64k00i9J3bdb4-bt2d2136"

// videoHost answers the video host's API for the session and videos the
// relayed page names, with the qualities in testdata/okru.json.
func (s *server) videoHost(t *testing.T, w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("method") != "video.get" || q.Get("session_key") != relaySession || q.Get("vids") != "16914660862385,16914660862386" {
		t.Errorf("the video host was asked %s", r.URL.RawQuery)
		w.Write([]byte(`{"error_code":100,"error_msg":"PARAM"}`))
		return
	}
	b, err := os.ReadFile("testdata/okru.json")
	if err != nil {
		t.Error(err)
	}
	w.Header().Set("Content-Type", "application/json;charset=utf-8")
	w.Write([]byte(strings.ReplaceAll(string(b), "{{site}}", s.URL)))
}

func (s *server) refuseVideo(path string, code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse[path] = code
}

func (s *server) refererOf(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.referer[path]
}

func (s *server) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

func unlock(t *testing.T, s *server, path string) (hoster.Link, error) {
	t.Helper()
	return s.client().Unlock(context.Background(), s.URL+path, "")
}

func TestTheBestQualityOfThePlayerIsDownloaded(t *testing.T) {
	s := newServer(t)
	l, err := unlock(t, s, "/videos/42/sample-clip/")
	if err != nil {
		t.Fatal(err)
	}
	want := s.URL + "/get_file/1/b4d0ee99b75759a6d7774c36ab1408ca/0/42/42_1080p.mp4/?v-acctoken=c"
	if l.URL != want || l.Name != "Sample clip.mp4" || l.Size != int64(len(videoBody)) {
		t.Errorf("Unlock = %+v, want %s named Sample clip.mp4", l, want)
	}
	if l.Headers["Referer"] != s.URL+"/videos/42/sample-clip/" {
		t.Errorf("the download goes without the page as its referer: %v", l.Headers)
	}
	if got := s.refererOf("/get_file/1/b4d0ee99b75759a6d7774c36ab1408ca/0/42/42_1080p.mp4/"); got != s.URL+"/videos/42/sample-clip/" {
		t.Errorf("the quality was checked with referer %q", got)
	}
}

func TestASiteBehindABrowserCheckHandsOnWhereTheVideoLinkLed(t *testing.T) {
	s := newServer(t)
	s.cdn = true
	c := NewClient([]*Site{{Domains: []string{"127.0.0.1"}, Browser: true}}, s.Client())
	l, err := c.Unlock(context.Background(), s.URL+"/videos/42/sample-clip/", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := s.URL + "/cdn/get_file/1/b4d0ee99b75759a6d7774c36ab1408ca/0/42/42_1080p.mp4/?v-acctoken=c"; l.URL != want {
		t.Errorf("handed on %s, want %s", l.URL, want)
	}
	plain, err := unlock(t, s, "/videos/42/sample-clip/")
	if err != nil || strings.Contains(plain.URL, "/cdn/") {
		t.Errorf("a site without the check handed on %s, %v", plain.URL, err)
	}
}

func TestAQualityThatDoesNotAnswerGivesWayToTheNextOne(t *testing.T) {
	s := newServer(t)
	s.refuseVideo("/get_file/1/b4d0ee99b75759a6d7774c36ab1408ca/0/42/42_1080p.mp4/", http.StatusForbidden)
	l, err := unlock(t, s, "/videos/42/sample-clip/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.URL, "42_720p.mp4") {
		t.Errorf("Unlock = %s, want the 720p video", l.URL)
	}
}

func TestAScrambledVideoLinkIsPutRightWithTheLicenceCode(t *testing.T) {
	s := newServer(t)
	s.refuseVideo("/get_file/1/b4d0ee99b75759a6d7774c36ab1408ca/0/42/42_1080p.mp4/", http.StatusNotFound)
	s.refuseVideo("/get_file/1/73673bb9751a0a0a3db24910c53c7b2a/0/42/42_720p.mp4/", http.StatusNotFound)
	l, err := unlock(t, s, "/videos/42/sample-clip/")
	if err != nil {
		t.Fatal(err)
	}
	if want := s.URL + "/get_file/1/2a925e644e4a9f1cefb7882e5de3aab4/0/42/42_480p.mp4/"; l.URL != want {
		t.Errorf("Unlock = %s, want %s", l.URL, want)
	}
}

func TestNoQualityAnsweringFailsTheDownload(t *testing.T) {
	s := newServer(t)
	for _, p := range []string{
		"/get_file/1/b4d0ee99b75759a6d7774c36ab1408ca/0/42/42_1080p.mp4/",
		"/get_file/1/73673bb9751a0a0a3db24910c53c7b2a/0/42/42_720p.mp4/",
		"/get_file/1/2a925e644e4a9f1cefb7882e5de3aab4/0/42/42_480p.mp4/",
	} {
		s.refuseVideo(p, http.StatusForbidden)
	}
	if _, err := unlock(t, s, "/videos/42/sample-clip/"); err == nil {
		t.Error("Unlock found a video none of whose qualities answered")
	}
}

func TestQualitiesThatAnswerWithPlaylistsAreLeftToAnotherBackend(t *testing.T) {
	s := newServer(t)
	for _, p := range []string{
		"/get_file/1/b4d0ee99b75759a6d7774c36ab1408ca/0/42/42_1080p.mp4/",
		"/get_file/1/73673bb9751a0a0a3db24910c53c7b2a/0/42/42_720p.mp4/",
		"/get_file/1/2a925e644e4a9f1cefb7882e5de3aab4/0/42/42_480p.mp4/",
	} {
		s.refuseVideo(p, playlist)
	}
	_, err := unlock(t, s, "/videos/42/sample-clip/")
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonUnsupportedPlayer {
		t.Fatalf("Unlock = %v, want an unsupported player", err)
	}
}

func TestUnscramblingFollowsThePlayer(t *testing.T) {
	for _, c := range []struct{ licence, link, want string }{
		{"$708561623376686", "https://example.com/get_file/1/8ca9144ebbaa3228f2465e54deeeaf97/15000/15264/15264.mp4/",
			"https://example.com/get_file/1/2a925e644e4a9f1cefb7882e5de3aab4/15000/15264/15264.mp4/"},
	} {
		if got := unscramble("function/0/"+c.link, c.licence); got != c.want {
			t.Errorf("unscramble(%s) = %s, want %s", c.link, got, c.want)
		}
	}
	if got := unscramble("https://example.com/get_file/1/abc/1.mp4/", "$1"); got != "https://example.com/get_file/1/abc/1.mp4/" {
		t.Errorf("a plain link was changed to %s", got)
	}
}

func TestAnEmbedPageGivesItsTitleAndVideo(t *testing.T) {
	s := newServer(t)
	l, err := unlock(t, s, "/embed/7/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(l.URL, "/get_file/2/0f1e2d3c4b5a69788796a5b4c3d2e1f0/0/7/7.mp4/") || l.Name != "Sample clip.mp4" {
		t.Errorf("Unlock = %+v", l)
	}
}

func TestAPageWithoutAPlayerIsReadThroughItsOwnEmbed(t *testing.T) {
	s := newServer(t)
	l, err := unlock(t, s, "/videos/8/another-clip/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(l.URL, "/7/7.mp4/") || l.Name != "Another clip.mp4" {
		t.Errorf("Unlock = %+v", l)
	}
}

func TestSourceTagsStandInForThePlayersSettings(t *testing.T) {
	s := newServer(t)
	l, err := unlock(t, s, "/videos/9/plain-player/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(l.URL, "/9_hq.mp4/") || l.Name != "Plain player & more.mp4" {
		t.Errorf("Unlock = %+v", l)
	}
}

func TestAPageWithOnlyLinksGivesTheVideoAndNotAScreenshot(t *testing.T) {
	s := newServer(t)
	l, err := unlock(t, s, "/videos/12/linked-clip/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.URL, "/12_720p.mp4/") || l.Name != "Linked clip.mp4" {
		t.Errorf("Unlock = %+v", l)
	}
}

func TestRemovedMissingAndMovedVideosAreGone(t *testing.T) {
	s := newServer(t)
	for _, p := range []string{"/videos/1/removed-clip/", "/videos/404/missing-clip/", "/videos/5/moved-clip/"} {
		if _, err := unlock(t, s, p); !hoster.IsGone(err) {
			t.Errorf("Unlock(%s) = %v, want gone", p, err)
		}
	}
}

func TestAPrivateVideoNeedsASignIn(t *testing.T) {
	s := newServer(t)
	_, err := unlock(t, s, "/videos/2/private-clip/")
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonSignInRequired {
		t.Fatalf("Unlock = %v, want a sign-in refusal", err)
	}
	if !strings.Contains(r.Msg, "private video") {
		t.Errorf("the refusal does not say why: %s", r.Msg)
	}
}

func TestAVideoOnlyStreamedInPiecesIsLeftToAnotherBackend(t *testing.T) {
	s := newServer(t)
	_, err := unlock(t, s, "/videos/11/streamed-clip")
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonUnsupportedPlayer {
		t.Fatalf("Unlock = %v, want an unsupported player", err)
	}
}

func TestInspectNamesTheVideosAndMarksTheGoneOnes(t *testing.T) {
	s := newServer(t)
	pause := InspectPause
	InspectPause = 0
	t.Cleanup(func() { InspectPause = pause })
	r := Resolver{Client: s.client()}
	got := r.Inspect(context.Background(), []string{
		s.URL + "/videos/42/sample-clip/",
		s.URL + "/videos/1/removed-clip/",
		"https://example.com/videos/42/sample-clip/",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Sample clip.mp4"},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Inspect[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	for _, req := range s.requests() {
		if strings.Contains(req, "/get_file/") {
			t.Errorf("Inspect fetched a video: %s", req)
		}
	}
}

func TestVideoLinksOfTheSitesAreClaimedAndNothingElse(t *testing.T) {
	r := Resolver{Client: NewClient(Sites, nil)}
	for _, raw := range []string{
		"https://www.boundhub.com/video/105/sample-clip/",
		"https://boundhub.com/embed/105",
		"http://www.boundhub.com/videos/105/sample-clip/?utm=x",
		"https://de.boundhub.com/video/105/sample-clip/",
		"https://4kporn.xxx/videos/1226999/professor-s-pet-project-a/",
		"https://love4porn.com/videos/309/slender-18-year-old-meets-up-with-dude-from-the-internet/",
		"https://pisshamster.com/129930-finished-and-pissed-in-her-mouth/",
		"https://www.porndos.com/video/homemade-porn-where-a-guy-fucked-his-hot-stepmom_v1/",
		"https://www.fullpornxxx.net/video/11495/stepsis-first-anal_v1/",
		"https://www.thepornbang.com/video/the-housekeeper-jwz_v1/",
	} {
		if !r.Match(raw) {
			t.Errorf("Match(%q) = false", raw)
		}
	}
	for _, raw := range []string{
		"https://www.boundhub.com/",
		"https://www.boundhub.com/categories/music/",
		"https://www.boundhub.com/videos/",
		"https://www.boundhub.com/videos/latest-updates/",
		"https://www.boundhub.com/login-required/",
		"https://www.boundhub.com/get_file/1/73673bb9751a0a0a3db24910c53c7b2a/2000/2188/2188.mp4/",
		"https://example.com/video/105/sample-clip/",
		"ftp://www.boundhub.com/video/105/sample-clip/",
		"https://pisshamster.com/latest-updates/",
	} {
		if r.Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestASiteOfItsOwnPathTakesItsVideosAndNotItsLists(t *testing.T) {
	ix := newIndex([]*Site{{Domains: []string{"example.com"}, Path: paths(`tube/videos/[\w-]+`, `[\w-]+`)}})
	for raw, want := range map[string]bool{
		"https://www.example.com/tube/videos/sample-clip/": true,
		"https://example.com/sample-clip/":                 true,
		"https://example.com/tube/videos/latest-updates/":  false,
		"https://example.com/categories/":                  false,
		"https://example.com/videos/":                      false,
	} {
		if _, s := ix.page(raw); (s != nil) != want {
			t.Errorf("page(%q) claimed = %v", raw, s != nil)
		}
	}
}

func TestTheSitesBehindABrowserCheckSayIt(t *testing.T) {
	for _, s := range Sites {
		want := slices.Contains([]string{"4kporn.xxx", "love4porn.com", "pisshamster.com"}, s.Name())
		if s.Browser != want {
			t.Errorf("%s: Browser = %v, want %v", s.Name(), s.Browser, want)
		}
	}
}

func TestEverySiteHasDomainsAndNoDomainIsClaimedTwice(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Sites {
		if len(s.Domains) == 0 {
			t.Fatalf("a site has no domain: %+v", s)
		}
		for _, d := range s.Domains {
			if seen[d] || d != strings.ToLower(d) || strings.HasPrefix(d, "www.") {
				t.Errorf("domain %q is listed twice or not written plainly", d)
			}
			seen[d] = true
		}
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	r := Resolver{Client: NewClient(Sites, nil)}
	res, err := r.Resolve(context.Background(), resolver.Request{URL: "http://www.boundhub.com/video/105/sample-clip/#top"})
	if err != nil || res.DirectURL != "https://www.boundhub.com/video/105/sample-clip/" {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

func TestTwoSpellingsOfOnePageAreOneLink(t *testing.T) {
	a, okA := Normalize("http://www.boundhub.com/video/105/sample-clip/?utm=x")
	b, okB := Normalize("https://boundhub.com/video/105/sample-clip")
	if !okA || !okB || a != b {
		t.Errorf("Normalize = %q, %q", a, b)
	}
	if _, ok := Normalize("https://example.com/video/105/sample-clip/"); ok {
		t.Error("a page of another site was claimed")
	}
}

func TestThePlayersSettingsAreReadPastScriptsAndSharingData(t *testing.T) {
	b, err := os.ReadFile("testdata/video.html")
	if err != nil {
		t.Fatal(err)
	}
	page := `<script>var share = {"video_title": "x", "video_url": "https://example.com/videos/42/x/"};</script>` + string(b)
	fv := flashvars(page)
	if fv["license_code"] != "$708561623376686" || fv["adv_pre_vast"] != "/vast/?keywords=" || fv["embed"] != "1" {
		t.Errorf("flashvars = %v", fv)
	}
}

func TestAVideoTheSiteRelaysComesFromItsVideoHost(t *testing.T) {
	s := newServer(t)
	l, err := unlock(t, s, "/videos/13/relayed-clip/")
	if err != nil {
		t.Fatal(err)
	}
	want := s.URL + "/okcdn/high/?expires=1797467093927&type=3&id=18192660695694"
	if l.URL != want || l.Name != "Relayed clip.mp4" || l.Size != int64(len(videoBody)) {
		t.Errorf("Unlock = %+v, want %s named Relayed clip.mp4", l, want)
	}
	for _, req := range s.requests() {
		if strings.Contains(req, "/get_stream/") {
			t.Errorf("the site's relay was asked: %s", req)
		}
	}
}

func TestTheVideoHostsNextQualityStandsInForOneThatDoesNotAnswer(t *testing.T) {
	s := newServer(t)
	s.refuseVideo("/okcdn/high/", http.StatusForbidden)
	l, err := unlock(t, s, "/videos/13/relayed-clip/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.URL, "/okcdn/medium/") {
		t.Errorf("Unlock = %s, want the medium quality", l.URL)
	}
}

func TestTheRelayedPagesSessionKeyOpensAsThePlayerOpensIt(t *testing.T) {
	b, err := os.ReadFile("testdata/okru.html")
	if err != nil {
		t.Fatal(err)
	}
	call := relayCall(string(b))
	if call == nil {
		t.Fatal("the page's call to its relay was not found")
	}
	session, err := call.session()
	if err != nil || session != relaySession {
		t.Errorf("session = %q, %v; want %q", session, err, relaySession)
	}
	if call.videos != "16914660862385,16914660862386" {
		t.Errorf("videos = %q", call.videos)
	}
}
