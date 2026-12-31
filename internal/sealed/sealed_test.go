package sealed

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

func testKey(b byte) *appkey.Key { return appkey.New(bytes.Repeat([]byte{b}, 32)) }

func use(t *testing.T, key *appkey.Key, on bool) {
	t.Helper()
	t.Cleanup(func() { Use(nil, false) })
	Use(key, on)
}

func onlyFile(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Errorf("the folder holds %v, want %s alone", entries, filepath.Base(path))
	}
}

func TestAFileChangesItsFormAndReadsTheSame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	want := []byte(`[{"name": "holiday"}]`)
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, true, false, false, true} {
		use(t, testKey(1), on)
		if err := Rewrite(path); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(path)
		if bytes.Contains(raw, []byte("holiday")) == on {
			t.Errorf("on %v: the file holds %q", on, raw)
		}
		if got, err := ReadFile(path); err != nil || !bytes.Equal(got, want) {
			t.Errorf("on %v: read %q, %v", on, got, err)
		}
		onlyFile(t, path)
	}
}

func TestReplaceAndCreateWriteTheFormInUse(t *testing.T) {
	for _, on := range []bool{true, false} {
		use(t, testKey(1), on)
		path := filepath.Join(t.TempDir(), "group.json")
		writers := map[string]func(string) error{
			"Replace":   func(s string) error { return Replace(path, []byte(s), 0o600) },
			"WriteFile": func(s string) error { return WriteFile(path, []byte(s), 0o600) },
			"Create": func(s string) error {
				f, err := Create(path, 0o600)
				if err != nil {
					return err
				}
				_, err = io.WriteString(f, s)
				return errors.Join(err, f.Close())
			},
		}
		for name, write := range writers {
			if err := write("holiday " + name); err != nil {
				t.Fatal(err)
			}
			raw, _ := os.ReadFile(path)
			if bytes.Contains(raw, []byte("holiday")) == on {
				t.Errorf("%s, on %v: the file holds %q", name, on, raw)
			}
			if got, err := ReadFile(path); err != nil || string(got) != "holiday "+name {
				t.Errorf("%s, on %v: read %q, %v", name, on, got, err)
			}
			onlyFile(t, path)
		}
	}
}

func TestASealedFileStaysAsItIsWithoutItsKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	use(t, testKey(1), true)
	if err := Replace(path, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	for _, c := range []struct {
		name string
		key  *appkey.Key
		on   bool
		want error
	}{
		{"no key", nil, false, ErrLocked},
		{"another key, sealing", testKey(2), true, appkey.ErrWrongKey},
		{"another key, clear", testKey(2), false, appkey.ErrWrongKey},
	} {
		use(t, c.key, c.on)
		if _, err := ReadFile(path); !errors.Is(err, c.want) {
			t.Errorf("%s: read = %v, want %v", c.name, err, c.want)
		}
		if err := Rewrite(path); !errors.Is(err, c.want) {
			t.Errorf("%s: rewrite = %v, want %v", c.name, err, c.want)
		}
		if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
			t.Errorf("%s: the file changed", c.name)
		}
	}
}

func TestADamagedSealedFileKeepsItsForm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "list.nzb")
	use(t, testKey(1), true)
	if err := Replace(path, bytes.Repeat([]byte("x"), 200_000), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, raw[:len(raw)-10], 0o600); err != nil {
		t.Fatal(err)
	}
	use(t, testKey(1), false)
	if err := Rewrite(path); err == nil {
		t.Error("the damaged file was rewritten")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, raw[:len(raw)-10]) {
		t.Error("the damaged file changed")
	}
	onlyFile(t, path)
}

