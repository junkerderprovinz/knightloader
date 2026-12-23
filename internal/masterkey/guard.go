package masterkey

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Password is the one password of the app, which the window lock checks.
type Password interface {
	// Set reports whether there is one.
	Set() bool
	// Fits reports whether password is the one.
	Fits(password string) bool
}

// MaxLockAfter bounds the idle time an owner can choose.
const MaxLockAfter = 24 * time.Hour

// idleCheck is how often Run looks at the idle time.
const idleCheck = 10 * time.Second

// Guard is the lock of the desktop window: whether it is locked and how long
// it may stay idle.
type Guard struct {
	dir      string
	password Password
	now      func() time.Time

	mu        sync.Mutex
	locked    bool
	lockAfter time.Duration
	last      time.Time
	changed   []func(locked bool)
}

// NewGuard is the lock of a window that is open, with the idle time stored in
// dir.
func NewGuard(dir string, p Password) *Guard {
	return &Guard{dir: dir, password: p, now: time.Now, last: time.Now(), lockAfter: LockAfter(dir)}
}

// OnChange calls f whenever the window locks or unlocks.
func (g *Guard) OnChange(f func(locked bool)) {
	g.mu.Lock()
	g.changed = append(g.changed, f)
	g.mu.Unlock()
}

func (g *Guard) setLocked(locked bool) {
	g.mu.Lock()
	if g.locked == locked {
		g.mu.Unlock()
		return
	}
	g.locked = locked
	g.last = g.now()
	changed := append([]func(bool){}, g.changed...)
	g.mu.Unlock()
	for _, f := range changed {
		f(locked)
	}
}

// PasswordSet reports whether there is a password to unlock the window with.
func (g *Guard) PasswordSet() bool { return g.password.Set() }

// Locked reports whether the window is locked.
func (g *Guard) Locked() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.locked
}

// LockAfter is how long the window may stay idle; zero never locks.
func (g *Guard) LockAfter() time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lockAfter
}

// Lock locks the window. Without a password there is nothing to unlock it
// with, so it stays open.
func (g *Guard) Lock() {
	if g.password.Set() {
		g.setLocked(true)
	}
}

// Open unlocks the window for somebody who proved elsewhere to know the
// password.
func (g *Guard) Open() { g.setLocked(false) }

// Touch notes that somebody used the window.
func (g *Guard) Touch() {
	g.mu.Lock()
	g.last = g.now()
	g.mu.Unlock()
}

// Unlock checks password and unlocks the window.
func (g *Guard) Unlock(password string) error {
	if !g.password.Fits(password) {
		return ErrWrongPassword
	}
	g.setLocked(false)
	return nil
}

// SetLockAfter sets how long the window may stay idle; zero never locks.
func (g *Guard) SetLockAfter(d time.Duration) error {
	if d < 0 || d > MaxLockAfter {
		return errors.New("the idle time is out of range")
	}
	d = d.Truncate(time.Minute)
	if err := SetLockAfter(g.dir, d); err != nil {
		return err
	}
	g.mu.Lock()
	g.lockAfter = d
	g.mu.Unlock()
	return nil
}

// Run locks the window once it has been idle for the chosen time, until ctx
// ends.
func (g *Guard) Run(ctx context.Context) {
	t := time.NewTicker(idleCheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			g.lockIfIdle()
		}
	}
}

func (g *Guard) lockIfIdle() {
	g.mu.Lock()
	idle := !g.locked && g.lockAfter > 0 && g.now().Sub(g.last) >= g.lockAfter
	g.mu.Unlock()
	if idle {
		g.Lock()
	}
}
