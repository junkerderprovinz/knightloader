// Package vpnconn runs the one VPN connection the torrent engine goes
// through: the providers of the VPN page, their sealed logins, the tunnel and
// the port the provider forwards. Everything else of KnightLoader stays on the
// machine's own connection.
package vpnconn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/vpn"
)

// Service is the credential store's service the logins are sealed under, one
// account per provider.
const Service = "vpn"

// Store seals the logins; accounts.Store is one.
type Store interface {
	GetCredential(service, account string) (accounts.Credential, error)
	SetCredential(service, account string, cred accounts.Credential) error
	AccountIDs(service string) []string
}

// Options configure a Manager.
type Options struct {
	Store Store
	// StatePath keeps which provider is in use across restarts.
	StatePath string
	// ManualPort is the torrent settings' port, which a provider that has the
	// user forward a port in its account forwards.
	ManualPort func() int
	// OnChange runs whenever the provider in use, the tunnel or the forwarded
	// port changes, so the torrent client's configuration can follow.
	OnChange func()
	Logf     func(format string, args ...any)
	// ExitIPURL answers with the address a request through the tunnel comes
	// from.
	ExitIPURL string
	// ConnectTimeout bounds opening a session and the first handshake before
	// the page says the server did not answer; the tunnel keeps trying.
	ConnectTimeout time.Duration
	// RenewAfter is how long the tunnel of a provider whose sessions can end
	// may stay down before the session is opened again.
	RenewAfter time.Duration
	// Tunnel tunes the tunnel, for tests.
	Tunnel vpn.Options
}

// ProviderState is one provider as the VPN page shows it
// (web/src/lib/api.ts, VpnProvider).
type ProviderState struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Fields         []string `json:"fields"`
	PortForwarding bool     `json:"portForwarding"`
	// PortManual says the provider forwards a port only once the user asks for
	// one in its account. ForwardedPort is then the torrent settings' port,
	// which is to be forwarded there; nothing confirms that it is.
	PortManual bool `json:"portManual,omitempty"`
	Configured bool `json:"configured"`
	// Location is the stored location, which is no secret, so the form can
	// show it and an emptied field can clear it.
	Location      string `json:"location,omitempty"`
	State         string `json:"state"`
	ExitIP        string `json:"exitIp,omitempty"`
	ForwardedPort int    `json:"forwardedPort,omitempty"`
	// ForwardedAddress is where the forwarded port is reached, as a NAT-PMP
	// gateway reports it; empty where the exit address is that place.
	ForwardedAddress string `json:"forwardedAddress,omitempty"`
	Error            string `json:"error,omitempty"`
	ErrorCode        string `json:"errorCode,omitempty"`
	// Configs are the WireGuard files kept for a provider that takes them,
	// and ConfigInUse the ID of the one the tunnel holds or starts with.
	Configs     []ConfigName `json:"configs,omitempty"`
	ConfigInUse string       `json:"configInUse,omitempty"`
}

// State is the VPN card's whole state (web/src/lib/api.ts, VpnState).
type State struct {
	Active    string          `json:"active"`
	Routes    Routes          `json:"routes"`
	Providers []ProviderState `json:"providers"`
}

// Traffic is a kind of download the VPN can carry.
type Traffic string

const (
	Torrents Traffic = "torrents"
	Hosters  Traffic = "hosters"
	Ytdlp    Traffic = "ytdlp"
	Debrid   Traffic = "debrid"
	Usenet   Traffic = "usenet"
)

// Routes says which traffic goes through the VPN while a provider is in use.
// Traffic switched on goes nowhere else: while the tunnel is down it waits.
type Routes struct {
	Torrents bool `json:"torrents"`
	Hosters  bool `json:"hosters"`
	Ytdlp    bool `json:"ytdlp"`
	Debrid   bool `json:"debrid"`
	Usenet   bool `json:"usenet"`
}

// DefaultRoutes sends torrents through the VPN and nothing else.
var DefaultRoutes = Routes{Torrents: true}

func (r Routes) on(t Traffic) bool {
	switch t {
	case Torrents:
		return r.Torrents
	case Hosters:
		return r.Hosters
	case Ytdlp:
		return r.Ytdlp
	case Debrid:
		return r.Debrid
	case Usenet:
		return r.Usenet
	}
	return false
}

// kept is what StatePath holds across restarts.
type kept struct {
	Active string  `json:"active"`
	Routes *Routes `json:"routes,omitempty"`
}

