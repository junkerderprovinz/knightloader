package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"

	"github.com/junkerderprovinz/knightloader/internal/app"
)

// openerID is the member id the instance that opens a window goes by at the
// member.
var openerID = strings.Repeat("e", 40)

// phoneID is the member id of the phone of the opener's group.
var phoneID = idAs("phone-member", member.KindMobile)

// windowGroup is a group whose members are nas, the instance b, which takes
// every call the way kit/group hands it a member's call, and a phone. It
// keeps the asks of the windows that reached b.
type windowGroup struct {
	b     *app.App
	state group.State

	mu       sync.Mutex
	phoneOut bool
	asks     []remoteAsk
}

func (g *windowGroup) Members() []group.Member {
	g.mu.Lock()
	defer g.mu.Unlock()
	members := []group.Member{{ID: nasID, Kind: member.KindInstance, Name: "nas", Relay: true, State: g.state}}
	if !g.phoneOut {
		members = append(members, group.Member{ID: phoneID, Kind: member.KindMobile, Name: "phone", Relay: true, State: group.StateApproved})
	}
	return members
}

func (g *windowGroup) takePhoneOut() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.phoneOut = true
}
func (g *windowGroup) RelayConnected() bool { return true }
func (g *windowGroup) Close() error         { return nil }
func (g *windowGroup) Call(ctx context.Context, _, method, path string, body []byte) (int, []byte, error) {
	var ask remoteAsk
	if _, err := remoteUnframe(body, &ask); err == nil {
		g.mu.Lock()
		g.asks = append(g.asks, ask)
		g.mu.Unlock()
	}
	req := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	serveMember(g.b, g.b.SelfServeHandler(), group.Caller{ID: openerID, Kind: member.KindInstance}, rec, req)
	return rec.Code, rec.Body.Bytes(), nil
}

func (g *windowGroup) asked() []remoteAsk {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]remoteAsk(nil), g.asks...)
}

// windowPair is the opener's server, the opener and the member nas of its
// group.
type windowPair struct {
	srv   *httptest.Server
	a, b  *app.App
	group *windowGroup
}

func pairForWindows(t *testing.T) *windowPair {
	t.Helper()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	b := testApp(t)
	Handler(b)
	g := &windowGroup{b: b, state: group.StateApproved}
	a.Federation.SetGroup(g)
	b.Federation.SetGroup(memberSide{})
	return &windowPair{srv: srv, a: a, b: b, group: g}
}

// memberSide is the group as nas sees it: the opener and the phone, both
// approved.
type memberSide struct{}

func (memberSide) Members() []group.Member {
	return []group.Member{
		{ID: openerID, Kind: member.KindInstance, Name: "opener", Relay: true, State: group.StateApproved},
		{ID: phoneID, Kind: member.KindMobile, Name: "phone", Relay: true, State: group.StateApproved},
	}
}
func (memberSide) RelayConnected() bool { return true }
func (memberSide) Close() error         { return nil }
func (memberSide) Call(context.Context, string, string, string, []byte) (int, []byte, error) {
	return 0, nil, group.ErrUnreachable
}

// open asks the opener for a window on nas, as c, and returns the answer and
// the window's path from the root.
func (p *windowPair) open(t *testing.T, c *http.Client) (int, []byte, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, p.srv.URL+"/api/connect/members/"+nasID+"/window", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := readAll(resp)
	var out struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(body, &out)
	return resp.StatusCode, body, "/" + out.Path
}

func (p *windowPair) mustOpen(t *testing.T, c *http.Client) string {
	t.Helper()
	code, body, path := p.open(t, c)
	if code != http.StatusOK {
		t.Fatalf("opening a window = %d %s", code, body)
	}
	return path
}

// in sends a request of the window at path, as its sandboxed page does.
func (p *windowPair) in(t *testing.T, c *http.Client, method, path string, header http.Header) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, p.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := readAll(resp)
	return resp, body
}

func codeOf(body []byte) string {
	var out struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &out)
	return out.Code
}

func TestOpenShowsTheMembersWholeInterfaceInASandbox(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	path := p.mustOpen(t, http.DefaultClient)
	if !strings.HasPrefix(path, "/remote/"+nasID+"/") || !strings.HasSuffix(path, "/") {
		t.Fatalf("the window's path = %q", path)
	}
	resp, body := p.in(t, http.DefaultClient, http.MethodGet, path, http.Header{"Accept": {"text/html"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `<base href="`+path+`" />`) {
		t.Fatalf("the window's page = %d, want the member's page under %s: %.300s", resp.StatusCode, path, body)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox "+remoteSandbox) || !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Errorf("the window's page has the policy %q, want it sandboxed and framed here alone", csp)
	}
	resp, body = p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", nil)
	var tasks []json.RawMessage
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &tasks) != nil {
		t.Errorf("the member's task list in the window = %d %s", resp.StatusCode, body)
	}
}

func TestOnlyTheWindowsPathsAreSandboxedAndOpenToTheirOwnOrigin(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	path := p.mustOpen(t, http.DefaultClient)
	resp, _ := p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", http.Header{"Origin": {"null"}})
	if resp.Header.Get("Access-Control-Allow-Origin") != "null" {
		t.Errorf("the window's own origin may not read its answers: %v", resp.Header)
	}
	resp, _ = p.in(t, http.DefaultClient, http.MethodGet, "/", nil)
	if strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") || resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("this instance's own page carries the window's headers: %v", resp.Header)
	}
}

