package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite" // the driver 3.2.0 wrote its databases with

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
	"github.com/junkerderprovinz/parleyport/kit/signin/sqlstore"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

func sealWith(t *testing.T, key *appkey.Key, on bool) {
	t.Helper()
	t.Cleanup(func() { sealed.Use(nil, false) })
	sealed.Use(key, on)
}

func formKey(b byte) *appkey.Key { return appkey.New(bytes.Repeat([]byte{b}, 32)) }

// writtenBy320 makes a database as 3.2.0 leaves it, with its driver and its
// rollback journal, whose task passwords are sealed one by one.
func writtenBy320(t *testing.T, path string, key *appkey.Key) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(db, migrations); err != nil {
		t.Fatal(err)
	}
	if err := createTables(db, tables); err != nil {
		t.Fatal(err)
	}
	if err := openFeedSeen(db); err != nil {
		t.Fatal(err)
	}
	password, err := key.SealString(sealPurpose, "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		sqlstore.Schema(SignInTable),
		`INSERT INTO signin_docs VALUES ('account', 'anna', CAST('{"password":"hash"}' AS BLOB))`,
		`INSERT INTO uistate VALUES ('default', '{"width":120}', 5)`,
		`INSERT INTO media_archive (task_id, key, url, name, folder, finished_at) VALUES ('t001', 'youtube abc', 'https://example.com/v', 'v.mkv', '/data', 1700000000123)`,
		`INSERT INTO passkeys (id, credential_id, public_key, backed_up, sign_count) VALUES ('p1', x'00ff', x'0102', 1, 4000000000)`,
		`PRAGMA application_id = 77`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 500 {
		id := fmt.Sprintf("t%03d", i)
		if _, err := tx.Exec(`INSERT INTO tasks (id,url,name,package,resolver,size,loaded,speed,status,error,created_at,created_ns,password,auto_extract,ratio,comment)
			VALUES (?,?,?,'Ferien','direct',?,0,0,'done','',?,?,?,?,1.5,?)`,
			id, "https://example.com/holiday/"+id, id+" Ärger 🎬.mkv", int64(1)<<40, 1700000000000+int64(i), i, password, i%2 == 0, strings.Repeat("x", 3000)); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO history (id,url,name,size,finished_at) VALUES (?,?,?,?,?)`, id, "https://example.com/holiday/"+id, id, 5, 1700000000000+int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func checkWrittenBy320(t *testing.T, s *Store) {
	t.Helper()
	tasks, err := s.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 500 {
		t.Fatalf("%d tasks, want 500", len(tasks))
	}
	got := tasks[7]
	if got.ID != "t007" || got.Name != "t007 Ärger 🎬.mkv" || got.Password != "open sesame" || got.Size != 1<<40 ||
		got.Ratio != 1.5 || got.AutoExtract == nil || *got.AutoExtract || got.Resumable != nil || len(got.Comment) != 3000 ||
		!got.CreatedAt.Equal(time.UnixMilli(1700000000007).Add(7)) {
		t.Errorf("task 7 came back as %+v", got)
	}
	if tasks[1].Media != "youtube abc" {
		t.Errorf("task 1 lost its video: %+v", tasks[1])
	}
	if n, err := s.historyRows(); err != nil || n != 500 {
		t.Errorf("%d history rows, %v", n, err)
	}
	if v, err := s.UIState("default"); err != nil || v != `{"width":120}` {
		t.Errorf("interface state %q, %v", v, err)
	}
	keys, err := s.ListPasskeys()
	want := []Passkey{{ID: "p1", CredentialID: []byte{0, 0xff}, PublicKey: []byte{1, 2}, BackedUp: true, SignCount: 4000000000}}
	if len(keys) == 1 && len(keys[0].AAGUID) == 0 {
		keys[0].AAGUID = nil
	}
	if err != nil || !reflect.DeepEqual(keys, want) {
		t.Errorf("passkeys %+v, %v", keys, err)
	}
	if ok, err := s.SignInHasPassword(); err != nil || !ok {
		t.Errorf("the sign-in lost its password: %v", err)
	}
	if tag, err := s.Tag(); err != nil || tag != 77 {
		t.Errorf("tag %d, %v", tag, err)
	}
	if v, err := s.SchemaVersion(); err != nil || v != SchemaVersion() {
		t.Errorf("schema %d, %v", v, err)
	}
	if problems, err := s.IntegrityCheck(context.Background(), 0); err != nil || len(problems) > 0 {
		t.Errorf("integrity %v, %v", problems, err)
	}
}

func readsInTheClear(t *testing.T, path string) bool {
	t.Helper()
	for _, suffix := range append([]string{""}, journalSuffixes...) {
		if raw, err := os.ReadFile(path + suffix); err == nil && bytes.Contains(raw, []byte("holiday")) {
			return true
		}
	}
	return false
}

func TestADatabaseOf320OpensAndChangesItsFormWithoutLoss(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knightloader.db")
	key := formKey(1)
	writtenBy320(t, path, key)
	for _, on := range []bool{false, true, true, false} {
		sealWith(t, key, on)
		s, err := OpenWithKey(path, key)
		if err != nil {
			t.Fatal(err)
		}
		checkWrittenBy320(t, s)
		if readsInTheClear(t, path) == on {
			t.Errorf("on %v: the database is in the other form", on)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	var n int
	if err := old.QueryRow(`SELECT count(*) FROM tasks`).Scan(&n); err != nil || n != 500 {
		t.Errorf("back in the clear the driver of 3.2.0 reads %d tasks, %v", n, err)
	}
}

func TestAnOpenDatabaseChangesItsFormWhileTasksAreSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knightloader.db")
	key := formKey(1)
	writtenBy320(t, path, key)
	sealWith(t, key, false)
	s, err := OpenWithKey(path, key)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stop, saved := make(chan struct{}), make(chan error, 1)
	n := 0
	go func() {
		for {
			select {
			case <-stop:
				saved <- nil
				return
			default:
			}
			if err := s.Save(&core.Task{ID: fmt.Sprintf("new%d", n), URL: "https://example.com/holiday/new", CreatedAt: time.Now()}); err != nil {
				saved <- err
				return
			}
			n++
		}
	}()
	for _, on := range []bool{true, false, true} {
		sealed.Use(key, on)
		if err := s.Reseal(context.Background()); err != nil {
			t.Fatal(err)
		}
		if raw, _ := os.ReadFile(path); bytes.HasPrefix(raw, []byte("SQLite format 3")) == on {
			t.Errorf("on %v: the database is in the other form", on)
		}
	}
	close(stop)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	tasks, err := s.All()
	if err != nil || len(tasks) != 500+n {
		t.Errorf("%d tasks, %v, want %d", len(tasks), err, 500+n)
	}
	if n == 0 {
		t.Error("nothing was saved meanwhile")
	}
}

func TestASealedDatabaseStaysAsItIsWithoutItsKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knightloader.db")
	writtenBy320(t, path, formKey(1))
	sealWith(t, formKey(1), true)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	before, _ := os.ReadFile(path)
	for _, key := range []*appkey.Key{nil, formKey(2)} {
		for _, on := range []bool{false, true} {
			if on && key == nil {
				continue
			}
			sealWith(t, key, on)
			if s, err := Open(path); err == nil {
				s.Close()
				t.Error("the database opened")
			} else if key != nil && !errors.Is(err, sealeddb.ErrKey) {
				t.Errorf("another key = %v, want ErrKey", err)
			}
		}
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("the database changed")
	}
}

func TestABackupOfADatabaseHasTheFormInUse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "knightloader.db")
	key := formKey(1)
	writtenBy320(t, path, key)
	sealWith(t, key, true)
	s, err := OpenWithKey(path, key)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, on := range []bool{true, false} {
		sealWith(t, key, on)
		copied := filepath.Join(dir, fmt.Sprintf("copy-%v.db", on))
		if err := s.BackupTo(copied); err != nil {
			t.Fatal(err)
		}
		if readsInTheClear(t, copied) == on || readsInTheClear(t, path) {
			t.Errorf("sealed %v: the copy has the other form, or the database left its own", on)
		}
		c, err := OpenWithKey(copied, key)
		if err != nil {
			t.Fatal(err)
		}
		checkWrittenBy320(t, c)
		c.Close()
	}
}

func TestARestoredDatabaseTakesOverFromASealedOne(t *testing.T) {
	dir := t.TempDir()
	key := formKey(1)
	live, restored := filepath.Join(dir, "knightloader.db"), filepath.Join(dir, "restored.db")
	writtenBy320(t, live, key)
	writtenBy320(t, restored, key)
	sealWith(t, key, true)
	l, err := OpenWithKey(live, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.AddPasskey(Passkey{ID: "p2", CredentialID: []byte{9}, PublicKey: []byte{9}}); err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r, err := OpenWithKey(restored, key)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.DropSignIn(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`UPDATE tasks SET password = ''`); err != nil {
		t.Fatal(err)
	}
	if err := r.ReplacePasskeysFrom(l.DB()); err != nil {
		t.Fatal(err)
	}
	if err := r.ReplaceSignInFrom(l.DB()); err != nil {
		t.Fatal(err)
	}
	if err := r.KeepPasswordsFrom(l.DB()); err != nil {
		t.Fatal(err)
	}
	if keys, err := r.ListPasskeys(); err != nil || len(keys) != 2 {
		t.Errorf("passkeys %+v, %v", keys, err)
	}
	if ok, err := r.SignInHasPassword(); err != nil || !ok {
		t.Errorf("the sign-in did not come along: %v", err)
	}
	if ok, err := SignInPasswordIn(l.DB()); err != nil || !ok {
		t.Errorf("the live sign-in has no password: %v", err)
	}
	if tasks, err := r.All(); err != nil || tasks[3].Password != "open sesame" {
		t.Errorf("the task passwords did not come along: %v", err)
	}
}

func TestOnlyTheServersAccountReadsTheDatabaseFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits")
	}
	path := filepath.Join(t.TempDir(), "knightloader.db")
	sealWith(t, formKey(1), false)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	check := func(when string) {
		t.Helper()
		for _, suffix := range []string{"", "-wal", "-shm"} {
			fi, err := os.Stat(path + suffix)
			if err != nil {
				t.Fatal(err)
			}
			if mode := fi.Mode().Perm(); mode != 0o600 {
				t.Errorf("%s: %s has mode %o, want 600", when, fi.Name(), mode)
			}
		}
	}
	check("after opening")
	sealed.Use(formKey(1), true)
	if err := s.Reseal(context.Background()); err != nil {
		t.Fatal(err)
	}
	check("after encrypting")
}
