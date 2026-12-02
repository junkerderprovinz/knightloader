package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
)

// jdSolverCalls stands in for JD and records what reaches its solver
// plugins; every other call gets an empty answer.
type jdSolverCalls struct {
	mu    sync.Mutex
	calls []string
}

func (j *jdSolverCalls) seen(want string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, c := range j.calls {
		if c == want {
			return true
		}
	}
	return false
}

func fakeJDForSolvers(t *testing.T) *jdSolverCalls {
	t.Helper()
	j := &jdSolverCalls{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/accounts/addAccount" || r.URL.Path == "/plugins/set" {
			var parts []string
			for _, p := range strings.Split(r.URL.RawQuery, "&") {
				v, _ := url.QueryUnescape(p)
				parts = append(parts, v)
			}
			j.mu.Lock()
			j.calls = append(j.calls, r.URL.Path+" "+strings.Join(parts, " "))
			j.mu.Unlock()
			_, _ = w.Write([]byte(`{"data":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("KL_JD", srv.URL)
	return j
}

func TestACaptchaAccountReachesJDsOwnSolver(t *testing.T) {
	jd := fakeJDForSolvers(t)
	a := newQueueApp(t)

	if err := a.SetAccountCredential("2captcha", "", accounts.Credential{APIKey: "0123456789abcdef0123456789abcdef"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "JD getting the key", func() bool {
		return jd.seen(`/accounts/addAccount "2captcha.com" "" "0123456789abcdef0123456789abcdef"`) &&
			jd.seen(`/plugins/set "org.jdownloader.plugins.components.config.CaptchaSolverPluginConfigTwoCaptcha" "2captcha.com" "Enabled" true`)
	})

	a.SetAccountEnabled("2captcha", "", false)
	waitFor(t, "JD's solver switched off", func() bool {
		return jd.seen(`/plugins/set "org.jdownloader.plugins.components.config.CaptchaSolverPluginConfigTwoCaptcha" "2captcha.com" "Enabled" false`)
	})
}