func TestAWindowKeyOpensOnlyTheWindowItWasMadeFor(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	path := p.mustOpen(t, http.DefaultClient)
	key := strings.Split(path, "/")[3]
	for _, other := range []string{
		"/remote/" + nasID + "/" + rand.Text() + "/",
		"/remote/" + strings.Repeat("f", 40) + "/" + key + "/",
		"/remote/" + nasID + "/",
		"/remote/",
	} {
		resp, body := p.in(t, http.DefaultClient, http.MethodGet, other, nil)
		if resp.StatusCode != http.StatusGone || codeOf(body) != "windowClosed" {
			t.Errorf("%s = %d %s, want the window closed", other, resp.StatusCode, body)
		}
	}
	if n := len(p.group.asked()); n != 1 {
		t.Errorf("the member was asked %d times, want once, for the opening", n)
	}
}

func TestAWindowClosesHalfAnHourAfterItWasLastUsed(t *testing.T) {
	t.Parallel()
	var w remoteWindows
	start := time.Now()
	key := w.issue(nasID, "", func() bool { return true }, start)
	if !w.opens(key, nasID, "", start.Add(29*time.Minute)) {
		t.Fatal("a window used within half an hour closed")
	}
	if !w.opens(key, nasID, "", start.Add(58*time.Minute)) {
		t.Fatal("each use did not keep the window open for another half hour")
	}
	if w.opens(key, nasID, "", start.Add(89*time.Minute)) {
		t.Error("a window unused for more than half an hour still opens")
	}
}

func TestAWindowClosesTwelveHoursAfterItOpenedHoweverOftenItIsUsed(t *testing.T) {
	t.Parallel()
	var w remoteWindows
	start := time.Now()
	key := w.issue(nasID, "", func() bool { return true }, start)
	at := start
	for at.Before(start.Add(windowLife - 20*time.Minute)) {
		at = at.Add(20 * time.Minute)
		if !w.opens(key, nasID, "", at) {
			t.Fatalf("a window in use closed after %v", at.Sub(start))
		}
	}
	if w.opens(key, nasID, "", start.Add(windowLife+time.Minute)) {
		t.Error("a window still opens after twelve hours")
	}
}

func TestAtMostSixtyFourWindowsStandAndTheLeastUsedGivesWay(t *testing.T) {
	t.Parallel()
	var w remoteWindows
	start := time.Now()
	keys := make([]string, 0, maxWindows+1)
	for i := range maxWindows + 1 {
		keys = append(keys, w.issue(nasID, "", func() bool { return true }, start.Add(time.Duration(i)*time.Second)))
	}
	if len(w.keys) != maxWindows {
		t.Errorf("%d windows stand, want %d", len(w.keys), maxWindows)
	}
	now := start.Add(time.Hour / 2)
	if w.opens(keys[0], nasID, "", now) {
		t.Error("the least used window did not give way to the new one")
	}
	if !w.opens(keys[maxWindows], nasID, "", now) {
		t.Error("the newest window does not open")
	}
}

func TestAWindowClosesWithTheSignInThatOpenedIt(t *testing.T) {
	t.Parallel()
	var w remoteWindows
	alive := true
	key := w.issue(nasID, "", func() bool { return alive }, time.Now())
	alive = false
	if w.opens(key, nasID, "", time.Now()) {
		t.Fatal("a window outlived the sign-in that opened it")
	}
	alive = true
	if w.opens(key, nasID, "", time.Now()) {
		t.Error("a window closed once opened again")
	}
}

func TestEndingTheSignInsClosesEveryWindow(t *testing.T) {
	t.Parallel()
	var w remoteWindows
	keys := []string{w.issue(nasID, "", func() bool { return true }, time.Now()), w.issue("other", "", func() bool { return true }, time.Now())}
	w.endAll()
	for _, key := range keys {
		if w.opens(key, nasID, "", time.Now()) || w.opens(key, "other", "", time.Now()) {
			t.Errorf("window %s is still open after every sign-in ended", key)
		}
	}
}

