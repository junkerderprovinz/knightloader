package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/crossseed"
	"github.com/junkerderprovinz/knightloader/internal/logring"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

func sealFilesWith(t *testing.T, key *appkey.Key, on bool) {
	t.Helper()
	sealed.Use(key, on)
	t.Cleanup(func() { sealed.Use(nil, false) })
}

// heldIn is what every file under dir holds, by its path in dir.
func heldIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		name, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(name)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func naming(files map[string]string, word string) []string {
	var out []string
	for name, held := range files {
		if strings.Contains(held, word) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func putFile(t *testing.T, dir, name, held string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(held), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestEveryNamingFileFollowsTheFormAtStart(t *testing.T) {
	dir := t.TempDir()
	logs := filepath.Join(dir, "logs")
	for _, p := range slices.Concat(namingFiles, keptCopies, []string{crossSeedLogFile, crossSeedLogFile + ".1", "logs/" + logring.Name, "logs/" + logring.Name + ".2"}) {
		putFile(t, dir, strings.ReplaceAll(p, "*", "one"), "holiday.mkv\nfrom example.org\n")
	}
	putFile(t, dir, "tools/yt-dlp", "a tool")
	putFile(t, dir, "torrent-totals.json", "{}")
	marker := appkey.CopiesPrefix + "one/state.json"
	putFile(t, dir, marker, "{}")
	clear := heldIn(t, dir)
	key, _ := appkey.Generate()

	sealFilesWith(t, key, true)
	if err := resealAtStart(dir, logs); err != nil {
		t.Fatal(err)
	}
	now := heldIn(t, dir)
	if left := naming(now, "holiday"); len(left) != 0 {
		t.Errorf("still in the clear: %v", left)
	}
	if now["tools/yt-dlp"] != "a tool" || now["torrent-totals.json"] != "{}" || now[marker] != "{}" {
		t.Error("a file that names nothing was sealed")
	}
	for name, held := range clear {
		if b, err := sealed.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != held {
			t.Errorf("%s reads %q, %v", name, b, err)
		}
	}

	sealed.Use(key, false)
	if err := resealAtStart(dir, logs); err != nil {
		t.Fatal(err)
	}
	if now := heldIn(t, dir); !maps.Equal(now, clear) {
		t.Errorf("the files differ from what they were: %v", now)
	}
}

func TestWhatAnInterruptedWriteLeftGoesAtStart(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		".settings.json.tmp-ABC", "accounts.json.tmp", "transfers/.a1.json.tmp-ABC", "usenet/own/.b2.nzb.tmp-ABC",
		"." + crossSeedLogFile + ".1.tmp-ABC", databaseFile + ".converted", "logs/." + logring.Name + ".tmp-ABC",
		"settings.json", "notes.tmp",
	} {
		putFile(t, dir, name, "{}")
	}
	if err := resealAtStart(dir, filepath.Join(dir, "logs")); err != nil {
		t.Fatal(err)
	}
	left := slices.Sorted(maps.Keys(heldIn(t, dir)))
	if want := []string{"notes.tmp", "settings.json"}; !slices.Equal(left, want) {
		t.Errorf("left: %v, want %v", left, want)
	}
}

func TestAStartWithoutTheKeyOfSealedFilesTouchesNone(t *testing.T) {
	dir := t.TempDir()
	key, _ := appkey.Generate()
	sealFilesWith(t, key, true)
	a := openWithKey(t, dir, key)
	if err := a.Store.Save(&core.Task{ID: "t1", Name: "holiday.mkv"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ApplySettings(a.Settings.Get()); err != nil {
		t.Fatal(err)
	}
	a.Close()
	before := heldIn(t, dir)

	other, _ := appkey.Generate()
	for _, c := range []struct {
		name string
		key  *appkey.Key
		want error
	}{{"no key", nil, sealed.ErrLocked}, {"another key", other, appkey.ErrWrongKey}} {
		sealed.Use(c.key, c.key != nil)
		if err := resealAtStart(dir, filepath.Join(dir, "logs")); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
		if a, err := NewWithKey(dir, c.key); err == nil {
			a.Close()
			t.Errorf("%s: the app started", c.name)
		}
		now := heldIn(t, dir)
		for name, held := range before {
			if now[name] != held {
				t.Errorf("%s: %s was changed", c.name, name)
			}
		}
	}

	sealed.Use(key, true)
	a = openWithKey(t, dir, key)
	defer a.Close()
	if tasks, err := a.Store.All(); err != nil || len(tasks) != 1 {
		t.Errorf("with its key the app has %d tasks, %v", len(tasks), err)
	}
}

func TestARunningAppChangesTheFormOfAllItKeeps(t *testing.T) {
	dir := t.TempDir()
	disarm(t)
	key, _ := appkey.Generate()
	sealFilesWith(t, key, false)
	a := openWithKey(t, dir, key)
	a.applyLogFile(settings.LogFile{Enabled: true, MaxMB: 1, Keep: 1})
	s := a.Settings.Get()
	s.LogFile.Enabled = true
	s.Reconnect.Username = "holiday"
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := a.Accounts.Set("holiday", "secret"); err != nil {
		t.Fatal(err)
	}
	use := func(on bool, id string) {
		t.Helper()
		sealed.Use(key, on)
		if err := a.Reseal(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := a.Store.Save(&core.Task{ID: id, Name: "holiday.mkv", URL: "https://example.org/holiday.mkv"}); err != nil {
			t.Fatal(err)
		}
		a.xsLog.Add(crossseed.Entry{Name: "holiday " + id})
		log.Printf("downloading holiday.mkv (task %s)", id)
	}
	use(false, "t1")
	for _, name := range []string{databaseFile + "-wal", "accounts.json", "settings.json", crossSeedLogFile, "logs/" + logring.Name} {
		if !slices.Contains(naming(heldIn(t, dir), "holiday"), name) {
			t.Fatalf("%s names nothing in the clear, so this test would prove nothing", name)
		}
	}
	use(true, "t2")
	if left := naming(heldIn(t, dir), "holiday"); len(left) != 0 {
		t.Errorf("sealed, yet these are in the clear: %v", left)
	}
	use(false, "t3")
	if inClear := naming(heldIn(t, dir), "holiday"); len(inClear) < 4 {
		t.Errorf("only these are in the clear again: %v", inClear)
	}
	use(true, "t4")
	a.Close()
	if left := naming(heldIn(t, dir), "holiday"); len(left) != 0 {
		t.Errorf("closed, yet these are in the clear: %v", left)
	}

	a = openWithKey(t, dir, key)
	defer a.Close()
	if tasks, err := a.Store.All(); err != nil || len(tasks) != 4 {
		t.Errorf("%d tasks, %v, want 4", len(tasks), err)
	}
	if asked, err := a.CrossSeedLog(10); err != nil || len(asked) != 4 {
		t.Errorf("%d lines in the cross-seed log, %v, want 4", len(asked), err)
	}
	if got, err := a.Accounts.Get("holiday"); err != nil || got != "secret" {
		t.Errorf("the account did not come back: %v", err)
	}
	if got := a.Settings.Get().Reconnect.Username; got != "holiday" {
		t.Errorf("the settings read %q", got)
	}
	f, err := sealed.OpenLog(filepath.Join(a.LogDir(), logring.Name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	lines, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"t1", "t2", "t3", "t4"} {
		if !bytes.Contains(lines, []byte("downloading holiday.mkv (task "+id+")")) {
			t.Errorf("the log lost the line of %s", id)
		}
	}
}
