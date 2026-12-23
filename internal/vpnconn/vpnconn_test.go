package vpnconn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/vpn"
	"github.com/junkerderprovinz/knightloader/internal/vpn/nordvpn"
	"github.com/junkerderprovinz/knightloader/internal/vpn/pia"
	"github.com/junkerderprovinz/knightloader/internal/vpn/torguard"
	"github.com/junkerderprovinz/knightloader/internal/vpn/vpntest"
)

// memStore is a credential store that keeps the logins in memory. getErr and
// setErr stand for a sealed login that cannot be read and a disk that takes
// no writes.
type memStore struct {
	mu     sync.Mutex
	creds  map[string]accounts.Credential
	getErr error
	setErr error
}

func (s *memStore) GetCredential(_, account string) (accounts.Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.creds[account], s.getErr
}

func (s *memStore) SetCredential(_, account string, c accounts.Credential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setErr != nil {
		return s.setErr
	}
	if s.creds == nil {
		s.creds = map[string]accounts.Credential{}
	}
	if c.IsZero() {
		delete(s.creds, account)
	} else {
		s.creds[account] = c
	}
	return nil
}

func (s *memStore) AccountIDs(string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for id := range s.creds {
		ids = append(ids, id)
	}
	return ids
}

type harness struct {
	m       *Manager
	store   *memStore
	path    string
	changes atomic.Int32
	manual  atomic.Int32
}

func newHarness(t *testing.T, store *memStore, path string, tune ...func(*Options)) *harness {
	t.Helper()
	h := &harness{store: store, path: path}
	opts := Options{
		Store:          store,
		StatePath:      path,
		ManualPort:     func() int { return int(h.manual.Load()) },
		OnChange:       func() { h.changes.Add(1) },
		Logf:           t.Logf,
		ExitIPURL:      "http://" + vpntest.ServerAddr.String() + "/",
		ConnectTimeout: 5 * time.Second,
		Tunnel:         vpn.Options{Poll: 50 * time.Millisecond, HandshakeTimeout: 500 * time.Millisecond},
	}
	for _, f := range tune {
		f(&opts)
	}
	m, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	h.m = m
	t.Cleanup(m.Close)
	return h
}

func (h *harness) provider(id string) ProviderState {
	for _, p := range h.m.State().Providers {
		if p.ID == id {
			return p
		}
	}
	return ProviderState{}
}

