package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// opens reports which of passwords open an archive locked with l.
func opens(t *testing.T, l *Lock, passwords ...string) []string {
	t.Helper()
	locks, err := l.Locks()
	if err != nil {
		t.Fatal(err)
	}
	archive := []byte("PK")
	locked, err := LockArchive(archive, locks, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, password := range passwords {
		if got, err := Open(locked, password); err == nil && bytes.Equal(got, archive) {
			out = append(out, password)
		} else if !errors.Is(err, ErrLockPassword) {
			t.Errorf("%q opens it as %q, %v", password, got, err)
		}
	}
	return out
}

func mustSet(t *testing.T, l *Lock, account, password string) {
	t.Helper()
	if err := l.Set(account, password); err != nil {
		t.Fatal(err)
	}
}

func lockFileOf(t *testing.T, dir string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, LockFile))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBackupsAreLockedToThePasswordsInForce(t *testing.T) {
	dir := t.TempDir()
	l := OpenLock(dir, nil)
	if locks, err := l.Locks(); l.On() || len(locks) != 0 || err != nil {
		t.Errorf("a new install locks its backups: %v, %v", locks, err)
	}
	mustSet(t, l, "owner", "first")
	mustSet(t, l, "owner", "second")
	mustSet(t, l, "app", "mine")
	l = OpenLock(dir, nil)
	if got := opens(t, l, "first", "second", "mine"); !l.On() || !slices.Equal(got, []string{"second", "mine"}) {
		t.Errorf("a backup opens with %q", got)
	}
	if !l.Fits("owner", "second") || l.Fits("owner", "first") || l.Fits("app", "second") || !l.Fits("nobody", "any") {
		t.Error("Fits does not tell the password in force from another")
	}
	for _, account := range []string{"owner", "app", "app"} {
		if err := l.Remove(account); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, LockFile)); l.On() || !os.IsNotExist(err) {
		t.Errorf("without any password: on %v, file %v", l.On(), err)
	}
}

func TestTheLockHoldsNoPassword(t *testing.T) {
	dir := t.TempDir()
	mustSet(t, OpenLock(dir, nil), "owner", "open sesame")
	raw := lockFileOf(t, dir)
	if bytes.Contains(raw, []byte("open sesame")) || bytes.Contains(raw, []byte("SECRET")) {
		t.Errorf("the file gives the password or its key away: %s", raw)
	}
	if info, err := os.Stat(filepath.Join(dir, LockFile)); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the file is %v, %v", info, err)
	}
	if slices.Contains(StateFiles, LockFile) {
		t.Error("the lock is one of the files a backup carries")
	}
}

func TestSigningInWithTheSamePasswordKeepsTheLock(t *testing.T) {
	dir := t.TempDir()
	mustSet(t, OpenLock(dir, nil), "owner", "open sesame")
	before := lockFileOf(t, dir)
	mustSet(t, OpenLock(dir, nil), "owner", "open sesame")
	if !bytes.Equal(before, lockFileOf(t, dir)) {
		t.Error("the lock was made anew")
	}
}

// olderLock writes the file of version 3.2.0 with password, sealed with key
// unless that is nil.
func olderLock(t *testing.T, dir, password string, key *appkey.Key) {
	t.Helper()
	if key != nil {
		var err error
		if password, err = key.SealString(lockPurpose, password); err != nil {
			t.Fatal(err)
		}
	}
	body, _ := json.Marshal(map[string]string{"password": password})
	if err := os.WriteFile(filepath.Join(dir, LockFile), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheOlderBackupPasswordLocksUntilThereIsAnAccessPassword(t *testing.T) {
	key, _ := appkey.Generate()
	for name, sealedWith := range map[string]*appkey.Key{"sealed": key, "in the clear": nil} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			olderLock(t, dir, "open sesame", sealedWith)
			l := OpenLock(dir, key)
			if got := opens(t, l, "open sesame", "mine"); !l.On() || !slices.Equal(got, []string{"open sesame"}) {
				t.Errorf("on %v, a backup opens with %q", l.On(), got)
			}
			if raw := lockFileOf(t, dir); bytes.Contains(raw, []byte("password")) {
				t.Errorf("the older password is still kept: %s", raw)
			}
			mustSet(t, l, "owner", "mine")
			if got := opens(t, l, "open sesame", "mine"); !slices.Equal(got, []string{"mine"}) {
				t.Errorf("with an access password a backup opens with %q", got)
			}
		})
	}
}

func TestAnOlderBackupPasswordThatDoesNotOpenIsToldApart(t *testing.T) {
	key, _ := appkey.Generate()
	other, _ := appkey.Generate()
	for name, mend := range map[string]func(l *Lock) error{
		"an access password replaces it": func(l *Lock) error { return l.Set("owner", "mine") },
		"it can be removed":              func(l *Lock) error { return l.Remove(OlderPassword) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			olderLock(t, dir, "open sesame", other)
			l := OpenLock(dir, key)
			if _, err := l.Locks(); !errors.Is(err, ErrOlderPassword) || l.On() {
				t.Errorf("Locks = %v, on %v", err, l.On())
			}
			if err := mend(l); err != nil {
				t.Fatal(err)
			}
			if _, err := l.Locks(); err != nil {
				t.Errorf("afterwards Locks = %v", err)
			}
		})
	}
}

func TestADamagedLockLeavesNoBackupInTheClear(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, LockFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := OpenLock(dir, nil)
	if _, err := l.Locks(); err == nil || errors.Is(err, ErrOlderPassword) || !l.On() {
		t.Errorf("Locks = %v, on %v", err, l.On())
	}
	mustSet(t, l, "owner", "mine")
	if got := opens(t, l, "mine"); len(got) != 1 {
		t.Error("a password in hand does not mend the lock")
	}
}

func TestTheLockFileFollowsTheFormInUse(t *testing.T) {
	dir := t.TempDir()
	key := newInstallKey(t)
	sealed.Use(key, true)
	t.Cleanup(func() { sealed.Use(nil, false) })
	l := OpenLock(dir, key)
	mustSet(t, l, "anna", "first")
	if bytes.Contains(lockFileOf(t, dir), []byte("anna")) {
		t.Error("the lock names the account in the clear")
	}
	if got := opens(t, l, "first", "second"); !slices.Equal(got, []string{"first"}) {
		t.Errorf("the backup opens with %v", got)
	}
	sealed.Use(nil, false)
	if _, err := l.Locks(); !l.On() || !errors.Is(err, sealed.ErrLocked) {
		t.Errorf("without the key the backups count as unlocked: %v", err)
	}
}
