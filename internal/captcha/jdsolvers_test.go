package captcha

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeJDSolvers is the slice of JD's Deprecated API the sync talks to: the
// accounts it was handed and each solver plugin's Enabled switch.
type fakeJDSolvers struct {
	mu       sync.Mutex
	added    []string // "host user key"
	enabled  map[string]bool
	failAdds bool
}

func newFakeJDSolvers(t *testing.T) (*fakeJDSolvers, string) {
	t.Helper()
	f := &fakeJDSolvers{enabled: map[string]bool{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params []any
		for _, part := range strings.Split(r.URL.RawQuery, "&") {
			raw, _ := url.QueryUnescape(part)
			var v any
			if err := json.Unmarshal([]byte(raw), &v); err != nil {
				http.Error(w, "bad parameter", http.StatusBadRequest)
				return
			}
			params = append(params, v)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/accounts/addAccount":
			if f.failAdds {
				http.Error(w, `{"type":"INTERNAL_SERVER_ERROR"}`, http.StatusInternalServerError)
				return
			}
			f.added = append(f.added, params[0].(string)+" "+params[1].(string)+" "+params[2].(string))
		case "/plugins/set":
			if params[2] != "Enabled" || !strings.HasPrefix(params[0].(string), "org.jdownloader.plugins.components.config.CaptchaSolverPluginConfig") {
				http.Error(w, "unknown setting", http.StatusBadRequest)
				return
			}
			f.enabled[params[1].(string)] = params[3].(bool)
		default:
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":true}`))
	}))
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeJDSolvers) state() ([]string, map[string]bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	enabled := map[string]bool{}
	for k, v := range f.enabled {
		enabled[k] = v
	}
	return slices.Clone(f.added), enabled
}

func TestJDGetsEveryCaptchaKeyItHasASolverFor(t *testing.T) {
	jd, base := newFakeJDSolvers(t)
	s := &JDSolvers{Base: func() string { return base }}

	err := s.Sync(context.Background(), map[string]JDSolverLogin{
		"2captcha":       {Key: "k2"},
		"anticaptcha":    {Key: "ka"},
		"capmonster":     {Key: "kc"},
		"deathbycaptcha": {User: "fox", Key: "badger"},
		"9kw":            {Key: "k9"},
		"capsolver":      {Key: "ks"},
		"solvecha":       {Key: "kv"},
	})
	if err != nil {
		t.Fatal(err)
	}

	added, enabled := jd.state()
	slices.Sort(added)
	want := []string{"2captcha.com  k2", "9kw.eu  k9", "anti-captcha.com  ka", "capmonster.cloud  kc", "deathbycaptcha.com fox badger"}
	if !slices.Equal(added, want) {
		t.Errorf("JD was handed %q, want %q", added, want)
	}
	for _, host := range []string{"2captcha.com", "anti-captcha.com", "capmonster.cloud", "deathbycaptcha.com", "9kw.eu"} {
		if !enabled[host] {
			t.Errorf("JD's %s solver is not switched on: %v", host, enabled)
		}
	}
}

func TestAKeyJDAlreadyHasIsNotHandedOverAgain(t *testing.T) {
	jd, base := newFakeJDSolvers(t)
	s := &JDSolvers{Base: func() string { return base }}
	logins := map[string]JDSolverLogin{"2captcha": {Key: "k2"}}

	for range 3 {
		if err := s.Sync(context.Background(), logins); err != nil {
			t.Fatal(err)
		}
	}
	if added, _ := jd.state(); len(added) != 1 {
		t.Errorf("JD was handed %q, want the key once", added)
	}

	if err := s.Sync(context.Background(), map[string]JDSolverLogin{"2captcha": {Key: "k2-new"}}); err != nil {
		t.Fatal(err)
	}
	if added, _ := jd.state(); len(added) != 2 || added[1] != "2captcha.com  k2-new" {
		t.Errorf("JD was handed %q, want the changed key as well", added)
	}
}

func TestARemovedKeySwitchesJDsSolverOff(t *testing.T) {
	jd, base := newFakeJDSolvers(t)
	s := &JDSolvers{Base: func() string { return base }}
	if err := s.Sync(context.Background(), map[string]JDSolverLogin{"2captcha": {Key: "k2"}}); err != nil {
		t.Fatal(err)
	}

	if err := s.Sync(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if _, enabled := jd.state(); enabled["2captcha.com"] {
		t.Error("JD's 2captcha.com solver stays on after its key was removed")
	}

	if err := s.Sync(context.Background(), map[string]JDSolverLogin{"2captcha": {Key: "k2"}}); err != nil {
		t.Fatal(err)
	}
	added, enabled := jd.state()
	if len(added) != 2 || !enabled["2captcha.com"] {
		t.Errorf("a key put back reached JD as %q with the solver on %v, want it handed over again and switched on", added, enabled)
	}
}

func TestNoJDMeansNothingToSync(t *testing.T) {
	s := &JDSolvers{Base: func() string { return "" }}
	if err := s.Sync(context.Background(), map[string]JDSolverLogin{"2captcha": {Key: "k2"}}); err != nil {
		t.Errorf("Sync without a JD = %v, want nothing done", err)
	}
}

func TestAFailedHandoverIsTriedAgainAndNeverShowsTheKey(t *testing.T) {
	jd, base := newFakeJDSolvers(t)
	jd.failAdds = true
	s := &JDSolvers{Base: func() string { return base }}
	logins := map[string]JDSolverLogin{"2captcha": {Key: "secret-key-123"}}

	err := s.Sync(context.Background(), logins)
	if err == nil {
		t.Fatal("a handover JD refused reads as done")
	}
	if strings.Contains(err.Error(), "secret-key-123") {
		t.Errorf("the error shows the key: %v", err)
	}

	jd.mu.Lock()
	jd.failAdds = false
	jd.mu.Unlock()
	if err := s.Sync(context.Background(), logins); err != nil {
		t.Fatal(err)
	}
	if added, _ := jd.state(); len(added) != 1 {
		t.Errorf("JD was handed %q, want the key once it took it", added)
	}
}
