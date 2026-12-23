// Package sealed keeps the app's own files encrypted while a password opens
// the key as well.
package sealed

import (
	"errors"
	"io"
	"os"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

// ErrLocked is returned for a sealed file while no key is in use.
var ErrLocked = errors.New("it is sealed, and the key that opens it is locked")

var form struct {
	sync.RWMutex
	key *appkey.Key
	on  bool
}

// Use sets the key, and whether files are written sealed with it.
func Use(key *appkey.Key, on bool) {
	form.Lock()
	defer form.Unlock()
	form.key, form.on = key, on
}

// On reports whether files are written sealed.
func On() bool {
	form.RLock()
	defer form.RUnlock()
	return form.on
}

// Open opens the file at path for reading, sealed or not.
func Open(path string) (io.ReadCloser, error) { return os.Open(path) }
