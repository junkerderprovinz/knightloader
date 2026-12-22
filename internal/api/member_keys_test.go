package api

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/phrase"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// onOwnRelay points an instance at relayURL, the way the Pairing page's own
// relay setting does.
func onOwnRelay(t *testing.T, token, base, relayURL string) {
	t.Helper()
	if code, body := call(t, token, http.MethodPut, base+"/api/relay/config", map[string]any{"relayUrl": relayURL, "mode": "own"}); code != http.StatusOK {
		t.Fatalf("PUT /api/relay/config answered %d: %s", code, body)
	}
}

// relayCall is one call a member of the group sends over the relay by hand:
// a hello in id's name, then call to target, signed by key when it is not
// nil. It returns what target answered. The relay turns a hello away while the
// previous connection in the same name is still registered, which a call made
// right after another one in that name can meet, so that one is tried again.
// So is a call the relay finds no target for: an instance counts as connected
// once it has written its hello, before the relay has registered it.
func relayCall(t *testing.T, relayURL string, secret []byte, id, target string, key ed25519.PrivateKey, call relay.ProxyCall) (int, []byte) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		code, body, err := relayCallOnce(t, relayURL, secret, id, target, key, call)
		if err == nil {
			return code, body
		}
		retry := websocket.CloseStatus(err) == websocket.StatusPolicyViolation || errors.Is(err, errTargetNotOnRelay)
		if !retry || time.Now().After(deadline) {
			t.Fatalf("no answer from %s: %v", target, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

var errTargetNotOnRelay = errors.New("the relay has no connection for the target")

func relayCallOnce(t *testing.T, relayURL string, secret []byte, id, target string, key ed25519.PrivateKey, call relay.ProxyCall) (int, []byte, error) {
	t.Helper()
	// An answer of several MiB, sealed and checked under the race detector on
	// a busy runner, takes longer than a short call.
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(relayURL, "http")+"/relay/connect", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(16 << 20)
	frameKey := federation.Domain.FrameKey(secret)
	sealedID, err := relay.SealIdentity(frameKey, id, relay.Identity{Name: "by hand", Deployment: "mobile", Client: true})
	if err != nil {
		t.Fatal(err)
	}
	write := func(typ string, data any) {
		frame, err := relay.Encode(typ, data)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Write(ctx, websocket.MessageText, frame); err != nil {
			t.Fatal(err)
		}
	}
	write(relay.TypeHello, relay.Hello{Key: federation.Domain.GroupKey(secret), Announce: relay.Announce{InstanceID: id, Sealed: sealedID}})
	requestID := hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	sealed, err := relay.SealCall(frameKey, nil, requestID, target, signedFor(key, requestID, target, call))
	if err != nil {
		t.Fatal(err)
	}
	write(relay.TypeProxyRequest, relay.ProxyRequest{RequestID: requestID, Target: target, Sealed: sealed})
	for {
		_, frame, err := conn.Read(ctx)
		if err != nil {
			return 0, nil, err
		}
		env, err := relay.Decode(frame)
		if err != nil || env.Type != relay.TypeProxyResponse {
			continue
		}
		var resp relay.ProxyResponse
		if err := env.Into(&resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == "no instance "+target+" is connected with this relay key" {
			return 0, nil, errTargetNotOnRelay
		}
		if resp.Error != "" {
			t.Fatalf("the relay answered for %s: %s", target, resp.Error)
		}
		res, err := relay.OpenResult(frameKey, nil, requestID, resp.Sealed)
		if err != nil {
			t.Fatal(err)
		}
		return res.Status, res.Body, nil
	}
}

func refusalCode(body []byte) string {
	var r struct{ Code string }
	_ = json.Unmarshal(body, &r)
	return r.Code
}

func waitForMember(t *testing.T, a *app.App, id string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, m := range a.Federation.GroupMembers() {
			if m.ID == id && m.Online() {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s never showed up as a member", id)
}

func enterWords(t *testing.T, token, base, words string) {
	t.Helper()
	if code, body := call(t, token, http.MethodPost, base+"/api/connect/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, body)
	}
}

// stepOut takes the instance at base out of its fortress, where only its
// owner's approval lets another instance in.
func stepOut(t *testing.T, token, base string) {
	t.Helper()
	if code, body := call(t, token, http.MethodPost, base+"/api/fortress/step-out", nil); code != http.StatusOK {
		t.Fatalf("stepping out answered %d: %s", code, body)
	}
}

// waitForAnswer waits until the instance at base gets the tasks of member id.
func waitForAnswer(t *testing.T, token, base, id string) {
	t.Helper()
	waitFor(t, id+" to answer", func() bool {
		code, _ := call(t, token, http.MethodGet, base+"/api/instances/"+id+"/tasks", nil)
		return code == http.StatusOK
	})
}

func TestTheWordsLetAnInstanceInWithNobodyApprovingItButNotAPhone(t *testing.T) {
	t.Parallel()
	relaySrv := httptest.NewServer(relay.New())
	defer relaySrv.Close()
	first, firstApp, firstToken := pairingServer(t)
	second, secondApp, secondToken := pairingServer(t)
	words := activate(t, firstToken, first.URL)
	enterWords(t, secondToken, second.URL, words)
	onOwnRelay(t, firstToken, first.URL, relaySrv.URL)
	onOwnRelay(t, secondToken, second.URL, relaySrv.URL)

	waitForAnswer(t, firstToken, first.URL, groupID(secondApp))
	waitForAnswer(t, secondToken, second.URL, groupID(firstApp))

	secret, err := phrase.Decode(words)
	if err != nil {
		t.Fatal(err)
	}
	phone := ed25519.NewKeyFromSeed([]byte(strings.Repeat("p", ed25519.SeedSize)))
	phoneID := member.ID(member.KindMobile, phone.Public().(ed25519.PublicKey))
	if code, body := relayCall(t, relaySrv.URL, secret, phoneID, groupID(firstApp), phone, relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks", From: phoneID, Kind: member.KindMobile}); code != http.StatusForbidden || refusalCode(body) != "memberPending" {
		t.Errorf("a new phone = %d %s, want 403 memberPending", code, body)
	}
}

func TestAfterARemovalTheWordsLetNoNewInstanceIn(t *testing.T) {
	t.Parallel()
	relaySrv := httptest.NewServer(relay.New())
	defer relaySrv.Close()
	first, firstApp, firstToken := pairingServer(t)
	second, secondApp, secondToken := pairingServer(t)
	third, thirdApp, thirdToken := pairingServer(t)
	words := activate(t, firstToken, first.URL)
	enterWords(t, secondToken, second.URL, words)
	onOwnRelay(t, firstToken, first.URL, relaySrv.URL)
	onOwnRelay(t, secondToken, second.URL, relaySrv.URL)
	waitForAnswer(t, firstToken, first.URL, groupID(secondApp))
	waitForAnswer(t, secondToken, second.URL, groupID(firstApp))
	if code, body := call(t, firstToken, http.MethodDelete, first.URL+"/api/connect/members/"+groupID(secondApp), nil); code != http.StatusNoContent {
		t.Fatalf("taking the second instance out = %d %s", code, body)
	}

	enterWords(t, thirdToken, third.URL, words)
	onOwnRelay(t, thirdToken, third.URL, relaySrv.URL)
	thirdID := groupID(thirdApp)
	waits := func() bool {
		return slices.ContainsFunc(connectInfoOf(t, firstToken, first.URL).Pending, func(p pendingDevice) bool { return p.ID == thirdID })
	}
	waitFor(t, "the third instance to be listed as waiting", waits)
	// An instance the words let in is approved within a second or two.
	time.Sleep(4 * time.Second)
	if !waits() {
		t.Error("the third instance got in on the words after a removal")
	}
}

// TestTwoInstancesSignTheirCallsAndNobodyElseSpeaksForThem pairs two instances
// outside their fortress over a relay on real sockets, so that each waits for
// the other owner's approval.
func TestTwoInstancesSignTheirCallsAndNobodyElseSpeaksForThem(t *testing.T) {
	t.Parallel()
	relaySrv := httptest.NewServer(relay.New())
	defer relaySrv.Close()
	first, firstApp, firstToken := pairingServer(t)
	second, secondApp, secondToken := pairingServer(t)
	words := activate(t, firstToken, first.URL)
	enterWords(t, secondToken, second.URL, words)
	stepOut(t, firstToken, first.URL)
	stepOut(t, secondToken, second.URL)
	onOwnRelay(t, firstToken, first.URL, relaySrv.URL)
	onOwnRelay(t, secondToken, second.URL, relaySrv.URL)
	firstID, secondID := groupID(firstApp), groupID(secondApp)
	waitForMember(t, firstApp, secondID)
	waitForMember(t, secondApp, firstID)
	secret, err := phrase.Decode(words)
	if err != nil {
		t.Fatal(err)
	}

	// Both Pairing cards are open: each instance greets the other, so each
	// lists the other as waiting.
	waitingOn := func(token, base, id string) bool {
		for _, p := range connectInfoOf(t, token, base).Pending {
			if p.ID == id && p.Kind == string(member.KindInstance) && p.Fingerprint != "" {
				return true
			}
		}
		return false
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		firstLists, secondLists := waitingOn(firstToken, first.URL, secondID), waitingOn(secondToken, second.URL, firstID)
		if firstLists && secondLists {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the instances do not list each other as waiting: first %+v, second %+v",
				connectInfoOf(t, firstToken, first.URL).Pending, connectInfoOf(t, secondToken, second.URL).Pending)
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Each owner compares the key listed as waiting with the one the other
	// instance shows as its own.
	for _, p := range connectInfoOf(t, secondToken, second.URL).Pending {
		if own := connectInfoOf(t, firstToken, first.URL).Fingerprint; p.ID == firstID && (own == "" || p.Fingerprint != own) {
			t.Errorf("the second lists the first with key %q, and the first shows its own as %q", p.Fingerprint, own)
		}
	}
	// An instance acts on another's answers only once it approved it.
	if code, body := call(t, secondToken, http.MethodGet, second.URL+"/api/instances/"+firstID+"/tasks", nil); code == http.StatusOK || code == http.StatusForbidden {
		t.Fatalf("the second instance asking the first it has not approved = %d %s, want no answer taken", code, body)
	}
	if code, body := call(t, secondToken, http.MethodPost, second.URL+"/api/connect/devices/"+firstID+"/approve", nil); code != http.StatusNoContent {
		t.Fatalf("approving the first instance on the second = %d %s", code, body)
	}
	if code, body := call(t, secondToken, http.MethodGet, second.URL+"/api/instances/"+firstID+"/tasks", nil); code != http.StatusForbidden || refusalCode(body) != "memberPending" {
		t.Fatalf("the second instance asking the first before the first approved it = %d %s, want 403 memberPending", code, body)
	}
	if !connectInfoOf(t, secondToken, second.URL).Awaiting {
		t.Error("the second instance does not say it waits for approval")
	}

	// Somebody holding the words announces an instance of their own while the
	// two meet. It waits like any other.
	impostor := ed25519.NewKeyFromSeed([]byte(strings.Repeat("i", ed25519.SeedSize)))
	impostorID := member.ID(member.KindInstance, impostor.Public().(ed25519.PublicKey))
	if code, body := relayCall(t, relaySrv.URL, secret, impostorID, secondID, impostor, relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks", From: impostorID, Kind: member.KindInstance}); code != http.StatusForbidden || refusalCode(body) != "memberPending" {
		t.Errorf("an instance announced by somebody holding the words = %d %s, want 403 memberPending", code, body)
	}

	if code, body := call(t, firstToken, http.MethodPost, first.URL+"/api/connect/devices/"+secondID+"/approve", nil); code != http.StatusNoContent {
		t.Fatalf("approving the second instance = %d %s", code, body)
	}
	if code, body := call(t, firstToken, http.MethodGet, first.URL+"/api/instances/"+secondID+"/tasks", nil); code != http.StatusOK {
		t.Fatalf("the first instance asking the second = %d %s", code, body)
	}
	pinned := false
	for _, m := range secondApp.Federation.Group().Roster().Members {
		pinned = pinned || (m.ID == firstID && m.Kind == member.KindInstance && string(m.Key) == string(memberKey(firstApp).Public()))
	}
	if !pinned {
		t.Fatalf("the second instance pinned %+v, want the first's own member key as an instance", secondApp.Federation.Group().Roster().Members)
	}

	tasks := relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks", From: firstID, Kind: member.KindInstance}
	forger := ed25519.NewKeyFromSeed([]byte(strings.Repeat("f", ed25519.SeedSize)))
	if code, body := relayCall(t, relaySrv.URL, secret, "phone-forger", secondID, forger, tasks); code != http.StatusForbidden || refusalCode(body) != "memberKind" {
		t.Errorf("another key in the first instance's name = %d %s, want 403 memberKind", code, body)
	}
	if code, body := relayCall(t, relaySrv.URL, secret, "phone-forger", secondID, nil, tasks); code != http.StatusForbidden || refusalCode(body) != "memberUnsigned" {
		t.Errorf("an unsigned call in the first instance's name = %d %s, want 403 memberUnsigned", code, body)
	}
	if code, body := relayCall(t, relaySrv.URL, secret, "phone-older", secondID, nil, relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks"}); code != http.StatusForbidden || refusalCode(body) != "memberUnsigned" {
		t.Errorf("an unsigned call naming nobody = %d %s, want 403 memberUnsigned", code, body)
	}

	if code, body := call(t, secondToken, http.MethodGet, second.URL+"/api/instances/"+firstID+"/tasks", nil); code != http.StatusOK {
		t.Fatalf("the second instance asking the first once approved = %d %s", code, body)
	}

	// A phone is approved on the first instance, and the second honours it.
	phone := ed25519.NewKeyFromSeed([]byte(strings.Repeat("p", ed25519.SeedSize)))
	phoneID := member.ID(member.KindMobile, phone.Public().(ed25519.PublicKey))
	asPhone := relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks", From: phoneID, Kind: member.KindMobile}
	if code, body := relayCall(t, relaySrv.URL, secret, phoneID, firstID, phone, asPhone); code != http.StatusForbidden || refusalCode(body) != "memberPending" {
		t.Fatalf("a new phone = %d %s, want 403 memberPending", code, body)
	}
	if code, body := call(t, firstToken, http.MethodPost, first.URL+"/api/connect/devices/"+phoneID+"/approve", nil); code != http.StatusNoContent {
		t.Fatalf("approving the phone = %d %s", code, body)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		code, body := relayCall(t, relaySrv.URL, secret, phoneID, secondID, phone, asPhone)
		if code == http.StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the phone approved on the first instance = %d %s on the second, want the approval passed on", code, body)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if code, body := relayCall(t, relaySrv.URL, secret, "phone-older", secondID, nil, relay.ProxyCall{Method: http.MethodPost, Path: "/api/connect/devices/phone-forged/approve", Body: []byte(`{"key":"AAAA"}`)}); code != http.StatusForbidden {
		t.Errorf("an unsigned member passing an approval on = %d %s, want it refused", code, body)
	}
	if code, body := relayCall(t, relaySrv.URL, secret, phoneID, secondID, phone, relay.ProxyCall{Method: http.MethodDelete, Path: "/api/connect/apps/phone-older", From: phoneID, Kind: member.KindMobile}); code != http.StatusForbidden || refusalCode(body) != "decisionNotFromInstance" {
		t.Errorf("an approved phone passing a removal on = %d %s, want it refused", code, body)
	}

	// The owner takes the phone out on the first instance, and the second
	// turns it away too.
	if code, body := call(t, firstToken, http.MethodDelete, first.URL+"/api/connect/apps/"+phoneID, nil); code != http.StatusNoContent {
		t.Fatalf("removing the phone = %d %s", code, body)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		code, body := relayCall(t, relaySrv.URL, secret, phoneID, secondID, phone, asPhone)
		if code == http.StatusGone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the phone removed on the first instance = %d %s on the second, want the removal passed on", code, body)
		}
		time.Sleep(50 * time.Millisecond)
	}

	secondKey := ed25519.NewKeyFromSeed(memberKey(secondApp).Seed())
	if code, body := call(t, firstToken, http.MethodDelete, first.URL+"/api/connect/members/"+secondID, nil); code != http.StatusNoContent {
		t.Fatalf("taking the second instance out = %d %s", code, body)
	}
	byOldKey := relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks", From: secondID, Kind: member.KindInstance}
	if code, body := relayCall(t, relaySrv.URL, secret, "phone-replay", firstID, secondKey, byOldKey); code != http.StatusGone {
		t.Errorf("the removed instance's old key = %d %s, want 410", code, body)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		stored, _ := secondApp.Accounts.Get(federation.SeedAccount)
		if st, _ := secondApp.Federation.Joined(false, time.Now()); stored == "" && st.JoinedAt.IsZero() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second instance kept the phrase after the owner of the first took it out")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
