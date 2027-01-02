// Package ytdlp is the media-extraction backend: it delegates the download to
// the yt-dlp binary (which handles ~1800 sites incl. HLS/DASH muxing) and
// mirrors yt-dlp's progress into KnightLoader tasks.
package ytdlp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/filemode"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/mediatools"
	"github.com/junkerderprovinz/knightloader/internal/nowindow"
	"github.com/junkerderprovinz/knightloader/internal/realpath"
	"github.com/junkerderprovinz/knightloader/internal/workdir"
)

type Backend struct {
	// bin, ffmpeg, ffprobe and deno are guarded by mu, since SetBinary,
	// SetFFmpeg and SetDeno change them while runs start.
	bin     string
	ffmpeg  string
	ffprobe string
	deno    string
	dir     string

	onUpdate func(taskID string, u core.Update)

	// RateLimit, when set, returns the current download limit in bytes/s
	// (0 = unlimited); applied per spawn via --limit-rate.
	RateLimit func() int64

	// Dir returns the destination for a task; nil or an empty result falls back
	// to the backend's default directory.
	Dir func(taskID string) string

	// Way, when set, makes the way one run reaches the network by, which leads
	// no further inside than limit. sockets asks for one that takes WebSockets.
	// Without it yt-dlp connects on its own.
	Way func(limit httpx.Scope, sockets bool) (Way, error)

	// Confine, when set, limits how far inside the network the runs for a task
	// may go, beside the limit its link sets.
	Confine func(ctx context.Context, taskID string) context.Context

	// Options, when set, returns the yt-dlp configuration for one task, since
	// the variant rows of one source URL each need their own. nil, or a zero
	// return, means Options{}.
	Options func(taskID string) Options

	// Sessions, when set, returns the cookies.txt that goes along with every
	// run for rawurl, or "": the session of a site that plays nothing without
	// one, such as Patreon. A hook rather than an Options field, since Options
	// ends up in settings.json and the diagnostics bundle.
	Sessions func(rawurl string) string

	// SignIn, when set, returns the cookies.txt to try once more with after a
	// run for rawurl failed for want of a sign-in (NeedsSignIn), or "". A
	// session is kept back until then because a site such as YouTube flags
	// accounts that download a lot while signed in.
	SignIn func(rawurl string) string

	// MaySignIn, when set, reports whether a task's runs may carry the
	// sessions of Sessions and SignIn, which are the owner's. Without it no
	// run carries one. A probe carries them when its context says so (see
	// WithSignIn).
	MaySignIn func(taskID string) bool

	// Headers, when set, returns the request headers a browser handed over
	// with a task for rawurl, or nil: Cookie, Referer and User-Agent (see
	// browserArgs).
	Headers func(taskID, rawurl string) map[string]string

	// Client is what the sites in players are asked through (see embed.go).
	// Nil uses a client of the package's own.
	Client *http.Client

	// InUse, when set, reports whether a task other than taskID still has
	// path. Remove leaves such a file where it is.
	InUse func(taskID, path string) bool

	// Placing, when set, returns how a subtitle row's files are put in the
	// task's folder: the collision policy of its category. Nil places them
	// under collide.DefaultPolicy.
	Placing func(taskID string) workdir.Options

	mu   sync.Mutex
	runs map[string]*runState
	url  map[string]string // for resume
	// streams are the tasks handed over as a stream with DownloadStream.
	streams map[string]embedded
	// parts is every file a task's runs said they wrote, kept across a pause
	// until the task finishes, so a removal with files finds what an
	// unfinished download left (see Remove). Each one also goes to the task
	// as Update.WorkFile, which is what is left of the list after a restart.
	parts map[string]*taskParts

	// answered is the binary that last answered --version, so Available
	// spawns it again only once the file changes. checking is set while a
	// slow check runs in the background.
	answered mediatools.Binary
	checking bool
}

// taskParts is what a task's runs wrote and the folder they wrote it in, the
// one Discard holds them to.
type taskParts struct {
	folder string
	files  []string
}

// runState is one yt-dlp process of a task: cancel stops it, and ended is
// closed once the process has exited and its files are settled. live is set,
// under Backend.mu, once the process reports a live stream it is recording,
// and discard once a removal with files stops it.
type runState struct {
	cancel  context.CancelFunc
	ended   chan struct{}
	live    bool
	discard bool
	// page is the video pageVideo found behind the link, once yt-dlp said it
	// does not know the site.
	page *embedded
}

// concurrentFragments is how many fragments of one video yt-dlp fetches at
// once, the value yt-dlp's own documentation uses. It is not a setting; the
// speed limit covers anyone who wants a slower download.
const concurrentFragments = 4

func NewBackend(bin, dir string, onUpdate func(taskID string, u core.Update)) *Backend {
	return &Backend{
		bin: bin, dir: dir, onUpdate: onUpdate,
		runs:    map[string]*runState{},
		url:     map[string]string{},
		streams: map[string]embedded{},
		parts:   map[string]*taskParts{},
	}
}

// availableTimeout bounds the spawn Available makes. A half-written,
// quarantined or unreachable binary hangs instead of failing, and Available
// runs inside app.rewireBackends on every account save and sweep tick; a
// start slower than this gets checkSlowly. Tests shorten it.
var availableTimeout = 10 * time.Second

// availableSlowTimeout bounds the check that carries on in the background
// after the quick one ran out of time: a one-file build unpacks itself on a
// cold start, which on a slow disk takes far longer than availableTimeout.
var availableSlowTimeout = 2 * time.Minute

// SetBinary makes the runs started from now on use bin. A run already going
// keeps the binary it started with.
func (b *Backend) SetBinary(bin string) {
	b.mu.Lock()
	b.bin = bin
	b.mu.Unlock()
}

func (b *Backend) binary() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.bin
}

// SetFFmpeg names the ffmpeg yt-dlp merges and converts with and the ffprobe
// Options.Measure reads a finished file with. An empty ffmpeg leaves yt-dlp to
// find its own on PATH, and an empty ffprobe means "ffprobe" on PATH.
func (b *Backend) SetFFmpeg(ffmpeg, ffprobe string) {
	b.mu.Lock()
	b.ffmpeg, b.ffprobe = ffmpeg, ffprobe
	b.mu.Unlock()
}

func (b *Backend) ffmpegArgs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ffmpeg == "" {
		return nil
	}
	return []string{"--ffmpeg-location", b.ffmpeg}
}

// SetDeno names the Deno yt-dlp solves YouTube's player challenges with. An
// empty path adds no flag, so yt-dlp looks for one itself and runs without it
// when there is none.
func (b *Backend) SetDeno(path string) {
	b.mu.Lock()
	b.deno = path
	b.mu.Unlock()
}

// denoArgs relies on yt-dlp splitting RUNTIME:PATH at the first colon, which
// keeps a Windows drive letter in the path.
func (b *Backend) denoArgs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.deno == "" {
		return nil
	}
	return []string{"--js-runtimes", "deno:" + b.deno}
}

func (b *Backend) ffmpegBinary() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ffmpeg == "" {
		return "ffmpeg"
	}
	return b.ffmpeg
}

func (b *Backend) ffprobeBinary() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ffprobe == "" {
		return "ffprobe"
	}
	return b.ffprobe
}

// Available reports whether the yt-dlp binary runs.
func (b *Backend) Available() bool {
	bin := b.binary()
	id, known := mediatools.Identify(bin)
	b.mu.Lock()
	if known && b.answered == id {
		b.mu.Unlock()
		return true
	}
	busy := b.checking
	b.mu.Unlock()
	if busy {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), availableTimeout)
	defer cancel()
	err := nowindow.CommandContext(ctx, bin, "--version").Run()
	switch {
	case err == nil:
		b.remember(id, known)
		return true
	case known && ctx.Err() == context.DeadlineExceeded:
		b.checkSlowly(bin, id)
	}
	return false
}

// checkSlowly gives a yt-dlp that ran out of the quick check's time a longer
// one in the background. Once it answers, the next Available takes it.
func (b *Backend) checkSlowly(bin string, id mediatools.Binary) {
	b.mu.Lock()
	b.checking = true
	b.mu.Unlock()
	limit := availableSlowTimeout
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		ok := nowindow.CommandContext(ctx, bin, "--version").Run() == nil
		b.mu.Lock()
		b.checking = false
		b.mu.Unlock()
		if ok {
			b.remember(id, true)
		}
	}()
}

func (b *Backend) remember(id mediatools.Binary, known bool) {
	if !known {
		return
	}
	b.mu.Lock()
	b.answered = id
	b.mu.Unlock()
}

// Trust has Available take id without running it, until its file changes.
func (b *Backend) Trust(id mediatools.Binary) {
	b.mu.Lock()
	b.answered = id
	b.mu.Unlock()
}

// Distrust has the next Available run id again. It reports false, and changes
// nothing, when another yt-dlp has answered since.
func (b *Backend) Distrust(id mediatools.Binary) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.answered != id {
		return false
	}
	b.answered = mediatools.Binary{}
	return true
}

// Answered is the yt-dlp Available last took.
func (b *Backend) Answered() mediatools.Binary {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.answered
}

// Uses reports whether id is the file the next run starts.
func (b *Backend) Uses(id mediatools.Binary) bool {
	now, ok := mediatools.Identify(b.binary())
	return ok && now == id
}

func (b *Backend) Download(taskID, url string, _ map[string]string, _ int) {
	b.mu.Lock()
	b.url[taskID] = url
	b.mu.Unlock()
	b.launch(taskID, url)
}

// launch starts run on a goroutine of its own, registered before it goes, so
// a Halt that comes straight after finds it.
func (b *Backend) launch(taskID, url string) {
	ctx, r := b.register(taskID)
	go b.runAs(ctx, r, taskID, url)
}

// register records a new run of taskID.
func (b *Backend) register(taskID string) (context.Context, *runState) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &runState{cancel: cancel, ended: make(chan struct{})}
	b.mu.Lock()
	b.runs[taskID] = r
	b.mu.Unlock()
	return ctx, r
}

func (b *Backend) run(taskID, url string) {
	ctx, r := b.register(taskID)
	b.runAs(ctx, r, taskID, url)
}

