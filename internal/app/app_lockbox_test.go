package app

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/logring"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

func openBoxed(t *testing.T, dir, machine string) (*App, *lockbox.Box) {
	t.Helper()
	box, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{machine} }})
	if err != nil {
		t.Fatal(err)
	}
	// The form is one for the whole process, so the next test would inherit it.
	t.Cleanup(func() {
		box.Wait()
		sealed.Use(nil, false)
	})
	a, err := NewWithBox(dir, box)
	if err != nil {
		t.Fatal(err)
	}
	return a, box
}

// fits reports whether password is the one of an account in box.
func fits(box *lockbox.Box, password string) bool {
	return slices.ContainsFunc(box.Accounts(), func(account string) bool { return box.Fits(account, password) })
}

func databaseReadable(t *testing.T, dir string) bool {
	t.Helper()
	held, err := os.ReadFile(filepath.Join(dir, databaseFile))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.HasPrefix(held, []byte("SQLite format 3"))
}

func TestThePasswordOfTheSignInOpensTheFolderOnAnotherMachine(t *testing.T) {
	dir := t.TempDir()
	a, _ := openBoxed(t, dir, "board")
	setPassword(t, a, "correct-horse")
	a.Box.Wait()
	if !sealed.On() || !a.BackupLock.On() {
		t.Error("the files and the backups do not follow the password")
	}
	if databaseReadable(t, dir) {
		t.Error("the database stays readable with a password")
	}
	if copies, _ := filepath.Glob(filepath.Join(dir, appkey.CopiesPrefix+"*")); len(copies) != 0 {
		t.Errorf("readable copies stay beside the encrypted files: %v", copies)
	}
	a.Close()

	moved, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{"another board"} }})
	if err != nil {
		t.Fatal(err)
	}
	if !moved.Locked() {
		t.Fatal("the folder opens on another machine without the password")
	}
	if err := moved.Unlock("correct-horse"); err != nil {
		t.Fatal(err)
	}
	b, err := NewWithBox(dir, moved)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if !signsIn(b, "correct-horse") {
		t.Error("the password does not sign in on the other machine")
	}
}

func TestRemovingThePasswordLeavesTheFolderReadable(t *testing.T) {
	dir := t.TempDir()
	a, box := openBoxed(t, dir, "board")
	defer a.Close()
	a.OnSignInEnded(func(context.Context, string, signin.Ending) error { return nil })
	session := setPassword(t, a, "correct-horse")
	box.Wait()
	if w := kitCall(a, http.MethodDelete, "me/password", session, map[string]string{"current": "correct-horse"}); w.Code/100 != 2 {
		t.Fatalf("removing the password = %d %s", w.Code, w.Body)
	}
	box.Wait()
	if box.State().Recoverable || sealed.On() || a.BackupLock.On() {
		t.Errorf("without a password: %+v, sealed %v, backups locked %v", box.State(), sealed.On(), a.BackupLock.On())
	}
	if !databaseReadable(t, dir) {
		t.Error("the database stays encrypted without a password")
	}
}

func TestFilesLogsAndTheDatabaseFollowThePassword(t *testing.T) {
	dir := t.TempDir()
	disarm(t)
	a, box := openBoxed(t, dir, "board")
	defer a.Close()
	a.OnSignInEnded(func(context.Context, string, signin.Ending) error { return nil })
	a.applyLogFile(settings.LogFile{Enabled: true, MaxMB: 1, Keep: 1})
	s := a.Settings.Get()
	s.LogFile.Enabled = true
	s.Reconnect.Username = "holiday"
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Save(&core.Task{ID: "t1", Name: "holiday.mkv"}); err != nil {
		t.Fatal(err)
	}
	log.Print("downloading holiday.mkv")
	box.Wait()
	putFile(t, dir, appkey.CopiesPrefix+"one/"+settings.FileName, "holiday")
	readable := func() []string {
		names := naming(heldIn(t, dir), "holiday")
		if databaseReadable(t, dir) {
			names = append(names, databaseFile)
		}
		return names
	}
	kept := []string{settings.FileName, "logs/" + logring.Name, databaseFile}
	inClear := func(when string) {
		t.Helper()
		names := readable()
		for _, name := range kept {
			if !slices.Contains(names, name) {
				t.Errorf("%s, %s is not readable", when, name)
			}
		}
	}

	inClear("before a password")
	session := setPassword(t, a, "correct-horse")
	box.Wait()
	if left := readable(); len(left) != 0 {
		t.Errorf("with a password these are readable: %v", left)
	}
	if w := kitCall(a, http.MethodDelete, "me/password", session, map[string]string{"current": "correct-horse"}); w.Code/100 != 2 {
		t.Fatalf("removing the password = %d %s", w.Code, w.Body)
	}
	box.Wait()
	inClear("after the last password went")
}