func TestSigningOutClosesTheWindowsOfTheSession(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	setPassword(t, p.a, openerPassword)
	c, _ := signedIn(t, p.srv.URL, openerPassword)
	path := p.mustOpen(t, c)
	if resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("the window before the sign-out = %d %s", resp.StatusCode, body)
	}
	if code, body := postTo(t, c, p.srv.URL+"/api/signin/v1/logout", nil); code/100 != 2 {
		t.Fatalf("signing out = %d %s", code, body)
	}
	if resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", nil); resp.StatusCode != http.StatusGone {
		t.Errorf("the window after the sign-out = %d %s, want it closed", resp.StatusCode, body)
	}
}

func TestOnlyASignedInBrowserOpensAWindow(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	session := setPassword(t, p.a, openerPassword)
	if code, body, _ := p.open(t, http.DefaultClient); code != http.StatusUnauthorized {
		t.Errorf("opening without a sign-in = %d %s, want 401", code, body)
	}
	token := kitTokenWith(t, p.a, session, "admin")
	req, _ := http.NewRequest(http.MethodPost, p.srv.URL+"/api/connect/members/"+nasID+"/window", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := readAll(resp)
	if resp.StatusCode != http.StatusForbidden || codeOf(body) != "noBrowserSession" {
		t.Errorf("opening with an admin token = %d %s, want a browser asked for", resp.StatusCode, body)
	}
}

func TestNoOtherMemberOfTheGroupOpensAWindow(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	for _, kind := range []member.Kind{member.KindExtension, member.KindInstance} {
		code, body, _ := p.phoneOpens(t, memberCall(kind, http.MethodPost, "/api/connect/members/"+nasID+"/window", ""))
		if code != http.StatusForbidden || codeOf(body) != "noBrowserSession" {
			t.Errorf("a member of kind %s opening a window = %d %s, want it refused", kind, code, body)
		}
	}
}

// memberCall is a request as a member of kind makes it once kit/group let it
// through.
func memberCall(kind member.Kind, method, target, body string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	c := group.Caller{ID: idAs("member-"+string(kind), kind), Kind: kind}
	return r.WithContext(context.WithValue(r.Context(), memberCallKey{}, c))
}

// phoneOpens sends req, a member's call, to the opener and returns the answer
// and the window's path from the root.
func (p *windowPair) phoneOpens(t *testing.T, req *http.Request) (int, []byte, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	p.a.SelfServeHandler().ServeHTTP(rec, req)
	var out struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, rec.Body.Bytes(), "/" + out.Path
}

func (p *windowPair) mustOpenAsPhone(t *testing.T) string {
	t.Helper()
	code, body, path := p.phoneOpens(t, groupCall(http.MethodPost, "/api/connect/members/"+nasID+"/window", ""))
	if code != http.StatusOK {
		t.Fatalf("a phone opening a window = %d %s", code, body)
	}
	return path
}

// phoneRoute is the route a phone sends the requests of the window at path
// to, and closes it with.
func phoneRoute(path string) string {
	parts := strings.Split(path, "/")
	return "/api/connect/members/" + parts[2] + "/window/" + parts[3]
}

// asPhone sends one request of the window at path as the phone as carries
// it, and returns the status of the call and, once it is 200, the window's
// answer.
func (p *windowPair) asPhone(t *testing.T, as group.Caller, path string, ask phoneAsk) (int, remoteAnswer, []byte) {
	t.Helper()
	raw, err := json.Marshal(ask)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, phoneRoute(path), bytes.NewReader(raw))
	req.Host = "127.0.0.1:8080"
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), memberCallKey{}, as))
	rec := httptest.NewRecorder()
	p.a.SelfServeHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		return rec.Code, remoteAnswer{}, rec.Body.Bytes()
	}
	var answer remoteAnswer
	content, err := remoteUnframe(rec.Body.Bytes(), &answer)
	if err != nil {
		t.Fatalf("the window's answer to the phone does not unframe: %v", err)
	}
	return rec.Code, answer, content
}

var thePhone = group.Caller{ID: phoneID, Kind: member.KindMobile}

func TestAPhoneOfTheGroupOpensAWindowOfItsOwn(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	p.signInAsPhone(t, path)
	if !strings.HasPrefix(path, "/remote/"+nasID+"/") || !strings.HasSuffix(path, "/") {
		t.Fatalf("the phone's window path = %q", path)
	}
	code, answer, content := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/", Header: http.Header{"Accept": {"text/html"}}})
	if code != http.StatusOK || answer.Status != http.StatusOK || !strings.Contains(string(content), `<base href="`+path+`" />`) {
		t.Fatalf("the phone's window page = %d %d, want the member's page under %s: %.300s", code, answer.Status, path, content)
	}
	if csp := answer.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox "+remoteSandbox) {
		t.Errorf("the phone's window page has the policy %q, want it sandboxed", csp)
	}
	code, answer, content = p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks", Header: http.Header{"Origin": {"null"}}})
	var tasks []json.RawMessage
	if code != http.StatusOK || answer.Status != http.StatusOK || json.Unmarshal(content, &tasks) != nil {
		t.Errorf("the member's task list in the phone's window = %d %d %s", code, answer.Status, content)
	}
	if answer.Header.Get("Access-Control-Allow-Origin") != "null" {
		t.Errorf("the window's own origin may not read its answers on the phone: %v", answer.Header)
	}
}

