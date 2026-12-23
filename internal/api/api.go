// Package api exposes the app over HTTP: a small REST surface plus a WebSocket
// stream under /api, and the embedded SPA everywhere else. Every route registers
// through the table in routes.go.
package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hub"
	"github.com/junkerderprovinz/knightloader/web"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// Handler builds the full HTTP handler.
func Handler(a *app.App) http.Handler {
	reg := newRegistry()
	registerAll(reg, a)

	mux := http.NewServeMux()
	reg.attach(mux, spaHandler())
	end := signInEnded(a)
	a.OnSignInEnded(func(ctx context.Context, account string, what signin.Ending) error {
		// A window lasts no longer than the way in that opened it.
		reg.windows.endAll()
		return end(ctx, account, what)
	})
	switched := func() {
		// Streams and windows were let in under the other rule.
		reg.windows.endAll()
		a.Hub.DropAll()
	}
	var inner http.Handler = reg.windows.front(bearerScheme(a.SignIn.Guard(fortressTabs(a, reg.proxySeen.note(sameOrigin(signInRoutes(a, switched, guard(a, reg, mux))))))))
	if a.MasterLock != nil {
		inner = masterGate(a, reg.tries, inner)
	}
	h := withBasePath(inner)

	// A member's call is answered by this same handler, so it cannot drift
	// from what a browser or an API token gets. Opening the group here means a
	// saved relay takes effect as soon as either binary boots.
	a.SetSelfServeHandler(h)
	applyRelay(a)
	return h
}

// memberCallKey marks a request as a call from a member of this instance's
// group and carries who it is. It is a context value rather than a header
// because a header can be forged by whoever composed the call; memberHandler
// attaches it only after kit/group admitted the member.
type memberCallKey struct{}

// fromGroup reports whether this request is a call from a member of this
// instance's group, over the relay or directly.
func fromGroup(r *http.Request) bool {
	_, ok := memberOf(r)
	return ok
}

// memberOf is the member of the group a request came from.
func memberOf(r *http.Request) (group.Caller, bool) {
	c, ok := r.Context().Value(memberCallKey{}).(group.Caller)
	return c, ok
}

// addsAsAdmin reports whether r comes from somebody with every right, whose
// links may go out with the site sessions of the owner's browsers: the
// signed-in owner, an admin token, the owner's browser extension, or anybody
// on an instance without a password. A phone or an instance of the group
// holds the group's phrase, which is no admin right.
func addsAsAdmin(a *app.App, r *http.Request) bool {
	if fromGroup(r) {
		c, ok := memberOf(r)
		return ok && c.Kind == member.KindExtension
	}
	tok, ok := caller(a, r)
	return ok && (tok == nil || tok.Has(apitoken.ScopeAdmin))
}

// noteAppCall keeps what a phone said about itself on r: the version it runs,
// its Android and whether it shows a Cloudflare Turnstile. The relay carries no
// headers, so a phone puts them on the query. One that lists the Turnstile
// among the captchas it watches can show one too.
func noteAppCall(a *app.App, r *http.Request) {
	c, ok := memberOf(r)
	if !ok || c.Kind != member.KindMobile {
		return
	}
	q := r.URL.Query()
	turnstile := slices.Contains(strings.Split(q.Get("appCan"), ","), "turnstile") ||
		r.URL.Path == "/api/captcha" && slices.Contains(strings.Split(q.Get("watch"), ","), "turnstile")
	a.NoteAppCall(c.ID, q.Get("appVersion"), q.Get("appSystem"), turnstile)
}

// bearerToken reads the RFC 6750 Authorization header, which is how scripts,
// extension background pages and phone apps authenticate without a session
// cookie. The scheme is matched case-insensitively, as the RFC requires.
func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

// tokenSecret is the API token a request carries as a Bearer token or as the
// password of Basic authentication, whose user name is not read. Only the
// debrid drive and the host check take the second form, for the WebDAV
// clients that can send nothing else.
func tokenSecret(r *http.Request) string {
	if s := bearerToken(r); s != "" {
		return s
	}
	if _, pass, ok := r.BasicAuth(); ok {
		return strings.TrimSpace(pass)
	}
	return ""
}

// cookiePath keeps a cookie under the base path, so requests to other
// applications on the same host do not carry it.
func cookiePath(r *http.Request) string {
	if p := requestBasePath(r); p != "" {
		return p
	}
	return "/"
}

