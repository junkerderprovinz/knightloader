package app

// What a start does with the links a check found offline and the links already
// in the list: a person who pressed Start is asked when the setting says so,
// and a start nobody watches follows the setting, leaving them in the
// collector where it says Ask.

import (
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
)

// offlineAndLive files a collected link a check found gone and one that is
// fine.
func offlineAndLive(t *testing.T, a *App) (dead, live *core.Task) {
	t.Helper()
	dead = putTask(t, a, collectedTask("dead", func(c *core.Task) { c.Online = core.AvailOffline }))
	live = putTask(t, a, collectedTask("live", nil))
	return dead, live
}

// aDuplicate files a finished download and a collected second copy of it.
func aDuplicate(t *testing.T, a *App) (copy *core.Task) {
	t.Helper()
	putTask(t, a, core.Task{
		ID: "finished", URL: "https://host.example/finished", Name: "film.mkv", Size: 1000,
		Loaded: 1000, Status: core.StatusDone, Enabled: true, CreatedAt: time.Now().Add(-time.Hour),
	})
	return putTask(t, a, core.Task{
		ID: "again", URL: "https://mirror.example/again", Name: "film.mkv", Size: 1000,
		Status: core.StatusCollected, Enabled: true, CreatedAt: time.Now(),
	})
}

var (
	canAsk   = confirm.Config{OnDupes: confirm.Ask, OnOffline: confirm.Ask}
	noAnswer = confirm.Config{}
)

func collectedNow(a *App, id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.tasks[id]
	return ok && t.Status == core.StatusCollected
}

func existsNow(a *App, id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.tasks[id]
	return ok
}

func TestAStartThatCanAskMovesNothingUntilTheOfflineLinksAreAnswered(t *testing.T) {
	a := confirmApp(t, confirm.DefaultPolicy, confirm.Ask)
	dead, live := offlineAndLive(t, a)

	res := a.StartTasksByHand(nil, canAsk)

	if res.AskOffline != 1 {
		t.Fatalf("Ask = %d, want the one offline link waiting on an answer", res.AskOffline)
	}
	if res.Others != 1 {
		t.Errorf("Others = %d, want the one live link that starts whatever the answer", res.Others)
	}
	if res.Started != 0 {
		t.Errorf("Started = %d, want nothing started before the answer", res.Started)
	}
	for _, id := range []string{dead.ID, live.ID} {
		if !collectedNow(a, id) {
			t.Errorf("%s left the collector before the question was answered", id)
		}
	}
}

func TestAStartNobodyWatchesLeavesOfflineLinksInTheCollectorUnderAsk(t *testing.T) {
	a := confirmApp(t, confirm.DefaultPolicy, confirm.Ask)
	dead, live := offlineAndLive(t, a)

	res := a.StartTasksByHand(nil, noAnswer)

	if res.AskOffline != 0 {
		t.Errorf("Ask = %d, want no question where nobody can answer it", res.AskOffline)
	}
	if res.Started != 1 || collectedNow(a, live.ID) {
		t.Errorf("Started = %d, want the live link on its way", res.Started)
	}
	if res.OfflineLeft != 1 || !collectedNow(a, dead.ID) {
		t.Errorf("OfflineLeft = %d, want the offline link left in the collector", res.OfflineLeft)
	}
}

func TestMoveThemTooStartsTheOfflineLinksAsWell(t *testing.T) {
	a := confirmApp(t, confirm.DefaultPolicy, confirm.Ask)
	dead, live := offlineAndLive(t, a)

	res := a.StartTasksByHand(nil, confirm.Config{OnOffline: confirm.Include})

	if res.Started != 2 {
		t.Errorf("Started = %d, want both links", res.Started)
	}
	for _, id := range []string{dead.ID, live.ID} {
		if collectedNow(a, id) {
			t.Errorf("%s is still in the collector", id)
		}
	}
}

func TestAnAnswerOverridesTheSetting(t *testing.T) {
	a := confirmApp(t, confirm.DefaultPolicy, confirm.Include)
	dead, _ := offlineAndLive(t, a)

	res := a.StartTasksByHand(nil, confirm.Config{OnOffline: confirm.Exclude})

	if res.OfflineLeft != 1 || !collectedNow(a, dead.ID) {
		t.Errorf("OfflineLeft = %d, want the answer to leave the offline link where it is", res.OfflineLeft)
	}
}