func TestAPhonesWindowOpensForThatPhoneAlone(t *testing.T) {
	t.Parallel()
	p, path := guardedPair(t)
	other := group.Caller{ID: idAs("another-phone", member.KindMobile), Kind: member.KindMobile}
	if code, _, body := p.asPhone(t, other, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"}); code != http.StatusGone || codeOf(body) != "windowClosed" {
		t.Errorf("another phone in the window = %d %s, want it closed", code, body)
	}
	if resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", nil); resp.StatusCode != http.StatusGone {
		t.Errorf("a browser in the phone's window = %d %s, want it closed", resp.StatusCode, body)
	}
	owner, _ := signedIn(t, p.srv.URL, openerPassword)
	browser := p.mustOpen(t, owner)
	if code, _, body := p.asPhone(t, thePhone, browser, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"}); code != http.StatusGone {
		t.Errorf("the phone in a browser's window = %d %s, want it closed", code, body)
	}
}

func TestAPhoneTakenOutOfTheGroupLosesItsWindows(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	if code, _, body := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"}); code != http.StatusOK {
		t.Fatalf("the phone's window before it was taken out = %d %s", code, body)
	}
	p.group.takePhoneOut()
	if code, _, body := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"}); code != http.StatusGone || codeOf(body) != "windowClosed" {
		t.Errorf("the window of a phone taken out of the group = %d %s, want it closed", code, body)
	}
}

func TestAPhoneClosesItsWindow(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	other := httptest.NewRecorder()
	p.a.SelfServeHandler().ServeHTTP(other, memberCall(member.KindMobile, http.MethodDelete, phoneRoute(path), ""))
	if code, _, body := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"}); code != http.StatusOK {
		t.Fatalf("another phone closed this phone's window: %d %s", code, body)
	}
	rec := httptest.NewRecorder()
	p.a.SelfServeHandler().ServeHTTP(rec, groupCall(http.MethodDelete, phoneRoute(path), ""))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("closing the window = %d %s", rec.Code, rec.Body)
	}
	if code, _, body := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"}); code != http.StatusGone || codeOf(body) != "windowClosed" {
		t.Errorf("a closed window = %d %s, want it gone", code, body)
	}
	if resp, body := p.in(t, http.DefaultClient, http.MethodGet, path, nil); resp.StatusCode != http.StatusGone {
		t.Errorf("the path of a closed window = %d %s, want it gone", resp.StatusCode, body)
	}
}

func TestAPhonesWindowClosesFiveMinutesAfterItWasLastUsed(t *testing.T) {
	t.Parallel()
	var w remoteWindows
	start := time.Now()
	key := w.issue(nasID, phoneID, func() bool { return true }, start)
	if !w.opens(key, nasID, phoneID, start.Add(4*time.Minute)) {
		t.Fatal("a phone's window used within five minutes closed")
	}
	if w.opens(key, nasID, phoneID, start.Add(10*time.Minute)) {
		t.Error("a phone's window unused for more than five minutes still opens")
	}
}

func TestAPhonesWindowFindsTheSameDoorsClosed(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	for _, c := range []struct{ method, target string }{
		{http.MethodPost, "/api/signin/v1/login/passkey"},
		{http.MethodPost, "/api/connect/reveal"},
		{http.MethodPost, "/api/system/restart"},
	} {
		code, answer, content := p.asPhone(t, thePhone, path, phoneAsk{Method: c.method, Target: c.target})
		if code != http.StatusOK || answer.Status != http.StatusForbidden || codeOf(content) != "closedToWindow" {
			t.Errorf("%s %s in a phone's window = %d %d %s, want a closed door", c.method, c.target, code, answer.Status, content)
		}
	}
	for _, target := range []string{"//elsewhere/", "/api/../api/settings"} {
		if code, _, body := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: target}); code != http.StatusBadRequest {
			t.Errorf("a phone asking for %q = %d %s, want it refused", target, code, body)
		}
	}
	code, answer, _ := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/ws", Header: http.Header{"Upgrade": {"websocket"}}})
	if code != http.StatusNotImplemented {
		t.Errorf("the live stream in a phone's window = %d %d", code, answer.Status)
	}
}

func TestAPhonesWindowKeepsThePhonesHeadersHere(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks", Header: http.Header{
		"Accept":        {"application/json"},
		"Cookie":        {"a=b"},
		"Authorization": {"Bearer secret"},
		"Origin":        {"null"},
	}})
	asks := p.group.asked()
	got := asks[len(asks)-1]
	for _, name := range []string{"Cookie", "Authorization", "Origin"} {
		if v := got.Header.Get(name); v != "" {
			t.Errorf("%s reached the member as %q", name, v)
		}
	}
	if got.Prefix != path || got.Phone != phoneID {
		t.Errorf("the member was asked under %q for phone %q, want %q and the phone", got.Prefix, got.Phone, path)
	}
}

