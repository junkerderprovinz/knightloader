package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeletingWaitsForAnotherProgramToLetGoOfTheFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "film.bin")
	if err := os.WriteFile(path, []byte("film"), 0o644); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, func() { held.Close() })

	leftover{path: path, size: 4}.drop("task")
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still there (%v)", err)
	}
}
