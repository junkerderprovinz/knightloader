package app

// One task at a time: reading the list, editing a task, checking a link, taking
// a task away, and the two helpers everything else uses to persist a change and
// put it on screen.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/checksum"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/dedupe"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/usenet/local"
)

// Tasks returns a snapshot sorted oldest-first. The rows of one yt-dlp link
// share a creation time, and the order has to hold between two calls for the
// background watch's tag to match.
func (a *App) Tasks() []*core.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	all := make([]*core.Task, 0, len(a.tasks))
	for _, t := range a.tasks {
		all = append(all, t)
	}
	return a.listCopiesLocked(all)
}

// WithTasks runs fn with the task list while no task change can be broadcast.
// A stream that fn registers and sends the list to gets every later change
// after the list, never ahead of it.
func (a *App) WithTasks(fn func([]*core.Task)) {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	fn(a.Tasks())
}

// TasksOf is Tasks narrowed to the rows named by ids and the other rows of
// their links, which a send that staged them only names the first of.
func (a *App) TasksOf(ids []string) []*core.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.listCopiesLocked(a.sharingLinksLocked(ids))
}

// listCopiesLocked copies tasks as the list shows them, oldest first. Caller
// holds a.mu.
func (a *App) listCopiesLocked(tasks []*core.Task) []*core.Task {
	now := time.Now()
	out := make([]*core.Task, 0, len(tasks))
	for _, t := range tasks {
		c := *t
		// The task keeps the last rate it was given, which stands after a
		// torrent's readings stop.
		if c.UploadSpeed != 0 {
			c.UploadSpeed = a.tally.uploadRate(c.ID, now)
		}
		// An undispatched task has no mode yet, but "free or premium" is asked
		// while it waits. It is derived on the copy only, since a login can
		// change it; dispatch writes the real value.
		if c.Mode == core.ModeUnknown {
			c.Mode = a.modeForLocked(&c, c.Resolver)
		}
		out = append(out, &c)
	}
	sortByAge(out)
	return out
}

// SetPackage moves tasks into a package (an empty name ungroups them). A
// variant family moves together even when only one of its ids is named, and
// files already on disk stay where they are (keepFoldersLocked): the folder
// belongs to the package they leave, which may have more in it.
func (a *App) SetPackage(ids []string, pkg string) {
	pkg = strings.TrimSpace(pkg)
	a.mu.Lock()
	members := a.sharingLinksLocked(ids)
	a.keepFoldersLocked(members, func(t *core.Task) { t.Package = pkg })
	copies := make([]taskCopy, 0, len(members))
	for _, t := range members {
		t.Package = pkg
		copies = append(copies, a.copyLocked(t))
	}
	a.mu.Unlock()
	a.publishTasks(copies)
}

// sharingLinksLocked returns the tasks named by ids and their variant
// families, oldest first. The rows of one yt-dlp link are one folder on disk,
// so they move together although staging hands back only the first. Caller
// holds a.mu.
func (a *App) sharingLinksLocked(ids []string) []*core.Task {
	type family struct {
		url     string
		created int64
	}
	named := map[family]bool{}
	for _, id := range ids {
		if t := a.tasks[id]; t != nil {
			named[family{t.URL, t.CreatedAt.UnixNano()}] = true
		}
	}
	var members []*core.Task
	for _, t := range a.tasks {
		if named[family{t.URL, t.CreatedAt.UnixNano()}] {
			members = append(members, t)
		}
	}
	sortByAge(members)
	return members
}

// sameFamily reports whether two tasks are rows of one staged link: the
// variant rows of a yt-dlp link share its URL and its staging time. The same
// URL pasted again later is a link of its own, and its rows must not move a
// copy an earlier batch already downloaded into another folder.
func sameFamily(a, b *core.Task) bool {
	return a.URL == b.URL && a.CreatedAt.Equal(b.CreatedAt)
}

// keepFoldersLocked pins members to the folder each downloads to, by writing
// it into Dir, where the change about to be made to them would move that
// folder. It does so for every member of a folder one of them has already
// written to: a file there would otherwise be looked for where it is not, and
// the volumes of an archive are only unpacked together while they share one
// folder. Members of a folder none of them has touched follow the change.
// change is applied to copies only. Caller holds a.mu.
func (a *App) keepFoldersLocked(members []*core.Task, change func(*core.Task)) {
	folder := make(map[string]string, len(members))
	written := map[string]bool{}
	for _, t := range members {
		folder[t.ID] = a.dirFor(t)
		if a.hasFilesLocked(t) {
			written[folder[t.ID]] = true
		}
	}
	for _, t := range members {
		current := folder[t.ID]
		if t.Dir != "" || !written[current] {
			continue
		}
		moved := *t
		change(&moved)
		if a.dirFor(&moved) != current {
			t.Dir = current
		}
	}
}

// setAvailability records what a check learned about a link. Availability
// belongs to the link, not to a download attempt, so a staged link can be known
// dead before anything starts. The caller passes the typed reason it already
// has rather than it being parsed back out of msg.
func (a *App) setAvailability(id string, avail core.Availability, msg string, reason core.Reason) {
	code := reason.Code()
	if msg == "" {
		code = ""
	}
	a.recordAvailability(id, avail, reason, msg, code, nil)
}

// recordAvailability is setAvailability for a caller that knows the code its
// failure is worded by better than the reason does.
func (a *App) recordAvailability(id string, avail core.Availability, reason core.Reason,
	msg string, code core.ErrorCode, params map[string]string) {
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil {
		a.mu.Unlock()
		return
	}
	// A finished download proved the link, whatever a late check says.
	if t.Status == core.StatusDone {
		a.mu.Unlock()
		return
	}
	t.Online = avail
	// A late probe must not overwrite why a settled task failed, such as a
	// filter rule or a taken destination.
	if t.Status != core.StatusError {
		t.Reason = reason
		t.SetError(msg, code, params)
	}
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
}

// setTaskName records a name a probe found for a task still showing its URL as
// a placeholder (the convention stage and filename in app_links.go share).
//
// The guard is Name == URL rather than a status check: the task may be gone,
// or a download may have started and its progress stream supplied the real
// name, by the time a slow probe returns.
func (a *App) setTaskName(id, name string) {
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil || t.Name != t.URL {
		a.mu.Unlock()
		return
	}
	// A package that is still the URL path's guess (every YouTube watch page
	// guesses "watch") is re-derived from the real name, unless a package
	// member that is not a variant sibling already has a real name, which marks
	// a resolved batch. Unrelated links sharing a guessed package split apart
	// one by one as their probes answer. The returned copies are not needed:
	// the sibling loop below broadcasts the whole family.
	newPackage := t.Package
	if reguessPackageLocked(a.tasks, t, name) != nil {
		newPackage = t.Package
	}
	t.Name = name
	// The size may have come first, from the paste or a probe, and then the
	// name is all a copy needed to be recognised.
	var siblings []taskCopy
	for _, p := range a.foldLateMirrorsLocked(t, false) {
		if p != t {
			siblings = append(siblings, a.copyLocked(p))
		}
	}
	c := a.copyLocked(t)

	// Variant siblings take the same name and package so the family stays in
	// one folder.
	for _, other := range a.tasks {
		if other == t || !sameFamily(other, t) {
			continue
		}
		if other.Name == other.URL {
			other.Name = name
		}
		other.Package = newPackage
		siblings = append(siblings, a.copyLocked(other))
	}
	a.mu.Unlock()
	a.publish(&c)
	a.publishTasks(siblings)
	a.packagizeLate(id)
}

