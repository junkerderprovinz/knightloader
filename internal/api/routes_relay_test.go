package api

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/phrase"
	"github.com/junkerderprovinz/parleyport/kit/punch"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// Member ids in the shape instances mint them, the only one a member is
// listed under.
var (
	siblingID = idAs("sibling", member.KindInstance)
	officeID  = strings.Repeat("0", 40)
	desktopID = strings.Repeat("d", 40)
)

// getRelayConfig and putRelayConfig are this file's request builders. The PUT
// body is a raw string so an absent key field and an empty one read plainly.
func getRelayConfig(t *testing.T, base string) (int, relayConfig) {
	t.Helper()
	resp, err := http.Get(base + "/api/relay/config")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out relayConfig
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("GET /api/relay/config answered unparseable JSON: %v", err)
		}
	}
	return resp.StatusCode, out
}

func putRelayConfig(t *testing.T, base, body string) (int, relayConfig) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, base+"/api/relay/config", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out relayConfig
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("PUT /api/relay/config answered unparseable JSON: %v", err)
		}
	} else {
		b, _ := io.ReadAll(resp.Body)
		t.Logf("PUT /api/relay/config answered %d: %s", resp.StatusCode, b)
	}
	return resp.StatusCode, out
}

func TestRelayConfigStartsUnconfigured(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	code, cfg := getRelayConfig(t, srv.URL)
	if code != http.StatusOK {
		t.Fatalf("GET /api/relay/config answered %d", code)
	}
	if cfg.RelayURL != "" {
		t.Errorf("config = %+v, want an empty address before anything is saved", cfg)
	}
}

// phraseGroup puts a into a group under a new phrase and returns its secret.
func phraseGroup(t *testing.T, a *app.App) []byte {
	t.Helper()
	secret, _, err := phrase.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Accounts.Set(federation.SeedAccount, hex.EncodeToString(secret)); err != nil {
		t.Fatal(err)
	}
	if err := a.Federation.SetJoined(time.Now()); err != nil {
		t.Fatal(err)
	}
	return secret
}

