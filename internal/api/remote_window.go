package api

// Another instance of the group, its whole web interface, opened in a window
// here. The browser asks this instance under /remote/<id>/<key>/, and every
// request goes on to that member as a sealed call of the group, on whatever
// way the group reaches it. The member runs it through its own routes as if
// the browser stood in front of it, since the owner trusts the instances they
// approved with everything there but the doors closedToWindow names. The
// window's page runs sandboxed, in an origin of its own, and gets in by the
// key in its path that a signed-in browser here asked for, so the member's
// page never acts with this interface's session.

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/relay"
	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/federation"
)

const (
	remotePrefix = "/remote/"

	// remoteTimeout bounds one request of a window, which may be a slow one
	// such as a large list on a member behind the relay.
	remoteTimeout = time.Minute
	// maxRemoteAsk is the most a request of a window may carry, leaving room
	// in the call for its head.
	maxRemoteAsk = group.MaxCallBytes - 64<<10
	// maxRemoteAnswer is what a member may answer a call with on the relay,
	// the narrower of the group's two ways, less room for the head.
	maxRemoteAnswer = maxRelayAnswer - 64<<10
	// remotePerMember is how many requests of the windows go to one member at
	// once, so a page that asks for everything leaves the group its room.
	remotePerMember = 6

	// remoteSandbox is what a window's page may do. Without allow-same-origin
	// it reaches nothing of this interface: not its session, its other
	// windows or the page around it.
	remoteSandbox = "allow-scripts allow-forms allow-downloads allow-popups"
	// windowIdle and windowLife are how long a window's key lives unused and
	// at most, maxWindows how many keys of browsers stand at once and
	// phoneWindows how many of each phone. A phone says when its window
	// closes, so its key lives unused only as long as a phone that went away
	// without saying so may leave it standing.
	windowIdle      = 30 * time.Minute
	phoneWindowIdle = 5 * time.Minute
	windowLife      = 12 * time.Hour
	maxWindows      = 64
	phoneWindows    = 2
)

// remoteHeadersIn are the request headers that reach the member. Cookies and
// credentials stay here: the member never sees this instance's session.
var remoteHeadersIn = []string{
	"Accept", "Accept-Encoding", "Accept-Language", "Cache-Control", "Content-Type",
	"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since",
	"Pragma", "Range", "X-Requested-With",
}

// remoteHeadersOut are the answer headers that reach the browser. A cookie the
// member sets stays with it.
var remoteHeadersOut = []string{
	"Content-Type", "Content-Encoding", "Content-Language", "Content-Disposition",
	"Content-Range", "Accept-Ranges", "Cache-Control", "Etag", "Last-Modified",
	"Expires", "Vary", "Location",
}

func onlyHeaders(h http.Header, names []string) http.Header {
	out := http.Header{}
	for _, name := range names {
		if v := h.Values(name); len(v) > 0 {
			out[name] = append([]string(nil), v...)
		}
	}
	return out
}

// remoteAsk is one request of a window as it travels to the member, with
// Prefix the path the browser sees the member's interface under, Guarded
// whether this interface asks whoever opens it to sign in, and Phone the
// member id of the phone the window is for, as its signed call here named it.
type remoteAsk struct {
	Method  string      `json:"method"`
	Target  string      `json:"target"`
	Header  http.Header `json:"header,omitempty"`
	Prefix  string      `json:"prefix"`
	Guarded bool        `json:"guarded,omitempty"`
	Phone   string      `json:"phone,omitempty"`
}

// remoteAnswer is the member's answer, with Phone set by a member that served
// it as a phone's window.
type remoteAnswer struct {
	Status int         `json:"status"`
	Header http.Header `json:"header,omitempty"`
	Phone  bool        `json:"phone,omitempty"`
}

// remoteFrame puts a head and a body into one call: the head's length in four
// bytes, the head as JSON and then the body as it is, which base64 would
// make a third larger.
func remoteFrame(head any, body []byte) ([]byte, error) {
	h, err := json.Marshal(head)
	if err != nil {
		return nil, err
	}
	out := binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(h)+len(body)), uint32(len(h)))
	return append(append(out, h...), body...), nil
}