func (h *harness) waitFor(t *testing.T, id, state string) ProviderState {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		p := h.provider(id)
		if p.State == state {
			return p
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s is %s (%s %s), want %s", id, p.State, p.ErrorCode, p.Error, state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestTheCatalogueIsTheTilesList(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "lib", "vpnProviders.ts"))
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(string(src), "VPN_APP_ONLY")
	re := regexp.MustCompile(`id: '([^']+)',\s*name: '([^']*)',\s*fields: \[([^\]]*)\],\s*portForwarding: (true|false)`)
	var tiles []Provider
	for _, m := range re.FindAllStringSubmatch(head, -1) {
		var fields []string
		for _, f := range strings.Split(m[3], ",") {
			if f = strings.Trim(strings.TrimSpace(f), "'"); f != "" {
				fields = append(fields, f)
			}
		}
		tiles = append(tiles, Provider{ID: m[1], Name: m[2], Fields: fields, PortForwarding: m[4] == "true"})
	}
	ours := catalogue()
	if len(tiles) != len(ours) {
		t.Fatalf("the page lists %d providers, the catalogue %d", len(tiles), len(ours))
	}
	for i, p := range ours {
		w := tiles[i]
		if p.ID != w.ID || p.Name != w.Name || !slices.Equal(p.Fields, w.Fields) || p.PortForwarding != w.PortForwarding {
			t.Errorf("provider %d is %s %q %v %v here and %s %q %v %v on the page", i, p.ID, p.Name, p.Fields, p.PortForwarding, w.ID, w.Name, w.Fields, w.PortForwarding)
		}
		if p.PortForwarding && p.open != nil && p.port == noPort {
			t.Errorf("%s forwards a port and nothing follows it", p.ID)
		}
	}
}

func TestProtonCarriesTorrentsAndFollowsItsForwardedPort(t *testing.T) {
	srv := vpntest.Start(t)
	srv.SetLifetime(2 * time.Second)
	h := newHarness(t, &memStore{}, filepath.Join(t.TempDir(), "vpn.json"))
	st, err := h.m.Connect("protonvpn", map[string]string{"config": srv.Config()})
	if err != nil {
		t.Fatal(err)
	}
	if st.Active != "protonvpn" {
		t.Fatalf("active %q after connect", st.Active)
	}
	p := h.waitFor(t, "protonvpn", "connected")
	deadline := time.Now().Add(10 * time.Second)
	for (p.ForwardedPort == 0 || p.ExitIP == "" || p.ForwardedAddress == "") && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		p = h.provider("protonvpn")
	}
	if p.ForwardedPort != 51234 || h.m.ForwardedPort() != 51234 {
		t.Errorf("forwarded port %d (%d), want the gateway's 51234", p.ForwardedPort, h.m.ForwardedPort())
	}
	if p.ExitIP != vpntest.ExitAddr {
		t.Errorf("exit address %q, want %q", p.ExitIP, vpntest.ExitAddr)
	}
	if p.ForwardedAddress != vpntest.MappedAddr.String() {
		t.Errorf("forwarded port reached at %q, want the gateway's %v", p.ForwardedAddress, vpntest.MappedAddr)
	}
	if !p.Configured {
		t.Error("the login is not stored")
	}

	c, err := h.m.DialContext(context.Background(), "tcp4", "10.2.0.1:7")
	if err != nil {
		t.Fatalf("a torrent socket cannot reach through the tunnel: %v", err)
	}
	c.Close()

	srv.SetMappedPort(40000)
	deadline = time.Now().Add(10 * time.Second)
	for h.m.ForwardedPort() != 40000 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if got := h.m.ForwardedPort(); got != 40000 {
		t.Errorf("forwarded port %d after the gateway moved it, want 40000", got)
	}

	before := h.changes.Load()
	st = h.m.Disconnect()
	if st.Active != "" || h.changes.Load() == before {
		t.Errorf("active %q after disconnect, changes heard %d", st.Active, h.changes.Load()-before)
	}
	if _, err := h.m.DialContext(context.Background(), "tcp4", "10.2.0.1:7"); !errors.Is(err, ErrNoVPN) {
		t.Errorf("dial after disconnect = %v, want ErrNoVPN", err)
	}
}

func TestAStoredLoginConnectsWithEmptyFields(t *testing.T) {
	srv := vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	if _, err := h.m.Connect("custom", map[string]string{"config": srv.Config()}); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "custom", "connected")
	h.m.Disconnect()
	if _, err := h.m.Connect("custom", map[string]string{"config": ""}); err != nil {
		t.Fatalf("connect on the stored login: %v", err)
	}
	h.waitFor(t, "custom", "connected")
}

func TestAnOwnConfigShowsTheTorrentPortAsOneToForwardByHand(t *testing.T) {
	srv := vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	h.manual.Store(6881)
	h.m.Connect("custom", map[string]string{"config": srv.Config()})
	p := h.waitFor(t, "custom", "connected")
	if p.ForwardedPort != 6881 || h.m.ForwardedPort() != 0 {
		t.Errorf("forwarded port %d shown, %d for the torrent client; want 6881 and 0", p.ForwardedPort, h.m.ForwardedPort())
	}
	if !p.PortManual {
		t.Error("the torrent port is shown as forwarded, not as one to forward in the account")
	}
	if h.provider("protonvpn").PortManual {
		t.Error("a port forwarded through NAT-PMP is shown as one to forward by hand")
	}
	if p.ForwardedAddress != "" {
		t.Errorf("forwarded port reached at %q, want it left to the exit address", p.ForwardedAddress)
	}
	if srv.Mappings() != 0 {
		t.Error("an own config was asked about NAT-PMP")
	}
}

