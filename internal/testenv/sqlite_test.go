package testenv

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// A setting that did not arrive would only show as a slow suite, so it is
// read back from a real connection.
func TestVolatileSQLiteReachesEveryNewConnection(t *testing.T) {
	VolatileSQLite()

	db, err := sealed.Database(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var synchronous int
	if err := db.QueryRow(`PRAGMA synchronous`).Scan(&synchronous); err != nil {
		t.Fatal(err)
	}
	if synchronous != 0 {
		t.Errorf("PRAGMA synchronous = %d, want 0 (off)", synchronous)
	}
}
