package app

// Everything between a pasted string and a staged task: the entrance, the
// filter, the crawl, the Packagizer, the package, the mirror set, and the
// links that never made it.

import (
	"context"
	"fmt"
	"log"
	"maps"
	"net/url"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/cnl"
	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/crawler"
	"github.com/junkerderprovinz/knightloader/internal/dedupe"
	"github.com/junkerderprovinz/knightloader/internal/extract"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/protector"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/hostheaders"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torrent"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
)

// The eight entrances a link can arrive by. They live here, beside the funnels
// that set them, rather than in core, which only owns the type.
const (
	// OriginPaste is the collector's paste box, which is also what a bare
	// AddLinks means.
	OriginPaste core.Origin = "paste"
	// OriginCrawl is a link a page pointed at. The page itself is on Source.
	OriginCrawl core.Origin = "crawl"
	// OriginCnL is a Click'n'Load submission from a browser.
	OriginCnL core.Origin = "cnl"
	// OriginWatch is a job file dropped into the watched folder.
	OriginWatch core.Origin = "watch"
	// OriginFeed is an entry an RSS or Atom subscription published. It is kept
	// apart from OriginWatch so the collector can say where a link came from.
	OriginFeed core.Origin = "feed"
	// OriginContainer is a .dlc/.ccf/.rsdf/.txt container.
	OriginContainer core.Origin = "container"
	// OriginJDownloader is a link taken over from JDownloader's download list
	// (app_jdimport.go). No caller can name it either.
	OriginJDownloader core.Origin = "jdownloader"
)

// KnownOrigin parses an entrance a caller names and refuses anything else. A
// Click'n'Load bridge on the user's desktop relays submissions over the
// ordinary link route and uses this to say where they came from.
func KnownOrigin(s string) (core.Origin, bool) {
	switch o := core.Origin(strings.ToLower(strings.TrimSpace(s))); o {
	case OriginPaste, OriginCrawl, OriginCnL, OriginWatch, OriginFeed, OriginContainer:
		return o, true
	}
	return "", false
}

// intake is what an entrance knows about the links it hands over.
type intake struct {
	pkg    string
	origin core.Origin
	// source is the page a crawl found the link on; empty for everything else.
	source string
	// waived is the reason the filter held this link, passed back by
	// RestoreFiltered. Non-empty means the user overruled it, so the filter is
	// not asked again here or at the queue (see filterWaived).
	waived string

	// priority, autoExtract, comment and category are the batch options,
	// carried onto every task the batch creates, crawled ones included. stage
	// sets them before the Packagizer runs, so a matching rule wins: by default
	// for the first three (see LinkBatchOptions.Overrule), and always for the
	// category, which is an id.
	priority    *int
	autoExtract *bool
	comment     string
	category    string

	// downloaded is what the entrance says about the check for links already
	// downloaded (see core.Task.DownloadedCheck).
	downloaded core.DownloadedCheck

	// within is LinkBatchOptions.Within, which the task keeps (see
	// core.Task.Reach).
	within *httpx.Scope

	// unasked says nobody asked for the link, so it is not looked up with a
	// login of the user's own (see LinkBatchOptions.unasked).
	unasked bool

	// playlistEntry marks a link from a --flat-playlist listing. Such links do
	// not start their own title probe, since one playlist can yield hundreds;
	// probePlaylistEntries probes them one at a time instead.
	playlistEntry bool

	// jobLinks marks the Usenet queue, the one entrance that makes links to a
	// file on one of the user's accounts. Every other entrance is refused such
	// a link (see jobLink).
	jobLinks bool

	// sizeProbes runs the probes of a batch's links whose size alone decides
	// whether the history has them. The batch waits for the group before it
	// answers, and the probes run side by side, so a slow host costs the
	// answer one probe rather than one per link. Nil runs them in place.
	sizeProbes *sync.WaitGroup

	// headers are a browser's own request headers for the link, kept from
	// the moment it is staged so the collector's probe already uses them
	// (see app_browserheaders.go).
	headers hostheaders.Set

	// file marks a link a browser was downloading as a file (see
	// LinkBatchOptions.File).
	file bool

	// nameFinal says the name the link came with is the file's name, not a
	// placeholder the hoster may replace. Containers, Click'n'Load handovers
	// and a watched file's list bring names of their own.
	nameFinal bool

	// choice is the batch's own choice for a yt-dlp link's rows (see
	// LinkBatchOptions.Choice), and preset the one it stages with in place of
	// the host's (LinkBatchOptions.Preset).
	choice *ytdlp.LinkChoice
	preset *ytdlp.HosterPreset

	// pin is the backend every row of the link is pinned to (see
	// LinkBatchOptions.Resolver).
	pin string

	// listed gathers the rows already in the list that the link is folded
	// into (see LinkBatch.Listed), and foldDone folds it into its finished
	// rows too (see LinkBatchOptions.foldDone).
	listed   *listedRows
	foldDone bool

	// byAdmin is LinkBatchOptions.ByAdmin, and clipboard
	// LinkBatchOptions.clipboard.
	byAdmin   bool
	clipboard bool
}

// AddLinks stages links pasted into the collector. Every other entrance calls
// AddLinksFrom with its own origin.
func (a *App) AddLinks(urls []string, pkg string) []*core.Task {
	return a.AddLinksFrom(urls, pkg, OriginPaste)
}

// AddLinksFrom resolves each URL and stages it in the link collector as a
// collected task; StartTasks moves tasks into the download queue. origin is
// recorded on every task, so "why is this here" can be answered later and
// rules can match on it.
func (a *App) AddLinksFrom(urls []string, pkg string, origin core.Origin) []*core.Task {
	created := a.addLinksFrom(urls, pkg, origin, LinkBatchOptions{})
	a.autoConfirm(idsOf(created))
	return a.detached(created)
}

// AddResolvedLinksFrom stages links whose name and possibly size are already
// known, such as those from a DLC. They skip the crawl and the
// playlist listing, which could only mistake a resolved file for a page; the
// filter, Packagizer, duplicate check, naming and auto-confirm run as usual.
// Links into the home network are left out.
func (a *App) AddResolvedLinksFrom(links []resolver.Result, pkg string, origin core.Origin) []*core.Task {
	return a.detached(a.addResolvedLinksFrom(links, intake{pkg: pkg, origin: origin, within: &publicOnly}))
}

// verdict is one link's known availability, written through the locked path
// after the staging loop.
type verdict struct {
	id    string
	avail core.Availability
}

func (a *App) addResolvedLinksFrom(links []resolver.Result, in intake) []*core.Task {
	created := a.stageResolvedLinks(links, in)
	a.autoConfirm(idsOf(created))
	return created
}

// stageResolvedLinks is addResolvedLinksFrom without the auto-confirm, for a
// caller that still writes to the tasks before anything may start.
func (a *App) stageResolvedLinks(links []resolver.Result, in intake) []*core.Task {
	var created []*core.Task
	var verdicts []verdict
	var probes sync.WaitGroup
	in.sizeProbes = &probes
	// A resolved source already knows the file's name; it is not a placeholder
	// for the hoster's answer.
	in.nameFinal = true
	seen := map[string]bool{}
	scopes := map[string]httpx.Scope{}
	b := &bucket{}
	for _, l := range links {
		u := strings.TrimSpace(l.DirectURL)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		if a.leadsTooFarIn(u, in.within, scopes) {
			continue
		}
		cand := rules.Candidate{URL: u, Package: in.pkg, Added: a.stamps.next()}
		if v := a.filter(cand); v.Rejected {
			if t := a.hold(cand, v, in, cand.Added, nil); t != nil {
				created = append(created, t)
			}
			continue
		}
		if t := a.stage(u, l.Name, l.Size, in); t != nil {
			// Collected and written later through setAvailability, since the
			// task is shared and only that path takes a.mu and broadcasts.
			if l.Available != "" {
				verdicts = append(verdicts, verdict{id: t.ID, avail: l.Available})
			}
			b.tasks = append(b.tasks, t)
			created = append(created, t)
		}
	}
	probes.Wait()
	if strings.TrimSpace(in.pkg) == "" {
		a.nameBucket(b)
	}
	// Before catchAll and auto-confirm, so the verdict is on the rows first.
	for _, v := range verdicts {
		a.setAvailability(v.id, v.avail, "", core.ReasonUnknown)
	}
	a.catchAll(created)
	return created
}

