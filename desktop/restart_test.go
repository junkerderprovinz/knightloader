package main

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestARestartWaitsOnlyForAPreviousThatStillRuns(t *testing.T) {
	ended := exec.Command(os.Args[0], "-test.run=^$")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	waitForPrevious([]string{"program"})
	waitForPrevious([]string{"program", afterFlag, "not-a-number"})
	waitForPrevious([]string{"program", afterFlag, strconv.Itoa(ended.Process.Pid)})
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("waited %v for programs that are not running", took)
	}
}

// A restart comes from a click in the window, so the new version opens it
// again even where the window usually starts hidden in the tray.
func TestOnlyARestartSaysItFollowsAnotherProgram(t *testing.T) {
	if waitForPrevious([]string{"program"}) {
		t.Error("a plain start counts as a restart")
	}
	if !waitForPrevious([]string{"program", afterFlag, strconv.Itoa(os.Getpid() + 1_000_000)}) {
		t.Error("a start with --after does not count as a restart")
	}
}
