package privdrop

// These need root and a process of their own, since a switch cannot be taken
// back. The server-race job in .github/workflows/ci.yml runs them with sudo.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

const (
	helperEnv = "PRIVDROP_TEST_DIR"
	helperUID = 1234
	helperGID = 2345
)

// seen is what the process saw of itself after the switch.
type seen struct {
	Self, Child string
	// Wanted is what the machine is known by to root, Kept what MachineIDs
	// answers after the switch.
	Wanted, Kept []string
	// Back holds the error of an attempt to become root again.
	Back string
}

func TestMain(m *testing.M) {
	dir := os.Getenv(helperEnv)
	if dir == "" {
		os.Exit(m.Run())
	}
	s, err := switchAndLook(dir)
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(s)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func switchAndLook(dir string) (seen, error) {
	s := seen{Wanted: sealedkey.MachineIDs()}
	if _, err := Drop(nil); err != nil {
		return s, err
	}
	s.Kept = MachineIDs()

	// Each goroutine holds a thread, so the files come from old threads and
	// from ones the runtime starts after the switch.
	var wg sync.WaitGroup
	ready := make(chan struct{})
	errs := make(chan error, 32)
	for i := range cap(errs) {
		wg.Go(func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			<-ready
			errs <- os.WriteFile(filepath.Join(dir, fmt.Sprintf("file-%d", i)), nil, 0o666)
		})
	}
	close(ready)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return s, err
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o777); err != nil {
		return s, err
	}
	if out, err := exec.Command("touch", filepath.Join(dir, "from-a-child")).CombinedOutput(); err != nil {
		return s, fmt.Errorf("touch: %w: %s", err, out)
	}

	if err := syscall.Setresuid(-1, 0, -1); err != nil {
		s.Back = err.Error()
	}
	self, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return s, err
	}
	child, err := exec.Command("cat", "/proc/self/status").Output()
	s.Self, s.Child = string(self), string(child)
	return s, err
}

func statusLine(status, name string) string {
	for line := range strings.Lines(status) {
		if rest, ok := strings.CutPrefix(line, name+":"); ok {
			return strings.Join(strings.Fields(rest), " ")
		}
	}
	return "missing"
}

func TestTheSwitchGivesRootUpForGoodAndKeepsWhatTheMachineIsKnownBy(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	// t.TempDir lies in a folder only root may enter.
	dir, err := os.MkdirTemp("", "privdrop-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Chown(dir, helperUID, helperGID); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("/proc/self/exe")
	cmd.Env = append(os.Environ(), helperEnv+"="+dir,
		fmt.Sprintf("PUID=%d", helperUID), fmt.Sprintf("PGID=%d", helperGID))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var s seen
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatalf("%v in %s", err, out)
	}

	// The identifiers open the key of an install, so a failure prints none.
	if !slices.Equal(s.Kept, s.Wanted) {
		t.Errorf("after the switch %d identifiers are left of the %d root read, or others", len(s.Kept), len(s.Wanted))
	}
	if s.Back == "" {
		t.Error("the server could become root again")
	}
	for _, c := range []struct{ who, status, line, want string }{
		{"the server", s.Self, "Uid", "1234 1234 1234 1234"},
		{"the server", s.Self, "Gid", "2345 2345 2345 2345"},
		{"the server", s.Self, "Groups", ""},
		{"the server", s.Self, "CapEff", "0000000000000000"},
		{"the server", s.Self, "CapPrm", "0000000000000000"},
		{"a child", s.Child, "Uid", "1234 1234 1234 1234"},
		{"a child", s.Child, "Gid", "2345 2345 2345 2345"},
		{"a child", s.Child, "Groups", ""},
		{"a child", s.Child, "CapEff", "0000000000000000"},
		{"a child", s.Child, "CapPrm", "0000000000000000"},
	} {
		if got := statusLine(c.status, c.line); got != c.want {
			t.Errorf("%s has %s %q, want %q", c.who, c.line, got, c.want)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 34 {
		t.Errorf("found %d entries, want 32 files, a folder and the child's file", len(entries))
	}
	for _, e := range entries {
		fi, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		if st := fi.Sys().(*syscall.Stat_t); st.Uid != helperUID || st.Gid != helperGID {
			t.Errorf("%s belongs to %d:%d, want %d:%d", e.Name(), st.Uid, st.Gid, helperUID, helperGID)
		}
	}
}
