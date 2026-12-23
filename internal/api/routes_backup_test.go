package api

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/store"
)

// backupPassword is the login password of backupServer, which a restore wants
// typed again.
const backupPassword = "a-good-password"

func backupServer(t *testing.T) (*app.App, *httptest.Server) {
	t.Helper()
	a, srv := openBackupServer(t)
	// The bare mux has no session guard, so the tests need no sign-in.
	setPassword(t, a, backupPassword)
	if err := a.BackupLock.Set(access.Owner, backupPassword); err != nil {
		t.Fatal(err)
	}
	return a, srv
}

// openBackupServer is backupServer on an instance without a login password.
func openBackupServer(t *testing.T) (*app.App, *httptest.Server) {
	t.Helper()
	a := testApp(t)
	reg := newRegistry()
	registerBackup(reg, a)
	mux := http.NewServeMux()
	reg.attach(mux, http.NotFoundHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return a, srv
}

// TestDownloadBackupIsARestorableArchive is the route end to end: what a POST
// produces opens to what internal/backup.Stage accepts, carrying the three
// entries a restore needs and the real secrets.
func TestDownloadBackupIsARestorableArchive(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	if err := a.Store.Save(&core.Task{ID: "t1", Name: "file.bin", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	withRouterPassword(t, a)

	resp, raw := downloadArchive(t, srv.URL)
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("Content-Disposition = %q, want an attachment", cd)
	}
	for _, want := range []string{"manifest.json", "settings.json", "knightloader.db"} {
		if archiveEntry(t, raw, want) == nil {
			t.Errorf("archive is missing %s", want)
		}
	}

	// Unredacted: a restored settings.json carries the real secret, not the
	// placeholder GET /api/settings would show a browser.
	settingsBytes := archiveEntry(t, raw, "settings.json")
	if !bytes.Contains(settingsBytes, []byte("correct-router-password")) {
		t.Error("the backup does not carry the real router password; a restore from it could not put it back")
	}
	if bytes.Contains(settingsBytes, []byte("********")) {
		t.Error("the backup carries a redacted placeholder instead of the real secret")
	}
}

// TestUploadRestoreStagesAValidBackup drives the route the way a settings page
// would: download a backup, then upload it back. It validates and stages
// without touching the live store or settings, and with RequestExit unset (the
// default on testApp) it says a manual restart is needed rather than claiming
// one is under way.
func TestUploadRestoreStagesAValidBackup(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	if err := a.Store.Save(&core.Task{ID: "t1", Name: "file.bin", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}

	_, archive := downloadArchive(t, srv.URL)

	code, body := postRestore(t, srv.URL+"/api/system/restore", archive, map[string]string{"password": backupPassword})
	if code != http.StatusAccepted {
		t.Fatalf("POST restore = %d: %s", code, body)
	}
	var result struct {
		Manifest   backup.Manifest `json:"manifest"`
		Restarting bool            `json:"restarting"`
		Status     string          `json:"status"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decoding the restore response: %v (%s)", err, body)
	}
	if result.Restarting {
		t.Error("restarting=true with RequestExit unset")
	}
	if result.Status == "" {
		t.Error("no status sentence in the restore response")
	}

	// Staged rather than applied: the live store this App still has open is
	// unaffected by an upload that only stages a restore for the next boot.
	if _, err := os.Stat(filepath.Join(a.DataDir, "restore-pending")); err != nil {
		t.Errorf("nothing was staged under DataDir: %v", err)
	}
	live, err := a.Store.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(live) != 1 {
		t.Errorf("the live store changed shape after a restore upload: %d tasks, want 1", len(live))
	}
}

// TestUploadRestoreTriggersRequestExit: with RequestExit wired, restore uses
// the same mechanism quit and restart do, so a successful upload does not sit
// waiting for somebody to press restart.
func TestUploadRestoreTriggersRequestExit(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	_, archive := downloadArchive(t, srv.URL)

	var restartCalled bool
	a.RequestExit = func(restart bool) bool { restartCalled = restart; return true }

	code, body := postRestore(t, srv.URL+"/api/system/restore", archive, map[string]string{"password": backupPassword})
	if code != http.StatusAccepted {
		t.Fatalf("POST restore = %d: %s", code, body)
	}
	if !restartCalled {
		t.Error("RequestExit was not called with restart=true after a validated upload")
	}
	var result struct {
		Restarting bool `json:"restarting"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if !result.Restarting {
		t.Error(`response reports restarting=false even though RequestExit accepted the request`)
	}
}

func TestARestoreWantsThePasswordTypedAgain(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	_, withLogin := downloadArchive(t, srv.URL)
	b, open := openBackupServer(t)
	_, withoutLogin := downloadArchive(t, open.URL)
	setPassword(t, b, backupPassword)

	for name, archive := range map[string][]byte{"with a login": withLogin, "without a login": withoutLogin} {
		for password, want := range map[string]string{"": "signInAgain", "not-it": "passwordWrong"} {
			code, body := postRestore(t, srv.URL+"/api/system/restore", archive, map[string]string{"password": password})
			if code != http.StatusForbidden || !bytes.Contains(body, []byte(want)) {
				t.Errorf("restoring a backup %s with password %q = %d %s, want 403 %s", name, password, code, body, want)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, "restore-pending")); err == nil {
		t.Fatal("a refused restore was staged")
	}
	if code, body := postRestore(t, srv.URL+"/api/system/restore", withLogin, map[string]string{"password": backupPassword}); code != http.StatusAccepted {
		t.Errorf("restore with the password typed again = %d %s, want 202", code, body)
	}
}

func TestAnInstanceWithoutAPasswordRestoresWithoutOne(t *testing.T) {
	t.Parallel()
	_, srv := openBackupServer(t)
	_, archive := downloadArchive(t, srv.URL)
	if code, body := postRestore(t, srv.URL+"/api/system/restore", archive, nil); code != http.StatusAccepted {
		t.Errorf("restore = %d %s, want 202", code, body)
	}
}

// TestUploadRestoreRejectsGarbage is the route-level half of
// internal/backup's own validation tests: the HTTP layer has to surface the
// specific reason, as plain text, rather than a generic 400.
func TestUploadRestoreRejectsGarbage(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	code, body := postMultipartFile(t, srv.URL+"/api/system/restore", "file", "backup.zip", []byte("not a zip"))
	if code != http.StatusBadRequest {
		t.Fatalf("POST restore with garbage = %d, want 400", code)
	}
	if len(body) == 0 {
		t.Error("no reason given for the rejected upload")
	}
}

// TestUploadRestoreRequiresTheFileField pins the multipart contract the error
// message promises: a request with no "file" field is a client bug, not a 500.
func TestUploadRestoreRequiresTheFileField(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("notfile", "irrelevant")
	mw.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/system/restore", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("POST restore with no file field = %d, want 400", resp.StatusCode)
	}
}

// postRestore uploads archive to a restore route with the form fields given,
// such as the app key of the instance that made it or the login password.
func postRestore(t *testing.T, url string, archive []byte, fields map[string]string) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", "backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(archive); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(url, mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

// postMultipartFile uploads data as a single-file multipart form, the shape
// routes_containers.go's upload route expects and this one mirrors.
func postMultipartFile(t *testing.T, url, field, filename string, data []byte) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

// A backup whose database a newer build has migrated is refused with a code
// the interface words, instead of being staged and failing every start after.
func TestARestoreFromANewerSchemaIsRefusedWithItsCode(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	_, archive := downloadArchive(t, srv.URL)

	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "knightloader.db" {
			data = newerSchema(t, data)
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	status, body := postMultipartFile(t, srv.URL+"/api/system/restore", "file", "backup.zip", out.Bytes())
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &refusal)
	if status != http.StatusBadRequest || refusal.Code != "restore.newerSchema" {
		t.Errorf("restore = %d %s, want 400 with code restore.newerSchema", status, body)
	}
}

// newerSchema returns the database file raw with a schema version past the
// one this build knows.
func newerSchema(t *testing.T, raw []byte) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "knightloader.db")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, store.SchemaVersion()+1)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