// runAs sends the run's last update only after ended is closed: the app takes
// a task off a backend that gave up on its link from inside that update, and a
// Remove that waits for the run would otherwise wait for itself.
func (b *Backend) runAs(ctx context.Context, r *runState, taskID, url string) {
	u, report := b.attempt(ctx, r, taskID, url, "", false)
	if report && u.Unsupported {
		within := ctx
		if b.Confine != nil {
			within = b.Confine(ctx, taskID)
		}
		video, ok := b.pageVideo(within, url)
		switch {
		case ctx.Err() != nil:
			report = false
		case ok:
			r.page = &video
			u, report = b.attempt(ctx, r, taskID, url, "", false)
		}
	}
	browser := report && u.Status == core.StatusError && heldByCloudflare(u.Err)
	if browser {
		u, report = b.attempt(ctx, r, taskID, url, "", true)
	}
	if report && u.Status == core.StatusError && NeedsSignIn(u.Reason) && b.maySignIn(taskID) {
		if jar := b.signInSession(url); jar != "" {
			u, report = b.attempt(ctx, r, taskID, url, jar, browser)
		}
	}
	r.cancel()
	b.mu.Lock()
	if b.runs[taskID] == r {
		delete(b.runs, taskID)
	}
	if report && u.Status == core.StatusDone {
		// A finished file belongs to the task, and the app deletes it by the
		// path it recorded.
		delete(b.parts, taskID)
	}
	b.mu.Unlock()
	close(r.ended)
	if report {
		b.onUpdate(taskID, u)
	}
}

// attempt runs yt-dlp once and returns the update it ended with, or false when
// a Pause or Remove stopped it and there is nothing to report. signIn, when
// set, is the session it runs with in place of the one that always goes
// along. browser has the page fetched as a browser would (see asBrowser).
func (b *Backend) attempt(ctx context.Context, r *runState, taskID, url, signIn string, browser bool) (core.Update, bool) {
	cancel := r.cancel
	dir := b.dir
	if b.Dir != nil {
		if d := b.Dir(taskID); d != "" {
			dir = d
		}
	}
	// yt-dlp takes a relative template to lie below its home path (see command).
	dir, err := filepath.Abs(dir)
	if err != nil {
		return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}, true
	}
	var opts Options
	if b.Options != nil {
		opts = b.Options(taskID)
	}
	opts = opts.Sanitize()
	// yt-dlp overwrites a subtitle file of the same name whatever wrote it, so
	// a subtitle row writes into a folder of its own and placeSubtitles puts
	// the files in place under the collision policy.
	out := dir
	if opts.Variant == VariantSubtitle {
		out = filepath.Join(dir, subtitleStagePrefix+taskID)
		defer os.RemoveAll(out)
	}
	if err := os.MkdirAll(out, filemode.Dir); err != nil {
		return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}, true
	}
	began, err := clockOf(out)
	if err != nil {
		return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}, true
	}
	if b.Confine != nil {
		ctx = b.Confine(ctx, taskID)
	}
	// A stream's address may not lead further in than the link it came from.
	ctx = httpx.Confine(ctx, limitOf(ctx, url))
	target := url
	stream, unwrapped, err := b.streamOf(ctx, r, taskID, url)
	if err != nil {
		if ctx.Err() != nil {
			return core.Update{}, false // cancelled by Pause/Remove
		}
		u := core.Update{Status: core.StatusError, Err: err.Error()}
		if errors.Is(err, errEmbedGone) {
			u.Reason = core.ReasonGone
		}
		return u, true
	}
	args := buildArgs(out, opts)
	if unwrapped {
		target = stream.url
		args = append(args, stream.args()...)
	}
	var sent map[string]string
	if b.Headers != nil {
		sent = b.Headers(taskID, url)
	}
	jar := signIn
	if jar == "" && b.maySignIn(taskID) {
		jar = b.session(url)
	}
	jar = withBrowserCookies(jar, url, sent["Cookie"], time.Now())
	// The cookie file lives exactly as long as yt-dlp: written before the
	// spawn, removed by the deferred cleanup on every exit path.
	if jar != "" {
		path, cleanup, err := writeCookieFile("", jar)
		defer cleanup()
		if err != nil {
			// Fatal rather than running anonymously a task that was set up
			// to be logged in.
			return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}, true
		}
		args = append(args, "--cookies", path)
	}
	args = append(args, browserArgs(sent)...)
	if browser {
		args = append(args, asBrowser...)
	}
	args = append(args, b.ffmpegArgs()...)
	args = append(args, b.denoArgs()...)
	if b.RateLimit != nil {
		if lim := b.RateLimit(); lim > 0 {
			// --limit-rate applies per fragment connection, so the limit is
			// divided among them. The floor keeps a tiny limit from becoming
			// 0, which yt-dlp reads as unlimited.
			per := lim / concurrentFragments
			if per < 1 {
				per = 1
			}
			args = append(args, "--limit-rate", fmt.Sprint(per))
		}
	}
	cmd, closeWay, err := b.command(ctx, args, target)
	if err != nil {
		return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}, true
	}
	defer closeWay()
	// yt-dlp records and merges through ffmpeg, which shares its output.
	// Killing yt-dlp alone would leave ffmpeg writing, and the output open
	// until ffmpeg is done, which on a live stream is never.
	tree, err := newProcessTree(cmd)
	if err != nil {
		return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}, true
	}
	defer tree.close()
	cmd.Cancel = tree.kill
	var grace *time.Timer
	if opts.Live.Enabled {
		// A killed yt-dlp leaves a live recording as an unplayable .part; on
		// an interrupt it finishes the fragment and runs its post-processors.
		// Windows has no os.Interrupt, and a yt-dlp may ignore it, so the
		// whole tree is killed once liveStopGrace is up: os/exec's own kill
		// would end yt-dlp alone and leave ffmpeg recording. A recording
		// removed with its files has nothing worth finishing.
		cmd.Cancel = func() error {
			b.mu.Lock()
			discard := r.discard
			b.mu.Unlock()
			if discard {
				return tree.kill()
			}
			grace = time.AfterFunc(liveStopGrace, func() { _ = tree.kill() })
			return cmd.Process.Signal(os.Interrupt)
		}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return core.Update{Status: core.StatusError, Err: err.Error()}, true
	}
	var stderr lastWords
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			// Stopped before the process started, which is no failure.
			return core.Update{}, false
		}
		return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}, true
	}
	tree.started()
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning})

	// What finish acts on: the file yt-dlp produced, the subtitle files it
	// wrote, and whether a live limit ended the recording. written is every
	// file it wrote beside a download, or in place of one on the thumbnail,
	// subtitle and description rows. others is the further streams of a video
	// kept apart, the audio after the video.
	var (
		final     string
		written   []string
		others    []string
		subFiles  int
		guard     = newLiveGuard(opts.Live)
		stoppedBy string
		// already is a video found under its quality before it was fetched.
		// The run stops and finishes as when yt-dlp finds the file under its
		// own name.
		already bool
		// cut is set once SponsorBlock segments were cut out of the file.
		cut bool
		// geo is set when the stream turns out to be the site's stand-in for
		// a video this region may not see. The run stops and fails.
		geo bool
		// media is the address of the stream yt-dlp set out to fetch.
		media string
		// before is what the run named although it was there already, as a
		// line can say anything the site chose.
		before = map[string]fs.FileInfo{}
	)
	took := func(name string) {
		if fi, err := os.Lstat(name); err == nil && createdAt(fi).Before(began) && !b.owns(taskID, name) {
			if _, ok := before[name]; !ok {
				before[name] = fi
			}
			return
		}
		b.ownFile(taskID, dir, name)
		b.onUpdate(taskID, core.Update{Status: core.StatusRunning, WorkFile: name})
	}
	apart := opts.Variant == VariantVideo && opts.Embed.Separate
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024) // progress JSON lines can be long
	for sc.Scan() {
		line := sc.Text()
		if p, ok := parseProgress(line); ok {
			u := core.Update{Status: core.StatusRunning, Loaded: p.Downloaded, Size: p.Total, Speed: p.Speed}
			// A video kept apart keeps the name of its video while the audio
			// comes in.
			if p.Filename != "" && (!apart || final == "") {
				u.Name = opts.shown(filepath.Base(p.Filename))
			}
			if opts.Live.Enabled && p.Live {
				guard.begin(time.Now())
				b.mu.Lock()
				r.live = true
				b.mu.Unlock()
				// A recording has no total, so the note shows running time
				// and bytes instead.
				u.Note = guard.note(p.Downloaded)
				if stoppedBy == "" {
					if reason := guard.exceeded(p.Downloaded); reason != "" {
						stoppedBy = reason
						// Interrupts yt-dlp; the loop keeps reading so the
						// finalised file is still reported.
						cancel()
					}
				}
			}
			b.onUpdate(taskID, u)
			continue
		}
		if m, ok := strings.CutPrefix(line, mediaPrefix); ok {
			media = m
			if geoPlaceholder(media) {
				geo = true
				cancel()
			}
			continue
		}
		if planned, ok := strings.CutPrefix(line, plannedPrefix); ok {
			if writesTo(taskID, out, planned) {
				took(planned)
				if alreadyThere(planned) {
					already = true
					cancel()
				}
			}
			continue
		}
		if name, ok := downloadedBefore(line); ok && opts.VideoConvert != "" && writesTo(taskID, out, name) {
			// A conversion stopped halfway left the downloaded file, which
			// the run converts again.
			final = name
			continue
		}
		if name, ok := finishedFile(line); ok {
			if !writesTo(taskID, out, name) {
				continue
			}
			took(name)
			// Nothing is merged, so the first stream, the video, stays the
			// task's file and every one after it is a further file.
			if apart && final != "" {
				if name != final && !slices.Contains(others, name) {
					others = append(others, name)
				}
				continue
			}
			final = name
			b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: opts.shown(filepath.Base(name))})
			continue
		}
		if cutBySponsorBlock(line) {
			cut = true
			continue
		}
		if path, ok := wroteFile(line); ok && writesTo(taskID, out, path) {
			written = append(written, path)
			took(path)
		}
		if wroteSubtitle(line) {
			subFiles++
		}
		if opts.Variant == VariantSubtitle {
			if from, to, ok := convertedSubtitle(line, subtitleTarget(opts.SubtitleFormat)); ok && writesTo(taskID, out, to) {
				if final == from {
					final = to
				}
				for i, w := range written {
					if w == from {
						written[i] = to
					}
				}
				took(to)
			}
		}
	}
	scanErr := sc.Err()
	if scanErr != nil {
		// yt-dlp waits for somebody to read the rest before it ends.
		_, _ = io.Copy(io.Discard, stdout)
	}
	err = cmd.Wait()
	if grace != nil {
		grace.Stop()
	}
	if ctx.Err() != nil && stoppedBy == "" && !already && !geo {
		return core.Update{}, false // cancelled by Pause/Remove
	}
	if geo {
		b.discardRun(taskID, dir)
		return core.Update{
			Status: core.StatusError,
			Err:    "yt-dlp: the site shows this video only in some countries and sent a stand-in clip to this one",
			Reason: core.ReasonGeoBlocked,
		}, true
	}
	untouched := func(name string) bool {
		was, ok := before[name]
		if !ok {
			return false
		}
		fi, err := os.Lstat(name)
		return err == nil && fi.Size() == was.Size() && fi.ModTime().Equal(was.ModTime()) && createdAt(fi).Equal(createdAt(was))
	}
	if untouched(final) {
		final = ""
	}
	others = slices.DeleteFunc(others, untouched)
	written = slices.DeleteFunc(written, untouched)
	if final == "" {
		final = sidecarFile(opts.Variant, written)
	}
	done := func(note string) core.Update {
		u := b.finish(opts, url, final, subFiles, note, cut)
		if apart && u.Status == core.StatusDone {
			u.OtherFiles = keptApart(opts, final, others, written)
		}
		return u
	}
	if stoppedBy != "" {
		// A recording that hit its own limit is finished, with the reason on
		// the task.
		return done(stoppedBy), true
	}
	if already {
		b.discardRun(taskID, dir)
		final = ""
		return done(""), true
	}
	if err == nil && scanErr != nil {
		err = scanErr
	}
	if err == nil && opts.VideoConvert != "" && final != "" {
		converted, err := b.convertVideo(ctx, taskID, final)
		switch {
		case ctx.Err() != nil:
			return core.Update{}, false
		case err != nil:
			return core.Update{Status: core.StatusError, Err: err.Error()}, true
		}
		final = converted
	}
	if err != nil {
		raw := stderr.String()
		msg := errorLine(raw)
		if msg == "" {
			msg = err.Error()
		}
		// Diagnosed from the whole buffer, before errorLine cuts it down (see
		// diagnose.go).
		reason := Diagnose(raw)
		if reason == core.ReasonUnknown && geoRefusal(raw, media, target) {
			reason = core.ReasonGeoBlocked
		}
		return core.Update{
			Status: core.StatusError,
			Err:    "yt-dlp: " + msg,
			Reason: reason,
			// No extractor for the link means another backend should try
			// it, such as the plain HTTP fallback.
			Unsupported: notMine(msg),
		}, true
	}
	if opts.Variant == VariantSubtitle {
		return b.placeSubtitles(taskID, url, out, dir, opts, final, written, subFiles), true
	}
	return done(""), true
}

