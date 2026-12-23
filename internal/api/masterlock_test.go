package api

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

func lockedDesktop(t *testing.T) (http.Handler, *masterkey.Guard) {
	t.Helper()
	a := desktopWithPassword(t)
	return a.SelfServeHandler(), a.MasterLock
}

// desktopWithPassword is a desktop app with a password set, still
// unlocked, its handler built.
func desktopWithPassword(t *testing.T) *app.App {
	t.Helper()
	a, _ := boxedApp(t)
	a.MasterLock = masterkey.NewGuard(a.DataDir, a.Box.AppPassword())
	if err := a.Box.ChangeAppPassword("", "long enough"); err != nil {
		t.Fatal(err)
	}
	asDesktop(t)
	Handler(a)
	return a
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestALockedDesktopRefusesTheAPIAndServesTheUnlock(t *testing.T) {
	h, g := lockedDesktop(t)
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/api/tasks", nil)); w.Code != http.StatusOK {
		t.Fatalf("unlocked: GET /api/tasks = %d", w.Code)
	}
	g.Lock()
	w := serve(h, httptest.NewRequest(http.MethodGet, "/api/tasks", nil))
	if w.Code != http.StatusLocked || !strings.Contains(w.Body.String(), `"desktopLocked"`) {
		t.Fatalf("locked: GET /api/tasks = %d %s", w.Code, w.Body)
	}
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/", nil)); w.Code != http.StatusOK {
		t.Fatalf("locked: the interface itself = %d; the unlock screen needs it", w.Code)
	}
	var st masterStatus
	w = serve(h, httptest.NewRequest(http.MethodGet, masterPath, nil))
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || !st.Locked || !st.Set {
		t.Fatalf("status = %s", w.Body)
	}
	for _, change := range []*http.Request{
		httptest.NewRequest(http.MethodPost, masterPath+"/lock", nil),
		httptest.NewRequest(http.MethodPut, masterPath+"/lockafter", strings.NewReader(`{"minutes":0}`)),
		httptest.NewRequest(http.MethodPut, "/api/key/password", strings.NewReader(`{"current":"long enough","password":"another one"}`)),
	} {
		if w := serve(h, change); w.Code != http.StatusLocked {
			t.Fatalf("locked: %s %s = %d", change.Method, change.URL.Path, w.Code)
		}
	}
	w = serve(h, httptest.NewRequest(http.MethodPost, masterPath+"/unlock", strings.NewReader(`{"password":"wrong guess"}`)))
	if w.Code != http.StatusForbidden || !g.Locked() {
		t.Fatalf("a wrong password: %d, locked %v", w.Code, g.Locked())
	}
	w = serve(h, httptest.NewRequest(http.MethodPost, masterPath+"/unlock", strings.NewReader(`{"password":"long enough"}`)))
	if w.Code != http.StatusNoContent || g.Locked() {
		t.Fatalf("the right password: %d, locked %v", w.Code, g.Locked())
	}
}

func TestAPhoneSeesTheDesktopLockedAndCannotUnlockIt(t *testing.T) {
	h, g := lockedDesktop(t)
	g.Lock()
	w := serve(h, groupCall(http.MethodGet, "/api/tasks", ""))
	if w.Code != http.StatusLocked || !strings.Contains(w.Body.String(), `"desktopLocked"`) {
		t.Fatalf("a phone's call while locked = %d %s", w.Code, w.Body)
	}
	if w := serve(h, groupCall(http.MethodGet, "/", "")); w.Code != http.StatusLocked {
		t.Fatalf("a phone got the interface while locked: %d", w.Code)
	}
	w = serve(h, groupCall(http.MethodPost, masterPath+"/unlock", `{"password":"long enough"}`))
	if w.Code != http.StatusForbidden || !g.Locked() {
		t.Fatalf("a phone reached the unlock: %d, locked %v", w.Code, g.Locked())
	}
	g.Unlock("long enough")
	if w := serve(h, groupCall(http.MethodPost, masterPath+"/lockafter", `{"minutes":0}`)); w.Code != http.StatusForbidden {
		t.Fatalf("a phone changed the idle time: %d", w.Code)
	}
}

