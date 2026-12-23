package app

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/crossseed"
	"github.com/junkerderprovinz/knightloader/internal/logring"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

const databaseFile = "knightloader.db"

// namingFiles are the files of the data folder that name links, files, hosts,
// accounts or people, as patterns under it. Whatever writes one goes through
// package sealed. The database and the logs are beside them (see Reseal).
var namingFiles = []string{
	settings.FileName,
	"accounts.json",
	"account_meta.json",
	"account_health.json",
	"host_cache.json",
	"tokens.json",
	"token-scopes.json",
	"mcp-clients.json",
	"scripts.json",
	"group.json",
	"instances.json",
	backup.LockFile,
	"vpn.json",
	"known_hosts",
	"trackerlist.json",
	allowanceFile,
	quotaHoldsFile,
	leftTorrentsFile,
	crossSeedAskedFile,
	"signinbrowser/sessions.json",
	"transfers/*.json",
	"usenet/jobs.json",
	"usenet/*.nzb",
	"usenet/own/*.nzb",
}

// keptCopies are files set aside for a person to look into. Nothing reads
// them, so one that does not open is no reason to stay down.
var keptCopies = []string{
	settings.FileName + ".unreadable-*",
	"accounts.json.damaged-*",
	"scripts.json.damaged",
	appkey.CopiesPrefix + "*/" + auth.FileName,
	appkey.CopiesPrefix + "*/" + access.KeyFile,
	appkey.CopiesPrefix + "*/" + accounts.KeyringName,
	appkey.CopiesPrefix + "*/" + settings.FileName,
}

// resealAtStart brings everything in dataDir but the database, which changes
// its form as it is opened, into the form package sealed has in use. Nothing
// has any of it open yet. A sealed file the key does not open keeps the app
// down: some of the readers would take it for a damaged file and write an
// empty one over it.
func resealAtStart(dataDir, logs string) error {
	if err := errors.Join(
		removeLeftovers(dataDir, slices.Concat(namingFiles, keptCopies, []string{crossSeedLogFile + "*"})),
		os.RemoveAll(filepath.Join(dataDir, databaseFile+".converted")),
		removeLeftovers(logs, []string{logring.Name + "*"}),
	); err != nil {
		log.Printf("some files an interrupted write left in %s could not be removed: %v", dataDir, err)
	}
	err := resealFiles(dataDir, namingFiles)
	if errors.Is(err, sealed.ErrLocked) || errors.Is(err, appkey.ErrWrongKey) {
		return err
	}
	err = errors.Join(err, resealFiles(dataDir, keptCopies), crossseed.OpenLog(filepath.Join(dataDir, crossSeedLogFile)).Reseal(), logring.Reseal(logs))
	if err != nil {
		log.Printf("some files in %s keep their form until the next start: %v", dataDir, err)
	}
	return nil
}

// Reseal brings everything the app keeps on disk into the form package sealed
// has in use, while the app runs. Each file changes in one step, so stopping
// on the way loses nothing, and what is left over changes at the next start
// or the next call.
func (a *App) Reseal(ctx context.Context) error {
	a.resealing.Lock()
	defer a.resealing.Unlock()
	return errors.Join(
		resealFiles(a.DataDir, namingFiles),
		resealFiles(a.DataDir, keptCopies),
		a.xsLog.Reseal(),
		logring.Reseal(a.LogDir()),
		a.Store.Reseal(ctx),
	)
}

func resealFiles(dataDir string, patterns []string) error {
	var errs []error
	for _, name := range matching(dataDir, patterns) {
		errs = append(errs, sealed.Rewrite(filepath.Join(dataDir, name)))
	}
	return errors.Join(errs...)
}

// removeLeftovers removes what writes of files left beside them in root when
// the process died, which may name in the clear what the files seal.
func removeLeftovers(root string, files []string) error {
	var patterns []string
	for _, p := range files {
		dir, base := path.Split(p)
		patterns = append(patterns, dir+"."+base+".tmp-*", dir+base+".tmp")
	}
	var errs []error
	for _, name := range matching(root, patterns) {
		errs = append(errs, os.Remove(filepath.Join(root, name)))
	}
	return errors.Join(errs...)
}

// matching lists what in root fits one of patterns. Globbing below the folder
// leaves a bracket in its own path alone.
func matching(root string, patterns []string) []string {
	var names []string
	for _, p := range patterns {
		found, _ := fs.Glob(os.DirFS(root), p)
		names = append(names, found...)
	}
	return names
}
