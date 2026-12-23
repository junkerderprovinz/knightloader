package app

// Backups: what goes into the archive, shared by the download route, the
// fortress and the schedule, and the schedule itself. An archive carries the
// secrets only locked with a password: the one typed for a download, or the
// backup password (backup.Lock) for an automatic backup, an export and the
// fortress while settings.BackupCredentials lets them in. Without one they stay out.
// The schedule keeps no record of its own: when the next backup is due is
// read off the newest file in its folder, so a restart changes nothing about
// it.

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
	"slices"
	"sync"
	"time"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/diskspace"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

// BackupParts are what a backup archive is built from.
type BackupParts struct {
	Manifest backup.Manifest
	// Settings is settings.json, with every secret in the clear when the
	// archive is locked, because a backup that cannot put a router or proxy
	// password back is not a backup, and with none otherwise.
	Settings []byte
	// DBPath is a consistent snapshot of the store, never the live file, in a
	// folder of its own that Discard removes. The task passwords in it are in
	// the clear or gone, as the secrets in Settings are.
	DBPath string
	// Files are the instance's state files (backup.StateFiles) it has, the
	// login and the credential key in the clear, or without
	// backup.SecretFiles.
	Files map[string][]byte
	// password is what WriteBackup locks the archive with, empty for one
	// without the secrets.
	password string
}

// backupSnapshotPrefix starts the name of the folder each backup snapshots
// the store into, in the data directory: on the data volume, readable by this
// account alone, and never in a backup folder that may be shared.
const backupSnapshotPrefix = ".backup-snapshot-"

// PrepareBackup snapshots the store and collects the rest of an archive,
// which WriteBackup locks with password. With a password everything the app
// key seals is put in the clear, so the archive restores under another key or
// none. Without one every secret is left out. The caller calls Discard once
// the archive is written.
func (a *App) PrepareBackup(password string) (parts BackupParts, err error) {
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
	parts = BackupParts{
		Manifest: backup.Manifest{
			Version:    buildinfo.Version,
			Deployment: buildinfo.Deployment,
			CreatedAt:  time.Now().UTC(),
			Files:      backup.StateFiles,
			KeyID:      a.AppKey.ID(),
		},
		DBPath:   dbPath,
		password: password,
	}
	cfg := a.Settings.Get()
	if password == "" {
		tasks, err := store.StripSecretsIn(dbPath)
		if err != nil {
			return BackupParts{}, fmt.Errorf("could not take the secrets out of the snapshot: %w", err)
		}
		parts.Manifest.Files = backup.StateFilesWithoutSecrets()
		parts.Manifest.LeftOut = &backup.LeftOut{Settings: cfg.SecretGroups(), Tasks: tasks, Accounts: a.hasAccounts()}
		cfg = cfg.WithoutSecrets()
	} else if err := store.OpenPasswordsIn(dbPath, a.AppKey); err != nil {
		return BackupParts{}, fmt.Errorf("could not open the task passwords in the snapshot: %w", err)
	}
	if parts.Settings, err = json.MarshalIndent(cfg, "", "  "); err != nil {
		return BackupParts{}, fmt.Errorf("could not encode settings: %w", err)
	}
	if parts.Files, err = a.stateFiles(password != ""); err != nil {
		return BackupParts{}, err
	}
	return parts, nil
}

