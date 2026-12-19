// Package fftest is a stand-in for Files.fm: the file pages with the file
// data their script reads, the page of a link that holds nothing, the
// folder listing of its API and the download script behind both. The pages
// and the listing are shaped as the live site's are. The password form of
// a locked folder follows JDownloader's plugin, since none was at hand.
package fftest

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"
)

//go:embed pages
var pageFiles embed.FS

// File is one file the server holds under its hash.
type File struct {
	Name string
	Body []byte
}

// Folder is one folder the server holds under its hash. Items are the
// hashes of its files and subfolders.
type Folder struct {
	Name  string
	Items []string
	// Locked folders answer the listing as private ones do and show a
	// password form.
	Locked bool
}

// Server is a fake Files.fm. URL is its site and its API.
type Server struct {
	URL string
	srv *httptest.Server

	pages *template.Template

	mu      sync.Mutex
	files   map[string]File
	folders map[string]Folder
	asked   []string
}

func New(t *testing.T) *Server {
	s := &Server{files: map[string]File{}, folders: map[string]Folder{}, pages: template.Must(template.ParseFS(pageFiles, "pages/*.html"))}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// AddFile stores f under hash and returns its link.
func (s *Server) AddFile(hash string, f File) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[hash] = f
	return "https://files.fm/f/" + hash
}

// AddFolder stores f under hash and returns its link.
func (s *Server) AddFolder(hash string, f Folder) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.folders[hash] = f
	return "https://files.fm/u/" + hash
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
	case strings.HasPrefix(p, "/f/"):
		s.filePage(w, strings.TrimPrefix(p, "/f/"))
	case strings.HasPrefix(p, "/u/"):
		s.folderPage(w, strings.TrimPrefix(p, "/u/"))
	case p == "/api/get_file_list_for_upload.php":
		s.list(w, r)
	case p == "/down.php":
		s.download(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) file(hash string) (File, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[hash]
	return f, ok
}

func (s *Server) folder(hash string) (Folder, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.folders[hash]
	return f, ok
}

// The live site answers a link that holds nothing with 200 and a page
// saying so.
func (s *Server) gone(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	s.pages.ExecuteTemplate(w, "gone.html", nil)
}

func (s *Server) filePage(w http.ResponseWriter, hash string) {
	f, ok := s.file(hash)
	if !ok {
		s.gone(w)
		return
	}
	name, _ := json.Marshal(f.Name)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	s.pages.ExecuteTemplate(w, "file.html", map[string]any{
		"Hash": hash, "ID": 1751555026, "Folder": "sft822rft3", "Name": f.Name, "NameJSON": string(name),
		"NameQuery": url.QueryEscape(f.Name), "Ext": strings.TrimPrefix(path.Ext(f.Name), "."), "Size": len(f.Body),
	})
}

func (s *Server) folderPage(w http.ResponseWriter, hash string) {
	f, ok := s.folder(hash)
	if !ok {
		s.gone(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if f.Locked {
		w.Write([]byte(`<!DOCTYPE html><html><body><form method="post"><input type="password" name="upl_passw"></form></body></html>`))
		return
	}
	w.Write([]byte(`<!DOCTYPE html><html><head><title>` + f.Name + ` | Files.fm.</title></head><body></body></html>`))
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	hash := r.URL.Query().Get("hash")
	f, ok := s.folder(hash)
	if !ok || f.Locked {
		w.Write([]byte(`{"error":"not_authenticated_user"}`))
		return
	}
	items := []map[string]any{}
	for i, h := range f.Items {
		if sub, ok := s.folder(h); ok {
			items = append(items, map[string]any{"id": 2252360000 + i, "type": "Folder", "hash": h, "name": sub.Name, "parent_upload_hash": hash})
			continue
		}
		file, _ := s.file(h)
		items = append(items, map[string]any{
			"id": 2252360590 + i, "type": "File", "hash": h, "name": file.Name, "Size": len(file.Body),
			"upload_date": "2026-12-09 14:38:24", "mod_date": "2026-12-09 13:56:44", "delete_key": "",
			"etag": "f77802f1eae84fd05dc595e84eea6898", "mime_type": "application/octet-stream",
			"extension": strings.TrimPrefix(path.Ext(file.Name), "."), "access_type": nil,
			"parent_upload_hash": hash, "parent_upload_add_files_key": "",
		})
	}
	json.NewEncoder(w).Encode(items)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	f, ok := s.file(r.URL.Query().Get("i"))
	if !ok {
		http.Redirect(w, r, "/private", http.StatusFound)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+f.Name+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.Body))
}
