package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
)

// LockFile is the file in the data directory that keeps what backups are
// locked with. It is not among StateFiles, so no backup carries it and no
// restore replaces it.
const LockFile = "backup-lock.json"

const lockPurpose = "backup-lock"

// OlderPassword stands for an account in the locks of an install that has the
// backup password of version 3.2.0 and no access password yet.
const OlderPassword = "backup"

// ErrOlderPassword is a backup password of version 3.2.0 that does not open
// with the install's key.
var ErrOlderPassword = errors.New("the backup password does not open")

var errLockDamaged = errors.New("it is damaged")

// lockFile is what LockFile holds.
type lockFile struct {
	// Locks holds the lock of every account with a password.
	Locks map[string]PasswordLock `json:"locks,omitempty"`
	// Password is the backup password as version 3.2.0 kept it, sealed with
	// the install's key where there was one.
	Password string `json:"password,omitempty"`
}

// Lock locks backups to the passwords the app itself has. It keeps none of
// them, so the app can lock a backup and not open it.
type Lock struct {
	path string
	key  *appkey.Key
	mu   sync.Mutex
}

// OpenLock is the lock kept in dir, for the install with key.
func OpenLock(dir string, key *appkey.Key) *Lock {
	return &Lock{path: filepath.Join(dir, LockFile), key: key}
}

// On reports whether backups are locked. A file that cannot be read counts,
// since no backup goes out in the clear then.
func (l *Lock) On() bool {
	locks, err := l.Locks()
	return err != nil && !errors.Is(err, ErrOlderPassword) || len(locks) > 0
}

// Locks are the locks of the next backup, none while there is no password.
func (l *Lock) Locks() ([]PasswordLock, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := l.read()
	if err != nil {
		return nil, err
	}
	var locks []PasswordLock
	for _, account := range slices.Sorted(maps.Keys(f.Locks)) {
		locks = append(locks, f.Locks[account])
	}
	return locks, nil
}

// Set locks the next backups to password as well, in place of the last one of
// account and of a backup password from version 3.2.0.
func (l *Lock) Set(account, password string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := l.read()
	// Neither file can lock anything, and a password in hand replaces it.
	if errors.Is(err, ErrOlderPassword) || errors.Is(err, errLockDamaged) {
		f, err = lockFile{}, nil
	}
	if err != nil {
		return err
	}
	if have, ok := f.Locks[account]; ok && have.Fits(password) {
		return nil
	}
	lock, err := NewPasswordLock(password)
	if err != nil {
		return err
	}
	if f.Locks == nil {
		f.Locks = map[string]PasswordLock{}
	}
	delete(f.Locks, OlderPassword)
	f.Locks[account] = lock
	return l.write(f)
}

// Remove takes away the lock of an account whose password is gone.
func (l *Lock) Remove(account string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := l.read()
	if errors.Is(err, ErrOlderPassword) && account == OlderPassword {
		return l.write(lockFile{})
	}
	if err != nil {
		return err
	}
	if _, ok := f.Locks[account]; !ok {
		return nil
	}
	delete(f.Locks, account)
	return l.write(f)
}

// Fits reports whether password is the last one Set for account, as any is
// while there is none.
func (l *Lock) Fits(account, password string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := l.read()
	have, ok := f.Locks[account]
	return err == nil && (!ok || have.Fits(password))
}

// read turns the password of version 3.2.0 into a lock on the way. The caller
// holds mu.
func (l *Lock) read() (lockFile, error) {
	var f lockFile
	body, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, fmt.Errorf("could not read %s: %w", l.path, err)
	}
	if err := json.Unmarshal(body, &f); err != nil {
		return lockFile{}, fmt.Errorf("could not read %s: %w: %w", l.path, errLockDamaged, err)
	}
	if f.Password == "" {
		return f, nil
	}
	password := f.Password
	if appkey.IsSealed(password) {
		if password, err = l.key.OpenString(lockPurpose, password); err != nil {
			return lockFile{}, fmt.Errorf("%w: %s: %w", ErrOlderPassword, l.path, err)
		}
	}
	lock, err := NewPasswordLock(password)
	if err != nil {
		return lockFile{}, err
	}
	f = lockFile{Locks: map[string]PasswordLock{OlderPassword: lock}}
	return f, l.write(f)
}

func (l *Lock) write(f lockFile) error {
	if len(f.Locks) == 0 {
		if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("could not unlock the backups: %w", err)
		}
		return nil
	}
	body, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := fsretry.Replace(l.path, append(body, '\n'), 0o600); err != nil {
		return fmt.Errorf("could not write %s: %w", l.path, err)
	}
	return nil
}