func remoteUnframe(raw []byte, head any) ([]byte, error) {
	if len(raw) < 4 {
		return nil, errors.New("a frame without its length")
	}
	n := binary.BigEndian.Uint32(raw)
	if uint64(n) > uint64(len(raw)-4) {
		return nil, errors.New("a frame shorter than it says")
	}
	if err := json.Unmarshal(raw[4:4+n], head); err != nil {
		return nil, err
	}
	return raw[4+n:], nil
}

// remoteWindows are the windows this interface opened on the other instances:
// the keys they go by and the requests under way to each member. A member's
// side of a window is in remote_member.go.
type remoteWindows struct {
	a   *app.App
	reg *Registry

	mu   sync.Mutex
	keys map[string]*remoteWindow
	busy map[string]chan struct{}

	// signIns are the sign-ins made here in the windows phones opened.
	signIns phoneSignIns
}

// remoteWindow is what a window's key opens: the member it shows, the phone
// it was made for, "" for a browser, what keeps it open, and when it was made
// and last used.
type remoteWindow struct {
	member, phone string
	lasts         func() bool
	made, used    time.Time
}

func (w *remoteWindow) stale(now time.Time) bool {
	idle := windowIdle
	if w.phone != "" {
		idle = phoneWindowIdle
	}
	return now.Sub(w.used) > idle || now.Sub(w.made) > windowLife
}

func registerRemoteWindows(reg *Registry, a *app.App) {
	reg.windows = &remoteWindows{a: a, reg: reg}
	reg.Add(http.MethodPost, "/api/connect/members/{id}/window",
		"open the whole web interface of an approved instance of the group in a window here; only for a browser, "+
			"signed in where there is a password, or a phone of the group; answers the window's path below the base path, "+
			"or a refusal code",
		reg.windows.open)
	reg.Add(http.MethodPost, "/api/connect/members/{id}/window/{key}",
		"one request of the window key opens on member {id}, as the phone it was opened for carries it: the request "+
			"as JSON with its body in base64, answered with the window's head and body in one frame",
		reg.windows.fromPhone)
	reg.Add(http.MethodDelete, "/api/connect/members/{id}/window/{key}",
		"close the window key opens on member {id}; only for the phone it was opened for",
		reg.windows.closeForPhone)
	// The group sends a read once more on another way when the first one
	// failed, which a change must never be, so a change travels as a POST.
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		reg.Add(method, remotePeerPath,
			"one request of a window another instance of the group opened on this one, run through this "+
				"instance's own routes; only for an approved instance",
			reg.windows.answer)
	}
}

// issue makes the key of a new window on member for phone, "" for a browser,
// which stays open while lasts reports true and the window is in use. Once
// there are as many as may be, the least used of the browsers' gives way, or
// the oldest of that phone's, so a phone never pushes a browser's out.
func (o *remoteWindows) issue(member, phone string, lasts func() bool, now time.Time) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.keys == nil {
		o.keys = map[string]*remoteWindow{}
	}
	for key, w := range o.keys {
		if w.stale(now) {
			delete(o.keys, key)
		}
	}
	if phone == "" {
		o.giveWay(phone, maxWindows, func(w *remoteWindow) time.Time { return w.used })
	} else {
		o.giveWay(phone, phoneWindows, func(w *remoteWindow) time.Time { return w.made })
	}
	key := rand.Text()
	o.keys[key] = &remoteWindow{member: member, phone: phone, lasts: lasts, made: now, used: now}
	return key
}

// giveWay closes the keys of phone, "" for the browsers, earliest by since
// first, until fewer than limit stand. The caller holds mu.
func (o *remoteWindows) giveWay(phone string, limit int, since func(*remoteWindow) time.Time) {
	for {
		n, first := 0, ""
		for key, w := range o.keys {
			if w.phone != phone {
				continue
			}
			n++
			if first == "" || since(w).Before(since(o.keys[first])) {
				first = key
			}
		}
		if n < limit {
			return
		}
		delete(o.keys, first)
	}
}

// opens reports whether key opens a window on member for phone, "" for a
// browser, and counts it as used.
func (o *remoteWindows) opens(key, member, phone string, now time.Time) bool {
	o.mu.Lock()
	w := o.keys[key]
	if w != nil && w.stale(now) {
		delete(o.keys, key)
		w = nil
	}
	if w == nil || w.member != member || w.phone != phone {
		o.mu.Unlock()
		return false
	}
	w.used = now
	o.mu.Unlock()
	// Asked outside the lock, since the sign-in reads its store for it.
	if !w.lasts() {
		o.close(key)
		return false
	}
	return true
}

