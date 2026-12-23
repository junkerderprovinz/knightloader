package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
)

func newAppKey(t *testing.T) *appkey.Key {
	t.Helper()
	k, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// postBackup asks for a backup with the JSON body given.
func postBackup(t *testing.T, base string, body map[string]string) (*http.Response, []byte) {
	t.Helper()
	payload, _ := json.Marshal(body)
	resp, err := http.Post(base+"/api/system/backup", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, raw
}

// downloadBackupFile downloads a backup as it arrives.
func downloadBackupFile(t *testing.T, base string) (*http.Response, []byte) {
	t.Helper()
	resp, raw := postBackup(t, base, map[string]string{"password": ""})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST backup = %d: %s", resp.StatusCode, raw)
	}
	return resp, raw
}

// downloadArchive downloads a backup and opens it, which leaves the plain
// archive older builds wrote.
func downloadArchive(t *testing.T, base string) (*http.Response, []byte) {
	t.Helper()
	resp, raw := downloadBackupFile(t, base)
	archive, err := backup.Open(raw, backupPassword)
	if err != nil {
		t.Fatal(err)
	}
	return resp, archive
}

func archiveEntry(t *testing.T, archive []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	f, err := zr.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func withRouterPassword(t *testing.T, a *app.App) {
	t.Helper()
	s := a.Settings.Get()
	s.Reconnect.Password = "correct-router-password"
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
}

func TestADownloadIsLockedWithTheAccessPasswordAndRestoresOnlyWithIt(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	withRouterPassword(t, a)

	resp, locked := downloadBackupFile(t, srv.URL)
	if !backup.IsLocked(locked) || bytes.Contains(locked, []byte("correct-router-password")) {
		t.Fatal("the download is readable without the password")
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasSuffix(cd, `-locked.age"`) {
		t.Errorf("Content-Disposition = %q, want a -locked.age name", cd)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/octet-stream" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("Content-Type = %q with nosniff %q", ct, resp.Header.Get("X-Content-Type-Options"))
	}

	for password, want := range map[string]string{"": "restore.backupLocked", "not-it": "restore.backupPasswordWrong"} {
		for _, route := range []string{"/api/system/restore/check", "/api/system/restore"} {
			status, body := postRestore(t, srv.URL+route, locked, map[string]string{"backupPassword": password, "password": backupPassword})
			if status != http.StatusBadRequest || refusalCode(body) != want {
				t.Errorf("%s with backup password %q = %d %s, want 400 %s", route, password, status, body, want)
			}
		}
	}
	status, body := postRestore(t, srv.URL+"/api/system/restore", locked, map[string]string{"backupPassword": backupPassword, "password": backupPassword})
	if status != http.StatusAccepted {
		t.Fatalf("restoring with the backup password = %d: %s", status, body)
	}
}

func TestWithoutAnAccessPasswordADownloadLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	a, srv := openBackupServer(t)
	withRouterPassword(t, a)

	resp, archive := downloadBackupFile(t, srv.URL)
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasSuffix(cd, `-without-passwords.zip"`) {
		t.Errorf("Content-Disposition = %q, want a -without-passwords.zip name", cd)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/zip" {
		t.Errorf("Content-Type = %q, want application/zip", ct)
	}
	if bytes.Contains(archiveEntry(t, archive, "settings.json"), []byte("correct-router-password")) {
		t.Error("a backup without a password carries the router password")
	}
	for _, name := range backup.SecretFiles {
		if archiveEntry(t, archive, name) != nil {
			t.Errorf("a backup without a password carries %s", name)
		}
	}

	status, body := postMultipartFile(t, srv.URL+"/api/system/restore/check", "file", "backup.zip", archive)
	var report backup.Report
	if err := json.Unmarshal(body, &report); status != http.StatusOK || err != nil {
		t.Fatalf("check = %d %s", status, body)
	}
	if !report.WithoutSecrets || len(report.ReEnter) != 0 {
		t.Errorf("checked on its own instance = %+v, want without secrets and nothing to enter again", report)
	}

	_, fresh := backupServer(t)
	_, body = postMultipartFile(t, fresh.URL+"/api/system/restore/check", "file", "backup.zip", archive)
	if err := json.Unmarshal(body, &report); err != nil || !slices.Contains(report.ReEnter, "router") {
		t.Errorf("checked on another instance = %s, want the router to enter again", body)
	}
}

// The interfaces of version 3.2.0 still send a password of their own. An
// archive locked with another one, or with none, would only show at the restore.
func TestABackupTakesNoPasswordOfItsOwn(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	typed := map[string]string{"password": "a-backup-password", "loginPassword": backupPassword}
	resp, body := postBackup(t, srv.URL, typed)
	if resp.StatusCode != http.StatusGone || refusalCode(body) != "backup.ownPassword" {
		t.Errorf("a download with a password of its own = %d %.120s", resp.StatusCode, body)
	}
	code, _, body := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password", typed)
	if code != http.StatusGone || refusalCode(body) != "backup.ownPassword" {
		t.Errorf("setting a backup password = %d %.120s", code, body)
	}
	if !a.BackupLock.Fits(access.Owner, backupPassword) {
		t.Error("the refused password changed the lock")
	}
}

func TestRemovingTheBackupPasswordDropsOnlyTheOneOfTheVersionBefore(t *testing.T) {
	t.Parallel()
	a, srv := openBackupServer(t)
	if err := os.WriteFile(filepath.Join(a.DataDir, backup.LockFile), []byte(`{"password":"an-older-password"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	remove := func() app.AutoBackupState {
		t.Helper()
		code, _, body := sendJSON(t, http.DefaultClient, http.MethodPut, srv.URL+"/api/system/backup-password", map[string]string{"password": ""})
		var st app.AutoBackupState
		if err := json.Unmarshal(body, &st); code != http.StatusOK || err != nil {
			t.Fatalf("PUT backup-password = %d %s", code, body)
		}
		return st
	}
	if !a.AutoBackupState().Locked {
		t.Error("the older password does not show as a lock")
	}
	if remove().Locked {
		t.Error("the older password still locks the backups")
	}
	if err := a.BackupLock.Set(access.Owner, backupPassword); err != nil {
		t.Fatal(err)
	}
	if !remove().Locked {
		t.Error("the access password left the backups unlocked")
	}
}

func TestTheBackupDownloadTakesNoPasswordInTheAddress(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	resp, err := http.Get(srv.URL + "/api/system/backup?password=a-backup-password")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode < 400 {
		t.Errorf("GET backup = %d, want a refusal", resp.StatusCode)
	}
}

func TestASealedBackupIsRefusedWithoutItsKey(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	key := newAppKey(t)
	_, archive := downloadArchive(t, srv.URL)
	sealed, err := backup.Seal(key, archive)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		key  *appkey.Key
		code string
	}{
		{"no key", nil, "restore.appKeyMissing"},
		{"another key", newAppKey(t), "restore.appKeyWrong"},
	} {
		b, other := backupServer(t)
		b.AppKey = tc.key
		status, body := postMultipartFile(t, other.URL+"/api/system/restore", "file", "backup.zip.sealed", sealed)
		var refusal struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &refusal)
		if status != http.StatusBadRequest || refusal.Code != tc.code {
			t.Errorf("%s: restore = %d %s, want 400 with code %s", tc.name, status, body, tc.code)
		}
		if !strings.Contains(refusal.Error, appkey.EnvVar) {
			t.Errorf("%s: the refusal %q does not say which key is needed", tc.name, refusal.Error)
		}
	}

	b, same := backupServer(t)
	b.AppKey = key
	if status, body := postRestore(t, same.URL+"/api/system/restore", sealed, map[string]string{"password": backupPassword}); status != http.StatusAccepted {
		t.Errorf("restoring a sealed backup with its own key = %d %s", status, body)
	}
}

func TestTheSecurityPageSaysWhetherAnAppKeyIsSet(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	read := func() map[string]any {
		resp, err := http.Get(srv.URL + "/api/system/access")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := read()["appKey"]; got != false {
		t.Fatalf("appKey = %v without a key, want false", got)
	}
	a.AppKey = newAppKey(t)
	state := read()
	if got := state["appKey"]; got != true {
		t.Fatalf("appKey = %v with a key, want true", got)
	}
	if _, ok := state["appKeyCopiesUntil"]; ok {
		t.Fatal("appKeyCopiesUntil is set with no copies in the data folder")
	}
	made := time.Now()
	if _, err := appkey.KeepCopies(a.DataDir, []string{"settings.json", access.KeyFile}, made); err != nil {
		t.Fatal(err)
	}
	until, _ := read()["appKeyCopiesUntil"].(string)
	if got, err := time.Parse(time.RFC3339, until); err != nil || got.Before(made.Add(appkey.CopiesKept-time.Second)) {
		t.Fatalf("appKeyCopiesUntil = %q, want about seven days from now", until)
	}
}

func TestASealedBackupRestoresElsewhereWithItsKeyGiven(t *testing.T) {
	t.Parallel()
	_, srv := backupServer(t)
	key := newAppKey(t)
	_, archive := downloadArchive(t, srv.URL)
	sealed, err := backup.Seal(key, archive)
	if err != nil {
		t.Fatal(err)
	}

	for name, other := range map[string]*appkey.Key{"another key": newAppKey(t), "no key": nil} {
		b, srv := backupServer(t)
		b.AppKey = other
		if status, body := postRestore(t, srv.URL+"/api/system/restore", sealed, map[string]string{"appKey": key.Hex(), "password": backupPassword}); status != http.StatusAccepted {
			t.Errorf("%s: restore with the source's key = %d %s", name, status, body)
		}
	}

	_, other := backupServer(t)
	status, body := postRestore(t, other.URL+"/api/system/restore", sealed, map[string]string{"appKey": "not a key"})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "restore.appKeyInvalid") {
		t.Errorf("a key that does not parse = %d %s, want restore.appKeyInvalid", status, body)
	}
}

func TestWithoutCredentialsTheLockedDownloadLeavesTheSecretsOut(t *testing.T) {
	t.Parallel()
	a, srv := backupServer(t)
	withRouterPassword(t, a)
	cfg := a.Settings.Get()
	cfg.BackupCredentials = false
	if _, err := a.Settings.Set(cfg); err != nil {
		t.Fatal(err)
	}
	resp, archive := downloadArchive(t, srv.URL)
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "-locked") {
		t.Errorf("the download is called %q, want a locked one", resp.Header.Get("Content-Disposition"))
	}
	if bytes.Contains(archiveEntry(t, archive, "settings.json"), []byte("correct-router-password")) {
		t.Error("the download carries the router password")
	}
}
