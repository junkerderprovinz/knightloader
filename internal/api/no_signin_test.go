package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

const settingsPath = "/api/signin/v1/settings"

// signInOff sets pw on a and turns the sign-in off, as the owner who set it.
func signInOff(t *testing.T, a *app.App, pw string) (session string) {
	t.Helper()
	session = setPassword(t, a, pw)
	if w := kitCall(t, a, http.MethodPatch, "settings", session, map[string]bool{"signIn": false}); w.Code != http.StatusOK {
		t.Fatalf("turning the sign-in off = %d %s", w.Code, w.Body)
	}
	return session
}

func TestWithTheSignInOffVisitorsComeInAndThePasswordStillEncrypts(t *testing.T) {
	srv, a, box := boxedServer(t)
	relayOff(t, a)
	signInOff(t, a, openerPassword)
	c := http.DefaultClient
	for _, path := range []string{"/api/tasks", "/api/settings", "/api/key", "/api/remote-access"} {
		if code, _, body := sendJSON(t, c, http.MethodGet, srv.URL+path, nil); code != http.StatusOK {
			t.Errorf("GET %s without a sign-in = %d %.100s", path, code, body)
		}
	}
	if !box.State().Recoverable {
		t.Error("the folder lies open")
	}
	if remoteAccessInfo(a, visit(t, srv.URL)).PasswordSet {
		t.Error("the addresses count as protected although everybody comes in")
	}
	if err := fortressAccess(a)(visit(t, srv.URL)); err == nil {
		t.Error("the fortress status opens without a credential")
	}
}

// samePage sends requests as the web interface does.
type samePage struct{}

func (samePage) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	return http.DefaultTransport.RoundTrip(r)
}

func TestWithTheSignInOffWhatLastsStillAsksForThePassword(t *testing.T) {
	srv, a, _ := boxedServer(t)
	relayOff(t, a)
	signInOff(t, a, openerPassword)
	c := &http.Client{Transport: samePage{}}
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/key/codes", map[string]string{}},
		{http.MethodPost, "/api/mcp/clients", map[string]any{"name": "x", "kind": "other", "scopes": []string{"read"}}},
		{http.MethodPost, "/api/connect/activate", nil},
		{http.MethodPost, "/api/fortress/phrase", map[string]string{}},
		{http.MethodPut, "/api/signin/v1/me/password", map[string]string{"next": "another password"}},
		{http.MethodPost, "/api/signin/v1/me/tokens", map[string]any{"name": "x", "scopes": []string{"admin"}}},
		{http.MethodPatch, settingsPath, map[string]any{"askPassword": false}},
		{http.MethodPatch, settingsPath, map[string]any{"signIn": true, "askPassword": false}},
	} {
		code, _, body := sendJSON(t, c, r.method, srv.URL+r.path, r.body)
		if code != http.StatusForbidden && code != http.StatusUnauthorized || strings.Contains(string(body), "crossSite") {
			t.Errorf("%s %s without the password = %d %.200s", r.method, r.path, code, body)
		}
	}
	if code, _, body := sendJSON(t, c, http.MethodPost, srv.URL+"/api/key/codes", map[string]string{"password": openerPassword}); code != http.StatusOK {
		t.Errorf("codes with the password = %d %s", code, body)
	}
}

func TestWithTheSignInOffWhoeverKnowsThePasswordChangesIt(t *testing.T) {
	srv, a, box := boxedServer(t)
	relayOff(t, a)
	signInOff(t, a, openerPassword)
	c := &http.Client{Transport: samePage{}}
	path := srv.URL + "/api/signin/v1/me/password"
	if code, _, body := sendJSON(t, c, http.MethodPut, path, map[string]string{"current": "a guess", "next": memberPassword}); code != http.StatusUnauthorized || !strings.Contains(string(body), "wrongPassword") {
		t.Errorf("with a wrong password = %d %s", code, body)
	}
	if code, _, body := sendJSON(t, c, http.MethodPut, path, map[string]string{"current": openerPassword, "next": memberPassword}); code != http.StatusOK {
		t.Fatalf("with the password = %d %s", code, body)
	}
	if !a.SignIn.NoSignIn() {
		t.Error("the change turns the sign-in on")
	}
	if s := box.State(); s.Readable || !s.Recoverable {
		t.Errorf("after the change the key is kept as %+v", s)
	}
	if code, _, body := sendJSON(t, c, http.MethodPost, srv.URL+"/api/key/codes", map[string]string{"password": memberPassword}); code != http.StatusOK {
		t.Errorf("codes with the new password = %d %s", code, body)
	}
}

func TestAnybodyTurnsTheSignInOnAgain(t *testing.T) {
	srv, a, _ := boxedServer(t)
	relayOff(t, a)
	signInOff(t, a, openerPassword)
	c := &http.Client{Transport: samePage{}}
	if code, _, body := sendJSON(t, c, http.MethodPatch, srv.URL+settingsPath, map[string]any{"signIn": true}); code != http.StatusOK {
		t.Fatalf("turning the sign-in on = %d %s", code, body)
	}
	if code, _, _ := sendJSON(t, c, http.MethodGet, srv.URL+"/api/tasks", nil); code != http.StatusUnauthorized {
		t.Errorf("the list with the sign-in on = %d", code)
	}
}