func TestAnEmptiedLocationGoesBackToAnyServer(t *testing.T) {
	store := &memStore{}
	h := newHarness(t, store, "")
	refuse := func(context.Context, Login) (*session, error) {
		return nil, &failure{CodeLoginRefused, errors.New("refused")}
	}
	h.m.providers = append(h.m.providers, Provider{ID: "placed", Name: "Placed", Fields: []string{"token", "location"}, open: refuse})
	connect := func(fields map[string]string) string {
		t.Helper()
		if _, err := h.m.Connect("placed", fields); err != nil {
			t.Fatal(err)
		}
		login, _ := h.m.login("placed")
		if shown := h.provider("placed").Location; shown != login["location"] {
			t.Errorf("the page shows %q for the stored %q", shown, login["location"])
		}
		return login["location"]
	}
	if got := connect(map[string]string{"token": "x", "location": "de"}); got != "de" {
		t.Fatalf("location %q stored, want de", got)
	}
	if got := connect(map[string]string{"token": ""}); got != "de" {
		t.Errorf("a connect without a location left %q, want de kept", got)
	}
	if got := connect(map[string]string{"location": ""}); got != "" {
		t.Errorf("an emptied location left %q", got)
	}
}

func TestRefusals(t *testing.T) {
	h := newHarness(t, &memStore{}, "")
	h.m.providers = append(h.m.providers, Provider{ID: "soon", Name: "Soon", Fields: []string{"token"}})
	cases := []struct {
		id     string
		fields map[string]string
		status int
		code   string
		field  string
	}{
		{"nowhere", nil, http.StatusNotFound, "vpn-unknown", ""},
		{"soon", map[string]string{"token": "x"}, http.StatusNotImplemented, "vpn-unsupported", ""},
		{"protonvpn", nil, http.StatusBadRequest, "vpn-field-missing", "config"},
		{"hideme", map[string]string{"username": "knight"}, http.StatusBadRequest, "vpn-field-missing", "password"},
		{"protonvpn", map[string]string{"password": "x"}, http.StatusBadRequest, "vpn-field-unknown", "password"},
	}
	for _, c := range cases {
		_, err := h.m.Connect(c.id, c.fields)
		var r *Refusal
		if !errors.As(err, &r) || r.Status != c.status || r.Code != c.code || r.Field != c.field {
			t.Errorf("connect %s %v = %v, want %d %s %s", c.id, c.fields, err, c.status, c.code, c.field)
		}
	}
	if h.m.Active() != "" {
		t.Errorf("a refused connect left %q in use", h.m.Active())
	}
}

func TestFailuresCarryTheirCode(t *testing.T) {
	srv := vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	h.m.Connect("custom", map[string]string{"config": "not a config"})
	if p := h.waitFor(t, "custom", "failed"); p.ErrorCode != CodeConfigInvalid {
		t.Errorf("a broken config failed with %q", p.ErrorCode)
	}

	srv.Close()
	h.m.Connect("custom", map[string]string{"config": srv.Config()})
	if p := h.waitFor(t, "custom", "failed"); p.ErrorCode != CodeTimeout {
		t.Errorf("a server that does not answer failed with %q", p.ErrorCode)
	}
}

// A tunnel without a name server comes up, and then every download through
// it fails to look up its host, so such a configuration is refused up front.
func TestAConfigWithoutANameServerIsRefused(t *testing.T) {
	srv := vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	var conf []string
	for _, line := range strings.Split(srv.Config(), "\n") {
		if !strings.HasPrefix(line, "DNS") {
			conf = append(conf, line)
		}
	}
	h.m.Connect("custom", map[string]string{"config": strings.Join(conf, "\n")})
	if p := h.waitFor(t, "custom", "failed"); p.ErrorCode != CodeConfigNoDNS {
		t.Errorf("a config without DNS failed with %q, want %q", p.ErrorCode, CodeConfigNoDNS)
	}
}

func TestAnEndpointThatDoesNotResolveYetIsTriedAgain(t *testing.T) {
	srv := vpntest.Start(t)
	var resolves atomic.Bool
	h := newHarness(t, &memStore{}, "", func(o *Options) {
		o.RenewAfter = 200 * time.Millisecond
		o.Tunnel.LookupNetIP = func(_ context.Context, _, host string) ([]netip.Addr, error) {
			if !resolves.Load() {
				return nil, &net.DNSError{Err: "server misbehaving", Name: host, IsTemporary: true}
			}
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}
	})
	cfg := strings.Replace(srv.Config(), "Endpoint = 127.0.0.1:", "Endpoint = vpn.example.test:", 1)
	if _, err := h.m.Connect("custom", map[string]string{"config": cfg}); err != nil {
		t.Fatal(err)
	}
	if p := h.waitFor(t, "custom", "failed"); p.ErrorCode != CodeTimeout {
		t.Errorf("a name that did not resolve failed with %q", p.ErrorCode)
	}
	resolves.Store(true)
	h.waitFor(t, "custom", "connected")
}

