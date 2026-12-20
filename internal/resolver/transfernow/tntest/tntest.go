// Package tntest is a stand-in for TransferNow: the API calls for a
// transfer's metadata and for a file's signed link, and the storage behind
// that link. The metadata and the not-found answer are shaped as the live
// API's are. The password parameter and the 403 for a wrong one follow
// JDownloader's plugin, since no locked transfer was at hand.
package tntest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// File is one file of a transfer.
type File struct {
	ID   string
	Name string
	Body []byte
}

// Transfer is one transfer the server holds under its id.
type Transfer struct {
	Name  string
	Files []File
	// Password locks the download of the files, not the metadata.
	Password string
	// Status is what the metadata says, ENABLED unless set.
	Status string
}

// Server is a fake TransferNow. URL is its API and its storage.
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

// Add stores a transfer under id and returns its link with secret, as the
// email to a recipient carries it.
func (s *Server) Add(id, secret string, tr Transfer) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transfers[id] = tr
	return "https://www.transfernow.net/dl/" + id + "/" + secret
}

// Asked lists every request, path and query, in order.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.asked = append(s.asked, r.URL.RequestURI())
	s.mu.Unlock()
	switch p := r.URL.Path; {
	case p == "/api/transfer/downloads/metadata":
		s.metadata(w, r)
	case p == "/api/transfer/downloads/link":
		s.link(w, r)
	case strings.HasPrefix(p, "/bucket/"):
		s.storage(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) find(id string) (Transfer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tr, ok := s.transfers[id]
	return tr, ok
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func notFound(w http.ResponseWriter, id string) {
	answer(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("ffff1496-5938-4cc7-9e59-c6140b5dfe56 - transfer %q does not exist", id)})
}

func (s *Server) metadata(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("transferId")
	tr, ok := s.find(id)
	if !ok {
		notFound(w, id)
		return
	}
	status := tr.Status
	if status == "" {
		status = "ENABLED"
	}
	files := []map[string]any{}
	var total int
	for _, f := range tr.Files {
		files = append(files, map[string]any{"id": f.ID, "name": f.Name, "size": len(f.Body)})
		total += len(f.Body)
	}
	now := time.Now().UTC()
	answer(w, http.StatusOK, map[string]any{
		"transferId": id, "needPassword": tr.Password != "",
		"validity": map[string]string{"from": now.Format(time.RFC3339), "to": now.Add(7 * 24 * time.Hour).Format(time.RFC3339)},
		"files":    files, "owner": map[string]string{"email": "sender@example.com", "planType": "NONE"},
		"subdomain": "www", "domain": "www.transfernow.net", "status": status, "limitedDownloads": false, "type": "S1",
		"allowPreview": true, "isSender": false, "langCode": "en", "inbox": false, "transferName": tr.Name,
		"sender": map[string]string{"email": "sender@example.com", "fullname": "A Sender"}, "size": total,
	})
}

func (s *Server) link(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := q.Get("transferId")
	tr, ok := s.find(id)
	if !ok {
		notFound(w, id)
		return
	}
	if tr.Password != "" && q.Get("password") != tr.Password {
		answer(w, http.StatusForbidden, map[string]string{"error": "wrong password"})
		return
	}
	for _, f := range tr.Files {
		if f.ID == q.Get("fileId") {
			answer(w, http.StatusOK, map[string]string{
				"url": s.URL + "/bucket/" + id + "/" + f.ID + "/" + url.PathEscape(f.Name) + "?X-Amz-Expires=86400&X-Amz-Signature=5c1f0e",
			})
			return
		}
	}
	answer(w, http.StatusNotFound, map[string]string{"error": "file not found"})
}

func (s *Server) storage(w http.ResponseWriter, r *http.Request) {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/bucket/"), "/", 3)
	if len(parts) == 3 {
		tr, _ := s.find(parts[0])
		for _, f := range tr.Files {
			if f.ID == parts[1] {
				http.ServeContent(w, r, f.Name, time.Time{}, bytes.NewReader(f.Body))
				return
			}
		}
	}
	http.NotFound(w, r)
}
