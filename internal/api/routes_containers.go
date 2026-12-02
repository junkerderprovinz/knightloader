package api

// Link containers: the .txt/.dlc/.ccf/.rsdf files people are handed instead of
// links, and the .nzb, which goes to a Usenet-capable account.
//
// A plain list, an RSDF and a CCF are read here and staged like any paste,
// since every program that reads RSDF and CCF has their keys built in. A DLC is
// read here too when the build carries KnightLoader's own key for the DLC
// service (see internal/container). One that still will not open, and an RSDF
// or CCF that will not, goes to the headless JDownloader backend.
//
// Handing it over is the awkward part, and the shape of this file is entirely
// about it. JD's API takes links, not files: a filesystem path would have to
// name a file on JD's own machine, which in the normal deployment is a different
// container with a different filesystem. So the uploaded bytes are served back
// out at an address JD can fetch, once, briefly, and JD is given that address.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/container"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
)

// relayTTL is how long a handed-over container stays fetchable. Long enough for
// a busy JD to get to it, short enough that the window in which the address
// exists at all is measured in minutes.
//
// A var rather than a const so a test can shorten it; nothing outside
// relayTTLForTest reassigns it.
var relayTTL = 2 * time.Minute

// relayTTLForTest shortens the TTL and returns the function that puts it back.
// Test-only; production never calls it.
func relayTTLForTest(d time.Duration) func() {
	prev := relayTTL
	relayTTL = d
	return func() { relayTTL = prev }
}

// relayed is one container waiting to be collected.
type relayed struct {
	name    string
	data    []byte
	expires time.Time
}

// containerRelay hands out one-shot addresses for uploaded containers.
//
// The address is the credential, which is why it is 32 bytes from crypto/rand
// and why the route is exempt from the session check: the fetch comes from JD,
// on another host, with no cookie and no way to be given one. The token is
// unguessable, spent on first use, and expires either way.
type containerRelay struct {
	mu    sync.Mutex
	items map[string]relayed
	// onCount, when set, is told how many containers are still waiting after
	// every change. Injected rather than reaching for the App directly so the
	// relay stays testable on its own, the way put/take already are.
	onCount func(int)
}

func newContainerRelay() *containerRelay {
	return &containerRelay{items: map[string]relayed{}}
}

// publish reports the current count. Called after the lock is released, since
// the mutex guards a map every handover touches and a broadcast must not hold
// it.
func (cr *containerRelay) publish(n int) {
	if cr.onCount != nil {
		cr.onCount(n)
	}
}

// put stores the bytes and returns the token to fetch them with. The token
// carries the original extension because that is how JD recognises the format;
// the name itself is not used as a path component anywhere.
func (cr *containerRelay) put(name string, data []byte) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	if ext := containerExt(name); ext != "" {
		token += "." + ext
	}
	cr.mu.Lock()
	cr.sweepLocked()
	cr.items[token] = relayed{name: name, data: data, expires: time.Now().Add(relayTTL)}
	n := len(cr.items)
	cr.mu.Unlock()
	cr.publish(n)

	// sweepLocked only runs on the next put or take, so an instance that goes
	// quiet after a failed handover would leave the strip reading "1 waiting".
	// One timer per handover is cheaper than a ticker running for the life of
	// the process to catch a case that is usually empty.
	time.AfterFunc(relayTTL+time.Second, func() {
		cr.mu.Lock()
		cr.sweepLocked()
		left := len(cr.items)
		cr.mu.Unlock()
		cr.publish(left)
	})
	return token, nil
}

// take returns the bytes and forgets them. One fetch is all a backend needs, and
// an address that keeps working is an address that can be replayed.
func (cr *containerRelay) take(token string) (relayed, bool) {
	cr.mu.Lock()
	cr.sweepLocked()
	it, ok := cr.items[token]
	if ok {
		delete(cr.items, token)
	}
	n := len(cr.items)
	cr.mu.Unlock()
	// Published even on a miss: sweepLocked above may well have dropped an
	// expired entry, and that is a change the strip has to hear about too.
	cr.publish(n)
	if !ok {
		return relayed{}, false
	}
	return it, true
}

// sweepLocked drops what nobody collected. Without it a JD that is unreachable
// leaves every failed handover in memory for the life of the process, and each
// one is up to eight megabytes.
func (cr *containerRelay) sweepLocked() {
	now := time.Now()
	for k, it := range cr.items {
		if now.After(it.expires) {
			delete(cr.items, k)
		}
	}
}

// containerExt is the file's extension, lower-cased, and only when it is one of
// the container formats. Anything else is dropped rather than echoed into a URL
// this server hands out.
func containerExt(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	switch ext {
	case "dlc", "ccf", "rsdf":
		return ext
	}
	return ""
}