// discardRun deletes what the task's runs wrote into dir so far.
func (b *Backend) discardRun(taskID, dir string) {
	b.mu.Lock()
	var files []string
	if p := b.parts[taskID]; p != nil {
		files = slices.Clone(p.files)
	}
	b.mu.Unlock()
	Discard(taskID, []string{dir}, files, b.InUse)
}

// convertVideo encodes the video of file again as HEVC into an mkv beside it,
// copying every other stream, and returns the mkv. The row's note follows
// ffmpeg's progress, since the download itself is over at that point.
func (b *Backend) convertVideo(ctx context.Context, taskID, file string) (string, error) {
	to := strings.TrimSuffix(file, filepath.Ext(file)) + ".mkv"
	if to != file {
		to = freeName(to)
	}
	tmp := tempPath(to)
	duration := 0.0
	if m, err := probeMedia(ctx, b.ffprobeBinary(), file); err == nil {
		duration = m.Duration
	}
	cmd := nowindow.CommandContext(ctx, b.ffmpegBinary(), "-nostdin", "-y", "-loglevel", "error",
		"-i", file, "-map", "0", "-c", "copy", "-c:v", "libx265", "-crf", "24", "-preset", "medium",
		"-progress", "pipe:1", "-nostats", tmp)
	var stderr lastWords
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return file, fmt.Errorf("ffmpeg: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return file, fmt.Errorf("ffmpeg: %w", err)
	}
	const note = "converting to HEVC"
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Note: note})
	shown := -1
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		us, ok := strings.CutPrefix(sc.Text(), "out_time_us=")
		n, err := strconv.ParseFloat(us, 64)
		if !ok || err != nil || duration <= 0 {
			continue
		}
		if pct := min(int(n/1e6/duration*100), 99); pct != shown {
			shown = pct
			b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Note: fmt.Sprintf("%s, %d%%", note, pct)})
		}
	}
	if err := cmd.Wait(); err != nil {
		_ = os.Remove(tmp)
		if msg := errorLine(stderr.String()); msg != "" {
			return file, fmt.Errorf("ffmpeg: %s", msg)
		}
		return file, fmt.Errorf("ffmpeg: %w", err)
	}
	if err := os.Rename(tmp, to); err != nil {
		return file, fmt.Errorf("ffmpeg: %w", err)
	}
	if to != file {
		_ = os.Remove(file)
	}
	return to, nil
}

// downloadedBefore picks the path out of the line yt-dlp prints for a file it
// finds already downloaded under its own name.
func downloadedBefore(line string) (string, bool) {
	rest, ok := strings.CutPrefix(line, "[download] ")
	if !ok {
		return "", false
	}
	name, ok := strings.CutSuffix(rest, " has already been downloaded")
	return name, ok && name != ""
}