func TestALockedDesktopTakesAnApprovalAnotherInstancePassesOn(t *testing.T) {
	a := desktopWithPassword(t)
	approve(t, a, "server", member.KindInstance)
	a.MasterLock.Lock()

	phone := keyOf("phone-approved-elsewhere").Public().(ed25519.PublicKey)
	phoneID := member.ID(member.KindMobile, phone)
	body, err := json.Marshal(map[string]any{"op": "approve", "id": phoneID, "kind": member.KindMobile, "key": []byte(phone)})
	if err != nil {
		t.Fatal(err)
	}
	status, out := deviceCall(t, a, idAs("server", member.KindInstance), member.KindInstance, keyOf("server"),
		relay.ProxyCall{Method: http.MethodPost, Path: "/kit/group/v1/decision", Body: body})
	if status != http.StatusNoContent {
		t.Fatalf("the approval passed on directly = %d %s", status, out)
	}
	if !a.Federation.StillMember(phoneID) {
		t.Fatal("the phone approved on the other instance is not approved here")
	}

	status, out = deviceCall(t, a, phoneID, member.KindMobile, keyOf("phone-approved-elsewhere"),
		relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks"})
	if status != http.StatusLocked || !strings.Contains(string(out), `"desktopLocked"`) {
		t.Fatalf("the approved phone's call while locked = %d %s", status, out)
	}
	status, _ = deviceCall(t, a, idAs("stranger", member.KindInstance), member.KindInstance, keyOf("stranger"),
		relay.ProxyCall{Method: http.MethodGet, Path: "/kit/group/v1/roster"})
	if status == http.StatusOK {
		t.Fatal("an instance nobody approved here read the roster of a locked desktop")
	}
}

func TestAWaitingStartServesOnlyTheUnlock(t *testing.T) {
	key := newAppKey(t)
	dir := t.TempDir()
	if err := masterkey.Wrap(dir, "long enough", key, masterkey.DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sealed.Use(nil, false) })
	box, err := lockbox.Open(dir, lockbox.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var secret string
	h := LockedHandler(box.Unlock, func(s string) { secret = s })
	if w := serve(h, httptest.NewRequest(http.MethodGet, masterPath, nil)); w.Code != http.StatusLocked || !strings.Contains(w.Body.String(), `"startLocked"`) {
		t.Fatalf("the window's lock before the start = %d %s", w.Code, w.Body)
	}
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/api/signin/v1/options", nil)); !strings.Contains(w.Body.String(), `"waitsFor":"key"`) {
		t.Fatalf("sign-in options = %d %s", w.Code, w.Body)
	}
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/api/settings", nil)); w.Code != http.StatusLocked {
		t.Fatalf("GET /api/settings before the unlock = %d", w.Code)
	}
	if w := serve(h, httptest.NewRequest(http.MethodGet, "/", nil)); w.Code != http.StatusOK {
		t.Fatalf("the interface before the unlock = %d", w.Code)
	}
	if w := serve(h, httptest.NewRequest(http.MethodPost, "/api/start-secret", strings.NewReader(`{"for":"key","secret":"wrong one"}`))); w.Code != http.StatusForbidden || secret != "" {
		t.Fatalf("a wrong password = %d", w.Code)
	}
	if w := serve(h, httptest.NewRequest(http.MethodPost, "/api/start-secret", strings.NewReader(`{"for":"key","secret":"long enough"}`))); w.Code != http.StatusOK {
		t.Fatalf("the right password = %d %s", w.Code, w.Body)
	}
	if secret != "long enough" || box.Key().ID() != key.ID() {
		t.Fatal("the right password did not open the key for the start")
	}
}

func TestTheServerHasNoMasterPassword(t *testing.T) {
	srv, _ := testServer(t)
	defer srv.Close()
	r, err := http.Get(srv.URL + masterPath)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode == http.StatusOK && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		t.Fatal("the server answers the master password's routes")
	}
	r, err = http.Get(srv.URL + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/tasks on the server = %d", r.StatusCode)
	}
}