// guard refuses API calls without a session once a password is set. The open
// routes come from the registration table, so there is no second list that
// could disagree with it. A request let in on a token carries the token on,
// for requireScope to check against the route.
func guard(a *app.App, reg *Registry, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reg.shutInTunnel(r) {
			refuseTunnel(w)
			return
		}
		// Before the open routes, which a member reaches only when they are
		// on its list too.
		if fromGroup(r) {
			noteAppCall(a, r)
			if reg.admitGroup(a, w, r) {
				next.ServeHTTP(w, r)
			}
			return
		}
		if reg.open(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if tok, ok := caller(a, r); ok {
			if tok != nil {
				r = withToken(r, *tok)
			}
			next.ServeHTTP(w, r)
			return
		}
		// A media player opened from the phone app sends neither cookie nor
		// token, only the link it was given.
		if playTicketOpens(a, r) {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

// sameOrigin keeps other websites from driving this instance through the
// visitor's browser. The UI is served from the same origin as the API, so the
// only cross-origin caller is the browser extension on the relay socket
// (extensionDialsRelay). A site that points its own domain at
// this address passes here, and with a password set the session cookie,
// which the browser keeps for the real name, is what stops it.
//
// Sec-Fetch-Site is set by the browser itself and no page can change it, so it
// still says cross-site where a privacy setting has dropped the Origin. Only
// that value is refused: what a browser counts as one site for a bare LAN
// address is not worth betting an install on, and a client that sends no such
// header is not a browser.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && !originMatchesHost(origin, r.Host) && !extensionDialsRelay(r, origin) {
			http.Error(w, "cross-origin requests are not allowed", http.StatusForbidden)
			return
		}
		if changesState(r.Method) && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "cross-site requests are not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// extensionOrigins are the schemes browsers give an extension's own pages.
// No web page can send an Origin under one of them.
var extensionOrigins = []string{"chrome-extension", "moz-extension", "safari-web-extension"}

// extensionDialsRelay reports whether r is the browser extension opening the
// relay socket this instance serves. That socket has no session to ride, the
// group key in its first frame is the only credential, and an extension's
// origin never matches the instance's host.
func extensionDialsRelay(r *http.Request, origin string) bool {
	if r.Method != http.MethodGet || r.URL.Path != relaySocketPath {
		return false
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && slices.Contains(extensionOrigins, strings.ToLower(u.Scheme))
}

// originMatchesHost compares an Origin header against the host being addressed.
func originMatchesHost(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

func serveWS(a *app.App, w http.ResponseWriter, r *http.Request) {
	// No InsecureSkipVerify: the library then requires Origin to match Host,
	// so a page on another site cannot open this socket under the real name.
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	// The guard let the request in before the upgrade; a reset in between
	// has dropped every stream and must not miss this one.
	if err := admitted(a, r, func() error {
		openStream(a, c, !seesCredentials(r))
		return nil
	}); err != nil {
		c.Close(websocket.StatusPolicyViolation, "unauthorized")
		return
	}
	defer func() {
		a.Hub.Remove(c)
		c.CloseNow()
	}()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		t := time.NewTicker(streamRecheck)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if !stillAdmitted(a, r) {
					// The read loop unregisters the stream once the handshake
					// ends. Removing it here first would let the hub's writer
					// drop the socket before the close frame is out.
					c.Close(websocket.StatusPolicyViolation, "unauthorized")
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		StreamControl(a, c, data)
	}
}

// OpenStream registers c with the hub as a live stream and queues what every
// new stream starts with. The desktop window, which cannot open /api/ws, uses
// it for the streams it carries over Wails events.
func OpenStream(a *app.App, c hub.Conn) { openStream(a, c, false) }

// openStream is OpenStream for a stream that gets only the redacted form of
// what the settings hide and of the tasks' credentials when restricted is set.
func openStream(a *app.App, c hub.Conn, restricted bool) {
	// Queued through the hub rather than written to the socket, and while no
	// task change goes out, so no change reaches the stream ahead of the
	// snapshot it is missing from. The activity snapshot gives a reconnecting
	// client the current counters instead of whatever its last broadcast said.
	a.WithTasks(func(tasks []*core.Task) {
		if restricted {
			a.Hub.AddRestricted(c)
			for i, t := range tasks {
				shown := t.WithoutCredentials()
				tasks[i] = &shown
			}
		} else {
			a.Hub.Add(c)
		}
		a.Hub.SendTo(c, "snapshot", tasks)
	})
	a.Hub.SendTo(c, "activitySnapshot", a.ActivitySnapshot())
}

// wsControl is what a client sends up the socket: which broadcast kinds it
// wants from here on (see hub.Subscribe), or whether its viewer can see it
// (see hub.SetVisible).
type wsControl struct {
	Type    string   `json:"type"`
	Kinds   []string `json:"kinds"`
	Visible *bool    `json:"visible"`
}

// StreamControl applies one frame a client sent up its stream. A frame it
// cannot parse is ignored rather than closing the socket; the read loop is
// there to notice a dead connection, not to police the client.
func StreamControl(a *app.App, c hub.Conn, data []byte) {
	var msg wsControl
	if json.Unmarshal(data, &msg) != nil {
		return
	}
	switch msg.Type {
	case "subscribe":
		a.Hub.Subscribe(c, msg.Kinds)
	case "unsubscribe":
		a.Hub.Unsubscribe(c, msg.Kinds)
	case "visibility":
		if msg.Visible != nil {
			a.Hub.SetVisible(c, *msg.Visible)
		}
	}
}

// spaHandler serves the embedded build, falling back to index.html for
// client-side routes.
//
// The bundle file names carry no content hash, so the committed dist does not
// churn on every build, and embedded files have no modification time. An ETag
// over the file's bytes plus no-cache makes the browser revalidate instead of
// keeping a stale app.js after a redeploy.
func spaHandler() http.Handler {
	// The mime package has no mapping for .webmanifest, and content sniffing
	// would serve a manifest as text/plain. Registered here rather than in an
	// init() so importing the package alone does not change the process-wide
	// table.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")

	sub, _ := fs.Sub(web.Dist, "dist")
	etags := buildETags(sub)
	fileServer := http.FileServer(http.FS(sub))
	index, _ := fs.ReadFile(sub, "index.html")

	serve := func(w http.ResponseWriter, r *http.Request, name string) {
		if tag, ok := etags[name]; ok {
			w.Header().Set("ETag", tag)
		}
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(sub, p); err == nil {
				serve(w, r, p)
				return
			}
		}
		if isQuickAdd(r) {
			// On this page one press on Add queues whatever link the query
			// string brought, so no other site may frame it and steer that
			// press. The rest of the app stays open to dashboards that embed it.
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
		serveIndex(w, r, index)
	})
}

// isQuickAdd reports whether r asks for the QuickAdd page. React Router
// matches the base path and the route without regard to case, and withBasePath
// strips the base only when its letters match exactly.
func isQuickAdd(r *http.Request) bool {
	p := r.URL.Path
	if base := requestBasePath(r); len(p) >= len(base) && strings.EqualFold(p[:len(base)], base) {
		p = p[len(base):]
	}
	return strings.EqualFold(strings.Trim(p, "/"), "quickadd")
}

// serveIndex answers with the page every client-side route starts from. Its
// <base> element names where the app lives, and the build writes every asset
// path relative to it, so one build works at the root and under any prefix.
func serveIndex(w http.ResponseWriter, r *http.Request, index []byte) {
	base := []byte("<head>\n    <base href=\"" + html.EscapeString(requestBasePath(r)) + "/\" />")
	page := bytes.Replace(index, []byte("<head>"), base, 1)
	w.Header().Set("ETag", etagOf(page))
	w.Header().Set("Cache-Control", "no-cache")
	if buildinfo.BasePath == "" {
		w.Header().Add("Vary", "X-Forwarded-Prefix")
	}
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(page))
}

// buildETags hashes every embedded file once at startup; the build does not
// change for the life of the process.
func buildETags(sub fs.FS) map[string]string {
	tags := map[string]string{}
	_ = fs.WalkDir(sub, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(sub, path)
		if err != nil {
			return nil
		}
		tags[path] = etagOf(b)
		return nil
	})
	return tags
}

func etagOf(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// writeJSONStatus is writeJSON with a status other than 200. The header has to
// be set before WriteHeader or it is silently dropped.
func writeJSONStatus(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeRefusal answers with a refusal the interface translates: code names
// the reason and params fill its sentence, while text says the same in
// English for every other client.
func writeRefusal(w http.ResponseWriter, status int, code, text string, params map[string]string) {
	out := map[string]any{"error": text, "code": code}
	if params != nil {
		out["params"] = params
	}
	writeJSONStatus(w, status, out)
}

const (
	// maxJSONBody bounds every JSON body. The decoder buffers a whole string
	// token before it returns, so without a ceiling one request with a
	// gigabyte-long value holds a gigabyte of memory. A settings document or
	// a pasted list of links stays far below it.
	maxJSONBody = 16 << 20
)

// decodeJSON reads a JSON body and answers 400 itself when it cannot. It
// reports whether the body was usable.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJSONUpTo(w, r, v, maxJSONBody)
}

// decodeJSONUpTo is decodeJSON with a lower ceiling, for the routes anybody
// can reach.
func decodeJSONUpTo(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, io.NopCloser(body(r)), limit)).Decode(v)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return false
	case err != nil:
		http.Error(w, "bad json", http.StatusBadRequest)
		return false
	}
	return true
}

