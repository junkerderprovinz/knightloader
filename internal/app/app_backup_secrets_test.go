package app

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/core"
)

// secretsOfAnInstance are the secrets withSecrets stores that an archive
// holds as they are. The account is sealed with the credential key, which
// comes along in accounts.KeyringName.
var secretsOfAnInstance = []string{"router-password", "archive-password"}

// withSecrets gives a an account, a router password and a task with a
// password.
func withSecrets(t *testing.T, a *App) {
	t.Helper()
	if err := a.Accounts.SetCredential("torbox", "", accounts.Credential{APIKey: "torbox-api-key"}); err != nil {
		t.Fatal(err)
	}
	cfg := a.Settings.Get()
	cfg.Reconnect.Password = "router-password"
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Save(&core.Task{ID: "t1", Name: "set.rar", Password: "archive-password", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

// holds reports whether any entry of archive holds secret, read past the
// zip's compression.
func holds(t *testing.T, archive []byte, secret string) bool {
	t.Helper()
	for _, f := range zipEntries(t, archive) {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(secret)) {
			return true
		}
	}
	return false
}

func zipEntries(t *testing.T, archive []byte) []*zip.File {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	return zr.File
}

// carriesAccounts reports whether archive carries the credential store.
func carriesAccounts(t *testing.T, archive []byte) bool {
	t.Helper()
	return slices.ContainsFunc(zipEntries(t, archive), func(f *zip.File) bool {
		return f.Name == accounts.KeyringName || f.Name == "accounts.json"
	})
}

func newestBackup(t *testing.T, st AutoBackupState) []byte {
	t.Helper()
	if len(st.Files) == 0 {
		t.Fatalf("no automatic backup was written: %+v", st.Last)
	}
	raw, err := os.ReadFile(filepath.Join(st.Dir, st.Files[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestWithoutAPasswordTheAutomaticBackupLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]bool{"without an app key": false, "with an app key": true} {
		t.Run(name, func(t *testing.T) {
			a := backupApp(t, t.TempDir(), 1, 7)
			if key {
				a.AppKey = newKey(t)
			}
			withSecrets(t, a)

			st := sweepBackup(t, a)
			if st.Locked || !strings.HasSuffix(st.Files[0].Name, "-without-passwords.zip") {
				t.Fatalf("the backup is %v, locked %v", fileNames(st.Files), st.Locked)
			}
			raw := newestBackup(t, st)
			for _, secret := range secretsOfAnInstance {
				if holds(t, raw, secret) {
					t.Errorf("the backup holds %q", secret)
				}
			}
			if carriesAccounts(t, raw) {
				t.Error("the backup carries the stored accounts")
			}
			if _, err := backup.Stage(t.TempDir(), raw, buildinfo.Version, nil); err != nil {
				t.Errorf("a restore refuses the backup: %v", err)
			}
		})
	}
}

func TestWithAPasswordTheAutomaticBackupIsLocked(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)
	a.AppKey = newKey(t)
	withSecrets(t, a)
	lockBackups(t, a, "open sesame")

	st := sweepBackup(t, a)
	if !st.Locked || !strings.HasSuffix(st.Files[0].Name, "-locked.age") {
		t.Fatalf("the backup is %v, locked %v", fileNames(st.Files), st.Locked)
	}
	raw := newestBackup(t, st)
	if _, err := backup.Open(raw, ""); err == nil {
		t.Fatal("the backup opens without the password")
	}
	archive, err := backup.Open(raw, "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secretsOfAnInstance {
		if !holds(t, archive, secret) {
			t.Errorf("the locked backup does not carry %q", secret)
		}
	}
	if !carriesAccounts(t, archive) {
		t.Error("the locked backup does not carry the stored accounts")
	}
	if _, err := backup.Stage(t.TempDir(), archive, buildinfo.Version, nil); err != nil {
		t.Errorf("a restore refuses the backup: %v", err)
	}

	if err := a.BackupLock.Remove(access.Owner); err != nil {
		t.Fatal(err)
	}
	if a.AutoBackupState().Locked {
		t.Error("the backups stay locked after the password was removed")
	}
}

// writeOlderLock gives dir the backup password version 3.2.0 kept, sealed with
// key.
func writeOlderLock(t *testing.T, dir string, key *appkey.Key, password string) {
	t.Helper()
	sealed, err := key.SealString("backup-lock", password)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"password":"` + sealed + `"}`)
	if err := os.WriteFile(filepath.Join(dir, backup.LockFile), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheBackupPasswordOfTheVersionBeforeGoesOnLocking(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := backupApp(t, dir, 1, 7)
	key := newKey(t)
	a.AppKey, a.BackupLock = key, backup.OpenLock(dir, key)
	withSecrets(t, a)
	writeOlderLock(t, dir, key, "open sesame")

	archive, err := backup.Open(newestBackup(t, sweepBackup(t, a)), "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	if !holds(t, archive, "router-password") {
		t.Error("the locked backup does not carry the router password")
	}
}

// Such an install has no access password, so its backups go without the
// secrets and say why, rather than stop.
func TestAnOlderBackupPasswordThatDoesNotOpenLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := backupApp(t, dir, 1, 7)
	withSecrets(t, a)
	writeOlderLock(t, dir, newKey(t), "open sesame")

	st := sweepBackup(t, a)
	if st.Last == nil || st.Last.Error != "" || st.Last.SecretsLeftOut == "" {
		t.Fatalf("the run reads %+v", st.Last)
	}
	if !strings.HasSuffix(st.Files[0].Name, "-without-passwords.zip") {
		t.Errorf("the backup is %v", fileNames(st.Files))
	}
	if holds(t, newestBackup(t, st), "router-password") {
		t.Error("the backup holds the router password in the clear")
	}
}

func TestTheFirstPasswordLocksTheBackupsAlreadyThere(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := backupApp(t, dir, 1, 7)
	if st := sweepBackup(t, a); !strings.HasSuffix(st.Files[0].Name, "-without-passwords.zip") {
		t.Fatalf("without a password the backup is %v", fileNames(st.Files))
	}
	if err := a.LockBackups(access.Owner, "open sesame"); err != nil {
		t.Fatal(err)
	}
	a.Close()
	st := a.AutoBackupState()
	if len(st.Files) != 1 || !strings.HasSuffix(st.Files[0].Name, "-locked.age") {
		t.Fatalf("with one the backup is %v", fileNames(st.Files))
	}
	if _, err := backup.Open(newestBackup(t, st), "open sesame"); err != nil {
		t.Error(err)
	}
}

func TestABackupThatCannotBeLockedIsNotWritten(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := backupApp(t, dir, 1, 7)
	if err := os.WriteFile(filepath.Join(dir, backup.LockFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := sweepBackup(t, a)
	if len(st.Files) != 0 || st.Last == nil || st.Last.Error == "" {
		t.Errorf("wrote %v, the run reads %+v", fileNames(st.Files), st.Last)
	}
}

func TestTheFortressExportIsLockedWithThePassword(t *testing.T) {
	t.Parallel()
	a, _ := newImportApp(t)
	withSecrets(t, a)

	plain := readExport(t, a)
	if holds(t, plain, "router-password") {
		t.Error("the export without a password holds the router password")
	}

	lockBackups(t, a, "open sesame")
	locked := readExport(t, a)
	archive, err := backup.Open(locked, "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	if !holds(t, archive, "router-password") {
		t.Error("the locked export does not carry the router password")
	}
}

func TestALockedExportComesBackToItsOwnInstallAlone(t *testing.T) {
	t.Parallel()
	source, dir := newImportApp(t)
	source.AppKey = newKey(t)
	lockBackups(t, source, "open sesame")
	locked := readExport(t, source)
	// The password in force when the backup comes back is another one.
	lockBackups(t, source, "changed since")

	other, otherDir := newImportApp(t)
	other.AppKey = newKey(t)
	lockBackups(t, other, "open sesame")
	err := other.FortressImport(context.Background(), vault, bytes.NewReader(locked), int64(len(locked)))
	if refusalCode(err) != "backup_locked" || restoreWaits(t, otherDir) {
		t.Errorf("another install: FortressImport = %v, staged %v", err, restoreWaits(t, otherDir))
	}
	if err := source.FortressImport(context.Background(), vault, bytes.NewReader(locked), int64(len(locked))); err != nil {
		t.Fatal(err)
	}
	if !restoreWaits(t, dir) {
		t.Error("the backup is not staged")
	}
}

func TestTheRestoreCheckKnowsWhatTheInstanceKeeps(t *testing.T) {
	t.Parallel()
	a, _ := newImportApp(t)
	live, err := a.RestoreLive()
	if err != nil {
		t.Fatal(err)
	}
	if live.Accounts || live.Password || len(live.TaskPasswords) != 0 {
		t.Errorf("a fresh instance keeps %+v", live)
	}
	withSecrets(t, a)
	if live, err = a.RestoreLive(); err != nil {
		t.Fatal(err)
	}
	if !live.Accounts || len(live.TaskPasswords) != 1 || live.Settings.Reconnect.Password != "router-password" {
		t.Errorf("the instance keeps %+v", live)
	}
}

// withoutCredentials keeps the stored passwords out of a's backups and
// exports.
func withoutCredentials(t *testing.T, a *App) {
	t.Helper()
	cfg := a.Settings.Get()
	cfg.BackupCredentials = false
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestWithoutCredentialsTheLockedBackupLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)
	a.AppKey = newKey(t)
	withSecrets(t, a)
	withoutCredentials(t, a)
	lockBackups(t, a, "open sesame")

	st := sweepBackup(t, a)
	if !strings.HasSuffix(st.Files[0].Name, "-locked.age") {
		t.Fatalf("the backup is %v", fileNames(st.Files))
	}
	if st.Last == nil || st.Last.SecretsLeftOut != "" {
		t.Errorf("a backup left without the secrets by choice reads %+v", st.Last)
	}
	archive, err := backup.Open(newestBackup(t, st), "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secretsOfAnInstance {
		if holds(t, archive, secret) {
			t.Errorf("the backup holds %q", secret)
		}
	}
	if carriesAccounts(t, archive) {
		t.Error("the backup carries the stored accounts")
	}
	report, err := backup.Check(archive, buildinfo.Version, backup.Live{})
	if err != nil || !report.WithoutSecrets {
		t.Errorf("Check = %+v, %v; want a backup without the secrets", report, err)
	}
}

func TestWithoutCredentialsTheFortressExportLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	a, _ := newImportApp(t)
	withSecrets(t, a)
	withoutCredentials(t, a)
	lockBackups(t, a, "open sesame")
	archive, err := backup.Open(readExport(t, a), "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	if holds(t, archive, "router-password") {
		t.Error("the export holds the router password")
	}
}
