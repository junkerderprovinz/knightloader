// Package fmtest is a stand-in for Filemail: the download page API the
// site's script reads a transfer and its file list from, and the file
// servers behind it. The not-found and bad-id answers are the live API's.
// The transfer, file list and password answers follow the fields the site's
// script reads, since no live transfer was at hand.
package fmtest

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

//go:embed answers
var answers embed.FS

// File is one file of a transfer.
type File struct {
	ID   string
	Name string
	Body []byte
}

// Transfer is one transfer the server holds under its link's id.
type Transfer struct {
	Subject string
	Files   []File
	// Password locks the transfer. Expired ones are past their date, and
	// Blocked ones were closed to downloads by their sender.
	Password string
	Expired  bool
	Blocked  bool
}

// Server is a fake Filemail. URL is its API and its file server.
type Server struct {
	URL string
	srv *httptest.Server

	mu        sync.Mutex
	transfers map[string]Transfer
	asked     []string
}

func New(t *testing.T) *Server {
	s := &Server{transfers: map[string]Transfer{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// Add stores a transfer under id and returns its link.
func (s *Server) Add(id string, tr Transfer) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transfers[id] = tr
	return "https://www.filemail.com/d/" + id
}

// Asked lists every request, method, path and query, in order.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.asked = append(s.asked, r.Method+" "+r.URL.RequestURI())
	s.mu.Unlock()
	switch {
	case strings.HasPrefix(r.URL.Path, "/files/"):
		s.file(w, r)
	case r.Header.Get("X-Api-Version") != "2.0":
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"type":"https://docs.api-versioning.org/problems#unspecified","title":"Unspecified API version","status":400,"detail":"An API version is required, but was not specified.","code":"ApiVersionUnspecified"}`))
	case r.URL.Path == "/downloadpage/transfer":
		s.transfer(w, r)
	case r.URL.Path == "/downloadpage/files":
		s.files(w, r)
	default:
		http.NotFound(w, r)
	}
}

func answer(w http.ResponseWriter, status int, name string) {
	b, _ := answers.ReadFile("answers/" + name)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b)
}

func (s *Server) find(id string) (Transfer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tr, ok := s.transfers[id]
	return tr, ok
}

func (s *Server) transfer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind, id, ok := strings.Cut(q.Get("id"), "/")
	if !ok || (kind != "d" && kind != "t" && kind != "r") {
		answer(w, http.StatusBadRequest, "invalid-id.json")
		return
	}
	tr, found := s.find(id)
	switch {
	case !found:
		answer(w, http.StatusNotFound, "not-found.json")
		return
	case tr.Password != "" && q.Get("password") == "":
		answer(w, http.StatusUnauthorized, "password-required.json")
		return
	case tr.Password != "" && q.Get("password") != tr.Password:
		answer(w, http.StatusUnauthorized, "wrong-password.json")
		return
	}
	var size int
	for _, f := range tr.Files {
		size += len(f.Body)
	}
	expires := time.Now().Add(7 * 24 * time.Hour).UnixMilli()
	if tr.Expired {
		expires = time.Now().Add(-time.Hour).UnixMilli()
	}
	data := map[string]any{
		"transfer": map[string]any{
			"id": id, "trackid": "3c1f9e2a-0000-4000-8000-00000000c0de", "subject": tr.Subject, "message": "",
			"numberoffiles": len(tr.Files), "size": size, "expiredate": expires, "isexpired": tr.Expired,
			"passwordprotected": tr.Password != "", "blockdownloads": tr.Blocked, "infected": false,
			"antivirusscanstatus": "Clean",
		},
		"filestoken": "ft-" + id,
	}
	if tr.Expired {
		data["recovery"] = map[string]any{"status": "unavailable"}
	}
	json.NewEncoder(w).Encode(map[string]any{"data": data, "responsestatus": "OK"})
}

func (s *Server) files(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutPrefix(r.URL.Query().Get("filestoken"), "ft-")
	tr, found := s.find(id)
	if !ok || !found {
		answer(w, http.StatusNotFound, "not-found.json")
		return
	}
	files := []map[string]any{}
	for _, f := range tr.Files {
		files = append(files, map[string]any{
			"fileid": f.ID, "filename": f.Name, "filesize": len(f.Body),
			"downloadurl":  s.URL + "/files/" + id + "/" + f.ID + "?filekey=k-" + f.ID,
			"smallpreview": "",
		})
	}
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"files": files, "containsmorefiles": 0}, "responsestatus": "OK"})
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/files/"), "/")
	if len(parts) == 2 {
		if tr, ok := s.find(parts[0]); ok {
			for _, f := range tr.Files {
				if f.ID == parts[1] {
					w.Header().Set("Content-Disposition", `attachment; filename="`+f.Name+`"`)
					http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.Body))
					return
				}
			}
		}
	}
	http.NotFound(w, r)
}