func TestAChangedPasswordReplacesTheOneBefore(t *testing.T) {
	a, box := openBoxed(t, t.TempDir(), "board")
	defer a.Close()
	session := setPassword(t, a, "correct-horse")
	if w := kitCall(a, http.MethodPut, "me/password", session, map[string]string{"current": "correct-horse", "next": "battery-staple"}); w.Code != http.StatusOK {
		t.Fatalf("changing the password = %d %s", w.Code, w.Body)
	}
	if fits(box, "correct-horse") || !fits(box, "battery-staple") {
		t.Error("the key opens with the old password, or not with the new one")
	}
}

func TestTheAccessPasswordLocksTheBackups(t *testing.T) {
	a, box := openBoxed(t, t.TempDir(), "board")
	defer a.Close()
	a.OnSignInEnded(func(context.Context, string, signin.Ending) error { return nil })
	made := func() []byte {
		t.Helper()
		parts, err := a.PrepareBackup()
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := a.WriteBackup(&out, parts); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	opens := func(archive []byte, password string) bool {
		_, err := backup.Open(archive, password)
		return err == nil
	}

	session := setPassword(t, a, "correct-horse")
	first := made()
	if !backup.IsLocked(first) || !opens(first, "correct-horse") || opens(first, "battery-staple") {
		t.Error("the password of the sign-in is not the one of the backup")
	}
	if w := kitCall(a, http.MethodPut, "me/password", session, map[string]string{"current": "correct-horse", "next": "battery-staple"}); w.Code != http.StatusOK {
		t.Fatalf("changing the password = %d %s", w.Code, w.Body)
	}
	if next := made(); !opens(next, "battery-staple") || opens(next, "correct-horse") {
		t.Error("the backup does not follow a changed password")
	}
	if err := box.ChangeAppPassword("", "of the window"); err != nil {
		t.Fatal(err)
	}
	if !opens(made(), "of the window") {
		t.Error("the password of the desktop window does not open the backup")
	}
	if err := box.ChangeAppPassword("of the window", ""); err != nil {
		t.Fatal(err)
	}
	if last := made(); opens(last, "of the window") || !opens(last, "battery-staple") {
		t.Error("a password that is gone still opens the backup, or took the other one along")
	}
}

func TestAPasswordARestoreTookAwayNoLongerOpensTheKey(t *testing.T) {
	dir := t.TempDir()
	a, box := openBoxed(t, dir, "board")
	a.Close()
	if err := box.SetPassword("an account before", "from before the restore"); err != nil {
		t.Fatal(err)
	}
	b, box := openBoxed(t, dir, "board")
	defer b.Close()
	if box.State().Recoverable || b.BackupLock.On() {
		t.Error("a password the sign-in does not know still opens the folder, or locks the backups")
	}
}

func TestARestoredSignInTakesTheKeyOverWithTheNextSignIn(t *testing.T) {
	dir := t.TempDir()
	a, box := openBoxed(t, dir, "board")
	setPassword(t, a, "correct-horse")
	a.Close()
	for _, account := range box.Accounts() {
		if err := box.SetPassword("an account before", "from before the restore"); err != nil {
			t.Fatal(err)
		}
		if err := box.RemovePassword(account); err != nil {
			t.Fatal(err)
		}
	}
	b, box := openBoxed(t, dir, "board")
	defer b.Close()
	if !box.State().Recoverable {
		t.Fatal("the folder is left readable until somebody signs in")
	}
	if !signsIn(b, "correct-horse") {
		t.Fatal("the password does not sign in")
	}
	if !fits(box, "correct-horse") || fits(box, "from before the restore") {
		t.Error("the password before still opens the key, or the one of the sign-in does not")
	}
}

func TestADesktopsPasswordGoesOnceTheServerHasOne(t *testing.T) {
	dir := t.TempDir()
	box, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{"board"} }})
	if err != nil {
		t.Fatal(err)
	}
	if err := box.SetPassword(lockbox.AppAccount, "of the window"); err != nil {
		t.Fatal(err)
	}
	a, box := openBoxed(t, dir, "board")
	defer a.Close()
	if !box.HasPassword(lockbox.AppAccount) {
		t.Fatal("the desktop's password is gone before the server has one")
	}
	setPassword(t, a, "correct-horse")
	if box.HasPassword(lockbox.AppAccount) || !fits(box, "correct-horse") {
		t.Error("the server keeps a password nobody can change there")
	}
}

func TestAStartWithoutTheKeysPasswordDoesNotLeaveCopies(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, access.KeyFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	sealed.Use(nil, true)
	defer sealed.Use(nil, false)
	key, _ := appkey.Generate()
	if err := keepCopiesBeforeSealing(dir, key); err != nil {
		t.Fatal(err)
	}
	if copies, _ := filepath.Glob(filepath.Join(dir, appkey.CopiesPrefix+"*")); len(copies) != 0 {
		t.Error("readable copies were made beside files that are encrypted")
	}
}