func TestARelayKeyTypedInByHandIsRefused(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	resp, err := http.DefaultClient.Do(mustRequest(t, http.MethodPut, srv.URL+"/api/relay/config", `{"relayUrl":"https://relay.example.com","key":"typed-in-by-hand"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || refusalCode(body) != "relayKeyGone" {
		t.Fatalf("a relay key typed in = %d %s, want 400 relayKeyGone", resp.StatusCode, body)
	}
	if stored, _ := a.Accounts.Get(federation.RelayKeyAccount); stored != "" {
		t.Errorf("the refused key was stored as %q", stored)
	}
	if code, _ := putRelayConfig(t, srv.URL, `{"relayUrl":"https://relay.example.com","key":""}`); code != http.StatusOK {
		t.Errorf("an empty key from an older page = %d, want the address saved", code)
	}
}

func mustRequest(t *testing.T, method, url, body string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req
}

// An instance that was paired by a relay key typed in by hand loses that
// group with the update and says why, until it pairs with the phrase. One
// that holds a phrase as well keeps its group and only forgets the key.
func TestAnUpdateDropsTheRelayKeyTypedInByHand(t *testing.T) {
	t.Parallel()
	for _, withPhrase := range []bool{false, true} {
		a, err := app.New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { a.Close() })
		relayOff(t, a)
		if err := a.Accounts.Set(federation.RelayKeyAccount, "a-hand-entered-relay-key-0123456789"); err != nil {
			t.Fatal(err)
		}
		if err := a.Accounts.Set(federation.MemberAccount, hex.EncodeToString(keyOf("manual").Seed())); err != nil {
			t.Fatal(err)
		}
		if withPhrase {
			phraseGroup(t, a)
		} else if err := a.Federation.SetJoined(time.Now()); err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(Handler(a))
		t.Cleanup(srv.Close)

		if stored, _ := a.Accounts.Get(federation.RelayKeyAccount); stored != "" {
			t.Errorf("phrase %v: the relay key typed in by hand outlived the update", withPhrase)
		}
		info := connectInfoOf(t, "", srv.URL)
		if info.RelayKeyDropped == withPhrase || info.Active != withPhrase {
			t.Errorf("phrase %v: the card says dropped %v, active %v", withPhrase, info.RelayKeyDropped, info.Active)
		}
		if withPhrase {
			continue
		}
		if member, _ := a.Accounts.Get(federation.MemberAccount); member != "" {
			t.Error("the member key of the group the relay key made outlived the update")
		}
		activate(t, "", srv.URL)
		if info := connectInfoOf(t, "", srv.URL); info.RelayKeyDropped {
			t.Error("the card still says the relay key is gone after pairing with the phrase")
		}
	}
}

// TestRelayConfigAddressReachesSettings checks that the address lands in
// settings.json.
func TestRelayConfigAddressReachesSettings(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	if code, _ := putRelayConfig(t, srv.URL, `{"relayUrl":"  ws://192.168.20.11:8760/  "}`); code != http.StatusOK {
		t.Fatalf("PUT answered %d", code)
	}
	if got := a.Settings.Get().RelayURL; got != "ws://192.168.20.11:8760" {
		t.Errorf("Settings.RelayURL = %q, want the sanitised address saved through the settings store", got)
	}
}

// TestRelayConnectsAndProxiesBothDirections checks end to end, against a real
// relay and a second client standing in for a sibling, that choosing an own
// relay leaves the group connected there and that calls cross in both
// directions once both sides approved each other.
func TestRelayConnectsAndProxiesBothDirections(t *testing.T) {
	t.Parallel()
	relaySrv := httptest.NewServer(relay.New())
	defer relaySrv.Close()

	srv, a := testServer(t)
	defer srv.Close()
	secret := phraseGroup(t, a)
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"`+relaySrv.URL+`","mode":"own"}`); code != http.StatusOK {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
	}
	sibling := fixedSibling(t, relaySrv.URL, secret, "sibling")

	// Both sides connect and announce asynchronously.
	waitForMember(t, a, siblingID)

	selfID := groupID(a)
	if _, _, err := a.Federation.Proxy(context.Background(), siblingID, http.MethodGet, "/api/tasks", nil); err == nil {
		t.Fatal("the sibling's answer was taken before the sibling was approved here")
	}
	if _, status, err := sibling.Proxy(context.Background(), selfID, http.MethodGet, "/api/tasks", nil); err != nil || status != http.StatusForbidden {
		t.Fatalf("the sibling before it was approved = %d %v, want 403", status, err)
	}
	if err := a.Federation.Group().Approve(siblingID); err != nil {
		t.Fatal(err)
	}

	// Listed once it is approved.
	var list []struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
		RelayID     string `json:"relayId"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if resp, err := http.Get(srv.URL + "/api/instances"); err == nil {
			_ = json.NewDecoder(resp.Body).Decode(&list)
			resp.Body.Close()
		}
		if len(list) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	// A member's Name is its id; the announced name is DisplayName.
	if len(list) != 1 || list[0].Name != siblingID || list[0].DisplayName != "Sibling" || list[0].RelayID != siblingID {
		t.Fatalf("GET /api/instances = %+v, want the sibling visible through the relay", list)
	}

	// Outbound, addressed by the sibling's id.
	body, status, err := a.Federation.Proxy(context.Background(), siblingID, http.MethodGet, "/api/tasks", nil)
	if err != nil {
		t.Fatalf("proxy to sibling: %v", err)
	}
	if status != http.StatusOK || string(body) != `{"from":"sibling"}` {
		t.Errorf("proxy to sibling = %d %s, want the sibling's own fixed answer", status, body)
	}

	// Inbound: the sibling reaches the app's real API.
	inBody, inStatus, err := sibling.Proxy(context.Background(), selfID, http.MethodGet, "/api/tasks", nil)
	if err != nil {
		t.Fatalf("sibling proxy into the app: %v", err)
	}
	if inStatus != http.StatusOK {
		t.Fatalf("sibling proxy into the app = %d %s, want 200", inStatus, inBody)
	}
	var tasks []any
	if err := json.Unmarshal(inBody, &tasks); err != nil {
		t.Fatalf("the app's own /api/tasks answered unparseable JSON through the relay: %v (%s)", err, inBody)
	}
}

// TestChangingInstanceNameReconnectsTheRelayClient checks that a renamed
// instance reconnects, since the relay only learns the name from the hello
// frame.
func TestChangingInstanceNameReconnectsTheRelayClient(t *testing.T) {
	t.Parallel()
	relaySrv := httptest.NewServer(relay.New())
	defer relaySrv.Close()

	srv, a := testServer(t)
	defer srv.Close()
	secret := phraseGroup(t, a)
	if code, _ := putRelayConfig(t, srv.URL, `{"relayUrl":"`+relaySrv.URL+`","mode":"own"}`); code != http.StatusOK {
		t.Fatalf("PUT /api/relay/config failed: %d", code)
	}

	observer, err := relay.NewClient(relay.ClientOptions{
		URL:      relaySrv.URL,
		Key:      federation.Domain.GroupKey(secret),
		FrameKey: federation.Domain.FrameKey(secret),
		Self:     relay.Announce{InstanceID: "observer-1", Name: "Observer", Deployment: "container"},
	})
	if err != nil {
		t.Fatalf("build observer client: %v", err)
	}
	observer.Start()
	defer observer.Close()

	waitForSiblingName := func(want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		var last string
		for time.Now().Before(deadline) {
			for _, sib := range observer.Siblings() {
				last = sib.Name
				if sib.Name == want {
					return
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("observer never saw sibling name %q, last seen %q", want, last)
	}
	waitForAnySibling := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if len(observer.Siblings()) > 0 {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("observer never saw the app connect at all")
	}

	// Without an InstanceName the app announces under its hostname.
	waitForAnySibling()
	if got := observer.Siblings()[0].Name; got == "Renamed Instance" {
		t.Fatal("the app announced the not-yet-set name before it was ever saved")
	}

	req, err := http.NewRequest(http.MethodPatch, srv.URL+"/api/settings", bytes.NewReader([]byte(`{"instanceName":"Renamed Instance"}`)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /api/settings answered %d", resp.StatusCode)
	}

	waitForSiblingName("Renamed Instance")
}

// TestARelayCallNeedsNoToken runs relay calls against the real Handler: a
// member of the group carries no credential, with or without a password.
func TestARelayCallNeedsNoToken(t *testing.T) {
	t.Parallel()
	_, a := testServer(t)
	serve := asMember(t, a)

	if status, body := serve(relay.ProxyCall{
		Method: http.MethodGet, Path: "/api/tasks",
	}); status != http.StatusOK {
		t.Fatalf("unprotected instance answered %d (%s), want 200", status, body)
	}

	setPassword(t, a, "a-good-password")

	// A sibling without a token gets through, because reaching this handler
	// already took the group key.
	if status, body := serve(relay.ProxyCall{
		Method: http.MethodGet, Path: "/api/tasks",
	}); status != http.StatusOK {
		t.Errorf("a group sibling with no token = %d (%s), want 200; the relay socket is the credential", status, body)
	}
}

// The relay builds a frame without payload as a request with no body, which
// the one writable read a member has must take without a panic.
func TestABodylessRelayCallDoesNotPanic(t *testing.T) {
	t.Parallel()
	_, a := testServer(t)
	serve := asMember(t, a)
	setPassword(t, a, "a-good-password")
	if status, body := serve(relay.ProxyCall{Method: http.MethodPost, Path: "/api/appearance"}); status == http.StatusForbidden || status == http.StatusInternalServerError {
		t.Errorf("POST /api/appearance = %d (%s), want the palette settable without a panic", status, body)
	}
}

// TestTheAppCanAnswerCaptchasOverTheRelay drives the captcha calls a phone
// joined with the phrase makes through the relay, against a JD holding one
// hCaptcha, and checks that no other route under /api/captcha is forwarded.
func TestTheAppCanAnswerCaptchasOverTheRelay(t *testing.T) {
	jd, solvedWith := fakeJDWithHCaptcha(t)
	t.Setenv("KL_JD", jd.URL)
	a := testApp(t)
	serve := asMember(t, a)
	// With a password set, a call the relay did not vouch for is a 401.
	setPassword(t, a, "a-good-password")
	call := func(method, path, body string) (int, []byte) {
		return serve(relay.ProxyCall{Method: method, Path: path, Body: []byte(body)})
	}
	type listed struct {
		ID string `json:"id"`
	}

	status, body := call(http.MethodPost, "/api/captcha/refresh", `{}`)
	var refreshed []listed
	if status != http.StatusOK || json.Unmarshal(body, &refreshed) != nil || len(refreshed) != 1 {
		t.Fatalf("POST /api/captcha/refresh = %d (%s), want the one challenge JD holds", status, body)
	}
	id := refreshed[0].ID

	status, body = call(http.MethodGet, "/api/captcha", "")
	var pending []listed
	if status != http.StatusOK || json.Unmarshal(body, &pending) != nil || len(pending) != 1 || pending[0].ID != id {
		t.Fatalf("GET /api/captcha = %d (%s), want challenge %s", status, body, id)
	}

	// A widget challenge's page comes over the relay too, with the hoster's
	// address to load it under, and so does the phone's word that it will not
	// load and taking that back.
	status, body = call(http.MethodGet, "/api/captcha/"+id+"/widget/phone?lang=de", "")
	var page phoneWidgetPage
	if status != http.StatusOK || json.Unmarshal(body, &page) != nil || page.BaseURL != "https://hoster.example/file" ||
		!strings.Contains(page.HTML, "https://js.hcaptcha.com/1/api.js") {
		t.Errorf("GET /api/captcha/%s/widget/phone = %d (%s), want hCaptcha's page and the hoster's address", id, status, body)
	}
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		if status, body := call(method, "/api/captcha/"+id+"/unanswerable/phone", `{}`); status != http.StatusNoContent {
			t.Errorf("%s /api/captcha/%s/unanswerable/phone = %d (%s), want 204", method, id, status, body)
		}
	}

	status, body = call(http.MethodPost, "/api/captcha/"+id+"/answer", `{"text":"a-token"}`)
	var answered struct {
		StillValid bool `json:"stillValid"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &answered) != nil || !answered.StillValid {
		t.Errorf("POST /api/captcha/%s/answer = %d (%s), want 200 and stillValid", id, status, body)
	}
	if len(solvedWith()) == 0 {
		t.Error("the answer never reached JD")
	}

	if status, body := call(http.MethodPost, "/api/captcha/"+id+"/skip", `{"scope":"skip-once"}`); status != http.StatusNoContent {
		t.Errorf("POST /api/captcha/%s/skip = %d (%s), want 204", id, status, body)
	}

	// An escaped slash keeps the id one segment, so the call reaches the skip
	// route whole and it is JD's id check that turns it down.
	if status, body := call(http.MethodPost, "/api/captcha/7%2F8/skip", `{"scope":"skip-once"}`); status != http.StatusBadRequest ||
		!bytes.Contains(body, []byte(`"7/8"`)) {
		t.Errorf("POST /api/captcha/7%%2F8/skip = %d (%s), want the skip route's 400 about id 7/8", status, body)
	}

	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/api/captcha"},
		{http.MethodGet, "/api/captcha/refresh"},
		{http.MethodGet, "/api/captcha/c1/widget"},
		{http.MethodPost, "/api/captcha/c1/widget/phone"},
		{http.MethodGet, "/api/captcha/c1/widget/phone/again"},
		{http.MethodPost, "/api/captcha/c1/unanswerable"},
		{http.MethodGet, "/api/captcha/c1/unanswerable/phone"},
		{http.MethodPost, "/api/captcha/c1/answer/again"},
		{http.MethodPost, "/api/captcha//answer"},
		{http.MethodPost, "/api/captcha/solvers"},
		{http.MethodPost, "/api/captchas/c1/answer"},
	} {
		if status, _ := call(c.method, c.path, `{}`); status != http.StatusForbidden && status != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 403 or 404; only the calls the app makes are forwarded", c.method, c.path, status)
		}
	}
}

