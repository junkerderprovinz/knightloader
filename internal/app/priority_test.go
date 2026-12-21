package app

// Host priority order where it decides routing: resolverForTaskLocked and
// nextResolverLocked walking dynamicPrio and rankedChain in app_dispatch.go
// rather than the registry's frozen Info().Prio, and the hosts the direct
// download, the HTTP fallback and yt-dlp leave alone (app_claims.go) staying
// left alone whatever order the priority card saves.

import (
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/hostheaders"
	"github.com/junkerderprovinz/knightloader/internal/resolver/pixeldrain/pdtest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

// useLoginClient registers a hoster client for host with a low static rank,
// downloading on a login when login is set.
func useLoginClient(a *App, host string, login bool) {
	c := loginClient{fakeResolver{id: "loginclient", prio: 10, host: host}, ""}
	if login {
		c.login = host
	}
	a.Registry.Register(c)
}

func TestResolverForTaskPrefersDirectWhileTheHostHasNoLogin(t *testing.T) {
	a := newQueueApp(t)
	const url = "https://priority-app-test-default.example/movie.mkv"
	useLoginClient(a, "priority-app-test-default.example", false)

	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: url})); got != "direct" {
		t.Fatalf("resolverForTaskLocked = %q, want direct for a host without a login", got)
	}
}

// With a login the hoster's client is asked before the direct download, so a
// filename match does not send a premium-backed link out anonymously.
func TestResolverForTaskPromotesTheClientOfAHostWithALogin(t *testing.T) {
	a := newQueueApp(t)
	const host = "priority-app-test-active.example"
	const url = "https://" + host + "/movie.mkv"
	useLoginClient(a, host, true)

	// Direct has to bid too, or the client would win for the wrong reason.
	if !(resolver.Direct{}).Match(url) {
		t.Fatal("test fixture broken: resolver.Direct does not match a .mkv URL")
	}
	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: url})); got != "loginclient" {
		t.Fatalf("resolverForTaskLocked = %q, want loginclient once the host has a login", got)
	}
	other := "https://priority-app-test-unaffected.example/movie.mkv"
	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: other})); got != "direct" {
		t.Errorf("an unrelated host goes to %q, want direct", got)
	}
}

// A task that started on the login falls back to what came next in that
// order, a debrid service that carries the host. The direct download is not in
// that chain at all: on a file hoster a plain GET saves the page.
func TestNextResolverFallsBackThroughTheSameRankedOrder(t *testing.T) {
	a := newQueueApp(t)
	const host = "priority-app-test-fallback.example"
	const url = "https://" + host + "/movie.mkv"
	useLoginClient(a, host, true)
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 45, host: host})
	a.claims.hosters.SetServices(map[string]bool{host: true})

	if next := a.nextResolverLocked(&core.Task{URL: url, Resolver: "loginclient"}); next != "fakedebrid" {
		t.Errorf("nextResolverLocked after loginclient = %q, want fakedebrid", next)
	}
	if next := a.nextResolverLocked(&core.Task{URL: url, Resolver: "fakedebrid"}); next != "" {
		t.Errorf("nextResolverLocked after fakedebrid = %q, want the chain to end there", next)
	}
}

// settings.ResolverOrder is the answer, not a hint the automatic ranking may
// overrule, even for a host with a login, which ranks above every debrid
// service by default.
func TestHandArrangedOrderOutranksTheAutomaticOne(t *testing.T) {
	a := newQueueApp(t)
	const host = "priority-app-test-handorder.example"
	const url = "https://" + host + "/movie.mkv"
	useLoginClient(a, host, true)
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 45, host: host})

	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: url})); got != "loginclient" {
		t.Fatalf("fixture broken: a login should route to loginclient, got %q", got)
	}

	cfg := a.Settings.Get()
	cfg.ResolverOrder = []string{"fakedebrid", loginRowID(host)}
	if _, err := a.ApplySettings(cfg); err != nil {
		t.Fatal(err)
	}

	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: url})); got != "fakedebrid" {
		t.Fatalf("resolverForTaskLocked = %q, want fakedebrid; a hand-arranged order beats the login", got)
	}
	if next := a.nextResolverLocked(&core.Task{URL: url, Resolver: "fakedebrid"}); next != "loginclient" {
		t.Errorf("nextResolverLocked after fakedebrid = %q, want loginclient; the fallback walks the hand-arranged order too", next)
	}
}

