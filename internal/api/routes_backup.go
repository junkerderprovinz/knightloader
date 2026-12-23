package api

// Backup and restore. The archive bundles the SQLite store and settings.json,
// which is also where the rule sets and the timetable live. While the app has a
// password the archive is locked to it, and without one the secrets stay out.
// The automatic backups are the same archive, written into the data directory
// on a schedule. See internal/backup for why a restore validates everything up
// front but applies nothing until the next process start.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

func registerBackup(reg *Registry, a *app.App) {
	reg.Add(http.MethodPost, "/api/system/backup",
		"download the store and settings as one archive, locked with the access password, or without the stored passwords while there is none. It takes no password of its own",
		func(w http.ResponseWriter, r *http.Request) {
			if withoutBackupPassword(w, r) {
				downloadBackup(w, a)
			}
		})

	reg.Add(http.MethodPut, "/api/system/backup-password",
		"drop the backup password an older version kept, with an empty password. Backups are locked with the access password, so another one is refused",
		func(w http.ResponseWriter, r *http.Request) {
			if !withoutBackupPassword(w, r) {
				return
			}
			if err := a.BackupLock.Remove(backup.OlderPassword); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, a.AutoBackupState())
		})

	reg.Add(http.MethodGet, "/api/system/backups",
		"the automatic backups in the data directory, when the next one is due and how the last run went",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, a.AutoBackupState())
		})

	reg.Add(http.MethodGet, "/api/system/backups/{name}",
		"download one automatic backup, as the schedule wrote it",
		func(w http.ResponseWriter, r *http.Request) {
			downloadAutoBackup(w, r, a)
		})

	reg.Add(http.MethodPost, "/api/system/restore/check",
		"validate an uploaded backup without staging it, and say whether it comes from an instance in a pairing group, what becomes of the login and which secrets a backup without them leaves to enter again",
		func(w http.ResponseWriter, r *http.Request) {
			data, ok := readUpload(w, r, a)
			if !ok {
				return
			}
			if report, ok := checkUpload(w, a, data); ok {
				writeJSON(w, report)
			}
		})

	reg.Add(http.MethodPost, "/api/system/restore",
		"validate an uploaded backup and stage it; a restart applies it. A locked backup needs the password that was in force when it was made in the form field backupPassword, and one sealed by an older version its key in appKey. With a login password set it has to be entered again in the form field password, unless the sign-in is from moments ago",
		func(w http.ResponseWriter, r *http.Request) {
			uploadRestore(w, r, a)
		})
}

// maxPasswordBody bounds the body of the routes that took a backup password.
const maxPasswordBody = 64 << 10

// withoutBackupPassword reads the body of a route that took a backup password
// and refuses one, so nobody relies on a password that locks nothing.
func withoutBackupPassword(w http.ResponseWriter, r *http.Request) bool {
	var body struct {
		Password string `json:"password"`
	}
	if !decodeJSONUpTo(w, r, &body, maxPasswordBody) {
		return false
	}
	if body.Password != "" {
		writeRefusal(w, http.StatusGone, "backup.ownPassword",
			"a backup takes no password of its own; it is locked with the access password", nil)
		return false
	}
	return true
}

