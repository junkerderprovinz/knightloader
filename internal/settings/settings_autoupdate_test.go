package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTheUpdateSwitchCanLiveInAFileOfItsOwn(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(dir, "machine.json")

	st, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.KeepAutoUpdateIn(shared)
	if !st.Get().AutoUpdate {
		t.Error("a missing shared file does not read as on")
	}
	off := st.Get()
	off.AutoUpdate = false
	if _, err := st.Set(off); err != nil {
		t.Fatalf("set: %v", err)
	}
	if ReadAutoUpdate(shared) {
		t.Error("turning updates off did not reach the shared file")
	}

	// The shared file wins over whatever settings.json says.
	if err := os.WriteFile(shared, []byte(`{"autoUpdate": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	again.KeepAutoUpdateIn(shared)
	if !again.Get().AutoUpdate {
		t.Error("the shared file's switch was not read")
	}
}

func TestASharedFileThatRefusesTheSwitchKeepsItsValue(t *testing.T) {
	dir := t.TempDir()
	st, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A folder where the file should be cannot be written as a file.
	shared := filepath.Join(dir, "machine.json")
	if err := os.Mkdir(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	st.KeepAutoUpdateIn(shared)

	off := st.Get()
	off.AutoUpdate = false
	if _, err := st.Set(off); err == nil {
		t.Error("a refused write reported no error")
	}
	if !st.Get().AutoUpdate {
		t.Error("the page shows updates off although the file still says on")
	}
}

func TestACorruptSharedFileReadsAsOn(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "machine.json")
	if err := os.WriteFile(shared, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ReadAutoUpdate(shared) {
		t.Error("a corrupt file turned updates off")
	}
}

func TestTurningTheSwitchKeepsTheInstallersLanguage(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(dir, "machine.json")
	if err := os.WriteFile(shared, []byte("{\"autoUpdate\":true,\"language\":\"de\"}\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.KeepAutoUpdateIn(shared)
	off := st.Get()
	off.AutoUpdate = false
	if _, err := st.Set(off); err != nil {
		t.Fatalf("set: %v", err)
	}

	body, err := os.ReadFile(shared)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(body)); got != `{"autoUpdate":false,"language":"de"}` {
		t.Errorf("shared file = %s", got)
	}
}

// Update now on the copy installed for all users leaves its request in the
// shared file, where the task that does the update reads it.
func TestAnUpdateRequestKeepsTheSwitchAndTheLanguage(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "machine.json")
	if err := os.WriteFile(shared, []byte("{\"autoUpdate\":false,\"language\":\"de\"}\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 29, 14, 3, 7, 250_000_000, time.Local)
	if err := RequestUpdate(shared, at); err != nil {
		t.Fatal(err)
	}

	if got := UpdateRequested(shared); !got.Equal(at) {
		t.Errorf("the request reads as %v, want %v", got, at)
	}
	if ReadAutoUpdate(shared) {
		t.Error("the request turned the switch on")
	}
	if body, _ := os.ReadFile(shared); !strings.Contains(string(body), `"language":"de"`) {
		t.Errorf("the request lost the language: %s", body)
	}
}

func TestAFileWithoutARequestReadsAsNone(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.json")
	os.WriteFile(plain, []byte(`{"autoUpdate":true}`), 0o644)
	corrupt := filepath.Join(dir, "corrupt.json")
	os.WriteFile(corrupt, []byte(`{"updateRequested":"yesterday"}`), 0o644)

	for _, path := range []string{plain, corrupt, filepath.Join(dir, "missing.json")} {
		if got := UpdateRequested(path); !got.IsZero() {
			t.Errorf("%s holds a request for %v", filepath.Base(path), got)
		}
	}
}