func TestForgetDisconnectsAndDropsTheLogin(t *testing.T) {
	srv := vpntest.Start(t)
	store := &memStore{}
	h := newHarness(t, store, "")
	h.m.Connect("custom", map[string]string{"config": srv.Config()})
	h.waitFor(t, "custom", "connecting")
	st, err := h.m.Forget("custom")
	if err != nil {
		t.Fatal(err)
	}
	if st.Active != "" || h.provider("custom").Configured || len(store.AccountIDs(Service)) != 0 {
		t.Errorf("after forget: active %q, stored %v", st.Active, store.AccountIDs(Service))
	}
}

func TestResumeTakesUpTheProviderInUse(t *testing.T) {
	srv := vpntest.Start(t)
	store := &memStore{}
	path := filepath.Join(t.TempDir(), "vpn.json")
	first := newHarness(t, store, path)
	first.m.Connect("custom", map[string]string{"config": srv.Config()})
	first.waitFor(t, "custom", "connected")
	first.m.Close()

	var kept struct{ Active string }
	b, _ := os.ReadFile(path)
	json.Unmarshal(b, &kept)
	if kept.Active != "custom" {
		t.Fatalf("kept %q", b)
	}
	second := newHarness(t, store, path)
	second.m.Resume()
	second.waitFor(t, "custom", "connected")
}

func TestResumeNeedsNoWriteForAStoredLogin(t *testing.T) {
	srv := vpntest.Start(t)
	store := &memStore{}
	path := filepath.Join(t.TempDir(), "vpn.json")
	first := newHarness(t, store, path)
	first.m.Connect("custom", map[string]string{"config": srv.Config()})
	first.waitFor(t, "custom", "connected")
	first.m.Close()

	store.mu.Lock()
	store.setErr = errors.New("no space left on device")
	store.mu.Unlock()
	second := newHarness(t, store, path)
	second.m.Resume()
	second.waitFor(t, "custom", "connected")
}

