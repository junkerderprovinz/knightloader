// Package lockbox opens the install's key and ties it to the passwords people
// open the app with. While there is one, everything the app keeps on disk is
// encrypted and its backups are locked. Without one it lies there readable,
// since nobody could open it on another machine.
package lockbox

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// FileName is the file in the data folder that keeps the sealed key.
const FileName = "key.json"

// AppAccount is the account of a password set in an app without a sign-in,
// the desktop window's.
const AppAccount = "app"

var (
	// ErrWrongPassword is a password that is not the one in force.
	ErrWrongPassword = errors.New("this is not the password in force")
	// ErrBoundElsewhere is a key without a password, met on another machine or
	// without the credential store entry it was sealed with.
	ErrBoundElsewhere = errors.New("without a password it opens only on the computer it was made on")
)

// KeyStore is the operating system's credential store. Get answers nil
// without an error while the store holds no key.
type KeyStore interface {
	Get() (*appkey.Key, error)
	Set(key *appkey.Key) error
}

// Options says what opens the key besides a password.
type Options struct {
	// Env is the KL_APP_KEY of an older install, whose key is taken over.
	Env string
	// Store keeps the secret that opens the key without a password. Nil leaves
	// that to the machine's identifiers.
	Store KeyStore
	// Machine replaces sealedkey.MachineIDs.
	Machine func() []string
}

// Follower is what has to follow a change of the passwords.
type Follower interface {
	// Reseal brings what is kept on disk into the form sealed.On asks for.
	Reseal() error
	// LockBackups locks the next backups with the password of account as well.
	LockBackups(account, password string) error
	// UnlockBackups ends that.
	UnlockBackups(account string) error
}

// Box is the key of one install.
type Box struct {
	dir  string
	opts Options

	mu sync.Mutex
	// sealed is nil while the key is still wrapped with the master password of
	// an older version, which only that password can move into FileName.
	sealed *sealedkey.Box
	// key is set once the key is open and known to be the one of this folder.
	key      *appkey.Key
	follower Follower

	// working keeps one change of form from starting inside another.
	working sync.Mutex
	pending sync.WaitGroup
}