// Refusal is a call the routes answer with an error status, a code the page
// words and, for a missing field, the field.
type Refusal struct {
	Status int
	Code   string
	Field  string
	Text   string
}

func (r *Refusal) Error() string { return r.Text }

// Manager owns the tunnel and the provider in use.
type Manager struct {
	opts      Options
	tun       *vpn.Tunnel
	providers []Provider

	// op keeps to one Connect, Disconnect, Forget or Close at a time, so a run
	// is never started while another is still being stopped.
	op sync.Mutex
	// keep serialises changes to a provider's kept WireGuard files, which the
	// run makes too when the tunnel came up on another one.
	keep sync.Mutex

	mu     sync.Mutex
	active string
	// use is the kept file the tunnel holds, for a provider that keeps them.
	use string
	// conf is the configuration the tunnel was last given.
	conf   vpn.Config
	routes Routes
	resume string
	fail   *failure
	exitIP string
	port   uint16
	// portAddr is the NAT-PMP gateway's public address.
	portAddr netip.Addr
	sess     *session
	stopRun  context.CancelFunc
	runDone  chan struct{}
}

// New returns a Manager with no provider in use; Resume takes up the one in
// use before.
func New(opts Options) (*Manager, error) {
	if opts.ManualPort == nil {
		opts.ManualPort = func() int { return 0 }
	}
	if opts.OnChange == nil {
		opts.OnChange = func() {}
	}
	if opts.Logf == nil {
		opts.Logf = log.Printf
	}
	if opts.ExitIPURL == "" {
		opts.ExitIPURL = "https://api.ipify.org"
	}
	if opts.ConnectTimeout <= 0 {
		opts.ConnectTimeout = 45 * time.Second
	}
	if opts.RenewAfter <= 0 {
		opts.RenewAfter = 90 * time.Second
	}
	if opts.Tunnel.Logf == nil {
		opts.Tunnel.Logf = opts.Logf
	}
	m := &Manager{opts: opts, providers: catalogue(), routes: DefaultRoutes}
	opts.Tunnel.Refresh = m.refresh
	m.tun = vpn.New(opts.Tunnel)
	if b, err := os.ReadFile(opts.StatePath); err == nil {
		var k kept
		if err := json.Unmarshal(b, &k); err != nil {
			m.holdUnread(err)
		} else {
			m.resume = k.Active
			if k.Routes != nil {
				m.routes = *k.Routes
			}
		}
	}
	m.tun.Watch(func(vpn.State) { m.opts.OnChange() })
	return m, nil
}

// holdUnread stands in for a state file that is there but does not parse,
// which leaves no record of the provider in use or of what went through it.
// Starting with no VPN would send all of it out over the machine's own
// connection, so the first provider with a stored login is taken up again and
// every kind of download goes through it until the VPN page says otherwise.
func (m *Manager) holdUnread(err error) {
	stored := m.opts.Store.AccountIDs(Service)
	for _, p := range m.providers {
		if p.open != nil && slices.Contains(stored, p.ID) {
			m.resume = p.ID
			m.routes = Routes{Torrents: true, Hosters: true, Ytdlp: true, Debrid: true, Usenet: true}
			m.opts.Logf("vpn: %s cannot be read (%v), so every download waits for %s", m.opts.StatePath, err, p.Name)
			return
		}
	}
	m.opts.Logf("vpn: %s cannot be read (%v), and no provider has a stored login", m.opts.StatePath, err)
}

func (m *Manager) provider(id string) *Provider {
	i := slices.IndexFunc(m.providers, func(p Provider) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return &m.providers[i]
}

// Active is the provider torrents go through, "" for none.
func (m *Manager) Active() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

// ForwardedPort is the port the provider in use forwards through NAT-PMP, 0
// while there is none. A port the user forwards in the provider's account is
// the torrent settings' own and is not repeated here.
func (m *Manager) ForwardedPort() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return int(m.port)
}

