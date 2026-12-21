package app

// What the download backend earlier versions ran beside the app left behind:
// tasks routed to it, its program folder in the data directory, and the Java
// runtime the desktop app fetched for it.

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// retiredBackend is the routing id stored tasks of that backend carry.
const retiredBackend = "jd"

// retiredDirs are the folders under the data directory that backend and its
// runtime lived in: the program, the Java runtime and a runtime update that
// was waiting to be swapped in.
var retiredDirs = []string{"jd", "jre", "jre-next"}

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

// removeRetiredDirs deletes retiredDirs from dataDir, and nothing else. They
// can hold hundreds of megabytes that nothing reads.
func removeRetiredDirs(dataDir string) {
	for _, name := range retiredDirs {
		dir := filepath.Join(dataDir, name)
		if _, err := os.Lstat(dir); err != nil {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("could not remove the old folder %s: %v", dir, err)
			continue
		}
		log.Printf("removed the old folder %s", dir)
	}
}
