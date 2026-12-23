package api

// The member's side of a window another instance of the group opened on this
// one: each request of it runs through this instance's own handler, coming
// from far away with none of the browser's cookies, and the answer goes back
// in one call.

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

const (
	remotePeerPath = "/api/group/peer/window"
	// remoteFarAway is where every request of a window comes from here, an
	// address nothing takes for its own machine or network.
	remoteFarAway = "192.0.2.1:0"
	// packFrom is the size from which text is packed before it travels.
	packFrom = 1 << 10
)

var remoteMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPost: true,
	http.MethodPut: true, http.MethodPatch: true, http.MethodDelete: true,
}

// openOffer is what a window hears of the sign-in: nobody signs in here, so
// it asks for no password and offers no way out. The owner approved the
// instance that opened it, and that instance asked for its own sign-in.
var openOffer = map[string]any{
	"open": true, "signedIn": false, "owner": "", "minPassword": 0,
	"passkeys": false, "pinned": false, "services": []any{},
}

// closedToWindows are paths closedToWindow closes beside its prefixes: what
// updates or restarts the instance, which the window would lose itself with.
var closedToWindows = []string{
	"POST /api/system/restart",
	"POST /api/system/quit",
	"POST /api/system/update-install",
	"POST /api/system/update-restart",
}

type (
	windowedKey    struct{}
	windowPhoneKey struct{}
)

// windowCall is the context of a window's request: it ends with the call that
// carried it and hides that call, which came from a member of the group and
// would let the request do what the group may. It names the phone the window
// is for, if a phone opened it.
type windowCall struct {
	context.Context
	phone string
}

func (c windowCall) Value(key any) any {
	switch key {
	case windowedKey{}:
		return true
	case windowPhoneKey{}:
		return c.phone
	}
	return nil
}

// windowed reports whether r is a request of a window another instance opened
// here.
func windowed(r *http.Request) bool {
	on, _ := r.Context().Value(windowedKey{}).(bool)
	return on
}

// ownersWindow reports whether r is a request of a window a browser opened
// on another instance, which signed its owner in there. A phone's window
// signs in here like any visitor.
func ownersWindow(r *http.Request) bool {
	return windowed(r) && windowPhone(r) == ""
}

// windowPhone is the phone of the group a window's request r is for, "" for
// a browser's.
func windowPhone(r *http.Request) string {
	phone, _ := r.Context().Value(windowPhoneKey{}).(string)
	return phone
}

// closedToWindow reports whether a request of a window goes through a closed
// door: the sign-in and the lock of the desktop window, the pages the
// fortress opens, the group's own calls, the other instances this one
// reaches, anything that hands out a credential or carries the backups, and
// the updates and restarts. The group, the fortress, the relay and the key a
// window looks at but does not change.
func (reg *Registry) closedToWindow(method, p string) bool {
	under := func(prefix string) bool { return p == prefix || strings.HasPrefix(p, prefix+"/") }
	switch {
	case under("/api/signin") || under("/signin") || under(masterPath) || under(strings.TrimSuffix(kitfortress.OpenPath, "/")) ||
		under(strings.TrimSuffix(remotePrefix, "/")) || under("/api/group/peer") || strings.HasPrefix(p, "/api/instances/"):
		return true
	case tunnelShut[reg.patternOf(method, &url.URL{Path: p})] || slices.Contains(closedToWindows, method+" "+p):
		return true
	case under("/api/key") || under("/api/connect") || under("/api/fortress") || under("/api/relay") || under("/api/group"):
		return changesState(method)
	}
	return false
}

// windowUI is this instance's interface as the window of another instance
// reaches it: every route without the sign-in, apart from the doors
// closedToWindow names.
func (o *remoteWindows) windowUI(w http.ResponseWriter, r *http.Request) {
	p := path.Clean("/" + r.URL.Path)
	phone := windowPhone(r) != ""
	switch {
	case phone && phoneSignIn[r.Method+" "+p]:
		o.a.SelfServeHandler().ServeHTTP(w, r)
	case !phone && r.Method == http.MethodGet && p == signin.APIPrefix+"options":
		writeJSON(w, openOffer)
	case o.reg.closedToWindow(r.Method, p):
		writeRefusal(w, http.StatusForbidden, "closedToWindow",
			"another instance cannot do this, so open KnightLoader at its own address for it", nil)
	default:
		o.a.SelfServeHandler().ServeHTTP(w, r)
	}
}