// addLinksFrom is AddLinksFrom without the auto-confirm and the final copy.
// Callers that still write to the tasks afterwards, like AddLinksWithPasswords,
// need the live ones, and they call autoConfirm once they are done so that a
// confirm cannot overtake what they write. The copy happens once, at the
// outermost exported call.
//
// batch holds the add-links form's options and is zero for every other caller.
func (a *App) addLinksFrom(urls []string, pkg string, origin core.Origin, batch LinkBatchOptions) []*core.Task {
	if batch.submitted {
		urls = a.capped("Click'n'Load", urls, cnl.MaxLinks)
	}
	var created []*core.Task
	// seen only stops the same text in one paste from being fetched twice.
	// Whether a link is already in the list is the mirror set's decision alone.
	seen := map[string]bool{}
	// One bucket per crawled page, plus one for plain links, so each page's
	// links are named after that page.
	var buckets []*bucket
	loose := &bucket{}
	var probes sync.WaitGroup
	scopes := map[string]httpx.Scope{}
	for _, raw := range urls {
		// A shutdown stops the batch here. A dropped file stays parked and is
		// taken again on the next start.
		if a.ctx.Err() != nil {
			break
		}
		u := strings.TrimSpace(raw)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		// Before the folder listing below, which would log the link whole.
		if a.refusesPasswordLink(u) {
			continue
		}
		if a.asksFirst(u, batch, scopes) || a.leadsTooFarIn(u, batch.Within, scopes) {
			continue
		}
		// Filtered here as well as in stage, because the crawl below would
		// otherwise contact a host a rule told us to avoid.
		cand := rules.Candidate{URL: u, Package: pkg, Filename: batch.FileName, Added: a.stamps.next()}
		if v := a.filter(cand); v.Rejected {
			if t := a.hold(cand, v, intake{origin: origin, file: batch.File, listed: batch.listed, byAdmin: batch.ByAdmin, clipboard: batch.clipboard, downloaded: batch.downloaded, within: batch.Within}, cand.Added, nil); t != nil {
				created = append(created, t)
			}
			continue
		}
		// A link a browser hands over with its own headers is the file or
		// stream it was fetching. Listed or crawled without that session, it
		// would only show its login page.
		handedOver := len(batch.Headers.Headers) > 0 || batch.File
		// A Filecrypt or Keeplinks page is opened in the background and its
		// links arrive later. One pinned to a backend goes there as it is.
		if !handedOver && batch.Resolver == "" && protector.Match(u) {
			a.openProtected(u, pkg, batch)
			if batch.opening != nil {
				*batch.opening = append(*batch.opening, u)
			}
			continue
		}
		// A playlist becomes its videos rather than one task, and a link
		// yt-dlp knows is not crawled. This is asked before the crawl, which
		// only claims yt-dlp links by exclusion.
		var listing ytdlp.Playlist
		listed := false
		if !handedOver {
			listing, listed = a.ytdlpListing(u, batch.Resolver, batch.ByAdmin, batch.Within)
		}
		if listed && len(listing.Entries) > 0 && a.Settings.Get().Ytdlp.Playlist {
			b := &bucket{title: listing.Title}
			b.tasks = a.stagePlaylistEntries(u, listing, pkg, batch)
			created = append(created, b.tasks...)
			buckets = append(buckets, b)
			continue
		}
		ytdlpKnows := listed && (listing.Video || len(listing.Entries) > 0)
		// A page that points at files becomes those files. A link pinned to a
		// backend goes to it as it is.
		var crawled []crawler.Result
		if !handedOver && !ytdlpKnows && batch.Resolver == "" {
			if !batch.submitted || !a.signsInAt(u) {
				crawled = a.crawl(u, batch.Within, batch.DownloadPassword)
			}
		}
		if len(crawled) > 0 {
			b := &bucket{title: crawlTitle(crawled)}
			buckets = append(buckets, b)
			// A listing that keeps its subfolders apart gets a bucket for each.
			folders := map[string]*bucket{}
			limit := limitOf(u, batch.Within)
			for _, c := range crawled {
				if c.URL == "" || hostScope(c.URL, scopes) > limit || a.asksFirst(c.URL, batch, scopes) {
					continue
				}
				// OriginCrawl whatever brought the page in, with the page on
				// Source. c.Size is 0 for a page crawl, which stage reads as no
				// hint; a remote directory listing supplies a real one.
				t := a.stage(c.URL, c.Name, c.Size, intake{
					pkg: pkg, origin: OriginCrawl, source: u,
					priority: batch.Priority, autoExtract: batch.AutoExtract, comment: batch.Comment, category: batch.Category,
					sizeProbes: &probes, listed: batch.listed, foldDone: batch.foldDone, byAdmin: batch.ByAdmin, clipboard: batch.clipboard,
					downloaded: batch.downloaded, within: &limit, unasked: batch.unasked(),
				})
				if t == nil {
					continue
				}
				into := b
				if c.Folder != "" {
					if into = folders[c.Folder]; into == nil {
						into = &bucket{title: c.Folder, folder: true}
						folders[c.Folder] = into
						buckets = append(buckets, into)
					}
				}
				into.tasks = append(into.tasks, t)
				created = append(created, t)
			}
			continue
		}
		if t := a.stage(u, batch.FileName, 0, intake{
			pkg: pkg, origin: origin, source: batch.Source, headers: batch.Headers, file: batch.File,
			priority: batch.Priority, autoExtract: batch.AutoExtract, comment: batch.Comment, category: batch.Category,
			sizeProbes: &probes, choice: batch.Choice, preset: batch.Preset, pin: batch.Resolver, listed: batch.listed, foldDone: batch.foldDone,
			byAdmin: batch.ByAdmin, clipboard: batch.clipboard, downloaded: batch.downloaded, within: batch.Within, unasked: batch.unasked(),
		}); t != nil {
			loose.tasks = append(loose.tasks, t)
			created = append(created, t)
		}
	}
	probes.Wait()

	buckets = append(buckets, loose)

	// Each bucket gets the best name its links agree on; whatever is still
	// nameless goes into the catch-all package.
	if strings.TrimSpace(pkg) == "" {
		for _, b := range buckets {
			a.nameBucket(b)
		}
	}
	a.catchAll(created)
	// One linkgrabber round for the whole batch, so a paste of fifty parts is
	// not fifty.
	if ids := idsOf(created); len(ids) > 0 {
		a.spawn(func() { a.inspectHosterLinks(ids) })
	}
	return created
}

// detached copies tasks out of the live map before they leave this package.
// stage returns pointers into a.tasks and has already started goroutines that
// write to them, so encoding those pointers would race. The copy is taken
// under a.mu, so callers must not hold it.
func (a *App) detached(in []*core.Task) []*core.Task {
	if in == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*core.Task, len(in))
	for i, t := range in {
		c := *t
		out[i] = &c
	}
	return out
}

// snapshotTasks is detached without the nil check, for callers inside this
// package that read the copies themselves.
func (a *App) snapshotTasks(in []*core.Task) []*core.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*core.Task, len(in))
	for i, t := range in {
		c := *t
		out[i] = &c
	}
	return out
}

// bucket is one group of links named together: the yield of one crawl, or the
// plain links of a paste.
type bucket struct {
	// title is what the crawled page called itself, empty for the loose bucket.
	title string
	// folder marks the files of one listed folder, with its path as the
	// title. The folder is named as its owner named it, not after the files.
	folder bool
	tasks  []*core.Task
}

// crawlTitle returns the first non-empty page title among the results; a
// site-specific crawler may fill it on some results only.
func crawlTitle(found []crawler.Result) string {
	for _, c := range found {
		if s := strings.TrimSpace(c.Title); s != "" {
			return s
		}
	}
	return ""
}

// nameBucket gives a batch without a user-given package a name derived from
// its links. Tasks a Packagizer rule already named are left alone. It reads a
// snapshot, because title probes may be writing the live tasks.
func (a *App) nameBucket(b *bucket) {
	if b == nil || len(b.tasks) == 0 {
		return
	}
	snap := awaitingMediaProbe.exclude(a.snapshotTasks(b.tasks))
	if len(snap) == 0 {
		return
	}
	derived := derivePackage(snap, b.title)
	if b.folder {
		derived = sanitizeSegment(strings.ReplaceAll(b.title, "/", " - "))
	}
	if derived == "" {
		return
	}
	ids := unpackagedIDs(snap)
	if len(ids) > 0 {
		a.SetPackage(ids, derived)
		// A probe that answered between the snapshot and SetPackage found no
		// package to replace, and SetPackage then filed the task under the
		// URL guess. Re-checking here covers that order; setTaskName covers a
		// probe answering later.
		a.regressGuessedPackages(ids)
	}
}