// body is r.Body, or an empty reader when there is none. The server always
// sets Body, but the relay builds its own requests with http.NewRequest, which
// leaves it nil for a bodyless call, and decoding that would panic.
func body(r *http.Request) io.Reader {
	if r.Body == nil {
		return strings.NewReader("")
	}
	return r.Body
}

// decodeBody is decodeJSON for routes where an absent body means "all of
// them". Those handlers treat an unreadable body like an empty one, which is
// what makes a bare POST work.
func decodeBody(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(body(r), maxJSONBody)).Decode(v)
}

// decodeOptional is decodeJSON for a route where an empty body means every
// task. A body that does not decode is refused rather than read as empty.
func decodeOptional(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, io.NopCloser(body(r)), maxJSONBody)).Decode(v)
	if err == nil || errors.Is(err, io.EOF) {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return false
	}
	http.Error(w, "bad json", http.StatusBadRequest)
	return false
}

// requireIDs refuses a request that names no tasks, for the routes where
// "none" cannot sensibly mean "all": an empty selection there is a client bug,
// and answering 204 would hide it.
func requireIDs(w http.ResponseWriter, ids []string) bool {
	if len(ids) == 0 {
		http.Error(w, "this needs at least one task id", http.StatusBadRequest)
		return false
	}
	return true
}
