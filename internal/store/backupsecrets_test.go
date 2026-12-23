package store

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/dbimage"
)

// snapshotOf is a copy of s in memory, as a backup takes it.
func snapshotOf(t *testing.T, s *Store) *dbimage.Image {
	t.Helper()
	path := filepath.Join(t.TempDir(), "snapshot.db")
	if err := s.BackupTo(path); err != nil {
		t.Fatal(err)
	}
	image, err := dbimage.Read(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { image.Close() })
	return image
}

func TestASnapshotWithoutSecretsHoldsNone(t *testing.T) {
	dir := t.TempDir()
	key := newKey(t)
	live := openAt(t, filepath.Join(dir, "live.db"), key)
	defer live.Close()
	for _, task := range []*core.Task{withPasswords("a"), {ID: "b", Name: "plain.bin", CreatedAt: time.Now()}} {
		if err := live.Save(task); err != nil {
			t.Fatal(err)
		}
	}
	if err := signInStore(t, live).Apply(context.Background(), signin.Doc{Kind: "account", ID: "owner", Data: []byte(`{"id":"owner","password":"owner-hash"}`)}); err != nil {
		t.Fatal(err)
	}
	snapshot := snapshotOf(t, live)
	if err := OpenPasswordsIn(snapshot.DB, key); err != nil {
		t.Fatal(err)
	}

	tasks, err := StripSecretsIn(snapshot.DB)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tasks, []string{"a"}) {
		t.Errorf("the tasks that lost a password are %v, want [a]", tasks)
	}
	raw, err := snapshot.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{archivePassword, downloadPassword, "owner-hash"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("the snapshot still holds %q", secret)
		}
	}
	stripped, err := OpenDB(snapshot.DB)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := stripped.SignInHasPassword(); err != nil || ok {
		t.Errorf("the snapshot keeps the sign-in: %v, %v", ok, err)
	}
	if all, _ := stripped.All(); len(all) != 2 {
		t.Errorf("the snapshot has %d tasks, want both", len(all))
	}
	if ok, err := live.SignInHasPassword(); err != nil || !ok {
		t.Error("stripping the snapshot took the live sign-in")
	}
	if p, d := stored(t, live, "a"); p == "" || d == "" {
		t.Error("stripping the snapshot took the live passwords")
	}
}

func TestARestoreKeepsTheTaskPasswordsTheInstanceHas(t *testing.T) {
	dir := t.TempDir()
	key := newKey(t)
	live := openAt(t, filepath.Join(dir, "live.db"), key)
	for _, task := range []*core.Task{withPasswords("a"), withPasswords("b")} {
		if err := live.Save(task); err != nil {
			t.Fatal(err)
		}
	}
	if ids, err := live.TasksWithPasswords(); err != nil || !slices.Equal(ids, []string{"a", "b"}) {
		t.Errorf("TasksWithPasswords = %v, %v", ids, err)
	}
	defer live.Close()

	restored := openAt(t, filepath.Join(dir, "restored.db"), key)
	defer restored.Close()
	for _, task := range []*core.Task{
		{ID: "a", Name: "file.rar", CreatedAt: time.Now()},
		{ID: "b", Name: "file.rar", CreatedAt: time.Now(), Password: "from the backup"},
		{ID: "c", Name: "new.rar", CreatedAt: time.Now()},
	} {
		if err := restored.Save(task); err != nil {
			t.Fatal(err)
		}
	}
	if err := restored.KeepPasswordsFrom(live.DB()); err != nil {
		t.Fatal(err)
	}
	got := map[string]*core.Task{}
	all, _ := restored.All()
	for _, task := range all {
		got[task.ID] = task
	}
	if got["a"].Password != archivePassword || got["a"].DownloadPassword != downloadPassword {
		t.Errorf("task a came back with %q and %q", got["a"].Password, got["a"].DownloadPassword)
	}
	if got["b"].Password != "from the backup" {
		t.Errorf("a password the backup brought became %q", got["b"].Password)
	}
	if got["c"].Password != "" {
		t.Errorf("a task the instance never had got %q", got["c"].Password)
	}
}

func TestASnapshotWithoutSecretsKeepsTheLinksButNotTheirLogins(t *testing.T) {
	dir := t.TempDir()
	live := openAt(t, filepath.Join(dir, "live.db"), newKey(t))
	defer live.Close()
	const login = "https://member:link-login-secret@host.example/file.bin?tp=tracker-passkey"
	task := &core.Task{ID: "a", URL: login, Name: login, Source: login, Status: core.StatusDone, CreatedAt: time.Now()}
	if err := live.Save(task); err != nil {
		t.Fatal(err)
	}
	snapshot := snapshotOf(t, live)
	if _, err := StripSecretsIn(snapshot.DB); err != nil {
		t.Fatal(err)
	}
	raw, err := snapshot.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("link-login-secret")) {
		t.Error("the snapshot still holds the login of a link")
	}
	stripped, err := OpenDB(snapshot.DB)
	if err != nil {
		t.Fatal(err)
	}
	got, err := stripped.All()
	if err != nil || len(got) != 1 {
		t.Fatalf("the snapshot has %d tasks, %v", len(got), err)
	}
	const want = "https://host.example/file.bin?tp=tracker-passkey"
	if got[0].URL != want || got[0].Source != want || got[0].Name != want {
		t.Errorf("the task reads %q, %q, %q, want %q for each", got[0].URL, got[0].Source, got[0].Name, want)
	}
	if history, err := stripped.History(10); err != nil || len(history) != 1 || history[0].URL != want {
		t.Errorf("the history reads %+v, %v, want one entry at %q", history, err, want)
	}
}