func TestAMemberWithoutAPasswordOpensNoWindowForAPhone(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	if code, body, _ := p.phoneOpens(t, groupCall(http.MethodPost, "/api/connect/members/"+nasID+"/window", "")); code != http.StatusForbidden || codeOf(body) != "phoneNeedsPassword" {
		t.Errorf("a member without a password opened for a phone: %d %s", code, body)
	}
}

func TestAnOpenerWithoutAPasswordOpensAPhonesWindowOnAMemberWithOne(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"})
	for _, ask := range p.group.asked() {
		if ask.Guarded {
			t.Errorf("an opener anybody reaches sent %s %s as guarded", ask.Method, ask.Target)
		}
	}
	if code, answer, _ := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/tasks"}); code != http.StatusOK || answer.Status != http.StatusUnauthorized {
		t.Errorf("the member's tasks in the window before signing in = %d %d", code, answer.Status)
	}
}

// phonePair is a pair whose member has a password, which a phone's window
// needs before it opens.
func phonePair(t *testing.T) *windowPair {
	t.Helper()
	p := pairForWindows(t)
	setPassword(t, p.b, memberPassword)
	return p
}

// signInAsPhone signs the window at path in with the member's password.
func (p *windowPair) signInAsPhone(t *testing.T, path string) {
	t.Helper()
	code, answer, content := p.asPhone(t, thePhone, path, phoneAsk{
		Method: http.MethodPost,
		Target: "/api/signin/v1/login",
		Header: http.Header{"Content-Type": {"application/json"}},
		Body:   []byte(`{"password":` + strconv.Quote(memberPassword) + `}`),
	})
	if code != http.StatusOK || answer.Status != http.StatusOK {
		t.Fatalf("signing the phone's window in = %d %d %s", code, answer.Status, content)
	}
}

// guardedPair is a pair whose opener and member both have a password, and the
// path of a window the phone opened on the member.
func guardedPair(t *testing.T) (*windowPair, string) {
	t.Helper()
	p := pairForWindows(t)
	setPassword(t, p.b, memberPassword)
	setPassword(t, p.a, openerPassword)
	return p, p.mustOpenAsPhone(t)
}

func TestAPhonesWindowIsNoOwnerOnTheMember(t *testing.T) {
	t.Parallel()
	p, path := guardedPair(t)
	for _, target := range []string{"/api/tasks", "/api/settings", "/api/accounts"} {
		code, answer, content := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: target})
		if code != http.StatusOK || answer.Status != http.StatusUnauthorized {
			t.Errorf("GET %s in a phone's window on a member with a password = %d %d %.200s, want it signed out", target, code, answer.Status, content)
		}
	}
	code, answer, content := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/signin/v1/options"})
	var offer struct {
		Open bool `json:"open"`
	}
	if code != http.StatusOK || answer.Status != http.StatusOK || json.Unmarshal(content, &offer) != nil || offer.Open {
		t.Errorf("the sign-in a phone's window sees = %d %d %s, want the member's own", code, answer.Status, content)
	}
}

func TestAPhonesWindowSignsInWithTheMembersPassword(t *testing.T) {
	t.Parallel()
	p, path := guardedPair(t)
	login := func(pw string) (int, remoteAnswer) {
		code, answer, _ := p.asPhone(t, thePhone, path, phoneAsk{
			Method: http.MethodPost,
			Target: "/api/signin/v1/login",
			Header: http.Header{"Content-Type": {"application/json"}},
			Body:   []byte(`{"password":` + strconv.Quote(pw) + `}`),
		})
		return code, answer
	}
	if code, answer := login(openerPassword); code != http.StatusOK || answer.Status == http.StatusOK {
		t.Errorf("the opener's password signed a phone's window in on the member: %d %d", code, answer.Status)
	}
	code, answer := login(memberPassword)
	if code != http.StatusOK || answer.Status != http.StatusOK {
		t.Fatalf("signing in with the member's password = %d %d", code, answer.Status)
	}
	if c := answer.Header.Values("Set-Cookie"); len(c) > 0 {
		t.Errorf("the member's session left it: %v", c)
	}
	if code, answer, content := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/settings"}); code != http.StatusOK || answer.Status != http.StatusOK {
		t.Errorf("the settings after signing in = %d %d %.200s", code, answer.Status, content)
	}
	other := p.mustOpenAsPhone(t)
	if code, answer, _ := p.asPhone(t, thePhone, other, phoneAsk{Method: http.MethodGet, Target: "/api/settings"}); code != http.StatusOK || answer.Status != http.StatusUnauthorized {
		t.Errorf("another window of the phone rode the sign-in: %d %d", code, answer.Status)
	}
	if code, answer, _ := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/signin/v1/me/tokens"}); code != http.StatusOK || answer.Status != http.StatusForbidden {
		t.Errorf("a phone's window signed in reached the tokens: %d %d", code, answer.Status)
	}
	p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodPost, Target: "/api/signin/v1/logout", Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(`{}`)})
	if code, answer, _ := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodGet, Target: "/api/settings"}); code != http.StatusOK || answer.Status != http.StatusUnauthorized {
		t.Errorf("the settings after signing out = %d %d", code, answer.Status)
	}
}

