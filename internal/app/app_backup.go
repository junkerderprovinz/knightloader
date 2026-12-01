package app

// Backups: what goes into the archive, shared by the download route and the
// schedule, and the schedule itself. An automatic backup is the same archive
// Download backup sends, sealed the same way, written into the backups folder
// of the data directory. The schedule keeps no record of its own: when the
// next one is due is read off the newest file there, so a restart changes
// nothing about it.

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/diskspace"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

// BackupParts are what a backup archive is built from.
type BackupParts struct {
	Manifest backup.Manifest
	// Settings is settings.json with every secret in the clear, because a
	// backup that cannot put a router or proxy password back is not a backup.
	Settings []byte
	// DBPath is a consistent snapshot of the store, never the live file, with
	// the task passwords in the clear, in a folder of its own that Discard
	// removes.
	DBPath string
	// Files are the instance's state files (backup.StateFiles) it has, the
	// login and the credential key in the clear.
	Files map[string][]byte
}

// backupSnapshotPrefix starts the name of the folder each backup snapshots
// the store into, in the data directory: on the data volume, readable by this
// account alone, and never in a backup folder that may be shared.
const backupSnapshotPrefix = ".backup-snapshot-"

// PrepareBackup snapshots the store and collects the rest of an archive.
// Everything the app key seals is put in the clear, so the archive restores
// under another key or none; the caller seals the archive as a whole and calls
// Discard once it is written.
func (a *App) PrepareBackup() (parts BackupParts, err error) {
	dir, err := os.MkdirTemp(a.DataDir, backupSnapshotPrefix)
	if err != nil {
		return BackupParts{}, fmt.Errorf("could not make a folder for the snapshot: %w", err)
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	dbPath := filepath.Join(dir, "knightloader.db")
	// VACUUM INTO through the connection every other write goes through, never
	// a raw copy of the live file, which hands back a torn database if a task
	// settles mid-copy.
	if err := a.Store.BackupTo(dbPath); err != nil {
		return BackupParts{}, fmt.Errorf("could not snapshot the database: %w", err)
	}
	if err := store.OpenPasswordsIn(dbPath, a.AppKey); err != nil {
		return BackupParts{}, fmt.Errorf("could not open the task passwords in the snapshot: %w", err)
	}
	settingsJSON, err := json.MarshalIndent(a.Settings.Get(), "", "  ")
	if err != nil {
		return BackupParts{}, fmt.Errorf("could not encode settings: %w", err)
	}
	files, err := a.stateFiles()
	if err != nil {
		return BackupParts{}, err
	}
	return BackupParts{
		Manifest: backup.Manifest{
			Version:    buildinfo.Version,
			Deployment: buildinfo.Deployment,
			CreatedAt:  time.Now().UTC(),
			Files:      backup.StateFiles,
			KeyID:      a.AppKey.ID(),
		},
		Settings: settingsJSON,
		DBPath:   dbPath,
		Files:    files,
	}, nil
}

// Discard removes the snapshot.
func (p BackupParts) Discard() {
	os.RemoveAll(filepath.Dir(p.DBPath))
}

// removeBackupSnapshots takes out the snapshots a backup interrupted by a
// crash left in dataDir. Nothing else runs yet when it is called.
func removeBackupSnapshots(dataDir string) {
	left, _ := filepath.Glob(filepath.Join(dataDir, backupSnapshotPrefix+"*"))
	for _, dir := range left {
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("backup: could not remove the snapshot %s an interrupted backup left: %v", dir, err)
		}
	}
}

