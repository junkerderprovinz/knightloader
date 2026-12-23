// Package store persists tasks in a local SQLite database, sealed as package
// sealed has it (pure-Go driver, no cgo).
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// Store is the one handle on the database. path is kept for callers that need
// to talk about the file itself (see Path), rather than spelling the file name
// a third time besides internal/app and internal/backup.
type Store struct {
	db   *sealeddb.DB
	path string
	// historyRev counts the writes to the history (see HistoryRevision).
	historyRev atomic.Uint64
	// appKey seals the task passwords at rest (see sealed.go); nil stores
	// them as they are.
	appKey *appkey.Key
}

// migrations run in order, exactly once each. The database records how far it
// has come in PRAGMA user_version, so an existing install keeps its tasks when
// a new column arrives. Never edit a shipped entry; append a new one.
var migrations = []string{
	// 1: the original table.
	`CREATE TABLE IF NOT EXISTS tasks (
	   id         TEXT PRIMARY KEY,
	   url        TEXT,
	   name       TEXT,
	   package    TEXT,
	   resolver   TEXT,
	   size       INTEGER,
	   loaded     INTEGER,
	   speed      INTEGER,
	   status     TEXT,
	   error      TEXT,
	   created_at INTEGER
	 )`,
	// 2: destination folder, archive password, availability, retry bookkeeping
	// and queue ordering.
	`ALTER TABLE tasks ADD COLUMN dir TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN password TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN online TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN retries INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN next_try INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN priority INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN position INTEGER NOT NULL DEFAULT 0`,
	// 3: the verdict of a checksum verification.
	`ALTER TABLE tasks ADD COLUMN checksum TEXT NOT NULL DEFAULT ''`,
	// 4: what a Packagizer rule decided, so it survives a restart. auto_extract
	// is nullable because "no rule had an opinion" differs from "a rule said
	// no".
	`ALTER TABLE tasks ADD COLUMN comment TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN chunks INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN auto_extract INTEGER`,
	`ALTER TABLE tasks ADD COLUMN matched_rules TEXT NOT NULL DEFAULT ''`,
	// 5: the remaining core.Task columns in one migration.
	//
	// enabled defaults to 1 because ALTER TABLE writes the default into every
	// existing row, and 0 would disable every stored task on upgrade.
	// resumable is nullable like auto_extract: "not asked yet" read back as
	// false would warn about losing bytes that would in fact resume.
	`ALTER TABLE tasks ADD COLUMN finished_at INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1`,
	`ALTER TABLE tasks ADD COLUMN skipped INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN skip_reason TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN hold INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN forced INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN download_password TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN expected_hash TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN connection TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN host TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN source TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN mirror_of TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN resumable INTEGER`,
	`ALTER TABLE tasks ADD COLUMN filename TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN variant TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN manual_package INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN reason TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN origin TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN changed_at INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN archive_part INTEGER NOT NULL DEFAULT 0`,
	// 6: per-client interface state (column widths, folded packages, the last
	// settings page), an opaque blob per key so a new column in the list is not
	// a schema change.
	`CREATE TABLE IF NOT EXISTS uistate (
	   key        TEXT PRIMARY KEY,
	   value      TEXT NOT NULL,
	   changed_at INTEGER NOT NULL DEFAULT 0
	 )`,
	// 7: the download history, out of reach of the task list being trimmed
	// (see history.go).
	`CREATE TABLE IF NOT EXISTS history (
	   id          TEXT PRIMARY KEY,
	   url         TEXT NOT NULL,
	   name        TEXT NOT NULL,
	   package     TEXT NOT NULL DEFAULT '',
	   host        TEXT NOT NULL DEFAULT '',
	   resolver    TEXT NOT NULL DEFAULT '',
	   size        INTEGER NOT NULL DEFAULT 0,
	   created_at  INTEGER NOT NULL DEFAULT 0,
	   finished_at INTEGER NOT NULL DEFAULT 0
	 )`,
	// 8: a finish time for downloads that were done before anything recorded
	// one. The upgrade time is the only answer available, and without a stamp
	// retention would never remove them.
	`UPDATE tasks SET finished_at = CAST(strftime('%s','now') AS INTEGER) * 1000
	  WHERE status = 'done' AND finished_at = 0`,
	// 9: those downloads copied into the history, so it does not start at the
	// upgrade. After 8, because it reads the stamp 8 writes.
	`INSERT OR IGNORE INTO history (id,url,name,package,host,resolver,size,created_at,finished_at)
	   SELECT id,url,name,package,host,resolver,size,created_at,finished_at
	   FROM tasks WHERE status = 'done'`,
	// 10: the history is always read newest first and trimmed along this order.
	`CREATE INDEX IF NOT EXISTS history_finished_at ON history(finished_at DESC)`,
	// 11: retention sweeps on a timer and would otherwise scan every task.
	`CREATE INDEX IF NOT EXISTS tasks_finished_at ON tasks(finished_at)`,
	// 12: the files selected inside a multi-file torrent, as JSON. Unlike the
	// swarm numbers (core.TorrentStats) this is the user's decision and must
	// survive a restart.
	`ALTER TABLE tasks ADD COLUMN torrent_files TEXT NOT NULL DEFAULT ''`,
	// 13: which torrent a task is: the info hash and the tracker list (JSON)
	// resolved at stage time (see core.Task.InfoHash).
	`ALTER TABLE tasks ADD COLUMN info_hash TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN trackers TEXT NOT NULL DEFAULT ''`,
	// Whether a transfer uses an account or goes anonymously. Stored rather
	// than re-derived because the hoster lists it depends on arrive from the
	// debrid services a few seconds after boot.
	`ALTER TABLE tasks ADD COLUMN mode TEXT NOT NULL DEFAULT ''`,
	// The category a link is filed under and the folder its extracted content
	// moves to. Both are decisions about the task and must survive a restart.
	`ALTER TABLE tasks ADD COLUMN category TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN extract_dir TEXT NOT NULL DEFAULT ''`,
	// The registered WebAuthn passkeys (see passkeys.go). They live here
	// rather than in auth.json because nothing in them is secret: auth.json
	// holds the password hash and keys, these are public keys and handles that
	// belong with the rest of the backed-up rows.
	`CREATE TABLE IF NOT EXISTS passkeys (
	   id            TEXT PRIMARY KEY,
	   name          TEXT NOT NULL DEFAULT '',
	   credential_id BLOB NOT NULL,
	   public_key    BLOB NOT NULL,
	   aaguid        BLOB NOT NULL DEFAULT x'',
	   sign_count    INTEGER NOT NULL DEFAULT 0,
	   transports    TEXT NOT NULL DEFAULT '',
	   rp_id         TEXT NOT NULL DEFAULT '',
	   backed_up     INTEGER NOT NULL DEFAULT 0,
	   created_at    INTEGER NOT NULL DEFAULT 0,
	   last_used_at  INTEGER NOT NULL DEFAULT 0
	 )`,
	// One row per authenticator, or the sign-counter check that detects a
	// cloned key would compare against whichever duplicate it found first.
	`CREATE UNIQUE INDEX IF NOT EXISTS passkeys_credential_id ON passkeys(credential_id)`,
	// A variant row a hoster preset set aside, and the audio row's bitrate
	// pick. Both are decisions about the row: without the first a restart
	// would show every set-aside row again, without the second the download
	// would run at a bitrate nobody chose.
	`ALTER TABLE tasks ADD COLUMN variant_off INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN audio_bitrate TEXT NOT NULL DEFAULT ''`,
	// When a pending auto-confirm countdown runs out, in Unix milliseconds, 0
	// for none. Without it a restart would leave the batch in the collector.
	`ALTER TABLE tasks ADD COLUMN confirm_due INTEGER NOT NULL DEFAULT 0`,
	// The nanoseconds of the creation time below created_at's millisecond.
	// Links staged together are a nanosecond apart, and without this they come
	// back from a restart in whatever order they were last saved. A column of
	// its own rather than created_at in nanoseconds, so a backup still opens in
	// a build from before it.
	`ALTER TABLE tasks ADD COLUMN created_ns INTEGER NOT NULL DEFAULT 0`,
	// Where a task's file is on disk. The download library keeps its own record
	// in memory only, so after a restart this is the one thing that tells a
	// task's half-written file from somebody else's file of the same name.
	`ALTER TABLE tasks ADD COLUMN file TEXT NOT NULL DEFAULT ''`,
	// How the last unpacking of a task's archive ended. The jobs are kept in
	// memory, so without it every archive reads as never unpacked after a
	// restart.
	`ALTER TABLE tasks ADD COLUMN unpack TEXT NOT NULL DEFAULT ''`,
	// The backend somebody pinned a download to. It is their decision, like the
	// category, and without it a restart hands the download back to the
	// ranking.
	`ALTER TABLE tasks ADD COLUMN resolver_pin TEXT NOT NULL DEFAULT ''`,
	// The job a debrid service holds for a task, as JSON. Without it a restart
	// adds the torrent to the account a second time, fetches the files already
	// here again, and leaves the first job there for good.
	`ALTER TABLE tasks ADD COLUMN service_job TEXT NOT NULL DEFAULT ''`,
	// When a finished torrent stopped seeding, in Unix milliseconds, 0 for
	// never. The seeding flag is a live reading, so without it a restart
	// forgets how long a torrent seeded, which Sonarr waits on before it
	// removes one.
	`ALTER TABLE tasks ADD COLUMN seeding_ended INTEGER NOT NULL DEFAULT 0`,
	// Why a link was rejected, as a code with its values (JSON), so the
	// interface words it in the reader's language after a restart as well:
	// at intake beside skip_reason, when it was about to start beside error.
	// Those two keep the English.
	`ALTER TABLE tasks ADD COLUMN skip_code TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN skip_params TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN reject_code TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN reject_params TEXT NOT NULL DEFAULT ''`,
	// A magnet's file list (JSON), which the swarm sends once. Without it a
	// restart leaves nothing that says which files in the torrent's folder are
	// its own, and removing it with its files has to leave the folder.
	`ALTER TABLE tasks ADD COLUMN magnet_files TEXT NOT NULL DEFAULT ''`,
	// The code a failure is worded by, with its values (JSON), beside error,
	// which keeps the tool's own sentence. A row from before reads as a failure
	// nothing recognised.
	`ALTER TABLE tasks ADD COLUMN error_code TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE tasks ADD COLUMN error_params TEXT NOT NULL DEFAULT ''`,
	// A held link becomes a disabled one. Enabled is the one switch that parks
	// a link, and a disabled link neither starts nor loses its place. The hold
	// column stays because the builds before this one still read it.
	`UPDATE tasks SET enabled = 0, hold = 0 WHERE hold = 1`,
	// What a finished torrent has uploaded, its ratio and how long it has
	// seeded, and whether its seeding is over for good. The download library
	// keeps the figures in memory only, so without them a torrent taken up
	// again after a restart would count its seeding targets from zero, and
	// without the flag a stop at the targets would read like a shutdown.
	`ALTER TABLE tasks ADD COLUMN uploaded INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN ratio REAL NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN seed_seconds INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN seeding_over INTEGER NOT NULL DEFAULT 0`,
	// Before the seeding time was kept, a torrent that stopped seeding had
	// seeded from its finish to that stop, which is the best figure there is.
	`UPDATE tasks SET seed_seconds = (seeding_ended - finished_at) / 1000
	  WHERE finished_at > 0 AND seeding_ended > finished_at`,
	// Where the seeding targets of a torrent started to seed by hand count
	// from, so a restart does not end that seeding at the targets it had
	// already met before.
	`ALTER TABLE tasks ADD COLUMN seed_mark_ratio REAL NOT NULL DEFAULT 0`,
	`ALTER TABLE tasks ADD COLUMN seed_mark_seconds INTEGER NOT NULL DEFAULT 0`,
	// What yt-dlp wrote for a download that has not finished (JSON). yt-dlp
	// names each file once, so without it a removal with files after a restart
	// leaves the .part files and the rest on disk.
	`ALTER TABLE tasks ADD COLUMN work_files TEXT NOT NULL DEFAULT ''`,
	// Whether a link is a file a browser was downloading. Without it a restart
	// hands the link to the ranking, which can send it to yt-dlp.
	`ALTER TABLE tasks ADD COLUMN browser_file INTEGER NOT NULL DEFAULT 0`,
	// Whether somebody removed the download from the list. The history keeps
	// the row, but such a link may be added again.
	`ALTER TABLE history ADD COLUMN removed INTEGER NOT NULL DEFAULT 0`,
	// What unpacking a task's archive created (JSON). The jobs are kept in
	// memory, so without it a removal with files after a restart leaves the
	// unpacked files on disk.
	`ALTER TABLE tasks ADD COLUMN unpacked TEXT NOT NULL DEFAULT ''`,
	// The spoken language an audio row was asked for, a decision about the
	// row like its bitrate.
	`ALTER TABLE tasks ADD COLUMN audio_lang TEXT NOT NULL DEFAULT ''`,
	// What a yt-dlp row cuts out or marks with SponsorBlock (JSON), where a
	// subscription chose for it. Empty follows the instance's setting.
	`ALTER TABLE tasks ADD COLUMN sponsor_block TEXT NOT NULL DEFAULT ''`,
	// The show a yt-dlp row is filed under as an episode (JSON), where a
	// subscription asked for the series layout.
	`ALTER TABLE tasks ADD COLUMN series TEXT NOT NULL DEFAULT ''`,
	// Whether somebody with every right added the link, which lets its
	// downloads carry the owner's site sessions. Nothing else says so after a
	// restart.
	`ALTER TABLE tasks ADD COLUMN added_by_admin INTEGER NOT NULL DEFAULT 0`,
	// How unpacking and the checksum came out for a finished download, which
	// the overview's history names under its day after the task is gone.
	`ALTER TABLE history ADD COLUMN unpack TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE history ADD COLUMN checksum TEXT NOT NULL DEFAULT ''`,
	`UPDATE history SET
	   unpack = (SELECT unpack FROM tasks WHERE tasks.id = history.id),
	   checksum = (SELECT checksum FROM tasks WHERE tasks.id = history.id)
	 WHERE id IN (SELECT id FROM tasks)`,
}