// State is the VPN page's state.
func (m *Manager) State() State {
	stored := map[string]bool{}
	locations := map[string]string{}
	configs := map[string]configList{}
	for _, id := range m.opts.Store.AccountIDs(Service) {
		stored[id] = true
		p := m.provider(id)
		switch {
		case p == nil:
		case p.keepsConfigs():
			configs[id], _ = m.configs(id)
		case slices.Contains(p.Fields, "location"):
			login, _ := m.login(id)
			locations[id] = login["location"]
		}
	}
	ts := m.tun.State()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := State{Active: m.active, Routes: m.routes, Providers: make([]ProviderState, 0, len(m.providers))}
	for _, p := range m.providers {
		ps := ProviderState{
			ID: p.ID, Name: p.Name, Fields: slices.Clone(p.Fields), PortForwarding: p.PortForwarding, PortManual: p.port == manualPort,
			Configured: stored[p.ID], Location: locations[p.ID], State: "idle",
		}
		if l, ok := configs[p.ID]; ok {
			for _, c := range l.Configs {
				ps.Configs = append(ps.Configs, ConfigName{ID: c.ID, Name: c.Name})
			}
			if c, ok := l.inUse(); ok {
				ps.ConfigInUse = c.ID
			}
		}
		if p.ID == m.active {
			if m.use != "" {
				ps.ConfigInUse = m.use
			}
			m.fillActive(&ps, p, ts)
		}
		out.Providers = append(out.Providers, ps)
	}
	return out
}

func (m *Manager) fillActive(ps *ProviderState, p Provider, ts vpn.State) {
	switch {
	case ts.Status == vpn.Connected:
		ps.State = "connected"
		ps.ExitIP = m.exitIP
		switch p.port {
		case natpmpPort:
			ps.ForwardedPort = int(m.port)
			if m.portAddr.IsValid() {
				ps.ForwardedAddress = m.portAddr.String()
			}
		case fwdPort, apiPort:
			ps.ForwardedPort = int(m.port)
		case manualPort:
			ps.ForwardedPort = m.opts.ManualPort()
		}
	case m.fail != nil:
		ps.State = "failed"
		ps.Error, ps.ErrorCode = m.fail.Error(), m.fail.code
	case ts.Status == vpn.Reconnecting:
		ps.State = "failed"
		ps.Error, ps.ErrorCode = "The connection dropped; KnightLoader keeps trying.", CodeDropped
	default:
		ps.State = "connecting"
	}
}

// Connect makes id the provider torrents go through, ending any other. Fields
// left empty keep the stored login. It returns once the login is stored; the
// connection follows, and State tells how it goes.
func (m *Manager) Connect(id string, fields map[string]string) (State, error) {
	m.op.Lock()
	defer m.op.Unlock()
	return m.connect(id, fields)
}

func (m *Manager) connect(id string, fields map[string]string) (State, error) {
	p := m.provider(id)
	if p == nil {
		return State{}, &Refusal{Status: http.StatusNotFound, Code: "vpn-unknown", Text: fmt.Sprintf("no VPN provider %q", id)}
	}
	if p.open == nil {
		return State{}, &Refusal{Status: http.StatusNotImplemented, Code: "vpn-unsupported",
			Text: fmt.Sprintf("KnightLoader cannot log in to %s yet", p.Name)}
	}
	var login Login
	var use string
	var err error
	if p.keepsConfigs() {
		login, use, err = m.takeConfig(p, fields)
	} else {
		login, err = m.takeLogin(p, fields)
	}
	if err != nil {
		return State{}, err
	}
	m.stop()
	m.mu.Lock()
	m.active, m.use, m.fail, m.exitIP, m.port, m.portAddr = id, use, nil, "", 0, netip.Addr{}
	ctx, cancel := context.WithCancel(context.Background())
	m.stopRun, m.runDone = cancel, make(chan struct{})
	done := m.runDone
	m.mu.Unlock()
	m.saveActive(id)
	go m.run(ctx, done, *p, login)
	m.opts.OnChange()
	return m.State(), nil
}

// takeLogin is connect's part for a provider that logs in: fields merge into
// the stored login, and an empty one keeps what is stored.
func (m *Manager) takeLogin(p *Provider, fields map[string]string) (Login, error) {
	id := p.ID
	login, err := m.login(id)
	if err != nil {
		return nil, fmt.Errorf("the stored login of %s cannot be read: %w", p.Name, err)
	}
	changed := false
	for k, v := range fields {
		if !slices.Contains(p.Fields, k) {
			return nil, &Refusal{Status: http.StatusBadRequest, Code: "vpn-field-unknown", Field: k,
				Text: fmt.Sprintf("%s asks for no %s", p.Name, k)}
		}
		blank := strings.TrimSpace(v) == ""
		switch {
		case blank && k == "location" && login[k] != "":
			// The page sends the location it shows only once it was edited,
			// so an empty one goes back to any server.
			delete(login, k)
		case blank || login[k] == v:
			continue
		default:
			login[k] = v
		}
		// A token belongs to the login it was fetched with.
		delete(login, accessTokenField)
		changed = true
	}
	for _, f := range p.Fields {
		if f != "location" && strings.TrimSpace(login[f]) == "" {
			return nil, &Refusal{Status: http.StatusBadRequest, Code: "vpn-field-missing", Field: f, Text: f + " is missing"}
		}
	}
	// Sealed only when it changed, so a full or read-only disk does not keep a
	// stored login from connecting.
	if changed {
		if err := m.seal(id, login); err != nil {
			return nil, err
		}
	}
	return login, nil
}