// regressGuessedPackages replaces a URL-guessed package for tasks that already
// have a real name (see nameBucket).
func (a *App) regressGuessedPackages(ids []string) {
	var changed []taskCopy
	a.mu.Lock()
	for _, id := range ids {
		t := a.tasks[id]
		// Name == URL means no probe has answered; setTaskName handles it.
		if t == nil || t.Name == "" || t.Name == t.URL {
			continue
		}
		// The whole variant family comes back, since the siblings are in no id
		// list of their own.
		changed = append(changed, a.copiesLocked(reguessPackageLocked(a.tasks, t, t.Name))...)
	}
	a.mu.Unlock()
	a.publishTasks(changed)
}

// catchAllPackage is where links without a name of their own are filed, so
// they can be collapsed and handled like any package. It is not translated: a
// package name is stored, becomes a folder name and is matched by rules.
const catchAllPackage = "Various"

// catchAll files whatever is still nameless. It reads a snapshot for the same
// reason as nameBucket.
func (a *App) catchAll(created []*core.Task) {
	if ids := unpackagedIDs(awaitingMediaProbe.exclude(a.snapshotTasks(created))); len(ids) > 0 {
		a.SetPackage(ids, catchAllPackage)
	}
}

type mediaProbePending struct{}

// awaitingMediaProbe is the rule both naming passes use to skip a media link
// whose title probe has not answered yet. Before the probe, the only guess is
// the URL path, which for YouTube is "watch". Such links stay ungrouped until
// the probe files them under the video title (see packageIsStillAGuess), or
// under the URL guess if the probe fails.
var awaitingMediaProbe mediaProbePending

// has reports whether t is a media link still waiting for its probe. Name ==
// URL is the placeholder every stage path leaves until a name is known.
func (mediaProbePending) has(t *core.Task) bool {
	return t != nil && t.Resolver == "ytdlp" && t.Name == t.URL
}

func (p mediaProbePending) exclude(tasks []*core.Task) []*core.Task {
	out := make([]*core.Task, 0, len(tasks))
	for _, t := range tasks {
		if !p.has(t) {
			out = append(out, t)
		}
	}
	return out
}

