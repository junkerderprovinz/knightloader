package lockbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

func on(machine string) Options {
	return Options{Machine: func() []string { return []string{machine} }}
}

func open(t *testing.T, dir string, o Options) *Box {
	t.Helper()
	b, err := Open(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newKey(t *testing.T) *appkey.Key {
	t.Helper()
	k, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// memStore is a credential store that lives as long as the test.
type memStore struct {
	key    *appkey.Key
	broken error
}

func (s *memStore) Get() (*appkey.Key, error) { return s.key, s.broken }

func (s *memStore) Set(k *appkey.Key) error {
	if s.broken == nil {
		s.key = k
	}
	return s.broken
}

func TestANewInstallKeepsItsKeyAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	first := open(t, dir, on("board"))
	if first.Locked() || first.Key() == nil {
		t.Fatal("a new install starts without a usable key")
	}
	if got := open(t, dir, on("board")).Key().ID(); got != first.Key().ID() {
		t.Errorf("the second start has key %s, the first had %s", got, first.Key().ID())
	}
}

func TestTheKeyOfTheVariableIsTakenOver(t *testing.T) {
	dir, was := t.TempDir(), newKey(t)
	o := on("board")
	o.Env = was
	if got := open(t, dir, o).Key().ID(); got != was.ID() {
		t.Fatalf("the install runs on key %s, the variable held %s", got, was.ID())
	}
	if got := open(t, dir, on("board")).Key().ID(); got != was.ID() {
		t.Errorf("without the variable the install runs on key %s, not %s", got, was.ID())
	}
}

func TestTheKeyInTheCredentialStoreIsTakenOver(t *testing.T) {
	dir, was := t.TempDir(), newKey(t)
	store := &memStore{key: was}
	if got := open(t, dir, Options{Store: store}).Key().ID(); got != was.ID() {
		t.Fatalf("the install runs on key %s, the store held %s", got, was.ID())
	}
	b := open(t, dir, Options{Store: store})
	if b.Locked() || b.State().Readable || b.Key().ID() != was.ID() {
		t.Error("the store does not open the sealed key by itself")
	}
}

func TestAnUnusableCredentialStoreLeavesTheKeyReadable(t *testing.T) {
	b := open(t, t.TempDir(), Options{Store: &memStore{broken: errors.New("no store")}})
	if b.Locked() || !b.State().Readable {
		t.Errorf("state = %+v, want an open key that lies readable in its file", b.State())
	}
}

func TestAMasterPasswordBecomesTheOnePassword(t *testing.T) {
	dir, was := t.TempDir(), newKey(t)
	if err := masterkey.Wrap(dir, "correct horse", was, time.Minute); err != nil {
		t.Fatal(err)
	}
	b := open(t, dir, on("board"))
	if !b.Locked() || b.Key() != nil {
		t.Fatal("a folder with a master password opens without it")
	}
	if err := b.Unlock("wrong horse"); !errors.Is(err, sealedkey.ErrWrong) {
		t.Fatalf("a wrong password answers %v", err)
	}
	if err := b.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if b.Locked() || b.Key().ID() != was.ID() {
		t.Error("the right password does not open the key it wrapped")
	}
	if masterkey.Exists(dir) {
		t.Error("the old key file is still there")
	}
	if b := open(t, dir, on("board")); b.Locked() || b.Key().ID() != was.ID() {
		t.Error("the next start on the same machine asks for the password again")
	}
	moved := open(t, dir, on("another board"))
	if !moved.Locked() {
		t.Fatal("the folder opens on another machine without the password")
	}
	if err := moved.Unlock("correct horse"); err != nil || moved.Key().ID() != was.ID() {
		t.Errorf("the password does not open the folder on another machine: %v", err)
	}
}

func TestNoNewKeyIsMadeOverFilesSealedWithALostOne(t *testing.T) {
	dir := t.TempDir()
	sealed, err := newKey(t).SealString("sign-in", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, auth.FileName), []byte(sealed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, on("board")); !errors.Is(err, appkey.ErrMissing) {
		t.Fatalf("Open answers %v, want %v", err, appkey.ErrMissing)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); err == nil {
		t.Error("a new key was made all the same")
	}
}
