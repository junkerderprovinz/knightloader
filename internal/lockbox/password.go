package lockbox

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// Serve lets f follow the passwords from here on, and brings what is on disk
// into the form they call for. Wait waits for that.
func (b *Box) Serve(f Follower) {
	b.mu.Lock()
	b.follower = f
	b.mu.Unlock()
	b.follow()
}

// Wait returns once everything on disk has the form it should have.
func (b *Box) Wait() { b.pending.Wait() }

// follow changes the form of what is on disk in the background, since the
// database of a busy install takes a while.
func (b *Box) follow() {
	b.pending.Go(func() {
		b.working.Lock()
		defer b.working.Unlock()
		b.mu.Lock()
		f, key, on := b.follower, b.key, b.state().Recoverable
		b.mu.Unlock()
		sealed.Use(key, on)
		if f == nil {
			return
		}
		if err := f.Reseal(); err != nil {
			log.Printf("encryption key: some files keep their form until the next start: %v", err)
		}
	})
}

// change runs edit on the key's file and lets what is on disk follow when it
// makes the folder open to a password, or takes the last one away.
func (b *Box) change(edit func() error) (Follower, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.key == nil {
		return nil, sealedkey.ErrLocked
	}
	was := b.state().Recoverable
	release := b.hold()
	err := fsretry.Do(edit)
	release()
	if err != nil {
		return nil, err
	}
	if b.state().Recoverable != was {
		b.follow()
	}
	return b.follower, nil
}

// SetPassword lets the password of account open the key and the next backups.
// It is called with every password somebody sets or signs in with.
func (b *Box) SetPassword(account, password string) error {
	f, err := b.change(func() error { return b.sealed.SetPassword(account, password) })
	if err != nil || f == nil {
		return err
	}
	return f.LockBackups(account, password)
}

// RemovePassword ends that for an account whose password is gone.
func (b *Box) RemovePassword(account string) error {
	f, err := b.change(func() error { return b.sealed.RemovePassword(account) })
	if err != nil || f == nil {
		return err
	}
	return f.UnlockBackups(account)
}

// NewCodes makes the recovery codes anew. Without a password it is
// sealedkey.ErrNoPassword.
func (b *Box) NewCodes() (codes []string, err error) {
	_, err = b.change(func() (err error) {
		codes, err = b.sealed.NewCodes()
		return err
	})
	return codes, err
}

// ChangeAppPassword sets the password of an app without a sign-in, or removes
// it when next is empty. current is the one in force, if there is one, or a
// recovery code in its place.
func (b *Box) ChangeAppPassword(current, next string) error {
	if b.HasPassword(AppAccount) && !b.standsIn(AppAccount, current) {
		return ErrWrongPassword
	}
	if next == "" {
		return b.RemovePassword(AppAccount)
	}
	return b.SetPassword(AppAccount, next)
}

// seals are the parts of the key's file that a person opens it with, as
// sealedkey writes them.
type seals struct {
	Version   int                        `json:"version"`
	Passwords map[string]json.RawMessage `json:"passwords,omitempty"`
	Codes     json.RawMessage            `json:"codes,omitempty"`
}

func (b *Box) seals() (s seals, err error) {
	raw, err := os.ReadFile(b.path())
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}

// Accounts are the accounts whose password opens the key.
func (b *Box) Accounts() []string {
	s, err := b.seals()
	if err != nil {
		return nil
	}
	return slices.Sorted(maps.Keys(s.Passwords))
}

// HasPassword reports whether the password of account opens the key.
func (b *Box) HasPassword(account string) bool {
	s, err := b.seals()
	return err == nil && s.Passwords[account] != nil
}

// Fits reports whether password is the one of account.
func (b *Box) Fits(account, password string) bool {
	s, err := b.seals()
	if err != nil || s.Passwords[account] == nil {
		return false
	}
	return b.opens(seals{Version: s.Version, Passwords: map[string]json.RawMessage{account: s.Passwords[account]}}, password)
}

// standsIn reports whether secret is the password of account or one of the
// recovery codes, for somebody who forgot the password on a machine that
// opens the key by itself. A code used that way stays good.
func (b *Box) standsIn(account, secret string) bool {
	if b.Fits(account, secret) {
		return true
	}
	s, err := b.seals()
	return err == nil && s.Codes != nil && b.opens(seals{Version: s.Version, Codes: s.Codes}, secret)
}

// opens reports whether secret opens s. sealedkey does not say for a key that
// is open, so this tries it on a copy.
func (b *Box) opens(s seals, secret string) bool {
	raw, err := json.Marshal(s)
	if err != nil {
		return false
	}
	box, remove, err := openCopy(b.dir, raw, throwaway)
	if err != nil {
		log.Printf("encryption key: a password could not be checked: %v", err)
		return false
	}
	defer remove()
	return fsretry.Do(func() error { return box.Unlock(secret) }) == nil
}

// openCopy opens a copy of a key's file in a folder of its own in dir, so
// that nothing sealedkey writes reaches the original.
func openCopy(dir string, raw []byte, machine func() []string) (box *sealedkey.Box, remove func(), err error) {
	dir, err = os.MkdirTemp(dir, checkFiles)
	if err != nil {
		return nil, nil, err
	}
	remove = func() { os.RemoveAll(dir) }
	path := filepath.Join(dir, FileName)
	if err = os.WriteFile(path, raw, 0o600); err == nil {
		box, err = sealedkey.Open(sealedkey.Options{Path: path, Machine: machine, Sole: true})
	}
	if err != nil {
		remove()
		return nil, nil, err
	}
	return box, remove, nil
}

// ReadKey is the key of the install in dir, which it leaves as it is, for a
// look at one of its files from beside the running app. ask is called for a
// password or a recovery code where the machine does not open the key. An
// install without a key answers nil.
func ReadKey(dir string, machine func() []string, ask func() (string, error)) (*appkey.Key, error) {
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	box, remove, err := openCopy("", raw, func() []string { return append(machine(), throwaway()...) })
	if err != nil {
		return nil, err
	}
	defer remove()
	if st := box.State(); st.Locked {
		if !st.Recoverable {
			return nil, ErrBoundElsewhere
		}
		secret, err := ask()
		if err != nil {
			return nil, err
		}
		if err := fsretry.Do(func() error { return box.Unlock(secret) }); err != nil {
			return nil, err
		}
	}
	key, err := box.Key()
	if err != nil {
		return nil, err
	}
	return appkey.New(key), nil
}

// AppPassword is the password of an app without a sign-in, for the lock of
// its window.
func (b *Box) AppPassword() masterkey.Password { return appPassword{b} }

type appPassword struct{ box *Box }

func (p appPassword) Set() bool                 { return p.box.HasPassword(AppAccount) }
func (p appPassword) Fits(password string) bool { return p.box.standsIn(AppAccount, password) }