// reguessPackageLocked replaces a package that is still the URL path's guess
// with one built from the real name, and returns the tasks it changed.
//
// regressGuessedPackages (app_links.go) calls it too: nameBucket writes its
// package after taking a snapshot, so a probe answering in between finds no
// package to replace, and the write then files the named link under the guess.
//
// Caller holds a.mu.
func reguessPackageLocked(tasks map[string]*core.Task, t *core.Task, name string) []*core.Task {
	if !packageIsStillAGuess(t) || !noSiblingHasARealNameYet(tasks, t) {
		return nil
	}
	return setPackageLocked(tasks, t, sanitizeSegment(name))
}

// packageIsStillAGuess reports whether t's package was made up by the app
// rather than chosen, and may be replaced by a real name:
//
//   - the URL-path guess itself;
//   - no package at all, which is how nameBucket leaves a link still waiting
//     on a yt-dlp title probe (see awaitingMediaProbe, app_links.go).
//
// A package set by hand (ManualPackage), even an empty one, is never replaced.
func packageIsStillAGuess(t *core.Task) bool {
	if t.ManualPackage {
		return false
	}
	if strings.TrimSpace(t.Package) == "" {
		return true
	}
	guess := packageURLGuess(t)
	return guess != "" && t.Package == guess
}

// setPackageLocked files t in pkg, and with it its variant siblings
// (sameFamily), and returns every task it touched for the caller to save and
// broadcast.
//
// The five rows of one video must share one package to be one folder on disk.
// The siblings are created after a bucket is assembled, so they are in nobody's
// id list. A package picked by hand keeps the same rule through
// sharingLinksLocked. Caller holds a.mu.
func setPackageLocked(tasks map[string]*core.Task, t *core.Task, pkg string) []*core.Task {
	t.Package = pkg
	out := []*core.Task{t}
	for _, other := range tasks {
		if other != t && sameFamily(other, t) {
			other.Package = pkg
			out = append(out, other)
		}
	}
	return out
}

// packageURLGuess returns the package fileStem's URL-path fallback
// (app_links.go) would have produced for t at staging time, or "" when the URL
// does not parse or the stem is shorter than derivePackage's three-character
// minimum. It reads only t.URL: the caller knows t.Name equalled the URL, the
// condition under which fileStem falls back to the path.
func packageURLGuess(t *core.Task) string {
	u, err := url.Parse(t.URL)
	if err != nil {
		return ""
	}
	stem := strings.Trim(path.Base(u.Path), ".-_ ")
	if len(stem) < 3 {
		return ""
	}
	return sanitizeSegment(stem)
}

// noSiblingHasARealNameYet tells a package worth splitting a member out of from
// a resolved batch: every other task in t's package must still show its URL as
// its name. A crawled batch gets real names at staging, so one named member is
// enough to leave the package alone. Caller holds a.mu.
func noSiblingHasARealNameYet(tasks map[string]*core.Task, t *core.Task) bool {
	for _, other := range tasks {
		if other == t || other.Package != t.Package {
			continue
		}
		// A variant sibling is not a member of a resolved batch. Once a probe
		// has named the whole family, counting siblings would have every row
		// veto every other's rename.
		if sameFamily(other, t) {
			continue
		}
		if other.Name != other.URL {
			return false
		}
	}
	return true
}

// checkTimeout bounds one round of service checks. It is generous because a
// debrid provider asked about a hundred links does a hundred lookups itself.
const checkTimeout = 60 * time.Second

// RecheckTasks re-runs resolution and the availability check for collected
// tasks. An empty id list rechecks everything in the collector.
func (a *App) RecheckTasks(ids []string) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	all := len(ids) == 0

	a.mu.Lock()
	var targets []core.Task
	for id, t := range a.tasks {
		// A link the filter holds is not probed, or a rule meant to keep this
		// box away from a host would call it on every recheck.
		if t.Status == core.StatusCollected && !t.Skipped && (all || want[id]) {
			targets = append(targets, *t)
		}
	}
	a.mu.Unlock()
	if len(targets) == 0 {
		return
	}
	// One linkcheck burst for the call, retired one target at a time: the
	// endActivity calls below cover every exit exactly once.
	a.beginActivity(ActivityLinkCheck, len(targets))

	var hosters []checkedLink
	for i := range targets {
		t := targets[i]
		// The same ranked lookup staging uses, since the answer is written back
		// onto the task below; plain registry order would move a task back to
		// "direct" and undo the routing order.
		res := a.stagingResolverFor(t.URL, t.ResolverPin)
		if t.BrowserFile {
			res = a.fileResolverFor(t.URL, res)
		}
		if res == nil {
			msg, code, params := a.unhandledError(t.URL, "no backend handles this link")
			a.recordAvailability(t.ID, core.AvailOffline, core.ReasonUnsupported, msg, code, params)
			a.endActivity(ActivityLinkCheck, 1)
			continue
		}
		result, err := res.Resolve(a.confined(a.ctx, t.ID, t.URL), resolver.Request{URL: t.URL})
		if err != nil {
			// Uncheckable, not offline: resolving happens on this side, so the host
			// was never asked. Worded as staging words the same error.
			f := failure{err: err}
			reason := classify(f)
			code, params := codeFor(f, reason)
			a.recordAvailability(t.ID, core.AvailUncheckable, reason, err.Error(), code, params)
			a.endActivity(ActivityLinkCheck, 1)
			continue
		}
		named := false
		a.mu.Lock()
		if live := a.tasks[t.ID]; live != nil {
			live.Resolver = res.Info().ID
			// Most resolvers answer with the URL as a placeholder name (see the
			// matching guard in stage), which must not replace a real name the task
			// already picked up.
			if result.Name != "" && result.Name != t.URL && !namedTakeover(live) {
				named = live.Name == live.URL
				live.Name = result.Name
			}
		}
		a.mu.Unlock()
		if named {
			a.packagizeLate(t.ID)
		}
		if res.Info().ID == "direct" {
			// Our own HEAD: no account to spend, nothing to batch, and it brings
			// back the size.
			a.analyze(t.ID, result.DirectURL)
			a.endActivity(ActivityLinkCheck, 1)
			continue
		}
		hosters = append(hosters, checkedLink{id: t.ID, url: t.URL, resolved: result.DirectURL, routed: res})
	}
	open := map[string]bool{}
	for _, l := range a.checkHosterLinks(hosters, true) {
		open[l.id] = true
	}
	for _, l := range hosters {
		if open[l.id] {
			// Uncheckable rather than unknown: unknown means nobody has looked
			// yet. No error text, since uncheckable is not a failure.
			a.setAvailability(l.id, core.AvailUncheckable, "", core.ReasonUnknown)
		}
		a.endActivity(ActivityLinkCheck, 1)
	}
}

// checkedLink is one link a check asks about. On a recheck it also carries the
// backend the link is routed to and the target that backend resolved it to.
type checkedLink struct {
	id, url  string
	resolved string
	routed   resolver.Resolver
}

// checkHosterLinks asks what is behind links that are not plain files: the
// hoster's own client first, then on a recheck a debrid service that takes
// the link. Each is asked only about the links nothing before it
// could judge, and the links none could judge are returned. A recheck counts
// its links itself; otherwise each step counts the links it asks about.
func (a *App) checkHosterLinks(links []checkedLink, recheck bool) []checkedLink {
	links = a.askOwnClients(links, !recheck)
	if recheck {
		links = a.askServices(links)
	}
	return links
}

