package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/diskspace"
)

// backupApp returns an app on dir with automatic backups on, every
// intervalDays, keeping keep of them.
func backupApp(t *testing.T, dir string, intervalDays, keep int) *App {
	t.Helper()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	cfg := a.Settings.Get()
	cfg.BackupAuto, cfg.BackupIntervalDays, cfg.BackupKeep = true, intervalDays, keep
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	return a
}

// sweepBackup runs the scheduled check once and waits for what it started.
func sweepBackup(t *testing.T, a *App) AutoBackupState {
	t.Helper()
	a.runAutoBackupIfDue()
	deadline := time.Now().Add(30 * time.Second)
	for {
		st := a.AutoBackupState()
		if !st.Running {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatal("the automatic backup was still running after 30 seconds")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func fileNames(files []backup.AutoFile) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out
}

func TestADueBackupWritesTheArchiveARestoreAccepts(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)

	st := sweepBackup(t, a)
	if len(st.Files) != 1 || st.Last == nil || st.Last.Error != "" {
		t.Fatalf("after one due sweep the state is %+v", st)
	}
	if st.Dir != filepath.Join(a.DataDir, backup.AutoDirName) {
		t.Errorf("dir = %s", st.Dir)
	}
	raw, err := os.ReadFile(filepath.Join(st.Dir, st.Files[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Stage(t.TempDir(), raw, buildinfo.Version, nil); err != nil {
		t.Errorf("a restore refuses the automatic backup: %v", err)
	}
	if st.NextRunAt == nil || st.NextRunAt.Before(time.Now().Add(23*time.Hour)) {
		t.Errorf("nextRunAt = %v, want a day after the backup", st.NextRunAt)
	}

	if again := sweepBackup(t, a); len(again.Files) != 1 {
		t.Errorf("a second sweep the same day wrote another backup: %v", fileNames(again.Files))
	}
}

func TestARestartDoesNotBackUpAgainBeforeTheInterval(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first := backupApp(t, dir, 7, 7)
	if st := sweepBackup(t, first); len(st.Files) != 1 {
		t.Fatalf("the first start wrote %v", fileNames(st.Files))
	}
	first.Close()

	second := backupApp(t, dir, 7, 7)
	if st := sweepBackup(t, second); len(st.Files) != 1 {
		t.Errorf("a restart wrote another backup within the interval: %v", fileNames(st.Files))
	}
}

func TestAnOldBackupOnDiskMakesTheNextOneDue(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	folder := filepath.Join(dir, backup.AutoDirName)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	old := backup.AutoName(time.Now().AddDate(0, 0, -8), false)
	if err := os.WriteFile(filepath.Join(folder, old), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := backupApp(t, dir, 7, 7)
	if st := sweepBackup(t, a); len(st.Files) != 2 {
		t.Errorf("a week and a day after the last backup the sweep left %v", fileNames(st.Files))
	}
}

func TestRetentionDeletesOnlyTheOldestAutomaticBackups(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	folder := filepath.Join(dir, backup.AutoDirName)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	var old []string
	for days := 10; days >= 8; days-- {
		old = append(old, backup.AutoName(time.Now().AddDate(0, 0, -days), false))
	}
	others := []string{"knightloader-backup-20260101-000000.zip", "mine.zip"}
	for _, name := range append(slices.Clone(old), others...) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	a := backupApp(t, dir, 7, 2)
	st := sweepBackup(t, a)
	if got, want := fileNames(st.Files), []string{st.Last.File, old[2]}; !slices.Equal(got, want) {
		t.Errorf("kept %v, want %v", got, want)
	}
	for _, name := range others {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Errorf("%s, which KnightLoader did not write as an automatic backup, is gone: %v", name, err)
		}
	}
}

func TestAutomaticBackupsAreOffByDefault(t *testing.T) {
	t.Parallel()
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	st := sweepBackup(t, a)
	if len(st.Files) != 0 || st.Last != nil || st.NextRunAt != nil {
		t.Errorf("with the shipped settings the sweep did something: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, backup.AutoDirName)); !os.IsNotExist(err) {
		t.Errorf("the backups folder exists on an install that never asked for one: %v", err)
	}
	if row := a.backupSubsystem(a.Settings.Get()); row.State != StateUnused {
		t.Errorf("the health row reads %s", row.State)
	}
}

func TestTheIntervalAloneDoesNotSwitchBackupsOn(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)
	cfg := a.Settings.Get()
	cfg.BackupAuto = false
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	if st := sweepBackup(t, a); len(st.Files) != 0 || st.NextRunAt != nil {
		t.Errorf("with the switch off the sweep left %+v", st)
	}
}

func TestAChosenFolderGetsTheBackupsAndKeepsEverythingElse(t *testing.T) {
	t.Parallel()
	shared := filepath.Join(t.TempDir(), "share")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	theirs := []string{"holiday.jpg", "knightloader-backup-20260101-000000.zip", "knightloader-auto-notes.txt"}
	for _, name := range theirs {
		if err := os.WriteFile(filepath.Join(shared, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := backup.AutoName(time.Now().AddDate(0, 0, -3), false)
	if err := os.WriteFile(filepath.Join(shared, old), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := backupApp(t, t.TempDir(), 1, 1)
	cfg := a.Settings.Get()
	cfg.BackupDir = shared
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}

	st := sweepBackup(t, a)
	if st.Dir != shared || len(st.Files) != 1 || st.Files[0].Name != st.Last.File {
		t.Fatalf("after a sweep into %s the state is %+v", shared, st)
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, backup.AutoDirName)); !os.IsNotExist(err) {
		t.Errorf("the default folder was made although another was chosen: %v", err)
	}
	for _, name := range theirs {
		if _, err := os.Stat(filepath.Join(shared, name)); err != nil {
			t.Errorf("%s in the shared folder is gone: %v", name, err)
		}
	}
	if again := sweepBackup(t, a); len(again.Files) != 1 {
		t.Errorf("the next sweep counted from somewhere else and wrote %v", fileNames(again.Files))
	}
}

// A run can end after the state has read the folder but before it looks at
// the run. Once the state says the run is over, it lists what the run left.
func TestTheStateListsWhatARunThatEndedDuringTheReadLeft(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 1)
	dir := a.AutoBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := backup.AutoName(time.Now().AddDate(0, 0, -3), false)
	if err := os.WriteFile(filepath.Join(dir, old), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &a.autoBackup
	r.mu.Lock()
	r.running = true
	r.mu.Unlock()
	var run AutoBackupRun
	r.list = func(dir string) ([]backup.AutoFile, error) {
		files, err := backup.ListAuto(dir)
		if run.At.IsZero() {
			run = a.makeAutoBackup(dir, 1)
			a.finishAutoBackup(run)
		}
		return files, err
	}

	st := a.AutoBackupState()
	if run.File == "" {
		t.Fatalf("the run wrote nothing: %s", run.Error)
	}
	if got := fileNames(st.Files); st.Running || !slices.Equal(got, []string{run.File}) {
		t.Errorf("after the run the state reads running %v with %v, want %s alone", st.Running, got, run.File)
	}
}

func TestABackupBelowTheLowSpaceFloorIsSkippedAndSaysWhy(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)
	if _, ok := diskspace.Free(a.DataDir); !ok {
		t.Skip("this platform cannot measure free space")
	}
	cfg := a.Settings.Get()
	cfg.DiskLowSpace = 1_000_000_000_000_000
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}

	st := sweepBackup(t, a)
	if len(st.Files) != 0 {
		t.Errorf("a backup was written below the floor: %v", fileNames(st.Files))
	}
	if st.Last == nil || st.Last.Skipped != AutoBackupSkippedLowSpace || st.Last.FloorBytes != cfg.DiskLowSpace {
		t.Errorf("last = %+v, want a low-space skip naming the floor", st.Last)
	}
	if row := a.backupSubsystem(cfg); row.State != StateDegraded || row.Remedy != remedyBackupLowSpace {
		t.Errorf("the health row reads %+v", row)
	}

	cfg.DiskLowSpace = 0
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	if st := sweepBackup(t, a); len(st.Files) != 1 || st.Last.Skipped != "" {
		t.Errorf("with room again the next sweep left %+v", st)
	}
}

func TestAFailedBackupIsReportedAndWaitsBeforeTheNextTry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// A file where the folder should be, so the folder cannot be made.
	if err := os.WriteFile(filepath.Join(dir, backup.AutoDirName), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := backupApp(t, dir, 1, 7)

	st := sweepBackup(t, a)
	if st.Last == nil || st.Last.Error == "" {
		t.Fatalf("last = %+v, want the failure", st.Last)
	}
	if st.NextRunAt == nil || st.NextRunAt.Before(time.Now().Add(autoBackupRetry-time.Minute)) {
		t.Errorf("nextRunAt = %v, want about %s from now", st.NextRunAt, autoBackupRetry)
	}
	if row := a.backupSubsystem(a.Settings.Get()); row.State != StateFailed || row.Detail != st.Last.Error {
		t.Errorf("the health row reads %+v", row)
	}
	failedAt := st.Last.At
	if again := sweepBackup(t, a); !again.Last.At.Equal(failedAt) {
		t.Errorf("the next sweep tried again at once, at %v", again.Last.At)
	}
}

func TestAChosenFolderThatCannotBeMadeFailsTheRun(t *testing.T) {
	t.Parallel()
	blocker := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(blocker, []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := backupApp(t, t.TempDir(), 1, 7)
	cfg := a.Settings.Get()
	cfg.BackupDir = filepath.Join(blocker, "backups")
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	st := sweepBackup(t, a)
	if st.Last == nil || st.Last.Error == "" {
		t.Errorf("last = %+v, want the failure", st.Last)
	}
	if row := a.backupSubsystem(a.Settings.Get()); row.State != StateFailed {
		t.Errorf("the health row reads %+v", row)
	}
}

func TestWithAnAppKeyTheAutomaticBackupIsSealed(t *testing.T) {
	t.Parallel()
	a := backupApp(t, t.TempDir(), 1, 7)
	key, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	a.AppKey = key

	st := sweepBackup(t, a)
	if len(st.Files) != 1 || filepath.Ext(st.Files[0].Name) != backup.SealedExt {
		t.Fatalf("with an app key the backup is %v", fileNames(st.Files))
	}
	raw, err := os.ReadFile(filepath.Join(st.Dir, st.Files[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Unseal(raw, nil); err == nil {
		t.Error("the sealed backup opens without the key")
	}
	archive, err := backup.Unseal(raw, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Stage(t.TempDir(), archive, buildinfo.Version, nil); err != nil {
		t.Errorf("a restore with the key refuses the backup: %v", err)
	}
}

// The snapshot holds the task passwords in the clear, so it is made in a
// private folder of the data directory and gone once the backup is written,
// and one a crash left behind goes at the next start.
func TestTheSnapshotNeverOutlivesTheBackup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stale := filepath.Join(dir, backupSnapshotPrefix+"crashed")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	a := backupApp(t, dir, 1, 7)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the snapshot a crash left behind is still there: %v", err)
	}

	parts, err := a.PrepareBackup()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(parts.DBPath)) != dir {
		t.Errorf("the snapshot %s is not in a folder of the data directory", parts.DBPath)
	}
	if info, err := os.Stat(filepath.Dir(parts.DBPath)); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("the snapshot's folder is %v, %v", info, err)
	}
	parts.Discard()

	st := sweepBackup(t, a)
	if len(st.Files) != 1 {
		t.Fatalf("the sweep wrote %v", fileNames(st.Files))
	}
	entries, _ := os.ReadDir(st.Dir)
	if len(entries) != 1 {
		t.Errorf("the backup folder holds %d entries, want only the backup", len(entries))
	}
	if left, _ := filepath.Glob(filepath.Join(dir, backupSnapshotPrefix+"*")); len(left) != 0 {
		t.Errorf("snapshots left in the data directory: %v", left)
	}
}
