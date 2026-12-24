package app

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/reconnect"
	"github.com/junkerderprovinz/knightloader/internal/resolver/katfile"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// fixedAddress answers every address check with the same address.
type fixedAddress struct{}

func (fixedAddress) Do(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("203.0.113.9"))}, nil
}

// reconnectCountingApp has a reconnect set up whose command only counts how
// often it was run.
func reconnectCountingApp(t *testing.T) (*App, *atomic.Int32) {
	t.Helper()
	cfg := reconnect.Config{
		Method: reconnect.MethodCommand, Command: "reconnect-router",
		CheckURL: "http://check.example/ip", IntervalSeconds: 5, TimeoutSeconds: 5,
	}
	a := retryApp(t, func(s *settings.Settings) { s.Reconnect = cfg })
	var runs atomic.Int32
	rc, err := reconnect.New(reconnect.Options{
		Config: func() reconnect.Config { return cfg },
		HTTP:   fixedAddress{},
		Run: func(context.Context, string, ...string) error {
			runs.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	a.Reconnector = rc
	return a, &runs
}

// A new router address changes nothing for a download that reached the hoster
// from a proxy or the VPN, and the reconnect would drop every other download
// and the tunnel with it.
func TestALimitOnAProxiedDownloadDoesNotReconnectTheRouter(t *testing.T) {
	for _, tc := range []struct {
		connection string
		want       bool
	}{
		{"", true},
		{"one", false},
		{vpnRouteID, false},
	} {
		t.Run("connection "+tc.connection, func(t *testing.T) {
			a, runs := reconnectCountingApp(t)
			runningOn(a, "t1", plainHost, simpleResolverID)
			a.mu.Lock()
			a.tasks["t1"].Connection = tc.connection
			a.mu.Unlock()

			a.onUpdate("t1", core.Update{Status: core.StatusError, Err: "download limit reached", Reason: core.ReasonLimit, Retry: time.Minute})

			deadline := time.Now().Add(2 * time.Second)
			for runs.Load() == 0 && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if got := runs.Load() > 0; got != tc.want {
				t.Errorf("router reconnected: %v, want %v", got, tc.want)
			}
		})
	}
}

// A hoster login whose traffic left does not cover the file waits for the
// account, which a new router address does not refill.
func TestAFileWaitingForTheAccountsTrafficDoesNotReconnectTheRouter(t *testing.T) {
	a, runs := reconnectCountingApp(t)
	runningOn(a, "t1", plainHost, simpleResolverID)

	a.onUpdate("t1", core.Update{
		Status: core.StatusError, Err: "the file does not fit in the traffic left today",
		Reason: core.ReasonLimit, Code: core.CodeQuotaUsed, Retry: time.Hour,
	})

	time.Sleep(200 * time.Millisecond)
	if runs.Load() > 0 {
		t.Error("router reconnected for a file waiting on the account's traffic")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	task := a.tasks["t1"]
	if task.ErrorCode != core.CodeQuotaUsed || task.ErrorParams["host"] == "" {
		t.Errorf("code %q params %v, want quotaUsed with the host", task.ErrorCode, task.ErrorParams)
	}
	if wait := time.Until(task.NextTry); wait < 59*time.Minute {
		t.Errorf("next try in %s, want about an hour", wait)
	}
}

func TestALimitAlreadyMetOnThisAddressDoesNotReconnectTheRouterAgain(t *testing.T) {
	a, runs := reconnectCountingApp(t)
	runningOn(a, "t1", plainHost, simpleResolverID)

	a.onUpdate("t1", core.Update{
		Status: core.StatusError, Err: "the daily limit is used up",
		Reason: core.ReasonLimit, Retry: 25 * time.Minute, KeepAddress: true,
	})

	time.Sleep(200 * time.Millisecond)
	if runs.Load() > 0 {
		t.Error("router reconnected for a limit it was already reconnected for")
	}
}

// newAddress answers every address check with an address of its own.
type newAddress struct{ last atomic.Int32 }

func (n *newAddress) Do(*http.Request) (*http.Response, error) {
	ip := "203.0.113." + strconv.Itoa(int(n.last.Add(1)))
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(ip))}, nil
}

func TestAReconnectLetsTheNextFreeFileAskForItsCaptchaInsideTheSitesWait(t *testing.T) {
	cfg := reconnect.Config{
		Method: reconnect.MethodCommand, Command: "reconnect-router",
		CheckURL: "http://check.example/ip", IntervalSeconds: 5, TimeoutSeconds: 5,
	}
	a := retryApp(t, func(s *settings.Settings) { s.Reconnect = cfg })
	rc, err := reconnect.New(reconnect.Options{
		Config: func() reconnect.Config { return cfg },
		HTTP:   &newAddress{},
		Run:    func(context.Context, string, ...string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	a.Reconnector = rc

	srv := xfstest.New(t, katfile.Site.Host, nil)
	srv.Captcha(xfstest.Turnstile)
	srv.WaitAfterCaptcha(5400, 5400)
	first := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	second := srv.Add("w8r4t6y2u5cd", xfstest.File{Name: "b.bin", Body: make([]byte, 1024)})
	b := useXFS(a, katfile.Site, srv.URL, srv.Client())
	var asked, waiting atomic.Int32
	b.Solve = func(context.Context, string, xfs.Captcha) (string, error) {
		asked.Add(1)
		return xfstest.Token, nil
	}
	b.Sleep = func(ctx context.Context, _ time.Duration) error {
		waiting.Add(1)
		<-ctx.Done()
		return ctx.Err()
	}
	t.Cleanup(func() {
		b.Remove("t1", false)
		b.Remove("t2", false)
	})

	b.Download("t1", first, nil, 1)
	waitFor(t, "the first file waiting", func() bool { return asked.Load() == 1 && waiting.Load() == 1 })
	if _, err := a.Reconnect(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.Download("t2", second, nil, 1)

	waitFor(t, "the second file asking for its captcha", func() bool { return asked.Load() == 2 })
}
