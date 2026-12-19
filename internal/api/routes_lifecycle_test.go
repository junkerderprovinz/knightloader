package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/update"
)

// lifecycleServer is the lifecycle routes on a throwaway app. It restores the
// package variable buildinfo.Deployment when the test ends.
func lifecycleServer(t *testing.T) (*app.App, *httptest.Server) {
	t.Helper()
	prev := buildinfo.Deployment
	t.Cleanup(func() { buildinfo.Deployment = prev })

	a := testApp(t)
	reg := newRegistry()
	registerLifecycle(reg, a)
	mux := http.NewServeMux()
	reg.attach(mux, http.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return a, srv
}

func TestDeploymentReportsContainerByDefault(t *testing.T) {
	_, srv := lifecycleServer(t)
	buildinfo.Deployment = "container"

	var info DeploymentInfo
	if code := getJSON(t, srv.URL+"/api/system/deployment", &info); code != http.StatusOK {
		t.Fatalf("GET deployment: %d", code)
	}
	if info.Deployment != "container" {
		t.Errorf("deployment = %q, want container", info.Deployment)
	}
	if info.CanQuit || info.CanRestart {
		t.Errorf("CanQuit=%v CanRestart=%v, want both false with RequestExit unset", info.CanQuit, info.CanRestart)
	}
	if info.Note == "" {
		t.Error("no note explaining what quit/restart do in this build")
	}
}

func TestDeploymentReflectsDesktop(t *testing.T) {
	_, srv := lifecycleServer(t)
	buildinfo.Deployment = "desktop"

	var info DeploymentInfo
	if code := getJSON(t, srv.URL+"/api/system/deployment", &info); code != http.StatusOK {
		t.Fatalf("GET deployment: %d", code)
	}
	if info.Deployment != "desktop" {
		t.Errorf("deployment = %q, want desktop", info.Deployment)
	}
	if info.Kind != "desktop" {
		t.Errorf("kind = %q, want desktop", info.Kind)
	}
}

// A Flatpak is updated through Flatpak, so the Updates card says how in place
// of the switch that would have the app replace itself.
func TestAFlatpakLeavesUpdatesToFlatpak(t *testing.T) {
	_, srv := lifecycleServer(t)
	buildinfo.Deployment = "desktop"

	var info struct {
		UpdatesFromStore *bool `json:"updatesFromStore"`
	}
	t.Setenv("FLATPAK_ID", "")
	getJSON(t, srv.URL+"/api/system/deployment", &info)
	if info.UpdatesFromStore == nil || *info.UpdatesFromStore {
		t.Errorf("outside a Flatpak updatesFromStore is %v", info.UpdatesFromStore)
	}

	t.Setenv("FLATPAK_ID", "io.github.junkerderprovinz.knightloader")
	info.UpdatesFromStore = nil
	getJSON(t, srv.URL+"/api/system/deployment", &info)
	if info.UpdatesFromStore == nil || !*info.UpdatesFromStore {
		t.Errorf("inside a Flatpak updatesFromStore is %v", info.UpdatesFromStore)
	}
}

// The server build is a container inside one and a plain server outside, and
// the cards learn which from the kind.
func TestDeploymentKindTellsAContainerFromAPlainServer(t *testing.T) {
	_, srv := lifecycleServer(t)
	buildinfo.Deployment = "container"

	var info DeploymentInfo
	if code := getJSON(t, srv.URL+"/api/system/deployment", &info); code != http.StatusOK {
		t.Fatalf("GET deployment: %d", code)
	}
	want := "server"
	if buildinfo.InContainer() {
		want = "container"
	}
	if info.Kind != want {
		t.Errorf("kind = %q, want %q", info.Kind, want)
	}
}

// TestQuitAndRestartAreNotImplementedWithNoRequestExit checks that an
// embedding without RequestExit answers 501 instead of a silent 200.
func TestQuitAndRestartAreNotImplementedWithNoRequestExit(t *testing.T) {
	_, srv := lifecycleServer(t)
	for _, path := range []string{"/api/system/quit", "/api/system/restart"} {
		code, _ := postJSON(t, http.MethodPost, srv.URL+path, nil)
		if code != http.StatusNotImplemented {
			t.Errorf("POST %s = %d, want %d", path, code, http.StatusNotImplemented)
		}
	}
}

func TestQuitCallsRequestExitWithFalse(t *testing.T) {
	a, srv := lifecycleServer(t)
	var got []bool
	a.RequestExit = func(restart bool) bool { got = append(got, restart); return true }

	code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/system/quit", nil)
	if code != http.StatusAccepted {
		t.Fatalf("POST quit = %d, want 202", code)
	}
	if len(got) != 1 || got[0] != false {
		t.Errorf("RequestExit calls = %v, want exactly one call with false", got)
	}
}

func TestRestartCallsRequestExitWithTrue(t *testing.T) {
	a, srv := lifecycleServer(t)
	var got []bool
	a.RequestExit = func(restart bool) bool { got = append(got, restart); return true }

	code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/system/restart", nil)
	if code != http.StatusAccepted {
		t.Fatalf("POST restart = %d, want 202", code)
	}
	if len(got) != 1 || got[0] != true {
		t.Errorf("RequestExit calls = %v, want exactly one call with true", got)
	}
}

// TestQuitReportsConflictWhenAlreadyShuttingDown checks that a false from
// RequestExit, meaning a shutdown is already pending, answers 409.
func TestQuitReportsConflictWhenAlreadyShuttingDown(t *testing.T) {
	a, srv := lifecycleServer(t)
	a.RequestExit = func(restart bool) bool { return false }

	code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/system/quit", nil)
	if code != http.StatusConflict {
		t.Fatalf("POST quit = %d, want %d", code, http.StatusConflict)
	}
}

func TestDeploymentCanQuitFollowsRequestExit(t *testing.T) {
	a, srv := lifecycleServer(t)
	a.RequestExit = func(restart bool) bool { return true }

	var info DeploymentInfo
	if code := getJSON(t, srv.URL+"/api/system/deployment", &info); code != http.StatusOK {
		t.Fatalf("GET deployment: %d", code)
	}
	if !info.CanQuit || !info.CanRestart {
		t.Errorf("CanQuit=%v CanRestart=%v, want both true once RequestExit is set", info.CanQuit, info.CanRestart)
	}
}

func TestUpdateInstallIsRefusedWhereNothingInstallsItself(t *testing.T) {
	_, srv := lifecycleServer(t)

	if code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/system/update-install", nil); code != http.StatusNotImplemented {
		t.Fatalf("POST update-install = %d, want %d", code, http.StatusNotImplemented)
	}
	if code := getJSON(t, srv.URL+"/api/system/update-install", nil); code != http.StatusNotImplemented {
		t.Fatalf("GET update-install = %d, want %d", code, http.StatusNotImplemented)
	}
}

