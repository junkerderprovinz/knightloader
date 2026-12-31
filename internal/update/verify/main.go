// Command verify checks a folder of release files the way the desktop app will
// before it updates to them: checksums.txt must be signed by a key the app
// knows, for this tag, and the folder must hold exactly the files it lists.
//
//	verify <tag> <folder>
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/update"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: verify <tag> <folder>")
		os.Exit(2)
	}
	n, err := verify(update.ReleaseKeys, os.Args[1], os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(1)
	}
	fmt.Printf("%d files match the signed list of %s\n", n, os.Args[1])
}

func verify(keys []string, tag, dir string) (int, error) {
	sums, err := os.ReadFile(filepath.Join(dir, update.ChecksumsFile))
	if err != nil {
		return 0, err
	}
	sig, err := os.ReadFile(filepath.Join(dir, update.SignatureFile))
	if err != nil {
		return 0, err
	}
	if err := update.VerifySignature(keys, update.Repo, strings.TrimPrefix(tag, "v"), sums, sig); err != nil {
		return 0, err
	}

	want := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		sum, name, ok := strings.Cut(sc.Text(), "  ")
		if !ok || name != filepath.Base(name) {
			return 0, fmt.Errorf("%q is not a line of %s", sc.Text(), update.ChecksumsFile)
		}
		want[name] = sum
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	checked := 0
	for _, e := range entries {
		name := e.Name()
		if name == update.ChecksumsFile || name == update.SignatureFile {
			continue
		}
		sum, ok := want[name]
		if !ok {
			return 0, fmt.Errorf("%s is not in the signed list", name)
		}
		got, err := hashOf(filepath.Join(dir, name))
		if err != nil {
			return 0, err
		}
		if got != sum {
			return 0, fmt.Errorf("%s has checksum %s, but the signed list says %s", name, got, sum)
		}
		checked++
	}
	if checked != len(want) {
		return 0, fmt.Errorf("the signed list names %d files, but %s holds %d of them", len(want), dir, checked)
	}
	return checked, nil
}

func hashOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