// The reset the "Automatisch" button sends: an empty order means there is no
// hand order, not that everything goes last, so the automatic ranking returns.
func TestEmptyHandOrderRestoresTheAutomaticOne(t *testing.T) {
	a := newQueueApp(t)
	const host = "priority-app-test-handreset.example"
	const url = "https://" + host + "/movie.mkv"
	useLoginClient(a, host, true)
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 45, host: host})

	if _, err := a.SaveResolverOrder([]string{"fakedebrid", loginRowID(host)}); err != nil {
		t.Fatal(err)
	}
	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: url})); got != "fakedebrid" {
		t.Fatalf("fixture broken: the hand order should route to fakedebrid first, got %q", got)
	}

	if _, err := a.SaveResolverOrder([]string{}); err != nil {
		t.Fatal(err)
	}
	if order := a.Settings.Get().ResolverOrder; order != nil {
		t.Errorf("stored order after the reset = %q, want none", order)
	}
	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: url})); got != "loginclient" {
		t.Fatalf("resolverForTaskLocked = %q, want loginclient; clearing the order brings the automatic ranking back", got)
	}
}

// The Prioritätsreihenfolge card reads /api/resolvers/priority, so that route
// has to answer from the same re-ranked order dispatch walks rather than from
// the registry's frozen one.
func TestResolverPriorityReportsWhatDispatchWalks(t *testing.T) {
	a := newQueueApp(t)
	const host = "priority-app-test-report.example"
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 45, host: host})
	a.Registry.Register(fakeResolver{id: "otherdebrid", prio: 46, host: host})

	// Automatically torrent (50) comes before the debrid (45); the hand order
	// turns that round.
	cfg := a.Settings.Get()
	cfg.ResolverOrder = []string{"fakedebrid", "torrent"}
	if _, err := a.ApplySettings(cfg); err != nil {
		t.Fatal(err)
	}

	got := a.ResolverPriority("")
	if len(got) < 2 {
		t.Fatalf("ResolverPriority returned %d entries, want at least fakedebrid and torrent", len(got))
	}
	if got[0].ID != "fakedebrid" || got[1].ID != "torrent" {
		t.Fatalf("ResolverPriority = %q, %q, want fakedebrid then torrent; the card shows the hand-arranged order, not the registry's",
			got[0].ID, got[1].ID)
	}

	// For a concrete host the answer is the whole chain that host walks, the
	// HTTP fallback included.
	perHost := a.ResolverPriority(host)
	if len(perHost) < 2 || perHost[0].ID != "fakedebrid" || perHost[1].ID != "otherdebrid" {
		t.Fatalf("ResolverPriority(host) = %+v, want fakedebrid before otherdebrid, as the stored order says", perHost)
	}
	if last := perHost[len(perHost)-1].ID; last != "http" {
		t.Errorf("ResolverPriority(host) ends with %q, want the HTTP fallback last", last)
	}
}