// Disconnect ends the connection; torrents go back to the machine's own.
func (m *Manager) Disconnect() State {
	m.op.Lock()
	defer m.op.Unlock()
	return m.disconnect()
}

func (m *Manager) disconnect() State {
	m.stop()
	m.tun.Disconnect()
	m.mu.Lock()
	m.active, m.use, m.fail, m.exitIP, m.port, m.portAddr = "", "", nil, "", 0, netip.Addr{}
	m.mu.Unlock()
	m.saveActive("")
	m.opts.OnChange()
	return m.State()
}

// Forget deletes a provider's stored login, disconnecting it first.
func (m *Manager) Forget(id string) (State, error) {
	m.op.Lock()
	defer m.op.Unlock()
	return m.forget(id)
}

func (m *Manager) forget(id string) (State, error) {
	if m.provider(id) == nil {
		return State{}, &Refusal{Status: http.StatusNotFound, Code: "vpn-unknown", Text: fmt.Sprintf("no VPN provider %q", id)}
	}
	if m.Active() == id {
		m.disconnect()
	}
	login, _ := m.login(id)
	if err := m.opts.Store.SetCredential(Service, id, accounts.Credential{}); err != nil {
		return State{}, err
	}
	if p := m.provider(id); p.forget != nil && len(login) > 0 {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			p.forget(ctx, login)
		}()
	}
	return m.State(), nil
}

// Resume connects the provider that was in use when the process last ended.
// One that cannot be taken up again stays in use as failed, so the traffic
// switched on for the VPN waits until the user connects again or disconnects
// rather than going out over the machine's own connection.
func (m *Manager) Resume() {
	m.op.Lock()
	defer m.op.Unlock()
	if m.resume == "" {
		return
	}
	_, err := m.connect(m.resume, nil)
	if err == nil {
		return
	}
	m.opts.Logf("vpn: %s not taken up again: %v", m.resume, err)
	p := m.provider(m.resume)
	if p == nil {
		return
	}
	m.mu.Lock()
	m.active = p.ID
	m.fail = &failure{CodeResumeFailed, fmt.Errorf("%s could not be taken up again after the restart: %w", p.Name, err)}
	m.mu.Unlock()
	m.opts.OnChange()
}

// SetRoutes says which traffic goes through the VPN.
func (m *Manager) SetRoutes(r Routes) State {
	m.mu.Lock()
	m.routes = r
	active := m.active
	m.mu.Unlock()
	m.saveActive(active)
	m.opts.OnChange()
	return m.State()
}

// Through reports whether t goes through the VPN: a provider is in use and
// t is switched on.
func (m *Manager) Through(t Traffic) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active != "" && m.routes.on(t)
}

// ErrNoVPN is a dial through the VPN while no provider is in use.
var ErrNoVPN = errors.New("vpn: no VPN is in use")

// DialContext dials through the tunnel. While a provider is in use and the
// tunnel is down it waits for the tunnel rather than fail, as traffic held by
// a kill switch does, until ctx ends.
func (m *Manager) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		if m.Active() == "" {
			return nil, ErrNoVPN
		}
		if m.tun.State().Status == vpn.Connected {
			c, err := m.tun.DialContext(ctx, network, address)
			if !errors.Is(err, vpn.ErrDown) {
				return c, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
	}
}

// Up reports whether a provider is in use and its tunnel carries traffic.
func (m *Manager) Up() bool {
	return m.Active() != "" && m.tun.State().Status == vpn.Connected
}

// ListenPacket opens an unconnected UDP socket inside the tunnel, at its
// address of network's family. Unlike a dial it does not wait for a tunnel
// that is down: a datagram may be lost, and the next one opens another.
func (m *Manager) ListenPacket(ctx context.Context, network string) (net.PacketConn, error) {
	if m.Active() == "" {
		return nil, ErrNoVPN
	}
	want4 := network == "udp4"
	for _, a := range m.tun.State().Addrs {
		if a.Is4() == want4 {
			return m.tun.ListenPacket(network, netip.AddrPortFrom(a, 0))
		}
	}
	return nil, &net.OpError{Op: "listen", Net: network, Err: errors.New("the tunnel has no address of this family")}
}