// unpackagedIDs returns the tasks nothing has filed yet. A package the user
// chose by hand, even the empty one, is never overwritten.
func unpackagedIDs(tasks []*core.Task) []string {
	ids := make([]string, 0, len(tasks))
	for _, t := range tasks {
		if t != nil && !t.ManualPackage && strings.TrimSpace(t.Package) == "" {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// derivePackage guesses a name for a batch: the shared stem of the file names,
// else the crawled page's title, else the single host. It returns "" when none
// is worth using, and those links go to the catch-all. The title comes before
// the host because a host name would group everything ever fetched from it.
func derivePackage(tasks []*core.Task, title string) string {
	if len(tasks) == 0 {
		return ""
	}
	names := make([]string, 0, len(tasks))
	hosts := map[string]bool{}
	for _, t := range tasks {
		hosts[hostOf(t.URL)] = true
		if n := fileStem(t); n != "" {
			names = append(names, n)
		}
	}
	if stem := commonStem(names); len(stem) >= 3 {
		return sanitizeSegment(stem)
	}
	// Tested before sanitizing, since sanitizeSegment turns "" into "package".
	if title = strings.TrimSpace(title); title != "" {
		return sanitizeSegment(title)
	}
	if len(hosts) == 1 {
		for h := range hosts {
			if h != "" && !strings.HasPrefix(h, "http") {
				return sanitizeSegment(h)
			}
		}
	}
	return ""
}

// fileStem returns the part of a task's file name that identifies the release:
// "film.part03.rar" and "film.r02" both reduce to "film".
func fileStem(t *core.Task) string {
	name := t.Name
	if name == "" || strings.Contains(name, "://") {
		// Nothing resolved yet; the URL's last segment is all there is.
		if u, err := url.Parse(t.URL); err == nil {
			name = path.Base(u.Path)
		}
	}
	if name == "" || name == "." || name == "/" {
		return ""
	}
	if key, ok := extract.SetKey(name); ok {
		// SetKey lower-cases its base, so only its length is used, keeping the
		// original capitalisation.
		if base, _, cut := strings.Cut(key, "|"); cut && len(base) <= len(name) {
			return name[:len(base)]
		}
	}
	return strings.TrimSuffix(name, path.Ext(name))
}

// commonStem returns the longest prefix all names share. When that cuts a
// name short it is trimmed back to a separator, since half a word is a worse
// label.
func commonStem(names []string) string {
	if len(names) == 0 {
		return ""
	}
	stem := names[0]
	truncated := false
	for _, n := range names[1:] {
		i := 0
		for i < len(stem) && i < len(n) && stem[i] == n[i] {
			i++
		}
		if i < len(stem) || i < len(n) {
			truncated = true
		}
		stem = stem[:i]
		if stem == "" {
			return ""
		}
	}
	if truncated {
		if i := strings.LastIndexAny(stem, ".-_ "); i > 0 {
			stem = stem[:i]
		}
	}
	return strings.Trim(stem, ".-_ ")
}

// hostScope is how far inside the network raw's host sits, remembered per
// host in seen. A link without a host, such as a magnet, reaches no address
// of its own.
func hostScope(raw string, seen map[string]httpx.Scope) httpx.Scope {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return httpx.ScopePublic
	}
	host := u.Hostname()
	s, ok := seen[host]
	if !ok {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		s = httpx.ScopeOfHostFor(ctx, httpx.ClassHosters, host)
		cancel()
		seen[host] = s
	}
	return s
}

// publicOnly is the limit of links a website or a container brought, whose
// author is not the user.
var publicOnly = httpx.ScopePublic

// limitOf is how far inside the network the links found at source may lead: no
// further than source itself, nor than outer allows.
func limitOf(source string, outer *httpx.Scope) httpx.Scope {
	limit := httpx.ScopePublic
	if u, err := url.Parse(source); err == nil && u.Hostname() != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		limit = httpx.LimitOfHostFor(ctx, httpx.ClassHosters, u.Hostname())
	}
	if outer != nil {
		limit = min(limit, *outer)
	}
	return limit
}

// LeavesOut reports whether u is further inside the network than within allows,
// and notes such a link among those that were not added.
func (a *App) LeavesOut(u string, within *httpx.Scope) bool {
	return a.leadsTooFarIn(u, within, map[string]httpx.Scope{})
}

// leadsTooFarIn is LeavesOut for one link of a batch, whose hosts scopes
// remembers.
func (a *App) leadsTooFarIn(u string, within *httpx.Scope, scopes map[string]httpx.Scope) bool {
	if within == nil {
		return false
	}
	var scope httpx.Scope
	if torrent.IsURI(u) {
		scope = torrentScope(u)
	} else {
		scope = hostScope(u, scopes)
	}
	if scope <= *within {
		return false
	}
	// Listed with its password masked.
	if a.refusesPasswordLink(u) {
		return true
	}
	log.Printf("%s is further inside the network than where it came from and is left out", core.RedactURL(u))
	a.recordSkippedReason(u, "network", "the link leads into the home network, and it did not come from there")
	return true
}

// torrentScope is how far inside the network the torrent behind uri has its
// client connect. One that cannot be read may lead anywhere.
func torrentScope(uri string) httpx.Scope {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hosts, err := torrent.Hosts(uri)
	if err != nil {
		return httpx.ScopeLocal
	}
	return innermostScope(ctx, hosts, func(ctx context.Context, host string) httpx.Scope {
		return httpx.ScopeOfHostFor(ctx, httpx.ClassTorrents, host)
	})
}

// innermostScope looks up hosts with scopeOf, 64 at a time. Hosts still waiting
// for their turn when ctx ends may lead anywhere, or a torrent could hide one
// behind many names that take long to look up.
func innermostScope(ctx context.Context, hosts []string, scopeOf func(context.Context, string) httpx.Scope) httpx.Scope {
	turns := make(chan struct{}, 64)
	scopes := make(chan httpx.Scope, len(hosts))
	for _, h := range hosts {
		turns <- struct{}{}
		if ctx.Err() != nil {
			return httpx.ScopeLocal
		}
		go func() {
			defer func() { <-turns }()
			scopes <- scopeOf(ctx, h)
		}()
	}
	innermost := httpx.ScopePublic
	for range hosts {
		innermost = max(innermost, <-scopes)
	}
	return innermost
}

// capped cuts urls to the most links taken from source at once, and notes how
// many that left out among the links that were not added.
func (a *App) capped(source string, urls []string, most int) []string {
	left := len(urls) - most
	if left <= 0 {
		return urls
	}
	a.recordSkippedCode(source, "limit", "tooManyLinks",
		map[string]string{"total": strconv.Itoa(len(urls)), "kept": strconv.Itoa(most), "left": strconv.Itoa(left)},
		fmt.Sprintf("%d links came at once; the first %d were added and the other %d left out", len(urls), most, left))
	return urls[:most]
}

// confined limits the requests made for the link of task id to the reach the
// link was added with, or else to that of its own address. A redirect or a new
// DNS answer then leads no further inside the network.
func (a *App) confined(ctx context.Context, id, rawurl string) context.Context {
	var within *httpx.Scope
	a.mu.Lock()
	if t := a.tasks[id]; t != nil {
		within, rawurl = reachLimit(t), t.URL
	}
	a.mu.Unlock()
	if within != nil {
		return httpx.Confine(ctx, *within)
	}
	return httpx.Confine(ctx, limitOf(rawurl, nil))
}

// signsInAt reports whether opening u uses a login stored for a server of the
// user's own.
func (a *App) signsInAt(u string) bool {
	r, ok := a.Registry.For(u).(remotefs.Resolver)
	return ok && r.SignsIn(u)
}

// crawl asks the page crawler what a link points at. It returns nothing when
// crawling is off, the link is already a file, or the page yielded nothing;
// the link is then staged as itself. password is the download password the
// link came with, which opens a folder a hoster locks with one.
func (a *App) crawl(u string, within *httpx.Scope, password string) []crawler.Result {
	// A folder on the user's own server is expanded regardless of the Crawl
	// setting, which is about fetching arbitrary web pages. A folder link
	// cannot be downloaded as one file.
	if res := a.Registry.For(u); res != nil && res.Info().ID == remotefs.ResolverID {
		return a.listRemoteDir(res, u, within)
	}
	if folders := a.folderOpenerFor(u); folders != nil {
		return a.listFolder(folders, u, password, within)
	}
	// The same holds for a folder on MEGA, Pixeldrain, Gofile, Mediafire or a
	// cloud share, as long as our own client for it is the one that takes the
	// link.
	staging := a.stagingResolverFor(u, "")
	if lister, ok := staging.(resolver.FolderLister); ok {
		return a.listFolder(lister, u, password, within)
	}
	if !a.Settings.Get().Crawl {
		return nil
	}
	// Only the HTTP fallback and yt-dlp may be pages; yt-dlp claims every link
	// no hoster knows. Direct files and debrid links are not crawled,
	// whichever the priority card puts first.
	if staging != nil {
		switch staging.Info().ID {
		case "http", "ytdlp":
		default:
			return nil
		}
	}
	opt := crawlOptions(a.Settings.Get())
	// Activity starts only here, after the cheap early returns.
	ctx, cancel := context.WithTimeout(a.within(within), crawlBudget(opt))
	defer cancel()
	// Registered with a stop handle, since a deep crawl can take minutes.
	done := a.startActivityRun(ActivityCrawl, cancel)
	defer done()

	found, err := a.crawlWith(ctx, u, opt)
	if err != nil {
		log.Printf("crawl %s: %v", u, err)
		return nil
	}
	// A single result that is the page itself is not a crawl.
	if len(found) == 1 && found[0].URL == u {
		return nil
	}
	return found
}

// within is the app's context, held to limit where there is one.
func (a *App) within(limit *httpx.Scope) context.Context {
	if limit == nil {
		return a.ctx
	}
	return httpx.Confine(a.ctx, *limit)
}

// crawlWith uses CrawlDeep when the configured crawler supports it.
// Site-specific crawlers and test fakes implement only crawler.Crawler.
func (a *App) crawlWith(ctx context.Context, u string, opt crawler.Options) ([]crawler.Result, error) {
	if deep, ok := a.Crawler.(crawler.DeepCrawler); ok {
		return deep.CrawlDeep(ctx, u, opt)
	}
	return a.Crawler.Crawl(ctx, u)
}

// crawlOptions converts the crawl settings for the crawler. The values are
// already clamped by settings.sanitizeIntake, so they pass through unchanged.
func crawlOptions(cfg settings.Settings) crawler.Options {
	return crawler.Options{
		Depth:    cfg.CrawlDepth,
		MaxPages: cfg.CrawlMaxPages,
		SameHost: cfg.CrawlSameHost,
		Include:  cfg.CrawlInclude,
		Exclude:  cfg.CrawlExclude,
	}
}

const (
	// pageCrawlTimeout is the budget for a one-page crawl; the user is
	// waiting at the paste box.
	pageCrawlTimeout = 30 * time.Second

	// deepCrawlTimeout is the budget for a multi-page walk. A healthy walk
	// never comes near it, and the status strip offers a stop button for the
	// rest.
	deepCrawlTimeout = 5 * time.Minute
)

// crawlBudget returns how long the whole crawl may take. Only a walk that was
// asked for gets the longer budget.
func crawlBudget(opt crawler.Options) time.Duration {
	if opt.Depth > 1 {
		return deepCrawlTimeout
	}
	return pageCrawlTimeout
}

// remoteListTimeout bounds one directory expansion. It is longer than a page
// crawl because an FTP server pays a round trip per nested folder.
const remoteListTimeout = 60 * time.Second

// listRemoteDir expands a link to a folder on the user's own server into one
// entry per file. A link to a single file yields nothing and is staged as
// itself. A failure is logged and the link is staged as itself, where it fails
// with a message naming it as a folder.
func (a *App) listRemoteDir(res resolver.Resolver, u string, within *httpx.Scope) []crawler.Result {
	r, ok := res.(remotefs.Resolver)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(a.within(within), remoteListTimeout)
	defer cancel()
	// Stoppable like a page crawl; an unresponsive server costs a round trip
	// per level.
	done := a.startActivityRun(ActivityCrawl, cancel)
	defer done()
	found, err := r.List(ctx, u)
	if err != nil {
		log.Printf("list %s: %v", u, err)
		return nil
	}
	if len(found) == 0 {
		return nil
	}
	// The folder's name as the bucket title (see remotefs.PackageName).
	title := remotefs.PackageName(u)
	out := make([]crawler.Result, 0, len(found))
	for _, f := range found {
		out = append(out, crawler.Result{URL: f.URL, Name: f.Name, Size: f.Size, Title: title})
	}
	return out
}

// listFolder opens a folder link of a hoster we have a client for into one
// entry per file, each titled with the folder it sits in, so a subfolder
// becomes a package of its own. A file link yields nothing and is staged as
// itself. A failure is logged and the link is staged as itself, where it
// fails saying it is a folder.
func (a *App) listFolder(r resolver.FolderLister, u, password string, within *httpx.Scope) []crawler.Result {
	ctx, cancel := context.WithTimeout(a.within(within), remoteListTimeout)
	defer cancel()
	done := a.startActivityRun(ActivityCrawl, cancel)
	defer done()
	found, err := r.List(ctx, u, password)
	if err != nil {
		log.Printf("list %s: %v", u, err)
		return nil
	}
	out := make([]crawler.Result, 0, len(found))
	for _, f := range found {
		out = append(out, crawler.Result{URL: f.URL, Name: f.Name, Size: f.Size, Folder: f.Folder})
	}
	return out
}

// stagingResolverFor picks the backend a link is collected with, using the
// same per-URL ranking dispatch uses, host rule included. Registry.For only
// knows the static priorities, and the collected choice sticks:
// resolverForTaskLocked keeps t.Resolver while it is routable, so a hoster link
// a debrid service can reach would otherwise go out as a plain "direct" GET. A link pinned
// to a backend is collected with that backend, as dispatch sends it there,
// and with nil where it is not there to take the link.
func (a *App) stagingResolverFor(u, pin string) resolver.Resolver {
	if pin != "" {
		for _, res := range a.pinnedChain(u) {
			if pinMatches(pin, res.Info().ID) {
				return res
			}
		}
		return nil
	}
	chain := hostChain(a.Registry.All(u), u, a.Settings.Get())
	if len(chain) == 0 {
		return nil
	}
	return chain[0]
}

// fileResolverFor returns the resolver for a file a browser was downloading:
// the first in u's chain that fetches the address as it is and with the
// browser's headers, or else fallback. yt-dlp would take an address with no
// file extension for a page, and a debrid service would fetch it without the
// browser's session.
func (a *App) fileResolverFor(u string, fallback resolver.Resolver) resolver.Resolver {
	for _, res := range hostChain(a.Registry.All(u), u, a.Settings.Get()) {
		if fetchesAsIs(res) {
			return res
		}
	}
	return fallback
}

// fileChain is the part of chain that fetches a file a browser was
// downloading (see fileResolverFor), or chain itself when no backend in it
// does.
func fileChain(chain []resolver.Resolver) []resolver.Resolver {
	files := slices.DeleteFunc(slices.Clone(chain), func(res resolver.Resolver) bool { return !fetchesAsIs(res) })
	if len(files) == 0 {
		return chain
	}
	return files
}

// fetchesAsIs reports whether res fetches an address as it is, with the
// headers it came with.
func fetchesAsIs(res resolver.Resolver) bool {
	switch res.Info().ID {
	case hostheaders.ResolverID, "direct", "http":
		return true
	}
	return false
}

// namedTakeover reports whether t is a file a browser was downloading that
// has a name: the browser's, or the one its last download took. The engine
// writes the file under it, and a name read off the address does not replace
// it.
func namedTakeover(t *core.Task) bool {
	return t.BrowserFile && filename(t) != ""
}

// arrivedNameIsFinal reports whether t's name came from a source that supplies
// the file's own name, such as a container or a list dropped in the watched
// folder, rather than from a hoster's answer that may be shorter. Names from
// these entrances are stored as Filename while staging, so the engine writes
// them from the start.
func arrivedNameIsFinal(t *core.Task) bool {
	switch t.Origin {
	case OriginContainer, OriginCnL, OriginWatch:
		return true
	}
	return false
}

// stagedAt hands out the moments links enter the list, each one later than
// the last. Dispatch starts links in CreatedAt order, and on Windows time.Now
// moves in steps of about half a millisecond, so a batch staged within one
// step would otherwise start in any order. When the clock has not moved on
// since the last link, the next one goes a nanosecond after it.
type stagedAt struct {
	mu   sync.Mutex
	last time.Time
}

func (s *stagedAt) next() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if !now.After(s.last) {
		now = s.last.Add(time.Nanosecond)
	}
	s.last = now
	return now
}

