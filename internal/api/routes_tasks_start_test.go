package api

// The start call carries the answers about offline links and links already in
// the list, so the web page, the phone and a script all get the same questions
// and the same result.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// collectorWithAnOfflineLink stages one link whose host answers 404 and one it
// serves, waits until the link check has said which is which, and hands back
// the start route's address and the two ids.
func collectorWithAnOfflineLink(t *testing.T, policy confirm.Policy) (a *app.App, url, dead, live string) {
	t.Helper()
	a = testApp(t)
	s := settings.Defaults()
	s.DownloadDir = t.TempDir()
	s.Crawl = false
	s.OfflineOnStart = string(policy)
	s.DupesOnStart = string(policy)
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	files := http.NewServeMux()
	files.HandleFunc("/here.bin", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) })
	host := httptest.NewServer(files)
	t.Cleanup(host.Close)

	created := a.AddLinks([]string{host.URL + "/gone.bin", host.URL + "/here.bin"}, "Batch")
	if len(created) != 2 {
		t.Fatalf("staged %d links, want 2", len(created))
	}
	for _, c := range created {
		if strings.HasSuffix(c.URL, "/gone.bin") {
			dead = c.ID
		} else {
			live = c.ID
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		checked := map[string]core.Availability{}
		for _, task := range a.TasksOf([]string{dead, live}) {
			checked[task.ID] = task.Online
		}
		if checked[dead] == core.AvailOffline && checked[live] == core.AvailOnline {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the link check never settled: %v", checked)
		}
		time.Sleep(20 * time.Millisecond)
	}

	reg := newRegistry()
	registerTasks(reg, a)
	mux := http.NewServeMux()
	reg.attach(mux, http.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return a, srv.URL + "/api/tasks/start", dead, live
}

func startCall(t *testing.T, url string, body any) (int, app.StartResult) {
	t.Helper()
	code, raw := postJSON(t, http.MethodPost, url, body)
	var res app.StartResult
	if code == http.StatusOK {
		if err := json.Unmarshal(raw, &res); err != nil {
			t.Fatalf("answer %s: %v", raw, err)
		}
	}
	return code, res
}

func stillCollected(a *app.App, id string) bool {
	for _, task := range a.TasksOf([]string{id}) {
		if task.ID == id {
			return task.Status == core.StatusCollected
		}
	}
	return false
}

func TestTheStartCallAsksWhenTheCallerCanAnswer(t *testing.T) {
	a, url, dead, live := collectorWithAnOfflineLink(t, confirm.Ask)

	code, res := startCall(t, url, map[string]any{"offline": "ask", "dupes": "ask"})

	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if res.AskOffline != 1 || res.Others != 1 || res.Started != 0 {
		t.Errorf("answer %+v, want one link to ask about, one other, nothing started", res)
	}
	if !stillCollected(a, dead) || !stillCollected(a, live) {
		t.Error("a link left the collector before the question was answered")
	}
}

func TestTheStartCallWithoutAnAnswerFollowsTheSetting(t *testing.T) {
	a, url, dead, live := collectorWithAnOfflineLink(t, confirm.Ask)

	code, res := startCall(t, url, map[string]any{})

	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if res.AskOffline != 0 || res.Started != 1 || res.OfflineLeft != 1 {
		t.Errorf("answer %+v, want the live link started and the offline one left", res)
	}
	if !stillCollected(a, dead) || stillCollected(a, live) {
		t.Error("want only the offline link still in the collector")
	}
}

func TestARememberedAnswerBecomesTheSetting(t *testing.T) {
	a, url, dead, _ := collectorWithAnOfflineLink(t, confirm.Ask)

	code, res := startCall(t, url, map[string]any{"offline": "include", "dupes": "exclude", "remember": true})

	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if res.Started != 2 || stillCollected(a, dead) {
		t.Errorf("answer %+v, want both links started", res)
	}
	got := a.Settings.Get()
	if got.OfflineOnStart != string(confirm.Include) || got.DupesOnStart != string(confirm.Exclude) {
		t.Errorf("OfflineOnStart = %q, DupesOnStart = %q, want the remembered include and exclude", got.OfflineOnStart, got.DupesOnStart)
	}
}

func TestTheStartCallRefusesWhatItCannotDo(t *testing.T) {
	a, url, dead, live := collectorWithAnOfflineLink(t, confirm.Ask)
	for _, c := range []struct {
		name string
		body map[string]any
	}{
		{"an answer it does not know", map[string]any{"offline": "maybe"}},
		{"a duplicates answer it does not know", map[string]any{"dupes": "maybe"}},
		{"remembering a duplicates question", map[string]any{"offline": "include", "dupes": "ask", "remember": true}},
		{"remembering a question", map[string]any{"offline": "ask", "remember": true}},
		{"remembering without an answer", map[string]any{"remember": true}},
		{"remembering a deletion", map[string]any{"offline": "exclude-and-remove", "remember": true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if code, _ := startCall(t, url, c.body); code != http.StatusBadRequest {
				t.Errorf("status %d, want %d", code, http.StatusBadRequest)
			}
		})
	}
	if !stillCollected(a, dead) || !stillCollected(a, live) {
		t.Error("a refused call started something")
	}
	if got := a.Settings.Get().OfflineOnStart; got != string(confirm.Ask) {
		t.Errorf("OfflineOnStart = %q, want it left at ask", got)
	}
}