// askOwnClients has the hoster's own client say what is behind each link,
// whichever backend would fetch it. The hosters answer without a login too.
func (a *App) askOwnClients(links []checkedLink, count bool) []checkedLink {
	a.bmu.RLock()
	own := a.own
	a.bmu.RUnlock()
	groups := map[string][]checkedLink{}
	clients := map[string]resolver.Inspector{}
	var order []string
	var open []checkedLink
	for _, l := range links {
		id, client := a.ownClientFor(own, l.url)
		if client == nil {
			open = append(open, l)
			continue
		}
		if clients[id] == nil {
			clients[id] = client
			order = append(order, id)
		}
		groups[id] = append(groups[id], l)
	}
	for _, id := range order {
		open = append(open, a.inspectOwnLinks(id, groups[id], clients[id], count)...)
	}
	return open
}

// ownClientFor returns the client of KnightLoader's own that knows rawurl's
// hoster. A premium client claims nothing without its login, so the hosters
// KnightLoader signs in to are found by their links instead.
func (a *App) ownClientFor(own []*ownHoster, rawurl string) (string, resolver.Inspector) {
	for _, h := range own {
		if _, ok := h.normalize(rawurl); ok {
			if client, ok := h.res.(resolver.Inspector); ok {
				return h.id, client
			}
			return "", nil
		}
	}
	for _, res := range a.Registry.All(rawurl) {
		if client, ok := res.(resolver.Inspector); ok && !a.resolverOff(res.Info().ID) {
			return res.Info().ID, client
		}
	}
	return "", nil
}

// inspectOwnLinks writes down what one of KnightLoader's own hoster clients
// says about links, and returns the links it had no opinion on.
func (a *App) inspectOwnLinks(resolverID string, links []checkedLink, client resolver.Inspector, count bool) []checkedLink {
	if count {
		a.beginActivity(ActivityLinkCheck, len(links))
		defer a.endActivity(ActivityLinkCheck, len(links))
	}
	ctx, cancel := context.WithTimeout(a.ctx, checkTimeout)
	defer cancel()
	urls := make([]string, len(links))
	for i, l := range links {
		urls[i] = l.url
	}
	infos := client.Inspect(ctx, urls)
	var open []checkedLink
	for i, l := range links {
		var info resolver.LinkInfo
		if i < len(infos) {
			info = infos[i]
		}
		switch info.Availability {
		case core.AvailOffline:
			a.setAvailability(l.id, core.AvailOffline, "offline ("+resolverID+")", core.ReasonGone)
		case core.AvailOnline:
			a.setTaskName(l.id, info.Name)
			a.onUpdate(l.id, core.Update{Size: info.Size})
			a.holdIfDownloaded(l.id)
			a.setAvailability(l.id, core.AvailOnline, "", core.ReasonUnknown)
		default:
			open = append(open, l)
		}
	}
	return open
}

// askServices asks a debrid service whether each link is there: the one the
// link is routed to, or else the first that takes it. Each service is asked
// once for all its links, which is why resolver.Checker takes a slice: these
// services rate-limit by account or address.
func (a *App) askServices(links []checkedLink) []checkedLink {
	// Grouped by resolver id rather than by the resolver value, because a
	// resolver is a struct with a map in it and nothing says it is comparable.
	batches := map[string]*checkBatch{}
	var order []string
	var open []checkedLink
	for _, l := range links {
		res := a.checkerFor(l)
		if res == nil {
			open = append(open, l)
			continue
		}
		id := res.Info().ID
		b := batches[id]
		if b == nil {
			b = &checkBatch{res: res}
			batches[id], order = b, append(order, id)
		}
		b.links = append(b.links, l)
	}
	for _, id := range order {
		open = append(open, a.runCheck(batches[id])...)
	}
	return open
}

func (a *App) checkerFor(l checkedLink) resolver.Resolver {
	if _, ok := l.routed.(resolver.Checker); ok {
		return l.routed
	}
	for _, res := range a.Registry.All(l.url) {
		if _, ok := res.(resolver.Checker); ok {
			return res
		}
	}
	return nil
}

// checkBatch is one service's share of a recheck.
type checkBatch struct {
	res   resolver.Resolver
	links []checkedLink
}

// runCheck asks one service about its whole group, writes the verdicts back
// and returns the links it could not judge.
func (a *App) runCheck(b *checkBatch) []checkedLink {
	id := b.res.Info().ID
	if a.resolverOff(id) {
		return b.links
	}
	urls := make([]string, len(b.links))
	for i, l := range b.links {
		// The resolved target, which is what would actually be fetched.
		urls[i] = l.resolved
	}
	ctx, cancel := context.WithTimeout(a.ctx, checkTimeout)
	defer cancel()
	got, err := b.res.(resolver.Checker).Check(ctx, urls)
	if err != nil {
		// Never offline: a refused key must not make fifty live links look
		// deletable.
		log.Printf("%s could not check %d links: %v", id, len(urls), err)
		return b.links
	}
	var open []checkedLink
	for i, avail := range resolver.Answers(got, len(b.links)) {
		l := b.links[i]
		switch avail {
		case core.AvailOffline:
			// Names the service, so a hoster's verdict can be told from our own
			// HEAD.
			a.setAvailability(l.id, core.AvailOffline, "offline ("+id+")", core.ReasonGone)
		case core.AvailOnline:
			a.setAvailability(l.id, core.AvailOnline, "", core.ReasonUnknown)
		default:
			open = append(open, l)
		}
	}
	return open
}

// inspectHosterLinks fills in the name, size and state of collected links
// that are not plain files. A debrid service unlocks such a link but has no
// free way to name it.
func (a *App) inspectHosterLinks(ids []string) {
	var links []checkedLink
	a.mu.Lock()
	for _, id := range ids {
		if t := a.tasks[id]; t != nil && t.Status == core.StatusCollected && !t.Skipped {
			links = append(links, checkedLink{id: id, url: t.URL})
		}
	}
	a.mu.Unlock()
	a.checkHosterLinks(links, false)
}

// analyzeSlots bounds the plain file links probed at once, which one submission
// can bring by the thousand.
var analyzeSlots = make(chan struct{}, 64)