// ErrNewerSchema is the refusal to open a database a newer build has written.
var ErrNewerSchema = errors.New("store: this database was written by a newer KnightLoader")

// SchemaVersion is the schema version this build brings a database to.
func SchemaVersion() int { return len(migrations) }

// Open opens the database at path in the form package sealed has in use and
// brings it to this build's schema.
func Open(path string) (*Store, error) {
	db, err := sealed.Database(context.Background(), path)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	s, err := storeIn(db)
	if err != nil {
		return nil, err
	}
	s.path = path
	s.keepPrivate()
	return s, nil
}

// OpenDB is the store in db, which it takes over.
func OpenDB(db *sql.DB) (*Store, error) { return storeIn(&sealeddb.DB{DB: db}) }

func storeIn(db *sealeddb.DB) (*Store, error) {
	// One connection: SQLite locks the whole file to write, and a second
	// writer would wait in its busy handler or fail, while callers ignore
	// Save's error. A single connection queues them.
	db.SetMaxOpenConns(1)
	if err := migrate(db.DB, migrations); err != nil {
		db.Close()
		return nil, err
	}
	if err := createTables(db.DB, tables); err != nil {
		db.Close()
		return nil, err
	}
	if err := openFeedSeen(db.DB); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Reseal brings the open database into the form package sealed has in use.
// Calls that come in meanwhile wait. It fails while a backup or a compaction
// holds the connection for longer than ten seconds, and the database then
// keeps its form until the next Reseal or Open.
func (s *Store) Reseal(ctx context.Context) error {
	if err := s.db.Reseal(ctx, !sealed.On()); err != nil {
		return err
	}
	s.keepPrivate()
	return nil
}

// keepPrivate leaves the database files to the server's own account, since
// the driver creates them for everybody the umask lets in. Some network shares
// refuse to change permissions, and the database works there all the same.
func (s *Store) keepPrivate() {
	// The first read creates the files beside the database.
	_, _ = s.SchemaVersion()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Chmod(s.path+suffix, 0o600)
	}
}