// reachOf is within as core.Task.Reach holds it.
func reachOf(within *httpx.Scope) int {
	if within == nil {
		return 0
	}
	return int(*within) + 1
}

// reachLimit is t's reach as reachOf took it, nil for none.
func reachLimit(t *core.Task) *httpx.Scope {
	if t.Reach == 0 {
		return nil
	}
	limit := httpx.Scope(t.Reach - 1)
	return &limit
}

// stage creates one collected task for a URL. It is the only way a link enters
// the list, so crawled and pasted links pass the same filter, and everything
// that can refuse a link runs before put. It returns nil when no task was
// created and the held task when the filter refused the link.
//
// sizeHint is a byte count the caller already knows, or 0. Like a known name,
// it is not overwritten by a resolver's placeholder answer.
func (a *App) stage(u, name string, sizeHint int64, in intake) *core.Task {
	if a.refusesJobLink(u, in) || a.refusesPasswordLink(u) {
		return nil
	}
	// One local clock reading for CreatedAt and <date>; UTC would shift
	// dated folders by a day east of Greenwich.
	now := a.stamps.next()
	cand := rules.Candidate{URL: u, Source: in.source, Package: in.pkg, Added: now}
	// A name from a container or a page is somebody else's, and the task's
	// file is found by joining it to a folder.
	if n := collide.BaseName(strings.TrimSpace(name)); n != "" {
		cand.Filename = extract.KeepVolume(n, volumeInLink(u))
	}
	// First pass, before anything is fetched: rules on URL, hoster or source
	// save the network round trip.
	if in.waived == "" {
		if v := a.filter(cand); v.Rejected {
			return a.hold(cand, v, in, now, nil)
		}
	}
	// A video sent with a pick the list has no row for is a download of its
	// own, which the duplicate checks below would fold into the rows it has,
	// since they know a link by its address alone.
	var have map[string]bool
	if in.choice != nil && !in.file {
		have = a.lackedPicks(u, in.choice)
	}
	beside := have != nil
	// An advisory duplicate check; the binding one is in put. A mirror the user
	// keeps is not short-circuited here, because it needs a resolved name and
	// size first.
	if m := a.mirror(dedupe.Entry{URL: u, Name: cand.Filename}); m.Seen() && !a.keepsAsSibling(m) && !beside {
		a.recordSkipped(u, m)
		in.listed.add(m.Of.ID)
		return nil
	}
	if in.foldDone && !beside {
		if done := a.doneRowsOf(u); len(done) > 0 {
			for _, id := range done {
				in.listed.add(id)
			}
			return nil
		}
	}
	// After the list, so a link that is in both is noted once, as a copy of the
	// row the user can see.
	if v := a.downloadedVerdict(cand, "", in.downloaded); v.Rejected {
		return a.hold(cand, v, in, now, nil)
	}

	t := &core.Task{
		URL:     u,
		Name:    u,
		Package: in.pkg,
		Status:  core.StatusCollected,
		Enabled: true,
		Source:  in.source,
		Origin:  in.origin,
		// The overruled filter reason, empty unless the link was restored (see
		// filterWaived).
		SkipReason: in.waived,
		// torrentHost, since a magnet names no single host.
		Host:          torrentHost(u),
		CreatedAt:     now,
		AddedByAdmin:  in.byAdmin,
		FromClipboard: in.clipboard,

		DownloadedCheck: in.downloaded,
		Reach:           reachOf(in.within),
	}
	// Batch options go on before finishStaging runs the Packagizer, so a
	// matching rule overwrites them.
	if in.priority != nil {
		p := *in.priority
		if p < rules.PriorityMin {
			p = rules.PriorityMin
		} else if p > rules.PriorityMax {
			p = rules.PriorityMax
		}
		t.Priority = p
	}
	if in.autoExtract != nil {
		v := *in.autoExtract
		t.AutoExtract = &v
	}
	if in.comment != "" {
		t.Comment = in.comment
	}
	if in.category != "" {
		t.Category = settings.CategoryID(in.category)
		// Given once, at creation, as packagize gives it to a link a rule files.
		if p, ok := a.Settings.Get().PriorityFor(t.Category); ok {
			t.Priority = p
		}
	}
	if cand.Filename != "" {
		t.Name = cand.Filename
	}
	t.BrowserFile = in.file
	// A name a resolved source brought is the file's name from the start. The
	// hoster's answer is often shorter, and a watcher that files the finished
	// download would take the short one before a rename could fix it.
	if in.nameFinal && cand.Filename != "" && cand.Filename != u {
		t.Filename = cand.Filename
	}
	t.ResolverPin = in.pin
	if sizeHint > 0 {
		t.Size = sizeHint
	}
	res := a.stagingResolverFor(u, in.pin)
	if in.file {
		res = a.fileResolverFor(u, res)
	}
	if res == nil {
		// Staged anyway, with the reason, so links never silently vanish.
		t.Reason = core.ReasonUnsupported
		t.SetError(a.unhandledError(u, "no backend handles this link"))
		t.Online = core.AvailOffline
		return a.finishStaging(t, cand, in.listed)
	}
	t.Resolver = res.Info().ID
	t.Mode = a.modeForLocked(t, t.Resolver)
	if t.Resolver == "ytdlp" {
		t.Media = dedupe.MediaKeyOf(u)
	}
	if in.unasked && a.signsInAt(u) {
		return a.finishStaging(t, cand, in.listed)
	}
	result, err := res.Resolve(a.within(in.within), resolver.Request{URL: u})
	if err != nil && a.ctx.Err() != nil {
		// Cut short by a shutdown, which says nothing about the link.
		return nil
	}
	if err != nil {
		recordFailure(t, failure{err: err})
		return a.finishStaging(t, cand, in.listed)
	}
	// Resolvers that do not know the name yet answer with the URL itself; that
	// placeholder must not replace a name the link arrived with.
	if name := collide.BaseName(result.Name); name != "" && result.Name != u && !namedTakeover(t) {
		t.Name = name
		// A link whose address does not name the file has it from the hoster.
		t.Filename = extract.KeepVolume(t.Filename, name)
	}
	if result.Size > 0 {
		t.Size = result.Size
	}
	if torrent.IsURI(u) {
		// resolver.Result has no room for the info hash and trackers. For a
		// magnet, Describe only parses the URI locally. A debrid service may
		// have been picked, and it is still a torrent.
		if md, err := (torrent.Resolver{}).Describe(u); err == nil {
			t.InfoHash = md.InfoHash
			t.Trackers = md.Trackers
		}
	}

	// Second pass, with name, size and a torrent's trackers known, still
	// before staging.
	cand.Filename, cand.Filesize = filename(t), t.Size
	if in.waived == "" {
		v := a.filter(cand)
		if !v.Rejected {
			v = trackerBan(t, a.Settings.Get().Torrent)
		}
		if v.Rejected {
			return a.hold(cand, v, in, now, nil)
		}
	}
	// Again with the resolved name and size, which the mirror policy may need.
	// A video known by its link is checked below, once it is a family.
	if v := a.downloadedVerdict(cand, "", in.downloaded); v.Rejected {
		return a.hold(cand, v, in, now, nil)
	}
	var staged *core.Task
	if beside && res.Info().ID == "ytdlp" {
		staged = a.stageBeside(t, cand)
	} else {
		staged = a.finishStaging(t, cand, in.listed)
	}
	if staged != nil {
		a.keepBrowserHeaders(in.headers, []string{staged.ID})
	}
	// A HEAD probe for plain file links fills in size and availability while
	// the task waits in the collector.
	if staged != nil && (res.Info().ID == "direct" || in.file && res.Info().ID == "http") {
		probe := func() { a.analyze(t.ID, result.DirectURL) }
		switch {
		case !a.historyNeedsSize(cand, in.downloaded):
			a.spawn(probe)
		case in.sizeProbes != nil:
			// Waited for, so the answer to whoever sent the link already says
			// whether the history has it rather than changing a moment later.
			in.sizeProbes.Go(probe)
		default:
			probe()
		}
	} else if staged != nil && res.Info().ID == "ytdlp" {
		// Local map writes and a save, so it runs inline and the variant rows
		// exist as soon as the link appears.
		a.expandYtdlpVariants(staged, in.preset, in.choice, have)
		// Before the answer and any automatic start, and as the family, so
		// downloading it anyway brings back every row with its pick.
		held := staged.Media != "" && a.holdIfDownloaded(staged.ID)
		// A title probe, except for playlist entries, whose listing already
		// named them (see probePlaylistEntries), and a held link, whose host
		// is not asked anything until somebody wants it after all.
		if !in.playlistEntry && !held {
			a.spawn(func() { a.probeYtdlpTitle(t.ID, result.DirectURL) })
		}
	}
	return staged
}

