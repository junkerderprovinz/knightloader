package testenv

import "github.com/junkerderprovinz/knightloader/internal/sealed"

// VolatileSQLite makes every database the test binary opens from here on skip
// fsync. Call it from TestMain, before anything opens a store.
//
// Every task change is a commit of its own, which the tests in internal/app
// and internal/api make on nearly every step, and a commit waits for the disk.
// What this gives up is only surviving a power cut, which no test does:
// transactions, rollback and reopening a store in the same process behave as
// they do in the shipped binary.
func VolatileSQLite() { sealed.VolatileDatabases() }
