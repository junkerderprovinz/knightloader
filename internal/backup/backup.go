// Package backup builds the downloadable snapshot an install can be restored
// from, and validates and stages an uploaded one.
//
// The snapshot is the SQLite store, settings.json, which also holds the rule
// sets and the schedule, and the state files that make up the rest of the
// instance (StateFiles). While the app has a password every secret in it is in
// the clear, so it restores on an install with another key, and the archive as
// a whole is locked to the password instead (Lock, LockArchive). Without one
// the secrets stay out (LeftOut), and its restore keeps the instance's own. A
// restore never replaces the live files, since the running process holds them
// open (Windows refuses the replacement, and the single-connection store
// cannot be told to reopen). Stage validates an upload against a throwaway
// copy and leaves the result for ApplyPending to put in place at the next
// start-up, before anything in the data directory is opened.
package backup

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/dbimage"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/store"
	"golang.org/x/mod/semver"
)

// The zip entry names, which are also the file names in the staging and data
// directories.
const (
	dbEntry       = "knightloader.db"
	settingsEntry = "settings.json"
	manifestEntry = "manifest.json"
)

// MaxUploadBytes bounds an uploaded bundle, and everything read out of one
// together. An install with years of history is a few megabytes.
const MaxUploadBytes = 512 << 20

// The bounds of single entries, since the size an uploaded entry declares
// cannot be trusted (a decompression bomb). The database takes what is left
// of MaxUploadBytes and is read to a file rather than into memory.
const (
	maxSettingsBytes  = 16 << 20
	maxStateFileBytes = 4 << 20
)

const (
	// pendingDirName is where a validated restore waits for the next
	// start-up.
	pendingDirName = "restore-pending"
	// stagingDirName is where Stage assembles a restore. It is renamed to
	// pendingDirName only once complete, so ApplyPending never sees a
	// half-written attempt.
	stagingDirName = "restore-pending.staging"
	// readyDirName is where ApplyPending seals the staged files with the
	// running instance's key before any of them replaces a live one.
	readyDirName = "restore-ready"
	// previousDirName holds the live files a restore replaces until every new
	// one is in place, so a failed swap can put them back.
	previousDirName = "restore-previous"
	// pendingArchive is the file in pendingDirName: the validated bundle,
	// sealed with the instance's key, since it holds every secret of the
	// backup in the clear.
	pendingArchive = "archive"
	// appliedMarker joins pendingArchive once the restore is in place. A
	// staged copy that could not be removed then is only cleared at the next
	// start-up, never applied over what has changed since.
	appliedMarker = "applied"
)

// Manifest identifies one bundle: what build made it and when.
type Manifest struct {
	Version    string    `json:"version"`
	Deployment string    `json:"deployment"`
	CreatedAt  time.Time `json:"createdAt"`
	// Files are the state files the bundle speaks for. It carries those the
	// instance had, and a restore removes the live copy of the others.
	Files []string `json:"files,omitempty"`
	// KeyID is the ID of the app key the login password was set under
	// (appkey.Key.ID), empty without a key.
	KeyID string `json:"keyId,omitempty"`
	// LeftOut is set on a bundle made without its secrets.
	LeftOut *LeftOut `json:"leftOut,omitempty"`
}

// LeftOut is what a bundle made without its secrets did not carry. Its
// restore keeps the instance's own where the instance has them, and Check
// says which of the others have to be entered again.
type LeftOut struct {
	// Settings are the groups of secrets settings.json held
	// (settings.Settings.SecretGroups).
	Settings []string `json:"settings,omitempty"`
	// Tasks are the tasks whose archive or download password stayed out.
	Tasks []string `json:"tasks,omitempty"`
	// Accounts is whether the instance kept stored accounts.
	Accounts bool `json:"accounts,omitempty"`
}

// ReEnterAccounts is the stored accounts in Report.ReEnter, beside the groups
// of settings.SecretGroups. The task passwords count as
// settings.SecretsArchivePasswords.
const ReEnterAccounts = "accounts"