// cardIDs are the rows as the card shows them, without the own hoster clients
// it hides.
func cardIDs(rows []resolver.Info) []string {
	var ids []string
	for _, r := range rows {
		if !r.OwnHoster {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// yt-dlp and the direct download are rows of the card like the services above
// them. The HTTP fallback is not: it is what a link reaches after everything
// else, so a place on the card would mean nothing.
func TestPriorityCardListsYtdlpAndTheDirectDownload(t *testing.T) {
	a := newQueueApp(t)
	a.Registry.Register(ytdlp.Resolver{})

	ids := cardIDs(a.ResolverPriority(""))
	for _, want := range []string{"ytdlp", "direct"} {
		if !slices.Contains(ids, want) {
			t.Errorf("the priority card leaves out %q: %q", want, ids)
		}
	}
	if slices.Contains(ids, "http") {
		t.Errorf("the priority card lists the HTTP fallback: %q", ids)
	}
	// With nothing arranged by hand the card shows the order an ordinary link
	// walks, so the first drag keeps it.
	if d, y := slices.Index(ids, "direct"), slices.Index(ids, "ytdlp"); d > y {
		t.Errorf("automatic card order = %q, want direct before ytdlp", ids)
	}
}

// The card shows a hoster only once something is connected for it, so the
// rows of KnightLoader's own hoster clients come marked for it to leave out.
// They are still sent, since the host rules offer them to prefer, and the
// card keeps their place when it saves.
func TestPriorityRowsMarkTheOwnHosterClients(t *testing.T) {
	a := newQueueApp(t)
	for _, id := range []string{"mega", "1fichier", "ddownload", "filespace", "pixeldrain", "googledrive", "rapidgator-free", "fakedebrid"} {
		a.Registry.Register(fakeResolver{id: id, prio: 42, host: id + ".priority-own-hoster.example"})
	}

	marked := map[string]bool{}
	for _, r := range a.ResolverPriority("") {
		marked[r.ID] = r.OwnHoster
	}
	for _, id := range []string{"1fichier", "ddownload", "filespace", "pixeldrain", "googledrive", "rapidgator-free"} {
		if !marked[id] {
			t.Errorf("row %q is not marked as an own hoster client: %v", id, marked)
		}
	}
	// MEGA's client ranks above the debrid services, and its row is where one
	// of them is dragged above it.
	for _, id := range []string{"mega", "fakedebrid", "direct", "torrent"} {
		if marked[id] {
			t.Errorf("row %q is marked as an own hoster client, so the card would hide it", id)
		}
	}
}

// What the card sends after a drag is stored as sent, yt-dlp and the direct
// download included, and the card reads it back in the same order.
func TestADraggedOrderWithYtdlpAndDirectRoundTrips(t *testing.T) {
	a := newQueueApp(t)
	a.Registry.Register(ytdlp.Resolver{})

	sent := []string{"ytdlp", "torrent", "direct"}
	rows, err := a.SaveResolverOrder(sent)
	if err != nil {
		t.Fatal(err)
	}
	if order := a.Settings.Get().ResolverOrder; !slices.Equal(order, sent) {
		t.Errorf("stored order = %q, want %q", order, sent)
	}
	startsWithSent := func(ids []string) bool { return len(ids) >= len(sent) && slices.Equal(ids[:len(sent)], sent) }
	if ids := cardIDs(rows); !startsWithSent(ids) {
		t.Errorf("the card reads back %q, want it to start with %q", ids, sent)
	}
	if ids := cardIDs(a.ResolverPriority("")); !startsWithSent(ids) {
		t.Errorf("a fresh read of the card = %q, want it to start with %q", ids, sent)
	}
}

// A header profile, the user's own servers and the HTTP fallback have no row,
// so a list that still names them is stored without them.
func TestPriorityCardLeavesOutHeaderProfilesOwnServersAndTheFallback(t *testing.T) {
	a := newQueueApp(t)
	a.Registry.Register(hostheaders.Resolver{})
	a.Registry.Register(remotefs.Resolver{})

	for _, r := range a.ResolverPriority("") {
		if r.ID == hostheaders.ResolverID || r.ID == remotefs.ResolverID {
			t.Errorf("the priority card lists %q", r.ID)
		}
	}
	if _, err := a.SaveResolverOrder([]string{hostheaders.ResolverID, "torrent", remotefs.ResolverID, "http"}); err != nil {
		t.Fatal(err)
	}
	if order := a.Settings.Get().ResolverOrder; !slices.Equal(order, []string{"torrent"}) {
		t.Errorf("stored order = %q, want only torrent", order)
	}
}

// The case the claim rule exists for: the direct download dragged to the top.
// A link to a hoster a debrid service lists still goes to that service and
// never falls back to a plain GET, which would save the landing page, while
// an ordinary file keeps going to the direct download.
func TestDirectOnTopLeavesADebridListedHosterToTheService(t *testing.T) {
	a := newQueueApp(t)
	const listed = "listed.priority-app-test.example"
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 45, host: listed})
	a.claims.hosters.SetServices(map[string]bool{listed: true})

	if _, err := a.SaveResolverOrder([]string{"direct", "fakedebrid", "torrent"}); err != nil {
		t.Fatal(err)
	}
	if order := a.Settings.Get().ResolverOrder; !slices.Equal(order, []string{"direct", "fakedebrid", "torrent"}) {
		t.Fatalf("stored order = %q, want direct on top as sent", order)
	}

	hoster := &core.Task{URL: "https://" + listed + "/file/0a1b2c/movie.mkv"}
	if got := resolverIDOf(a.resolverForTaskLocked(hoster)); got != "fakedebrid" {
		t.Errorf("a debrid-listed hoster's link goes to %q, want fakedebrid", got)
	}
	hoster.Resolver = "fakedebrid"
	if next := a.nextResolverLocked(hoster); next == "direct" || next == "http" {
		t.Errorf("after fakedebrid a hoster's link falls back to %q", next)
	}
	plain := &core.Task{URL: "https://files.priority-app-test-plain.example/movie.mkv"}
	if got := resolverIDOf(a.resolverForTaskLocked(plain)); got != "direct" {
		t.Errorf("an ordinary file goes to %q, want direct", got)
	}
}

// The curated hosters are file hosters too, under their alias domains as
// well, so with the direct download on top none goes out as a plain GET, and
// a task a fallback already recorded on the direct download is routed again
// rather than started there.
func TestDirectOnTopLeavesCuratedHostersAlone(t *testing.T) {
	a := newQueueApp(t)
	if _, err := a.SaveResolverOrder([]string{"direct", "torrent"}); err != nil {
		t.Fatal(err)
	}
	for _, task := range []*core.Task{
		{URL: "https://rapidgator.net/file/0a1b2c/movie.mkv"},
		{URL: "https://rg.to/file/0a1b2c/movie.mkv"},
		{URL: "https://rapidgator.net/file/0a1b2c/movie.mkv", Resolver: "direct"},
	} {
		if got := resolverIDOf(a.resolverForTaskLocked(task)); got == "direct" || got == "http" {
			t.Errorf("%s (recorded on %q) goes to %q", task.URL, task.Resolver, got)
		}
	}
}

// A login saved under an alias domain keeps its row's place for links to the
// hoster's main domain.
func TestALoginRowSavedUnderAnAliasRoutesTheMainDomain(t *testing.T) {
	a := newQueueApp(t)
	useLoginClient(a, "rapidgator.net", true)
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 50, host: "rapidgator.net"})

	if _, err := a.SaveResolverOrder([]string{"login:rg.to", "fakedebrid"}); err != nil {
		t.Fatal(err)
	}
	link := &core.Task{URL: "https://rapidgator.net/file/0a1b2c/movie.mkv"}
	if got := resolverIDOf(a.resolverForTaskLocked(link)); got != "loginclient" {
		t.Errorf("login row above the debrid: link goes to %q, want loginclient", got)
	}
}