func TestAResumeThatFailsHoldsTheTrafficBack(t *testing.T) {
	srv := vpntest.Start(t)
	store := &memStore{}
	path := filepath.Join(t.TempDir(), "vpn.json")
	first := newHarness(t, store, path)
	first.m.Connect("custom", map[string]string{"config": srv.Config()})
	first.m.Close()

	store.mu.Lock()
	store.getErr = errors.New("cipher: message authentication failed")
	store.mu.Unlock()
	second := newHarness(t, store, path)
	second.m.Resume()
	if !second.m.Through(Torrents) {
		t.Error("torrents go around the VPN after a resume that failed")
	}
	if p := second.provider("custom"); p.State != "failed" || p.ErrorCode != CodeResumeFailed {
		t.Errorf("the provider is %s %q, want it failed with %s", p.State, p.ErrorCode, CodeResumeFailed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := second.m.DialContext(ctx, "tcp", "10.2.0.1:7"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("dial = %v, want it held until the deadline", err)
	}
	second.m.Disconnect()
	if second.m.Through(Torrents) {
		t.Error("torrents still wait for the VPN after a disconnect")
	}
}

// A state file that does not parse, as a write cut short by a full disk or a
// power cut leaves it, does not tell which provider was in use or what went
// through it. The traffic is held for the provider with a stored login rather
// than sent out over the machine's own connection.
func TestAnUnreadableStateFileHoldsTheTrafficBack(t *testing.T) {
	srv := vpntest.Start(t)
	store := &memStore{}
	path := filepath.Join(t.TempDir(), "vpn.json")
	first := newHarness(t, store, path)
	first.m.Connect("custom", map[string]string{"config": srv.Config()})
	first.waitFor(t, "custom", "connected")
	first.m.Close()

	key, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	var locked bytes.Buffer
	w, err := key.SealTo(&locked)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for name, held := range map[string][]byte{"cut short": nil, "sealed with a key that is locked": locked.Bytes()} {
		if err := os.WriteFile(path, held, 0o600); err != nil {
			t.Fatal(err)
		}
		second := newHarness(t, store, path)
		second.m.Resume()
		for _, tr := range []Traffic{Torrents, Hosters, Ytdlp, Debrid, Usenet} {
			if !second.m.Through(tr) {
				t.Errorf("%s: %s go around the VPN", name, tr)
			}
		}
		if a := second.m.Active(); a != "custom" {
			t.Errorf("%s: the provider in use is %q, want the one with a stored login", name, a)
		}
		second.m.Close()
	}
}

func TestRoutesAreKeptAndCountOnlyWhileAProviderIsInUse(t *testing.T) {
	srv := vpntest.Start(t)
	store := &memStore{}
	path := filepath.Join(t.TempDir(), "vpn.json")
	h := newHarness(t, store, path)
	if st := h.m.State(); st.Routes != DefaultRoutes {
		t.Fatalf("routes %+v at first, want torrents only", st.Routes)
	}
	h.m.SetRoutes(Routes{Torrents: true, Usenet: true})
	if h.m.Through(Usenet) {
		t.Error("Usenet goes through the VPN with no provider in use")
	}
	h.m.Connect("custom", map[string]string{"config": srv.Config()})
	if !h.m.Through(Usenet) || h.m.Through(Debrid) {
		t.Error("the switches do not hold while a provider is in use")
	}
	h.m.Close()

	again := newHarness(t, store, path)
	if r := again.m.State().Routes; r != (Routes{Torrents: true, Usenet: true}) {
		t.Errorf("routes %+v after a restart", r)
	}
}

func TestADialWaitsWhileTheTunnelIsDown(t *testing.T) {
	h := newHarness(t, &memStore{}, "")
	if _, err := h.m.DialContext(context.Background(), "tcp", "10.2.0.1:7"); !errors.Is(err, ErrNoVPN) {
		t.Errorf("dial with no provider = %v, want ErrNoVPN", err)
	}
	srv := vpntest.Start(t)
	srv.Close()
	h.m.Connect("custom", map[string]string{"config": srv.Config()})
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	if _, err := h.m.DialContext(ctx, "tcp", "10.2.0.1:7"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("dial with the tunnel down = %v, want it held until the deadline", err)
	}
}

func TestCryptostormIsAskedOnceForTheTorrentPort(t *testing.T) {
	srv := vpntest.Start(t)
	defer func(u string) { fwdURL = u }(fwdURL)
	fwdURL = "http://" + vpntest.ServerAddr.String() + "/fwd"
	h := newHarness(t, &memStore{}, "")
	h.manual.Store(31337)
	h.m.Connect("cryptostorm", map[string]string{"config": srv.Config()})
	h.waitFor(t, "cryptostorm", "connected")
	waitUntil := time.Now().Add(10 * time.Second)
	for h.m.ForwardedPort() == 0 && time.Now().Before(waitUntil) {
		time.Sleep(50 * time.Millisecond)
	}
	if got := h.m.ForwardedPort(); got != 31337 {
		t.Errorf("forwarded port %d, want the torrent port 31337", got)
	}
	if f := srv.Forwards(); !slices.Equal(f, []string{"31337"}) {
		t.Errorf("the server was asked for %v", f)
	}
}

func TestAPortOutsideCryptostormsRangeGetsOneInIt(t *testing.T) {
	for _, manual := range []int{0, 6881, 70000} {
		if p := fwdPortFor(manual); p < fwdLow {
			t.Errorf("port %d for %d", p, manual)
		}
	}
	if p := fwdPortFor(40000); p != 40000 {
		t.Errorf("port %d for 40000", p)
	}
}

func TestASessionsKeepForwardsThePortWhileTheTunnelStands(t *testing.T) {
	srv := vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	var kept atomic.Int32
	open := func(context.Context, Login) (*session, error) {
		cfg, err := vpn.ParseConfig(srv.Config())
		if err != nil {
			return nil, err
		}
		return &session{cfg: cfg, keep: func(ctx context.Context, k keeper) {
			kept.Add(1)
			k.setPort(42424)
			<-ctx.Done()
		}}, nil
	}
	h.m.providers = append(h.m.providers, Provider{ID: "keeper", Name: "Keeper", Fields: []string{"token"}, PortForwarding: true, open: open, port: apiPort})
	h.m.Connect("keeper", map[string]string{"token": "x"})
	p := h.waitFor(t, "keeper", "connected")
	for deadline := time.Now().Add(5 * time.Second); p.ForwardedPort == 0 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		p = h.provider("keeper")
	}
	if p.ForwardedPort != 42424 || h.m.ForwardedPort() != 42424 {
		t.Errorf("forwarded port %d (%d), want the one keep set", p.ForwardedPort, h.m.ForwardedPort())
	}
	h.m.Disconnect()
	if h.m.ForwardedPort() != 0 || kept.Load() != 1 {
		t.Errorf("after disconnect: port %d, keep ran %d times", h.m.ForwardedPort(), kept.Load())
	}
}

func TestASessionThatNeverAnswersIsOpenedAnew(t *testing.T) {
	gone := vpntest.Start(t)
	dead := gone.Config()
	gone.Close()
	live := vpntest.Start(t).Config()
	h := newHarness(t, &memStore{}, "", func(o *Options) {
		o.ConnectTimeout = 300 * time.Millisecond
		o.RenewAfter = 300 * time.Millisecond
	})
	var opened atomic.Int32
	open := func(context.Context, Login) (*session, error) {
		conf := live
		if opened.Add(1) == 1 {
			conf = dead
		}
		cfg, err := vpn.ParseConfig(conf)
		return &session{cfg: cfg, renews: true}, err
	}
	h.m.providers = append(h.m.providers, Provider{ID: "renews", Name: "Renews", Fields: []string{"token"}, open: open})
	h.m.Connect("renews", map[string]string{"token": "x"})
	h.waitFor(t, "renews", "connected")
	if n := opened.Load(); n != 2 {
		t.Errorf("%d sessions opened, want a second one after the first never answered", n)
	}
}

func TestConnectsAtOnceLeaveNoRunBehindADisconnect(t *testing.T) {
	srv := vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	var opened atomic.Int32
	open := func(context.Context, Login) (*session, error) {
		opened.Add(1)
		cfg, err := vpn.ParseConfig(srv.Config())
		return &session{cfg: cfg}, err
	}
	h.m.providers = append(h.m.providers, Provider{ID: "twice", Name: "Twice", Fields: []string{"token"}, open: open})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.m.Connect("twice", map[string]string{"token": "x"})
		}()
	}
	wg.Wait()
	h.m.Disconnect()
	before := opened.Load()
	time.Sleep(time.Second)
	if st := h.m.tun.State().Status; st != vpn.Disconnected || opened.Load() != before {
		t.Errorf("after the disconnect the tunnel is %s and %d sessions were opened", st, opened.Load()-before)
	}
}