// jobLink reports whether u names a file of an .nzb the Usenet queue sent to
// one of the user's accounts. Such a link fetches from the account.
func jobLink(u string) bool {
	return (usenet.Resolver{}).Match(u)
}

// refusesJobLink reports, and logs, a link to a job on an account that arrives
// by an entrance which did not make it. A feed entry or a script would
// otherwise fetch any job on the account.
func (a *App) refusesJobLink(u string, in intake) bool {
	if in.jobLinks || !jobLink(u) {
		return false
	}
	log.Printf("%s not added from %s: only the Usenet queue adds links to a job on an account", u, in.origin)
	return true
}

// refusesPasswordLink reports, and lists, a link to one of the user's own
// servers with the password written into it. It is refused before anything
// keeps it, since the task list, the database and the log would hold the
// password in plain text; the listed link has the password masked.
func (a *App) refusesPasswordLink(u string) bool {
	if res := a.Registry.For(u); res == nil || res.Info().ID != remotefs.ResolverID {
		return false
	}
	p, err := url.Parse(u)
	if err != nil || p.User == nil {
		return false
	}
	if _, set := p.User.Password(); !set {
		return false
	}
	shown := p.Redacted()
	log.Printf("%s not added: %v", shown, remotefs.ErrPasswordInLink)
	a.recordSkippedReason(shown, "password", remotefs.ErrPasswordInLink.Error())
	return true
}

// finishStaging applies the Packagizer and stages the task, or records the
// link as already covered, in listed as well. The Packagizer runs before put,
// so a rule's folder is in place before anything asks dirFor.
func (a *App) finishStaging(t *core.Task, cand rules.Candidate, listed *listedRows) *core.Task {
	cand.Filename, cand.Filesize, cand.Package = filename(t), t.Size, t.Package
	a.packagize(t, cand)
	if m, ok := a.put(t); !ok {
		// A kept mirror is staged here, where it finally has a name and size
		// of its own.
		if a.stageSibling(t, m) {
			return t
		}
		a.recordSkipped(t.URL, m)
		listed.add(m.Of.ID)
		return nil
	}
	return t
}

// stageBeside is finishStaging for a yt-dlp link staged beside the rows the
// list has of it (see lackedPicks), which the mirror set would refuse by its
// address.
func (a *App) stageBeside(t *core.Task, cand rules.Candidate) *core.Task {
	cand.Filename, cand.Filesize, cand.Package = filename(t), t.Size, t.Package
	a.packagize(t, cand)
	a.mu.Lock()
	t.ID = a.freshIDLocked()
	a.tasks[t.ID] = t
	a.dupes.Add(linkEntry(t))
	a.markPremiumLocked(t)
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
	a.fireLinkAdded(c.Task)
	return t
}

// filename returns a task's file name, or "" while the name is still the URL
// placeholder, so rules do not match the URL as a file name.
func filename(t *core.Task) string {
	if t.Name == t.URL {
		return ""
	}
	return t.Name
}

// candidateOf describes an existing task to the rule engine. Source is left
// out so that source rules keep deciding at staging time only.
func candidateOf(t *core.Task) rules.Candidate {
	return rules.Candidate{
		URL:      t.URL,
		Filename: filename(t),
		Filesize: t.Size,
		Package:  t.Package,
		Added:    t.CreatedAt,
	}
}

// filter asks the link filter about a candidate. An empty rule set is never
// consulted.
func (a *App) filter(cand rules.Candidate) rules.Verdict {
	_, f := a.matchers()
	if f == nil || f.Empty() {
		return rules.Verdict{}
	}
	return f.Check(cand)
}

// restoredLink reports a link the user set free from the holding area: not
// held, but still carrying the reason it was held for.
func restoredLink(t *core.Task) bool { return t != nil && !t.Skipped && t.SkipReason != "" }

// filterWaived reports a restored link the filter had held. The queue skips
// its final filter check for such links. A link held for the history or a
// banned tracker had passed the filter, so the filter still has its say,
// unless the history held it only after the user restored it past the filter.
func filterWaived(t *core.Task) bool {
	return restoredLink(t) && (heldByFilter(t) || t.SkipParams[waivedFilterParam] != "")
}

// heldByFilter reports whether the hold a link carries is the filter's.
func heldByFilter(t *core.Task) bool {
	return t.SkipCode != skipDownloaded && t.SkipCode != skipBannedTracker
}

// waivedFilterParam marks the history's hold of a link the user had already
// restored past the filter, so that one restore from it waives both.
const waivedFilterParam = "filterWaived"

// waivedTrackerParam carries the banned tracker host a link was restored past
// onto the history's hold of it, as waivedFilterParam carries the filter's
// waiver.
const waivedTrackerParam = "trackerWaived"

// holdForHistoryLocked moves a link the history has to the rejected links. A
// link held by, or restored past, the filter or a banned tracker takes that
// waiver along. Caller holds a.mu.
func holdForHistoryLocked(t *core.Task, v rules.Verdict) {
	params := maps.Clone(v.Params)
	if t.SkipReason != "" {
		if params == nil {
			params = map[string]string{}
		}
		if t.SkipCode == skipBannedTracker {
			params[waivedTrackerParam] = t.SkipParams["host"]
		} else {
			params[waivedFilterParam] = "true"
		}
	}
	t.Skipped = true
	t.SkipReason, t.SkipCode, t.SkipParams = v.Reason, v.Code, params
}

// packagize applies the Packagizer's answer to a task before it is staged.
// Only fields a rule set are applied. The rename action is not, since backends
// choose the file name themselves and the list would disagree with the disk.
func (a *App) packagize(t *core.Task, cand rules.Candidate) {
	pkg, _ := a.matchers()
	if pkg == nil || pkg.Empty() {
		return
	}
	// The batch is named only after every link is staged, so a pasted link
	// has no package yet and a rule's <packagename> takes the name the link
	// would get on its own. A media link still waiting for its title has no
	// name worth guessing from.
	if cand.Package == "" && !awaitingMediaProbe.has(t) {
		cand.PackageGuess = derivePackage([]*core.Task{t}, "")
	}
	e := pkg.Apply(cand)
	// JD's own rules or the user already named a package from JDownloader, and
	// the imported rules would rename it a second time.
	keepsName := t.Origin == OriginJDownloader && t.Package != ""
	if e.Package != "" && !keepsName {
		t.Package = e.Package
	}
	if e.Dir != "" {
		// Already expanded by the rules package; dirFor uses it verbatim.
		t.Dir = e.Dir
	}
	if e.ExtractDir != "" {
		// Already expanded, like e.Dir.
		t.ExtractDir = e.ExtractDir
	}
	if e.Category != "" {
		// Kept even if the category was deleted; CategoryFor then answers with
		// the empty category.
		t.Category = e.Category
	}
	if e.Comment != "" {
		t.Comment = e.Comment
	}
	if e.Priority != nil {
		// Already clamped to SetPriority's range.
		t.Priority = *e.Priority
	} else if p, ok := a.Settings.Get().PriorityFor(t.Category); ok {
		// A category's priority is applied once, at creation. The dispatcher
		// cannot do it, because it would undo manual reordering, and 0 is a
		// real priority, so ok decides rather than p != 0. A rule's priority
		// wins over the category's.
		t.Priority = p
	}
	if e.Chunks != nil {
		t.Chunks = *e.Chunks
	}
	if e.AutoExtract != nil {
		v := *e.AutoExtract
		t.AutoExtract = &v
	}
	if e.LinkEnabled != nil {
		t.Enabled = *e.LinkEnabled
	}
	t.MatchedRules = e.Matched
}