func TestAMemberRefusesAWindowForAPhoneItDoesNotKnow(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	p.b.Federation.SetGroup(nil)
	if code, body, _ := p.phoneOpens(t, groupCall(http.MethodPost, "/api/connect/members/"+nasID+"/window", "")); code != http.StatusForbidden || codeOf(body) != "phoneNotHere" {
		t.Errorf("a member opened for a phone that is not in its group: %d %s", code, body)
	}
}

func TestAThirdWindowOfAPhoneReplacesItsOldestAndLeavesTheBrowsersAlone(t *testing.T) {
	t.Parallel()
	var w remoteWindows
	start := time.Now()
	open := func() bool { return true }
	browsers := make([]string, 0, maxWindows)
	for i := range maxWindows {
		browsers = append(browsers, w.issue(nasID, "", open, start.Add(time.Duration(i)*time.Second)))
	}
	phone := []string{
		w.issue(nasID, phoneID, open, start.Add(time.Minute)),
		w.issue(nasID, phoneID, open, start.Add(2*time.Minute)),
		w.issue(nasID, phoneID, open, start.Add(3*time.Minute)),
	}
	now := start.Add(4 * time.Minute)
	if w.opens(phone[0], nasID, phoneID, now) {
		t.Error("the phone's oldest window still opens beside two newer ones")
	}
	for _, key := range phone[1:] {
		if !w.opens(key, nasID, phoneID, now) {
			t.Error("one of the phone's two newest windows closed")
		}
	}
	for i, key := range browsers {
		if !w.opens(key, nasID, "", now) {
			t.Fatalf("browser window %d gave way to a phone's", i)
		}
	}
}

func TestAPhoneSendsAWindowsChangeWithItsBody(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	p.signInAsPhone(t, path)
	code, answer, content := p.asPhone(t, thePhone, path, phoneAsk{
		Method: http.MethodPost,
		Target: "/api/links",
		Header: http.Header{"Content-Type": {"application/json"}},
		Body:   []byte(`{"links":"https://example.com/a.zip"}`),
	})
	if code != http.StatusOK || answer.Status != http.StatusOK || !strings.Contains(string(content), "a.zip") {
		t.Errorf("a link added in the phone's window = %d %d %s", code, answer.Status, content)
	}
}

func TestAPhonesWindowAnswersThePreflightItself(t *testing.T) {
	t.Parallel()
	p := phonePair(t)
	path := p.mustOpenAsPhone(t)
	before := len(p.group.asked())
	code, answer, _ := p.asPhone(t, thePhone, path, phoneAsk{Method: http.MethodOptions, Target: "/api/links", Header: http.Header{
		"Origin":                         {"null"},
		"Access-Control-Request-Method":  {"POST"},
		"Access-Control-Request-Headers": {"content-type, cookie"},
	}})
	if code != http.StatusOK || answer.Status != http.StatusNoContent || answer.Header.Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Errorf("the preflight in a phone's window = %d %d %v", code, answer.Status, answer.Header)
	}
	if len(p.group.asked()) != before {
		t.Error("the member was asked for a preflight")
	}
}

func TestOnlyAnApprovedInstanceOpensInAWindow(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	p.group.state = group.StatePending
	if code, body, _ := p.open(t, http.DefaultClient); code != http.StatusForbidden || codeOf(body) != "instanceNotApproved" {
		t.Errorf("opening an instance not approved here = %d %s", code, body)
	}
	if len(p.group.asked()) != 0 {
		t.Error("an instance not approved here was asked for its interface")
	}
}

func TestAMemberWithAPasswordRefusesAnOpenerWithoutOne(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	setPassword(t, p.b, memberPassword)
	if code, body, _ := p.open(t, http.DefaultClient); code != http.StatusForbidden || codeOf(body) != "instanceNeedsSignin" {
		t.Errorf("an opener anybody reaches opened a member with a password: %d %s", code, body)
	}
}