func TestAPortRequestThatFailedIsSentAgain(t *testing.T) {
	defer func(d time.Duration) { portRetry = d }(portRetry)
	portRetry = 50 * time.Millisecond
	srv := vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	var asked atomic.Int32
	open := func(context.Context, Login) (*session, error) {
		cfg, err := vpn.ParseConfig(srv.Config())
		if err != nil {
			return nil, err
		}
		return &session{cfg: cfg, askPort: func(context.Context, dialFunc) (uint16, error) {
			if asked.Add(1) == 1 {
				return 0, errors.New("the API did not answer")
			}
			return 42424, nil
		}}, nil
	}
	h.m.providers = append(h.m.providers, Provider{ID: "asker", Name: "Asker", Fields: []string{"token"}, PortForwarding: true, open: open, port: apiPort})
	h.m.Connect("asker", map[string]string{"token": "x"})
	h.waitFor(t, "asker", "connected")
	for deadline := time.Now().Add(5 * time.Second); h.m.ForwardedPort() == 0 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	if got := h.m.ForwardedPort(); got != 42424 || asked.Load() != 2 {
		t.Errorf("forwarded port %d after %d requests, want 42424 after 2", got, asked.Load())
	}
}

func TestAProvidersAPIErrorsCarryTheirCode(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{fmt.Errorf("pia: token: %w", pia.ErrRefused), CodeLoginRefused},
		{nordvpn.ErrRefused, CodeLoginRefused},
		{torguard.ErrRefused, CodeLoginRefused},
		{fmt.Errorf("nordvpn: %q: %w", "atlantis", vpn.ErrUnknownLocation), CodeLocationUnknown},
	}
	for _, c := range cases {
		var f *failure
		if !errors.As(apiFailure(c.err), &f) || f.code != c.code {
			t.Errorf("%v has code %v, want %s", c.err, f, c.code)
		}
	}
	if err := errors.New("network down"); apiFailure(err) != err {
		t.Error("an error of the network got a code")
	}
}

