package app

// Backups: what goes into the archive, shared by the download route, the
// fortress and the schedule, and the schedule itself. While the app has a
// password (backup.Lock) an archive is locked to it and carries everything, or
// everything but the secrets with settings.BackupCredentials off. Without one
// it is readable and the secrets stay out.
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
	"github.com/junkerderprovinz/knightloader/internal/dbimage"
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
	// archive carries them, because a backup that cannot put a router or proxy
	// password back is not a backup, and with none otherwise.
	Settings []byte
	// DB is a consistent snapshot of the store in the clear. The task passwords
	// in it are readable or gone, as the secrets in Settings are.
	DB []byte
	// Files are the instance's state files (backup.StateFiles) it has, the
	// login and the credential key in the clear, or without
	// backup.SecretFiles.
	Files map[string][]byte
	// SecretsLeftOut is why the archive holds no secrets although a backup
	// password of version 3.2.0 is set.
	SecretsLeftOut string
	// locks are the passwords WriteBackup locks the archive to, none for one
	// that anybody can read.
	locks []backup.PasswordLock
}

// backupSnapshotPrefix starts the name of the folder each backup snapshots
// the store into, in the data directory: on the data volume, readable by this
// account alone, and never in a backup folder that may be shared.
const backupSnapshotPrefix = ".backup-snapshot-"

// PrepareBackup snapshots the store and collects the rest of an archive, which
// WriteBackup locks. Everything the install's key seals is put in the clear
// for a locked one, so that it restores on an install with another key.
func (a *App) PrepareBackup() (BackupParts, error) {
	locks, err := a.BackupLock.Locks()
	parts := BackupParts{locks: locks}
	// Only an install without a password still has that one, so its backup is
	// one without the secrets.
	if errors.Is(err, backup.ErrOlderPassword) {
		parts.SecretsLeftOut = err.Error()
	} else if err != nil {
		return BackupParts{}, fmt.Errorf("could not lock the backup: %w", err)
	}
	cfg := a.Settings.Get()
	secrets := parts.Locked() && cfg.BackupCredentials
	parts.Manifest = backup.Manifest{
		Version:    buildinfo.Version,
		Deployment: buildinfo.Deployment,
		CreatedAt:  time.Now().UTC(),
		Files:      backup.StateFiles,
		KeyID:      a.AppKey.ID(),
	}

	db, err := a.snapshot()
	if err != nil {
		return BackupParts{}, fmt.Errorf("could not snapshot the database: %w", err)
	}
	defer db.Close()
	if !secrets {
		tasks, err := store.StripSecretsIn(db.DB)
		if err != nil {
			return BackupParts{}, fmt.Errorf("could not take the secrets out of the snapshot: %w", err)
		}
		parts.Manifest.Files = backup.StateFilesWithoutSecrets()
		parts.Manifest.LeftOut = &backup.LeftOut{Settings: cfg.SecretGroups(), Tasks: tasks, Accounts: a.hasAccounts()}
		cfg = cfg.WithoutSecrets()
	} else if err := store.OpenPasswordsIn(db.DB, a.AppKey); err != nil {
		return BackupParts{}, fmt.Errorf("could not open the task passwords in the snapshot: %w", err)
	}
	if parts.DB, err = db.Bytes(); err != nil {
		return BackupParts{}, fmt.Errorf("could not read the snapshot: %w", err)
	}
	if parts.Settings, err = json.MarshalIndent(cfg, "", "  "); err != nil {
		return BackupParts{}, fmt.Errorf("could not encode settings: %w", err)
	}
	if parts.Files, err = a.stateFiles(secrets); err != nil {
		return BackupParts{}, err
	}
	return parts, nil
}

// snapshot copies the store into memory. It goes through the connection every
// other write goes through and never reads the live file, which could be torn
// by a task that settles meanwhile.
func (a *App) snapshot() (*dbimage.Image, error) {
	dir, err := os.MkdirTemp(a.DataDir, backupSnapshotPrefix)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "knightloader.db")
	if err := a.Store.BackupTo(path); err != nil {
		return nil, err
	}
	return dbimage.Read(path, a.AppKey)
}

