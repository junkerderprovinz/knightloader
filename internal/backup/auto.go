package backup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
)

// AutoDirName is the folder in the data directory that automatic backups are
// written to.
const AutoDirName = "backups"

// A backup is named after the moment it was made, in UTC, so the names sort
// by time, and after what it holds. An automatic one is never mistaken for one
// made by hand, which the browser saves as knightloader-backup-....
const (
	autoPrefix     = "knightloader-auto-"
	downloadPrefix = "knightloader-backup-"
	autoStamp      = "20060102-150405"
	// lockedSuffix ends a backup locked with a password, the secrets in it,
	// and plainSuffix one made without them.
	lockedSuffix = "-locked" + LockedExt
	plainSuffix  = "-without-passwords.zip"
	// tempSuffix ends every file a run writes before it is complete. The dot
	// in front of the name keeps those files out of a file browser's view.
	tempSuffix = ".tmp"
)

// autoSuffixes are the ends of every name an automatic backup has had: locked,
// without its secrets, and the plain and sealed zip older builds wrote.
var autoSuffixes = []string{lockedSuffix, plainSuffix, ".zip", ".zip" + SealedExt}

// AutoFile is one automatic backup on disk.
type AutoFile struct {
	Name      string    `json:"name"`
	Bytes     int64     `json:"bytes"`
	CreatedAt time.Time `json:"createdAt"`
}

// AutoName is the file name of an automatic backup made at t, locked with a
// password or made without its secrets.
func AutoName(t time.Time, locked bool) string {
	return autoPrefix + backupName(t, locked)
}

// DownloadName is the file name of a backup downloaded at t.
func DownloadName(t time.Time, locked bool) string {
	return downloadPrefix + backupName(t, locked)
}

func backupName(t time.Time, locked bool) string {
	if locked {
		return t.UTC().Format(autoStamp) + lockedSuffix
	}
	return t.UTC().Format(autoStamp) + plainSuffix
}

// ParseAutoName reports when the automatic backup called name was made. It
// accepts only names AutoName produces, which is what keeps every other file
// in the folder safe from PruneAuto and a download route from reading
// anything else.
func ParseAutoName(name string) (time.Time, bool) {
	rest, ok := strings.CutPrefix(name, autoPrefix)
	if !ok {
		return time.Time{}, false
	}
	if len(rest) <= len(autoStamp) || !slices.Contains(autoSuffixes, rest[len(autoStamp):]) {
		return time.Time{}, false
	}
	stamp := rest[:len(autoStamp)]
	t, err := time.ParseInLocation(autoStamp, stamp, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// ListAuto returns the automatic backups in dir, newest first. A folder that
// does not exist yet holds none.
func ListAuto(dir string) ([]AutoFile, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("backup: could not read %s: %w", dir, err)
	}
	var files []AutoFile
	for _, e := range entries {
		created, ok := ParseAutoName(e.Name())
		if !ok || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			// Removed since the listing was read.
			continue
		}
		files = append(files, AutoFile{Name: e.Name(), Bytes: info.Size(), CreatedAt: created})
	}
	slices.SortFunc(files, func(a, b AutoFile) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return files, nil
}

// AutoSchedule is when automatic backups are due: at Hour:Minute on the day
// EveryDays days after the newest one.
type AutoSchedule struct {
	EveryDays    int
	Hour, Minute int
}

// NextAuto is when the next automatic backup is due after the newest of
// files, as ListAuto returns them. It is the zero time when there is none,
// which is due at once. Days are counted on the calendar in loc, so the time
// holds when the clocks change.
//
// The schedule is read off the files rather than kept anywhere, so a process
// that restarts every night neither backs up on every start nor never, and
// days missed while it was off add up to one backup, not several.
func NextAuto(files []AutoFile, s AutoSchedule, loc *time.Location) time.Time {
	if len(files) == 0 {
		return time.Time{}
	}
	day := files[0].CreatedAt.In(loc)
	return time.Date(day.Year(), day.Month(), day.Day()+s.EveryDays, s.Hour, s.Minute, 0, 0, loc)
}

// WriteAuto writes the automatic backup made at t into dir, from what write
// writes to the file it is given.
//
// The archive is renamed to its real name only once it is complete and
// synced, so a failed or killed run never leaves a file that looks finished,
// and whatever such a run left is removed first. Even without its secrets it
// holds the download list and the history, so only this account can read it.
func WriteAuto(dir string, t time.Time, locked bool, write func(w io.Writer) error) (AutoFile, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return AutoFile{}, fmt.Errorf("backup: could not create %s: %w", dir, err)
	}
	if err := removeTemps(dir); err != nil {
		return AutoFile{}, err
	}
	name := AutoName(t, locked)
	final := filepath.Join(dir, name)
	tmp := filepath.Join(dir, "."+name+tempSuffix)

	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return AutoFile{}, fmt.Errorf("backup: could not create %s: %w", tmp, err)
	}
	err = write(f)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = fsretry.Rename(tmp, final)
	}
	if err != nil {
		os.Remove(tmp)
		return AutoFile{}, err
	}
	info, err := os.Stat(final)
	if err != nil {
		return AutoFile{}, fmt.Errorf("backup: wrote %s but could not read it back: %w", final, err)
	}
	created, _ := ParseAutoName(name)
	return AutoFile{Name: name, Bytes: info.Size(), CreatedAt: created}, nil
}

// removeTemps deletes the files an interrupted WriteAuto left in dir.
func removeTemps(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("backup: could not read %s: %w", dir, err)
	}
	for _, e := range entries {
		n := e.Name()
		if !e.Type().IsRegular() || !strings.HasPrefix(n, "."+autoPrefix) || !strings.HasSuffix(n, tempSuffix) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("backup: could not remove the unfinished %s: %w", n, err)
		}
	}
	return nil
}

// PruneAuto deletes the oldest automatic backups in dir until keep are left,
// and returns the names it removed, newest first. A file whose name AutoName
// would not produce is never touched, a backup made by hand included.
func PruneAuto(dir string, keep int) ([]string, error) {
	files, err := ListAuto(dir)
	if err != nil || len(files) <= keep {
		return nil, err
	}
	var removed []string
	for _, f := range files[keep:] {
		if err := os.Remove(filepath.Join(dir, f.Name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return removed, fmt.Errorf("backup: could not remove %s: %w", f.Name, err)
		}
		removed = append(removed, f.Name)
	}
	return removed, nil
}

// LockKept locks the automatic backups in dir that anybody can read, which an
// install without a password and older versions wrote. A readable one goes only
// once the locked one beside it has been read back.
func LockKept(dir string, locks []PasswordLock, own *appkey.Key) error {
	files, err := ListAuto(dir)
	if err != nil {
		return err
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name, ".zip") {
			continue
		}
		if err := lockFileIn(dir, f, locks, own); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("backup: could not lock %s: %w", f.Name, err)
		}
	}
	return nil
}

func lockFileIn(dir string, f AutoFile, locks []PasswordLock, own *appkey.Key) error {
	path := filepath.Join(dir, f.Name)
	archive, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	locked, err := LockArchive(archive, locks, own)
	if err != nil {
		return err
	}
	beside := filepath.Join(dir, AutoName(f.CreatedAt, true))
	if err := fsretry.Replace(beside, locked, 0o600); err != nil {
		return err
	}
	if back, err := os.ReadFile(beside); err != nil || !bytes.Equal(back, locked) {
		return errors.Join(errors.New("the locked copy does not read back"), err)
	}
	return os.Remove(path)
}