// Open opens the key in dir. On the first start it takes over the key an
// older version used, or makes one. The box comes back locked where only a
// password or a recovery code opens it. An error leaves every file as it was.
func Open(dir string, o Options) (*Box, error) {
	b := &Box{dir: dir, opts: o}
	defer b.hold()()
	if err := b.clearLeftovers(); err != nil {
		return nil, err
	}
	made, err := exists(b.path())
	if err != nil {
		return nil, err
	}
	older := masterkey.Exists(dir)
	if older && !made {
		return b, nil
	}
	err = b.load()
	if older && errors.Is(err, ErrBoundElsewhere) {
		// The master password still opens the key.
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	switch {
	case !older || b.key == nil:
	case masterkey.Belongs(dir, b.key) && !b.state().Recoverable:
		// The older version set its password after this file was made.
		b.sealed, b.key = nil, nil
	default:
		if err := b.dropMaster(); err != nil {
			return nil, err
		}
	}
	b.use()
	return b, nil
}

func (b *Box) path() string { return filepath.Join(b.dir, FileName) }

func exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// hold keeps other processes off the key's file until release. sealedkey
// writes the file whole but leaves it to the app that two starts do not both
// make it.
func (b *Box) hold() (release func()) {
	f, err := os.OpenFile(b.path()+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err == nil {
		if err = lockFile(f); err == nil {
			return func() { f.Close() }
		}
		f.Close()
	}
	// Some network shares cannot lock, and a start there is better than none.
	log.Printf("encryption key: %s cannot be locked against a second start: %v", b.path(), err)
	return func() {}
}

const (
	newSuffix  = ".new"
	checkFiles = ".key-check-*"
)

// clearLeftovers removes what a crash left of a file being written, which may
// hold the key in the clear.
func (b *Box) clearLeftovers() error {
	for _, pattern := range []string{".key-*", FileName + newSuffix} {
		left, err := filepath.Glob(filepath.Join(b.dir, pattern))
		if err != nil {
			return err
		}
		for _, path := range left {
			if err := os.RemoveAll(path); err != nil {
				return fmt.Errorf("remove what an interrupted start left: %w", err)
			}
		}
	}
	return nil
}

// load opens the key's file, or makes it with the key of an older version or
// a new one.
func (b *Box) load() error {
	made, err := exists(b.path())
	if err != nil {
		return err
	}
	stored, storeErr := b.stored()
	o := sealedkey.Options{Path: b.path(), Machine: b.opts.Machine}
	if !made {
		adopt, err := b.earlier(stored, storeErr)
		if err != nil {
			return err
		}
		if adopt != nil {
			o.Adopt = adopt.Bytes()
		}
	}
	if b.opts.Store != nil && storeErr == nil && stored == nil {
		if made {
			// Without a secret nothing is written, so an entry that comes back
			// into the store still opens the file.
			o := o
			o.Machine, o.Sole = func() []string { return nil }, true
			if _, err := openFile(o); err != nil {
				return err
			}
		}
		if stored, storeErr = appkey.Generate(); storeErr == nil {
			storeErr = b.opts.Store.Set(stored)
		}
		if storeErr == nil && !made && o.Adopt == nil {
			// The version before opens the folder with what the store holds.
			o.Adopt = stored.Bytes()
		}
	}
	if storeErr != nil {
		log.Printf("encryption key: the credential store cannot be used, so it does not open %s: %v", o.Path, storeErr)
	} else if b.opts.Store != nil {
		o.Machine, o.Sole = func() []string { return []string{stored.Hex()} }, true
	}
	box, err := openFile(o)
	if err != nil {
		return errors.Join(err, storeErr)
	}
	b.sealed = box
	if err := b.check(); err != nil || b.key == nil {
		return err
	}
	b.compareEnv(!made)
	return nil
}

func (b *Box) stored() (*appkey.Key, error) {
	if b.opts.Store == nil {
		return nil, nil
	}
	return b.opts.Store.Get()
}

// openFile is sealedkey.Open for a file that somebody can still open.
func openFile(o sealedkey.Options) (box *sealedkey.Box, err error) {
	err = fsretry.Do(func() error {
		box, err = sealedkey.Open(o)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("the encryption key in %s cannot be read, put the file back from a copy of the folder: %w", o.Path, err)
	}
	if st := box.State(); st.Locked && !st.Recoverable {
		return nil, fmt.Errorf("the encryption key in %s is locked: %w", o.Path, ErrBoundElsewhere)
	}
	return box, nil
}

// earlier is the key an older version ran with, nil for a new install. Files
// that are sealed already have to open with it, since they would be lost
// beside a new one.
func (b *Box) earlier(stored *appkey.Key, storeErr error) (*appkey.Key, error) {
	var env *appkey.Key
	if strings.TrimSpace(b.opts.Env) != "" {
		var err error
		if env, err = appkey.Parse(b.opts.Env); err != nil {
			return nil, err
		}
	}
	var refused error
	for _, k := range []*appkey.Key{env, stored} {
		if k == nil {
			continue
		}
		if err := b.belongs(k); err != nil {
			refused = errors.Join(refused, err)
			continue
		}
		return k, nil
	}
	if refused != nil {
		return nil, refused
	}
	if name, err := sealedBefore(b.dir); err != nil {
		return nil, err
	} else if name != "" {
		return nil, errors.Join(fmt.Errorf("%s cannot be read, put %s of the same folder back beside it or start once with the %s it was sealed with: %w",
			filepath.Join(b.dir, name), FileName, appkey.EnvVar, appkey.ErrMissing), storeErr)
	}
	return nil, nil
}

// sealedFiles are small files that tell which key a folder belongs to.
var sealedFiles = []struct{ name, purpose string }{
	{auth.FileName, auth.SealPurpose},
	{access.KeyFile, access.KeyPurpose},
	{accounts.KeyringName, accounts.KeyringPurpose},
}

// belongs is an error when key opens none of the sealed files in the folder. One
// that does not open beside others that do is damaged or was brought in from
// elsewhere, which the package it belongs to reports.
func (b *Box) belongs(key *appkey.Key) error {
	refused := ""
	for _, f := range sealedFiles {
		raw, err := os.ReadFile(filepath.Join(b.dir, f.name))
		if errors.Is(err, fs.ErrNotExist) || err == nil && !appkey.IsSealed(string(raw)) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := key.OpenString(f.purpose, string(raw)); err == nil {
			return nil
		}
		refused = f.name
	}
	if refused == "" {
		return nil
	}
	return fmt.Errorf("%s: %w", filepath.Join(b.dir, refused), appkey.ErrWrongKey)
}

// sealedBefore is the name of a file in dir that is sealed already, or "".
func sealedBefore(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		head, err := readHead(filepath.Join(dir, e.Name()))
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(head, "kl-sealed") ||
			filepath.Ext(e.Name()) == ".db" && head != "" && head != sqliteHead {
			return e.Name(), nil
		}
	}
	return "", nil
}

// sqliteHead starts every database that is not encrypted.
const sqliteHead = "SQLite format 3\x00"

func readHead(path string) (string, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, len(sqliteHead))
	n, err := f.Read(head)
	if n == 0 && err != nil {
		return "", nil
	}
	return string(head[:n]), nil
}

// check takes the opened key into use once it is known to belong to the
// folder. A box that is still locked passes.
func (b *Box) check() error {
	raw, err := b.sealed.Key()
	if errors.Is(err, sealedkey.ErrLocked) {
		return nil
	}
	if err != nil {
		return err
	}
	key := appkey.New(raw)
	if err := b.belongs(key); err != nil {
		return fmt.Errorf("%s holds another key than the one this folder is sealed with. Put the %s of the same folder back: %w",
			b.path(), FileName, err)
	}
	b.key = key
	return nil
}

// compareEnv says what became of KL_APP_KEY. first is set at the start that
// made the key's file.
func (b *Box) compareEnv(first bool) {
	if strings.TrimSpace(b.opts.Env) == "" {
		return
	}
	env, err := appkey.Parse(b.opts.Env)
	switch {
	case err != nil || env.ID() != b.key.ID():
		log.Printf("encryption key: %s holds another key than %s, which is the one in use. Remove the variable", appkey.EnvVar, b.path())
	case first:
		log.Printf("encryption key: took the key of %s over into %s, so the variable can be removed", appkey.EnvVar, b.path())
	default:
		log.Printf("encryption key: %s is not needed, since the key lies in %s. Remove the variable", appkey.EnvVar, b.path())
	}
}

// dropMaster removes the master password's file of an older version once its
// key is safe in FileName. Another key's file stays.
func (b *Box) dropMaster() error {
	if !masterkey.Belongs(b.dir, b.key) {
		log.Printf("encryption key: %s wraps another key than %s and is left alone", filepath.Join(b.dir, masterkey.FileName), b.path())
		return nil
	}
	return masterkey.Remove(b.dir)
}

func (b *Box) use() { sealed.Use(b.key, b.key != nil && b.sealed.State().Recoverable) }

// Locked reports whether the key waits for a password or a recovery code.
func (b *Box) Locked() bool { return b.State().Locked }

// State is what the settings show about the key.
func (b *Box) State() sealedkey.State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state()
}

