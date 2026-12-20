// Package mdtest is a stand-in for ModDB: a file's page, the page that starts
// its download, the mirror link that redirects to the file and the mirror
// behind it. The pages are cut down from the live site's.
package mdtest

import (
	"bytes"
	"embed"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"
)

//go:embed pages
var pageFiles embed.FS

// File is one file the server holds, under its page's path such as
// /mods/brutal-doom/downloads/brutal-doom-v21.
type File struct {
	ID    string
	Title string
	Name  string
	Body  []byte
}

// Server is a fake ModDB. URL is the site and its mirror.
type Server struct {
	URL   string
	srv   *httptest.Server
	pages *template.Template

	mu    sync.Mutex
	files map[string]File
	asked []string
}

func New(t *testing.T) *Server {
	s := &Server{files: map[string]File{}, pages: template.Must(template.ParseFS(pageFiles, "pages/*.html"))}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// Add stores f under its page's path and returns the page's link.
func (s *Server) Add(path string, f File) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = f
	return "https://www.moddb.com" + path
}

// Asked lists every request, method and path, in order.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

func (s *Server) byID(id string) (string, File, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for p, f := range s.files {
		if f.ID == id {
			return p, f, true
		}
	}
	return "", File{}, false
}

// hash stands for the per-visit hash the live start page puts in its
// mirror link.
func hash(id string) string { return fmt.Sprintf("%032x", len(id)*7919) }

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.asked = append(s.asked, r.Method+" "+r.URL.Path)
	f, isPage := s.files[r.URL.Path]
	s.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case isPage:
		s.render(w, "file.html", map[string]any{
			"ID": f.ID, "Title": f.Title, "Name": f.Name, "Path": r.URL.Path,
			"Bytes": grouped(len(f.Body)), "Human": fmt.Sprintf("%.2fkb", float64(len(f.Body))/1024), "MD5": "a42f7a1f4fbec5b19591ece7f9811034",
		})
	case len(parts) >= 3 && parts[0] == "downloads" && parts[1] == "start":
		path, f, ok := s.byID(parts[2])
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.render(w, "start.html", map[string]any{"ID": f.ID, "Name": f.Name, "Mirror": "136", "Hash": hash(f.ID), "Slug": path[strings.LastIndex(path, "/")+1:]})
	case len(parts) == 5 && parts[0] == "downloads" && parts[1] == "mirror":
		_, f, ok := s.byID(parts[2])
		if !ok || parts[4] != hash(f.ID) {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, s.URL+"/dl/"+f.ID+"/"+f.Name+"?st=c2lnbmVk&e=1783942413", http.StatusFound)
	case len(parts) == 3 && parts[0] == "dl":
		_, f, ok := s.byID(parts[1])
		if !ok || r.URL.Query().Get("st") == "" {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, f.Name, time.Time{}, bytes.NewReader(f.Body))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) render(w http.ResponseWriter, name string, data map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	s.pages.ExecuteTemplate(w, name, data)
}

// grouped writes n with a comma between thousands, as the file page does.
func grouped(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