func (o *remoteWindows) close(key string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.keys, key)
}

// closeFor closes the window key opens on member, once it was made for phone.
func (o *remoteWindows) closeFor(key, member, phone string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if w := o.keys[key]; w != nil && w.member == member && w.phone == phone {
		delete(o.keys, key)
	}
}

// endAll closes every window, once the kit ended a way in here.
func (o *remoteWindows) endAll() {
	o.mu.Lock()
	defer o.mu.Unlock()
	clear(o.keys)
}

// slot waits until one more request may go to member, and returns what frees
// it again. It fails once ctx ends first.
func (o *remoteWindows) slot(ctx context.Context, member string) (func(), bool) {
	o.mu.Lock()
	if o.busy == nil {
		o.busy = map[string]chan struct{}{}
	}
	ch := o.busy[member]
	if ch == nil {
		ch = make(chan struct{}, remotePerMember)
		o.busy[member] = ch
	}
	o.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, true
	case <-ctx.Done():
		return nil, false
	}
}

// guarded reports whether only somebody who signed in reaches this
// interface. The desktop app opens no port, so its window alone does.
func guarded(a *app.App) bool {
	return closed(a) || buildinfo.Deployment == "desktop"
}

// windowLasts is what keeps a window r opens open, and the phone it is for,
// "" for a browser: the phone's place in the group, the sign-in session r
// carries, or, where nobody needs to sign in, that this stays so. A token, a
// page opened through the fortress and the other members of the group open
// no window.
func windowLasts(a *app.App, r *http.Request) (string, func() bool, bool) {
	if c, ok := memberOf(r); ok {
		if c.Kind != member.KindMobile {
			return "", nil, false
		}
		return c.ID, func() bool { return a.Federation.StillMember(c.ID) }, true
	}
	if tokenSecret(r) != "" {
		return "", nil, false
	}
	if _, opened := kitfortress.Opened(r); opened {
		return "", nil, false
	}
	if !closed(a) {
		return "", func() bool { return !closed(a) }, true
	}
	v, ok := signin.From(r.Context())
	if !ok || v.Via == signin.ViaToken || v.Session() == "" {
		return "", nil, false
	}
	session := v.Session()
	return "", func() bool { return a.SignIn.Alive(context.Background(), session) }, true
}

// open opens a window on member {id} for the browser that asks and answers
// the path it shows the member's interface under. The member is asked for its
// page first, so an instance that cannot be opened says why here rather than
// in the window.
func (o *remoteWindows) open(w http.ResponseWriter, r *http.Request) {
	phone, lasts, ok := windowLasts(o.a, r)
	if !ok {
		writeRefusal(w, http.StatusForbidden, "noBrowserSession", "only a browser or a phone of the group opens another instance in a window", nil)
		return
	}
	id := r.PathValue("id")
	g, ok := o.member(w, id)
	if !ok {
		return
	}
	key := o.issue(id, phone, lasts, time.Now())
	probe := remoteAsk{Method: http.MethodHead, Target: "/", Header: http.Header{"Accept": {"text/html"}}, Prefix: windowBase(r, id, key), Guarded: guarded(o.a)}
	if phone != "" {
		probe.Prefix, probe.Phone = phoneBase(id, key), phone
	}
	answer, _, ok := o.ask(r.Context(), w, g, id, probe, nil)
	if ok && answer.Status != http.StatusOK {
		writeRefusal(w, http.StatusBadGateway, "instanceSilent", "the other instance did not show its interface", nil)
		ok = false
	}
	if !ok {
		o.close(key)
		return
	}
	writeJSON(w, map[string]string{"path": strings.TrimPrefix(remotePrefix, "/") + id + "/" + key + "/"})
}

