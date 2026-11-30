//go:build windows && tasktest

package schedtask

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// These tests register a task that runs as the system, which takes an
// administrator: go test -tags tasktest ./internal/schedtask

func probeTask(t *testing.T) string {
	t.Helper()
	name := "schedtask probe " + time.Now().Format("150405.000")
	marker := filepath.Join(os.Getenv("SystemRoot"), "Temp", "schedtask-probe.txt")
	os.Remove(marker)
	out, err := exec.Command("schtasks", "/Create", "/TN", name, "/RU", "SYSTEM", "/SC", "ONCE", "/ST", "00:00", "/SD", "01/01/2000",
		"/TR", `cmd /c ping -n 3 127.0.0.1 > "`+marker+`"`, "/F").CombinedOutput()
	if err != nil {
		t.Fatalf("schtasks /Create: %v: %s", err, out)
	}
	t.Cleanup(func() {
		exec.Command("schtasks", "/Delete", "/TN", name, "/F").Run()
		os.Remove(marker)
	})
	return name
}

func TestAllowSignedInOpensTheTaskOnce(t *testing.T) {
	name := probeTask(t)
	changed, err := AllowSignedIn(name)
	if err != nil || !changed {
		t.Fatalf("first AllowSignedIn = %v, %v; want a change", changed, err)
	}
	changed, err = AllowSignedIn(name)
	if err != nil || changed {
		t.Fatalf("second AllowSignedIn = %v, %v; want nothing to do", changed, err)
	}
}

func TestRunStartsTheTaskAndRunningFollowsIt(t *testing.T) {
	name := probeTask(t)
	if err := Run(name); err != nil {
		t.Fatal(err)
	}
	seen := false
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		running, err := Running(name)
		if err != nil {
			t.Fatal(err)
		}
		if running {
			seen = true
		} else if seen {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the task was seen running %v and did not end in time", seen)
}

func TestAMissingTaskIsNamedAsSuch(t *testing.T) {
	if err := Run("schedtask probe that is not there"); !errors.Is(err, ErrNoTask) {
		t.Fatalf("Run of a missing task = %v, want ErrNoTask", err)
	}
}