// analyze probes a plain file link with a HEAD request to fill in its size and
// record what the host said about it, updating the collected task in place.
func (a *App) analyze(id, rawurl string) {
	select {
	case analyzeSlots <- struct{}{}:
		defer func() { <-analyzeSlots }()
	case <-a.ctx.Done():
		return
	}
	req, err := http.NewRequestWithContext(a.confined(a.ctx, id, rawurl), http.MethodHead, rawurl, nil)
	if err != nil {
		return
	}
	// a.Probe carries the shared client policy and can be replaced in tests.
	probe := a.Probe
	// Without the browser's cookies a link behind a login would read as gone.
	if set := a.browserHeaderSet(id); len(set.Headers) > 0 {
		for name, value := range set.Attach(rawurl) {
			req.Header.Set(name, value)
		}
		// The shared client strips only credentials on a redirect, while
		// the Referer and the user agent are the browser's too.
		if c, ok := probe.(*http.Client); ok {
			probe = set.Client(c)
		}
	}
	resp, err := probe.Do(req)
	if err != nil && httpx.HungUp(err) {
		// Some servers, Hetzner's speed-test mirrors among them, hang up on any
		// HEAD and still answer a GET.
		get := req.Clone(req.Context())
		get.Method = http.MethodGet
		get.Header.Set("Range", "bytes=0-0")
		resp, err = probe.Do(get)
	}
	if err != nil {
		// A transport error says nothing about the file: the host was never
		// reached.
		a.setAvailability(id, core.AvailUncheckable, "", classify(failure{err: err}))
		return
	}
	resp.Body.Close()
	switch availabilityFor(resp.StatusCode) {
	case core.AvailOffline:
		a.setAvailability(id, core.AvailOffline,
			"offline (HTTP "+strconv.Itoa(resp.StatusCode)+")", classify(failure{status: resp.StatusCode}))
		return
	case core.AvailUncheckable:
		// No error text, as in the batch path; the typed reason is enough for
		// the availability cell.
		a.setAvailability(id, core.AvailUncheckable, "", classify(failure{status: resp.StatusCode}))
		return
	}
	a.setAvailability(id, core.AvailOnline, "", core.ReasonUnknown)
	size := resp.ContentLength
	if resp.StatusCode == http.StatusPartialContent {
		size = rangeTotal(resp.Header.Get("Content-Range"))
	}
	if size > 0 {
		a.onUpdate(id, core.Update{Size: size})
		a.holdIfDownloaded(id)
	}
}

// rangeTotal is the size of the whole file a "bytes a-b/size" Content-Range
// names, or 0 when it names none.
func rangeTotal(contentRange string) int64 {
	_, total, ok := strings.Cut(contentRange, "/")
	if !ok {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(total), 10, 64)
	return n
}

// holdIfDownloaded asks the history again about a collected link whose size
// was unknown at staging, which a mirror policy that compares sizes needs, or
// whose video a probe has just named, and moves the link to the rejected links
// when it repeats a download, a yt-dlp link with its whole family. A link the
// user restored from the history's own hold is left alone. It reports whether
// it held the link.
func (a *App) holdIfDownloaded(id string) bool {
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil || t.Skipped || (restoredLink(t) && t.SkipCode == skipDownloaded) || t.Status != core.StatusCollected {
		a.mu.Unlock()
		return false
	}
	cand, media, check := candidateOf(t), t.Media, t.DownloadedCheck
	a.mu.Unlock()

	v := a.downloadedVerdict(cand, media, check)
	if !v.Rejected {
		return false
	}
	a.mu.Lock()
	t = a.tasks[id]
	if t == nil || t.Skipped || t.Status != core.StatusCollected {
		a.mu.Unlock()
		return false
	}
	var held []taskCopy
	for _, x := range a.rowsOfLocked(t) {
		if !x.Skipped && x.Status == core.StatusCollected {
			holdForHistoryLocked(x, v)
			held = append(held, a.copyLocked(x))
		}
	}
	a.mu.Unlock()
	a.publishTasks(held)
	return true
}

// rowsOfLocked is t with the rest of its yt-dlp family, or t alone. Caller
// holds a.mu.
func (a *App) rowsOfLocked(t *core.Task) []*core.Task {
	if t.Variant == "" {
		return []*core.Task{t}
	}
	return a.familyLocked(t)
}

// probeYtdlpTitle asks the yt-dlp backend for a collected task's title and
// available formats without downloading anything, the yt-dlp counterpart to
// analyze. A failed probe leaves its reason on the pickers (failProbe), and
// the download's progress stream supplies the name later. A probe that
// answers also marks the link online (see applyProbeFormats).
func (a *App) probeYtdlpTitle(id, rawurl string) {
	tp, ok := a.ytdlpTitleProber()
	if !ok {
		// Filed like a probe that found nothing, or a link staged while
		// yt-dlp is switched off would never get a package.
		a.fileUnprobedMedia(id)
		a.failProbe(rawurl, ytdlpMissing)
		return
	}
	res, err := a.linkProbe(a.ctx, tp, rawurl, a.browserHeadersFor(id, rawurl), a.maySignIn(id), a.heldToInternet(rawurl))
	if err != nil {
		a.fileUnprobedMedia(id)
		a.failProbe(rawurl, err.Error())
		return
	}
	if res.PlainFile && a.restageAsFile(id, rawurl) {
		return
	}
	title := strings.TrimSpace(res.Title)
	if title == "" {
		a.fileUnprobedMedia(id)
	} else {
		a.setTaskName(id, title)
	}
	a.applyProbeFormats(rawurl, res.Formats)
	if a.setTaskMedia(id, dedupe.MediaKey(res.Extractor, res.ID)) {
		a.holdIfDownloaded(id)
	}
}

// setTaskMedia gives the rows of a task's family that fetch the video the
// identity a probe named, and reports whether that told them something new.
func (a *App) setTaskMedia(id, key string) bool {
	if key == "" {
		return false
	}
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil {
		a.mu.Unlock()
		return false
	}
	var changed []taskCopy
	for _, x := range a.rowsOfLocked(t) {
		if fetchesTheVideo(x) && x.Media != key {
			x.Media = key
			changed = append(changed, a.copyLocked(x))
		}
	}
	a.mu.Unlock()
	a.publishTasks(changed)
	return len(changed) > 0
}

// fetchesTheVideo reports whether a row downloads the video itself, which is
// what the media archive counts, rather than a picture or text beside it.
func fetchesTheVideo(t *core.Task) bool {
	kind, _ := variantDecode(t.Variant)
	return kind == "" || kind == ytdlp.VariantVideo || kind == ytdlp.VariantAudio
}

// restageAsFile hands a collected yt-dlp link that its probe found to be a
// plain file to the first backend that fetches addresses as they are, as one
// row: yt-dlp would save it under a guessed extension, and the side rows have
// nothing to fetch. The row is marked as a file, so routing it again on a
// restart does not end up at yt-dlp. It reports false, and leaves the family
// to yt-dlp, when no such backend may fetch the host or a row of the family
// has left the collector.
func (a *App) restageAsFile(id, rawurl string) bool {
	res := a.fileResolverFor(rawurl, nil)
	if res == nil {
		return false
	}
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil || t.Status != core.StatusCollected || t.Resolver != "ytdlp" {
		a.mu.Unlock()
		return false
	}
	family := a.familyLocked(t)
	var siblings []string
	enabled := false
	for _, x := range family {
		if x.Status != core.StatusCollected {
			a.mu.Unlock()
			return false
		}
		enabled = enabled || x.Enabled
		if x != t {
			siblings = append(siblings, x.ID)
		}
	}
	t.Resolver = res.Info().ID
	t.Mode = a.modeForLocked(t, t.Resolver)
	t.Variant, t.VariantOff, t.Ext = "", false, ""
	t.Enabled = enabled
	t.BrowserFile = true
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
	for _, sid := range siblings {
		a.removeTask(sid, EraseNothing)
	}
	a.wakeAutoConfirm()
	a.fileUnprobedMedia(id)
	a.analyze(id, rawurl)
	return true
}

// fileUnprobedMedia gives a media link a package after its title probe came
// back with nothing. The naming passes skip such a link while its probe runs
// (awaitingMediaProbe, app_links.go), so without this it would stay ungrouped.
// It applies the guess those passes would have: the URL path's last segment.
//
// A link that has meanwhile been named, filed or given a package by hand is
// left alone.
func (a *App) fileUnprobedMedia(id string) {
	a.mu.Lock()
	t := a.tasks[id]
	if t == nil || t.Name != t.URL || t.ManualPackage || strings.TrimSpace(t.Package) != "" {
		a.mu.Unlock()
		return
	}
	guess := packageURLGuess(t)
	if guess == "" {
		guess = catchAllPackage
	}
	changed := a.copiesLocked(setPackageLocked(a.tasks, t, sanitizeSegment(guess)))
	a.mu.Unlock()
	a.publishTasks(changed)
}