func registerContainers(reg *Registry, a *app.App) {
	relay := newContainerRelay()
	relay.onCount = a.SetContainerActivity

	reg.Add(http.MethodPost, "/api/containers", "upload a link container: a text list, RSDF, CCF or DLC is staged, one that does not open here goes to the JD backend, an .nzb to the own Usenet servers, TorBox, Premiumize.me or Deepbrid",
		func(w http.ResponseWriter, r *http.Request) {
			// The cap is on the request, not on the part: without it the multipart
			// reader will happily buffer whatever is sent before the size of the file
			// inside it is known. It is the larger of the two; the file's own cap
			// follows from its name.
			r.Body = http.MaxBytesReader(w, r.Body, usenet.MaxNZBBytes+1<<20)
			file, header, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "send the container as a multipart form field named \"file\"", http.StatusBadRequest)
				return
			}
			defer file.Close()
			name := path.Base(header.Filename)
			data, err := io.ReadAll(io.LimitReader(file, int64(containerLimit(name))+1))
			if err != nil {
				http.Error(w, "could not read the uploaded file", http.StatusBadRequest)
				return
			}
			takeContainer(w, r, a, relay, name, data, r.FormValue("package"))
		})

	reg.Add(http.MethodPost, "/api/containers/phone",
		"upload a link container as the phone app sends one, JSON with the file's name and its bytes in base64; handled as POST /api/containers handles the multipart upload",
		func(w http.ResponseWriter, r *http.Request) {
			var f phoneFile
			if !decodePhoneFile(w, r, &f) {
				return
			}
			takeContainer(w, r, a, relay, path.Base(f.Name), f.Data, f.Package)
		})

	// The collection address. Open, because the fetch comes from the JD backend
	// on another host with no session; the token in the path is the
	// credential. See containerRelay.
	reg.AddOpen(http.MethodGet, "/api/containers/relay/{token}",
		"hand an uploaded container to the backend that can decrypt it; the unguessable single-use token is the credential",
		func(w http.ResponseWriter, r *http.Request) {
			it, ok := relay.take(r.PathValue("token"))
			if !ok {
				http.Error(w, "this handover has already been collected or has expired", http.StatusNotFound)
				return
			}
			// A fixed type and nosniff: the bytes are whatever was uploaded,
			// and must not decide how a client treats them.
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Disposition", "attachment; filename="+quoteFilename(it.name))
			_, _ = w.Write(it.data)
		})
}

// phoneFile is a file as the phone app sends it. The group carries a call's
// body as JSON, so the file comes as base64 rather than as a multipart part.
type phoneFile struct {
	Name    string `json:"name"`
	Data    []byte `json:"data"`
	Package string `json:"package"`
}

// decodePhoneFile reads a phoneFile and answers 400 itself when the body holds
// none.
func decodePhoneFile(w http.ResponseWriter, r *http.Request, f *phoneFile) bool {
	if !decodeJSON(w, r, f) {
		return false
	}
	if len(f.Data) == 0 {
		http.Error(w, "send the file as JSON with its name and its bytes in base64 under \"data\"", http.StatusBadRequest)
		return false
	}
	return true
}

// containerLimit is the most an uploaded file named name may hold: an .nzb
// lists a whole release, a container only links.
func containerLimit(name string) int {
	if strings.EqualFold(path.Ext(name), ".nzb") {
		return usenet.MaxNZBBytes
	}
	return container.MaxBytes
}