// Build writes one backup archive to w.
//
// settingsJSON and files carry every secret in the clear, unless the manifest
// says they were left out, because a restore that cannot put them back is not
// a restore. The caller locks the archive. Its route is responsible for
// requiring a session. db is the content of a consistent snapshot of the
// store in the clear. files maps names out of StateFiles to their content.
func Build(w io.Writer, manifest Manifest, settingsJSON, db []byte, files map[string][]byte) (err error) {
	zw := zip.NewWriter(w)
	defer func() {
		if cerr := zw.Close(); err == nil {
			err = cerr
		}
	}()

	mf, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("backup: encode manifest: %w", err)
	}
	if err := writeEntry(zw, manifestEntry, mf); err != nil {
		return err
	}
	if err := writeEntry(zw, settingsEntry, settingsJSON); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := writeEntry(zw, name, files[name]); err != nil {
			return err
		}
	}

	return writeEntry(zw, dbEntry, db)
}

func writeEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf("backup: add %s: %w", name, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("backup: write %s: %w", name, err)
	}
	return nil
}

// Stage validates an uploaded bundle and, once every check has passed, writes
// it into dataDir for ApplyPending, sealed with key. Nothing under dataDir is
// touched before that final step.
//
// A bundle made by a newer version than runningVersion is refused. The
// comparison is skipped when either side is not a release version, such as
// "dev".
func Stage(dataDir string, zipBytes []byte, runningVersion string, key *appkey.Key) (Manifest, error) {
	u, err := validate(zipBytes, runningVersion)
	if err != nil {
		return Manifest{}, err
	}
	if err := stageArchive(dataDir, u, key); err != nil {
		return Manifest{}, err
	}
	return u.manifest, nil
}

// What a restore does with the login, as Check reports it.
const (
	// LoginRestored is the backup's password replacing this instance's.
	LoginRestored = "restored"
	// LoginKept is this instance keeping its own password, because the backup
	// has none it could check.
	LoginKept = "kept"
	// LoginNone is an instance without a password after the restore: neither
	// side has one it could check.
	LoginNone = "none"
)

// Report is what Check finds in an upload.
type Report struct {
	Manifest Manifest `json:"manifest"`
	// Paired is whether the instance the backup was made on was in a pairing
	// group, whose identity the restore takes over.
	Paired bool `json:"paired"`
	// Login is LoginRestored, LoginKept or LoginNone.
	Login string `json:"login"`
	// WithoutSecrets is whether the backup was made without its secrets.
	WithoutSecrets bool `json:"withoutSecrets,omitempty"`
	// ReEnter names the secrets such a backup left out that this instance
	// has none of to keep: ReEnterAccounts and groups of
	// settings.SecretGroups.
	ReEnter []string `json:"reEnter,omitempty"`
}

// Live is what Check needs to know of the instance a restore would replace.
type Live struct {
	Key *appkey.Key
	// Password is whether it has a login password.
	Password bool
	Settings settings.Settings
	// Accounts is whether it keeps stored accounts.
	Accounts bool
	// TaskPasswords are the tasks that keep a password.
	TaskPasswords []string
}

// Check validates an uploaded bundle as Stage does and writes nothing, so a
// restore can be confirmed knowing what it brings.
func Check(zipBytes []byte, runningVersion string, live Live) (Report, error) {
	u, err := validate(zipBytes, runningVersion)
	if err != nil {
		return Report{}, err
	}
	lo := u.manifest.LeftOut
	if lo != nil {
		reEnter, err := secretsToEnter(u, lo, live)
		if err != nil {
			return Report{}, err
		}
		login := LoginNone
		if live.Password {
			login = LoginKept
		}
		return Report{Manifest: u.manifest, Login: login, WithoutSecrets: true, ReEnter: reEnter}, nil
	}
	login := LoginRestored
	if !u.signIn {
		if login, err = loginOutcome(u.files[auth.FileName], u.manifest.KeyID, live.Key, live.Password); err != nil {
			return Report{}, err
		}
	}
	group, ok := u.files["group.json"]
	return Report{Manifest: u.manifest, Paired: ok && federation.GroupJoined(group), Login: login}, nil
}

