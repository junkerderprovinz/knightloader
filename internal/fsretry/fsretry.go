// Package fsretry renames, replaces and deletes files, retrying while Windows
// refuses.
package fsretry

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// sharingViolation is what Windows answers when the file is open elsewhere. It does not match fs.ErrPermission.
const sharingViolation = syscall.Errno(32)

// Rename is os.Rename, retried as Do does.
func Rename(from, to string) error {
	return Do(func() error { return os.Rename(from, to) })
}

// Remove is os.Remove, retried as Do does.
func Remove(path string) error {
	return Do(func() error { return os.Remove(path) })
}

// Do runs change, which renames, replaces or deletes a file, and runs it again
// for up to three seconds while Windows refuses. A virus scanner or the search
// indexer opens a file it has just seen written and holds it briefly, and
// until it lets go nothing can be done with the file. Elsewhere a refusal is
// final.
func Do(change func() error) error {
	err := change()
	if runtime.GOOS != "windows" {
		return err
	}
	for range 30 {
		if !errors.Is(err, fs.ErrPermission) && !errors.Is(err, sharingViolation) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
		err = change()
	}
	return err
}

// Replace puts data at path through a synced temporary file in the same
// folder, so a crash leaves the old file or the new one and never a cut-off
// one. The file gets perm less the umask, as from os.WriteFile.
func Replace(path string, data []byte, perm fs.FileMode) error {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp-"+rand.Text())
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	// The rename lives in the folder. Windows cannot sync a folder, and there
	// the rename is durable without it.
	if runtime.GOOS != "windows" {
		if d, err := os.Open(filepath.Dir(path)); err == nil {
			_ = d.Sync()
			d.Close()
		}
	}
	return nil
}