// keptApart lists what a video kept apart leaves beside its file, each where
// it ended up: the further streams, and the subtitles and cover written for
// them. A subtitle converted to srt is found under its new name, and what
// yt-dlp or finish removed again, an info json or a cover's original, is left
// out. A further stream's info json goes here, as finish removes the video's.
func keptApart(o Options, final string, others, written []string) []string {
	if needsInfoJSON(o) {
		for _, s := range others {
			_ = os.Remove(infoJSONPath(s))
		}
	}
	there := func(p string) bool {
		fi, err := os.Stat(p)
		return err == nil && fi.Mode().IsRegular()
	}
	var out []string
	for _, p := range append(slices.Clone(others), written...) {
		if p == final {
			continue
		}
		if !there(p) {
			if p = strings.TrimSuffix(p, filepath.Ext(p)) + ".srt"; !there(p) {
				continue
			}
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// subtitleStagePrefix names the folder a subtitle row writes into before its
// files are placed. The dot keeps it out of the way of media scanners.
const subtitleStagePrefix = ".knightloader-subs-"

// placeSubtitles moves the files a subtitle row wrote from stage to dir under
// the task's collision policy and finishes the row on where final landed, with
// the other languages as OtherFiles. A row whose every file was skipped
// fails the way a skipped download does.
func (b *Backend) placeSubtitles(taskID, link, stage, dir string, o Options, final string, written []string, subFiles int) core.Update {
	var mo workdir.Options
	if b.Placing != nil {
		mo = b.Placing(taskID)
	}
	var placed []string
	landed, skipped := "", ""
	for _, src := range written {
		rel, err := filepath.Rel(stage, src)
		if err != nil {
			return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}
		}
		res, err := workdir.Move(context.Background(), src, filepath.Join(dir, filepath.Dir(rel)), mo)
		if err != nil {
			return core.Update{Status: core.StatusError, Err: "yt-dlp: " + err.Error()}
		}
		if res.Skipped {
			if skipped == "" || src == final {
				skipped = filepath.Join(dir, rel)
			}
			continue
		}
		placed = append(placed, res.Path)
		if src == final {
			landed = res.Path
		}
	}
	if len(placed) == 0 && skipped != "" {
		// Named as finish names a placed row, or it keeps the staged .vtt
		// name from the progress lines.
		return core.Update{
			Status: core.StatusError,
			Name:   o.shown(strings.TrimSuffix(filepath.Base(skipped), filepath.Ext(skipped))),
			Err:    "not downloaded: " + skipped + " already exists",
			Code:   core.CodeFileExists,
			Params: map[string]string{"file": filepath.Base(skipped)},
		}
	}
	if landed == "" && len(placed) > 0 {
		landed = placed[len(placed)-1]
	}
	u := b.finish(o, link, landed, subFiles, "", false)
	if u.Status == core.StatusDone {
		for _, p := range placed {
			if p != landed {
				u.OtherFiles = append(u.OtherFiles, p)
			}
		}
	}
	return u
}

// liveStopGrace is how long a live recording gets after the interrupt to
// finalise its file before the process tree is killed. A var so the tests
// need not wait that long.
var liveStopGrace = 30 * time.Second

// finish handles a successful yt-dlp exit around the file it produced: NFO,
// measurement and the checks that turn a success into a failure (a subtitle
// row without subtitles, and optionally a file shorter than the source
// announced). stoppedBy, a live limit's reason, stays on the note. cut says
// SponsorBlock segments were cut out, which leaves the file shorter than
// announced on purpose.
//
// It does not take run's context: the live guard cancels that context to stop
// a recording, and ffprobe would then never run for capped downloads.
func (b *Backend) finish(o Options, link, final string, subFiles int, stoppedBy string, cut bool) core.Update {
	u := core.Update{Status: core.StatusDone, Speed: 0, Note: stoppedBy}
	// --no-warnings hides yt-dlp's note about a missing language, so the
	// subtitle files it wrote are the only evidence (see
	// Options.SubtitleStrict).
	if o.SubtitleStrict && o.Variant == VariantSubtitle && subFiles == 0 {
		langs := o.SubtitleLangs
		if langs == "" {
			langs = DefaultSubtitleLangs
		}
		u.Status = core.StatusError
		u.Err = "yt-dlp: no subtitles were written for " + langs
		return u
	}
	if final == "" {
		// A row that wrote nothing new.
		return u
	}
	// The progress lines counted one stream at a time, and the app deletes a
	// task's file only at the path and size the task recorded.
	if fi, err := os.Stat(final); err == nil && fi.Mode().IsRegular() {
		u.File, u.Size, u.Loaded = final, fi.Size(), fi.Size()
	}
	if o.Variant != VariantVideo && o.Variant != VariantAudio {
		// The row is named after its file, as the media rows are by their
		// progress lines, and shows the extension of its kind next to the
		// name (see core.Task.Ext). The NFO and the measurement describe
		// media, and an info json beside a thumbnail is the video row's.
		u.Name = o.shown(strings.TrimSuffix(filepath.Base(final), filepath.Ext(final)))
		if got := strings.TrimPrefix(filepath.Ext(final), "."); o.Variant == VariantSubtitle && servedAsAsked(o.SubtitleFormat) && got != o.SubtitleFormat {
			u.Note = joinNote(u.Note, fmt.Sprintf("saved as %s, the site has no %s", got, o.SubtitleFormat))
		}
		return u
	}
	info, haveInfo := infoDict{}, false
	if needsInfoJSON(o) {
		path := infoJSONPath(final)
		info, haveInfo = readInfoJSON(path)
		// It was only asked for as input for the steps below.
		_ = os.Remove(path)
		switch {
		case episode(o) && haveInfo && u.File != "":
			final = b.placeEpisode(*o.Series, link, final, info)
			u.File = final
			u.Name = strings.TrimSuffix(filepath.Base(final), filepath.Ext(final))
		case o.Embed.NFO && haveInfo:
			// A failed sidecar does not fail a complete download.
			_ = writeNFO(nfoPath(final), info)
		}
	}
	if o.Measure.Enabled {
		mctx, cancel := context.WithTimeout(context.Background(), measureTimeout)
		defer cancel()
		if m, err := probeMedia(mctx, b.ffprobeBinary(), final); err == nil {
			u.Note = joinNote(u.Note, m.Summary())
			if haveInfo {
				if pct, ok := gotPercent(info.Duration, m.Duration); ok && pct < o.Measure.ShortPercent && !cut {
					warn := shortWarning(info.Duration, m.Duration)
					if o.Measure.FailOnShort {
						u.Status = core.StatusError
						u.Err = "yt-dlp: " + warn
						return u
					}
					// Still done unless Measure.FailOnShort: the bytes are
					// often worth having.
					u.Note = joinNote(warn, u.Note)
				}
			}
		}
		// A failed ffprobe (none installed, a lost mount) says nothing about
		// the download and adds no note.
	}
	if namedByQuality(o) && u.File != "" {
		u.File = nameByQuality(u.File)
	}
	return u
}

// namedByQuality reports a video row whose file takes the quality of its
// frame once it is written (nameByQuality): one under the video template.
func namedByQuality(o Options) bool {
	return o.Variant == VariantVideo && o.OutputTemplate == "" && !o.Embed.Separate && o.Series == nil
}

// lineMark keeps a line the site had yt-dlp print, such as an id with a line
// break in it, from passing for one of the two below.
var lineMark = rand.Text()

// plannedPrefix marks the line on which a video row's yt-dlp names the file it
// is about to write, before it fetches a byte of it.
var plannedPrefix = "KLF" + lineMark + ":"

// mediaPrefix marks the line on which a media row's yt-dlp names the address of
// the stream it is about to fetch, the first one of a merge.
var mediaPrefix = "KLU" + lineMark + ":"

// alreadyThere reports whether the video yt-dlp is about to write as planned
// is there under the quality nameByQuality would give it. yt-dlp looks for its
// own name alone, and would fetch the video again.
func alreadyThere(planned string) bool {
	named := filepath.Join(filepath.Dir(planned), qualityName(filepath.Base(planned)))
	fi, err := os.Stat(named)
	return named != planned && err == nil && fi.Mode().IsRegular()
}

// nameByQuality moves a finished video and its NFO from the frame the
// template wrote to the quality that frame is named by (qualityName), and
// returns where the video is. A name already taken gets a counter, as
// collide.Rename gives one, and a video that cannot be moved stays where
// yt-dlp put it.
func nameByQuality(file string) string {
	name := qualityName(filepath.Base(file))
	if name == filepath.Base(file) {
		return file
	}
	to := freeName(filepath.Join(filepath.Dir(file), name))
	if err := os.Rename(file, to); err != nil {
		return file
	}
	if err := os.Rename(nfoPath(file), nfoPath(to)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("yt-dlp: the NFO of %s stays under its old name: %v", to, err)
	}
	return to
}

// freeName is path, or path with the first counter that no file has.
func freeName(path string) string {
	ext := filepath.Ext(path)
	free := path
	for n := 2; ; n++ {
		if _, err := os.Lstat(free); err != nil {
			return free
		}
		free = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(path, ext), n, ext)
	}
}

// subtitleTargets are the formats --convert-subs writes. A subtitle row asking
// for one of them gets it whatever the host serves.
var subtitleTargets = []string{"srt", "vtt", "ass", "lrc"}

// servedAsAsked reports a subtitle format only the host can provide: one
// --convert-subs cannot write, other than the host's own best.
func servedAsAsked(format string) bool {
	return format != "" && format != "best" && !slices.Contains(subtitleTargets, format)
}

// joinNote puts two sentences on one line, dropping whichever is empty. The
// first goes first because the narrow note column truncates the end.
func joinNote(first, second string) string {
	switch {
	case first == "":
		return second
	case second == "":
		return first
	}
	return first + ", " + second
}

// needsInfoJSON reports whether this task asks yt-dlp for --write-info-json:
// the NFOs are built from it, and the short-file check needs the duration the
// source announced.
func needsInfoJSON(o Options) bool { return o.Embed.NFO || o.Measure.Enabled || episode(o) }

// episode reports a row filed as an episode of a show (see Series).
func episode(o Options) bool { return o.Series != nil && o.Variant == VariantVideo }

// infoJSONPath is where yt-dlp put the info json for a finished file: the
// output template with the extension replaced.
func infoJSONPath(final string) string {
	return strings.TrimSuffix(final, filepath.Ext(final)) + ".info.json"
}

// nfoPath is the sidecar name Jellyfin, Kodi and Plex look for next to the
// media file.
func nfoPath(final string) string {
	return strings.TrimSuffix(final, filepath.Ext(final)) + ".nfo"
}

// Sidecars lists the files that describe a finished row's file and go when it
// is deleted: the NFO beside a video or audio file. The thumbnail, subtitle
// and description rows share the video's base name and have none.
func Sidecars(v Variant, file string) []string {
	if v != VariantVideo && v != VariantAudio {
		return nil
	}
	return []string{nfoPath(file)}
}

// finishedFile picks the path of a produced file out of yt-dlp's stdout. The
// caller keeps the last one, since the Merger and ExtractAudio lines follow
// the per-stream Destination lines. --print is not used because it implies
// --quiet and would drop the progress lines.
func finishedFile(line string) (string, bool) {
	if i := strings.Index(line, "[Merger] Merging formats into \""); i >= 0 {
		rest := line[i+len("[Merger] Merging formats into \""):]
		if j := strings.LastIndex(rest, "\""); j > 0 {
			return rest[:j], true
		}
		return "", false
	}
	for _, marker := range []string{"[download] Destination:", "[ExtractAudio] Destination:"} {
		if i := strings.Index(line, marker); i >= 0 {
			name := strings.TrimSpace(line[i+len(marker):])
			if name != "" {
				return name, true
			}
		}
	}
	return "", false
}

// wroteFile picks the path out of a line where yt-dlp says it wrote a file
// beside the download (info json, thumbnail, subtitles, description) or
// converted a thumbnail into a new one, which replaces the original.
func wroteFile(line string) (string, bool) {
	if i := strings.Index(line, "[info] Writing "); i >= 0 {
		if _, path, ok := strings.Cut(line[i:], " to: "); ok {
			if path = strings.TrimSpace(path); path != "" {
				return path, true
			}
		}
		return "", false
	}
	const converting = `Converting thumbnail "`
	if i := strings.Index(line, converting); i >= 0 {
		rest := line[i+len(converting):]
		j := strings.LastIndex(rest, `" to `)
		if j <= 0 {
			return "", false
		}
		from, ext := rest[:j], strings.TrimSpace(rest[j+len(`" to `):])
		if ext == "" {
			return "", false
		}
		return strings.TrimSuffix(from, filepath.Ext(from)) + "." + ext, true
	}
	return "", false
}

// sidecarFile is the file a thumbnail, subtitle or description row produced:
// the last one it wrote, which for a thumbnail is the converted copy. The
// media rows announce theirs with Destination lines.
func sidecarFile(v Variant, written []string) string {
	if v == VariantVideo || v == VariantAudio || len(written) == 0 {
		return ""
	}
	return written[len(written)-1]
}

// convertedSubtitle reads the line --convert-subs prints after writing the
// copy of a subtitle file in format and deleting the original, the only line
// that names the file.
func convertedSubtitle(line, format string) (from, to string, ok bool) {
	const prefix = "Deleting original file "
	i := strings.Index(line, prefix)
	if i < 0 {
		return "", "", false
	}
	from, ok = strings.CutSuffix(strings.TrimSpace(line[i+len(prefix):]), " (pass -k to keep)")
	if !ok || from == "" {
		return "", "", false
	}
	return from, strings.TrimSuffix(from, filepath.Ext(from)) + "." + format, true
}

// subtitleTarget is the format a subtitle row asking for format converts its
// files to: that one where --convert-subs writes it, else srt, as for a row
// that names none.
func subtitleTarget(format string) string {
	if slices.Contains(subtitleTargets, format) {
		return format
	}
	return "srt"
}

// wroteSubtitle recognises yt-dlp announcing a written subtitle file, the
// evidence Options.SubtitleStrict counts. It matches the end of the line,
// which manual and automatic tracks share.
func wroteSubtitle(line string) bool {
	return strings.Contains(line, "subtitles to:")
}

// FormatEntry is one entry of the "formats" array in yt-dlp's info dict,
// reduced to the fields KnightLoader reads. Vcodec or Acodec is "none" for
// the side a format does not carry, and Width and Height are 0 for audio and
// wherever the host reports none.
type FormatEntry struct {
	FormatID string
	// DynamicRange is yt-dlp's dynamic_range: "SDR", "HDR10", "HDR10+",
	// "HLG", "DV", or "" where the host names none.
	DynamicRange string
	Ext          string
	Vcodec       string
	Acodec       string
	Width        int
	Height       int
	// FPS is the frame rate, 0 when not reported or for an audio format.
	FPS float64
	// Filesize is the exact size when the host reports one. FilesizeApprox is
	// the estimate otherwise: yt-dlp's own, or, for the streaming formats it
	// leaves without one, the bitrate times the duration (see ProbeTitle). Read
	// Filesize first.
	Filesize       int64
	FilesizeApprox int64
	// Protocol is how yt-dlp fetches the format: "https" for one file,
	// "m3u8_native" or "http_dash_segments" for a streaming manifest.
	Protocol string
	// Default marks the formats yt-dlp picks when no -f is given, the video
	// and the audio of the merge or the one file it takes whole.
	Default bool
	// Abr is the average audio bitrate in kbit/s, 0 when not reported or for
	// a video-only format.
	Abr float64
	// Language is the audio language the source reported ("en", "de-DE"), ""
	// when it reported none.
	Language string
	// LanguagePreference is yt-dlp's ranking of the language: above default
	// for the original track, below it for a dub. 0 means absent, which
	// AudioLang.Dubbed reads as original.
	LanguagePreference int
}

// ProbeResult is what one -j extraction answers: the resolved title and every
// format the source offers, from a single process and round trip.
type ProbeResult struct {
	Title   string
	Formats []FormatEntry
	// Subtitles and AutoCaptions are the language codes of yt-dlp's
	// "subtitles" and "automatic_captions" maps, unsorted and kept apart
	// (see AvailableSubtitleLangs).
	Subtitles    []string
	AutoCaptions []string
	// SubtitleFormats are the formats the host serves its subtitles in, by
	// hand and generated alike, sorted.
	SubtitleFormats []string
	// Thumbnails are the pictures the host offers, worst first as yt-dlp
	// sorts them, so the last is the one --write-thumbnail fetches.
	Thumbnails []Thumbnail
	// Description reports whether the source has a description to write.
	Description bool
	// Duration is the runtime the source announced in seconds, 0 when none
	// (as for a live stream).
	Duration float64
	// IsLive reports a running live stream (see Options.Live).
	IsLive bool
	// PlainFile reports an address the generic extractor offers as the file
	// itself, having found no page around it. yt-dlp would save it under the
	// title and a guessed extension, "LICENSE (best).unknown_video" for a
	// text file, where a plain fetch keeps the server's name.
	PlainFile bool
	// Extractor and ID name the video as yt-dlp's download archive does,
	// for the check that knows a video under any of its links. Both are
	// empty for a link that probes as several videos.
	Extractor string
	ID        string
}

// Thumbnail is one picture a source offers beside its media. Width and
// Height are 0 where the host does not say.
type Thumbnail struct {
	ID     string
	Width  int
	Height int
	Ext    string
}

func (b *Backend) session(rawurl string) string {
	if b.Sessions == nil {
		return ""
	}
	return b.Sessions(rawurl)
}

func (b *Backend) maySignIn(taskID string) bool {
	return b.MaySignIn != nil && b.MaySignIn(taskID)
}

type signInKey struct{}

// WithSignIn lets the probes run under ctx carry the owner's sessions, for a
// link somebody with every right asked about.
func WithSignIn(ctx context.Context) context.Context {
	return context.WithValue(ctx, signInKey{}, true)
}

// SignInAllowed reports whether ctx lets a probe carry the owner's sessions.
func SignInAllowed(ctx context.Context) bool {
	v, _ := ctx.Value(signInKey{}).(bool)
	return v
}

// signInSession is the session to try once more with, or "" when there is
// none or the run already had the one that always goes along.
func (b *Backend) signInSession(rawurl string) string {
	if b.SignIn == nil || b.session(rawurl) != "" {
		return ""
	}
	return b.SignIn(rawurl)
}

// ProbeTitle asks yt-dlp for a link's title and available formats without
// downloading anything. It is one process per call, anti-bot checks included,
// which is why app.probeYtdlpTitle runs it once per staged task and no batched
// resolver.Checker exists. -j returns the whole info dict at the cost of the
// title alone. The caller bounds ctx (app.ytdlpProbeTimeout).
//
// --flat-playlist is not passed because it changes the answer for ordinary
// single videos. A playlist URL therefore probes slowly and prints one object
// per entry, of which firstLine takes the first.
//
// sent are the headers a browser handed over with the link, or nil; they go to
// yt-dlp as they do for the download (see browserArgs).
func (b *Backend) ProbeTitle(ctx context.Context, url string, sent map[string]string) (ProbeResult, error) {
	jar := ""
	if SignInAllowed(ctx) {
		jar = b.session(url)
	}
	res, reason, err := b.probeTitle(ctx, url, sent, jar, false)
	browser := err != nil && heldByCloudflare(err.Error())
	if browser {
		res, reason, err = b.probeTitle(ctx, url, sent, jar, true)
	}
	if err != nil && SignInAllowed(ctx) && NeedsSignIn(reason) {
		if jar := b.signInSession(url); jar != "" {
			res, _, err = b.probeTitle(ctx, url, sent, jar, browser)
		}
	}
	return res, err
}

// probeTitle is one ProbeTitle run with the session jar, which may be empty,
// and with the page fetched as a browser would when browser is set. A failure
// comes with its reason (see Diagnose).
func (b *Backend) probeTitle(ctx context.Context, url string, sent map[string]string, jar string, browser bool) (ProbeResult, core.Reason, error) {
	// The second entry tells a playlist from a single video.
	args := []string{"--skip-download", "--no-warnings", "-j", "--playlist-items", "1-2"}
	if browser {
		args = append(args, asBrowser...)
	}
	if jar := withBrowserCookies(jar, url, sent["Cookie"], time.Now()); jar != "" {
		path, cleanup, err := writeCookieFile("", jar)
		defer cleanup()
		if err != nil {
			return ProbeResult{}, core.ReasonUnknown, err
		}
		args = append(args, "--cookies", path)
	}
	args = append(args, browserArgs(sent)...)
	ctx = httpx.Confine(ctx, limitOf(ctx, url))
	stream, unwrapped, err := unwrap(ctx, b.client(), url)
	if err != nil {
		return ProbeResult{}, core.ReasonUnknown, err
	}
	if unwrapped {
		args = append(args, stream.args()...)
		url = stream.url
	}
	args = append(args, b.ffmpegArgs()...)
	args = append(args, b.denoArgs()...)
	res, reason, err := b.probeRun(ctx, args, url)
	if err != nil && !unwrapped && notMine(err.Error()) {
		if video, ok := b.pageVideo(ctx, url); ok {
			res, reason, err = b.probeRun(ctx, append(args, video.args()...), video.url)
			// The id is a word off the page's address, which another site's
			// video may share.
			res.PlainFile, res.Extractor, res.ID = false, "", ""
			return res, reason, err
		}
	}
	// The generic extractor tries yt-dlp's html5 embed before a site's own
	// player, so a page that keeps a <noscript> copy of the video next to a
	// KVS player offers that one copy and none of the player's qualities.
	if err == nil && res.Extractor == "HTML5MediaEmbed" {
		other, _, err := b.probeRun(ctx, slices.Concat(args, skipHTML5Embed), url)
		if err == nil && len(VideoTracks(other.Formats)) > len(VideoTracks(res.Formats)) {
			return other, core.ReasonUnknown, nil
		}
	}
	return res, reason, err
}

// skipHTML5Embed leaves yt-dlp's html5 embed out of a run.
var skipHTML5Embed = []string{"--use-extractors", "default,-html5"}

// probeRun is one yt-dlp run of a probe with args, and reads its answer.
func (b *Backend) probeRun(ctx context.Context, args []string, url string) (ProbeResult, core.Reason, error) {
	out, stderr, err := b.ask(ctx, args, url)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && ctx.Err() == nil {
			if line := errorLine(stderr); line != "" {
				return ProbeResult{}, Diagnose(stderr), errors.New(line)
			}
		}
		return ProbeResult{}, core.ReasonUnknown, err
	}
	line := firstLine(string(out))
	if line == "" {
		return ProbeResult{}, core.ReasonUnknown, errors.New("ytdlp: probe returned no data")
	}
	var raw struct {
		Title string `json:"title"`
		// FormatID is the default selection's ids, "401+251" for a merge.
		FormatID string `json:"format_id"`
		Formats  []struct {
			FormatID           string  `json:"format_id"`
			Ext                string  `json:"ext"`
			Vcodec             string  `json:"vcodec"`
			Acodec             string  `json:"acodec"`
			Width              int     `json:"width"`
			Height             int     `json:"height"`
			FPS                float64 `json:"fps"`
			Filesize           int64   `json:"filesize"`
			FilesizeApprox     float64 `json:"filesize_approx"`
			TBR                float64 `json:"tbr"`
			Abr                float64 `json:"abr"`
			DynamicRange       string  `json:"dynamic_range"`
			Protocol           string  `json:"protocol"`
			Language           string  `json:"language"`
			LanguagePreference int     `json:"language_preference"`
		} `json:"formats"`
		// Only the language keys are read; RawMessage values keep an
		// unexpected shape inside from breaking the decode.
		Subtitles    map[string]json.RawMessage `json:"subtitles"`
		AutoCaptions map[string]json.RawMessage `json:"automatic_captions"`
		Thumbnails   []struct {
			ID     string `json:"id"`
			URL    string `json:"url"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"thumbnails"`
		Description  string  `json:"description"`
		Duration     float64 `json:"duration"`
		IsLive       bool    `json:"is_live"`
		WasLive      bool    `json:"was_live"`
		LiveStatus   string  `json:"live_status"`
		ExtractorKey string  `json:"extractor_key"`
		ID           string  `json:"id"`
		Direct       bool    `json:"direct"`
	}
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return ProbeResult{}, core.ReasonUnknown, fmt.Errorf("ytdlp: probe returned unparseable data: %w", err)
	}
	title := strings.TrimSpace(raw.Title)
	if title == "" {
		return ProbeResult{}, core.ReasonUnknown, errors.New("ytdlp: probe returned no title")
	}
	res := ProbeResult{
		Title:    title,
		Formats:  make([]FormatEntry, 0, len(raw.Formats)),
		Duration: raw.Duration,
		// Newer extractors set live_status, older ones only is_live. A
		// finished stream (was_live) is an ordinary recording.
		IsLive:          raw.IsLive || raw.LiveStatus == "is_live",
		Subtitles:       keysOf(raw.Subtitles),
		AutoCaptions:    keysOf(raw.AutoCaptions),
		SubtitleFormats: subtitleFormats(raw.Subtitles, raw.AutoCaptions),
		Description:     strings.TrimSpace(raw.Description) != "",
		PlainFile:       raw.ExtractorKey == "Generic" && raw.Direct,
	}
	if !strings.Contains(strings.TrimSpace(string(out)), "\n") {
		res.Extractor, res.ID = raw.ExtractorKey, raw.ID
	}
	for _, th := range raw.Thumbnails {
		res.Thumbnails = append(res.Thumbnails, Thumbnail{ID: th.ID, Width: th.Width, Height: th.Height, Ext: thumbnailExt(th.URL)})
	}
	picked := map[string]bool{}
	for _, id := range strings.Split(raw.FormatID, "+") {
		if id != "" {
			picked[id] = true
		}
	}
	for _, f := range raw.Formats {
		approx := int64(f.FilesizeApprox)
		if f.Filesize <= 0 && approx <= 0 {
			approx = sizeFromBitrate(f.TBR, raw.Duration)
		}
		res.Formats = append(res.Formats, FormatEntry{
			FormatID: f.FormatID, Ext: f.Ext, Vcodec: f.Vcodec, Acodec: f.Acodec,
			Width: f.Width, Height: f.Height, FPS: f.FPS, DynamicRange: f.DynamicRange,
			Filesize: f.Filesize, FilesizeApprox: approx,
			Abr: f.Abr, Language: f.Language, LanguagePreference: f.LanguagePreference,
			Protocol: f.Protocol, Default: picked[f.FormatID],
		})
	}
	return res, core.ReasonUnknown, nil
}