// downloadBackup sends the archive. It wants no fresh sign-in, since the
// stored passwords in it open only with the access password.
func downloadBackup(w http.ResponseWriter, a *app.App) {
	parts, err := a.PrepareBackup()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Locking needs the whole archive, so a failure can still be answered
	// as one.
	var buf bytes.Buffer
	if err := a.WriteBackup(&buf, parts); err != nil {
		http.Error(w, "could not build the backup: "+err.Error(), http.StatusInternalServerError)
		return
	}
	name := backup.DownloadName(time.Now(), parts.Locked())
	w.Header().Set("Content-Type", backupType(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(buf.Bytes())
}

// backupType is the content type of a backup file by its name.
func backupType(name string) string {
	if strings.HasSuffix(name, ".zip") {
		return "application/zip"
	}
	return "application/octet-stream"
}

// downloadAutoBackup sends one automatic backup from the backups folder. The
// name is checked against the names the schedule writes before it becomes a
// path, so nothing else in the data directory can be reached through it.
func downloadAutoBackup(w http.ResponseWriter, r *http.Request, a *app.App) {
	name := r.PathValue("name")
	if _, ok := backup.ParseAutoName(name); !ok {
		http.Error(w, "there is no automatic backup called "+name, http.StatusNotFound)
		return
	}
	f, err := os.Open(filepath.Join(a.AutoBackupDir(), name))
	if err != nil {
		http.Error(w, "there is no automatic backup called "+name, http.StatusNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", backupType(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	// Too late for http.Error once this starts, as with the log files.
	_, _ = io.Copy(w, f)
}

// readUpload reads and opens the backup a restore route was sent, and answers
// the request itself when it cannot.
func readUpload(w http.ResponseWriter, r *http.Request, a *app.App) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, backup.MaxUploadBytes+1<<20)
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "send the backup as a multipart form field named \"file\"", http.StatusBadRequest)
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, backup.MaxUploadBytes+1))
	if err != nil {
		http.Error(w, "could not read the uploaded backup", http.StatusBadRequest)
		return nil, false
	}
	if len(data) > backup.MaxUploadBytes {
		http.Error(w, fmt.Sprintf("a backup over %d bytes is refused", backup.MaxUploadBytes), http.StatusRequestEntityTooLarge)
		return nil, false
	}

	// The app key of the instance that made the backup, for one sealed under
	// another key than this instance's.
	var uploadKey *appkey.Key
	if v := r.FormValue("appKey"); strings.TrimSpace(v) != "" {
		if uploadKey, err = appkey.Parse(v); err != nil {
			writeRefusal(w, http.StatusBadRequest, "restore.appKeyInvalid", err.Error(), nil)
			return nil, false
		}
	}
	data, err = backup.Open(data, r.FormValue("backupPassword"), a.AppKey, uploadKey)
	switch {
	case err == nil:
		return data, true
	case errors.Is(err, backup.ErrNeedsKey):
		writeRefusal(w, http.StatusBadRequest, "restore.appKeyMissing", err.Error(), nil)
	case errors.Is(err, backup.ErrWrongKey):
		writeRefusal(w, http.StatusBadRequest, "restore.appKeyWrong", err.Error(), nil)
	case errors.Is(err, backup.ErrLocked):
		writeRefusal(w, http.StatusBadRequest, "restore.backupLocked", err.Error(), nil)
	case errors.Is(err, backup.ErrLockPassword):
		writeRefusal(w, http.StatusBadRequest, "restore.backupPasswordWrong", err.Error(), nil)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
	return nil, false
}

// checkUpload validates an upload as a restore would take it, and answers the
// request itself when it cannot.
func checkUpload(w http.ResponseWriter, a *app.App, data []byte) (backup.Report, bool) {
	live, err := a.RestoreLive()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return backup.Report{}, false
	}
	report, err := backup.Check(data, buildinfo.Version, live)
	return report, refuseStage(w, err)
}

// refuseStage answers a bundle that failed validation and reports whether it
// passed.
func refuseStage(w http.ResponseWriter, err error) bool {
	if errors.Is(err, store.ErrNewerSchema) {
		writeRefusal(w, http.StatusBadRequest, "restore.newerSchema", err.Error(), nil)
		return false
	}
	if err != nil {
		// Verbatim: every error validation returns names which check failed.
		// "invalid file" would send somebody re-uploading the same broken
		// archive.
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func uploadRestore(w http.ResponseWriter, r *http.Request, a *app.App) {
	data, ok := readUpload(w, r, a)
	if !ok {
		return
	}
	if _, ok := checkUpload(w, a, data); !ok {
		return
	}
	// A backup can bring a login that locks the owner out, and always brings
	// its pairing and its assistants' tokens, so a session left open on an
	// unattended screen is not enough, as for the phrase.
	if !freshSignIn(a, w, r, r.FormValue("password")) {
		return
	}
	manifest, err := backup.Stage(a.DataDir, data, buildinfo.Version, a.AppKey)
	if !refuseStage(w, err) {
		return
	}

	// The bundle is staged either way; RequestExit only decides whether this
	// process can also trigger the restart that applies it. A container
	// restarted on its supervisor's schedule still finds the staged restore
	// on its next boot, through backup.ApplyPending.
	restarting := a.RequestExit != nil && a.RequestExit(true)
	status := "validated and staged; restart the server to apply it"
	if restarting {
		status = "validated and staged; the server is restarting to apply it"
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]any{
		"manifest":   manifest,
		"restarting": restarting,
		"status":     status,
	})
}
