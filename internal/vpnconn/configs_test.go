package vpnconn

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/vpn/vpntest"
)

func names(p ProviderState) []string {
	var out []string
	for _, c := range p.Configs {
		out = append(out, c.Name)
	}
	return out
}

func configID(t *testing.T, p ProviderState, name string) string {
	t.Helper()
	for _, c := range p.Configs {
		if c.Name == name {
			return c.ID
		}
	}
	t.Fatalf("%s has no config %q, only %v", p.ID, name, names(p))
	return ""
}

func inUseName(p ProviderState) string {
	for _, c := range p.Configs {
		if c.ID == p.ConfigInUse {
			return c.Name
		}
	}
	return ""
}

// endpointPort is the port of the server the tunnel was last set up for.
func (h *harness) endpointPort() uint16 {
	return h.m.tun.State().Endpoint.Port()
}

// waitOn waits until the tunnel of id is up on the server at port; right
// after a switch the state can still show the tunnel it is leaving.
func (h *harness) waitOn(t *testing.T, id string, port uint16) ProviderState {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		p := h.waitFor(t, id, "connected")
		if h.endpointPort() == port {
			return p
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s is up through port %d, want %d", id, h.endpointPort(), port)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// deadConfig is the configuration of a server that has gone.
func deadConfig(t *testing.T) string {
	srv := vpntest.Start(t)
	srv.Close()
	return srv.Config()
}

func TestAProviderKeepsSeveralNamedConfigs(t *testing.T) {
	zurich, vienna := vpntest.Start(t), vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	if _, err := h.m.Connect("protonvpn", map[string]string{"config": zurich.Config(), "name": "CH#12"}); err != nil {
		t.Fatal(err)
	}
	st, err := h.m.AddConfig("protonvpn", "AT#3", vienna.Config())
	if err != nil {
		t.Fatal(err)
	}
	p := h.provider("protonvpn")
	if got := names(p); !slices.Equal(got, []string{"CH#12", "AT#3"}) {
		t.Errorf("configs %v, want CH#12 then AT#3", got)
	}
	if inUseName(p) != "CH#12" {
		t.Errorf("in use %q, want the one connected with", inUseName(p))
	}
	raw, _ := json.Marshal(st)
	for _, key := range []string{zurich.ClientKey.String(), vienna.ClientKey.String()} {
		if strings.Contains(string(raw), key) {
			t.Error("the state carries a private key")
		}
	}
	h.waitFor(t, "protonvpn", "connected")
	if h.endpointPort() != zurich.Port {
		t.Error("adding a config moved the tunnel away from the one in use")
	}
}

func TestPickingAConfigMovesTheTunnelToIt(t *testing.T) {
	zurich, vienna := vpntest.Start(t), vpntest.Start(t)
	h := newHarness(t, &memStore{}, "")
	h.m.Connect("custom", map[string]string{"config": zurich.Config(), "name": "Zurich"})
	h.m.AddConfig("custom", "Vienna", vienna.Config())
	h.waitFor(t, "custom", "connected")

	if _, err := h.m.UseConfig("custom", configID(t, h.provider("custom"), "Vienna")); err != nil {
		t.Fatal(err)
	}
	p := h.waitOn(t, "custom", vienna.Port)
	if inUseName(p) != "Vienna" || h.endpointPort() != vienna.Port {
		t.Errorf("in use %q through port %d, want Vienna through %d", inUseName(p), h.endpointPort(), vienna.Port)
	}
}

func TestPickingAConfigOfAProviderNotInUseConnectsNothing(t *testing.T) {
	h := newHarness(t, &memStore{}, "")
	h.m.AddConfig("ivpn", "Amsterdam", vpntest.Start(t).Config())
	h.m.AddConfig("ivpn", "Oslo", vpntest.Start(t).Config())
	if _, err := h.m.UseConfig("ivpn", configID(t, h.provider("ivpn"), "Oslo")); err != nil {
		t.Fatal(err)
	}
	if p := h.provider("ivpn"); h.m.Active() != "" || inUseName(p) != "Oslo" || !p.Configured {
		t.Errorf("active %q, in use %q, configured %v; want nothing in use and Oslo picked", h.m.Active(), inUseName(p), p.Configured)
	}
}

func TestASingleSavedConfigShowsAsOneEntry(t *testing.T) {
	srv := vpntest.Start(t)
	old, _ := json.Marshal(Login{"config": srv.Config()})
	store := &memStore{creds: map[string]accounts.Credential{"protonvpn": {APIKey: string(old)}}}
	h := newHarness(t, store, "")
	p := h.provider("protonvpn")
	if len(p.Configs) != 1 || p.ConfigInUse != p.Configs[0].ID || p.Configs[0].Name != "127.0.0.1" {
		t.Fatalf("a single saved config shows as %+v in use %q, want one entry named after its server", p.Configs, p.ConfigInUse)
	}
	if _, err := h.m.Connect("protonvpn", nil); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "protonvpn", "connected")

	h.m.AddConfig("protonvpn", "Spare", vpntest.Start(t).Config())
	again := newHarness(t, store, "")
	if got := names(again.provider("protonvpn")); !slices.Equal(got, []string{"127.0.0.1", "Spare"}) {
		t.Errorf("after a restart the configs are %v", got)
	}
}

func TestAConfigsDefaultNameIsTheServerItsFileNames(t *testing.T) {
	proton := "[Interface]\nPrivateKey = x\n\n[Peer]\n# NL-FREE#41\nPublicKey = y\nEndpoint = 185.107.56.1:51820\n"
	if got := defaultName(proton); got != "NL-FREE#41" {
		t.Errorf("a Proton file is named %q, want its server", got)
	}
	plain := "[Interface]\nPrivateKey = x\n[Peer]\nEndpoint = se-sto.example.net:51820\n"
	if got := defaultName(plain); got != "se-sto.example.net" {
		t.Errorf("a file without a server comment is named %q, want its endpoint's host", got)
	}
}

func TestTheNextConfigGoesRoundTheList(t *testing.T) {
	l := configList{Configs: []savedConfig{{ID: "1"}, {ID: "2"}, {ID: "3"}}}
	for from, want := range map[string]string{"1": "2", "2": "3", "3": "1", "gone": "1"} {
		if got := l.after(from).ID; got != want {
			t.Errorf("after %s comes %s, want %s", from, got, want)
		}
	}
}

func TestAConfigThatDoesNotComeUpGivesWayToTheNext(t *testing.T) {
	live := vpntest.Start(t)
	store := &memStore{}
	path := filepath.Join(t.TempDir(), "vpn.json")
	var mu sync.Mutex
	var tried []string
	h := newHarness(t, store, path, func(o *Options) {
		o.Logf = func(format string, args ...any) {
			if strings.Contains(format, "moves on to") {
				mu.Lock()
				tried = append(tried, args[len(args)-1].(string))
				mu.Unlock()
			}
			t.Logf(format, args...)
		}
	})
	h.m.AddConfig("custom", "Live", live.Config())
	h.m.AddConfig("custom", "Gone", deadConfig(t))
	h.m.AddConfig("custom", "Also gone", deadConfig(t))
	if _, err := h.m.UseConfig("custom", configID(t, h.provider("custom"), "Gone")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.Connect("custom", nil); err != nil {
		t.Fatal(err)
	}
	p := h.waitOn(t, "custom", live.Port)
	if inUseName(p) != "Live" || h.endpointPort() != live.Port {
		t.Errorf("connected on %q through port %d, want Live", inUseName(p), h.endpointPort())
	}
	mu.Lock()
	order := slices.Clone(tried)
	mu.Unlock()
	if !slices.Equal(order, []string{"Also gone", "Live"}) {
		t.Errorf("moved on to %v, want the next in the list and then round to the first", order)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if l, _ := h.m.configs("custom"); l.Use == p.ConfigInUse {
			break
		}
	}
	h.m.Close()

	again := newHarness(t, store, path)
	if got := inUseName(again.provider("custom")); got != "Live" {
		t.Errorf("after a restart %q is in use, want the one that came up", got)
	}
}

func TestRemovingTheConfigInUseMovesOnToTheNext(t *testing.T) {
	first, second := vpntest.Start(t), vpntest.Start(t)
	store := &memStore{}
	h := newHarness(t, store, "")
	h.m.Connect("custom", map[string]string{"config": first.Config(), "name": "First"})
	h.m.AddConfig("custom", "Second", second.Config())
	h.waitFor(t, "custom", "connected")

	if _, err := h.m.RemoveConfig("custom", configID(t, h.provider("custom"), "First")); err != nil {
		t.Fatal(err)
	}
	p := h.waitOn(t, "custom", second.Port)
	if got := names(p); !slices.Equal(got, []string{"Second"}) || inUseName(p) != "Second" || h.endpointPort() != second.Port {
		t.Errorf("configs %v, in use %q through port %d; want Second alone", got, inUseName(p), h.endpointPort())
	}

	if _, err := h.m.RemoveConfig("custom", p.ConfigInUse); err != nil {
		t.Fatal(err)
	}
	if h.m.Active() != "" || h.provider("custom").Configured || len(store.AccountIDs(Service)) != 0 {
		t.Errorf("after the last config went: active %q, stored %v", h.m.Active(), store.AccountIDs(Service))
	}
}

func TestAConfigCanBeRenamed(t *testing.T) {
	h := newHarness(t, &memStore{}, "")
	h.m.AddConfig("surfshark", "", vpntest.Start(t).Config())
	id := h.provider("surfshark").Configs[0].ID
	if _, err := h.m.RenameConfig("surfshark", id, "  Frankfurt "); err != nil {
		t.Fatal(err)
	}
	if got := names(h.provider("surfshark")); !slices.Equal(got, []string{"Frankfurt"}) {
		t.Errorf("configs %v after the rename", got)
	}
}

func TestConfigRefusals(t *testing.T) {
	h := newHarness(t, &memStore{}, "")
	h.m.AddConfig("custom", "Home", vpntest.Start(t).Config())
	id := h.provider("custom").Configs[0].ID
	noDNS := strings.Replace(vpntest.Start(t).Config(), "DNS = ", "# DNS = ", 1)
	cases := []struct {
		name   string
		call   func() (State, error)
		status int
		code   string
		field  string
	}{
		{"not a config", func() (State, error) { return h.m.AddConfig("custom", "x", "hello") }, http.StatusBadRequest, CodeConfigInvalid, "config"},
		{"no name server", func() (State, error) { return h.m.AddConfig("custom", "x", noDNS) }, http.StatusBadRequest, CodeConfigNoDNS, "config"},
		{"a provider with an API", func() (State, error) { return h.m.AddConfig("mullvad", "x", "y") }, http.StatusBadRequest, "vpn-configs-unsupported", ""},
		{"an unknown provider", func() (State, error) { return h.m.AddConfig("nowhere", "x", "y") }, http.StatusNotFound, "vpn-unknown", ""},
		{"an empty name", func() (State, error) { return h.m.RenameConfig("custom", id, " ") }, http.StatusBadRequest, "vpn-field-missing", "name"},
		{"a config that is not there", func() (State, error) { return h.m.UseConfig("custom", "99") }, http.StatusNotFound, "vpn-config-unknown", ""},
		{"a name for a provider with an API", func() (State, error) {
			return h.m.Connect("nordvpn", map[string]string{"token": "x", "name": "y"})
		}, http.StatusBadRequest, "vpn-field-unknown", "name"},
	}
	for _, c := range cases {
		_, err := c.call()
		var r *Refusal
		if !errors.As(err, &r) || r.Status != c.status || r.Code != c.code || r.Field != c.field {
			t.Errorf("%s = %v, want %d %s %s", c.name, err, c.status, c.code, c.field)
		}
	}
	if got := len(h.provider("custom").Configs); got != 1 {
		t.Errorf("refused calls left %d configs", got)
	}
}

func TestTheSameFileTwiceIsKeptOnce(t *testing.T) {
	conf := vpntest.Start(t).Config()
	h := newHarness(t, &memStore{}, "")
	h.m.AddConfig("custom", "Home", conf)
	h.m.AddConfig("custom", "Home again", conf)
	if got := names(h.provider("custom")); len(got) != 1 {
		t.Errorf("configs %v, want the file once", got)
	}
}

func TestIDsStayUniqueAfterARemoval(t *testing.T) {
	h := newHarness(t, &memStore{}, "")
	for i := range 3 {
		h.m.AddConfig("custom", strconv.Itoa(i), vpntest.Start(t).Config())
	}
	h.m.RemoveConfig("custom", configID(t, h.provider("custom"), "1"))
	h.m.AddConfig("custom", "3", vpntest.Start(t).Config())
	seen := map[string]bool{}
	for _, c := range h.provider("custom").Configs {
		if seen[c.ID] {
			t.Errorf("two configs share the ID %s", c.ID)
		}
		seen[c.ID] = true
	}
}