// takeContainer stages, hands on or refuses an uploaded container, however it
// arrived.
func takeContainer(w http.ResponseWriter, r *http.Request, a *app.App, relay *containerRelay, name string, data []byte, pkg string) {
	if limit := containerLimit(name); len(data) > limit {
		tooBig := "a container over %d bytes is not one"
		if limit == usenet.MaxNZBBytes {
			tooBig = "an .nzb over %d bytes is refused"
		}
		http.Error(w, fmt.Sprintf(tooBig, limit), http.StatusRequestEntityTooLarge)
		return
	}
	if usenet.IsNZB(data) {
		sendNZB(w, a, name, data, pkg)
		return
	}
	kind := container.Detect(name, data)
	// A DLC that carries a file name is staged with that name. Opening
	// it in JDownloader instead takes minutes and drops the name the
	// container recorded.
	if kind == container.KindDLC && container.CanOpenDLC() && container.ValidateDLC(data) == nil {
		opened, err := container.OpenDLCContents(r.Context(), data)
		if err == nil {
			if pkg == "" {
				pkg = opened.Package
			}
			links := make([]resolver.Result, 0, len(opened.Files))
			for _, f := range opened.Files {
				links = append(links, resolver.Result{DirectURL: f.URL, Name: f.Name, Size: f.Size})
			}
			created := a.AddResolvedLinksFrom(links, pkg, app.OriginContainer)
			if created == nil {
				created = []*core.Task{}
			}
			log.Printf("container %q: opened here as dlc, %d links, %d staged", name, len(links), len(created))
			writeJSON(w, map[string]any{
				"kind":    kind,
				"links":   len(links),
				"created": created,
			})
			return
		}
		log.Printf("container %q: handing dlc to JDownloader: %v", name, err)
		handToJD(w, r, a, relay, name, data, pkg)
		return
	}
	links, err := container.Open(r.Context(), name, data)
	switch {
	case err == nil:
		if kind != container.KindText {
			log.Printf("container %q: opened here as %s, %d links", name, kind, len(links))
		}
		created := a.AddLinksFrom(links, pkg, app.OriginContainer)
		if created == nil {
			created = []*core.Task{} // an empty result is [] for clients, never null
		}
		writeJSON(w, map[string]any{
			"kind":    kind,
			"links":   len(links),
			"created": created,
		})
	case errors.Is(err, container.ErrNeedsBackend):
		log.Printf("container %q: handing %s to JDownloader: %v", name, kind, err)
		handToJD(w, r, a, relay, name, data, pkg)
	default:
		// Verbatim: the container package's errors say which check
		// failed, and a generic failure leaves somebody re-downloading
		// the same broken file.
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

// handToJD publishes the container at a fetchable address and points JD at it.
func handToJD(w http.ResponseWriter, r *http.Request, a *app.App, relay *containerRelay, name string, data []byte, pkg string) {
	// Asked before anything is stored, so an instance with no JD says so
	// instead of leaving a handover nobody will collect. The code lets the
	// upload's toast say it in the reader's language.
	if !a.ContainerBackendConfigured() {
		writeJSONStatus(w, http.StatusServiceUnavailable,
			map[string]string{"error": app.ErrNoContainerBackend.Error(), "code": "noJD"})
		return
	}
	origin, ok := handoverOrigin(r)
	if !ok {
		http.Error(w, "this instance has no network address the JDownloader backend could fetch the container from", http.StatusServiceUnavailable)
		return
	}
	token, err := relay.put(name, data)
	if err != nil {
		http.Error(w, "could not prepare the handover", http.StatusInternalServerError)
		return
	}
	url := origin + "/api/containers/relay/" + token
	if err := a.HandContainerToJD(url, name, pkg); err != nil {
		_, _ = relay.take(token) // nothing is going to collect it now
		http.Error(w, "the JDownloader backend refused the container: "+err.Error(), http.StatusBadGateway)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]any{
		"kind":      container.Detect(name, data),
		"handedTo":  "jd",
		"expiresIn": int(relayTTL.Seconds()),
	})
}

// sendNZB queues an uploaded .nzb for a Usenet-capable account. Nothing is
// staged yet; the files arrive over the websocket once the service has them.
// The refusal carries a code, like handToJD's, for the upload's toast.
func sendNZB(w http.ResponseWriter, a *app.App, name string, data []byte, pkg string) {
	service, ok := a.UsenetService()
	if !ok {
		writeJSONStatus(w, http.StatusServiceUnavailable,
			map[string]string{"error": app.ErrNZBNeedsUsenet.Error(), "code": "noUsenet"})
		return
	}
	if _, err := a.AddNZB(app.NZB{Name: releaseName(name), Data: data, Package: pkg, Origin: app.OriginContainer}); err != nil {
		http.Error(w, "the .nzb could not be queued: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]any{
		"kind":     "nzb",
		"handedTo": "usenet",
		"service":  service,
		// The own servers stage the files at once, so the upload says so.
		"own": service == a.OwnUsenetServers().Label(),
	})
}

// requestOrigin is the address this instance was reached on, which is the
// address the backend has to fetch from. It is derived from the request rather
// than configured: a NAS has several, and the one that works is the one the
// browser just used.
func requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if fwd := r.Header.Get("X-Forwarded-Proto"); fwd == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// handoverOrigin is where the JD backend fetches a handed-over container. A
// browser's upload names the address it reached this instance on. A call from
// the group carries no Host, so it falls back to this machine's own listener
// on its first network address, which a backend beside it reaches too.
func handoverOrigin(r *http.Request) (string, bool) {
	if r.Host != "" {
		return requestOrigin(r) + requestBasePath(r), true
	}
	ips := localIPv4s()
	if buildinfo.ListenPort == 0 || len(ips) == 0 {
		return "", false
	}
	return "http://" + net.JoinHostPort(ips[0], strconv.Itoa(buildinfo.ListenPort)) + buildinfo.BasePath, true
}

// quoteFilename puts a name in a Content-Disposition header without letting it
// end the header. Anything unusual is dropped rather than escaped: the name is
// a convenience for the backend, and no part of the app depends on it.
func quoteFilename(name string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range name {
		switch {
		case r < 32 || r == 127, r == '"', r == '\\':
		case r > 126:
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
