package hoster

import (
	"context"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

type idleTransfers struct{}

func (idleTransfers) Pause(string)        {}
func (idleTransfers) Resume(string)       {}
func (idleTransfers) Remove(string, bool) {}

func TestARunPausedAfterTheHosterAnsweredDoesNotHandItsLinkOn(t *testing.T) {
	answered := make(chan struct{})
	paused := make(chan struct{})
	handed := make(chan bool, 1)
	var runs *Runs
	runs = NewRuns(idleTransfers{}, func(string, core.Update) {}, func(ctx context.Context, taskID, _ string, _ int) {
		close(answered)
		<-paused
		handed <- runs.Handing(ctx, taskID)
	}, Sleep)
	t.Cleanup(func() { runs.Remove("t1", false) })

	runs.Download("t1", "https://example.com/file", nil, 1)
	<-answered
	runs.Pause("t1")
	close(paused)
	if <-handed {
		t.Error("a paused run handed its link to the engine")
	}
}

// heldTransfers holds the transfers of the tasks it names.
type heldTransfers struct {
	idleTransfers
	held map[string]bool
}

func (h heldTransfers) Holds(taskID string) bool { return h.held[taskID] }

// A retry asks the engine whether it keeps the bytes of a download that
// failed part way, so the task stays here and carries on with them.
func TestRunsHoldWhatTheEngineHolds(t *testing.T) {
	runs := NewRuns(heldTransfers{held: map[string]bool{"t1": true}}, func(string, core.Update) {},
		func(context.Context, string, string, int) {}, Sleep)
	if !runs.Holds("t1") {
		t.Error("the engine holds t1, but the runs say they do not")
	}
	if runs.Holds("t2") {
		t.Error("the runs hold t2, which the engine does not")
	}
	if NewRuns(idleTransfers{}, func(string, core.Update) {}, func(context.Context, string, string, int) {}, Sleep).Holds("t1") {
		t.Error("an engine that holds nothing was taken to hold t1")
	}
}

// removedTransfers holds the transfers of the tasks it names and records the
// ones it is asked to remove.
type removedTransfers struct {
	heldTransfers
	removed map[string]bool
}

func (r removedTransfers) Remove(taskID string, _ bool) { r.removed[taskID] = true }

// A carried retry whose run fails before handing its link on, as when the
// hoster has no traffic left, still removes the transfer the engine keeps.
func TestRemovingARetryThatNeverHandedItsLinkOnRemovesWhatTheEngineHolds(t *testing.T) {
	eng := removedTransfers{heldTransfers{held: map[string]bool{"t1": true}}, map[string]bool{}}
	ran := make(chan struct{})
	runs := NewRuns(eng, func(string, core.Update) {}, func(context.Context, string, string, int) { close(ran) }, Sleep)
	runs.Download("t1", "https://example.com/file", nil, 1)
	<-ran
	runs.Remove("t1", true)
	if !eng.removed["t1"] {
		t.Error("the engine's kept transfer of t1 was left behind")
	}
}