// member is the group a window on member id goes through, once id is an
// instance approved here. It answers the refusal itself.
func (o *remoteWindows) member(w http.ResponseWriter, id string) (federation.GroupView, bool) {
	if o.a.ModuleOff("federation") {
		refuseFederationOff(w)
		return nil, false
	}
	g := o.a.Federation.View()
	if g == nil {
		writeRefusal(w, http.StatusNotFound, "noGroup", "this instance is in no group", nil)
		return nil, false
	}
	for _, m := range g.Members() {
		if m.ID != id {
			continue
		}
		if m.Kind != member.KindInstance || m.State != group.StateApproved {
			writeRefusal(w, http.StatusForbidden, "instanceNotApproved", "only an instance approved here opens in a window", nil)
			return nil, false
		}
		return g, true
	}
	writeRefusal(w, http.StatusNotFound, "noSuchInstance", "no instance of the group goes by that id", nil)
	return nil, false
}

// windowBase is the path the browser sees member id's interface under in the
// window key opens.
func windowBase(r *http.Request, id, key string) string {
	return requestBasePath(r) + remotePrefix + id + "/" + key + "/"
}

// phoneBase is the path a phone shows member id's interface under in the
// window key opens. The phone serves the window itself, on no base path.
func phoneBase(id, key string) string {
	return remotePrefix + id + "/" + key + "/"
}

// front serves the windows' paths, which check the key in their path, ahead
// of the sign-in, the guard and the origin checks, which would turn away the
// requests of a page in an origin of its own.
func (o *remoteWindows) front(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path+"/" == remotePrefix || strings.HasPrefix(r.URL.Path, remotePrefix) {
			o.serve(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// serve passes one request of a window on to the member it shows, once the
// key in its path opens a window on that member.
func (o *remoteWindows) serve(w http.ResponseWriter, r *http.Request) {
	// The member puts the window's base in front of its redirects already.
	if under, ok := w.(redirectsUnderBase); ok {
		w = under.ResponseWriter
	}
	windowHeaders(w.Header(), r.Header.Get("Origin"))
	id, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), remotePrefix), "/")
	key, rest, inside := strings.Cut(rest, "/")
	if !inside || !o.opens(key, id, "", time.Now()) {
		writeRefusal(w, http.StatusGone, "windowClosed", "this window is closed, open the instance again", nil)
		return
	}
	if r.Method == http.MethodOptions {
		remotePreflight(w, r)
		return
	}
	// No call of the group carries a socket. The interface reads its lists
	// every few seconds instead while the socket is down.
	if r.Header.Get("Upgrade") != "" {
		writeRefusal(w, http.StatusNotImplemented, "windowNoStream", "a window on another instance has no live stream", nil)
		return
	}
	g, ok := o.member(w, id)
	if !ok {
		return
	}
	target := "/" + rest
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	ask := remoteAsk{
		Method:  r.Method,
		Target:  target,
		Header:  onlyHeaders(r.Header, remoteHeadersIn),
		Prefix:  windowBase(r, id, key),
		Guarded: guarded(o.a),
	}
	sent, err := io.ReadAll(io.LimitReader(body(r), maxRemoteAsk+1))
	if err != nil {
		http.Error(w, "could not read the request body", http.StatusBadRequest)
		return
	}
	answer, content, ok := o.ask(r.Context(), w, g, id, ask, sent)
	if !ok {
		return
	}
	writeRemoteHead(w, answer, ask.Prefix)
	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}

// windowHeaders are the headers every answer of a window carries, to a page
// that asks from origin. Only this interface frames a window, and the page
// inside runs in an origin of its own, also when it is opened on its own.
func windowHeaders(h http.Header, origin string) {
	h.Set("Content-Security-Policy", "sandbox "+remoteSandbox+"; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	if origin == "null" {
		h.Set("Access-Control-Allow-Origin", "null")
	}
	h.Add("Vary", "Origin")
}

// remotePreflight answers the browser's question before a window's page sends
// a change.
func remotePreflight(w http.ResponseWriter, r *http.Request) {
	preflightHeaders(w.Header(), r.Header.Get("Access-Control-Request-Headers"))
	w.WriteHeader(http.StatusNoContent)
}