// LookupNetIP resolves host with the tunnel's name servers.
func (m *Manager) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	if m.Active() == "" {
		return nil, ErrNoVPN
	}
	return m.tun.LookupNetIP(ctx, network, host)
}

// Close ends the connection and keeps which provider was in use, for Resume.
func (m *Manager) Close() {
	m.op.Lock()
	defer m.op.Unlock()
	m.stop()
	m.tun.Disconnect()
}

// stop ends the run and the session of the provider in use.
func (m *Manager) stop() {
	m.mu.Lock()
	cancel, done, sess := m.stopRun, m.runDone, m.sess
	m.stopRun, m.runDone, m.sess = nil, nil, nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
	endSoon(sess)
}

func (m *Manager) login(id string) (Login, error) {
	login := Login{}
	cred, err := m.opts.Store.GetCredential(Service, id)
	if err != nil || cred.APIKey == "" {
		return login, err
	}
	return login, json.Unmarshal([]byte(cred.APIKey), &login)
}

func (m *Manager) seal(id string, login Login) error {
	b, err := json.Marshal(login)
	if err != nil {
		return err
	}
	return m.opts.Store.SetCredential(Service, id, accounts.Credential{APIKey: string(b)})
}

func (m *Manager) saveActive(id string) {
	if m.opts.StatePath == "" {
		return
	}
	m.mu.Lock()
	routes := m.routes
	m.mu.Unlock()
	b, _ := json.Marshal(kept{Active: id, Routes: &routes})
	if err := writeReplacing(m.opts.StatePath, b); err != nil {
		m.opts.Logf("vpn: keeping the provider in use: %v", err)
	}
}