// availabilityFor reads a HEAD's status code as a statement about the link.
// Only 404 and 410 say the file is gone. Other errors (403, 405, 429, 503) are
// the host declining to answer, and the links are usually live.
func availabilityFor(status int) core.Availability {
	switch {
	case status == http.StatusNotFound || status == http.StatusGone:
		return core.AvailOffline
	case status >= 400:
		return core.AvailUncheckable
	}
	return core.AvailOnline
}

// taskCopy is a copy of a task taken under a.mu, to be published once the lock
// is let go. rev tells two copies of one task apart by the order they were
// taken in, which need not be the order their publishers get to run in.
type taskCopy struct {
	core.Task
	rev uint64
}

// copyLocked copies t for publish. Caller holds a.mu.
//
// A task that has left the done state loses its finish time here, on the live
// task, and not only in the store: the store keeps a stamp it is handed, so a
// restarted download that finished again before the next sweep would keep the
// time of its first finish.
func (a *App) copyLocked(t *core.Task) taskCopy {
	if t.Status != core.StatusDone {
		t.FinishedAt = time.Time{}
	}
	a.revision++
	return taskCopy{Task: *t, rev: a.revision}
}

// copiesLocked is copyLocked for a list. Caller holds a.mu.
func (a *App) copiesLocked(tasks []*core.Task) []taskCopy {
	out := make([]taskCopy, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, a.copyLocked(t))
	}
	return out
}

// publish writes a copy of a task to the store and out to every connected
// browser. It is what a caller holding a.mu cannot do itself.
//
// By the time it runs, the task may have been removed, and a newer copy of it
// may already have been published. Writing this one then would bring a removed
// download back on the next start, or put an older state back on the row and
// in the store. saveMu keeps removeTask's delete and every other publish from
// landing between the checks and the write.
func (a *App) publish(c *taskCopy) {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	if !a.listed(c.ID) || c.rev < a.saved[c.ID] {
		return
	}
	a.saved[c.ID] = c.rev
	_ = a.Store.Save(&c.Task)
	a.keepFinishTime(c)
	a.showLocked(c)
}

// keepFinishTime gives the live task the finish time the store stamped on c,
// so the list a client reads agrees with the row and with the broadcast. A
// task that has moved on since c was taken keeps what it has.
func (a *App) keepFinishTime(c *taskCopy) {
	if c.FinishedAt.IsZero() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if t := a.tasks[c.ID]; t != nil && t.Status == core.StatusDone && t.FinishedAt.IsZero() {
		t.FinishedAt = c.FinishedAt
	}
}

func (a *App) publishTasks(copies []taskCopy) {
	for i := range copies {
		a.publish(&copies[i])
	}
}

// show broadcasts a copy that is not worth a write, such as a torrent's live
// peer counts, in order with the published ones.
func (a *App) show(c *taskCopy) {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	if a.listed(c.ID) {
		a.showLocked(c)
	}
}

// showLocked broadcasts c unless a newer copy of the task has gone out already.
// Caller holds saveMu.
func (a *App) showLocked(c *taskCopy) {
	if c.rev < a.shown[c.ID] {
		return
	}
	a.shown[c.ID] = c.rev
	a.Hub.Broadcast("task", &c.Task)
}

// listed reports whether a task is still in the list. Caller holds saveMu.
func (a *App) listed(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.tasks[id]
	return ok
}

// TriBool is a bool a request may also send as null. A *bool decodes absent
// and null alike, but here absent means "leave this alone", null means "inherit
// the global", and true or false is the override. A plain bool would turn
// "inherit" into false and stop unpacking for every task.
type TriBool struct {
	// Set is whether the field was present in the request at all.
	Set bool
	// Value is the override, or nil for "inherit" when Set is true.
	Value *bool
}

func (t *TriBool) UnmarshalJSON(b []byte) error {
	t.Set = true
	if string(b) == "null" {
		t.Value = nil
		return nil
	}
	var v bool
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	t.Value = &v
	return nil
}

// MarshalJSON writes an override nobody set as null, never false.
func (t TriBool) MarshalJSON() ([]byte, error) { return json.Marshal(t.Value) }

// TaskOptions are the per-task overrides the UI can set. A nil field means
// "leave as it is", which keeps a partial edit from wiping the other values.
type TaskOptions struct {
	Dir *string `json:"dir,omitempty"`
	// ExtractDir is where the unpacked content goes; empty leaves it to the
	// settings.
	ExtractDir *string `json:"extractDir,omitempty"`
	Password   *string `json:"password,omitempty"`
	// DownloadPassword is the password a hoster's page asks for before handing
	// over the file, separate from Password, the archive password extraction
	// tries first.
	DownloadPassword *string `json:"downloadPassword,omitempty"`
	// Name is a rename typed by hand. It has to be one path segment (see
	// checkName) and is applied according to what the task is doing (see
	// renameLocked), unlike Filename, which is written as given and acted on
	// once the bytes stop. With both, Name wins.
	//
	// It is refused for more than one task, since one name for many rows would
	// point them all at one destination.
	Name *string `json:"name,omitempty"`
	// Comment is the note on the row; nothing in the app acts on it.
	Comment *string `json:"comment,omitempty"`
	// Priority is the absolute value, not a step.
	Priority *int `json:"priority,omitempty"`
	// Filename is the name the finished file is put under. The backend
	// downloads under its own name and the file is renamed once the bytes stop,
	// since the engine keys its .part file on its own name. An empty string
	// removes the override.
	Filename *string `json:"filename,omitempty"`
	// Chunks is how many connections this download opens. Zero defers to the
	// resolver's answer and the built-in default.
	Chunks *int `json:"chunks,omitempty"`
	// AutoExtract is the per-task unpacking switch, read at extraction time, so
	// turning it on for a finished download unpacks it now.
	AutoExtract TriBool `json:"autoExtract"`
	// VariantQuality is the sub-value of a variant row (see variantEncode): a
	// height cap or a track for video, a format or a track for audio. The
	// row's kind is never edited. An empty string means "no opinion"; nil
	// means leave alone.
	VariantQuality *string `json:"variantQuality,omitempty"`
	// AudioBitrate is the audio row's bitrate beside a format in
	// VariantQuality: what a conversion encodes to, or, for a format the source
	// has, the bitrate whose nearest track the row takes. An empty string
	// means the best track or ffmpeg's default; nil means leave alone.
	AudioBitrate *string `json:"audioBitrate,omitempty"`
	// SponsorBlock replaces the instance's SponsorBlock setting for a yt-dlp
	// row, an empty one turning it off for that row.
	SponsorBlock *ytdlp.SponsorBlock `json:"sponsorBlock,omitempty"`
	// Series files a yt-dlp video row as an episode of the show it names.
	Series *ytdlp.Series `json:"series,omitempty"`
}

// SetTaskOptions is setTaskOptions for options somebody picked, whose folders
// have to lie apart from the watched ones.
func (a *App) SetTaskOptions(ids []string, o TaskOptions) error {
	for _, dir := range []*string{o.Dir, o.ExtractDir} {
		if dir == nil {
			continue
		}
		if err := a.CheckPickedFolder(*dir); err != nil {
			return err
		}
	}
	return a.setTaskOptions(ids, o)
}