// While yt-dlp runs, a video site is its business wherever the direct download
// stands, and a file hoster is never yt-dlp's even when yt-dlp is placed above
// the service that carries it.
func TestVideoSitesStayWithYtdlpAndFileHostersWithTheirService(t *testing.T) {
	a := newQueueApp(t)
	const hosterHost = "filehoster.priority-app-test.example"
	a.Registry.Register(ytdlp.Resolver{Leave: a.claims.hosters.Hoster})
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 45, host: hosterHost})
	a.claims.hosters.SetServices(map[string]bool{hosterHost: true})
	a.claims.setMedia(map[string]bool{"videosite.priority-app-test.example": true})

	if _, err := a.SaveResolverOrder([]string{"direct", "ytdlp", "fakedebrid"}); err != nil {
		t.Fatal(err)
	}

	video := &core.Task{URL: "https://www.videosite.priority-app-test.example/clips/trailer.mp4"}
	if got := resolverIDOf(a.resolverForTaskLocked(video)); got != "ytdlp" {
		t.Errorf("a video site's link goes to %q, want ytdlp", got)
	}
	hoster := &core.Task{URL: "https://" + hosterHost + "/file/abc"}
	if got := resolverIDOf(a.resolverForTaskLocked(hoster)); got != "fakedebrid" {
		t.Errorf("a file hoster's link goes to %q, want fakedebrid", got)
	}
	plain := &core.Task{URL: "https://files.priority-app-test-plain.example/trailer.mp4"}
	if got := resolverIDOf(a.resolverForTaskLocked(plain)); got != "direct" {
		t.Errorf("an ordinary file goes to %q, want direct", got)
	}

	// Without yt-dlp a video site's file is a file like any other.
	a.claims.setMedia(nil)
	if got := resolverIDOf(a.resolverForTaskLocked(video)); got != "direct" {
		t.Errorf("with yt-dlp gone a video site's file goes to %q, want direct", got)
	}
}