// secretsToEnter is Report.ReEnter: what lo says stayed out that live cannot
// fill in, in the order the confirmation lists it.
func secretsToEnter(u upload, lo *LeftOut, live Live) ([]string, error) {
	_, missing, err := settings.KeepSecrets(u.settings, live.Settings)
	if err != nil {
		return nil, fmt.Errorf("the backup's settings.json cannot be read: %w", err)
	}
	var out []string
	if lo.Accounts && !live.Accounts {
		out = append(out, ReEnterAccounts)
	}
	for _, group := range lo.Settings {
		if slices.Contains(missing, group) && !slices.Contains(out, group) {
			out = append(out, group)
		}
	}
	lost := slices.ContainsFunc(lo.Tasks, func(id string) bool { return !slices.Contains(live.TaskPasswords, id) })
	if lost && !slices.Contains(out, settings.SecretsArchivePasswords) {
		out = append(out, settings.SecretsArchivePasswords)
	}
	return out, nil
}

// loginOutcome decides what a restore does with the login, from the backup's
// auth.json (nil when it has none). A password only replaces this instance's
// when it can be checked here, and no password never replaces one, which
// would leave the instance open to whoever reaches it.
func loginOutcome(state []byte, keyID string, key *appkey.Key, livePassword bool) (string, error) {
	if state != nil {
		set, needsKey, err := auth.PasswordIn(state)
		if err != nil {
			return "", err
		}
		if set && (!needsKey || keyID == key.ID()) {
			return LoginRestored, nil
		}
	}
	if livePassword {
		return LoginKept, nil
	}
	return LoginNone, nil
}

// upload is a bundle that passed every check.
type upload struct {
	manifest     Manifest
	settings, db []byte
	files        map[string][]byte
	// signIn is whether the database brings the kit's sign-in with a password.
	signIn bool
}

func validate(zipBytes []byte, runningVersion string) (upload, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return upload{}, fmt.Errorf("this is not a valid backup archive: %w", err)
	}
	budget := int64(MaxUploadBytes)

	manifestRaw, err := readEntry(zr, manifestEntry, maxStateFileBytes, &budget)
	if err != nil {
		return upload{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return upload{}, fmt.Errorf("the backup's manifest.json is not readable: %w", err)
	}

	settingsRaw, err := readEntry(zr, settingsEntry, maxSettingsBytes, &budget)
	if err != nil {
		return upload{}, err
	}
	// Decoding into the real struct catches a type mismatch from a truncated
	// or hand-edited file here, where the upload can still be named.
	var probe settings.Settings
	if err := json.Unmarshal(settingsRaw, &probe); err != nil {
		return upload{}, fmt.Errorf("the backup's settings.json does not match this build's settings shape: %w", err)
	}

	dbRaw, signIn, err := cleanDatabase(zr, budget)
	if err != nil {
		return upload{}, err
	}
	budget -= int64(len(dbRaw))

	if semver.IsValid(manifest.Version) && semver.IsValid(runningVersion) &&
		semver.Compare(manifest.Version, runningVersion) > 0 {
		return upload{}, fmt.Errorf(
			"this backup was made by %s, which is newer than the %s this server is running; "+
				"upgrade the server first, then restore", manifest.Version, runningVersion)
	}

	files, err := readStateFiles(zr, manifest.Files, &budget)
	if err != nil {
		return upload{}, err
	}

	return upload{manifest: manifest, settings: settingsRaw, db: dbRaw, files: files, signIn: signIn}, nil
}

// readEntry reads one zip entry of at most limit bytes and takes it off
// budget, the uncompressed bytes the whole upload may still yield.
func readEntry(zr *zip.Reader, name string, limit int64, budget *int64) ([]byte, error) {
	f, err := zr.Open(name)
	if err != nil {
		return nil, fmt.Errorf("the backup is missing %s; it is not one this build can restore from", name)
	}
	defer f.Close()
	limit = min(limit, *budget)
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("could not read %s from the backup: %w", name, err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("the backup's %s is larger than this build takes", name)
	}
	*budget -= int64(len(b))
	return b, nil
}

