package sealed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestADatabaseOpensBelowTheNameOfItsVolume(t *testing.T) {
	dir := t.TempDir()
	onVolume, err := volumePath(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, false} {
		use(t, testKey(1), on)
		db, err := Database(t.Context(), filepath.Join(onVolume, "tasks.db"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS task(id TEXT)`); err != nil {
			t.Error(err)
		}
		if err := db.Reseal(t.Context(), on); err != nil {
			t.Error(err)
		}
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "tasks.db")); err != nil {
			t.Error(err)
		}
	}
}

func TestAPathTheDriverResolvesIsLeftAlone(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "tasks.db")
	if got := DatabasePath(path); got != path {
		t.Errorf("DatabasePath(%q) = %q", path, got)
	}
}