// setTaskOptions applies per-task overrides. A folder change on a running task
// only affects a later restart, and one for the unpacked content leaves alone
// what was already moved. A rename and the unpacking switch act at once on a
// finished download.
//
// A nil field is left alone: the properties panel edits a selection and sends
// only what changed.
func (a *App) setTaskOptions(ids []string, o TaskOptions) error {
	// Everything is validated before any task is touched, so a refusal never
	// leaves a selection half edited.
	if o.Dir != nil && *o.Dir != "" {
		if err := settings.Validate(a.DataDir, "the folder for this download", *o.Dir); err != nil {
			return err
		}
	}
	var extractDir string
	if o.ExtractDir != nil {
		extractDir = strings.TrimSpace(*o.ExtractDir)
		if err := settings.Validate(a.DataDir, "the folder for the unpacked files", extractDir); err != nil {
			return err
		}
	}
	var newName string
	if o.Filename != nil {
		newName = strings.TrimSpace(*o.Filename)
		if newName != "" {
			if !usableFilename(newName) {
				return fmt.Errorf("%q is not a file name; it has to be a single path segment", newName)
			}
			newName = rules.FileSegment(newName)
		}
	}
	var renameTo string
	if o.Name != nil {
		if len(ids) > 1 {
			return fmt.Errorf("a name belongs to one file, and %d are selected", len(ids))
		}
		name, err := checkName("download", *o.Name)
		if err != nil {
			return err
		}
		// What checkName lets through still passes the function a Packagizer
		// rename uses, so the two cannot write different names for one input.
		renameTo = rules.FileSegment(name)
	}
	if o.Chunks != nil && (*o.Chunks < 0 || *o.Chunks > rules.MaxChunks) {
		return fmt.Errorf("chunk count %d is outside 0..%d", *o.Chunks, rules.MaxChunks)
	}
	var sponsorBlock json.RawMessage
	if o.SponsorBlock != nil {
		raw, err := json.Marshal(o.SponsorBlock.Sanitize())
		if err != nil {
			return err
		}
		sponsorBlock = raw
	}
	var series json.RawMessage
	if o.Series != nil {
		raw, err := json.Marshal(o.Series.Sanitize())
		if err != nil {
			return err
		}
		series = raw
	}

	a.mu.Lock()
	var renameErr error
	var reprobe []string
	touched := map[string]*core.Task{}
	for _, id := range ids {
		t := a.tasks[id]
		if t == nil {
			continue
		}
		if o.Dir != nil {
			t.Dir = strings.TrimSpace(*o.Dir)
		}
		if o.Password != nil {
			t.Password = strings.TrimSpace(*o.Password)
		}
		if o.DownloadPassword != nil {
			t.DownloadPassword = strings.TrimSpace(*o.DownloadPassword)
		}
		if o.Comment != nil {
			t.Comment = strings.TrimSpace(*o.Comment)
		}
		if o.Chunks != nil {
			t.Chunks = *o.Chunks
		}
		if o.SponsorBlock != nil {
			t.SponsorBlock = sponsorBlock
		}
		if o.Series != nil {
			t.Series = series
		}
		// The bitrate first, since resolving the new pick reads it.
		if o.AudioBitrate != nil {
			t.AudioBitrate = strings.TrimSpace(*o.AudioBitrate)
		}
		if o.VariantQuality != nil {
			kind, _ := variantDecode(t.Variant)
			if kind == "" {
				kind = ytdlp.VariantVideo
			}
			t.Variant = variantEncode(kind, strings.TrimSpace(*o.VariantQuality))
		}
		if (o.VariantQuality != nil || o.AudioBitrate != nil) && t.Status == core.StatusCollected {
			// A new pick is a different file: its extension and size follow.
			if !a.reapplyProbeLocked(t) && !slices.Contains(reprobe, t.URL) {
				reprobe = append(reprobe, t.URL)
			}
		}
		if o.Filename != nil {
			t.Filename = newName
			if t.Status == core.StatusDone {
				_ = a.renameFinishedLocked(t)
			}
		}
		if o.Name != nil {
			// Returned after the save and broadcast, since the reason belongs on
			// the row too.
			renameErr = a.renameLocked(t, renameTo)
		}
		if o.AutoExtract.Set || o.ExtractDir != nil {
			// Across the whole volume set: the first volume is the one opened, so
			// an override on part02 alone would do nothing.
			for _, part := range a.volumeSetLocked(t) {
				if o.AutoExtract.Set {
					// A copy per task, so the rows do not share one pointer.
					part.AutoExtract = copyBool(o.AutoExtract.Value)
				}
				if o.ExtractDir != nil {
					part.ExtractDir = extractDir
				}
				touched[part.ID] = part
			}
		}
		touched[t.ID] = t
	}
	// Extraction is decided after every override has landed, so a multi-volume
	// selection is read as the user left it.
	if o.AutoExtract.Set {
		cfg := a.Settings.Get()
		for _, id := range ids {
			if t := a.tasks[id]; t != nil {
				if target := a.extractNowLocked(t, cfg); target != nil {
					touched[target.ID] = target
				}
			}
		}
	}
	copies := make([]taskCopy, 0, len(touched))
	for _, t := range touched {
		copies = append(copies, a.copyLocked(t))
	}
	a.mu.Unlock()
	a.publishTasks(copies)
	for _, u := range reprobe {
		a.spawn(func() { a.reprobeYtdlp(u) })
	}
	// Through SetPriority, which clamps, re-sorts and dispatches; last because it
	// takes the lock itself.
	if o.Priority != nil {
		a.SetPriority(ids, *o.Priority)
	}
	return renameErr
}

// renameLocked applies a rename asked for by hand, according to the task's
// status:
//
//	done             the file moves on disk and the row follows, since
//	                 extraction and checksums build their path from the name.
//	running          the backend holds the file open under its own name, so the
//	                 name is only recorded and the settle path applies it;
//	                 renaming now would orphan the .part file.
//	extracting       refused: the unpacker has the file open, and nothing would
//	                 carry a recorded name out once it lets go.
//	everything else  the row takes the name at once. The backend reports the
//	                 name it used when the download starts, and the override
//	                 is applied at the end.
//
// A torrent and one part of a multi-volume archive are refused in every state,
// since neither would ever take the name: the settle path skips the first and
// refuses the second. A refusal leaves the
// task as it was. Caller holds a.mu.
func (a *App) renameLocked(t *core.Task, want string) error {
	switch {
	case t.InfoHash != "":
		// The swarm asks for the files by the names the torrent gives them.
		return refuseRename("torrent", t.Name, "%s is a torrent, and a torrent names its own files", t.Name)
	case t.Status == core.StatusExtracting:
		return refuseRename("unpacking", t.Name, "%s is being unpacked; it can be renamed once that is over", t.Name)
	case len(a.volumeSetLocked(t)) > 1:
		return refuseRename("volume", t.Name,
			"%s is one part of a multi-volume archive, and the parts keep their names so it can be unpacked", t.Name)
	}
	// The override is always set: no backend accepts a destination file name,
	// so a rename is applied to the finished download.
	t.Filename = want
	switch t.Status {
	case core.StatusDone:
		if err := a.renameFinishedLocked(t); err != nil {
			return err
		}
		if t.Name == want {
			return nil
		}
		return fmt.Errorf("%s was not renamed", t.Name)
	case core.StatusRunning:
		return nil
	default:
		t.Name = want
		return nil
	}
}

