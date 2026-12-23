package backup

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/dbimage"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

// installFiles belong to the install and not to what a backup holds.
var installFiles = []string{"key.json", LockFile}

// sealInstall seals the database and the settings in dir with key, as an
// install with a password has them, and puts its own files beside them.
func sealInstall(t *testing.T, dir string, key *appkey.Key) {
	t.Helper()
	path := filepath.Join(dir, dbEntry)
	image, err := dbimage.Read(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	sealed.Use(key, true)
	t.Cleanup(func() { sealed.Use(nil, false) })
	if err := image.WriteTo(path); err != nil {
		t.Fatal(err)
	}
	if err := sealed.Rewrite(filepath.Join(dir, settingsEntry)); err != nil {
		t.Fatal(err)
	}
	for _, name := range installFiles {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"of":"this install"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// liveStore opens the database in dir in the form it has.
func liveStore(t *testing.T, dir string, key *appkey.Key) *store.Store {
	t.Helper()
	db, err := dbimage.OpenFile(filepath.Join(dir, dbEntry), key)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.OpenDB(db.DB)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UseKey(key); err != nil {
		t.Fatal(err)
	}
	return s
}

func assertEncrypted(t *testing.T, dir string, want bool) {
	t.Helper()
	if got, err := dbimage.Encrypted(filepath.Join(dir, dbEntry)); err != nil || got != want {
		t.Errorf("the restored database is encrypted: %v, %v; want %v", got, err, want)
	}
}

// readable lists the files under dir that hold text as it is.
func readable(t *testing.T, dir, text string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if bytes.Contains(b, []byte(text)) {
			found = append(found, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

const privateLink = "https://host.example/private-link.bin"

// sourceWithLink is the archive of an instance with one task.
func sourceWithLink(t *testing.T) []byte {
	t.Helper()
	source, _ := liveInstance(t, "source-key", "source-password")
	saveTask(t, source, &core.Task{ID: "x", URL: privateLink, Name: "file.bin", CreatedAt: time.Now()})
	return archiveOfInstance(t, source)
}

func newInstallKey(t *testing.T) *appkey.Key {
	t.Helper()
	key, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestARestoreOntoASealedInstallNeverLeavesItsLinksReadable(t *testing.T) {
	archive := sourceWithLink(t)
	target, _ := liveInstance(t, "target-key", "target-password")
	key := newInstallKey(t)
	sealInstall(t, target, key)

	// Without a temporary folder, a copy made there would fail the restore.
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, filepath.Join(target, "missing"))
	}
	if _, err := Stage(target, archive, "v1.2.3", key); err != nil {
		t.Fatal(err)
	}
	if found := readable(t, target, privateLink); len(found) != 0 {
		t.Errorf("staged, the link is readable in %v", found)
	}
	looked := false
	rename := renameFile
	renameFile = func(from, to string) error {
		if !looked {
			looked = true
			if found := readable(t, target, privateLink); len(found) != 0 {
				t.Errorf("while the restore is made ready, the link is readable in %v", found)
			}
		}
		return rename(from, to)
	}
	t.Cleanup(func() { renameFile = rename })
	if applied, _, err := ApplyPending(target, key); err != nil || !applied {
		t.Fatalf("ApplyPending = %v, %v", applied, err)
	}
	if found := readable(t, target, privateLink); !looked || len(found) != 0 {
		t.Errorf("restored, the link is readable in %v", found)
	}

	assertEncrypted(t, target, true)
	s := liveStore(t, target, key)
	defer s.Close()
	if all, err := s.All(); err != nil || len(all) != 1 || all[0].URL != privateLink {
		t.Errorf("the restored store holds %+v, %v", all, err)
	}
	for _, name := range installFiles {
		if b, err := os.ReadFile(filepath.Join(target, name)); err != nil || !bytes.Contains(b, []byte("this install")) {
			t.Errorf("the install's %s became %q, %v", name, b, err)
		}
	}
}

func TestARestoreOntoAReadableInstallLeavesItReadable(t *testing.T) {
	archive := sourceWithLink(t)
	target, _ := liveInstance(t, "target-key", "")
	key := newInstallKey(t)
	if _, err := Stage(target, archive, "v1.2.3", key); err != nil {
		t.Fatal(err)
	}
	if applied, _, err := ApplyPending(target, key); err != nil || !applied {
		t.Fatalf("ApplyPending = %v, %v", applied, err)
	}
	assertEncrypted(t, target, false)
}

func TestABackupWithoutSecretsKeepsThoseOfASealedInstall(t *testing.T) {
	key := newInstallKey(t)
	target := targetWithSecrets(t)
	s := liveStore(t, target, key)
	if _, err := s.AddPasskey(store.Passkey{ID: "current", CredentialID: []byte{1}, PublicKey: []byte{7}}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	archive := archiveWithoutSecrets(t, nil)
	sealInstall(t, target, key)

	if _, err := Stage(target, archive, "v1.2.3", key); err != nil {
		t.Fatal(err)
	}
	if applied, _, err := ApplyPending(target, key); err != nil || !applied {
		t.Fatalf("ApplyPending = %v, %v", applied, err)
	}
	assertEncrypted(t, target, true)
	s = liveStore(t, target, key)
	defer s.Close()
	if all, err := s.All(); err != nil || len(all) != 1 || all[0].Password != "archive-secret" {
		t.Errorf("the task came back as %+v, %v", all, err)
	}
	if keys, err := s.ListPasskeys(); err != nil || len(keys) != 1 || keys[0].ID != "current" {
		t.Errorf("the passkeys came back as %+v, %v", keys, err)
	}
	if ok, err := auth.HasPassword(target, key); err != nil || !ok {
		t.Errorf("the install lost its login: %v, %v", ok, err)
	}
}

func TestAStagedRestoreSurvivesACrashOnASealedInstall(t *testing.T) {
	archive := sourceWithLink(t)
	target, _ := liveInstance(t, "target-key", "target-password")
	key := newInstallKey(t)
	sealInstall(t, target, key)
	before := readAll(t, target)
	if _, err := Stage(target, archive, "v1.2.3", key); err != nil {
		t.Fatal(err)
	}

	// The disk goes away for good halfway, so nothing is put back either.
	rename := renameFile
	t.Cleanup(func() { renameFile = rename })
	moved := 0
	renameFile = func(from, to string) error {
		if moved++; moved > 6 {
			return errors.New("the disk went away")
		}
		return rename(from, to)
	}
	if applied, _, err := ApplyPending(target, key); err == nil || applied {
		t.Fatalf("ApplyPending = %v, %v with a disk that went away", applied, err)
	}
	renameFile = rename

	if applied, _, err := ApplyPending(target, key); err != nil || !applied {
		t.Fatalf("the next start's ApplyPending = %v, %v", applied, err)
	}
	s := liveStore(t, target, key)
	defer s.Close()
	if all, err := s.All(); err != nil || len(all) != 1 || all[0].URL != privateLink {
		t.Errorf("the restored store holds %+v, %v", all, err)
	}
	for _, name := range installFiles {
		if b, _ := os.ReadFile(filepath.Join(target, name)); !bytes.Equal(b, before[name]) {
			t.Errorf("the install's %s changed", name)
		}
	}
}

func TestAStartClearsWhatACrashedRestoreLeft(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{stagingDirName, readyDirName} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "signin.key"), []byte("a key"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if applied, _, err := ApplyPending(dir, nil); applied || err != nil {
		t.Fatalf("ApplyPending = %v, %v", applied, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("the start left %v", entries)
	}
}

func TestNoBackupCarriesTheInstallsKey(t *testing.T) {
	for _, name := range append([]string{"master-key.json"}, installFiles...) {
		if slices.Contains(StateFiles, name) {
			t.Errorf("a backup carries %s, and a restore replaces it", name)
		}
	}
}