func TestUpdateCheckAsksTheDesktopsOwnSource(t *testing.T) {
	a, srv := lifecycleServer(t)
	a.UpdateCheck = func(context.Context) update.Info {
		return update.Info{Checked: true, Available: true, Current: "v2.9.4", Latest: "v2.9.5"}
	}
	a.UpdateReady = func() string { return "v2.9.5" }
	var info update.Info
	if code := getJSON(t, srv.URL+"/api/system/update-check", &info); code != http.StatusOK {
		t.Fatalf("GET update-check = %d", code)
	}
	if info.Latest != "v2.9.5" || info.Ready != "v2.9.5" {
		t.Errorf("update-check answered %+v, want the desktop's own source with the waiting version", info)
	}
}

func TestUpdateRestartStartsOnlyAWaitingVersion(t *testing.T) {
	a, srv := lifecycleServer(t)
	if code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/system/update-restart", nil); code != http.StatusNotImplemented {
		t.Fatalf("POST update-restart without a desktop = %d, want %d", code, http.StatusNotImplemented)
	}

	ready := ""
	restarts := 0
	a.UpdateReady = func() string { return ready }
	a.RestartIntoUpdate = func() bool {
		restarts++
		return restarts == 1
	}
	if code, body := postJSON(t, http.MethodPost, srv.URL+"/api/system/update-restart", nil); code != http.StatusConflict || refusalCode(body) != "notReady" {
		t.Fatalf("POST update-restart with nothing waiting = %d %s, want %d notReady", code, body, http.StatusConflict)
	}
	ready = "2.10.0"
	if code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/system/update-restart", nil); code != http.StatusAccepted {
		t.Fatalf("POST update-restart = %d, want %d", code, http.StatusAccepted)
	}
	if code, body := postJSON(t, http.MethodPost, srv.URL+"/api/system/update-restart", nil); code != http.StatusConflict || refusalCode(body) != "shuttingDown" {
		t.Fatalf("POST update-restart while shutting down = %d %s, want %d shuttingDown", code, body, http.StatusConflict)
	}
	if restarts != 2 {
		t.Errorf("asked to restart %d times, want 2", restarts)
	}
}

