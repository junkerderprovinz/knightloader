package app

// Keep2Share names only the traffic left, so each login learns the size of its
// daily allowance from the readings right after a refill
// (keep2share.Allowance). Learning takes a day, so what was learned is kept
// here and handed back to the backend at start.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/resolver/keep2share"
)

// allowanceFile holds the learned allowances, keyed by site.
const allowanceFile = "daily-allowance.json"

var allowanceMu sync.Mutex

// loadAllowance is what an earlier process learned for site, the zero value
// when nothing was.
func (a *App) loadAllowance(site string) keep2share.Allowance {
	allowanceMu.Lock()
	defer allowanceMu.Unlock()
	return a.readAllowancesLocked()[site]
}

// saveAllowance writes what site's login has learned.
func (a *App) saveAllowance(site string, al keep2share.Allowance) {
	if a.DataDir == "" {
		return
	}
	allowanceMu.Lock()
	defer allowanceMu.Unlock()
	all := a.readAllowancesLocked()
	all[site] = al
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		log.Printf("could not write the learned daily allowances: %v", err)
		return
	}
	path := filepath.Join(a.DataDir, allowanceFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		log.Printf("could not write the learned daily allowances: %v", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("could not write the learned daily allowances: %v", err)
		_ = os.Remove(tmp)
	}
}

// readAllowancesLocked reads the file, an empty map when it is missing or
// unreadable: an allowance is learned again in a day. Caller holds allowanceMu.
func (a *App) readAllowancesLocked() map[string]keep2share.Allowance {
	all := map[string]keep2share.Allowance{}
	if a.DataDir == "" {
		return all
	}
	data, err := os.ReadFile(filepath.Join(a.DataDir, allowanceFile))
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("could not read the learned daily allowances: %v", err)
		}
		return all
	}
	if err := json.Unmarshal(data, &all); err != nil {
		log.Printf("could not read the learned daily allowances: %v", err)
		return map[string]keep2share.Allowance{}
	}
	return all
}