// stateFiles reads the state files this instance has. The sign-in's key and
// the credential key come in the clear; the others are read off the disk as
// they are, since none is sealed. The sign-in itself is in the database, so
// the old auth.json stays out, and a restore of this backup removes it.
func (a *App) stateFiles() (map[string][]byte, error) {
	files := map[string][]byte{}
	key, err := access.ReadKey(a.DataDir, a.AppKey)
	if err != nil {
		return nil, fmt.Errorf("could not read the sign-in's key: %w", err)
	}
	if key != nil {
		files[access.KeyFile] = []byte(hex.EncodeToString(key))
	}
	files[accounts.KeyringName] = a.Accounts.Keyring()
	for _, name := range backup.StateFiles {
		if _, ok := files[name]; ok || name == auth.FileName || name == access.KeyFile {
			continue
		}
		b, err := os.ReadFile(filepath.Join(a.DataDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("could not read %s: %w", name, err)
		}
		files[name] = b
	}
	return files, nil
}

// WriteBackup writes the archive for parts to w, sealed with the app key when
// the install has one. Sealing needs the whole archive, so a sealed one is
// built in memory and written in one piece.
func (a *App) WriteBackup(w io.Writer, parts BackupParts) error {
	if a.AppKey == nil {
		return backup.Build(w, parts.Manifest, parts.Settings, parts.DBPath, parts.Files)
	}
	var buf bytes.Buffer
	if err := backup.Build(&buf, parts.Manifest, parts.Settings, parts.DBPath, parts.Files); err != nil {
		return err
	}
	sealed, err := backup.Seal(a.AppKey, buf.Bytes())
	if err != nil {
		return fmt.Errorf("could not encrypt the backup: %w", err)
	}
	_, err = w.Write(sealed)
	return err
}

// FortressExport hands the archive Download backup sends to an app of the
// fortress that keeps backups, for fortress.Config.Export. It is staged next to
// the snapshot because the kit needs its length before it streams; without an
// app key it holds every secret in the clear, which is why the kit sends it
// only on the local network.
func (a *App) FortressExport(ctx context.Context, from kitfortress.Caller) (io.ReadCloser, int64, error) {
	parts, err := a.PrepareBackup()
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Create(filepath.Join(filepath.Dir(parts.DBPath), "export"))
	if err != nil {
		parts.Discard()
		return nil, 0, fmt.Errorf("could not stage the backup: %w", err)
	}
	export := &stagedExport{File: f, parts: parts}
	if err := a.WriteBackup(f, parts); err != nil {
		export.Close()
		return nil, 0, fmt.Errorf("could not build the backup: %w", err)
	}
	n, err := f.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		export.Close()
		return nil, 0, err
	}
	log.Printf("backup: handing a backup of %d bytes to %s on %s", n, from.App, from.Device)
	return export, n, nil
}