// preflightHeaders allow the methods and, of the headers requested, those
// that reach the member, nothing else.
func preflightHeaders(h http.Header, requested string) {
	var allowed []string
	for _, name := range strings.Split(requested, ",") {
		name = http.CanonicalHeaderKey(strings.TrimSpace(name))
		if slices.Contains(remoteHeadersIn, name) {
			allowed = append(allowed, name)
		}
	}
	h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE")
	if len(allowed) > 0 {
		h.Set("Access-Control-Allow-Headers", strings.Join(allowed, ", "))
	}
	h.Set("Access-Control-Max-Age", "600")
	h.Set("Cache-Control", "no-store")
}

// ask sends one request of a window to member id and returns its answer, or
// writes why there is none and reports false.
func (o *remoteWindows) ask(ctx context.Context, w http.ResponseWriter, g federation.GroupView, id string, ask remoteAsk, body []byte) (remoteAnswer, []byte, bool) {
	framed, err := remoteFrame(ask, body)
	if err != nil || len(body) > maxRemoteAsk || len(framed) > group.MaxCallBytes {
		writeRefusal(w, http.StatusRequestEntityTooLarge, "requestTooLarge", "this is more than one request to another instance may carry", nil)
		return remoteAnswer{}, nil, false
	}
	release, ok := o.slot(ctx, id)
	if !ok {
		return remoteAnswer{}, nil, false
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	method := http.MethodGet
	if changesState(ask.Method) {
		method = http.MethodPost
	}
	status, out, err := g.Call(ctx, id, method, remotePeerPath, framed)
	if err != nil {
		writeRemoteFailure(w, err)
		return remoteAnswer{}, nil, false
	}
	if status != http.StatusOK {
		writeMemberRefusal(w, status, out)
		return remoteAnswer{}, nil, false
	}
	var answer remoteAnswer
	content, err := remoteUnframe(out, &answer)
	if err != nil {
		writeRefusal(w, http.StatusBadGateway, "instanceGarbled", "the other instance answered with something that does not read", nil)
		return remoteAnswer{}, nil, false
	}
	// A member that does not say it served a phone's window would have served
	// it with every right of a browser's.
	if ask.Phone != "" && !answer.Phone {
		writeRefusal(w, http.StatusNotImplemented, "instanceTooOld", "the other instance runs a release that opens in no window on a phone", nil)
		return remoteAnswer{}, nil, false
	}
	return answer, content, true
}

// writeRemoteHead writes the member's status and headers.
func writeRemoteHead(w http.ResponseWriter, a remoteAnswer, prefix string) {
	remoteHead(w.Header(), a, prefix)
	w.WriteHeader(a.Status)
}

// remoteHead puts the member's headers that reach the browser into h. An
// address it sends the browser to stays inside its window.
func remoteHead(h http.Header, a remoteAnswer, prefix string) {
	for name, values := range onlyHeaders(a.Header, remoteHeadersOut) {
		h[name] = values
	}
	if loc := h.Get("Location"); loc != "" {
		u, err := url.Parse(loc)
		switch {
		case err != nil || u.Scheme != "" || u.Host != "" || strings.HasPrefix(loc, "//"):
			h.Del("Location")
		case strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, prefix):
			h.Set("Location", prefix+strings.TrimPrefix(loc, "/"))
		}
	}
}

// writeRemoteFailure answers a call to the member that got no answer, or one
// from where this instance still waits for approval.
func writeRemoteFailure(w http.ResponseWriter, err error) {
	var untrusted *relay.UntrustedAnswer
	switch {
	case errors.As(err, &untrusted) && untrusted.Status == http.StatusForbidden && strings.Contains(string(untrusted.Body), `"memberPending"`):
		writeRefusal(w, http.StatusForbidden, "instanceWaiting", "the other instance has not approved this one yet", nil)
	case errors.Is(err, group.ErrUnreachable):
		writeRefusal(w, http.StatusBadGateway, "instanceAway", err.Error(), nil)
	default:
		writeRefusal(w, http.StatusBadGateway, "instanceSilent", err.Error(), nil)
	}
}

// writeMemberRefusal passes on a refusal of the window's route at the
// member. A member without the route answers like any address it does not
// know, with no code: it runs a release from before the window.
func writeMemberRefusal(w http.ResponseWriter, status int, body []byte) {
	if status == http.StatusNotFound && !strings.Contains(string(body), `"code"`) {
		writeRefusal(w, http.StatusNotImplemented, "instanceTooOld", "the other instance runs a release that opens in no window", nil)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