func TestTheSignInGoesOffOnlyWhileThereIsAPassword(t *testing.T) {
	srv, a, _ := boxedServer(t)
	off := map[string]bool{"signIn": false}
	if code, refusal, _ := sendJSON(t, http.DefaultClient, http.MethodPatch, srv.URL+settingsPath, off); code != http.StatusConflict || refusal != "setPasswordFirst" {
		t.Errorf("without a password = %d %s", code, refusal)
	}
	session := signInOff(t, a, openerPassword)
	if w := kitCall(t, a, http.MethodDelete, "me/password", session, map[string]string{"current": openerPassword}); w.Code/100 != 2 {
		t.Fatalf("removing the password = %d %s", w.Code, w.Body)
	}
	if w := kitCall(t, a, http.MethodGet, "settings", "", nil); !strings.Contains(w.Body.String(), `"signIn":true`) {
		t.Errorf("the switch outlives the password it was turned off under: %s", w.Body)
	}
}

func TestATokenCountsWithTheSignInOff(t *testing.T) {
	srv, a, _ := boxedServer(t)
	signInOff(t, a, openerPassword)
	_, secret, err := scopedToken(a, "reader", []apitoken.Scope{apitoken.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	for token, want := range map[string]int{secret: http.StatusForbidden, "kl_unknown": http.StatusUnauthorized} {
		req := visit(t, srv.URL+"/api/key")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("an admin route with a token = %d, want %d", resp.StatusCode, want)
		}
	}
}

func TestAMemberWithTheSignInOffCountsAsOpenForWindows(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	signInOff(t, p.b, memberPassword)
	path := p.mustOpen(t, http.DefaultClient)
	if resp, body := p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("the member's list = %d %s", resp.StatusCode, body)
	}
	if code, body, _ := p.phoneOpens(t, groupCall(http.MethodPost, "/api/connect/members/"+nasID+"/window", "")); code != http.StatusForbidden || codeOf(body) != "phoneNeedsPassword" {
		t.Errorf("a phone's window = %d %s", code, body)
	}
}

func TestAnOpenerWithTheSignInOffOpensNoMemberThatAsksForOne(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	setPassword(t, p.b, memberPassword)
	signInOff(t, p.a, openerPassword)
	if code, body, _ := p.open(t, http.DefaultClient); code != http.StatusForbidden || codeOf(body) != "instanceNeedsSignin" {
		t.Errorf("an opener everybody reaches opened a member with a sign-in: %d %s", code, body)
	}
}

func TestAWindowOfAVisitorEndsWhenTheSignInComesBack(t *testing.T) {
	t.Parallel()
	p := pairForWindows(t)
	session := signInOff(t, p.a, openerPassword)
	path := p.mustOpen(t, http.DefaultClient)
	if w := kitCall(t, p.a, http.MethodPatch, "settings", session, map[string]bool{"signIn": true}); w.Code != http.StatusOK {
		t.Fatalf("turning the sign-in on = %d %s", w.Code, w.Body)
	}
	if resp, _ := p.in(t, http.DefaultClient, http.MethodGet, path+"api/tasks", nil); resp.StatusCode == http.StatusOK {
		t.Error("the window outlives the rule it was opened under")
	}
}

func TestATabOfAVisitorClosesWhenTheSignInComesBack(t *testing.T) {
	t.Parallel()
	p := openingTwoWith(t, false, true)
	session := signInOff(t, p.a, openerPassword)
	tab := p.tab(t)
	if resp, err := p.browser.Get(tab); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("the tab = %v, %v", resp, err)
	}
	if w := kitCall(t, p.a, http.MethodPatch, "settings", session, map[string]bool{"signIn": true}); w.Code != http.StatusOK {
		t.Fatalf("turning the sign-in on = %d %s", w.Code, w.Body)
	}
	if resp, err := p.browser.Get(tab); err != nil || resp.StatusCode == http.StatusOK {
		t.Errorf("the tab stays open: %v, %v", resp, err)
	}
}

func TestAChangeUnderWayStopsWhenTheSignInComesBack(t *testing.T) {
	_, a, _ := boxedServer(t)
	session := signInOff(t, a, openerPassword)
	r := guardedRequest(t, a)
	if v, ok := signin.From(r.Context()); !ok || v.Via != signin.ViaNoSignIn || !stillAdmitted(a, r) {
		t.Fatalf("the visitor came in by %q", v.Via)
	}
	if w := kitCall(t, a, http.MethodPatch, "settings", session, map[string]bool{"signIn": true}); w.Code != http.StatusOK {
		t.Fatalf("turning the sign-in on = %d %s", w.Code, w.Body)
	}
	if stillAdmitted(a, r) {
		t.Error("the visitor is still let in")
	}
}

func visit(t *testing.T, url string) *http.Request {
	t.Helper()
	r, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// guardedRequest is a request as the kit's guard passes it on.
func guardedRequest(t *testing.T, a *app.App) *http.Request {
	t.Helper()
	var seen *http.Request
	a.SignIn.Guard(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r })).
		ServeHTTP(nil, visit(t, "http://nas.example/api/tasks"))
	return seen
}