// checkName refuses a name typed for a download or a package that cannot
// stand as one path segment. A separator is refused rather than cut: cut, a
// name typed as "Season 1/Episode 2" would quietly become one nobody typed.
// Characters only some file systems refuse are left to rules.FileSegment and
// sanitizeSegment, where every other name goes through too.
func checkName(what, name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", refuseRename("empty", name, "a %s cannot be renamed to nothing", what)
	case strings.ContainsAny(name, `/\`):
		return "", refuseRename("separator", name, "%q cannot name a %s: / and \\ separate folders", name, what)
	case strings.Trim(name, ".") == "":
		return "", refuseRename("dots", name, "%q cannot name a %s: there is nothing in it but dots", name, what)
	}
	return name, nil
}

// RenameRefusal is a rename turned down for a reason the interface words in
// the reader's language. Code names the reason: torrent, remote, unpacking,
// volume, empty, separator, dots, exists or dataFolder for a link, busy,
// folderExists or dataFolder for a package. Name is the file, folder or name
// it is about, and Error says the same in English for every other client.
type RenameRefusal struct {
	Code string
	Name string
	text string
	// err is the cause a task's row words, where there is one.
	err error
}

func (e *RenameRefusal) Error() string { return e.text }

func (e *RenameRefusal) Unwrap() error { return e.err }

func refuseRename(code, name, format string, args ...any) error {
	return &RenameRefusal{Code: code, Name: name, text: fmt.Sprintf(format, args...)}
}

// hasFilesLocked reports whether a task has put bytes on disk or been handed
// to a backend that is about to. Caller holds a.mu.
func (a *App) hasFilesLocked(t *core.Task) bool {
	switch t.Status {
	case core.StatusRunning, core.StatusExtracting, core.StatusDone:
		return true
	}
	return t.Loaded > 0 || a.started[t.ID]
}

// copyBool detaches a caller's pointer, so a value written onto several tasks
// is several values.
func copyBool(v *bool) *bool {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

// usableFilename reports whether a name is a single path segment, so it cannot
// escape the download folder.
func usableFilename(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

// renameFinishedLocked puts a finished download under the name a Packagizer
// rule or the user asked for. It only runs once the bytes have stopped, since
// the engine keys its .part file on its own name.
//
// A rename that cannot be done leaves the file alone and records why on the
// task, so the list never shows a name the disk does not have. The same reason
// is returned for a caller that is waiting for the answer. Caller holds a.mu.
func (a *App) renameFinishedLocked(t *core.Task) error {
	want := strings.TrimSpace(t.Filename)
	// A task whose name is still its URL has not been resolved, so there is no
	// file under the old name to move.
	if want == "" || t.Name == "" || t.Name == t.URL {
		return nil
	}
	refuse := func(err error) error {
		code, params := diskCode(err)
		t.SetError(err.Error(), code, params)
		return err
	}
	if !usableFilename(want) {
		return refuse(fmt.Errorf(renameErrorPrefix+"%s is not a single file name", strconv.Quote(want)))
	}
	from := t.File
	if from == "" {
		// Where the file is now: the working folder until the delivery has
		// moved it on, the destination after. The settle path renames before
		// that move.
		dir := a.workDirFor(t)
		if _, err := os.Lstat(filepath.Join(dir, diskName(t.Name))); err != nil {
			dir = a.dirFor(t)
		}
		from = filepath.Join(dir, diskName(t.Name))
		// The engine writes the requested name from the start, so the file can
		// be under it while the row's name is still the hoster's.
		if diskName(t.Name) != want {
			if _, err := os.Lstat(from); err != nil {
				if _, err := os.Lstat(filepath.Join(dir, want)); err == nil {
					from = filepath.Join(dir, want)
				}
			}
		}
	}
	to := filepath.Join(filepath.Dir(from), want)
	// A finished download is often already where the rename would put it,
	// since the engine wrote the requested name from the start. Comparing the
	// file itself rather than t.Name keeps a name learned from the server
	// from looking like a rename that is still owed.
	if filepath.Base(from) == want {
		return nil
	}
	if len(a.volumeSetLocked(t)) > 1 {
		// extract.SetKey groups volumes by name, and a fixed rule name would
		// give every part the same one and overwrite the set.
		return refuse(refuseRename("volume", t.Name, renameErrorPrefix+"%s is one part of a multi-volume archive", t.Name))
	}
	if a.barFile(to) != nil {
		return refuse(refuseDataFolder(want, filepath.Dir(to)))
	}
	// Checked first, since Rename replaces an existing destination on most
	// platforms.
	if _, err := os.Stat(to); err == nil {
		return refuse(refuseRename("exists", want, renameErrorPrefix+"%s already exists", to))
	}
	if err := os.Rename(from, to); err != nil {
		return refuse(fmt.Errorf(renameErrorPrefix+"%w", err))
	}
	a.noteMovedLocked(t.ID)
	t.Name = want
	if t.File != "" {
		t.File = to
	}
	if strings.HasPrefix(t.Error, renameErrorPrefix) {
		t.SetError("", "", nil)
	}
	return nil
}

// renameErrorPrefix marks the reasons a rename puts on a task, so the next
// rename that succeeds clears only its own.
const renameErrorPrefix = "not renamed: "

// Erase is what a removal from the list deletes from disk.
type Erase int

const (
	EraseNothing Erase = iota
	// EraseArchives deletes the archives that were unpacked and keeps what
	// they held, along with every other file.
	EraseArchives
	// EraseFiles deletes what was downloaded and what was unpacked from it.
	EraseFiles
)

// unpackedArchive reports whether t is an archive, or a part of one, that was
// unpacked without an error.
func unpackedArchive(t *core.Task) bool { return t.Unpack == core.UnpackDone }

// Remove drops a task from the list.
func (a *App) Remove(id string, erase Erase) {
	if a.removeTask(id, erase) {
		// The link may have been the last one a countdown was waiting for.
		a.wakeAutoConfirm()
	}
}

// downloadFolders are the folders t's files may be in: its own and its working
// folder, and every download and category folder, since the folder a task
// resolves to follows its name, package and category, which can change after
// its files were written.
func (a *App) downloadFolders(t *core.Task) []string {
	out := []string{a.dirFor(t), a.workDirFor(t), settings.FixedPrefix(a.defaultDir())}
	for _, c := range a.Settings.Get().Categories {
		if dir := strings.TrimSpace(c.Dir); dir != "" {
			out = append(out, settings.FixedPrefix(dir))
		}
	}
	return out
}

// removeTask is Remove without waking the auto-confirm countdowns, so a caller
// removing many rows wakes them once. It reports whether the row was in the
// collector, the only place a countdown looks.
func (a *App) removeTask(id string, erase Erase) (collected bool) {
	a.mu.Lock()
	t := a.tasks[id]
	deleteFiles := erase == EraseFiles || erase == EraseArchives && t != nil && unpackedArchive(t)
	collected = t != nil && t.Status == core.StatusCollected
	var own leftover
	var landed torrentLeftover
	var usenetPart, remotePart string
	var work []string
	var workFolders, ownFolders []string
	var taken bool
	var unpacked []core.UnpackOutput
	var unrecorded bool
	if t != nil && deleteFiles {
		own = a.ownFileLocked(t)
		if erase == EraseFiles {
			unpacked = a.ownOutputsLocked(t, map[string]bool{id: true})
			// An unpacking with nothing recorded, on the last part of its set:
			// only the log can say what was left.
			unrecorded = t.Unpack == core.UnpackDone && len(t.Unpacked) == 0 && len(a.volumeSetLocked(t)) == 1
		}
		usenetPart = a.usenetPartLocked(t)
		remotePart = a.partFileLocked(t)
		work, workFolders = t.WorkFiles, a.downloadFolders(t)
		// The working folder first, in case it lies inside the destination.
		ownFolders = []string{a.workDirFor(t), a.dirFor(t)}
		// A file deleted by hand frees its path for the next download of the
		// name, and the backend still deletes by the record it kept for t.
		taken = a.usedByOtherLocked(id, t.File)
		if !taken {
			landed = a.torrentLeftoverLocked(t)
		}
	}
	// A moved file is deleted where it is, by own and landed; the backend's
	// record names the old path, which another download may have taken since.
	backendFiles := deleteFiles && !a.movedFiles[id] && !taken
	delete(a.movedFiles, id)
	// Unfiled first, or the removed link would keep blocking its own re-add.
	a.forgetLinkLocked(t)
	delete(a.tasks, id)
	var named []taskCopy
	if t != nil {
		named = a.settleRemovedVariantLocked(t, deleteFiles)
	}
	if t != nil && erase != EraseFiles {
		named = append(named, a.keepSharedLocked(t)...)
	}
	delete(a.active, id)
	delete(a.started, id)
	delete(a.fellBack, id)
	delete(a.browserHeaders, id)
	delete(a.seedSaved, id)
	a.tally.forget(id)
	a.dequeueLocked(id)
	a.dispatchLocked()
	if t != nil {
		a.awaitStartLocked(id)
	}
	a.mu.Unlock()
	var usenetJob string
	if t != nil {
		usenetJob = local.LinkJob(t.URL)
	}
	if usenetJob != "" && deleteFiles {
		a.haltUsenetCheck(usenetJob)
	}
	if t != nil {
		a.backendFor(t.Resolver).Remove(id, backendFiles)
		a.dropCrossSeeds(t, deleteFiles)
		// The engine only deletes files of transfers it still knows, and it
		// forgets them all on a restart. So does yt-dlp.
		own.drop(id)
		landed.drop()
		if usenetPart != "" {
			local.RemovePart(usenetPart)
		}
		if remotePart != "" {
			if err := fsretry.Remove(remotePart); err != nil && !os.IsNotExist(err) {
				log.Printf("could not delete %s: %v%s", remotePart, err, taskTag(id))
			}
		}
		ytdlp.Discard(id, workFolders, work, a.usedByOther)
		for _, o := range unpacked {
			dropUnpacked(o, id)
		}
		for _, f := range append([]string{own.path}, work...) {
			dropEmptyFolders(f, ownFolders, workFolders)
		}
		if unrecorded {
			log.Printf("left what unpacking %s wrote where it is: nothing records which files that was%s", t.Name, taskTag(id))
		}
	}
	for i := range named {
		a.publish(&named[i])
	}
	if usenetJob != "" {
		// Without this download, what is left of the release may be ready for its check.
		a.spawn(func() { a.checkUsenetJob(usenetJob) })
	}
	// A copy published after this point finds the task gone (see publish).
	a.saveMu.Lock()
	_ = a.Store.Delete(id)
	delete(a.saved, id)
	delete(a.shown, id)
	a.Hub.Broadcast("removed", map[string]string{"id": id})
	a.saveMu.Unlock()
	return collected
}

// put stages a task: it enters the task map, the store and every connected
// browser.
//
// The mirror check and the insert are one critical section, so two pastes of
// the same file cannot both be told the link is new. It returns the entry that
// refused the link, so the caller can say which download it was folded into.
func (a *App) put(t *core.Task) (dedupe.Match, bool) {
	a.mu.Lock()
	if m := a.dupes.Check(linkEntry(t)); m.Seen() {
		a.mu.Unlock()
		return m, false
	}
	if t.ID == "" {
		t.ID = a.freshIDLocked()
	}
	a.tasks[t.ID] = t
	a.dupes.Add(linkEntry(t))
	a.markPremiumLocked(t)
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
	// Fired here, where every link enters, so new staging paths get the event
	// too; outside the lock and after the broadcast.
	a.fireLinkAdded(c.Task)
	return dedupe.Match{}, true
}

// linkEntry describes a task to the mirror set. An unresolved task's name is
// still its URL, which the set reads as "not known yet".
func linkEntry(t *core.Task) dedupe.Entry {
	return dedupe.Entry{ID: t.ID, URL: dedupeURL(t.URL), Name: t.Name, Size: t.Size}
}

// forgetLinkLocked takes a task's link out of the mirror set, but only while
// the set still points at that task; a re-added link's successor must keep
// blocking copies. Caller holds a.mu.
func (a *App) forgetLinkLocked(t *core.Task) {
	if t == nil || a.dupes == nil {
		return
	}
	u := dedupeURL(t.URL)
	if m := a.dupes.Check(dedupe.Entry{URL: u}); m.Verdict == dedupe.Duplicate && m.Of.ID == t.ID {
		a.dupes.Remove(u)
	}
}

// verifyTask checks a finished file against a checksum when one is available:
// a hash in the file name, or a sums file downloaded alongside it. A download
// that cannot be verified is left unmarked rather than shown as passing.
func (a *App) verifyTask(id, path string) {
	name := filepath.Base(path)
	dir := filepath.Dir(path)

	var sum checksum.Sum
	if s, ok := checksum.FromName(name); ok {
		sum = s
	} else if s, ok := a.sumFromSiblingFile(dir, name); ok {
		sum = s
	} else {
		return
	}

	ok, err := checksum.Verify(path, sum)
	verdict := "ok"
	if err != nil {
		// Tagged with the task id so the per-download log card finds it (see
		// taskTag).
		log.Printf("checksum %s: %v%s", name, err, taskTag(id))
		return
	}
	if !ok {
		verdict = "failed"
		log.Printf("checksum mismatch for %s%s", name, taskTag(id))
	}

	a.mu.Lock()
	t := a.tasks[id]
	if t == nil {
		a.mu.Unlock()
		return
	}
	t.Checksum = verdict
	c := a.copyLocked(t)
	a.mu.Unlock()
	a.publish(&c)
	// Only a mismatch fires; an unreadable hash is unverified, not wrong (see
	// script.TriggerChecksumFailed).
	if !ok {
		a.fireChecksumFailed(c.Task)
	}
}

// sumFromSiblingFile looks for a checksum listing that arrived with the batch
// and pulls this file's entry out of it.
func (a *App) sumFromSiblingFile(dir, name string) (checksum.Sum, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return checksum.Sum{}, false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var parse func(io.Reader) ([]checksum.Sum, error)
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".sfv":
			parse = checksum.ParseSFV
		case ".md5", ".sha1", ".sha256", ".sha256sum", ".md5sum":
			parse = checksum.ParseHashFile
		default:
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		sums, err := parse(f)
		f.Close()
		if err != nil {
			// Both parsers reject the whole file over one bad line, which would
			// otherwise look like no checksum file at all.
			log.Printf("checksum file %s is unusable: %v", e.Name(), err)
			continue
		}
		for _, s := range sums {
			if strings.EqualFold(filepath.Base(s.Name), name) {
				return s, true
			}
		}
	}
	return checksum.Sum{}, false
}
