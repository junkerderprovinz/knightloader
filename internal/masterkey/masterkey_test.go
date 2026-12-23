package masterkey

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

// onePassword is an app with this password, or without one.
type onePassword string

func (p onePassword) Set() bool                 { return p != "" }
func (p onePassword) Fits(password string) bool { return password == string(p) }

func newKey(t *testing.T) *appkey.Key {
	t.Helper()
	k, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTheWrappedKeyOpensWithItsPasswordOnly(t *testing.T) {
	dir, key := t.TempDir(), newKey(t)
	if err := Wrap(dir, "correct horse", key, DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	got, err := Open(dir, "correct horse")
	if err != nil || got.Hex() != key.Hex() {
		t.Fatalf("Open = %v; want the wrapped key", err)
	}
	if _, err := Open(dir, "correct hors"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a wrong password gave %v; want ErrWrongPassword", err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, FileName))
	if bytes.Contains(b, []byte(key.Hex())) {
		t.Fatal("the key file holds the key readable")
	}
}

func TestAKeyFileWithAnAbsurdCostIsRefusedBeforeDeriving(t *testing.T) {
	dir := t.TempDir()
	if err := Wrap(dir, "correct horse", newKey(t), DefaultLockAfter); err != nil {
		t.Fatal(err)
	}
	s, err := read(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Memory = 64 << 20
	if err := writeJSON(filepath.Join(dir, FileName), s); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, "correct horse"); !errors.Is(err, ErrDamaged) {
		t.Fatalf("Open = %v; want ErrDamaged", err)
	}
}

func TestTheIdleTimeOutlivesTheKeyFileItLayIn(t *testing.T) {
	dir := t.TempDir()
	if err := Wrap(dir, "correct horse", newKey(t), 15*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir); err != nil {
		t.Fatal(err)
	}
	if Exists(dir) {
		t.Fatal("the key file is still there")
	}
	if got := LockAfter(dir); got != 15*time.Minute {
		t.Fatalf("the idle time is %s, want 15 minutes", got)
	}
}

func TestTheWindowLocksWhenIdleAndOpensWithThePassword(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	g := NewGuard(dir, onePassword("long enough"))
	g.now = func() time.Time { return now }
	g.Touch()
	if err := g.SetLockAfter(15 * time.Minute); err != nil {
		t.Fatal(err)
	}
	var seen []bool
	g.OnChange(func(locked bool) { seen = append(seen, locked) })
	now = now.Add(14 * time.Minute)
	g.lockIfIdle()
	g.Touch()
	now = now.Add(14 * time.Minute)
	g.lockIfIdle()
	if g.Locked() {
		t.Fatal("the window locked while in use")
	}
	now = now.Add(time.Minute)
	g.lockIfIdle()
	if !g.Locked() {
		t.Fatal("the window stayed open after 15 idle minutes")
	}
	if err := g.Unlock("nope nope"); !errors.Is(err, ErrWrongPassword) || !g.Locked() {
		t.Fatal("a wrong password unlocked the window")
	}
	if err := g.Unlock("long enough"); err != nil || g.Locked() {
		t.Fatalf("the right password did not unlock: %v", err)
	}
	if len(seen) != 2 || !seen[0] || seen[1] {
		t.Fatalf("changes = %v; want lock, then unlock", seen)
	}
	if err := g.SetLockAfter(0); err != nil {
		t.Fatal(err)
	}
	now = now.Add(48 * time.Hour)
	g.lockIfIdle()
	if g.Locked() || LockAfter(dir) != 0 {
		t.Fatal("never locking did not hold")
	}
}

func TestAWindowWithoutAPasswordDoesNotLock(t *testing.T) {
	g := NewGuard(t.TempDir(), onePassword(""))
	g.Lock()
	if g.Locked() {
		t.Fatal("the window locked with nothing to unlock it with")
	}
}

func TestTheWindowStaysOpenWhenIdleUntilAnIdleTimeIsPicked(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	g := NewGuard(t.TempDir(), onePassword("long enough"))
	g.now = func() time.Time { return now }
	g.Touch()
	now = now.Add(48 * time.Hour)
	g.lockIfIdle()
	if g.Locked() {
		t.Fatal("the window locked when idle although no idle time was picked")
	}
}
