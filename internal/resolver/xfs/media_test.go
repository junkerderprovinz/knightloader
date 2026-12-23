package xfs_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

var videoSite = &xfs.Site{ID: "examplevideo", Name: "Example Video", Host: "examplevideo.net", Media: xfs.Video, FreeConns: 2}

// videoPages serves pages by path, sends the paths in moved on, and keeps
// the forms posted to it and the referer each page was asked for with.
type videoPages struct {
	mu       sync.Mutex
	pages    map[string]string
	moved    map[string]string
	status   map[string]int
	posts    []url.Values
	referers map[string]string
}

func (v *videoPages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.referers == nil {
		v.referers = map[string]string{}
	}
	v.referers[r.URL.Path] = r.Header.Get("Referer")
	if to, ok := v.moved[r.URL.Path]; ok {
		http.Redirect(w, r, to, http.StatusFound)
		return
	}
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		v.posts = append(v.posts, r.PostForm)
		if body, ok := v.pages["POST "+r.URL.Path]; ok {
			_, _ = w.Write([]byte(body))
			return
		}
	}
	body, ok := v.pages[r.URL.RequestURI()]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if code := v.status[r.URL.Path]; code != 0 {
		w.WriteHeader(code)
	}
	_, _ = w.Write([]byte(body))
}

// mediaEngine takes what a video site's backend hands over.
type mediaEngine struct {
	fakeEngine
	streams chan xfs.Stream
	refuse  error
}

func (m *mediaEngine) HandoverStream(_ string, s xfs.Stream, _ int, _ func(context.Context) (xfs.Stream, error)) error {
	if m.refuse != nil {
		return m.refuse
	}
	m.streams <- s
	return nil
}

func videoBackend(t *testing.T, pages map[string]string) (*xfs.Backend, *mediaEngine, *harness, *videoPages, string) {
	t.Helper()
	v := &videoPages{pages: pages}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	eng := &mediaEngine{fakeEngine: fakeEngine{got: make(chan handoff, 1)}, streams: make(chan xfs.Stream, 1)}
	h := &harness{}
	b := xfs.NewBackend(xfs.NewClient(videoSite, srv.URL, srv.Client()), eng, h.add)
	b.Sleep = h.sleep
	b.Solve = h.solve
	return b, eng, h, v, srv.URL
}

func originalBackend(t *testing.T, pages map[string]string) (*xfs.Backend, *mediaEngine, *harness, *videoPages) {
	t.Helper()
	site := *videoSite
	site.Original = true
	v := &videoPages{pages: pages}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	eng := &mediaEngine{fakeEngine: fakeEngine{got: make(chan handoff, 1)}, streams: make(chan xfs.Stream, 1)}
	h := &harness{}
	b := xfs.NewBackend(xfs.NewClient(&site, srv.URL, srv.Client()), eng, h.add)
	b.Sleep = h.sleep
	b.Solve = h.solve
	return b, eng, h, v
}

func awaitStream(t *testing.T, eng *mediaEngine, h *harness) xfs.Stream {
	t.Helper()
	select {
	case s := <-eng.streams:
		return s
	case h := <-eng.got:
		t.Fatalf("the engine was handed %+v, want the player's stream", h)
	case <-time.After(10 * time.Second):
		t.Fatalf("nothing was handed over, last update %+v", h.last())
	}
	return xfs.Stream{}
}

// The player setup as the packer squeezes it: jwplayer("vplayer").setup(
// {sources:[{file:"https://cdn.example.net/hls2/01/abcdefghijkl/master.m3u8"}]}).
const packedPlayer = `<script type='text/javascript'>eval(function(p,a,c,k,e,d){while(c--)if(k[c])p=p.replace(new RegExp('\\b'+c.toString(a)+'\\b','g'),k[c]);return p}('0("1").2({3:[{4:"5://6.7.8/9/a/b/c.d"}]});',14,14,'jwplayer|vplayer|setup|sources|file|https|cdn|example|net|hls2|01|abcdefghijkl|master|m3u8'.split('|')))</script>`