// hold parks a link the filter refused, or the download history already has,
// in the holding area. It is a real task, so it survives a restart and can be
// restored, but Skipped keeps it out of the collector, the queue and the
// counters. Nothing is resolved, so a refused host is never contacted.
//
// A torrent is read from its own link, which asks nobody. It keeps its
// trackers, so a tracker banned after a restore still stops it, and files, the
// selection ticked in its file tree, which a restore must not hand back to the
// file rules. files is nil for anything else.
//
// A held link is a task too, which a restore sets free, so a link to a job on
// an account or with a password in it is refused here as in stage.
func (a *App) hold(cand rules.Candidate, v rules.Verdict, in intake, now time.Time, files []core.TorrentFile) *core.Task {
	if a.refusesJobLink(cand.URL, in) || a.refusesPasswordLink(cand.URL) {
		return nil
	}
	shown := rejection(v)
	t := &core.Task{
		URL:        cand.URL,
		Name:       cand.URL,
		Package:    cand.Package,
		Size:       cand.Filesize,
		Status:     core.StatusCollected,
		Skipped:    true,
		SkipReason: shown.Reason,
		SkipCode:   shown.Code,
		SkipParams: shown.Params,
		// Still enabled: once the rule is fixed, the link can be started.
		Enabled:       true,
		Source:        cand.Source,
		Origin:        in.origin,
		Host:          torrentHost(cand.URL),
		CreatedAt:     now,
		AddedByAdmin:  in.byAdmin,
		FromClipboard: in.clipboard,
		Reach:         reachOf(in.within),
		// Online stays unset; nobody checked whether the link is alive.
	}
	if cand.Filename != "" {
		t.Name = cand.Filename
	}
	t.BrowserFile = in.file
	if torrent.IsURI(cand.URL) {
		if md, err := (torrent.Resolver{}).Describe(cand.URL); err == nil {
			t.InfoHash, t.Trackers = md.InfoHash, md.Trackers
			t.TorrentFileCount = len(md.Files)
		}
		t.TorrentFiles = files
		t.TorrentMedia = core.TorrentMedia(files)
	}
	if v.Rule != "" {
		// The rule as data, so clients need not parse it out of a sentence.
		t.MatchedRules = []string{v.Rule}
	}
	if m, ok := a.put(t); !ok {
		a.recordSkipped(t.URL, m)
		in.listed.add(m.Of.ID)
		return nil
	}
	return t
}

// rejection is the verdict as a refused link shows it, with the rule's name
// added to the reason unless the reason already quotes it.
func rejection(v rules.Verdict) rules.Verdict {
	if v.Rule == "" || strings.Contains(v.Reason, strconv.Quote(v.Rule)) {
		return v
	}
	v.Code, v.Params = skipFilterRuleReason, map[string]string{"reason": v.Reason, "rule": v.Rule}
	v.Reason = fmt.Sprintf("%s (link filter rule %q)", v.Reason, v.Rule)
	return v
}

// skipFilterRuleReason is the code of a rule's own reason with its name added.
const skipFilterRuleReason = "filterRuleReason"

// FilteredLinks returns the holding area, oldest first. It is derived from the
// task list, for clients that do not follow the task stream.
func (a *App) FilteredLinks() []*core.Task {
	a.mu.Lock()
	held := make([]core.Task, 0, 8)
	for _, t := range a.tasks {
		if t.Skipped {
			held = append(held, *t)
		}
	}
	a.mu.Unlock()
	sort.Slice(held, func(i, j int) bool { return held[i].CreatedAt.Before(held[j].CreatedAt) })
	out := make([]*core.Task, 0, len(held))
	for i := range held {
		out = append(out, &held[i])
	}
	return out
}

// RestoreFiltered moves held links back into the collector with the filter
// waived for them; an empty id list restores all. Without the waiver the
// queue's final filter check would refuse the link again. A link the filter or
// a banned tracker held may never have met the history, so it does now, and
// one the history has stays held, now for that reason.
func (a *App) RestoreFiltered(ids []string) []*core.Task {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	all := len(ids) == 0

	a.mu.Lock()
	a.withHeldFamiliesLocked(want)
	var picked []string
	pending := map[string]*core.Task{}
	for id, t := range a.tasks {
		if !t.Skipped || !(all || want[id]) {
			continue
		}
		picked = append(picked, id)
		if t.SkipCode != skipDownloaded {
			c := *t
			pending[id] = &c
		}
	}
	a.mu.Unlock()
	// Asked outside the lock, since the history may have to be read from disk.
	verdicts := map[string]rules.Verdict{}
	for id, t := range pending {
		if v := a.downloadedVerdict(candidateOf(t), t.Media, t.DownloadedCheck); v.Rejected {
			verdicts[id] = v
		}
	}

	a.mu.Lock()
	var freed []taskCopy
	for _, id := range picked {
		t := a.tasks[id]
		if t == nil || !t.Skipped {
			continue
		}
		if v, ok := verdicts[id]; ok && t.SkipCode != skipDownloaded {
			holdForHistoryLocked(t, v)
		} else {
			t.Skipped = false
			// SkipReason stays as the record of the waiver.
		}
		freed = append(freed, a.copyLocked(t))
	}
	a.mu.Unlock()

	sort.Slice(freed, func(i, j int) bool { return freed[i].CreatedAt.Before(freed[j].CreatedAt) })
	out := make([]*core.Task, 0, len(freed))
	restored := make([]string, 0, len(freed))
	for i := range freed {
		c := &freed[i]
		a.publish(c)
		out = append(out, &c.Task)
		if !c.Skipped {
			restored = append(restored, c.ID)
		}
	}
	// Held links were never resolved, so recheck them in the background.
	if len(restored) > 0 {
		a.spawn(func() { a.RecheckTasks(restored) })
	}
	return out
}

// ClearFiltered deletes held links; an empty id list empties the holding area.
// Held links never downloaded anything, so no files are touched.
func (a *App) ClearFiltered(ids []string) []string {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	all := len(ids) == 0

	a.mu.Lock()
	a.withHeldFamiliesLocked(want)
	doomed := make([]string, 0, 8)
	for id, t := range a.tasks {
		if t.Skipped && (all || want[id]) {
			doomed = append(doomed, id)
		}
	}
	a.mu.Unlock()
	// RemoveTasks also updates the mirror set and open screens.
	return a.RemoveTasks(doomed, EraseNothing)
}

// withHeldFamiliesLocked adds to want the held rows of every yt-dlp family a
// row in it belongs to. A video is held as its family, and the rejected links
// show it once, so restoring or clearing that one entry is meant for every
// row. Caller holds a.mu.
func (a *App) withHeldFamiliesLocked(want map[string]bool) {
	for id := range want {
		t := a.tasks[id]
		if t == nil || !t.Skipped || t.Variant == "" {
			continue
		}
		for _, x := range a.familyLocked(t) {
			if x.Skipped {
				want[x.ID] = true
			}
		}
	}
}