// fixedSibling is a second relay client standing in for another instance, so a
// test can prove a relay carried something rather than only that a socket
// opened.
func fixedSibling(t *testing.T, url string, secret []byte, label string) *relay.Client {
	t.Helper()
	c, err := relay.NewClient(relay.ClientOptions{
		URL:      url,
		Key:      federation.Domain.GroupKey(secret),
		FrameKey: federation.Domain.FrameKey(secret),
		Self:     relay.Announce{InstanceID: idAs(label, member.KindInstance), Name: "Sibling", Deployment: "desktop"},
		Signing:  federation.Signing,
		Identity: identityAs(label, member.KindInstance),
		Serve: func(ctx context.Context, call relay.ProxyCall) (int, []byte) {
			return http.StatusOK, []byte(`{"from":"sibling"}`)
		},
	})
	if err != nil {
		t.Fatalf("build sibling client: %v", err)
	}
	c.Start()
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// TestServingARelayFromInsideAnInstance runs the whole loop: the switch opens
// the socket, the instance dials its own relay, a second instance joins with
// the same phrase, they see each other, and a call crosses.
func TestServingARelayFromInsideAnInstance(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	secret := phraseGroup(t, a)
	code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"`+srv.URL+`","mode":"own","serve":true}`)
	if code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v, want serve=true", code, put)
	}

	fixedSibling(t, srv.URL, secret, "sibling")
	approve(t, a, "sibling", member.KindInstance)

	var list []struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
		RelayID     string `json:"relayId"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if resp, err := http.Get(srv.URL + "/api/instances"); err == nil {
			_ = json.NewDecoder(resp.Body).Decode(&list)
			resp.Body.Close()
		}
		if len(list) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(list) != 1 || list[0].RelayID != siblingID {
		t.Fatalf("GET /api/instances = %+v, want the sibling visible through the relay this instance is serving", list)
	}

	body, status, err := a.Federation.Proxy(context.Background(), siblingID, http.MethodGet, "/api/tasks", nil)
	if err != nil {
		t.Fatalf("proxy to the sibling through our own relay: %v", err)
	}
	if status != http.StatusOK || string(body) != `{"from":"sibling"}` {
		t.Errorf("proxy = %d %s, want the sibling's own fixed answer", status, body)
	}

	// This instance's pairing and fortress, and the sibling.
	_, cfg := getRelayConfig(t, srv.URL)
	if !cfg.Serve || cfg.ServeClients != 3 {
		t.Errorf("config = %+v, want serve=true and 3 connected clients", cfg)
	}
}

