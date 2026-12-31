package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/update"
)

var key = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, ed25519.SeedSize))

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// signedFolder holds two release files with their signed checksums.txt.
func signedFolder(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	var sums strings.Builder
	for _, name := range []string{"one.zip", "two.exe"} {
		write(t, dir, name, "content of "+name)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte("content of "+name)), name)
	}
	write(t, dir, update.ChecksumsFile, sums.String())
	sig := ed25519.Sign(key, update.SignedMessage(update.Repo, version, []byte(sums.String())))
	write(t, dir, update.SignatureFile, base64.StdEncoding.EncodeToString(sig)+"\n")
	return dir
}

func TestVerify(t *testing.T) {
	known := []string{base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))}
	for _, c := range []struct {
		name   string
		tag    string
		keys   []string
		change func(t *testing.T, dir string)
		ok     bool
	}{
		{name: "as signed", tag: "v1.4.0", keys: known, ok: true},
		{name: "another tag", tag: "v1.5.0", keys: known},
		{name: "the keys of the app do not fit", tag: "v1.4.0", keys: update.ReleaseKeys},
		{name: "a changed file", tag: "v1.4.0", keys: known, change: func(t *testing.T, dir string) { write(t, dir, "one.zip", "something else") }},
		{name: "a file more", tag: "v1.4.0", keys: known, change: func(t *testing.T, dir string) { write(t, dir, "three.zip", "x") }},
		{name: "a file less", tag: "v1.4.0", keys: known, change: func(t *testing.T, dir string) { os.Remove(filepath.Join(dir, "one.zip")) }},
		{name: "no signature", tag: "v1.4.0", keys: known, change: func(t *testing.T, dir string) { os.Remove(filepath.Join(dir, update.SignatureFile)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := signedFolder(t, "1.4.0")
			if c.change != nil {
				c.change(t, dir)
			}
			if n, err := verify(c.keys, c.tag, dir); (err == nil) != c.ok || c.ok && n != 2 {
				t.Errorf("verify = %d, %v, want ok %v", n, err, c.ok)
			}
		})
	}
}
