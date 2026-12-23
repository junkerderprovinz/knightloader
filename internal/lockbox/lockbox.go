// Package lockbox opens the install's key and ties it to the password people
// open the app with. The key lies beside the data, sealed to the machine, so a
// copy of the folder opens only with that password or a recovery code.
package lockbox

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// FileName is the file in the data folder that keeps the sealed key.
const FileName = "key.json"

// AppAccount is the account of a password set in an app without a sign-in,
// the desktop window's.
const AppAccount = "app"

// KeyStore is the operating system's credential store. Get answers nil
// without an error while the store holds no key.
type KeyStore interface {
	Get() (*appkey.Key, error)
	Set(key *appkey.Key) error
}

// Options says what opens the key besides a password.
type Options struct {
	// Env is the key an older install was given in KL_APP_KEY.
	Env *appkey.Key
	// Store keeps the secret that opens the key without a password. Nil leaves
	// that to the machine's identifiers.
	Store KeyStore
	// Machine replaces sealedkey.MachineIDs.
	Machine func() []string
}

// Box is the key of one install.
type Box struct {
	dir  string
	opts Options

	mu sync.Mutex
	// sealed is nil while the key is still wrapped with the master password of
	// an older version, which only that password can move into FileName.
	sealed *sealedkey.Box
}

// Open opens the key in dir. On the first start it takes over the key an
// older version used, or makes one. The box comes back locked where only a
// password or a recovery code opens it.
func Open(dir string, o Options) (*Box, error) {
	b := &Box{dir: dir, opts: o}
	if _, err := os.Stat(b.path()); errors.Is(err, fs.ErrNotExist) && masterkey.Exists(dir) {
		return b, nil
	}
	sealed, err := b.open(nil)
	if err != nil {
		return nil, err
	}
	b.sealed = sealed
	return b, nil
}

func (b *Box) path() string { return filepath.Join(b.dir, FileName) }

// open opens the file, or makes it with adopt or the key of an older version.
func (b *Box) open(adopt *appkey.Key) (*sealedkey.Box, error) {
	o := sealedkey.Options{Path: b.path(), Machine: b.opts.Machine}
	var stored *appkey.Key
	var storeErr error
	if b.opts.Store != nil {
		stored, storeErr = b.opts.Store.Get()
	}
	if _, err := os.Stat(o.Path); errors.Is(err, fs.ErrNotExist) {
		for _, k := range []*appkey.Key{b.opts.Env, stored} {
			if adopt == nil {
				adopt = k
			}
		}
		if adopt == nil && sealedBefore(b.dir) {
			return nil, fmt.Errorf("%s: %w", b.dir, appkey.ErrMissing)
		}
		if adopt != nil {
			o.Adopt = adopt.Bytes()
		}
	} else if err != nil {
		return nil, err
	}
	if b.opts.Store != nil {
		if storeErr == nil && stored == nil {
			if stored, storeErr = appkey.Generate(); storeErr == nil {
				storeErr = b.opts.Store.Set(stored)
			}
		}
		if storeErr != nil {
			log.Printf("encryption key: the credential store cannot be used (%v), so it does not open %s", storeErr, o.Path)
		} else {
			o.Sole = true
			o.Machine = func() []string { return []string{stored.Hex()} }
		}
	}
	return sealedkey.Open(o)
}

// sealedBefore reports whether files in dir are sealed already, which a new
// key could not open.
func sealedBefore(dir string) bool {
	for _, name := range []string{auth.FileName, access.KeyFile} {
		if raw, err := os.ReadFile(filepath.Join(dir, name)); err == nil && appkey.IsSealed(string(raw)) {
			return true
		}
	}
	return false
}

// Locked reports whether the key waits for a password or a recovery code.
func (b *Box) Locked() bool { return b.State().Locked }

// State is what the settings show about the key.
func (b *Box) State() sealedkey.State {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed == nil {
		return sealedkey.State{Locked: true, Recoverable: true}
	}
	return b.sealed.State()
}

// Key is the install's key, and nil while the box is locked.
func (b *Box) Key() *appkey.Key {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed == nil {
		return nil
	}
	raw, err := b.sealed.Key()
	if err != nil {
		return nil
	}
	return appkey.New(raw)
}

// Unlock opens the key with a password or a recovery code. Another secret is
// sealedkey.ErrWrong.
func (b *Box) Unlock(secret string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed == nil {
		return b.takeOverMaster(secret)
	}
	return b.sealed.Unlock(secret)
}

// takeOverMaster moves the key out of the master password's file. That file
// goes last, so a crash on the way leaves one of the two that opens.
func (b *Box) takeOverMaster(password string) error {
	key, err := masterkey.Open(b.dir, password)
	if errors.Is(err, masterkey.ErrWrongPassword) {
		return sealedkey.ErrWrong
	}
	if err != nil {
		return err
	}
	sealed, err := b.open(key)
	if err != nil {
		return err
	}
	if err := sealed.SetPassword(AppAccount, password); err != nil {
		return err
	}
	b.sealed = sealed
	return masterkey.Remove(b.dir)
}
