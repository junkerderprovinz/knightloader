package app

// What the download backend earlier versions ran beside the app left behind:
// tasks routed to it, and its program folder in the data directory.

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

const (
	// retiredBackend is the routing id stored tasks of that backend carry.
	retiredBackend = "jd"
	// retiredBackendDir is the folder under the data directory it lived in.
	retiredBackendDir = "jd"
)

// failRetiredBackend takes a stored task off the retired backend and reports
// whether it changed. A collected link only loses the backend it was staged
// for, an unfinished download fails with the reason so a retry routes it
// afresh, and a finished one stays as it is.
func failRetiredBackend(t *core.Task) bool {
	if t.Resolver != retiredBackend {
		return false
	}
	switch t.Status {
	case core.StatusDone, core.StatusExtracting:
		return false
	case core.StatusCollected:
		t.Resolver = ""
		t.Mode = core.ModeUnknown
		return true
	}
	t.Resolver = ""
	t.Mode = core.ModeUnknown
	t.Status = core.StatusError
	t.Speed = 0
	t.Loaded = 0
	t.NextTry = time.Time{}
	t.SetError("the backend this download was on has been retired; retry it to send it to a debrid service that carries the hoster", core.CodeBackendRetired, nil)
	return true
}

// removeRetiredBackendDir deletes the retired backend's program folder from
// dataDir, and nothing else. It can hold hundreds of megabytes that nothing
// reads any more.
func removeRetiredBackendDir(dataDir string) {
	dir := filepath.Join(dataDir, retiredBackendDir)
	if _, err := os.Lstat(dir); err != nil {
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		log.Printf("could not remove the old backend folder %s: %v", dir, err)
		return
	}
	log.Printf("removed the old backend folder %s", dir)
}