func (b *Box) state() sealedkey.State {
	if b.sealed == nil {
		return sealedkey.State{Locked: true, Recoverable: true}
	}
	st := b.sealed.State()
	st.Locked = b.key == nil
	return st
}

// Key is the install's key, and nil while the box is locked.
func (b *Box) Key() *appkey.Key {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.key
}

// Unlock opens the key with a password or a recovery code. Another secret is
// sealedkey.ErrWrong.
func (b *Box) Unlock(secret string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.key != nil {
		return nil
	}
	defer b.hold()()
	if b.sealed == nil {
		if err := b.takeOverMaster(secret); err != nil {
			return err
		}
	} else {
		if err := b.unseal(secret); err != nil {
			return err
		}
		if masterkey.Exists(b.dir) {
			if err := b.dropMaster(); err != nil {
				log.Printf("encryption key: %v", err)
			}
		}
	}
	b.use()
	return nil
}

func (b *Box) unseal(secret string) error {
	if err := fsretry.Do(func() error { return b.sealed.Unlock(secret) }); err != nil {
		return err
	}
	if err := b.check(); err != nil {
		return err
	}
	b.compareEnv(false)
	return nil
}

// takeOverMaster moves the key out of the master password's file. The new
// file is whole before it gets its name and the old one goes last, so the
// password opens the folder wherever a crash falls.
func (b *Box) takeOverMaster(password string) error {
	key, err := masterkey.Open(b.dir, password)
	if errors.Is(err, masterkey.ErrWrongPassword) {
		return sealedkey.ErrWrong
	}
	if err != nil {
		return err
	}
	if err := b.belongs(key); err != nil {
		return err
	}
	made, err := openFile(sealedkey.Options{Path: b.path() + newSuffix, Machine: throwaway, Sole: true, Adopt: key.Bytes()})
	if err != nil {
		return err
	}
	if err := fsretry.Do(func() error { return made.SetPassword(AppAccount, password) }); err != nil {
		return err
	}
	if err := fsretry.Rename(b.path()+newSuffix, b.path()); err != nil {
		return err
	}
	if err := b.load(); err != nil {
		return err
	}
	if err := b.unseal(password); err != nil {
		return err
	}
	return masterkey.Remove(b.dir)
}

// throwaway is a machine nobody comes back to, so only a password opens what
// is sealed to it.
func throwaway() []string { return []string{rand.Text()} }
