package dbimage

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
)

func newKey(t *testing.T) *appkey.Key {
	t.Helper()
	k, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// database writes a database with one link in it, encrypted with key or in the
// clear, in the WAL mode the app's own runs in.
func database(t *testing.T, key *appkey.Key) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.db")
	o := sealeddb.Options{Pragmas: []string{"journal_mode=WAL"}}
	if key != nil {
		o.Key = key.Bytes()
	}
	db, err := sealeddb.Open(context.Background(), sealed.DatabasePath(path), o)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{`CREATE TABLE links (url TEXT)`, `INSERT INTO links VALUES ('https://host.example/file.bin')`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func link(t *testing.T, i *Image) string {
	t.Helper()
	var url string
	if err := i.QueryRow(`SELECT url FROM links`).Scan(&url); err != nil {
		t.Fatal(err)
	}
	return url
}

func TestAnImageMovesBetweenFormsWithoutLosingAnything(t *testing.T) {
	key := newKey(t)
	for name, c := range map[string]struct{ from, to *appkey.Key }{
		"clear to encrypted":     {nil, key},
		"encrypted to clear":     {key, nil},
		"encrypted to encrypted": {key, newKey(t)},
	} {
		t.Run(name, func(t *testing.T) {
			path := database(t, c.from)
			i, err := Read(path, c.from)
			if err != nil {
				t.Fatal(err)
			}
			defer i.Close()
			to := filepath.Join(t.TempDir(), "y.db")
			sealed.Use(c.to, c.to != nil)
			t.Cleanup(func() { sealed.Use(nil, false) })
			if err := i.WriteTo(to); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(to)
			if err != nil {
				t.Fatal(err)
			}
			if readable := bytes.Contains(raw, []byte("host.example")); readable != (c.to == nil) {
				t.Errorf("the link is readable in the file: %v", readable)
			}
			again, err := Read(to, c.to)
			if err != nil {
				t.Fatal(err)
			}
			defer again.Close()
			if got := link(t, again); got != "https://host.example/file.bin" {
				t.Errorf("the link reads %q", got)
			}
		})
	}
}

func TestTheContentOfAnImageIsAPlainDatabase(t *testing.T) {
	key := newKey(t)
	i, err := Read(database(t, key), key)
	if err != nil {
		t.Fatal(err)
	}
	defer i.Close()
	if _, err := i.Exec(`UPDATE links SET url = 'https://other.example/file.bin'`); err != nil {
		t.Fatal(err)
	}
	b, err := i.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	again, err := New(b)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if got := link(t, again); got != "https://other.example/file.bin" {
		t.Errorf("the link reads %q", got)
	}
}

func TestADatabaseOfAnotherKeyDoesNotOpen(t *testing.T) {
	path := database(t, newKey(t))
	for _, key := range []*appkey.Key{newKey(t), nil} {
		if i, err := Read(path, key); err == nil {
			i.Close()
			t.Error("it opened")
		}
	}
}