func TestAPackedPlayersStreamGoesToYtdlpUnderThePagesTitle(t *testing.T) {
	b, eng, h, _, base := videoBackend(t, map[string]string{
		"/abcdefghijkl": `<html><head><title>Watch Isle of Dogs (2018) - Example Video</title></head><body>` + packedPlayer + `</body></html>`,
	})

	b.Download("t1", "https://examplevideo.net/e/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	want := xfs.Stream{Title: "Isle of Dogs (2018)", URL: "https://cdn.example.net/hls2/01/abcdefghijkl/master.m3u8", HLS: true, Referer: base + "/abcdefghijkl", ID: "abcdefghijkl"}
	if got != want {
		t.Errorf("handed over %+v\nwant          %+v", got, want)
	}
	if got.FileName() != "Isle of Dogs (2018).mp4" {
		t.Errorf("file name %q, want the title as an mp4", got.FileName())
	}
}

func TestThePlayersBestFileIsTakenOverItsSmallerOnesAndAStreamOfTheSameHeight(t *testing.T) {
	b, eng, h, _, _ := videoBackend(t, map[string]string{
		"/abcdefghijkl": `<h1>Fantastic Mr Fox.mkv</h1><script>jwplayer("vplayer").setup({
			sources: [{file:"https://s1.example.net/v/abcdefghijkl/360.mp4",label:"360p"},
			          {file:"https://s1.example.net/hls/abcdefghijkl/master.m3u8",label:"1080p"},
			          {file:"https://s1.example.net/v/abcdefghijkl/1080.mp4",label:"1080p"},
			          {file:"https://s1.example.net/v/abcdefghijkl/720.mp4",label:"720p"}]});</script>`,
	})

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	if got.URL != "https://s1.example.net/v/abcdefghijkl/1080.mp4" || got.HLS {
		t.Errorf("handed over %+v, want the 1080p file", got)
	}
	if got.FileName() != "Fantastic Mr Fox.mp4" {
		t.Errorf("file name %q, want the page's name with the file's extension", got.FileName())
	}
}

func TestTheOriginalFileIsTakenThroughTheVideoDownloadOnASitesWhosePlayerPlaysAnAdvert(t *testing.T) {
	b, eng, h, pages := originalBackend(t, map[string]string{
		"/abcdefghijkl": `<title>Isle of Dogs</title>
			<a href="https://examplevideo.net/d/abcdefghijkl_n">Normal quality</a>
			<a href="https://examplevideo.net/d/abcdefghijkl_o">Original</a>
			<script>jwplayer("vplayer").setup({sources:[{file:"https://s1.example.net/player/ad.mp4",label:"HD"}]});</script>`,
		"/d/abcdefghijkl_o": `<Form method="POST" id="F1" action="">
			<input type="hidden" name="op" value="download_orig">
			<input type="hidden" name="id" value="abcdefghijkl">
			<input type="hidden" name="mode" value="o">
			<input type="hidden" name="hash" value="1-2-3">
			<button>Download File <b>Isle of Dogs.mp4</b> 310.0 MB</button></Form>`,
		"POST /d/abcdefghijkl_o": `<a href="https://fs1.examplevideo.net/v/01/abcdefghijkl_o/Isle_of_Dogs.mp4?t=x">Direct Download Link</a>`,
	})

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitHandoff(t, &eng.fakeEngine)

	if got.url != "https://fs1.examplevideo.net/v/01/abcdefghijkl_o/Isle_of_Dogs.mp4?t=x" || got.conns != 2 {
		t.Errorf("handed on %+v, want the original's link for the site's two connections", got)
	}
	pages.mu.Lock()
	defer pages.mu.Unlock()
	if len(pages.posts) != 1 || pages.posts[0].Get("op") != "download_orig" || pages.posts[0].Get("mode") != "o" || pages.posts[0].Get("hash") != "1-2-3" {
		t.Errorf("posted %v, want the original's form as it stands", pages.posts)
	}
	if len(h.updates) == 0 || h.updates[0].Name != "Isle of Dogs.mp4" {
		t.Errorf("updates %+v, want the video named as a file", h.updates)
	}
	if w := h.waited(); w != 5*time.Second {
		t.Errorf("waited %s before the form went in, want the five seconds the script asks for", w)
	}
}

func TestAStreamWithoutYtdlpGoesToTheNextBackendSayingWhy(t *testing.T) {
	b, eng, h, _, _ := videoBackend(t, map[string]string{"/abcdefghijkl": packedPlayer})
	eng.refuse = xfs.ErrNoStreams

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	u := awaitFailure(t, h)

	if !u.Unsupported || !strings.Contains(u.Err, "yt-dlp") {
		t.Errorf("failed with %+v, want the task passed on with the reason", u)
	}
}

func TestAPageWithoutAPlayerGoesToTheNextBackend(t *testing.T) {
	b, _, h, _, _ := videoBackend(t, map[string]string{"/abcdefghijkl": `<title>Isle of Dogs</title><p>Please wait</p><input type="hidden" name="id" value="abcdefghijkl">`})

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)

	if u := awaitFailure(t, h); !u.Unsupported || !strings.HasPrefix(u.Err, "Example Video: ") {
		t.Errorf("failed with %+v, want the task passed on with the site named", u)
	}
}