// A WebDAV login makes https links on that host the user's own server, which
// no row of the card may take from it, the direct download on top included.
func TestTheUsersOwnServerStaysAboveEveryRow(t *testing.T) {
	a := newQueueApp(t)
	const host = "dav.priority-app-test.example"
	a.Registry.Register(remotefs.Resolver{Accounts: remotefs.Logins{host: {Username: "u", Password: "p"}}})

	if _, err := a.SaveResolverOrder([]string{"direct", "torrent"}); err != nil {
		t.Fatal(err)
	}
	link := &core.Task{URL: "https://" + host + "/share/movie.mkv"}
	if got := resolverIDOf(a.resolverForTaskLocked(link)); got != remotefs.ResolverID {
		t.Errorf("a link on the user's WebDAV server goes to %q, want %s", got, remotefs.ResolverID)
	}
}

// Each switched-on hoster login is a row of its own on the priority card.
func TestPriorityCardListsEachConnectedHosterLogin(t *testing.T) {
	a := newCrawlApp(t, false)
	useFakeHosters(t, a)
	if err := a.SetHosterLogin("pixeldrain.net", "reader", pdtest.Key); err != nil {
		t.Fatal(err)
	}

	rows := a.ResolverPriority("")
	if !slices.ContainsFunc(rows, func(r resolver.Info) bool { return r.ID == loginRowID("pixeldrain.net") }) {
		t.Fatalf("ResolverPriority = %+v, want a row for the Pixeldrain login", rows)
	}
}

// Where the login row sits against a debrid service that carries the same host
// decides which of the two a link to that host goes to.
func TestALoginRowDecidesBetweenTheOwnAccountAndADebrid(t *testing.T) {
	a := newQueueApp(t)
	const host = "priority-app-test-loginrow.example"
	useLoginClient(a, host, true)
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 50, host: host})
	link := &core.Task{URL: "https://" + host + "/file/abc123/movie.mkv"}

	if got := resolverIDOf(a.resolverForTaskLocked(link)); got != "loginclient" {
		t.Errorf("no order: link goes to %q, want loginclient above the debrid", got)
	}
	route := func(order ...string) string {
		t.Helper()
		if _, err := a.SaveResolverOrder(order); err != nil {
			t.Fatal(err)
		}
		return resolverIDOf(a.resolverForTaskLocked(link))
	}
	if got := route(loginRowID(host), "fakedebrid"); got != "loginclient" {
		t.Errorf("login above the debrid: link goes to %q, want loginclient", got)
	}
	if got := route("fakedebrid", loginRowID(host)); got != "fakedebrid" {
		t.Errorf("debrid above the login: link goes to %q, want fakedebrid", got)
	}
}

// profileFor is a header profile store covering one origin.
type profileFor string

func (p profileFor) Covers(raw string) bool { return strings.HasPrefix(raw, string(p)) }
func (p profileFor) ForURL(string) (string, hostheaders.Set) {
	return "own", hostheaders.Set{Origin: string(p)}
}
func (profileFor) Get(string) hostheaders.Set { return hostheaders.Set{} }

// A header profile is the user's own setup for one origin, usually a premium
// cookie, so it goes ahead of a debrid service that carries the same host,
// even one placed first by hand.
func TestAHeaderProfileGoesFirstForItsOrigin(t *testing.T) {
	a := newQueueApp(t)
	a.Registry.Register(fakeResolver{id: "fakedebrid", prio: 45, host: "katfile.com"})
	a.Registry.Register(hostheaders.Resolver{Profiles: profileFor("https://katfile.com")})
	link := &core.Task{URL: "https://katfile.com/abc/movie.mkv"}

	if got := a.resolverForTaskLocked(link); got == nil || got.Info().ID != hostheaders.ResolverID {
		t.Fatalf("resolver = %+v, want the header profile", got)
	}
	cfg := a.Settings.Get()
	cfg.ResolverOrder = []string{"fakedebrid", hostheaders.ResolverID}
	if _, err := a.ApplySettings(cfg); err != nil {
		t.Fatal(err)
	}
	if got := a.resolverForTaskLocked(link); got == nil || got.Info().ID != hostheaders.ResolverID {
		t.Errorf("with the debrid ordered first: resolver = %+v, want the header profile", got)
	}
}