// cleanDatabase reads the upload's database, at most limit bytes, checks that
// it passes SQLite's integrity check and has a tasks table, and returns it
// stripped (see stripDatabase). All of it happens in memory.
func cleanDatabase(zr *zip.Reader, limit int64) (b []byte, signIn bool, err error) {
	if b, err = readEntry(zr, dbEntry, limit, &limit); err != nil {
		return nil, false, err
	}
	db, err := dbimage.New(b)
	if err != nil {
		return nil, false, fmt.Errorf("the backup's database could not be opened: %w", err)
	}
	defer db.Close()
	if err := checkDatabase(db); err != nil {
		return nil, false, err
	}
	if err := stripDatabase(db); err != nil {
		return nil, false, fmt.Errorf("the backup's database could not be cleaned: %w", err)
	}
	if signIn, err = store.SignInPasswordIn(db.DB); err != nil {
		return nil, false, fmt.Errorf("the backup's sign-in could not be read: %w", err)
	}
	b, err = db.Bytes()
	return b, signIn, err
}

func checkDatabase(db *dbimage.Image) error {
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return fmt.Errorf("the backup's database could not be read: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("the backup's database failed its integrity check: %s", result)
	}

	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='tasks'`).Scan(&n); err != nil {
		return fmt.Errorf("the backup's database could not be read: %w", err)
	}
	if n == 0 {
		return errors.New("the backup's database has no tasks table; it is not a KnightLoader backup")
	}

	// Staged, it would keep every later start from opening the store.
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("the backup's database could not be read: %w", err)
	}
	if version > store.SchemaVersion() {
		return fmt.Errorf("%w: the backup's database is at schema version %d and this build knows %d; "+
			"update this server first, then restore", store.ErrNewerSchema, version, store.SchemaVersion())
	}
	return nil
}

// stripDatabase removes every trigger and view from db, and anything else in its schema that is not a table or an index, before it
// empties its passkeys table. They are code the file brings along, and a
// trigger on passkeys would write a removed key straight back. KnightLoader's
// own schema has none of them.
func stripDatabase(db *dbimage.Image) error {
	if err := dropCode(db); err != nil {
		return err
	}
	// The new connection reads the schema without what dropCode deleted.
	if err := db.Reconnect(); err != nil {
		return err
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'passkeys'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		if _, err := db.Exec(`DELETE FROM passkeys`); err != nil {
			return err
		}
	}
	// Rebuilt, so neither the definitions nor the keys stay behind on free
	// pages.
	if _, err := db.Exec(`VACUUM`); err != nil {
		return err
	}
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity check after cleaning: %s", result)
	}
	return nil
}

// dropCode deletes every schema row that is not a plain table or index. The
// type column is not what SQLite goes by when it loads the schema, so a row is
// judged by the statement it holds as well, and both have to agree. The rows
// are deleted by rowid, so nothing read from the file becomes part of a
// statement.
func dropCode(db *dbimage.Image) error {
	rows, err := db.Query(`SELECT rowid, type, sql FROM sqlite_master`)
	if err != nil {
		return err
	}
	var code []int64
	for rows.Next() {
		var rowid int64
		var kind string
		var stmt sql.NullString
		if err := rows.Scan(&rowid, &kind, &stmt); err != nil {
			rows.Close()
			return err
		}
		if !plainSchema(kind, stmt) {
			code = append(code, rowid)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(code) == 0 {
		return nil
	}
	if _, err := db.Exec(`PRAGMA writable_schema = ON`); err != nil {
		return err
	}
	for _, rowid := range code {
		if _, err := db.Exec(`DELETE FROM sqlite_master WHERE rowid = ?`, rowid); err != nil {
			return err
		}
	}
	_, err = db.Exec(`PRAGMA writable_schema = OFF`)
	return err
}

// plainSchema reports whether a schema row of the given type and statement is
// a table or an index and nothing else. An index SQLite made for a constraint
// has no statement.
func plainSchema(kind string, stmt sql.NullString) bool {
	kind = strings.ToLower(kind)
	if !stmt.Valid {
		return kind == "index"
	}
	words := leadingWords(stmt.String, 3)
	if len(words) < 2 || words[0] != "create" {
		return false
	}
	switch {
	case words[1] == "table":
		return kind == "table"
	case words[1] == "index", words[1] == "unique" && len(words) == 3 && words[2] == "index":
		return kind == "index"
	}
	return false
}

// leadingWords returns up to n words at the start of a statement in lower
// case, skipping white space and comments, and stops at anything else.
func leadingWords(stmt string, n int) []string {
	var words []string
	for i := 0; i < len(stmt) && len(words) < n; {
		switch c := stmt[i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			i++
		case strings.HasPrefix(stmt[i:], "--"):
			end := strings.IndexByte(stmt[i:], '\n')
			if end < 0 {
				return words
			}
			i += end + 1
		case strings.HasPrefix(stmt[i:], "/*"):
			end := strings.Index(stmt[i+2:], "*/")
			if end < 0 {
				return words
			}
			i += end + 4
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			start := i
			for i < len(stmt) && (stmt[i] >= 'a' && stmt[i] <= 'z' || stmt[i] >= 'A' && stmt[i] <= 'Z') {
				i++
			}
			words = append(words, strings.ToLower(stmt[start:i]))
		default:
			return words
		}
	}
	return words
}

// stageArchive writes the validated bundle, sealed with key, into a fresh
// staging directory and commits it with one rename. A restore staged earlier
// and not yet applied is replaced.
func stageArchive(dataDir string, u upload, key *appkey.Key) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mf, err := json.MarshalIndent(u.manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("backup: could not stage the manifest: %w", err)
	}
	entries := map[string][]byte{manifestEntry: mf, settingsEntry: u.settings, dbEntry: u.db}
	maps.Copy(entries, u.files)
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if err := writeEntry(zw, name, entries[name]); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("backup: could not stage the restore: %w", err)
	}
	archive := buf.Bytes()
	if key != nil {
		if archive, err = Seal(key, archive); err != nil {
			return fmt.Errorf("backup: could not seal the staged restore: %w", err)
		}
	}

	staging := filepath.Join(dataDir, stagingDirName)
	final := filepath.Join(dataDir, pendingDirName)
	if err := os.RemoveAll(staging); err != nil {
		return fmt.Errorf("backup: could not clear a previous staging attempt: %w", err)
	}
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return fmt.Errorf("backup: could not prepare to stage the restore: %w", err)
	}
	if err := fsretry.Replace(filepath.Join(staging, pendingArchive), archive, 0o600); err != nil {
		return fmt.Errorf("backup: could not stage the restore: %w", err)
	}
	if err := os.RemoveAll(final); err != nil {
		return fmt.Errorf("backup: could not replace a previously staged restore: %w", err)
	}
	if err := fsretry.Rename(staging, final); err != nil {
		return fmt.Errorf("backup: could not commit the staged restore: %w", err)
	}
	return nil
}

// ApplyPending puts a restore left by Stage in place of the live files. Call
// it at start-up, before anything in dataDir is opened, with the key the
// instance runs on: every secret is sealed with it before a live file is
// touched.
//
// It is all or nothing. The staged files are prepared in a folder of their
// own first, so one that cannot be prepared changes nothing. The swap moves
// each live file aside before its replacement goes in, and a failure puts
// them back. The staged copy is removed only once every file is in place, so
// a crash in between leaves everything needed to finish on the next start-up.
// applied reports whether there was anything to apply.
func ApplyPending(dataDir string, key *appkey.Key) (applied bool, manifest Manifest, err error) {
	pending := filepath.Join(dataDir, pendingDirName)
	if _, statErr := os.Stat(pending); errors.Is(statErr, os.ErrNotExist) {
		clearRemains(dataDir)
		return false, Manifest{}, nil
	} else if statErr != nil {
		return false, Manifest{}, fmt.Errorf("restore: could not check for a staged restore: %w", statErr)
	}
	if _, err := os.Stat(filepath.Join(pending, appliedMarker)); err == nil {
		if err := removeStaged(pending); err != nil {
			return false, Manifest{}, fmt.Errorf("restore: could not clear the staged copy of the restore applied before: %w", err)
		}
		return false, Manifest{}, nil
	}
	if err := undoSwap(dataDir); err != nil {
		return false, Manifest{}, fmt.Errorf("restore: could not put back the files of an interrupted restore: %w", err)
	}

	staged, err := openPending(pending, key)
	if err != nil {
		return false, Manifest{}, fmt.Errorf("restore: %w", err)
	}
	if mf, readErr := readStaged(staged, manifestEntry); readErr == nil {
		_ = json.Unmarshal(mf, &manifest) // a broken manifest must not block the restore
	}
	if err := checkStateNames(manifest.Files); err != nil {
		return false, manifest, fmt.Errorf("restore: %w", err)
	}

	ready := filepath.Join(dataDir, readyDirName)
	defer os.RemoveAll(ready)
	install, remove, err := prepare(staged, ready, dataDir, key, manifest)
	if err != nil {
		return false, manifest, fmt.Errorf("restore: could not prepare the staged files: %w", err)
	}
	if err := swap(dataDir, ready, install, remove); err != nil {
		return false, manifest, fmt.Errorf("restore: could not put the restored files in place, and the old ones are back: %w", err)
	}

	// Creating a file works where removing one that is held open does not.
	if err := os.WriteFile(filepath.Join(pending, appliedMarker), nil, 0o600); err != nil {
		return true, manifest, fmt.Errorf(
			"restore: applied, but the staged copy in %s could not be marked as applied (%w); "+
				"remove that folder before the next start-up, or the restore is applied again", pending, err)
	}
	if err := removeStaged(pending); err != nil {
		return true, manifest, fmt.Errorf(
			"restore: applied, but could not clear the staged copy (%w); it is cleared at the next start-up", err)
	}
	return true, manifest, nil
}

// clearRemains removes what a crash left of a restore that was never committed
// or is in place already.
func clearRemains(dataDir string) {
	for _, name := range []string{stagingDirName, readyDirName} {
		if err := os.RemoveAll(filepath.Join(dataDir, name)); err != nil {
			log.Printf("restore: could not remove the remains of an interrupted one: %v", err)
		}
	}
}

// removeStaged removes the staged copy once it is in place. Tests stand in a
// file system that refuses, as a scanner holding the archive open does.
var removeStaged = os.RemoveAll

// openPending opens the archive Stage left in pending.
func openPending(pending string, key *appkey.Key) (*zip.Reader, error) {
	b, err := os.ReadFile(filepath.Join(pending, pendingArchive))
	if err != nil {
		return nil, fmt.Errorf("could not read the staged restore: %w", err)
	}
	if b, err = Unseal(b, key); err != nil {
		return nil, fmt.Errorf("the staged restore does not open with this instance's encryption key: %w", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("the staged restore is damaged: %w", err)
	}
	return zr, nil
}

// readStaged reads an entry of the staged archive, which Stage has already
// bounded and checked.
func readStaged(zr *zip.Reader, name string) ([]byte, error) {
	f, err := zr.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// prepare writes the staged files into ready and seals them there with key,
// each through its own package's open, and returns the names to put in place
// and the live ones to remove.
//
// The database is made ready in memory and written in the form of the live one.
// It is stripped again and brought to this build's schema, and given the live
// database's passkeys in place of its own: the passkeys of the running server
// stay. Its login stays too unless the backup brings a
// password this instance can check (see loginOutcome). A bundle made without
// its secrets keeps every secret the instance has (keepOwnSettings).
func prepare(staged *zip.Reader, ready, dataDir string, key *appkey.Key, manifest Manifest) (install, remove []string, err error) {
	withoutSecrets := manifest.LeftOut != nil
	if err := os.RemoveAll(ready); err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(ready, 0o700); err != nil {
		return nil, nil, err
	}
	install = []string{dbEntry}
	for _, name := range append([]string{settingsEntry}, manifest.Files...) {
		b, err := readStaged(staged, name)
		switch {
		case err == nil:
			if err := os.WriteFile(filepath.Join(ready, name), b, 0o600); err != nil {
				return nil, nil, err
			}
			install = append(install, name)
		case errors.Is(err, fs.ErrNotExist) && name != settingsEntry:
			remove = append(remove, name)
		default:
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
	}

	live, err := openLive(dataDir, key)
	if err != nil {
		return nil, nil, fmt.Errorf("the live %s: %w", dbEntry, err)
	}
	defer live.Close()
	b, err := readStaged(staged, dbEntry)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", dbEntry, err)
	}
	image, err := dbimage.New(b)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", dbEntry, err)
	}
	defer image.Close()
	s, err := prepareDatabase(image, live, key, withoutSecrets)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", dbEntry, err)
	}
	if withoutSecrets {
		if err := keepOwnSettings(ready, dataDir, key); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", settingsEntry, err)
		}
	}
	if _, err := settings.LoadWithKey(ready, key); err != nil {
		return nil, nil, err
	}

	login, err := takeSignIn(s, live, ready, dataDir, key, manifest.KeyID, withoutSecrets)
	if err != nil {
		return nil, nil, err
	}
	if err := image.WriteTo(filepath.Join(ready, dbEntry), live.form(key)); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", dbEntry, err)
	}
	// A sign-in the restore does not take keeps the live one, with the key
	// it is sealed under and the old auth.json it may still import.
	keep := func(n string) bool {
		if withoutSecrets && slices.Contains(SecretFiles, n) {
			return true
		}
		switch login {
		case signInFromBackup:
			return false
		case signInFromOld:
			return n == access.KeyFile
		}
		return n == access.KeyFile || n == auth.FileName
	}
	install = slices.DeleteFunc(install, keep)
	remove = slices.DeleteFunc(remove, keep)

	if _, err := os.Stat(filepath.Join(ready, accounts.KeyringName)); err == nil {
		if _, err := accounts.OpenWithKey(ready, key); err != nil {
			return nil, nil, err
		}
	}
	return install, remove, syncFiles(ready, install)
}

// syncFiles puts the files called names in dir on the disk, before the ones they
// replace go.
func syncFiles(dir string, names []string) error {
	for _, name := range names {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR, 0)
		if err != nil {
			return err
		}
		err = f.Sync()
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// liveDatabase is the store a restore is about to replace. Its DB is nil when
// there is none.
type liveDatabase struct {
	*sql.DB
	encrypted bool
}

func openLive(dataDir string, key *appkey.Key) (liveDatabase, error) {
	path := filepath.Join(dataDir, dbEntry)
	encrypted, err := dbimage.Encrypted(path)
	if errors.Is(err, fs.ErrNotExist) {
		return liveDatabase{}, nil
	}
	if err != nil {
		return liveDatabase{}, err
	}
	db, err := dbimage.OpenFile(path, key)
	if err != nil {
		return liveDatabase{}, err
	}
	return liveDatabase{DB: db.DB, encrypted: encrypted}, nil
}

// form is the key the live file is encrypted with, nil when it is in the
// clear.
func (l liveDatabase) form(key *appkey.Key) *appkey.Key {
	if l.encrypted {
		return key
	}
	return nil
}

func (l liveDatabase) Close() {
	if l.DB != nil {
		l.DB.Close()
	}
}

// Where a restore takes the sign-in from.
const (
	signInLive = iota
	signInFromBackup
	signInFromOld
)

// takeSignIn decides where the restored instance's sign-in comes from and
// readies the restored store s for it. A backup's sign-in replaces the live
// one only when it has a password, the kit's or an old auth.json's this
// instance can check, since no password would leave the instance open to
// whoever reaches it, and never from a bundle made without its secrets. A
// sign-in from the backup comes without its passkeys.
func takeSignIn(s *store.Store, live liveDatabase, ready, dataDir string, key *appkey.Key, keyID string, withoutSecrets bool) (int, error) {
	if withoutSecrets {
		return signInLive, s.ReplaceSignInFrom(live.DB)
	}
	kit, err := s.SignInHasPassword()
	if err != nil {
		return 0, err
	}
	if kit {
		// The key came in the clear and is sealed under this instance's.
		if _, err := access.ReadKey(ready, key); err != nil {
			return 0, err
		}
		return signInFromBackup, s.DropSignInPasskeys()
	}
	state, err := os.ReadFile(filepath.Join(ready, auth.FileName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	hasPassword, err := livePassword(live, dataDir, key)
	if err != nil {
		return 0, err
	}
	login, err := loginOutcome(state, keyID, key, hasPassword)
	if err != nil {
		return 0, err
	}
	if login == LoginRestored {
		if err := auth.SealIn(ready, key); err != nil {
			return 0, err
		}
		return signInFromOld, s.DropSignIn()
	}
	if state != nil && login == LoginKept {
		log.Print("restore: the backup brings no login password this instance can check, so it keeps its own")
	}
	return signInLive, s.ReplaceSignInFrom(live.DB)
}

// livePassword reports whether the instance a restore replaces has a
// password, in the kit's sign-in or in an auth.json it has not imported yet.
func livePassword(live liveDatabase, dataDir string, key *appkey.Key) (bool, error) {
	if live.DB != nil {
		if ok, err := store.SignInPasswordIn(live.DB); err != nil || ok {
			return ok, err
		}
	}
	return auth.HasPassword(dataDir, key)
}

// prepareDatabase readies the restored database in image and returns the store
// in it, which closes with image. One from a bundle made without its secrets
// gets the live database's task passwords as well, where it has the same task.
func prepareDatabase(image *dbimage.Image, live liveDatabase, key *appkey.Key, withoutSecrets bool) (*store.Store, error) {
	if err := stripDatabase(image); err != nil {
		return nil, err
	}
	s, err := store.OpenDB(image.DB)
	if err != nil {
		return nil, err
	}
	if err := s.UseKey(key); err != nil {
		return nil, err
	}
	if err := s.ReplacePasskeysFrom(live.DB); err != nil {
		return nil, err
	}
	if withoutSecrets {
		err = s.KeepPasswordsFrom(live.DB)
	}
	return s, err
}

// keepOwnSettings writes the live instance's secrets into the restored
// settings.json in ready, where it has the same entry (settings.KeepSecrets).
// Live settings that cannot be read give none, so a restore can still mend an
// instance whose settings are broken.
func keepOwnSettings(ready, dataDir string, key *appkey.Key) error {
	path := filepath.Join(ready, settingsEntry)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	live := settings.Defaults()
	if st, err := settings.LoadWithKey(dataDir, key); err == nil {
		live = st.Get()
	} else {
		log.Printf("restore: the live settings cannot be read, so none of their secrets are kept: %v", err)
	}
	merged, _, err := settings.KeepSecrets(raw, live)
	if err != nil {
		return err
	}
	return os.WriteFile(path, merged, 0o600)
}

// renameFile is fsretry.Rename, replaced by a test that makes one fail.
var renameFile = fsretry.Rename

// swapJournal lists, in previousDirName, the restored files that had no live
// copy before, so they can be taken out again when a swap is undone. It is
// written once every live file is aside and before any new one goes in.
const swapJournal = "swap.json"

// swap moves every live file named in install or remove into previousDirName,
// the journals of the database with them, and then the prepared files from
// ready into their place. A failure puts every live file back.
func swap(dataDir, ready string, install, remove []string) error {
	prev := filepath.Join(dataDir, previousDirName)
	if err := os.RemoveAll(prev); err != nil {
		return err
	}
	if err := os.MkdirAll(prev, 0o700); err != nil {
		return err
	}
	aside := append(slices.Clone(install), remove...)
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		aside = append(aside, dbEntry+suffix)
	}
	var fresh []string
	for _, name := range aside {
		err := renameFile(filepath.Join(dataDir, name), filepath.Join(prev, name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if slices.Contains(install, name) {
				fresh = append(fresh, name)
			}
		case err != nil:
			return errors.Join(err, undoSwap(dataDir))
		}
	}
	journal, err := json.Marshal(fresh)
	if err != nil {
		return errors.Join(err, undoSwap(dataDir))
	}
	if err := os.WriteFile(filepath.Join(prev, swapJournal), journal, 0o600); err != nil {
		return errors.Join(err, undoSwap(dataDir))
	}
	for _, name := range install {
		if err := renameFile(filepath.Join(ready, name), filepath.Join(dataDir, name)); err != nil {
			return errors.Join(err, undoSwap(dataDir))
		}
	}
	return os.RemoveAll(prev)
}

// undoSwap puts back what a failed or interrupted swap moved aside, and takes
// out the restored files that had no live copy before.
func undoSwap(dataDir string) error {
	prev := filepath.Join(dataDir, previousDirName)
	entries, err := os.ReadDir(prev)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if journal, err := os.ReadFile(filepath.Join(prev, swapJournal)); err == nil {
		var fresh []string
		if err := json.Unmarshal(journal, &fresh); err != nil {
			return err
		}
		for _, name := range fresh {
			if err := os.Remove(filepath.Join(dataDir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	for _, e := range entries {
		if e.Name() == swapJournal {
			continue
		}
		if err := renameFile(filepath.Join(prev, e.Name()), filepath.Join(dataDir, e.Name())); err != nil {
			return err
		}
	}
	return os.RemoveAll(prev)
}
