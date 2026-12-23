package app

import (
	"context"
	"errors"
	"log"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// NewWithBox opens the app in dataDir with the key in box, which is open, and
// keeps the form of its files in step with the passwords.
func NewWithBox(dataDir string, box *lockbox.Box) (*App, error) {
	a, err := NewWithKey(dataDir, box.Key())
	if err != nil {
		return nil, err
	}
	a.Box = box
	// A restored backup may have brought a sign-in without a password. One with
	// a password takes the place of the ones before when somebody signs in, so
	// the folder stays encrypted until then.
	if has, err := a.Store.SignInHasPassword(); err != nil {
		return nil, errors.Join(err, a.Close())
	} else if !has {
		a.dropPasswordsBut(lockbox.AppAccount)
	}
	box.Serve(a)
	return a, nil
}

// passwordUsed lets a password somebody set or signed in with open the key.
func (a *App) passwordUsed(account, password string) {
	if a.Box == nil {
		return
	}
	if err := a.Box.SetPassword(account, password); err != nil {
		log.Printf("encryption key: the password of this sign-in does not open it: %v", err)
		return
	}
	keep := []string{account}
	if buildinfo.Deployment == "desktop" {
		keep = append(keep, lockbox.AppAccount)
	}
	a.dropPasswordsBut(keep...)
}

// dropPasswordsBut takes the key away from every password whose account has
// none in the sign-in, except keep. Such a one is left by a restored backup or
// by the desktop app in a folder that moved to a server, and nobody could
// change it there.
func (a *App) dropPasswordsBut(keep ...string) {
	for _, account := range a.Box.Accounts() {
		if slices.Contains(keep, account) {
			continue
		}
		if err := a.passwordGone(context.Background(), account); err != nil {
			log.Printf("encryption key: the password of an account without one still opens it: %v", err)
		}
	}
}

// passwordGone takes the key and the backups away from the password of
// account, unless the account has one again.
func (a *App) passwordGone(ctx context.Context, account string) error {
	if a.Box == nil {
		return nil
	}
	acc, err := a.SignIn.Account(ctx, account)
	if err != nil && !errors.Is(err, signin.ErrNotFound) {
		return err
	}
	if acc.Password {
		return nil
	}
	return a.Box.RemovePassword(account)
}

// Reseal brings the files of the data folder into the form sealed.On asks for.
func (a *App) Reseal() error {
	if !sealed.On() {
		return nil
	}
	return appkey.RemoveCopies(a.DataDir)
}

// LockBackups locks the next backups with the password of account.
func (a *App) LockBackups(_, password string) error { return a.BackupLock.Set(password) }

// UnlockBackups ends that once no account has a password.
func (a *App) UnlockBackups(string) error {
	if a.Box.State().Recoverable {
		return nil
	}
	return a.BackupLock.Set("")
}