// TestAServedRelayAdmitsOnlyTheInstancesGroup checks Admit: unlike the
// standalone relay, which groups any key, a relay served from an instance must
// not become a meeting place for whoever finds its address.
func TestAServedRelayAdmitsOnlyTheInstancesGroup(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	phraseGroup(t, a)
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"","mode":"off","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
	}

	other, _, err := phrase.New()
	if err != nil {
		t.Fatal(err)
	}
	stranger := fixedSibling(t, srv.URL, other, "stranger")

	// Long enough for a connection or a retry to succeed. The relay's count is
	// what shows admission: the client counts itself connected as soon as its
	// hello is out, before the relay has read the key and closed the socket.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, cfg := getRelayConfig(t, srv.URL); cfg.ServeClients != 0 {
			t.Fatalf("serveClients = %d, want the stranger never registered", cfg.ServeClients)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(stranger.Siblings()) != 0 {
		t.Error("the stranger was shown siblings through a relay that refused its key")
	}
}

// TestAServedRelayAdmitsTheInstancesPhraseGroup covers the setup the Pairing
// page offers: a phrase group and the serve switch, with no relay key typed
// in. Every member dials with the key derived from the phrase.
func TestAServedRelayAdmitsTheInstancesPhraseGroup(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	secret, _, err := phrase.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Accounts.Set(federation.SeedAccount, hex.EncodeToString(secret)); err != nil {
		t.Fatal(err)
	}
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"`+srv.URL+`","mode":"own","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v, want serve=true", code, put)
	}

	member, err := relay.NewClient(relay.ClientOptions{
		URL:      srv.URL,
		Key:      federation.Domain.GroupKey(secret),
		FrameKey: federation.Domain.FrameKey(secret),
		Self:     relay.Announce{InstanceID: siblingID, Name: "Member", Deployment: "desktop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	member.Start()
	defer member.Close()

	deadline := time.Now().Add(5 * time.Second)
	for {
		_, cfg := getRelayConfig(t, srv.URL)
		// This instance dials as its pairing and as its fortress.
		if cfg.ServeClients == 3 && len(a.Federation.GroupMembers()) == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("config = %+v, members %+v; want this instance and the other member both on the relay it serves", cfg, a.Federation.GroupMembers())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestWithTheSwitchOffTheRelaySocketIsNotThere checks that an instance not
// serving a relay answers 404, like a version without the feature.
func TestWithTheSwitchOffTheRelaySocketIsNotThere(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/relay/connect")
	if err != nil {
		t.Fatalf("GET /relay/connect: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /relay/connect answered %d with the switch off, want 404", resp.StatusCode)
	}

	// With the switch on, the same GET reaches the WebSocket handshake, so
	// the 404 came from the switch.
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
	}
	on, err := http.Get(srv.URL + "/relay/connect")
	if err != nil {
		t.Fatalf("GET /relay/connect with the switch on: %v", err)
	}
	defer on.Body.Close()
	if on.StatusCode == http.StatusNotFound {
		t.Error("GET /relay/connect still answers 404 with the switch on")
	}
}

func TestTheRelayBridgeFollowsTheServeSwitch(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	off, err := http.Get(srv.URL + "/relay/bridge")
	if err != nil {
		t.Fatalf("GET /relay/bridge: %v", err)
	}
	_ = off.Body.Close()
	if off.StatusCode != http.StatusNotFound {
		t.Errorf("GET /relay/bridge answered %d with the switch off, want 404", off.StatusCode)
	}
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
	}
	on, err := http.Get(srv.URL + "/relay/bridge")
	if err != nil {
		t.Fatalf("GET /relay/bridge with the switch on: %v", err)
	}
	_ = on.Body.Close()
	if on.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("GET /relay/bridge answered %d with the switch on, want the bridge to ask for a WebSocket", on.StatusCode)
	}
}

func TestTheRelayYggdrasilLinkFollowsTheServeSwitch(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	off, err := http.Get(srv.URL + "/relay/ygg")
	if err != nil {
		t.Fatalf("GET /relay/ygg: %v", err)
	}
	_ = off.Body.Close()
	if off.StatusCode != http.StatusNotFound {
		t.Errorf("GET /relay/ygg answered %d with the switch off, want 404", off.StatusCode)
	}
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
	}
	// A plain GET is how a member asks whether the relay runs Yggdrasil
	// nodes before it opens the link.
	on, err := http.Get(srv.URL + "/relay/ygg")
	if err != nil {
		t.Fatalf("GET /relay/ygg with the switch on: %v", err)
	}
	_ = on.Body.Close()
	if on.StatusCode != http.StatusNoContent || on.Header.Get("Parleyport-Yggdrasil") == "" {
		t.Errorf("GET /relay/ygg answered %d %v with the switch on, want the relay to say it runs Yggdrasil nodes", on.StatusCode, on.Header)
	}
}