// answer answers one request of another instance's window.
func (o *remoteWindows) answer(w http.ResponseWriter, r *http.Request) {
	c, ok := memberOf(r)
	if !ok || c.Kind != member.KindInstance {
		writeRefusal(w, http.StatusForbidden, "notFromInstance", "only an approved instance opens this interface", nil)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(body(r), group.MaxCallBytes+1))
	var ask remoteAsk
	var content []byte
	if err == nil {
		content, err = remoteUnframe(raw, &ask)
	}
	// A call the group may send twice changes nothing.
	if err != nil || r.Method == http.MethodGet && changesState(ask.Method) {
		badRemoteAsk(w)
		return
	}
	switch {
	case ask.Phone != "" && !o.phoneHere(ask.Phone):
		writeRefusal(w, http.StatusForbidden, "phoneNotHere", "this instance has not approved the phone the window is for", nil)
		return
	// Without a sign-in everybody here is the owner, and a phone of the
	// group is held to fewer routes than that.
	case ask.Phone != "" && !asksSignIn(o.a):
		writeRefusal(w, http.StatusForbidden, "phoneNeedsPassword",
			"this instance asks for no password, so it opens in no window on a phone", nil)
		return
	// The window would hand this interface to everybody who reaches the
	// instance that opened it. A phone's window is served to that phone alone.
	case ask.Phone == "" && !ask.Guarded && asksSignIn(o.a):
		writeRefusal(w, http.StatusForbidden, "instanceNeedsSignin",
			"this instance has a password, so it opens only on an instance that has one too", nil)
		return
	}
	req, ok := remoteRequest(r.Context(), ask, content)
	if !ok {
		badRemoteAsk(w)
		return
	}
	var jar string
	if ask.Phone != "" {
		jar = phoneJarKey(c.ID, ask)
		o.signIns.into(jar, req, time.Now())
	}
	if req.Method == http.MethodGet && strings.Contains(req.Header.Get("Accept"), "text/html") && !strings.HasPrefix(req.URL.Path, "/api/") {
		log.Printf("group: %s opened the web interface in a window", o.callerName(c.ID))
	}
	rec := &remoteRecorder{header: http.Header{}, gzip: strings.Contains(ask.Header.Get("Accept-Encoding"), "gzip")}
	o.windowUI(rec, req)
	if ask.Phone != "" {
		o.signIns.keep(jar, rec.header.Values("Set-Cookie"), time.Now())
	}
	out := rec.done()
	framed, err := remoteFrame(remoteAnswer{Status: rec.code(), Header: onlyHeaders(rec.header, remoteHeadersOut), Phone: ask.Phone != ""}, out)
	if rec.over || err != nil || len(framed) > maxRemoteAnswer {
		writeRefusal(w, http.StatusRequestEntityTooLarge, "answerTooLarge", "the answer is larger than one call to another instance may carry", nil)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(framed)
}

// callerName is what the log calls member id: its name, or the end of its id
// as the bar of a tab the fortress opened shows it.
func (o *remoteWindows) callerName(id string) string {
	for _, m := range o.a.Federation.GroupMembers() {
		if m.ID == id && m.Name != "" {
			return m.Name
		}
	}
	return id[max(len(id)-printLength, 0):]
}

func badRemoteAsk(w http.ResponseWriter) {
	writeRefusal(w, http.StatusBadRequest, "badRemoteAsk", "the request of the window does not read", nil)
}

// remoteRequest is ask as a request to this instance's handler, coming from
// far away with none of the browser's cookies, or false when ask names
// anything but a path here.
func remoteRequest(ctx context.Context, ask remoteAsk, body []byte) (*http.Request, bool) {
	u, ok := remoteTarget(ask.Target)
	if !ok || !remoteMethods[ask.Method] || !remotePrefixOK(ask.Prefix) {
		return nil, false
	}
	req, err := http.NewRequestWithContext(windowCall{ctx, ask.Phone}, ask.Method, ask.Target, bytes.NewReader(body))
	if err != nil {
		return nil, false
	}
	req.URL, req.RequestURI, req.RemoteAddr, req.Host = u, ask.Target, remoteFarAway, ""
	req.Header = onlyHeaders(ask.Header, remoteHeadersIn)
	req.Header.Set("X-Forwarded-Prefix", ask.Prefix)
	return req, true
}

// remoteTarget checks the path and query a window asks for: one leading
// slash, no scheme, host or backslash, and nothing a route could read as
// another place, such as dots, doubled slashes or an encoded slash.
func remoteTarget(t string) (*url.URL, bool) {
	if !strings.HasPrefix(t, "/") || strings.HasPrefix(t, "//") || strings.Contains(t, `\`) || hasControl(t) {
		return nil, false
	}
	u, err := url.ParseRequestURI(t)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || hasControl(u.Path) {
		return nil, false
	}
	if escaped := strings.ToLower(u.EscapedPath()); strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return nil, false
	}
	p := strings.TrimSuffix(u.Path, "/")
	return u, p == "" || path.Clean(p) == p
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// remotePrefixOK reports whether p is a base path with its trailing slash,
// which the page names as its base.
func remotePrefixOK(p string) bool {
	base, err := ParseBasePath(p)
	return err == nil && base != "" && base+"/" == p
}

func compressible(contentType string) bool {
	t, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return strings.HasPrefix(t, "text/") || strings.HasSuffix(t, "json") || strings.HasSuffix(t, "javascript") ||
		strings.HasSuffix(t, "+xml") || t == "application/xml"
}

// remoteRecorder keeps what a route writes for a window, up to what one call
// carries. Text the route left as it was is packed as it comes, when the
// browser takes gzip, so that less of it crosses the relay and the cap holds
// what travels.
type remoteRecorder struct {
	header http.Header
	status int
	gzip   bool
	body   bytes.Buffer
	pack   *gzip.Writer
	over   bool
}

var errRemoteTooLarge = errors.New("the answer is too large for a window")

func (r *remoteRecorder) Header() http.Header { return r.header }

func (r *remoteRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *remoteRecorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	if r.over {
		return 0, errRemoteTooLarge
	}
	if r.pack == nil && r.body.Len()+len(b) >= packFrom && r.packs() {
		raw := bytes.Clone(r.body.Bytes())
		r.body.Reset()
		r.pack = gzip.NewWriter(&r.body)
		r.header.Set("Content-Encoding", "gzip")
		r.header.Add("Vary", "Accept-Encoding")
		if _, err := r.pack.Write(raw); err != nil {
			return 0, err
		}
	}
	if r.pack == nil {
		if r.body.Len()+len(b) > maxRemoteAnswer {
			r.over = true
			return 0, errRemoteTooLarge
		}
		return r.body.Write(b)
	}
	if _, err := r.pack.Write(b); err != nil {
		return 0, err
	}
	if r.body.Len() > maxRemoteAnswer {
		r.over = true
		return 0, errRemoteTooLarge
	}
	return len(b), nil
}

// packs reports whether what the route writes is text to pack.
func (r *remoteRecorder) packs() bool {
	return r.gzip && r.status == http.StatusOK && r.header.Get("Content-Encoding") == "" && compressible(r.header.Get("Content-Type"))
}

// done ends the packing and returns the body as it travels.
func (r *remoteRecorder) done() []byte {
	if r.pack != nil && r.pack.Close() != nil || r.body.Len() > maxRemoteAnswer {
		r.over = true
	}
	return r.body.Bytes()
}

func (r *remoteRecorder) Flush() {}

func (r *remoteRecorder) code() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}