func TestUpdateInstallStartsOnceAndReportsProgress(t *testing.T) {
	a, srv := lifecycleServer(t)
	var progress update.Progress
	a.InstallUpdate = func() error {
		if progress.State == update.Downloading {
			return fmt.Errorf("not now: %w", &update.Error{Code: "busy", Msg: "an update is already under way"})
		}
		progress = update.Progress{State: update.Downloading, Version: "2.4.0"}
		return nil
	}
	a.UpdateProgress = func() update.Progress { return progress }

	if code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/system/update-install", nil); code != http.StatusAccepted {
		t.Fatalf("POST update-install = %d, want %d", code, http.StatusAccepted)
	}
	if code, body := postJSON(t, http.MethodPost, srv.URL+"/api/system/update-install", nil); code != http.StatusConflict || refusalCode(body) != "busy" {
		t.Fatalf("second POST update-install = %d %s, want %d busy", code, body, http.StatusConflict)
	}
	progress.Done, progress.Total = 40, 100
	var got update.Progress
	if code := getJSON(t, srv.URL+"/api/system/update-install", &got); code != http.StatusOK {
		t.Fatalf("GET update-install = %d", code)
	}
	if got != progress {
		t.Errorf("progress = %+v, want %+v", got, progress)
	}
}

func TestJDSetupRetryIsRefusedWhereNothingSetsUpJD(t *testing.T) {
	a := testApp(t)
	reg := newRegistry()
	registerResolvers(reg, a)
	mux := http.NewServeMux()
	reg.attach(mux, http.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	if code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/resolvers/jd/setup", nil); code != http.StatusNotImplemented {
		t.Fatalf("POST jd/setup = %d, want %d", code, http.StatusNotImplemented)
	}
	tries := 0
	a.RetryJDSetup = func() error {
		tries++
		if tries > 1 {
			return errors.New("JDownloader is already being set up")
		}
		a.SettingUpJD()
		return nil
	}
	code, body := postJSON(t, http.MethodPost, srv.URL+"/api/resolvers/jd/setup", nil)
	if code != http.StatusAccepted || !strings.Contains(string(body), `"setup":"starting"`) {
		t.Fatalf("POST jd/setup = %d %s, want 202 with the setup starting", code, body)
	}
	if code, _ := postJSON(t, http.MethodPost, srv.URL+"/api/resolvers/jd/setup", nil); code != http.StatusConflict {
		t.Fatalf("POST jd/setup during a setup = %d, want %d", code, http.StatusConflict)
	}
}

func TestAboutNamesTheKindTheSystemAndTheRelease(t *testing.T) {
	_, srv := lifecycleServer(t)
	buildinfo.Deployment = "container"
	t.Setenv("HOST_OS", "Unraid")

	var about instanceAbout
	if code := getJSON(t, srv.URL+"/api/system/about", &about); code != http.StatusOK {
		t.Fatalf("GET about: %d", code)
	}
	want := instanceAbout{Kind: instanceKind(), System: "Unraid", Version: buildinfo.Version}
	if about != want {
		t.Errorf("about = %+v, want %+v", about, want)
	}
}