func TestAMemberWithAPasswordOpensForAnOpenerWithOne(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	setPassword(t, p.b, memberPassword)
	setPassword(t, p.a, openerPassword)
	c, _ := signedIn(t, p.srv.URL, openerPassword)
	path := p.mustOpen(t, c)
	resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+"api/signin/v1/options", nil)
	var offer struct {
		Open bool `json:"open"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &offer) != nil || !offer.Open {
		t.Errorf("the sign-in the window sees = %d %s, want none asked for", resp.StatusCode, body)
	}
	if resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("the member's task list behind its password = %d %s", resp.StatusCode, body)
	}
}

func TestAWindowFindsTheSignInTheFortressAndTheGroupClosed(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	path := p.mustOpen(t, http.DefaultClient)
	for _, c := range []struct{ method, rest string }{
		{http.MethodPost, "api/signin/v1/login"},
		{http.MethodGet, "api/signin/v1/me/tokens"},
		{http.MethodGet, "signin/oidc/start"},
		{http.MethodPost, "api/fortress/phrase/show"},
		{http.MethodPost, "api/fortress/open/" + nasID},
		{http.MethodGet, "fortress/open/abc/"},
		{http.MethodPost, "api/connect/reveal"},
		{http.MethodPost, "api/connect/members/" + nasID + "/window"},
		{http.MethodDelete, "api/connect/members/" + nasID},
		{http.MethodPut, "api/relay/config"},
		{http.MethodPost, "api/group/peer/window"},
		{http.MethodPost, "api/group/call"},
		{http.MethodGet, "api/instances/" + nasID + "/tasks"},
		{http.MethodGet, "api/masterpassword"},
		{http.MethodGet, "remote/" + nasID + "/" + rand.Text() + "/"},
		{http.MethodPost, "api/system/restart"},
		{http.MethodPost, "api/system/update-install"},
		{http.MethodPost, "api/system/backup"},
		{http.MethodGet, "api/mcp"},
	} {
		resp, body := p.in(t, http.DefaultClient, c.method, path+c.rest, nil)
		if resp.StatusCode != http.StatusForbidden || codeOf(body) != "closedToWindow" {
			t.Errorf("%s %s in a window = %d %s, want a closed door", c.method, c.rest, resp.StatusCode, body)
		}
	}
	for _, rest := range []string{"api/connect", "api/fortress", "api/instances", "api/settings"} {
		if resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+rest, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s in a window = %d %s, want it shown", rest, resp.StatusCode, body)
		}
	}
}

func TestAWindowKeepsTheBrowsersCredentialsHere(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	path := p.mustOpen(t, http.DefaultClient)
	p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", http.Header{
		"Accept":          {"application/json"},
		"Cookie":          {kitSession + "=secret"},
		"Authorization":   {"Bearer secret"},
		"Origin":          {"null"},
		"Sec-Fetch-Site":  {"cross-site"},
		"X-Forwarded-For": {"10.0.0.1"},
	})
	asks := p.group.asked()
	got := asks[len(asks)-1].Header
	for _, name := range []string{"Cookie", "Authorization", "Origin", "Sec-Fetch-Site", "X-Forwarded-For"} {
		if v := got.Get(name); v != "" {
			t.Errorf("%s reached the member as %q", name, v)
		}
	}
	if got.Get("Accept") != "application/json" {
		t.Errorf("the request's headers at the member = %v, want its Accept", got)
	}
}

func TestAWindowsRequestComesFromFarAwayWithTheWindowsPrefix(t *testing.T) {
	t.Parallel()
	req, ok := remoteRequest(context.Background(), remoteAsk{
		Method: http.MethodGet,
		Target: "/api/tasks?x=1",
		Prefix: "/remote/abc/KEY/",
		Header: http.Header{"Accept": {"application/json"}, "Cookie": {"a=b"}, "X-Forwarded-For": {"10.0.0.1"}},
	}, nil)
	if !ok {
		t.Fatal("a plain request of a window was refused")
	}
	if req.Header.Get("Cookie") != "" || req.Header.Get("X-Forwarded-For") != "" {
		t.Errorf("the request carries %v", req.Header)
	}
	if req.Header.Get("X-Forwarded-Prefix") != "/remote/abc/KEY/" || req.RemoteAddr != remoteFarAway || req.URL.RawQuery != "x=1" {
		t.Errorf("the request comes from %q under %q with query %q", req.RemoteAddr, req.Header.Get("X-Forwarded-Prefix"), req.URL.RawQuery)
	}
	if !windowed(req) || fromGroup(req) {
		t.Error("the request is not marked as a window's, or is marked as the group's")
	}
}

func TestAWindowAsksForAPathHereAndNothingElse(t *testing.T) {
	t.Parallel()
	for target, want := range map[string]bool{
		"/":                       true,
		"/api/tasks?name=a%2Fb":   true,
		"/assets/app.js":          true,
		"/downloads/":             true,
		"":                        false,
		"api/tasks":               false,
		"//elsewhere/api/tasks":   false,
		"http://elsewhere/":       false,
		"/api\\tasks":             false,
		"/api/tasks\r\nX-A: b":    false,
		"/api/../api/settings":    false,
		"/api/tasks%2F..%2Fsigns": false,
	} {
		if _, ok := remoteTarget(target); ok != want {
			t.Errorf("target %q taken = %v, want %v", target, ok, want)
		}
	}
}

func TestAWindowSendsTheBrowserNowhereElse(t *testing.T) {
	t.Parallel()
	for loc, want := range map[string]string{
		"./":                     "./",
		"/remote/abc/K/settings": "/remote/abc/K/settings",
		"/settings":              "/remote/abc/K/settings",
		"https://elsewhere/":     "",
		"//elsewhere/":           "",
	} {
		rec := httptest.NewRecorder()
		writeRemoteHead(rec, remoteAnswer{Status: http.StatusFound, Header: http.Header{"Location": {loc}, "Set-Cookie": {"a=b"}}}, "/remote/abc/K/")
		if got := rec.Header().Get("Location"); got != want {
			t.Errorf("Location %q reached the browser as %q, want %q", loc, got, want)
		}
		if rec.Header().Get("Set-Cookie") != "" {
			t.Error("a cookie of the other instance reached the browser")
		}
	}
}

func TestTheWindowsRouteAnswersAnInstanceAlone(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	h := Handler(a)
	framed, err := remoteFrame(remoteAsk{Method: http.MethodGet, Target: "/api/tasks", Prefix: "/remote/abc/K/"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	phone := groupCall(http.MethodPost, remotePeerPath, string(framed))
	phone.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, phone)
	if rec.Code != http.StatusForbidden || codeOf(rec.Body.Bytes()) != "notFromInstance" {
		t.Errorf("a phone's window call = %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, remotePeerPath, bytes.NewReader(framed))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || codeOf(rec.Body.Bytes()) != "notFromInstance" {
		t.Errorf("a browser's window call = %d %s", rec.Code, rec.Body)
	}
}

func TestAWindowCarriesNoLiveStream(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	path := p.mustOpen(t, http.DefaultClient)
	before := len(p.group.asked())
	resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+"api/ws", http.Header{"Connection": {"Upgrade"}, "Upgrade": {"websocket"}})
	if resp.StatusCode != http.StatusNotImplemented || codeOf(body) != "windowNoStream" {
		t.Errorf("the live stream in a window = %d %s", resp.StatusCode, body)
	}
	if len(p.group.asked()) != before {
		t.Error("the member was asked for a stream no call carries")
	}
}

func TestAWindowsAnswerStaysWithinWhatOneCallCarries(t *testing.T) {
	t.Parallel()
	rec := &remoteRecorder{header: http.Header{"Content-Type": {"application/octet-stream"}}, gzip: true}
	chunk := make([]byte, 1<<20)
	for range maxRemoteAnswer/len(chunk) + 1 {
		_, _ = rand.Read(chunk)
		if _, err := rec.Write(chunk); err != nil {
			break
		}
	}
	rec.done()
	if !rec.over {
		t.Error("an answer larger than a call carries was kept")
	}
}

func TestAWindowsTextTravelsPacked(t *testing.T) {
	t.Parallel()
	rec := &remoteRecorder{header: http.Header{"Content-Type": {"text/javascript"}}, gzip: true}
	_, _ = rec.Write(bytes.Repeat([]byte("const a = 1;\n"), 10_000))
	packed := rec.done()
	if rec.header.Get("Content-Encoding") != "gzip" || len(packed) > 10_000 {
		t.Errorf("text left %d bytes as %q", len(packed), rec.header.Get("Content-Encoding"))
	}
}

func TestAnInstanceFromBeforeTheWindowIsNamedAsSuch(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	writeMemberRefusal(rec, http.StatusNotFound, []byte(`no such endpoint: POST /api/group/peer/window`))
	if rec.Code != http.StatusNotImplemented || codeOf(rec.Body.Bytes()) != "instanceTooOld" {
		t.Errorf("an older instance's answer = %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	writeMemberRefusal(rec, http.StatusBadRequest, []byte(`{"code":"badRemoteAsk"}`))
	if rec.Code != http.StatusBadRequest || codeOf(rec.Body.Bytes()) != "badRemoteAsk" {
		t.Errorf("a refusal of the window's route = %d %s, want it passed on", rec.Code, rec.Body)
	}
}

func TestAWindowsFrameKeepsItsHeadAndBody(t *testing.T) {
	t.Parallel()
	framed, err := remoteFrame(remoteAnswer{Status: http.StatusTeapot}, []byte("body"))
	if err != nil {
		t.Fatal(err)
	}
	var a remoteAnswer
	body, err := remoteUnframe(framed, &a)
	if err != nil || a.Status != http.StatusTeapot || string(body) != "body" {
		t.Errorf("unframed %d %q %v", a.Status, body, err)
	}
	if _, err := remoteUnframe(framed[:3], &a); err == nil {
		t.Error("a frame without its length read")
	}
	if _, err := remoteUnframe([]byte{0, 0, 1, 0, '{'}, &a); err == nil {
		t.Error("a frame shorter than it says read")
	}
}