// heldLink reports whether a task id belongs to a held link, and the code it
// was held with. Caller must not hold mu.
func (a *App) heldLink(id string) (code string, held bool) {
	if id == "" {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.tasks[id]
	if t == nil || !t.Skipped {
		return "", false
	}
	return t.SkipCode, true
}

// SkippedLink is a link or file that never became a task, kept so the
// interface can say what happened to it. Filtered links are tasks in the
// holding area instead.
type SkippedLink struct {
	URL string `json:"url"`
	// Kind is "duplicate" or "mirror" for a link the mirror set folded into one
	// already in the list. The rest failed before that: "container" (a
	// container or Click'n'Load that gave no links), "playlist" (entries left
	// out of a playlist), "nzb" (an .nzb no Usenet service took or fetched),
	// "torrent" (a dropped .torrent that could not be read), "password" (a link
	// to an own server with its password in it) and "network" (a link into the
	// home network that something outside it brought).
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
	// Code and Params let the interface say Reason in the reader's language,
	// where the kind alone does not say which sentence it is.
	Code   string            `json:"code,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	OfID   string            `json:"ofId,omitempty"`
	Signal string            `json:"signal,omitempty"`
	At     time.Time         `json:"at"`
}

// Redacted is s as a caller gets it that may not see the credentials a task
// carries, see core.Task.Redacted.
func (s SkippedLink) Redacted() any { return s.WithoutCredentials() }

// WithoutCredentials is Redacted with its type.
func (s SkippedLink) WithoutCredentials() SkippedLink {
	s.URL = core.RedactURL(s.URL)
	s.Reason = core.RedactText(s.Reason)
	s.Params = core.RedactValues(s.Params)
	return s
}

// maxSkipped caps the trace; a watch folder rereading one list would otherwise
// grow it for ever.
const maxSkipped = 500

// mirror asks the mirror set whether a link is already covered. It takes a.mu
// on its own because the caller resolves the link before the binding check.
func (a *App) mirror(e dedupe.Entry) dedupe.Match {
	e.URL = dedupeURL(e.URL)
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dupes.Check(e)
}

// recordSkipped keeps and broadcasts a link folded into one already in the
// list, with the task and signal it matched so the user can check it.
func (a *App) recordSkipped(u string, m dedupe.Match) {
	code, params, reason := a.skipReason(m)
	a.pushSkipped(SkippedLink{
		URL:    u,
		Kind:   m.Verdict.String(),
		Reason: reason,
		Code:   code,
		Params: params,
		OfID:   m.Of.ID,
		Signal: string(m.Signal),
		At:     time.Now(),
	})
}

// recordSkippedReason records something that failed before reaching the mirror
// set, such as a container that opened into nothing, after its request was
// already answered.
func (a *App) recordSkippedReason(u, kind, reason string) {
	a.pushSkipped(SkippedLink{URL: u, Kind: kind, Reason: reason, At: time.Now()})
}

// recordSkippedCode is recordSkippedReason for a kind with more than one
// sentence, so the interface knows which one to say.
func (a *App) recordSkippedCode(u, kind, code string, params map[string]string, reason string) {
	a.pushSkipped(SkippedLink{URL: u, Kind: kind, Reason: reason, Code: code, Params: params, At: time.Now()})
}

func (a *App) pushSkipped(s SkippedLink) {
	a.mu.Lock()
	a.skipped = append(a.skipped, s)
	if len(a.skipped) > maxSkipped {
		a.skipped = append(a.skipped[:0], a.skipped[len(a.skipped)-maxSkipped:]...)
	}
	a.mu.Unlock()
	a.Hub.Broadcast("skipped", s)
}

// skipReason is the sentence shown next to a folded link, naming what the
// match rests on, with the code and parameters that say it in another
// language.
func (a *App) skipReason(m dedupe.Match) (code string, params map[string]string, english string) {
	// Rejected links sit apart from the collector's list, so say where the
	// copy is.
	held, isHeld := a.heldLink(m.Of.ID)
	by := heldByCode(held)
	if m.Verdict == dedupe.Duplicate {
		if isHeld {
			if held == skipBannedTracker {
				return "heldTorrent", map[string]string{"by": by}, heldBy(held) + " has already rejected this torrent"
			}
			return "heldLink", map[string]string{"by": by}, heldBy(held) + " has already rejected this link"
		}
		if torrent.IsMagnet(m.Of.URL) {
			// Known by the info hash alone, so the two links may differ in name
			// and trackers, or one may be an uploaded .torrent.
			return "sameTorrent", nil, "a torrent with the same info hash is already in the list"
		}
		return "sameLink", nil, "the same link is already in the list"
	}
	name := m.Of.Name
	if name == "" {
		name = m.Of.URL
	}
	params = map[string]string{"name": name, "signal": string(m.Signal)}
	if isHeld {
		params["by"] = by
		return "heldFile", params, fmt.Sprintf("%s has already rejected this file as %q, matched on %s", heldBy(held), name, m.Signal)
	}
	return "sameFile", params, fmt.Sprintf("already in the list as %q, matched on %s", name, m.Signal)
}

// heldByCode names the check that held a link back for the interface to word.
func heldByCode(code string) string {
	switch code {
	case skipDownloaded:
		return "downloaded"
	case skipBannedTracker:
		return "trackers"
	}
	return "filter"
}

// heldBy names the check that held a link back with the given code.
func heldBy(code string) string {
	switch code {
	case skipDownloaded:
		return "the download history"
	case skipBannedTracker:
		return "the banned trackers list"
	}
	return "the link filter"
}

// SkippedLinks reports the links that never became tasks, oldest first.
func (a *App) SkippedLinks() []SkippedLink {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]SkippedLink, len(a.skipped))
	copy(out, a.skipped)
	return out
}

// ClearSkipped empties the trace.
func (a *App) ClearSkipped() {
	a.mu.Lock()
	a.skipped = nil
	a.mu.Unlock()
}

// AddLinksCnL implements the Click'n'Load listener's Adder. A submission may
// carry archive passwords for the links it sends.
func (a *App) AddLinksCnL(urls []string, pkg string, passwords []string, page string) {
	a.AddPageLinks(urls, pkg, passwords, page, nil)
}

// AddPageLinks adds links a web page sent through Click'n'Load, as
// AddLinksWithPasswords does for a caller the user is behind.
func (a *App) AddPageLinks(urls []string, pkg string, passwords []string, page string, within *httpx.Scope) []*core.Task {
	created := a.addLinksWithPasswords(urls, pkg, passwords, OriginCnL, LinkBatchOptions{Within: within}.ChosenBy(page))
	a.autoConfirm(idsOf(created))
	return a.detached(created)
}

// AddLinksWithPasswords stages links that arrived with archive passwords. The
// first password goes on the tasks; the rest join the global list for later
// archives from the same source. The origin is a parameter because the browser
// extension sends the user's links under one of its own, and within is
// LinkBatchOptions.Within.
func (a *App) AddLinksWithPasswords(urls []string, pkg string, passwords []string, origin core.Origin, within *httpx.Scope) []*core.Task {
	created := a.addLinksWithPasswords(urls, pkg, passwords, origin, LinkBatchOptions{Within: within})
	a.autoConfirm(idsOf(created))
	return a.detached(created)
}

// addLinksWithPasswords is AddLinksWithPasswords without the auto-confirm and
// the final copy, for a caller with more to write first (see addLinksFrom).
func (a *App) addLinksWithPasswords(urls []string, pkg string, passwords []string, origin core.Origin, batch LinkBatchOptions) []*core.Task {
	created := a.addLinksFrom(urls, pkg, origin, batch)
	var first string
	for _, pw := range passwords {
		pw = strings.TrimSpace(pw)
		if pw == "" || origin == OriginCnL && len(pw) > maxSubmittedPasswordLen {
			continue
		}
		first = pw
		break
	}
	if first == "" || len(created) == 0 {
		return created
	}
	ids := a.withVariantFamilies(idsOf(created))
	if err := a.SetTaskOptions(ids, TaskOptions{Password: &first}); err != nil {
		log.Printf("could not apply the supplied archive password: %v", err)
	}
	if len(passwords) > 1 {
		a.rememberPasswords(passwords, true)
	}
	return created
}

// Any page can post a submission to the Click'n'Load listener. Each of its
// links keeps a copy of its first password, and every archive is tried with
// every password on the global list, so a submission brings a few short ones
// and stops adding to the list once that is long.
const (
	maxSubmittedPasswords   = 5
	maxSubmittedPasswordLen = 128
	maxArchivePasswords     = 50
)

// rememberPasswords adds passwords to the global list, so later archives from
// the same source can be opened. submitted bounds what a submission adds.
func (a *App) rememberPasswords(passwords []string, submitted bool) {
	_, err := a.Settings.Update(func(cfg *settings.Settings) bool {
		known := map[string]bool{}
		for _, p := range cfg.ArchivePasswords {
			known[p] = true
		}
		list := slices.Clone(cfg.ArchivePasswords)
		added := 0
		for _, p := range passwords {
			p = strings.TrimSpace(p)
			if p == "" || known[p] {
				continue
			}
			if submitted && (len(p) > maxSubmittedPasswordLen || added == maxSubmittedPasswords || len(list) >= maxArchivePasswords) {
				continue
			}
			list = append(list, p)
			known[p] = true
			added++
		}
		cfg.ArchivePasswords = list
		return added > 0
	})
	if err != nil {
		log.Printf("could not store the passwords a submission brought along: %v", err)
	}
}