func TestASiteWithAPlayerPageApartIsReadThereAndItsVideoElementPlayed(t *testing.T) {
	player := *videoSite
	player.Player = "/embed-%s.html"
	v := &videoPages{pages: map[string]string{
		"/embed-abcdefghijkl.html": `<title>Isle_of_Dogs.mp4</title><video src="https://a4.example.net:183/d/xyz/video.mp4" poster="https://a4.example.net/i/00/abcdefghijkl.jpg"></video>`,
	}}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	eng := &mediaEngine{fakeEngine: fakeEngine{got: make(chan handoff, 1)}, streams: make(chan xfs.Stream, 1)}
	h := &harness{}
	b := xfs.NewBackend(xfs.NewClient(&player, srv.URL, srv.Client()), eng, h.add)

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	want := xfs.Stream{Title: "Isle_of_Dogs", URL: "https://a4.example.net:183/d/xyz/video.mp4", Referer: srv.URL + "/embed-abcdefghijkl.html", ID: "abcdefghijkl"}
	if got != want {
		t.Errorf("handed over %+v\nwant          %+v", got, want)
	}
}

// Some sites answer a code they do not know with the page of another video.
func TestTheLinkCheckNamesALiveVideoAndFindsADeletedOneGone(t *testing.T) {
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	v := &videoPages{pages: map[string]string{
		"/abcdefghijkl": `<title>Isle of Dogs | Example Video</title>` + packedPlayer,
		"/d3l3t3dd3l3t": `<div class="text-center"><h2>File was deleted</h2></div>`,
		"/0th3rc0d3x0x": `<title>Isle of Dogs | Example Video</title>` + packedPlayer,
	}}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	r := xfs.Resolver{Site: videoSite, Client: xfs.NewClient(videoSite, srv.URL, srv.Client())}

	got := r.Inspect(context.Background(), []string{
		"https://examplevideo.net/embed-abcdefghijkl.html",
		"https://examplevideo.net/d3l3t3dd3l3t",
		"https://examplevideo.net/n0t3v3rh3r3x",
		"https://examplevideo.net/0th3rc0d3x0x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Isle of Dogs.mp4"},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestAVideoSitesPlayerAndDownloadPagesAreLinksToTheVideo(t *testing.T) {
	for in, want := range map[string]string{
		"https://examplevideo.net/abcdefghijkl":                       "https://examplevideo.net/abcdefghijkl",
		"https://examplevideo.net/e/abcdefghijkl":                     "https://examplevideo.net/abcdefghijkl",
		"https://examplevideo.net/d/ABCDEFGHIJKL":                     "https://examplevideo.net/abcdefghijkl",
		"https://examplevideo.net/embed-abcdefghijkl.html":            "https://examplevideo.net/abcdefghijkl",
		"https://examplevideo.net/embed-abcdefghijkl-640x360.html":    "https://examplevideo.net/abcdefghijkl",
		"https://examplevideo.net/abcdefghijkl/Isle_of_Dogs.mp4.html": "https://examplevideo.net/abcdefghijkl",
		"https://examplevideo.net/d/abcdefghijkl_o":                   "",
		"https://examplevideo.net/e/abcdefghijk":                      "",
	} {
		got, ok := videoSite.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := site.Normalize("https://example.net/e/abcdefghijkl"); ok {
		t.Error("a file hoster claimed a player link")
	}
}

func TestAnImageHostsFullPictureIsTakenOverItsThumbnailsAndTheFormAroundIt(t *testing.T) {
	pics := &xfs.Site{ID: "examplepics", Name: "Example Pics", Host: "examplepics.net", Media: xfs.Picture, FreeConns: 1}
	v := &videoPages{pages: map[string]string{
		"/abcdefghijkl": `<title>Fox in the snow | EXAMPLEPICS</title>
			<form name="F1" method="POST" action=""><input type="hidden" name="op" value="download2"><input type="hidden" name="id" value="abcdefghijkl">
			<img src="https://s1.examplepics.net/i/00001/zyxwvutsrqpo_t.jpg">
			<img id="img-preview" src="https://s1.examplepics.net/i/00044/abcdefghijkl.jpg" class="pic">
			<img src="https://s1.examplepics.net/i/00044/abcdefghijkl_t.jpg"></form>`,
	}}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	eng := &mediaEngine{fakeEngine: fakeEngine{got: make(chan handoff, 1)}, streams: make(chan xfs.Stream, 1)}
	h := &harness{}
	b := xfs.NewBackend(xfs.NewClient(pics, srv.URL, srv.Client()), eng, h.add)

	b.Download("t1", "https://examplepics.net/abcdefghijkl/Fox.jpg.html", nil, 1)
	got := awaitStream(t, eng, h)

	if got.URL != "https://s1.examplepics.net/i/00044/abcdefghijkl.jpg" || got.FileName() != "Fox in the snow.jpg" {
		t.Errorf("handed over %+v as %q, want the full picture under the page's title", got, got.FileName())
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.posts) != 0 {
		t.Errorf("posted %v, want the picture taken off the page", v.posts)
	}
}

func TestAPlayerMovedToAMirrorDomainIsFollowedThere(t *testing.T) {
	mirror := &videoPages{pages: map[string]string{"/e/abcdefghijkl": `<title>Isle of Dogs</title>` + packedPlayer}}
	msrv := httptest.NewServer(mirror)
	t.Cleanup(msrv.Close)
	b, eng, h, v, _ := videoBackend(t, nil)
	v.moved = map[string]string{"/abcdefghijkl": msrv.URL + "/e/abcdefghijkl"}

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	if got.Referer != msrv.URL+"/e/abcdefghijkl" || got.Title != "Isle of Dogs" {
		t.Errorf("handed over %+v, want the mirror's player", got)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if ref := v.referers["/abcdefghijkl"]; ref != "" {
		t.Errorf("the player page was asked for with referer %q, which some players refuse", ref)
	}
}

func TestAPlayerPageThatSendsTheBrowserToAMirrorIsFollowedThere(t *testing.T) {
	mirror := &videoPages{pages: map[string]string{"/e/abcdefghijkl": `<title>Isle of Dogs</title>` + packedPlayer}}
	msrv := httptest.NewServer(mirror)
	t.Cleanup(msrv.Close)
	b, eng, h, _, _ := videoBackend(t, map[string]string{
		"/abcdefghijkl": `<script>if (ok) { window.location.href = '` + msrv.URL + `/e/abcdefghijkl'; } else { window.location.href = '` + msrv.URL + `/e/abcdefghijkl'; }</script>`,
	})

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	if got.Referer != msrv.URL+"/e/abcdefghijkl" || got.Title != "Isle of Dogs" {
		t.Errorf("handed over %+v, want the mirror's player", got)
	}
}

func TestAPlayerWithAButtonToTheSitesOtherDomainIsPlayedWhereItIs(t *testing.T) {
	b, eng, h, _, srvURL := videoBackend(t, map[string]string{
		"/abcdefghijkl": `<title>Isle of Dogs</title>` + packedPlayer + `<script>function watch() { location.href = 'https://examplevideo.org/abcdefghijkl.html'; }</script>`,
	})

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	if got.Referer != srvURL+"/abcdefghijkl" {
		t.Errorf("handed over %+v, want the player on the page itself", got)
	}
}

// playShell is a player page that loads the player only once the visitor
// presses play, with the code its script takes from the address.
const playShell = `<form id="F1" action="/dl" method="POST">
<input type="hidden" name="op" value="embed">
<input type="hidden" name="file_code" value="">
<input type="hidden" name="auto" value="1">
<input type="hidden" name="referer" value="">
<button id="vid_play"><img src="/images2/play-button.png"></button>
</form>
<script>document.forms['F1'].file_code.value = code;</script>`

func TestAPlayerThatLoadsOnPlayIsPressedForItsCode(t *testing.T) {
	site := *videoSite
	site.Player = "/e/%s"
	v := &videoPages{pages: map[string]string{
		"/e/abcdefghijkl": playShell,
		"POST /dl":        `<title>Isle of Dogs</title>` + packedPlayer,
	}}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	c := xfs.NewClient(&site, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://examplevideo.net/e/abcdefghijkl")
	if err != nil {
		t.Fatal(err)
	}
	if p.Stream == nil || p.Name != "Isle of Dogs.mp4" || p.Stream.Referer != srv.URL+"/dl" {
		t.Errorf("read %q from %+v, want the player the form answers with", p.Name, p.Stream)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.posts) != 1 || v.posts[0].Get("file_code") != "abcdefghijkl" || v.posts[0].Get("op") != "embed" {
		t.Errorf("posted %v, want the play form with the code", v.posts)
	}
}

func TestAPlayerThatLoadsOnPlayIsGoneWhenTheSiteSaysSo(t *testing.T) {
	site := *videoSite
	site.Player = "/e/%s"
	srv := httptest.NewServer(&videoPages{pages: map[string]string{
		"/e/abcdefghijkl": playShell,
		"POST /dl":        `<body><div class="error">File is no longer available as it expired or has been deleted.</div></body>`,
	}})
	t.Cleanup(srv.Close)
	c := xfs.NewClient(&site, srv.URL, srv.Client())

	if _, err := c.Open(context.Background(), c.NewSession(), "https://examplevideo.net/e/abcdefghijkl"); !errors.Is(err, xfs.ErrGone) {
		t.Errorf("opened with %v, want the file gone", err)
	}
}

func TestASitesOwnPlayerReaderAsksTheSiteWithThePlayerAsReferer(t *testing.T) {
	site := *videoSite
	site.Play = func(ctx context.Context, body, pageURL string, fetch xfs.Fetch) (xfs.Stream, error) {
		token := regexp.MustCompile(`token=(\w+)`).FindStringSubmatch(body)
		if token == nil {
			return xfs.Stream{}, xfs.ErrNoPlayer
		}
		base, err := fetch(ctx, "/pass/"+token[1])
		return xfs.Stream{URL: base + "?token=" + token[1]}, err
	}
	v := &videoPages{pages: map[string]string{
		"/abcdefghijkl": `<title>Isle of Dogs</title><a href="/d/abcdefghijkl">Download</a><script>$.get('/pass/t0k3n'); var token=t0k3n;</script>`,
		"/pass/t0k3n":   "https://cdn.examplevideo.net/v/abcdefghijkl.mp4",
	}}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	c := xfs.NewClient(&site, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://examplevideo.net/abcdefghijkl")
	if err != nil {
		t.Fatal(err)
	}
	if p.Direct != "https://cdn.examplevideo.net/v/abcdefghijkl.mp4?token=t0k3n" || p.Name != "Isle of Dogs.mp4" || p.Stream.Referer != srv.URL+"/abcdefghijkl" {
		t.Errorf("read %q as %q from %+v, want the address the site handed out under the page's title", p.Direct, p.Name, p.Stream)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if ref := v.referers["/pass/t0k3n"]; ref != srv.URL+"/abcdefghijkl" {
		t.Errorf("the site was asked with referer %q, want the player page", ref)
	}
}

func TestASitesOwnPlayerReaderGivesAWebAddressOrNothing(t *testing.T) {
	for _, address := range []string{"--config-locations=/tmp/master.m3u8", "file:///etc/passwd", "//cdn.examplevideo.net/v.mp4", "https:///v.mp4"} {
		site := *videoSite
		site.Play = func(context.Context, string, string, xfs.Fetch) (xfs.Stream, error) {
			return xfs.Stream{URL: address, HLS: true}, nil
		}
		srv := httptest.NewServer(&videoPages{pages: map[string]string{"/abcdefghijkl": `<title>Isle of Dogs</title><a href="/d/abcdefghijkl">Download</a>`}})
		t.Cleanup(srv.Close)
		c := xfs.NewClient(&site, srv.URL, srv.Client())

		p, err := c.Open(context.Background(), c.NewSession(), "https://examplevideo.net/abcdefghijkl")
		if !errors.Is(err, xfs.ErrNoPlayer) || p != nil && p.Stream != nil {
			t.Errorf("%q opened as %+v with %v, want no player", address, p, err)
		}
	}
}

func TestARedirectAwayFromTheCodeIsNoPlayer(t *testing.T) {
	b, _, h, v, _ := videoBackend(t, nil)
	v.moved = map[string]string{"/abcdefghijkl": "https://ads.example.org/landing"}

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)

	if u := awaitFailure(t, h); !strings.Contains(u.Err, "ads.example.org") {
		t.Errorf("failed with %+v, want the redirect named", u)
	}
}

func TestThePlayerBehindTheProceedFormIsPlayedAfterItsCountdown(t *testing.T) {
	b, eng, h, v, _ := videoBackend(t, map[string]string{
		"/abcdefghijkl": `<Form method="POST" action='/abcdefghijkl'>
			<input type="hidden" name="op" value="download1">
			<input type="hidden" name="id" value="abcdefghijkl">
			<input type="hidden" name="fname" value="Isle_of_Dogs.mp4">
			<input type="hidden" name="hash" value="1-2">
			<button type="submit" name="imhuman" value="Proceed to video" id="btn_download">Wait <span class="seconds">5</span> seconds</button></Form>`,
		"POST /abcdefghijkl": `<title>Isle_of_Dogs.mp4</title>` + packedPlayer,
	})

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	if got.URL != "https://cdn.example.net/hls2/01/abcdefghijkl/master.m3u8" || got.FileName() != "Isle_of_Dogs.mp4" {
		t.Errorf("handed over %+v as %q, want the player behind the form", got, got.FileName())
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.posts) != 1 || v.posts[0].Get("imhuman") != "Proceed to video" {
		t.Errorf("posted %v, want the form with its button", v.posts)
	}
	if w := h.waited(); w != 5*time.Second {
		t.Errorf("waited %s before the form went in, want its five seconds", w)
	}
}

func TestAPlayerPageWithoutTheCodeCountsOnASiteWhosePagesLeaveItOut(t *testing.T) {
	quiet := *videoSite
	quiet.CodeOffPage = true
	v := &videoPages{pages: map[string]string{
		"/embed-abcdefghijkl.html": `<script>jwplayer("flvplayer").setup({file:"https://play.example.net/d/xyz/video.mp4",image:"https://example.net/imgs/1.jpg"});</script>`,
	}}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	quiet.Player = "/embed-%s.html"
	c := xfs.NewClient(&quiet, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://examplevideo.net/abcdefghijkl")
	if err != nil || p.Direct != "https://play.example.net/d/xyz/video.mp4" {
		t.Fatalf("Open = %+v, %v; want the player's file", p, err)
	}
}

func TestTheTitleLosesTheSiteNameAndTheSandboxNotice(t *testing.T) {
	for page, want := range map[string]string{
		`<title>Isle of Dogs - Example Video - Video Hosting Platform</title>`:  "Isle of Dogs.mp4",
		`<h1>Disable sandbox to play the video</h1><title>Isle of Dogs</title>`: "Isle of Dogs.mp4",
		`<title>Embed</title>`: "abcdefghijkl.mp4",
	} {
		v := &videoPages{pages: map[string]string{"/abcdefghijkl": page + packedPlayer}}
		srv := httptest.NewServer(v)
		c := xfs.NewClient(videoSite, srv.URL, srv.Client())
		p, err := c.Open(context.Background(), c.NewSession(), "https://examplevideo.net/abcdefghijkl")
		srv.Close()
		if err != nil || p.Name != want {
			t.Errorf("%s: named %+v, %v; want %q", page, p, err, want)
		}
	}
}

func TestAnImageHostsPictureWithItsNameBehindTheCodeIsTakenOverTheThumbnail(t *testing.T) {
	pics := &xfs.Site{ID: "examplepics", Name: "Example Pics", Host: "examplepics.net", Media: xfs.Picture, FreeConns: 1}
	v := &videoPages{pages: map[string]string{
		"/abcdefghijkl": `<title>Fox in the snow</title>
			<img src="https://img32.examplepics.net/th/32806/abcdefghijkl.jpg">
			<a href="https://img32.examplepics.net/i/32806/abcdefghijkl.png/Fox.png"><img src="https://img32.examplepics.net/i/32806/abcdefghijkl.png/Fox.png" class="pic"></a>`,
	}}
	srv := httptest.NewServer(v)
	t.Cleanup(srv.Close)
	c := xfs.NewClient(pics, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://examplepics.net/abcdefghijkl")
	if err != nil || p.Direct != "https://img32.examplepics.net/i/32806/abcdefghijkl.png/Fox.png" || p.Name != "Fox in the snow.png" {
		t.Errorf("Open = %+v, %v; want the full picture as a png", p, err)
	}
}

func TestAPlayerLinkWrittenWithoutASlashAfterEmbIsTheVideo(t *testing.T) {
	if got, ok := videoSite.Normalize("https://examplevideo.net/embabcdefghijkl"); got != "https://examplevideo.net/abcdefghijkl" || !ok {
		t.Errorf("Normalize = %q, %v; want the video", got, ok)
	}
}

func TestAVideoPageThatFailsIsAnErrorRatherThanGone(t *testing.T) {
	b, _, h, v, _ := videoBackend(t, map[string]string{"/abcdefghijkl": "error code: 522"})
	v.status = map[string]int{"/abcdefghijkl": 522}

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)

	if u := awaitFailure(t, h); u.Reason == "gone" || !strings.Contains(u.Err, "522") {
		t.Errorf("failed with %+v, want the site's answer named", u)
	}
}

func TestThePlayerIsPlayedRatherThanTheVideoDownloadWhereItPlaysTheVideo(t *testing.T) {
	b, eng, h, v, _ := videoBackend(t, map[string]string{
		"/abcdefghijkl": `<title>Isle of Dogs</title><a href="/d/abcdefghijkl_n">Normal quality</a>` + packedPlayer,
	})

	b.Download("t1", "https://examplevideo.net/abcdefghijkl", nil, 1)
	got := awaitStream(t, eng, h)

	if got.URL != "https://cdn.example.net/hls2/01/abcdefghijkl/master.m3u8" {
		t.Errorf("handed over %+v, want the player's stream", got)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, asked := v.referers["/d/abcdefghijkl_n"]; asked {
		t.Error("the video download was opened, which on most sites asks for a captcha")
	}
}