func TestAFileWrittenWhileItsFormChangesKeepsTheNewContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, make([]byte, 16<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	use(t, testKey(1), true)
	rewritten := make(chan error, 1)
	go func() { rewritten <- Rewrite(path) }()
	waitForTemp(t, path)
	if err := Replace(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-rewritten; err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFile(path); err != nil || string(got) != "new" {
		t.Errorf("read %d bytes, %v, want the new content", len(got), err)
	}
}

func TestAFileReadsTheSameWhileItIsReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup-lock.json")
	use(t, testKey(1), true)
	if err := Replace(path, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() {
		var err error
		for range 300 {
			err = errors.Join(err, Replace(path, []byte("kept"), 0o600))
		}
		written <- err
	}()
	for {
		select {
		case err := <-written:
			if err != nil {
				t.Error(err)
			}
			return
		default:
		}
		if got, err := ReadFile(path); err != nil || string(got) != "kept" {
			t.Errorf("read %q, %v", got, err)
			<-written
			return
		}
	}
}

func TestAFileRemovedWhileItsFormChangesStaysGone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "1.nzb")
	if err := os.WriteFile(path, make([]byte, 16<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	use(t, testKey(1), true)
	rewritten := make(chan error, 1)
	go func() { rewritten <- Rewrite(path) }()
	waitForTemp(t, path)
	if err := Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := <-rewritten; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the removed file is there again: %v", err)
	}
	if err := Remove(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("removing a missing file = %v", err)
	}
	if err := Rewrite(path); err != nil {
		t.Errorf("rewriting a missing file = %v", err)
	}
}

func waitForTemp(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) > 1 {
			return
		}
	}
	t.Fatal("the file is not being rewritten")
}

func sealedLine(t *testing.T, record string) []byte {
	t.Helper()
	b, err := Record([]byte(record))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestALogReadsTheSameAcrossFormsAndAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knightloader.log")
	var want string
	add := func(record string) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.Write(sealedLine(t, record)); err != nil {
			t.Fatal(err)
		}
		want += record
	}
	for _, on := range []bool{false, true, false, true} {
		use(t, testKey(1), on)
		if err := RewriteLog(path); err != nil {
			t.Fatal(err)
		}
		add("fetched holiday.mkv\n")
		add("two lines\nof holiday\n")
		if raw, _ := os.ReadFile(path); bytes.Contains(raw, []byte("holiday")) == on {
			t.Errorf("on %v: the log holds %q", on, raw)
		}
		if got := readLog(t, path); got != want {
			t.Errorf("on %v: read %q, want %q", on, got, want)
		}
		onlyFile(t, path)
	}
}

func TestALogReadsPastALineCutOffByACrash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knightloader.log")
	use(t, testKey(1), true)
	first, second := sealedLine(t, "first\n"), sealedLine(t, "second\n")
	log := bytes.Join([][]byte{first, second[:30], []byte("\nclear\n"), second, []byte("cut")}, nil)
	if err := os.WriteFile(path, log, 0o600); err != nil {
		t.Fatal(err)
	}
	got := strings.Split(readLog(t, path), "\n")
	if len(got) != 5 || got[0] != "first" || got[2] != "clear" || got[3] != "second" || got[4] != "cut" {
		t.Errorf("read %q", got)
	}
	if err := RewriteLog(path); err != nil {
		t.Fatal(err)
	}
	if after := strings.Split(readLog(t, path), "\n"); len(after) != 6 || after[1] != got[1] || after[4] != "cut" {
		t.Errorf("sealed as a whole it reads %q", after)
	}
}

func TestASealedLogStaysClosedWithoutAKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knightloader.log")
	use(t, testKey(1), true)
	if err := os.WriteFile(path, sealedLine(t, "first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	use(t, nil, false)
	f, err := Open(path)
	if err == nil {
		_, err = io.ReadAll(f)
		f.Close()
	}
	if !errors.Is(err, ErrLocked) {
		t.Errorf("read = %v, want ErrLocked", err)
	}
	if err := RewriteLog(path); !errors.Is(err, ErrLocked) {
		t.Errorf("rewrite = %v, want ErrLocked", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("the log changed")
	}
}

func TestADatabaseFollowsTheFormInUse(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "knightloader.db")
	use(t, testKey(1), false)
	db, err := Database(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE tasks (name TEXT); INSERT INTO tasks VALUES ('holiday.mkv')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{false, true, false} {
		use(t, testKey(1), on)
		db, err := Database(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var name string
		if err := db.QueryRowContext(ctx, `SELECT name FROM tasks`).Scan(&name); err != nil || name != "holiday.mkv" {
			t.Errorf("on %v: read %q, %v", on, name, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if raw, _ := os.ReadFile(path); bytes.Contains(raw, []byte("holiday")) == on {
			t.Errorf("on %v: the file is in the other form", on)
		}
	}
}