// FortressImport takes a backup an app of the fortress hands back, for
// fortress.Config.Import, the way an uploaded restore is taken: it is read to
// the end before anything happens, so a stream that breaks on the way leaves
// the instance as it was, then checked and staged for the next start.
func (a *App) FortressImport(ctx context.Context, from kitfortress.Caller, r io.Reader, n int64) error {
	if n > backup.MaxUploadBytes {
		return &kitfortress.Refusal{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	}
	data, err := io.ReadAll(io.LimitReader(r, backup.MaxUploadBytes+1))
	if err != nil {
		return err
	}
	if len(data) > backup.MaxUploadBytes {
		return &kitfortress.Refusal{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	}
	data, err = backup.Unseal(data, a.AppKey)
	switch {
	case errors.Is(err, backup.ErrNeedsKey):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "needs_app_key"}
	case errors.Is(err, backup.ErrWrongKey):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "wrong_app_key"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := backup.Stage(a.DataDir, data, buildinfo.Version, a.AppKey); err != nil {
		code := "invalid_backup"
		if errors.Is(err, store.ErrNewerSchema) {
			code = "newer_schema"
		}
		log.Printf("backup: refused the backup %s on %s handed back: %v", from.App, from.Device, err)
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: code}
	}
	log.Printf("backup: %s on %s handed back a backup of %d bytes, which applies at the next start", from.App, from.Device, len(data))
	if a.RequestExit != nil {
		a.RequestExit(true)
	}
	return nil
}

// stagedExport is a staged backup that takes its snapshot folder with it when
// it is closed.
type stagedExport struct {
	*os.File
	parts BackupParts
}

func (e *stagedExport) Close() error {
	err := e.File.Close()
	e.parts.Discard()
	return err
}

// autoBackupRetry is how long the schedule waits after a failed run. Trying
// on every tick would write a log line a minute about the same broken disk.
const autoBackupRetry = time.Hour

// AutoBackupSkippedLowSpace is why a run stood down: the data folder was
// under settings.DiskLowSpace. It is a code so the interface can translate
// it.
const AutoBackupSkippedLowSpace = "low-space"

// AutoBackupRun is the last scheduled run, whether it wrote a file, failed or
// stood down.
type AutoBackupRun struct {
	At    time.Time `json:"at"`
	File  string    `json:"file,omitempty"`
	Error string    `json:"error,omitempty"`
	// Skipped is AutoBackupSkippedLowSpace or empty, with the figures that
	// decided it.
	Skipped    string `json:"skipped,omitempty"`
	FreeBytes  int64  `json:"freeBytes,omitempty"`
	FloorBytes int64  `json:"floorBytes,omitempty"`
}

// AutoBackupState is the answer to GET /api/system/backups. Dir is a path on
// this machine, so the route stays off the group's forwarding list.
type AutoBackupState struct {
	Dir string `json:"dir"`
	// DefaultDir is where they go while settings.BackupDir is empty.
	DefaultDir string `json:"defaultDir"`
	// Files is newest first and never nil.
	Files   []backup.AutoFile `json:"files"`
	Running bool              `json:"running"`
	// NextRunAt is nil while the schedule is off.
	NextRunAt *time.Time     `json:"nextRunAt"`
	Last      *AutoBackupRun `json:"last"`
}

// autoBackupRunner is the schedule's state in this process. Losing it in a
// restart costs only the record of a failure, and the next run makes a new
// one.
type autoBackupRunner struct {
	mu      sync.Mutex
	running bool
	// ended counts the runs that have finished, so a reader of the folder
	// can tell whether one finished while it read.
	ended   int
	last    *AutoBackupRun
	retryAt time.Time
	// list stands in for backup.ListAuto in AutoBackupState in tests.
	list func(dir string) ([]backup.AutoFile, error)
}

// AutoBackupDir is the folder automatic backups are written to:
// settings.BackupDir, or the backups folder in the data directory.
func (a *App) AutoBackupDir() string {
	if dir := a.Settings.Get().BackupDir; dir != "" {
		return dir
	}
	return filepath.Join(a.DataDir, backup.AutoDirName)
}

// AutoBackupState lists the automatic backups and says when the next one is
// due and how the last run went.
func (a *App) AutoBackupState() AutoBackupState {
	cfg := a.Settings.Get()
	dir := a.AutoBackupDir()
	r := &a.autoBackup
	list := r.list
	if list == nil {
		list = backup.ListAuto
	}
	r.mu.Lock()
	ended := r.ended
	r.mu.Unlock()
	// The folder is read without the lock, which a slow share would otherwise
	// keep from the run and the health row for as long as the read takes. A
	// folder that cannot be read is the failure the run itself records, and
	// the card has to show that failure rather than none at all.
	files, _ := list(dir)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended != ended {
		// The run that finished may have written and pruned after the read,
		// and none can finish while the lock is held.
		files, _ = list(dir)
	}
	out := AutoBackupState{Dir: dir, DefaultDir: filepath.Join(a.DataDir, backup.AutoDirName), Files: files}
	if out.Files == nil {
		out.Files = []backup.AutoFile{}
	}
	out.Running = r.running
	if r.last != nil {
		last := *r.last
		out.Last = &last
	}
	if cfg.BackupAuto {
		next := backup.NextAuto(files, cfg.BackupIntervalDays)
		if r.retryAt.After(next) {
			next = r.retryAt
		}
		if now := time.Now(); next.Before(now) {
			next = now
		}
		out.NextRunAt = &next
	}
	return out
}

// runAutoBackupIfDue is the schedule, called once a minute from sweep(). The
// run itself goes on its own goroutine, because Close waits for upkeep.
func (a *App) runAutoBackupIfDue() {
	cfg := a.Settings.Get()
	if !cfg.BackupAuto {
		return
	}
	now := time.Now()
	r := &a.autoBackup
	r.mu.Lock()
	waiting := r.running || now.Before(r.retryAt)
	r.mu.Unlock()
	if waiting {
		return
	}

	dir := a.AutoBackupDir()
	files, err := backup.ListAuto(dir)
	if err != nil {
		a.finishAutoBackup(AutoBackupRun{At: now, Error: err.Error()})
		return
	}
	if now.Before(backup.NextAuto(files, cfg.BackupIntervalDays)) {
		return
	}
	// An unmeasurable disk is not a full one, so the run goes ahead then.
	if free, ok := diskspace.Free(a.DataDir); ok && cfg.DiskLowSpace > 0 && free < uint64(cfg.DiskLowSpace) {
		a.skipAutoBackup(now, int64(free), cfg.DiskLowSpace)
		return
	}

	r.mu.Lock()
	r.running = true
	r.mu.Unlock()
	a.spawn(func() { a.finishAutoBackup(a.makeAutoBackup(dir, cfg.BackupKeep)) })
}

// makeAutoBackup writes one automatic backup and removes the oldest beyond
// keep. A failed removal is logged and does not fail the run, since the new
// backup is there.
func (a *App) makeAutoBackup(dir string, keep int) AutoBackupRun {
	run := AutoBackupRun{At: time.Now()}
	file, err := backup.WriteAuto(dir, run.At, a.AppKey != nil, func(w io.Writer) error {
		parts, err := a.PrepareBackup()
		if err != nil {
			return err
		}
		defer parts.Discard()
		return a.WriteBackup(w, parts)
	})
	if err != nil {
		run.Error = err.Error()
		return run
	}
	run.File = file.Name
	removed, err := backup.PruneAuto(dir, keep)
	if err != nil {
		log.Printf("backup: wrote %s, but older automatic backups could not be removed: %v", file.Name, err)
	}
	log.Printf("backup: wrote the automatic backup %s (%d bytes) and removed %d older ones", file.Name, file.Bytes, len(removed))
	return run
}

// finishAutoBackup records a run and releases the claim. A failure holds the
// schedule back for autoBackupRetry.
func (a *App) finishAutoBackup(run AutoBackupRun) {
	r := &a.autoBackup
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = false
	r.ended++
	r.last = &run
	r.retryAt = time.Time{}
	if run.Error != "" {
		r.retryAt = run.At.Add(autoBackupRetry)
		log.Printf("backup: the automatic backup failed and is tried again in an hour: %s", run.Error)
	}
}

// skipAutoBackup records a run that stood down for lack of room. It logs once
// per stretch of low space and is checked again on every tick, since asking
// the disk costs nothing.
func (a *App) skipAutoBackup(at time.Time, free, floor int64) {
	r := &a.autoBackup
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil || r.last.Skipped != AutoBackupSkippedLowSpace {
		log.Printf("backup: the automatic backup waits: %s has %d bytes free, under the floor of %d", a.DataDir, free, floor)
	}
	r.last = &AutoBackupRun{At: at, Skipped: AutoBackupSkippedLowSpace, FreeBytes: free, FloorBytes: floor}
}

// backupSubsystem is the health row of the schedule: failed after a run that
// wrote nothing, degraded while it waits for room.
func (a *App) backupSubsystem(cfg settings.Settings) Subsystem {
	row := Subsystem{ID: SubsystemBackup, State: StateOK}
	if !cfg.BackupAuto {
		row.State = StateUnused
		return row
	}
	r := &a.autoBackup
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.last == nil:
	case r.last.Error != "":
		row.State, row.Detail, row.Remedy = StateFailed, r.last.Error, remedyBackupFailed
	case r.last.Skipped != "":
		row.State, row.Remedy = StateDegraded, remedyBackupLowSpace
	}
	return row
}