func TestAStartThatCanAskFollowsASettingThatIsNotAsk(t *testing.T) {
	cases := []struct {
		name    string
		setting confirm.Policy
		check   func(t *testing.T, a *App, res StartResult, dead *core.Task)
	}{
		{"move them too", confirm.Include, func(t *testing.T, a *App, res StartResult, dead *core.Task) {
			if res.AskOffline != 0 || collectedNow(a, dead.ID) {
				t.Errorf("Ask = %d, want the offline link started without a question", res.AskOffline)
			}
		}},
		{"leave them", confirm.Exclude, func(t *testing.T, a *App, res StartResult, dead *core.Task) {
			if res.AskOffline != 0 || res.OfflineLeft != 1 || !collectedNow(a, dead.ID) {
				t.Errorf("Ask = %d, OfflineLeft = %d, want the offline link left without a question", res.AskOffline, res.OfflineLeft)
			}
		}},
		{"throw them away", confirm.ExcludeAndRemove, func(t *testing.T, a *App, res StartResult, dead *core.Task) {
			if res.AskOffline != 0 || res.OfflineRemoved != 1 || existsNow(a, dead.ID) {
				t.Errorf("Ask = %d, OfflineRemoved = %d, want the offline link taken out of the list", res.AskOffline, res.OfflineRemoved)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := confirmApp(t, confirm.DefaultPolicy, c.setting)
			dead, _ := offlineAndLive(t, a)
			c.check(t, a, a.StartTasksByHand(nil, canAsk), dead)
		})
	}
}

func TestAStartWithoutOfflineLinksAsksNothing(t *testing.T) {
	a := confirmApp(t, confirm.DefaultPolicy, confirm.Ask)
	live := putTask(t, a, collectedTask("live", nil))

	res := a.StartTasksByHand([]string{live.ID}, canAsk)

	if res.AskOffline != 0 || res.Started != 1 {
		t.Errorf("Ask = %d, Started = %d, want the link started without a question", res.AskOffline, res.Started)
	}
}

// A link switched off is not part of the start, so it is no reason to ask.
func TestADisabledOfflineLinkIsNotAskedAbout(t *testing.T) {
	a := confirmApp(t, confirm.DefaultPolicy, confirm.Ask)
	putTask(t, a, collectedTask("dead", func(c *core.Task) {
		c.Online = core.AvailOffline
		c.Enabled = false
	}))

	res := a.StartTasksByHand(nil, canAsk)

	if res.AskOffline != 0 || res.Disabled != 1 {
		t.Errorf("Ask = %d, Disabled = %d, want the switched-off link counted as disabled and nothing asked", res.AskOffline, res.Disabled)
	}
}

func TestAnUnattendedStartFollowsTheSettingAndKeepsAHalt(t *testing.T) {
	for _, c := range []struct {
		setting   confirm.Policy
		wantMoved bool
	}{
		{confirm.Ask, false},
		{confirm.Include, true},
	} {
		t.Run(string(c.setting), func(t *testing.T) {
			a := confirmApp(t, confirm.DefaultPolicy, c.setting)
			dead, _ := offlineAndLive(t, a)
			a.SetHalted(true)

			res := a.StartTasksUnattended(nil)

			if moved := !collectedNow(a, dead.ID); moved != c.wantMoved {
				t.Errorf("offline link moved = %v, want %v", moved, c.wantMoved)
			}
			if res.Released || !a.Queue().Halted {
				t.Error("the halt was lifted; only a start somebody pressed may do that")
			}
		})
	}
}

// ConfirmTasks has already applied the offline policy, its per-batch answer
// included, when it hands its list to StartTasks.
func TestABatchThatIncludesOfflineLinksStartsThem(t *testing.T) {
	a := confirmApp(t, confirm.DefaultPolicy, confirm.Ask)
	dead, _ := offlineAndLive(t, a)

	a.ConfirmTasks(nil, confirm.Config{OnOffline: confirm.Include}, confirm.TriggerAutoConfirm)

	if collectedNow(a, dead.ID) {
		t.Error("the offline link stayed in the collector although the batch said to include it")
	}
}

func TestAStartThatCanAskAsksAboutDuplicatesAndOfflineLinksAtOnce(t *testing.T) {
	a := confirmApp(t, confirm.Ask, confirm.Ask)
	dead, live := offlineAndLive(t, a)
	again := aDuplicate(t, a)

	res := a.StartTasksByHand(nil, canAsk)

	if res.AskOffline != 1 || res.AskDupes != 1 || res.Others != 1 {
		t.Errorf("answer %+v, want one offline link and one duplicate to ask about and one other", res)
	}
	for _, id := range []string{dead.ID, live.ID, again.ID} {
		if !collectedNow(a, id) {
			t.Errorf("%s left the collector before the question was answered", id)
		}
	}
}

func TestADuplicateStaysWhenTheAnswerLeavesIt(t *testing.T) {
	a := confirmApp(t, confirm.Ask, confirm.Ask)
	again := aDuplicate(t, a)
	live := putTask(t, a, collectedTask("live", nil))

	res := a.StartTasksByHand(nil, confirm.Config{OnDupes: confirm.Exclude})

	if res.DupesLeft != 1 || !collectedNow(a, again.ID) {
		t.Errorf("DupesLeft = %d, want the second copy left in the collector", res.DupesLeft)
	}
	if collectedNow(a, live.ID) {
		t.Error("the live link stayed in the collector")
	}
}

func TestMoveThemTooStartsADuplicate(t *testing.T) {
	a := confirmApp(t, confirm.Ask, confirm.Ask)
	again := aDuplicate(t, a)

	a.StartTasksByHand(nil, confirm.Config{OnDupes: confirm.Include})

	if collectedNow(a, again.ID) {
		t.Error("the second copy stayed in the collector although the answer moved it")
	}
}

func TestAStartNobodyWatchesLeavesDuplicatesInTheCollectorUnderAsk(t *testing.T) {
	a := confirmApp(t, confirm.Ask, confirm.Ask)
	again := aDuplicate(t, a)

	res := a.StartTasksByHand(nil, noAnswer)

	if res.AskDupes != 0 || res.DupesLeft != 1 || !collectedNow(a, again.ID) {
		t.Errorf("answer %+v, want the second copy left without a question", res)
	}
}

// A link that is both gone and a second copy is settled once, under the
// stricter of the two answers.
func TestALinkThatIsBothIsSettledByTheStricterAnswer(t *testing.T) {
	a := confirmApp(t, confirm.Ask, confirm.Ask)
	again := aDuplicate(t, a)
	a.mu.Lock()
	a.tasks[again.ID].Online = core.AvailOffline
	a.mu.Unlock()

	a.StartTasksByHand(nil, confirm.Config{OnDupes: confirm.Include, OnOffline: confirm.Exclude})

	if !collectedNow(a, again.ID) {
		t.Error("the link left the collector although one answer kept it")
	}
}