// tables are created on every open beside the numbered migrations and leave
// PRAGMA user_version alone, so a build from before them still opens the
// database and goes past what it does not know. Each statement must be safe
// to run again.
var tables = slices.Concat(
	mediaSchema,
)

func createTables(db *sql.DB, steps []string) error {
	for _, step := range steps {
		if _, err := db.Exec(step); err != nil {
			return fmt.Errorf("store: create table: %w", err)
		}
	}
	return nil
}

// Path is the file this store was opened on, as given to Open. It is for
// talking about the file (its size, or which file to rescue after a failed
// integrity check), never for opening a second connection (see Open).
func (s *Store) Path() string { return s.path }

// Ping asks the database a trivial question and reports whether it answered.
//
// sql.DB.PingContext only proves a connection can be obtained, which succeeds
// even when the file has been unmounted, deleted or made read-only. SELECT 1
// takes the same path as every Save and All.
//
// Callers must pass a deadline: the single connection is shared, and Vacuum
// holds it for a whole rewrite, so without one a status page could hang for
// minutes. The query reads nothing real, so it costs the same on every install.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	if err := s.db.QueryRowContext(ctx, `SELECT 1`).Scan(&one); err != nil {
		return fmt.Errorf("store: ping: %w", err)
	}
	return nil
}