// writeReplacing puts b at path in one step, so a full disk or a power cut
// leaves the previous file rather than an empty or half-written one.
func writeReplacing(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func (m *Manager) setFail(f *failure) {
	m.mu.Lock()
	m.fail = f
	m.mu.Unlock()
	if f != nil {
		m.opts.Logf("vpn: %v", f.err)
	}
	m.opts.OnChange()
}

func (m *Manager) setPortAddress(a netip.Addr) {
	m.mu.Lock()
	changed := m.portAddr != a
	m.portAddr = a
	m.mu.Unlock()
	if changed {
		m.opts.OnChange()
	}
}

func (m *Manager) setPort(p uint16) {
	m.mu.Lock()
	changed := m.port != p
	m.port = p
	m.mu.Unlock()
	if changed {
		m.opts.OnChange()
	}
}

// run opens a session, brings the tunnel up on it and keeps the port
// forwarded, until ctx ends. A session the provider can end is opened anew
// when the tunnel stays down.
func (m *Manager) run(ctx context.Context, done chan struct{}, p Provider, login Login) {
	defer close(done)
	for ctx.Err() == nil {
		sess, err := m.open(ctx, p, &login)
		if err != nil {
			if ctx.Err() == nil {
				m.setFail(classify(err))
				// Nothing to retry with; a new connect brings a new login.
				var f *failure
				if errors.As(err, &f) && final(f.code) {
					return
				}
				wait(ctx, m.opts.RenewAfter)
			}
			continue
		}
		m.mu.Lock()
		m.sess = sess
		m.mu.Unlock()
		m.serve(ctx, p, sess)
		// stop takes the session over when it ends the run.
		m.mu.Lock()
		owned := m.sess == sess
		if owned {
			m.sess = nil
		}
		m.mu.Unlock()
		if owned {
			endSoon(sess)
		}
	}
}

// open opens a session and brings the tunnel up on it. The login as the
// provider left it is kept even when that fails, so a key registered with the
// provider is not lost to a step after it.
func (m *Manager) open(ctx context.Context, p Provider, login *Login) (*session, error) {
	octx, cancel := context.WithTimeout(ctx, m.opts.ConnectTimeout)
	defer cancel()
	sess, err := p.open(octx, *login)
	if sess != nil && sess.login != nil {
		*login = sess.login
		m.seal(p.ID, *login)
	}
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.conf = sess.cfg
	m.mu.Unlock()
	if err := m.tun.Connect(octx, sess.cfg); err != nil {
		endSoon(sess)
		if errors.Is(err, vpn.ErrResolve) {
			return nil, &failure{CodeTimeout, err}
		}
		return nil, &failure{CodeConfigInvalid, err}
	}
	return sess, nil
}

// serve waits for the handshake, then keeps the port forwarded while the
// tunnel stands. It returns when ctx ends, or when a session that can end has
// had its tunnel down for RenewAfter, before its first handshake or after.
func (m *Manager) serve(ctx context.Context, p Provider, sess *session) {
	wctx, cancel := context.WithTimeout(ctx, m.opts.ConnectTimeout)
	err := m.tun.WaitConnected(wctx)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		m.setFail(&failure{CodeTimeout, fmt.Errorf("no handshake with %s", sess.cfg.Peer.Endpoint)})
		wait := ctx
		if sess.renews {
			var cancel context.CancelFunc
			wait, cancel = context.WithTimeout(ctx, m.opts.RenewAfter)
			defer cancel()
		}
		if err := m.tun.WaitConnected(wait); err != nil {
			if sess.renews && ctx.Err() == nil {
				m.opts.Logf("vpn: %s never answered, opening a new session", p.Name)
			}
			return
		}
	}
	m.setFail(nil)
	m.keepInUse(p.ID)

	// Whatever the session started ends before serve returns, so nothing of it
	// reports or sets a port once the run is stopped.
	pctx, stopPorts := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	defer func() {
		stopPorts()
		jobs.Wait()
	}()
	jobs.Go(func() { m.lookUpExitIP(pctx) })
	switch p.port {
	case natpmpPort:
		jobs.Go(func() { m.forwardPort(pctx, p, sess) })
	case fwdPort:
		jobs.Go(func() { m.askForPort(pctx, p) })
	case apiPort:
		jobs.Go(func() { m.askSessionForPort(pctx, p, sess) })
	}
	if sess.keep != nil {
		setPort := func(port uint16) {
			if pctx.Err() == nil {
				m.setPort(port)
			}
		}
		jobs.Go(func() { sess.keep(pctx, keeper{dial: m.tun.DialContext, setPort: setPort, logf: m.opts.Logf}) })
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var downSince time.Time
	for {
		select {
		case <-ctx.Done():
			m.setPort(0)
			return
		case <-tick.C:
		}
		if m.tun.State().Status == vpn.Connected {
			if !downSince.IsZero() {
				// Back, perhaps on another server or another of the
				// provider's files.
				m.keepInUse(p.ID)
				jobs.Go(func() { m.lookUpExitIP(pctx) })
			}
			downSince = time.Time{}
			continue
		}
		if downSince.IsZero() {
			downSince = time.Now()
		}
		if sess.renews && time.Since(downSince) >= m.opts.RenewAfter {
			m.opts.Logf("vpn: %s stayed down, opening a new session", p.Name)
			stopPorts()
			m.setPort(0)
			return
		}
	}
}

func (m *Manager) forwardPort(ctx context.Context, p Provider, sess *session) {
	gw := p.gateway
	if sess.gateway.IsValid() {
		gw = sess.gateway
	}
	if !gw.IsValid() {
		return
	}
	if sess.forward != nil && !m.retryPort(ctx, p, func() error { return sess.forward(ctx, m.tun.DialContext) }) {
		return
	}
	pf := &vpn.PortForward{
		Client:    &vpn.NATPMP{Gateway: gw, Dial: m.tun.DialContext},
		Prefer:    uint16(m.opts.ManualPort()),
		OnChange:  m.setPort,
		OnAddress: m.setPortAddress,
		Logf:      m.opts.Logf,
	}
	pf.Run(ctx)
}

// portRetry is how long a request for a forwarded port waits after one that
// failed.
var portRetry = 30 * time.Second

// retryPort runs ask until it works, reporting true, or ctx ends.
func (m *Manager) retryPort(ctx context.Context, p Provider, ask func() error) bool {
	for ctx.Err() == nil {
		err := ask()
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			break
		}
		m.opts.Logf("vpn: %s port forwarding: %v", p.Name, err)
		wait(ctx, portRetry)
	}
	return false
}

func (m *Manager) lookUpExitIP(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	tr := &http.Transport{DialContext: m.tun.DialContext}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.opts.ExitIPURL, nil)
	if err != nil {
		return
	}
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		m.opts.Logf("vpn: exit address: %v", err)
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	m.mu.Lock()
	m.exitIP = strings.TrimSpace(string(b))
	m.mu.Unlock()
	m.opts.OnChange()
}

func wait(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