// hasAccounts reports whether the credential store keeps an account somebody
// entered, beside what the pairing keeps there.
func (a *App) hasAccounts() bool {
	return slices.ContainsFunc(a.Accounts.Services(), func(service string) bool {
		return !slices.Contains(federation.PairingAccounts, service)
	})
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

// Locked reports whether the archive for parts opens only with a password.
func (p BackupParts) Locked() bool { return len(p.locks) > 0 }

// WriteBackup writes the archive for parts to w, locked where PrepareBackup
// found a password. Locking needs the whole archive, so a locked one is built
// in memory and written in one piece.
func (a *App) WriteBackup(w io.Writer, parts BackupParts) error {
	if !parts.Locked() {
		return backup.Build(w, parts.Manifest, parts.Settings, parts.DB, parts.Files)
	}
	var buf bytes.Buffer
	if err := backup.Build(&buf, parts.Manifest, parts.Settings, parts.DB, parts.Files); err != nil {
		return err
	}
	locked, err := backup.LockArchive(buf.Bytes(), parts.locks, a.AppKey)
	if err != nil {
		return fmt.Errorf("could not lock the backup: %w", err)
	}
	_, err = w.Write(locked)
	return err
}

// LockBackups locks the next backups to the password of account, and in the
// background the automatic ones already there that anybody can read. It is
// called with every password somebody sets or signs in with.
func (a *App) LockBackups(account, password string) error {
	was := a.BackupLock.On()
	if err := a.BackupLock.Set(account, password); err != nil {
		return err
	}
	if !was {
		a.spawn(a.lockKeptBackups)
	}
	return nil
}

func (a *App) lockKeptBackups() {
	locks, err := a.BackupLock.Locks()
	if err == nil && len(locks) > 0 {
		err = backup.LockKept(a.AutoBackupDir(), locks, a.AppKey)
	}
	if err != nil {
		log.Printf("backup: some older automatic backups stay readable until the next one is made: %v", err)
	}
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
// the fortress that keeps backups, for fortress.Config.Export. It is built in
// memory because the kit needs its length before it streams.
func (a *App) FortressExport(ctx context.Context, from kitfortress.Caller) (io.ReadCloser, int64, error) {
	parts, err := a.PrepareBackup()
	if err != nil {
		return nil, 0, err
	}
	if parts.SecretsLeftOut != "" {
		log.Printf("backup: the backup for %s on %s goes without the secrets: %s", from.App, from.Device, parts.SecretsLeftOut)
	}
	var buf bytes.Buffer
	if err := a.WriteBackup(&buf, parts); err != nil {
		return nil, 0, fmt.Errorf("could not build the backup: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	n := int64(buf.Len())
	log.Printf("backup: handing a backup of %d bytes to %s on %s", n, from.App, from.Device)
	return io.NopCloser(&buf), n, nil
}

// FortressImport takes a backup an app of the fortress hands back, for
// fortress.Config.Import, the way an uploaded restore is taken: it is read to
// the end before anything happens, so a stream that breaks on the way leaves
// the instance as it was, then checked and staged for the next start. A
// locked one has to be this install's own, since nobody is there to type the
// password of another.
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
	data, err = backup.OpenOwn(data, a.AppKey)
	switch {
	case errors.Is(err, backup.ErrNeedsKey):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "needs_app_key"}
	case errors.Is(err, backup.ErrWrongKey):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "wrong_app_key"}
	case errors.Is(err, backup.ErrLocked):
		return &kitfortress.Refusal{Status: http.StatusBadRequest, Code: "backup_locked"}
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
	// SecretsLeftOut is BackupParts.SecretsLeftOut.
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
	// Locked says the next backup opens only with a password.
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
	parts, err := a.PrepareBackup()
	if err != nil {
		run.Error = err.Error()
		return run
	}
	run.SecretsLeftOut = parts.SecretsLeftOut
	file, err := backup.WriteAuto(dir, run.At, parts.Locked(), func(w io.Writer) error { return a.WriteBackup(w, parts) })
	if err != nil {
		run.Error = err.Error()
		return run
	}
	run.File = file.Name
	a.lockKeptBackups()
	removed, err := backup.PruneAuto(dir, keep)
	if err != nil {
		log.Printf("backup: wrote %s, but older automatic backups could not be removed: %v", file.Name, err)
	}
	log.Printf("backup: wrote the automatic backup %s (%d bytes) and removed %d older ones", file.Name, file.Bytes, len(removed))
	switch {
	case parts.SecretsLeftOut != "":
		log.Printf("backup: %s holds no passwords or keys: %s", file.Name, parts.SecretsLeftOut)
	case !parts.Locked():
		log.Printf("backup: %s holds no passwords or keys, since KnightLoader has no password to lock it with", file.Name)
	case parts.Manifest.LeftOut != nil:
		log.Printf("backup: %s holds no passwords or keys, since the credentials are switched off for backups", file.Name)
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