// migrate brings the schema up to date with steps. A fresh database takes them
// all in one transaction, so a failure leaves no half-built schema behind. An
// existing one takes each pending step together with its version stamp, so a
// step that ran is never run again: a second ALTER TABLE ADD COLUMN fails and
// would keep the store from opening.
//
// A database a newer build has migrated further is refused. This build would
// read and write it without the columns it does not know, and the newer build
// would then find rows it never wrote.
func migrate(db *sql.DB, steps []string) error {
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if version > len(steps) {
		return fmt.Errorf("%w: it is at schema version %d and this build knows %d; "+
			"start the newer KnightLoader again, or restore a backup made by this version",
			ErrNewerSchema, version, len(steps))
	}
	if version == 0 {
		return applySteps(db, steps, 0, len(steps))
	}
	for i := version; i < len(steps); i++ {
		if err := applySteps(db, steps, i, i+1); err != nil {
			return err
		}
	}
	return nil
}

// applySteps runs steps[from:to] and records to as the schema version in one
// transaction.
func applySteps(db *sql.DB, steps []string, from, to int) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("store: begin migration %d: %w", from+1, err)
	}
	defer tx.Rollback()
	for i := from; i < to; i++ {
		if _, err := tx.Exec(steps[i]); err != nil {
			return fmt.Errorf("store: migration %d: %w", i+1, err)
		}
	}
	// PRAGMA does not take a bound parameter.
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, to)); err != nil {
		return fmt.Errorf("store: bump schema version to %d: %w", to, err)
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

// BackupTo writes a consistent, standalone copy of the database to path with
// VACUUM INTO, in the form package sealed has in use. Through the single
// shared connection it runs wholly before or after any concurrent write, which
// a raw file copy could not promise. path must not exist yet; VACUUM INTO
// refuses to overwrite.
func (s *Store) BackupTo(path string) error {
	if err := sealed.CopyDatabase(context.Background(), s.db, path); err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	return nil
}

const columns = `id,url,name,package,resolver,size,loaded,speed,status,error,created_at,
	dir,password,online,retries,next_try,priority,position,checksum,
	comment,chunks,auto_extract,matched_rules,
	finished_at,enabled,skipped,skip_reason,forced,download_password,expected_hash,
	connection,host,source,mirror_of,resumable,filename,variant,manual_package,
	reason,origin,changed_at,archive_part,torrent_files,info_hash,trackers,mode,
	category,extract_dir,variant_off,audio_bitrate,confirm_due,created_ns,file,unpack,resolver_pin,
	service_job,seeding_ended,skip_code,skip_params,reject_code,reject_params,magnet_files,error_code,error_params,
	uploaded,ratio,seed_seconds,seeding_over,seed_mark_ratio,seed_mark_seconds,work_files,browser_file,unpacked,audio_lang,sponsor_block,series,added_by_admin`

// placeholders is one ? per column, derived from the list so adding a column
// cannot miscount.
var placeholders = strings.TrimSuffix(strings.Repeat("?,", strings.Count(columns, ",")+1), ",")

func (s *Store) Save(t *core.Task) error {
	var nextTry int64
	if !t.NextTry.IsZero() {
		nextTry = t.NextTry.UnixMilli()
	}
	// Every task change passes through here, so no settle path can forget the
	// finish time. It writes to t, which callers pass as a copy (see
	// stampFinish).
	s.stampFinish(t)
	// Zero rather than the epoch, so "never finished" stays distinct.
	var finishedAt, changedAt, confirmDue, seedingEnded int64
	if !t.FinishedAt.IsZero() {
		finishedAt = t.FinishedAt.UnixMilli()
	}
	if !t.SeedingEnded.IsZero() {
		seedingEnded = t.SeedingEnded.UnixMilli()
	}
	if !t.ChangedAt.IsZero() {
		changedAt = t.ChangedAt.UnixMilli()
	}
	if !t.ConfirmDue.IsZero() {
		confirmDue = t.ConfirmDue.UnixMilli()
	}
	// nil when nobody has asked whether this transfer resumes.
	var resumable any
	if t.Resumable != nil {
		resumable = *t.Resumable
	}
	// nil when no rule had an opinion, so the task still follows the global
	// unpacking switch.
	var autoExtract any
	if t.AutoExtract != nil {
		autoExtract = *t.AutoExtract
	}
	// Variable-length lists are stored as JSON in one column.
	matched := ""
	if len(t.MatchedRules) > 0 {
		b, err := json.Marshal(t.MatchedRules)
		if err != nil {
			return err
		}
		matched = string(b)
	}
	torrentFiles := ""
	if len(t.TorrentFiles) > 0 {
		b, err := json.Marshal(t.TorrentFiles)
		if err != nil {
			return err
		}
		torrentFiles = string(b)
	}
	trackers := ""
	if len(t.Trackers) > 0 {
		b, err := json.Marshal(t.Trackers)
		if err != nil {
			return err
		}
		trackers = string(b)
	}
	magnetFiles := ""
	if len(t.MagnetFiles) > 0 {
		b, err := json.Marshal(t.MagnetFiles)
		if err != nil {
			return err
		}
		magnetFiles = string(b)
	}
	workFiles := ""
	if len(t.WorkFiles) > 0 {
		b, err := json.Marshal(t.WorkFiles)
		if err != nil {
			return err
		}
		workFiles = string(b)
	}
	unpacked := ""
	if len(t.Unpacked) > 0 {
		b, err := json.Marshal(t.Unpacked)
		if err != nil {
			return err
		}
		unpacked = string(b)
	}
	serviceJob := ""
	if t.ServiceJob != nil {
		b, err := json.Marshal(t.ServiceJob)
		if err != nil {
			return err
		}
		serviceJob = string(b)
	}
	password, err := s.sealPassword(t.Password)
	if err != nil {
		return err
	}
	downloadPassword, err := s.sealPassword(t.DownloadPassword)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT OR REPLACE INTO tasks (`+columns+`)
		 VALUES (`+placeholders+`)`,
		t.ID, t.URL, t.Name, t.Package, t.Resolver, t.Size, t.Loaded, t.Speed,
		string(t.Status), t.Error, t.CreatedAt.UnixMilli(),
		t.Dir, password, string(t.Online), t.Retries, nextTry, t.Priority, t.Position,
		t.Checksum, t.Comment, t.Chunks, autoExtract, matched,
		finishedAt, t.Enabled, t.Skipped, t.SkipReason, t.Forced,
		downloadPassword, t.ExpectedHash, t.Connection, t.Host, t.Source, t.MirrorOf,
		resumable, t.Filename, t.Variant, t.ManualPackage,
		string(t.Reason), string(t.Origin), changedAt, t.ArchivePart, torrentFiles,
		t.InfoHash, trackers, string(t.Mode),
		t.Category, t.ExtractDir, t.VariantOff, t.AudioBitrate, confirmDue,
		t.CreatedAt.Nanosecond()%int(time.Millisecond), t.File, string(t.Unpack), t.ResolverPin,
		serviceJob, seedingEnded, t.SkipCode, codeParams(t.SkipParams), t.RejectCode, codeParams(t.RejectParams),
		magnetFiles, string(t.ErrorCode), codeParams(t.ErrorParams),
		t.Uploaded, t.Ratio, t.SeedSeconds, t.SeedingOver, t.SeedMark.Ratio, t.SeedMark.SeedSeconds, workFiles, t.BrowserFile, unpacked, t.AudioLang, string(t.SponsorBlock), string(t.Series), t.AddedByAdmin)
	if err != nil {
		return err
	}
	// The history is written in the same save, so a finished download is
	// recorded before anything can trim it from the list. A no-op otherwise.
	if err := s.recordFinished(t); err != nil {
		return err
	}
	return s.recordMedia(t)
}

// codeParams is the values of a code as their column holds them, empty for
// none. A map of strings always encodes.
func codeParams(p map[string]string) string {
	if len(p) == 0 {
		return ""
	}
	b, _ := json.Marshal(p)
	return string(b)
}

// Delete takes a task out of the list. The history keeps its row: clearing the
// list says nothing about what was downloaded, which is why the history is not
// a view over this table.
func (s *Store) Delete(id string) error {
	if _, err := s.db.Exec(`DELETE FROM tasks WHERE id=?`, id); err != nil {
		return err
	}
	// A video the task never finished leaves nothing to remember.
	_, err := s.db.Exec(`DELETE FROM `+mediaTable+` WHERE task_id=? AND finished_at=0`, id)
	return err
}

func (s *Store) All() ([]*core.Task, error) {
	rows, err := s.db.Query(`SELECT ` + columns + ` FROM tasks ORDER BY created_at, created_ns`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*core.Task
	for rows.Next() {
		t := &core.Task{}
		var status, online, matched, reason, origin, torrentFiles, trackers, mode, unpack, serviceJob string
		var skipParams, rejectParams, magnetFiles, errorCode, errorParams, workFiles, unpacked, sponsorBlock, series string
		var created, createdNs, nextTry, finishedAt, changedAt, confirmDue, seedingEnded int64
		var autoExtract, resumable sql.NullBool
		if err := rows.Scan(&t.ID, &t.URL, &t.Name, &t.Package, &t.Resolver,
			&t.Size, &t.Loaded, &t.Speed, &status, &t.Error, &created,
			&t.Dir, &t.Password, &online, &t.Retries, &nextTry, &t.Priority, &t.Position,
			&t.Checksum, &t.Comment, &t.Chunks, &autoExtract, &matched,
			&finishedAt, &t.Enabled, &t.Skipped, &t.SkipReason, &t.Forced,
			&t.DownloadPassword, &t.ExpectedHash, &t.Connection, &t.Host, &t.Source, &t.MirrorOf,
			&resumable, &t.Filename, &t.Variant, &t.ManualPackage,
			&reason, &origin, &changedAt, &t.ArchivePart, &torrentFiles,
			&t.InfoHash, &trackers, &mode,
			&t.Category, &t.ExtractDir, &t.VariantOff, &t.AudioBitrate, &confirmDue,
			&createdNs, &t.File, &unpack, &t.ResolverPin, &serviceJob, &seedingEnded,
			&t.SkipCode, &skipParams, &t.RejectCode, &rejectParams, &magnetFiles, &errorCode, &errorParams,
			&t.Uploaded, &t.Ratio, &t.SeedSeconds, &t.SeedingOver, &t.SeedMark.Ratio, &t.SeedMark.SeedSeconds, &workFiles, &t.BrowserFile, &unpacked, &t.AudioLang, &sponsorBlock, &series, &t.AddedByAdmin); err != nil {
			return nil, err
		}
		s.openPasswords(t)
		t.Status = core.Status(status)
		t.ErrorCode = core.ErrorCode(errorCode)
		t.Unpack = core.UnpackResult(unpack)
		t.Online = core.Availability(online)
		t.Reason = core.Reason(reason)
		t.Mode = core.DownloadMode(mode)
		t.Origin = core.Origin(origin)
		t.CreatedAt = time.UnixMilli(created).Add(time.Duration(createdNs))
		if nextTry > 0 {
			t.NextTry = time.UnixMilli(nextTry)
		}
		if finishedAt > 0 {
			t.FinishedAt = time.UnixMilli(finishedAt)
		}
		if seedingEnded > 0 {
			t.SeedingEnded = time.UnixMilli(seedingEnded)
		}
		if changedAt > 0 {
			t.ChangedAt = time.UnixMilli(changedAt)
		}
		if confirmDue > 0 {
			t.ConfirmDue = time.UnixMilli(confirmDue)
		}
		if autoExtract.Valid {
			v := autoExtract.Bool
			t.AutoExtract = &v
		}
		if resumable.Valid {
			v := resumable.Bool
			t.Resumable = &v
		}
		if sponsorBlock != "" {
			t.SponsorBlock = json.RawMessage(sponsorBlock)
		}
		if series != "" {
			t.Series = json.RawMessage(series)
		}
		if matched != "" {
			// A malformed list is not worth failing the reload over; it only
			// explains where the task landed.
			_ = json.Unmarshal([]byte(matched), &t.MatchedRules)
		}
		if torrentFiles != "" {
			_ = json.Unmarshal([]byte(torrentFiles), &t.TorrentFiles)
		}
		if trackers != "" {
			_ = json.Unmarshal([]byte(trackers), &t.Trackers)
		}
		if magnetFiles != "" {
			_ = json.Unmarshal([]byte(magnetFiles), &t.MagnetFiles)
		}
		if workFiles != "" {
			_ = json.Unmarshal([]byte(workFiles), &t.WorkFiles)
		}
		if unpacked != "" {
			_ = json.Unmarshal([]byte(unpacked), &t.Unpacked)
		}
		if skipParams != "" {
			_ = json.Unmarshal([]byte(skipParams), &t.SkipParams)
		}
		if rejectParams != "" {
			_ = json.Unmarshal([]byte(rejectParams), &t.RejectParams)
		}
		if errorParams != "" {
			_ = json.Unmarshal([]byte(errorParams), &t.ErrorParams)
		}
		if serviceJob != "" {
			var j core.ServiceJob
			if json.Unmarshal([]byte(serviceJob), &j) == nil && j.ID != "" {
				t.ServiceJob = &j
			}
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The one connection is the rows' until they close.
	rows.Close()
	media, err := s.taskMedia()
	if err != nil {
		return nil, err
	}
	for _, t := range out {
		t.Media = media[t.ID]
	}
	return out, nil
}