// hasAccounts reports whether the credential store keeps an account somebody
// entered, beside what the pairing keeps there.
func (a *App) hasAccounts() bool {
	return slices.ContainsFunc(a.Accounts.Services(), func(service string) bool {
		return !slices.Contains(federation.PairingAccounts, service)
	})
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

// stateFiles reads the state files this instance has, with the secret ones
// or without them (backup.SecretFiles). The sign-in's key and the credential
// key come in the clear; the others are read off the disk. The sign-in itself
// is in the database, so the old auth.json stays out, and a restore of this
// backup removes it.
func (a *App) stateFiles(secrets bool) (map[string][]byte, error) {
	files := map[string][]byte{}
	if !secrets {
		for _, name := range backup.StateFilesWithoutSecrets() {
			if err := readStateFile(files, a.DataDir, name); err != nil {
				return nil, err
			}
		}
		return files, nil
	}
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
		if err := readStateFile(files, a.DataDir, name); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// readStateFile adds the state file name in dataDir to files, unless the
// instance has none.
func readStateFile(files map[string][]byte, dataDir, name string) error {
	b, err := sealed.ReadFile(filepath.Join(dataDir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("could not read %s: %w", name, err)
	}
	files[name] = b
	return nil
}

// Locked reports whether the archive for parts carries the secrets, locked
// with a password.
func (p BackupParts) Locked() bool { return p.password != "" }

// WriteBackup writes the archive for parts to w, locked with the password
// PrepareBackup was given. Locking needs the whole archive, so a locked one is
// built in memory and written in one piece.
func (a *App) WriteBackup(w io.Writer, parts BackupParts) error {
	if !parts.Locked() {
		return backup.Build(w, parts.Manifest, parts.Settings, parts.DBPath, parts.Files)
	}
	var buf bytes.Buffer
	if err := backup.Build(&buf, parts.Manifest, parts.Settings, parts.DBPath, parts.Files); err != nil {
		return err
	}
	locked, err := backup.LockArchive(buf.Bytes(), parts.password)
	if err != nil {
		return fmt.Errorf("could not lock the backup: %w", err)
	}
	_, err = w.Write(locked)
	return err
}

// SetBackupPassword sets the password the automatic backups and the fortress
// export are locked with, or removes it when password is empty.
func (a *App) SetBackupPassword(password string) error {
	return a.BackupLock.Set(password)
}

// ExportPassword is the password a download is locked with: typed when one
// was, otherwise what the schedule would lock with, so the export asks for
// nothing the schedule already knows.
func (a *App) ExportPassword(typed string) string {
	if typed != "" {
		return typed
	}
	password, _ := a.backupPassword()
	return password
}

// backupPassword is what the automatic backups and the fortress export lock
// with: the backup password while backups carry the stored passwords
// (settings.BackupCredentials), and none otherwise. One that does not open
// comes back as none, with why: the backup then goes without the secrets
// rather than not at all.
func (a *App) backupPassword() (password, leftOut string) {
	if !a.Settings.Get().BackupCredentials {
		return "", ""
	}
	password, err := a.BackupLock.Password()
	if err != nil {
		return "", err.Error()
	}
	return password, ""
}

// RestoreLive is what a restore check needs to know of this instance.
func (a *App) RestoreLive() (backup.Live, error) {
	password, err := a.Store.SignInHasPassword()
	if err != nil {
		return backup.Live{}, err
	}
	tasks, err := a.Store.TasksWithPasswords()
	if err != nil {
		return backup.Live{}, err
	}
	return backup.Live{
		Key:           a.AppKey,
		Password:      password,
		Settings:      a.Settings.Get(),
		Accounts:      a.hasAccounts(),
		TaskPasswords: tasks,
	}, nil
}

// FortressExport hands the archive an automatic backup writes to an app of
// the fortress that keeps backups, for fortress.Config.Export: locked with the
// backup password, or without the secrets. It is staged next to the snapshot
// because the kit needs its length before it streams.
func (a *App) FortressExport(ctx context.Context, from kitfortress.Caller) (io.ReadCloser, int64, error) {
	password, leftOut := a.backupPassword()
	if leftOut != "" {
		log.Printf("backup: the backup for %s on %s goes without the secrets: %s", from.App, from.Device, leftOut)
	}
	parts, err := a.PrepareBackup(password)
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
// the instance as it was, then checked and staged for the next start. A
// locked one opens with the backup password, as FortressExport locked it.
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
	password, _ := a.BackupLock.Password()
	data, err = backup.Open(data, password, a.AppKey)
	switch {
	case errors.Is(err, backup.ErrNeedsKey):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "needs_app_key"}
	case errors.Is(err, backup.ErrWrongKey):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "wrong_app_key"}
	case errors.Is(err, backup.ErrLocked):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "backup_locked"}
	case errors.Is(err, backup.ErrLockPassword):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "wrong_backup_password"}
	case err != nil:
		log.Printf("backup: refused the backup %s on %s handed back: %v", from.App, from.Device, err)
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "invalid_backup"}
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
	// SecretsLeftOut says why a backup written while a backup password is
	// set holds no secrets.
	SecretsLeftOut string `json:"secretsLeftOut,omitempty"`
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
	// Locked says a backup password locks the secrets in each backup. The
	// password itself never leaves the instance.
	Locked bool `json:"locked"`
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
	out.Locked = a.BackupLock.On()
	if r.last != nil {
		last := *r.last
		out.Last = &last
	}
	if cfg.BackupAuto {
		next := backup.NextAuto(files, autoSchedule(cfg), time.Local)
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
	if now.Before(backup.NextAuto(files, autoSchedule(cfg), time.Local)) {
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

// autoSchedule is the schedule cfg sets. Settings are sanitised on every load
// and save, so BackupAt always reads.
func autoSchedule(cfg settings.Settings) backup.AutoSchedule {
	at, _ := time.Parse(settings.BackupClockLayout, cfg.BackupAt)
	return backup.AutoSchedule{EveryDays: cfg.BackupIntervalDays, Hour: at.Hour(), Minute: at.Minute()}
}

// makeAutoBackup writes one automatic backup and removes the oldest beyond
// keep. A failed removal is logged and does not fail the run, since the new
// backup is there.
func (a *App) makeAutoBackup(dir string, keep int) AutoBackupRun {
	run := AutoBackupRun{At: time.Now()}
	password, leftOut := a.backupPassword()
	run.SecretsLeftOut = leftOut
	file, err := backup.WriteAuto(dir, run.At, password != "", func(w io.Writer) error {
		parts, err := a.PrepareBackup(password)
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
	switch {
	case leftOut != "":
		log.Printf("backup: %s holds no passwords or keys, since the backup password does not open: %s", file.Name, leftOut)
	case password == "" && !a.Settings.Get().BackupCredentials:
		log.Printf("backup: %s holds no passwords or keys, since the credentials are switched off for backups", file.Name)
	case password == "":
		log.Printf("backup: %s holds no passwords or keys, since no backup password is set", file.Name)
	}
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
