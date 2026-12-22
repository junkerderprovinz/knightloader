package vpnconn

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/vpn"
)

// A provider whose form takes a WireGuard file hands out one file per server,
// so its card keeps several, each under a name the user gives it. One is in
// use, and when it does not come up or drops and does not come back, the
// tunnel moves on to the next in the list.

// ConfigName is one kept file as the card shows it; the file stays sealed.
type ConfigName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type savedConfig struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"config"`
}

// configList is what a provider that takes WireGuard files has sealed.
type configList struct {
	Configs []savedConfig `json:"configs"`
	Use     string        `json:"use"`
}

func (p Provider) keepsConfigs() bool { return slices.Contains(p.Fields, "config") }

// readConfigs reads a sealed list, taking a login sealed with a single file
// as a list of that one.
func readConfigs(sealed string) (configList, error) {
	var l configList
	if sealed == "" {
		return l, nil
	}
	if err := json.Unmarshal([]byte(sealed), &l); err != nil {
		return l, err
	}
	if len(l.Configs) > 0 {
		return l, nil
	}
	var single Login
	if err := json.Unmarshal([]byte(sealed), &single); err != nil || strings.TrimSpace(single["config"]) == "" {
		return configList{}, err
	}
	l.add("", single["config"])
	return l, nil
}

func (l configList) index(id string) int {
	return slices.IndexFunc(l.Configs, func(c savedConfig) bool { return c.ID == id })
}

// inUse is the file to connect with: the one picked, or the first.
func (l configList) inUse() (savedConfig, bool) {
	if len(l.Configs) == 0 {
		return savedConfig{}, false
	}
	if i := l.index(l.Use); i >= 0 {
		return l.Configs[i], true
	}
	return l.Configs[0], true
}

// after is the file that follows id, the first again after the last.
func (l configList) after(id string) savedConfig {
	return l.Configs[(l.index(id)+1)%len(l.Configs)]
}

// add keeps text under name, or under the server it names when name is
// empty, and returns it. The same file twice is kept once.
func (l *configList) add(name, text string) savedConfig {
	name = strings.TrimSpace(name)
	if i := slices.IndexFunc(l.Configs, func(c savedConfig) bool { return c.Text == text }); i >= 0 {
		if name != "" {
			l.Configs[i].Name = name
		}
		return l.Configs[i]
	}
	if name == "" {
		name = defaultName(text)
	}
	top := 0
	for _, c := range l.Configs {
		n, _ := strconv.Atoi(c.ID)
		top = max(top, n)
	}
	c := savedConfig{ID: strconv.Itoa(top + 1), Name: name, Text: text}
	l.Configs = append(l.Configs, c)
	return c
}

// defaultName is the server a file is for: Proton writes its name as the
// first comment of [Peer], and any other file has its endpoint's host.
func defaultName(text string) string {
	peer, host := false, ""
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.EqualFold(line, "[Peer]"):
			peer = true
		case peer && host == "" && strings.HasPrefix(line, "#"):
			if name := strings.TrimSpace(strings.TrimLeft(line, "#")); name != "" {
				return name
			}
		case peer:
			k, v, ok := strings.Cut(line, "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "Endpoint") {
				if h, _, err := net.SplitHostPort(strings.TrimSpace(v)); err == nil {
					host = h
				}
			}
		}
	}
	return host
}

func (m *Manager) configs(id string) (configList, error) {
	cred, err := m.opts.Store.GetCredential(Service, id)
	if err != nil {
		return configList{}, err
	}
	return readConfigs(cred.APIKey)
}

func (m *Manager) sealConfigs(id string, l configList) error {
	if len(l.Configs) == 0 {
		return m.opts.Store.SetCredential(Service, id, accounts.Credential{})
	}
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return m.opts.Store.SetCredential(Service, id, accounts.Credential{APIKey: string(b)})
}

// configProvider is the provider id when it keeps WireGuard files.
func (m *Manager) configProvider(id string) (*Provider, error) {
	p := m.provider(id)
	switch {
	case p == nil:
		return nil, &Refusal{Status: http.StatusNotFound, Code: "vpn-unknown", Text: fmt.Sprintf("no VPN provider %q", id)}
	case !p.keepsConfigs():
		return nil, &Refusal{Status: http.StatusBadRequest, Code: "vpn-configs-unsupported",
			Text: fmt.Sprintf("%s picks its servers itself and keeps no WireGuard files", p.Name)}
	}
	return p, nil
}

// changeConfigs runs change on the files of a provider that keeps them and
// seals what it leaves.
func (m *Manager) changeConfigs(id string, change func(p *Provider, l *configList) error) error {
	p, err := m.configProvider(id)
	if err != nil {
		return err
	}
	m.keep.Lock()
	defer m.keep.Unlock()
	l, err := m.configs(id)
	if err != nil {
		return fmt.Errorf("the stored files of %s cannot be read: %w", p.Name, err)
	}
	if err := change(p, &l); err != nil {
		return err
	}
	return m.sealConfigs(id, l)
}

func unknownConfig(p *Provider, cfg string) error {
	return &Refusal{Status: http.StatusNotFound, Code: "vpn-config-unknown", Text: fmt.Sprintf("%s keeps no file %q", p.Name, cfg)}
}

// AddConfig keeps another WireGuard file for a provider that takes one. The
// tunnel stays on the file in use; the new one is the first a provider with
// none starts with.
func (m *Manager) AddConfig(id, name, text string) (State, error) {
	m.op.Lock()
	defer m.op.Unlock()
	err := m.changeConfigs(id, func(p *Provider, l *configList) error {
		if _, err := openConfig(context.Background(), Login{"config": text}); err != nil {
			f := classify(err)
			return &Refusal{Status: http.StatusBadRequest, Code: f.code, Field: "config", Text: f.Error()}
		}
		c := l.add(name, text)
		if len(l.Configs) == 1 {
			l.Use = c.ID
		}
		return nil
	})
	if err != nil {
		return State{}, err
	}
	return m.State(), nil
}

// RenameConfig gives a kept file another name.
func (m *Manager) RenameConfig(id, cfg, name string) (State, error) {
	m.op.Lock()
	defer m.op.Unlock()
	name = strings.TrimSpace(name)
	err := m.changeConfigs(id, func(p *Provider, l *configList) error {
		i := l.index(cfg)
		switch {
		case i < 0:
			return unknownConfig(p, cfg)
		case name == "":
			return &Refusal{Status: http.StatusBadRequest, Code: "vpn-field-missing", Field: "name", Text: "name is missing"}
		}
		l.Configs[i].Name = name
		return nil
	})
	if err != nil {
		return State{}, err
	}
	return m.State(), nil
}

// UseConfig picks the file a provider connects with. While the provider is in
// use the tunnel moves to it at once.
func (m *Manager) UseConfig(id, cfg string) (State, error) {
	m.op.Lock()
	defer m.op.Unlock()
	err := m.changeConfigs(id, func(p *Provider, l *configList) error {
		if l.index(cfg) < 0 {
			return unknownConfig(p, cfg)
		}
		l.Use = cfg
		return nil
	})
	if err != nil {
		return State{}, err
	}
	if m.Active() == id {
		return m.connect(id, nil)
	}
	return m.State(), nil
}

// RemoveConfig drops a kept file. The one in use gives way to the next, and
// the last one takes the provider's login with it, as Forget does.
func (m *Manager) RemoveConfig(id, cfg string) (State, error) {
	m.op.Lock()
	defer m.op.Unlock()
	last := false
	err := m.changeConfigs(id, func(p *Provider, l *configList) error {
		i := l.index(cfg)
		if i < 0 {
			return unknownConfig(p, cfg)
		}
		if last = len(l.Configs) == 1; last {
			return nil
		}
		if c, _ := l.inUse(); c.ID == cfg {
			l.Use = l.after(cfg).ID
		}
		l.Configs = slices.Delete(l.Configs, i, i+1)
		return nil
	})
	switch {
	case err != nil:
		return State{}, err
	case last:
		return m.forget(id)
	}
	m.mu.Lock()
	moved := m.active == id && m.use == cfg
	m.mu.Unlock()
	if moved {
		return m.connect(id, nil)
	}
	return m.State(), nil
}

// takeConfig is connect's part for a provider that keeps WireGuard files: a
// file sent along is kept beside the others and used, and without one the
// file in use connects.
func (m *Manager) takeConfig(p *Provider, fields map[string]string) (Login, string, error) {
	for k := range fields {
		if k != "config" && k != "name" {
			return nil, "", &Refusal{Status: http.StatusBadRequest, Code: "vpn-field-unknown", Field: k,
				Text: fmt.Sprintf("%s asks for no %s", p.Name, k)}
		}
	}
	m.keep.Lock()
	defer m.keep.Unlock()
	l, err := m.configs(p.ID)
	if err != nil {
		return nil, "", fmt.Errorf("the stored login of %s cannot be read: %w", p.Name, err)
	}
	if text := fields["config"]; strings.TrimSpace(text) != "" {
		l.Use = l.add(fields["name"], text).ID
		if err := m.sealConfigs(p.ID, l); err != nil {
			return nil, "", err
		}
	}
	c, ok := l.inUse()
	if !ok {
		return nil, "", &Refusal{Status: http.StatusBadRequest, Code: "vpn-field-missing", Field: "config", Text: "config is missing"}
	}
	return Login{"config": c.Text}, c.ID, nil
}

// keepInUse seals the file the tunnel came up on as the one to start with,
// so a restart does not go back to one that failed.
func (m *Manager) keepInUse(id string) {
	m.mu.Lock()
	use, active := m.use, m.active
	m.mu.Unlock()
	if use == "" || active != id {
		return
	}
	m.keep.Lock()
	defer m.keep.Unlock()
	l, err := m.configs(id)
	if err != nil || l.Use == use || l.index(use) < 0 {
		return
	}
	l.Use = use
	if err := m.sealConfigs(id, l); err != nil {
		m.opts.Logf("vpn: keeping the file in use: %v", err)
	}
}

// refresh is the tunnel's Refresh. A provider that keeps WireGuard files
// moves on to the next file at every reconnect, round the list; any other
// reconnects with the configuration it has.
func (m *Manager) refresh(ctx context.Context) (vpn.Config, error) {
	m.mu.Lock()
	id, use, cfg := m.active, m.use, m.conf
	m.mu.Unlock()
	p := m.provider(id)
	if use == "" || p == nil {
		return cfg, nil
	}
	l, err := m.configs(id)
	if err != nil || len(l.Configs) == 0 {
		return cfg, err
	}
	next := l.after(use)
	sess, err := openConfig(ctx, Login{"config": next.Text})
	m.mu.Lock()
	if m.active == id && m.use == use {
		m.use, m.exitIP = next.ID, ""
		if err == nil {
			m.conf = sess.cfg
		}
	}
	m.mu.Unlock()
	m.opts.Logf("vpn: %s moves on to %s", p.Name, next.Name)
	m.opts.OnChange()
	if err != nil {
		return vpn.Config{}, err
	}
	return sess.cfg, nil
}