func TestSTUNAnswersOnlyWhileTheRelayIsServed(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go func() { _ = ServeSTUN(a, conn) }()
	server := conn.LocalAddr().(*net.UDPAddr).AddrPort()

	member, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer member.Close()
	if got, err := punch.Reflect(member, server, 300*time.Millisecond); err == nil {
		t.Errorf("STUN answered %v with the switch off, want no answer", got)
	}

	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
	}
	got, err := punch.Reflect(member, server, 2*time.Second)
	if err != nil {
		t.Fatalf("STUN with the switch on: %v", err)
	}
	if want := member.LocalAddr().(*net.UDPAddr).AddrPort(); got != want {
		t.Errorf("STUN answered %v, want the member's own address %v", got, want)
	}
}

// TestTheServeSwitchIsLeftAloneWhenTheRequestOmitsIt checks that saving only
// the address does not change the serve switch.
func TestTheServeSwitchIsLeftAloneWhenTheRequestOmitsIt(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("turning it on = %d %+v", code, put)
	}
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"https://relay.example.com"}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("saving an address turned the switch off: %d %+v", code, put)
	}
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"https://relay.example.com","serve":false}`); code != http.StatusOK || put.Serve {
		t.Fatalf("turning it off = %d %+v", code, put)
	}
	if _, cfg := getRelayConfig(t, srv.URL); cfg.Serve || cfg.ServeClients != 0 {
		t.Errorf("config = %+v, want serve=false and no clients reported", cfg)
	}
}

// The phone reads the unpackings over the relay for its rows; starting or
// stopping one is not forwarded.
func TestRelayForwardsOnlyTheReadOfTheUnpackings(t *testing.T) {
	t.Parallel()
	if !groupReaches(t, http.MethodGet, "/api/extract") {
		t.Error("GET /api/extract is not forwarded, but the app's rows show it")
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if groupReaches(t, method, "/api/extract") {
			t.Errorf("%s /api/extract is forwarded, want only GET", method)
		}
	}
	for _, path := range []string{"/api/extract/start", "/api/extract/j1/abort"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if groupReaches(t, method, path) {
				t.Errorf("%s %s is forwarded; a group sibling must not start or stop an unpacking", method, path)
			}
		}
	}
}

func TestRelayProxyTurnsAwayARemovedPhone(t *testing.T) {
	t.Parallel()
	_, a := testServer(t)
	approve(t, a, "phone-gone", member.KindMobile)
	if err := groupOf(t, a).Remove(idAs("phone-gone", member.KindMobile)); err != nil {
		t.Fatal(err)
	}

	if status, body := deviceAs(t, a, idAs("phone-gone", member.KindMobile), member.KindMobile, keyOf("phone-gone"))(http.MethodGet, "/api/tasks"); status != http.StatusGone {
		t.Fatalf("the removed phone = %d (%s), want 410", status, body)
	}
	if status, body := signedMember(t, a, "phone-kept", member.KindMobile)(http.MethodGet, "/api/tasks"); status != http.StatusOK {
		t.Fatalf("another phone = %d (%s), want 200", status, body)
	}
}

// A member asking for a finished file through the group would have the whole
// file buffered here before a byte goes back, and no member reads an answer
// that large anyway.
func TestARelayedAnswerStopsAtWhatAMemberCanRead(t *testing.T) {
	t.Parallel()
	_, a := testServer(t)
	base := t.TempDir()
	if _, err := a.ApplySettings(settings.Settings{MaxConcurrent: 2, MaxPerHost: 1, DownloadDir: base}); err != nil {
		t.Fatal(err)
	}
	id := putFile(t, a, base, "film.mkv", []byte("frames"))
	if err := os.Truncate(filepath.Join(base, "film.mkv"), 2*maxAnswer); err != nil {
		t.Fatal(err)
	}
	status, body := asMember(t, a)(relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks/" + id + "/file"})
	if status == http.StatusOK || len(body) > maxAnswer {
		t.Fatalf("a relayed %d MiB file answered %d with %d MiB, want a refusal within %d MiB",
			2*maxAnswer>>20, status, len(body)>>20, maxAnswer>>20)
	}
}

// A phone reading a long list over the relay gets up to 8 MiB back, twice
// what kit/group lets through a relay unless told otherwise.
func TestARelayedAnswerCarriesUpToEightMiB(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	base := t.TempDir()
	if _, err := a.ApplySettings(settings.Settings{MaxConcurrent: 2, MaxPerHost: 1, DownloadDir: base}); err != nil {
		t.Fatal(err)
	}
	id := putFile(t, a, base, "film.mkv", []byte("frames"))
	const size = 6 << 20
	if err := os.Truncate(filepath.Join(base, "film.mkv"), size); err != nil {
		t.Fatal(err)
	}
	secret := phraseGroup(t, a)
	if code, put := putRelayConfig(t, srv.URL, `{"relayUrl":"`+srv.URL+`","mode":"own","serve":true}`); code != http.StatusOK || !put.Serve {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, put)
	}
	approve(t, a, "phone-reader", member.KindMobile)
	// The instance dials the relay after the config is saved, and a call
	// before it is there is answered by the relay alone.
	for deadline := time.Now().Add(10 * time.Second); !a.Federation.RelayConnected(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the instance never connected to its relay")
		}
	}
	phone := idAs("phone-reader", member.KindMobile)
	call := relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks/" + id + "/file", From: phone, Kind: member.KindMobile}
	status, body := relayCall(t, srv.URL, secret, phone, groupID(a), keyOf("phone-reader"), call)
	if status != http.StatusOK || len(body) != size {
		t.Fatalf("a %d MiB file over the relay answered %d with %d bytes (%s), want all of it", size>>20, status, len(body), refusalCode(body))
	}
}
