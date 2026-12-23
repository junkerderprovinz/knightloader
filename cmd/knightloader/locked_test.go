package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// movedFolder is a data folder with a password, made on another machine.
func movedFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	box, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{"another board"} }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sealed.Use(nil, false) })
	if err := box.SetPassword("app", "open sesame"); err != nil {
		t.Fatal(err)
	}
	box.Wait()
	return dir
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestAMovedFolderIsUnlockedAndStartsInTheSameProcess(t *testing.T) {
	dir, addr := movedFolder(t), freeAddr(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "KL_TEST_RUN_MAIN=1", "KL_DATA="+dir, "KL_ADDR="+addr, "KL_CNL=0", "KL_QBITTORRENT=0", "KL_STARTUP_CHECK=0")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("the server said:\n%s", &out)
		}
	}()

	health := func(want string) {
		t.Helper()
		for ctx.Err() == nil {
			if resp, err := http.Get("http://" + addr + "/api/health"); err == nil {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if strings.Contains(string(body), `"`+want+`"`) {
					return
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("the server never said %q", want)
	}
	health("locked")
	if _, err := os.Stat(filepath.Join(dir, "knightloader.db")); err == nil {
		t.Error("the database was made before the folder was unlocked")
	}
	resp, err := http.Post("http://"+addr+"/api/start-secret", "application/json", strings.NewReader(`{"for":"key","secret":"open sesame"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("the password = %d", resp.StatusCode)
	}
	health("ok")
}

// typed is a standard input that somebody typed text into.
func typed(t *testing.T, text string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "typed")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestUnsealPrintsAFileOfALockedFolderForItsPassword(t *testing.T) {
	dir := movedFolder(t)
	const text = `{"speedLimit":0}`
	path := filepath.Join(dir, "settings.json")
	if err := sealed.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if held, err := os.ReadFile(path); err != nil || bytes.Contains(held, []byte("speedLimit")) {
		t.Fatalf("the file is not sealed: %q, %v", held, err)
	}
	was, err := os.ReadFile(filepath.Join(dir, lockbox.FileName))
	if err != nil {
		t.Fatal(err)
	}
	var out, prompt bytes.Buffer
	if err := unseal(dir, nil, typed(t, "open barley\n"), &out, &prompt); err == nil || !strings.Contains(err.Error(), "neither") || out.Len() > 0 {
		t.Errorf("a wrong password gave %v and printed %q", err, &out)
	}
	if err := unseal(dir, []string{path}, typed(t, "open sesame\r\n"), &out, &prompt); err != nil || out.String() != text {
		t.Errorf("the password gave %v and printed %q", err, &out)
	}
	if is, _ := os.ReadFile(filepath.Join(dir, lockbox.FileName)); !bytes.Equal(is, was) {
		t.Error("looking at a file changed the key's file")
	}
}

func TestUnsealTakesOneReadableFile(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"a", "b"}, {filepath.Join(dir, "knightloader.db")}, {filepath.Join(dir, "missing")}} {
		if err := unseal(dir, args, nil, io.Discard, io.Discard); err == nil {
			t.Errorf("unseal %v works", args)
		}
	}
}