func TestAServerNameThatDoesNotExistIsAnUnknownLocation(t *testing.T) {
	defer func(l func(context.Context, string, string) ([]netip.Addr, error)) { lookupServer = l }(lookupServer)
	var answer *net.DNSError
	lookupServer = func(_ context.Context, _, host string) ([]netip.Addr, error) {
		e := *answer
		e.Name = host
		return nil, &e
	}
	login := Login{"username": "knight", "password": "secret", "location": "atlantis"}
	for name, open := range map[string]opener{"TorGuard": openTorGuard, "hide.me": openHideMe} {
		answer = &net.DNSError{Err: "no such host", IsNotFound: true}
		if _, err := open(context.Background(), login); codeOf(err) != CodeLocationUnknown {
			t.Errorf("%s with a server that does not exist = %v, want %s", name, err, CodeLocationUnknown)
		}
		answer = &net.DNSError{Err: "i/o timeout", IsTimeout: true, IsTemporary: true}
		if _, err := open(context.Background(), login); err == nil || final(codeOf(err)) {
			t.Errorf("%s with a name server that did not answer = %v, want an error worth trying again", name, err)
		}
	}
}

func TestTorGuardLocations(t *testing.T) {
	for loc, want := range map[string]string{
		"":                   "nl.secureconnect.me",
		"ger":                "ger.secureconnect.me",
		"US-NY":              "us-ny.secureconnect.me",
		"swiss.torguard.org": "swiss.torguard.org",
		"146.70.83.218":      "146.70.83.218",
	} {
		if got := torGuardHost(loc); got != want {
			t.Errorf("%q is %q, want %q", loc, got, want)
		}
	}
}

func TestNothingTheRunStartedOutlivesADisconnect(t *testing.T) {
	var gone atomic.Bool
	late := make(chan string, 8)
	h := newHarness(t, &memStore{}, "", func(o *Options) {
		// Nothing answers at this address, so the exit lookup is still waiting
		// when the tunnel goes.
		o.ExitIPURL = "http://10.2.0.99/"
		o.Logf = func(format string, args ...any) {
			time.Sleep(100 * time.Millisecond)
			if gone.Load() {
				select {
				case late <- fmt.Sprintf(format, args...):
				default:
				}
			}
		}
	})
	srv := vpntest.Start(t)
	if _, err := h.m.Connect("protonvpn", map[string]string{"config": srv.Config()}); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "protonvpn", "connected")
	h.m.Disconnect()
	gone.Store(true)
	select {
	case line := <-late:
		t.Errorf("logged after the disconnect returned: %s", line)
	case <-time.After(500 * time.Millisecond):
	}
}

func TestTheTunnelCarriesDatagramsWhileItIsUp(t *testing.T) {
	h := newHarness(t, &memStore{}, "")
	ctx := context.Background()
	if _, err := h.m.ListenPacket(ctx, "udp4"); !errors.Is(err, ErrNoVPN) {
		t.Errorf("a socket with no provider = %v, want ErrNoVPN", err)
	}
	if _, err := h.m.LookupNetIP(ctx, "ip", "tracker.example"); !errors.Is(err, ErrNoVPN) {
		t.Errorf("a lookup with no provider = %v, want ErrNoVPN", err)
	}
	if h.m.Up() {
		t.Error("up with no provider")
	}
	srv := vpntest.Start(t)
	if _, err := h.m.Connect("protonvpn", map[string]string{"config": srv.Config()}); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "protonvpn", "connected")
	if !h.m.Up() {
		t.Error("not up while connected")
	}
	pc, err := h.m.ListenPacket(ctx, "udp4")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	to := net.UDPAddrFromAddrPort(netip.AddrPortFrom(vpntest.ServerAddr, 7))
	if _, err := pc.WriteTo([]byte("ping"), to); err != nil {
		t.Fatal(err)
	}
	_ = pc.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 16)
	n, from, err := pc.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "ping" || from.String() != to.String() {
		t.Fatalf("echo %q from %v, %v", buf[:n], from, err)
	}
	h.m.Disconnect()
	if h.m.Up() {
		t.Error("up after disconnect")
	}
}