// sizeFromBitrate estimates a format's bytes from its total bitrate in kbit/s,
// as yt-dlp's filesize_from_tbr does. yt-dlp skips that estimate for streaming
// manifests, where tbr is often the peak rather than the average, which on
// YouTube leaves most of the HLS formats with no size at all. Overshooting a
// little beats a blank column, 0 for a live stream without a duration.
func sizeFromBitrate(tbr, duration float64) int64 {
	if tbr <= 0 || duration <= 0 {
		return 0
	}
	return int64(duration * tbr * 1000 / 8)
}

// subtitleFormats lists the formats of every subtitle track in the maps,
// sorted. A track whose shape is unexpected adds nothing.
func subtitleFormats(maps ...map[string]json.RawMessage) []string {
	seen := map[string]bool{}
	for _, m := range maps {
		for _, raw := range m {
			var tracks []struct {
				Ext string `json:"ext"`
			}
			_ = json.Unmarshal(raw, &tracks)
			for _, tr := range tracks {
				if keyToken.MatchString(tr.Ext) {
					seen[tr.Ext] = true
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for f := range seen {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// thumbnailExt is the format a picture is written in, read from its address
// as yt-dlp does, jpg where the address names none.
func thumbnailExt(rawurl string) string {
	path, _, _ := strings.Cut(rawurl, "?")
	if ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")); keyToken.MatchString(ext) {
		return ext
	}
	return "jpg"
}

// keysOf returns the keys of one subtitle map, unsorted.
func keysOf(m map[string]json.RawMessage) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// firstLine is the first non-empty line of s: the only object for a single
// video, the first entry for a playlist (see ProbeTitle).
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// notMine recognises yt-dlp's way of saying a link is not something it handles.
func notMine(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "unsupported url") ||
		strings.Contains(m, "no suitable extractor") ||
		strings.Contains(m, "is not a valid url")
}

// buildArgs turns Options into yt-dlp's flags, without the binary and the URL
// the caller appends. It is pure so it can be tested without spawning yt-dlp.
// os/exec runs no shell, so CustomFormat and OutputTemplate cannot inject
// commands. o is sanitized again here so that Options{} yields the same
// arguments whether or not the caller sanitized it.
func buildArgs(dir string, o Options) []string {
	o = o.Sanitize()
	dir = literal(dir)
	args := []string{
		"--newline", "--no-warnings", "--no-color",
		"--progress-template", progressTemplateFor(o),
		// yt-dlp fetches DASH and HLS fragments one at a time by default,
		// paying a round trip for each. There is no --http-chunk-size: the
		// YouTube extractor already chunks its downloads against throttling,
		// and a global size would override it and break HLS fragments that
		// are byte ranges of one file, as arte.tv serves them.
		"--concurrent-fragments", strconv.Itoa(concurrentFragments),
	}
	if !o.Playlist {
		args = append(args, "--no-playlist")
	}
	if o.SkipHTML5Embed {
		args = append(args, skipHTML5Embed...)
	}
	// Each variant (video, audio, thumbnail, subtitles, description) is its
	// own task with its own arguments.
	tmpl := outputTemplate(o)
	switch o.Variant {
	case VariantAudio:
		switch tr, ok := parseAudioTrack(o.AudioTrack); {
		case ok:
			// -x without --audio-format copies the picked track as it is.
			args = append(args, "-f", tr.selector(o.AudioLang), "-x")
		case o.AudioFormat != "" && o.AudioFormat != "best":
			// A track already in the format is copied, and only a source
			// without one is converted.
			fam := familyNamed(o.AudioFormat, audioFamilies)
			args = append(args, "-f", audioFamilySelector(fam, o.AudioLang), "-x", "--audio-format", extractFormat(o.AudioFormat))
		default:
			args = append(args, "-f", audioSelector(o.AudioLang), "-x")
		}
		// yt-dlp itself ignores the quality when nothing is transcoded.
		// Without a bitrate a conversion asks for the encoder's best variable
		// quality, 0, where yt-dlp's own default of 5 would settle for less.
		quality := "0"
		if o.AudioBitrate != "" {
			quality = o.AudioBitrate + "K"
		}
		args = append(args, "--audio-quality", quality)
		args = append(args, embedArgs(o, false)...)
		if o.Music {
			args = append(args, musicArgs(dir, tmpl)...)
		}
	case VariantThumbnail:
		args = append(args, "--skip-download", "--write-thumbnail")
		// Converted to the format the row picked, jpg where it picked none, so
		// its extension is known in advance. yt-dlp leaves a picture already
		// in that format alone.
		if !o.ThumbnailAsIs {
			format := o.ThumbnailFormat
			if format == "" {
				format = "jpg"
			}
			args = append(args, "--convert-thumbnails", format)
		}
	case VariantSubtitle:
		langs := o.SubtitleLangs
		if langs == "" {
			langs = DefaultSubtitleLangs
		}
		args = append(args, "--skip-download", "--write-subs", "--sub-langs", langs)
		if o.SubtitleFormat != "" {
			args = append(args, "--sub-format", o.SubtitleFormat)
			if slices.Contains(subtitleTargets, o.SubtitleFormat) {
				args = append(args, "--convert-subs", o.SubtitleFormat)
			}
		} else {
			// srt instead of the site's default (usually vtt), so every
			// player reads it and the extension is known. --sub-format is
			// only a preference, so a source without srt is converted.
			args = append(args, "--sub-format", "srt", "--convert-subs", "srt")
		}
		if o.SubtitleAuto {
			args = append(args, "--write-auto-subs")
		}
	case VariantDescription:
		args = append(args, "--skip-download", "--write-description")
	default: // VariantVideo
		if o.Embed.Separate {
			args = append(args, "-f", apartSelector(o))
			args = append(args, apartArgs(dir, tmpl, o)...)
			tmpl = apartTemplate(tmpl)
			break
		}
		if f := formatSelector(o); f != "" {
			args = append(args, "-f", f)
		}
		// mkv takes any codec pairing, unlike mp4, and makes the container
		// known in advance. A picked track or format, or else the instance's
		// video format, asks for its own container first, unless the video is
		// converted afterwards.
		merge := "mkv"
		if c, ok := pickedContainer(o.VideoPick); ok && o.VideoConvert == "" {
			merge = c.mergeFormat(o.Embed.Thumbnail)
		} else if w, ok := defaultWish(o, o.Quality); ok && o.VideoConvert == "" {
			merge = w.mergeFormat(o.Embed.Thumbnail)
		}
		args = append(args, "--merge-output-format", merge)
		args = append(args, embedArgs(o, true)...)
		if namedByQuality(o) {
			args = append(args, "--print", "video:"+plannedPrefix+"%(filename)s")
		}
	}
	// Only the rows that download media need these.
	if o.Variant == VariantVideo || o.Variant == VariantAudio {
		// --print alone would silence the progress lines and skip the
		// download.
		args = append(args, "--print", "video:"+mediaPrefix+"%(requested_formats.0.url,url)s", "--no-simulate", "--no-quiet")
		if needsInfoJSON(o) {
			args = append(args, "--write-info-json")
		}
		if o.Live.Enabled && o.Live.FromStart {
			args = append(args, "--live-from-start")
		}
		args = append(args, o.SponsorBlock.args()...)
	}
	args = append(args, dotFolders(tmpl)...)
	args = append(args, "-o", filepath.Join(dir, tmpl))
	return args
}

// literal writes a folder so that yt-dlp's template keeps it as it is. A
// percent sign starts a field there and a dollar sign a variable of the
// environment, which the default of a field that does not exist is not.
func literal(dir string) string {
	return strings.NewReplacer("%", "%%", "$", "%(none|$)s").Replace(dir)
}

var (
	templateField = regexp.MustCompile(`%\(([^)]*)\)`)
	fieldName     = regexp.MustCompile(`^[A-Za-z_]\w*`)
)

// dotFolders has yt-dlp replace a value that comes down to dots in the fields
// that name a folder in tmpl. An artist called ".." would lead out of the
// task's folder.
func dotFolders(tmpl string) []string {
	var fields []string
	for _, m := range templateField.FindAllStringSubmatch(tmpl[:strings.LastIndexAny(tmpl, `/\`)+1], -1) {
		names, _, _ := strings.Cut(m[1], "|")
		for _, part := range strings.Split(names, ",") {
			if name := fieldName.FindString(part); name != "" && !slices.Contains(fields, name) {
				fields = append(fields, name)
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	// For a file name yt-dlp drops control characters, and dashes, underscores
	// and spaces next to a line break.
	const dots = `^(\s+|[\s\x00-\x1f\x7f_-]*\.[\s.\x00-\x1f\x7f_-]*)$`
	return []string{"--replace-in-metadata", strings.Join(fields, ","), dots, "_"}
}

// outputTemplate is the -o template this task runs with. Music mode supplies
// its own only when no template was typed; the cover follows whichever wins
// (see coverTemplate). Otherwise a media row carries what it fetched in its
// name, so two picks of one video land beside each other instead of on one
// name.
func outputTemplate(o Options) string {
	if o.Series != nil && o.Variant == VariantVideo {
		return seriesTemplate(*o.Series)
	}
	if o.OutputTemplate != "" {
		return o.OutputTemplate
	}
	switch {
	case o.Music && o.Variant == VariantAudio:
		return musicOutputTemplate
	case o.Variant == VariantAudio:
		return audioOutputTemplate
	case o.Variant == VariantVideo && !o.Embed.Separate && o.VideoConvert == ConvertHEVC:
		return "%(title)s (" + frameField + " hevc).%(ext)s"
	case o.Variant == VariantVideo && !o.Embed.Separate && o.NameTag != "":
		return "%(title)s (" + frameField + " " + o.NameTag + ").%(ext)s"
	case o.Variant == VariantVideo && !o.Embed.Separate:
		return videoOutputTemplate
	case o.SideTag != "":
		return "%(title)s" + SideMark(o.SideTag) + ".%(ext)s"
	}
	return defaultOutputTemplate
}

// The quality in a media file's name: the frame of the video stream, which
// finish turns into the quality it is named by (qualityName), and the bitrate
// of the audio one, "best" where the site does not say. The brackets stand
// outside the fields, since a ")" inside a replacement ends yt-dlp's field.
// The thumbnail, subtitle and description rows write the title with their
// SideMark and are named after their video once it is written (internal/app's
// app_variant_names.go). A video kept as separate streams
// keeps the plain title, its two files told apart by their format codes.
const (
	videoOutputTemplate = "%(title)s (" + frameField + ").%(ext)s"
	audioOutputTemplate = "%(title)s (%(abr&{:.0f}kbit|best)s).%(ext)s"
)

// frameField writes the video's frame as "1920x960p", or its height alone
// where the site gives no width. yt-dlp has no field for the quality a frame
// is named by, which takes both sides.
const frameField = "%(width&{}x|)s%(height&{}p|best)s"

// framed finds the frame frameField wrote in a file name: the last bracket,
// with nothing in brackets after it, and a tag such as a codec beside the
// frame.
var framed = regexp.MustCompile(`\((\d{1,5})x(\d{1,5})p( [^()]*)?\)([^()]*)$`)

// qualityName is name with the frame frameField wrote replaced by the quality
// it is named by: "Clip (1920x960p).mkv" is "Clip (1080p).mkv". A name
// without one comes back as it is.
func qualityName(name string) string {
	m := framed.FindStringSubmatchIndex(name)
	if m == nil {
		return name
	}
	w, _ := strconv.Atoi(name[m[2]:m[3]])
	h, _ := strconv.Atoi(name[m[4]:m[5]])
	tag := ""
	if m[6] >= 0 {
		tag = name[m[6]:m[7]]
	}
	return fmt.Sprintf("%s(%dp%s)%s", name[:m[0]], FormatEntry{Width: w, Height: h}.Res(), tag, name[m[8]:])
}

// audioSelector is the audio row's -f value, with a language filter when one
// was asked for. Most sites report no per-track language, so the chain falls
// back to the unfiltered best track instead of failing. ^= also matches
// regional tags such as "de-DE".
func audioSelector(lang string) string {
	if lang == "" {
		return "bestaudio/best"
	}
	return "bestaudio[language^=" + lang + "]/bestaudio/best"
}

// embedArgs is the container-level extras for a video (video=true) or an
// extracted audio file. See Embed's own doc comment for what each one buys.
func embedArgs(o Options, video bool) []string {
	var args []string
	// Music mode needs --embed-metadata to write the fields --parse-metadata
	// fills in.
	if o.Embed.Metadata || (o.Music && !video) {
		args = append(args, "--embed-metadata")
	}
	if o.Embed.Thumbnail {
		args = append(args, "--embed-thumbnail")
	}
	if o.Embed.Chapters {
		args = append(args, "--embed-chapters")
	}
	if o.Embed.Subs && video {
		// --embed-subs needs --write-subs and --sub-langs to fetch them
		// first. Audio files have no subtitle stream.
		langs := o.SubtitleLangs
		if langs == "" {
			langs = DefaultSubtitleLangs
		}
		args = append(args, "--write-subs", "--sub-langs", langs, "--embed-subs")
		if o.SubtitleAuto {
			args = append(args, "--write-auto-subs")
		}
	}
	if o.Embed.SplitChapters {
		args = append(args, "--split-chapters")
	}
	return args
}

// apartArgs is embedArgs for a video kept apart from its audio: tags and
// chapters still go into each stream's file, while the subtitles and the cover
// are written beside them, as srt and jpg like the rows of their own. Those
// two are named by the plain template, which each stream would otherwise give
// its own copy.
func apartArgs(dir, tmpl string, o Options) []string {
	var args []string
	if o.Embed.Metadata {
		args = append(args, "--embed-metadata")
	}
	if o.Embed.Chapters {
		args = append(args, "--embed-chapters")
	}
	if o.Embed.Subs {
		langs := o.SubtitleLangs
		if langs == "" {
			langs = DefaultSubtitleLangs
		}
		args = append(args, "--write-subs", "--sub-langs", langs, "--sub-format", "srt", "--convert-subs", "srt",
			"-o", "subtitle:"+filepath.Join(dir, tmpl))
		if o.SubtitleAuto {
			args = append(args, "--write-auto-subs")
		}
	}
	if o.Embed.Thumbnail {
		args = append(args, "--write-thumbnail", "--convert-thumbnails", "jpg", "-o", "thumbnail:"+filepath.Join(dir, tmpl))
	}
	if o.Embed.SplitChapters {
		args = append(args, "--split-chapters")
	}
	return args
}

// apartTemplate names each stream of a video kept apart by its format, as
// yt-dlp names the streams it merges. A webm video and its webm audio would
// otherwise claim one name, and yt-dlp would skip the second as downloaded.
func apartTemplate(tmpl string) string {
	if base, ok := strings.CutSuffix(tmpl, ".%(ext)s"); ok {
		return base + ".f%(format_id)s.%(ext)s"
	}
	return tmpl + ".f%(format_id)s"
}

// musicOutputTemplate is the naming scheme music mode uses: artist folder,
// album folder, numbered tracks. Each field falls back to something video
// sites always provide, so no folder ends up named "NA".
const musicOutputTemplate = "%(artist,album_artist,creator,uploader)s/" +
	"%(album,playlist_title,title)s/" +
	"%(track_number,playlist_index)s-%(track,title)s.%(ext)s"

// musicArgs maps the same four fields onto the meta_* fields yt-dlp embeds
// (--parse-metadata FROM:TO) and writes a cover beside the tracks. Without the
// mapping, an album's tracks are tagged with the video's title and uploader.
func musicArgs(dir, tmpl string) []string {
	return []string{
		"--parse-metadata", "%(artist,album_artist,creator,uploader)s:%(meta_artist)s",
		"--parse-metadata", "%(album,playlist_title,title)s:%(meta_album)s",
		"--parse-metadata", "%(track,title)s:%(meta_title)s",
		"--parse-metadata", "%(track_number,playlist_index)s:%(meta_track)s",
		// Navidrome, Jellyfin and Plex read a cover.jpg beside the tracks.
		"--write-thumbnail", "--convert-thumbnails", "jpg",
		"-o", "thumbnail:" + filepath.Join(dir, coverTemplate(tmpl)),
	}
}

// coverTemplate puts the cover in the directory part of the track template,
// or in the download directory when the template has none.
func coverTemplate(tmpl string) string {
	const name = "cover.%(ext)s"
	if i := strings.LastIndexAny(tmpl, `/\`); i >= 0 {
		return tmpl[:i+1] + name
	}
	return name
}

// progressTemplateFor picks the plain progress template or the one that also
// carries is_live (see live.go).
func progressTemplateFor(o Options) string {
	if o.Live.Enabled {
		return liveProgressTemplate
	}
	return progressTemplate
}

// formatSelector turns a picked track, a preset's format wish, the instance's
// video format or a resolution preset into yt-dlp's -f value, or "" for no
// selector (QualityBest and anything else without a resolution cap, including
// a stored QualityAudioOnly). QualityCustom passes through verbatim.
func formatSelector(o Options) string {
	if c, ok := choiceOf(o); ok {
		return c.merged()
	}
	if o.Quality == QualityCustom {
		return o.CustomFormat
	}
	return ""
}

// apartSelector is formatSelector for a video kept apart from its audio
// (Embed.Separate). With no choice of its own it asks for what yt-dlp would
// pick, kept apart. A custom selector is the user's own words and passes
// through as it is; a comma in it is how yt-dlp keeps formats apart.
func apartSelector(o Options) string {
	if c, ok := choiceOf(o); ok {
		return c.apart()
	}
	if o.Quality == QualityCustom && o.CustomFormat != "" {
		return o.CustomFormat
	}
	return bestChoice.apart()
}

// choiceOf is the format choice of a picked track, a preset's format wish,
// the instance's video format or a resolution preset, false for none of them.
func choiceOf(o Options) (videoChoice, bool) {
	if v, ok := parseVideoFormat(o.VideoPick); ok {
		return v.choice(), true
	}
	if w, ok := parseVideoWish(o.VideoPick); ok {
		return w.choice(), true
	}
	if w, ok := defaultWish(o, o.Quality); ok {
		return w.choice(), true
	}
	if r, ok := ResCap(o.Quality); ok {
		return capChoice(r), true
	}
	return nil, false
}

func (b *Backend) Pause(taskID string) {
	b.mu.Lock()
	r := b.runs[taskID]
	b.mu.Unlock()
	if r != nil {
		r.cancel()
		b.onUpdate(taskID, core.Update{Status: core.StatusPaused, Speed: 0})
	}
}

func (b *Backend) Resume(taskID string) {
	b.mu.Lock()
	url := b.url[taskID]
	b.mu.Unlock()
	if url != "" {
		b.launch(taskID, url) // yt-dlp continues the .part by default
	}
}

// Recording reports whether the task's yt-dlp is recording a live stream,
// which Halt would end: yt-dlp finishes a recording when it is interrupted.
func (b *Backend) Recording(taskID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	r := b.runs[taskID]
	return r != nil && r.live
}

// Halt stops the task's yt-dlp without reporting a pause and returns once it
// has exited, so the files it was writing can be moved. Resume starts it again
// in the folder Dir names by then. It reports whether one was running.
func (b *Backend) Halt(taskID string) bool {
	b.mu.Lock()
	r := b.runs[taskID]
	b.mu.Unlock()
	if r == nil {
		return false
	}
	r.cancel()
	<-r.ended
	return true
}

// HaltAll stops every running yt-dlp, as Halt does one, and returns once all
// of them have exited. The processes would otherwise outlive the app.
func (b *Backend) HaltAll() {
	b.mu.Lock()
	runs := make([]*runState, 0, len(b.runs))
	for _, r := range b.runs {
		runs = append(runs, r)
	}
	b.mu.Unlock()
	for _, r := range runs {
		r.cancel()
	}
	for _, r := range runs {
		<-r.ended
	}
}

// Remove stops the task's yt-dlp and forgets the task. With deleteFiles it
// waits for the process to exit and deletes what the task's unfinished runs
// wrote; the file of a finished download is the app's to delete, by the path
// the task recorded. Without deleteFiles the list of those files is kept,
// since an undo can bring the task back to be removed with its files.
func (b *Backend) Remove(taskID string, deleteFiles bool) {
	b.mu.Lock()
	r := b.runs[taskID]
	if r != nil {
		r.discard = deleteFiles
	}
	delete(b.url, taskID)
	delete(b.streams, taskID)
	b.mu.Unlock()
	if r != nil {
		r.cancel()
	}
	if !deleteFiles {
		return
	}
	if r != nil {
		<-r.ended
	}
	b.mu.Lock()
	parts := b.parts[taskID]
	delete(b.parts, taskID)
	b.mu.Unlock()
	if parts != nil {
		Discard(taskID, []string{parts.folder}, parts.files, b.InUse)
	}
}

// writesTo reports whether path, as yt-dlp printed it, lies in out, the folder
// the run writes to. The lines carry text the site chose, such as a video id,
// so a line can name any path at all.
func writesTo(taskID, out, path string) bool {
	if !inFolder(out, path) {
		log.Printf("yt-dlp: task %s: ignored %q, which is not in %s", taskID, path, out)
		return false
	}
	return true
}

// ownFile notes path, which the task's run writes, for Remove under the task's
// folder dir.
func (b *Backend) ownFile(taskID, dir, path string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.parts[taskID]
	if p == nil {
		p = &taskParts{}
		b.parts[taskID] = p
	}
	p.folder = dir
	if !slices.Contains(p.files, path) {
		p.files = append(p.files, path)
	}
}

// owns reports whether ownFile noted path for the task.
func (b *Backend) owns(taskID, path string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.parts[taskID]
	return p != nil && slices.Contains(p.files, path)
}

// clockOf is the time dir's file system gives a file written at this moment. A
// share goes by a clock of its own.
func clockOf(dir string) (time.Time, error) {
	f, err := os.CreateTemp(dir, ".knightloader-*")
	if err != nil {
		return time.Time{}, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return time.Time{}, err
	}
	return createdAt(fi), nil
}

// inFolder reports whether p lies below folder once both are absolute and
// every link on the way that exists is followed, so neither a "../" nor a
// linked folder leads out of it. Only the folders of p are resolved: Windows
// names a file that is being deleted under $Extend\$Deleted, and a link as the
// last part is removed or moved as the link itself.
func inFolder(folder, p string) bool {
	f, err := resolvePath(folder)
	if err != nil {
		return false
	}
	p, err = filepath.Abs(p)
	if err != nil {
		return false
	}
	parent, err := resolvePath(filepath.Dir(p))
	if err != nil {
		return false
	}
	q := filepath.Join(parent, filepath.Base(p))
	rel, err := filepath.Rel(f, q)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolvePath is p made absolute with every link resolved up to the deepest
// part of it that exists. A file yt-dlp announces is written only after the
// announcement, and its folder may not be there yet either.
func resolvePath(p string) (string, error) {
	p, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	var rest []string
	for at := p; ; {
		if real, err := realpath.Resolve(at); err == nil {
			return filepath.Join(append([]string{real}, rest...)...), nil
		}
		parent := filepath.Dir(at)
		if parent == at {
			return p, nil
		}
		rest = append([]string{filepath.Base(at)}, rest...)
		at = parent
	}
}

// Discard deletes each file an unfinished download of taskID wrote together
// with its .part, its .ytdl progress file, its fragments and the .temp copy a
// post-processor writes beside it. A file inUse reports as another task's
// stays, and so do its .part and the rest. A path in none of folders, where the
// task's downloads go, is never deleted, whatever put it on the list.
func Discard(taskID string, folders, paths []string, inUse func(taskID, path string) bool) {
	for _, p := range paths {
		if !slices.ContainsFunc(folders, func(f string) bool { return inFolder(f, p) }) {
			log.Printf("did not delete %q, which is not in %s (task %s)", p, strings.Join(folders, ", "), taskID)
			continue
		}
		if inUse != nil && inUse(taskID, p) {
			continue
		}
		for _, f := range writtenFor(p) {
			if err := fsretry.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
				log.Printf("could not delete %s: %v (task %s)", f, err, taskID)
			}
		}
	}
}

// Leftovers lists what Discard deletes for the same folders and paths, whether
// or not it is on disk.
func Leftovers(folders, paths []string) []string {
	var out []string
	for _, p := range paths {
		if slices.ContainsFunc(folders, func(f string) bool { return inFolder(f, p) }) {
			out = append(out, writtenFor(p)...)
		}
	}
	return out
}

// writtenFor is p and what yt-dlp writes beside it on the way there.
func writtenFor(p string) []string {
	return append([]string{p, p + ".part", p + ".ytdl", tempPath(p)}, fragmentFiles(p)...)
}

// tempPath is the name yt-dlp's post-processors write to before replacing p.
func tempPath(p string) string {
	ext := filepath.Ext(p)
	return strings.TrimSuffix(p, ext) + ".temp" + ext
}

// fragmentFiles lists the fragments yt-dlp keeps beside p's .part while it
// fetches a DASH or HLS stream, named "<p>.part-Frag<n>".
func fragmentFiles(p string) []string {
	dir := filepath.Dir(p)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	prefix := filepath.Base(p) + ".part-Frag"
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// errMsgRunes is how many characters of the error line reach a task.
const errMsgRunes = 200

// errorLine picks the line of yt-dlp's stderr a task carries: the first line
// starting with "ERROR:", cut to its first errMsgRunes characters, or the last
// non-empty line when none does.
//
// yt-dlp keeps writing after its ERROR line (wiki links, bug-report text), and
// the words that identify a failure stand at the front of that line: a bot
// check's line is about four hundred characters, ending in a link. Keeping the
// front also lets notMine see "Unsupported URL" before a long address. Runes,
// not bytes, so a cut never splits a character.
func errorLine(s string) string {
	var last string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Later ERROR lines report consequences of the first.
		if strings.HasPrefix(line, "ERROR:") {
			return clampRunes(line, errMsgRunes)
		}
		last = line
	}
	return clampRunes(last, errMsgRunes)
}

// clampRunes keeps at most n characters from the front of s.
func clampRunes(s string, n int) string {
	// A rune is at least one byte, so a short string needs no cutting.
	if len(s) <= n {
		return s
	}
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}

// command is yt-dlp with args for the address url, answering in UTF-8. It
// reaches nothing further inside the network than url and ctx allow. done is
// called once the program has ended.
func (b *Backend) command(ctx context.Context, args []string, url string) (cmd *exec.Cmd, done func(), err error) {
	// yt-dlp takes a yt-dlp.conf from its home path, and from the working
	// directory when it has none. Every file is asked for by its full path, so
	// nothing is written there.
	args = append(slices.Clone(args), "-P", os.DevNull)
	env, conf, done := os.Environ(), "", func() {}
	if b.Way != nil {
		limit, _ := httpx.Confinement(httpx.Confine(ctx, limitOf(ctx, url)))
		way, err := b.Way(limit, socketSites.MatchString(url))
		if err != nil {
			return nil, nil, err
		}
		var more []string
		more, conf = way.args(limit)
		args = append(args, more...)
		env, done = way.environ(), way.Close
	}
	cmd = nowindow.CommandContext(ctx, b.binary(), append(args, "--", url)...)
	cmd.Env = append(env, "PYTHONIOENCODING=utf-8")
	if conf != "" {
		cmd.Stdin = strings.NewReader(conf)
	}
	return cmd, done, nil
}

// maxAnswer caps what one probe reads: over fifty thousand flat playlist
// entries, or many times the formats and captions of any video.
const maxAnswer = 32 << 20

// maxWords is how much of what yt-dlp or ffmpeg says on the side is kept. Why it
// failed comes last.
const maxWords = 1 << 20

// errTooLong is an answer over maxAnswer.
var errTooLong = fmt.Errorf("ytdlp: the answer is longer than %d bytes", maxAnswer)

// probeWaitDelay is how long a probe that was ended may keep its output open.
const probeWaitDelay = 5 * time.Second

// ask runs yt-dlp to its end for a probe and returns what it wrote on both
// outputs.
func (b *Backend) ask(ctx context.Context, args []string, url string) (out []byte, stderr string, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd, tree, err := b.probe(ctx, args, url)
	if err != nil {
		return nil, "", err
	}
	defer tree.close()
	said := &answer{cancel: cancel}
	var complaint lastWords
	cmd.Stdout, cmd.Stderr = said, &complaint
	if err := cmd.Start(); err != nil {
		return nil, "", fmt.Errorf("ytdlp: %w", err)
	}
	tree.started()
	err = cmd.Wait()
	if said.tooLong {
		return nil, "", errTooLong
	}
	return said.text.Bytes(), complaint.String(), err
}

// probe is the yt-dlp of a probe, which the end of ctx ends with everything it
// started. The caller ends ctx once it is done.
func (b *Backend) probe(ctx context.Context, args []string, url string) (*exec.Cmd, *processTree, error) {
	cmd, done, err := b.command(ctx, args, url)
	if err != nil {
		return nil, nil, fmt.Errorf("ytdlp: %w", err)
	}
	context.AfterFunc(ctx, done)
	tree, err := newProcessTree(cmd)
	if err != nil {
		return nil, nil, fmt.Errorf("ytdlp: %w", err)
	}
	cmd.Cancel = tree.kill
	cmd.WaitDelay = probeWaitDelay
	return cmd, tree, nil
}

// answer keeps up to maxAnswer bytes and ends the program that writes more. The
// buffer is a field, as io.Copy would go around Write by its ReadFrom.
type answer struct {
	text    bytes.Buffer
	cancel  context.CancelFunc
	tooLong bool
}

func (a *answer) Write(p []byte) (int, error) {
	if a.text.Len()+len(p) > maxAnswer {
		a.tooLong = true
		a.cancel()
		return 0, errTooLong
	}
	return a.text.Write(p)
}

// lastWords keeps the last maxWords bytes written to it.
type lastWords struct{ text []byte }

func (w *lastWords) Write(p []byte) (int, error) {
	w.text = append(w.text, p...)
	if over := len(w.text) - maxWords; over > 0 {
		w.text = append(w.text[:0], w.text[over:]...)
	}
	return len(p), nil
}

func (w *lastWords) String() string { return string(w.text) }
