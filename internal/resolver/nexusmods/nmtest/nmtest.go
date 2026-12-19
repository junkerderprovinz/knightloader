// Package nmtest is a stand-in for the Nexus Mods API: a mod, its file
// list, one file and its download links, all behind the apikey header, and
// the download server the links point at. Every call needs a key, so the
// answers follow the API's documentation and the field names of Nexus Mods'
// own client library (node-nexus-api) rather than a live answer.
package nmtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Key is the one API key the server takes.
const Key = "premium-key"

// File is one file of a mod.
type File struct {
	ID       int
	Name     string
	FileName string
	// Category is the file's section on the mod page, MAIN unless set.
	Category string
	Body     []byte
}

// Mod is one mod the server holds under its game and id.
type Mod struct {
	Name  string
	Files []File
}

// Server is a fake Nexus Mods API. URL is the API and the download server.
type Server struct {
	URL string
	// Premium is whether the key's member may ask for download links.
	Premium bool
	// Limited answers every call as the hourly limit does, until Reset.
	Limited bool
	Reset   time.Time

	srv *httptest.Server

	mu    sync.Mutex
	mods  map[string]Mod
	asked []string
}

func New(t *testing.T) *Server {
	s := &Server{Premium: true, mods: map[string]Mod{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// Add stores a mod of game under id and returns the link to its page.
func (s *Server) Add(game string, id int, m Mod) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mods[game+"/"+strconv.Itoa(id)] = m
	return fmt.Sprintf("https://www.nexusmods.com/%s/mods/%d", game, id)
}

// Asked lists every request's path, in order.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

var (
	modPath   = regexp.MustCompile(`^/v1/games/([a-z0-9]+)/mods/(\d+)\.json$`)
	filesPath = regexp.MustCompile(`^/v1/games/([a-z0-9]+)/mods/(\d+)/files\.json$`)
	filePath  = regexp.MustCompile(`^/v1/games/([a-z0-9]+)/mods/(\d+)/files/(\d+)\.json$`)
	linkPath  = regexp.MustCompile(`^/v1/games/([a-z0-9]+)/mods/(\d+)/files/(\d+)/download_link\.json$`)
	cdnPath   = regexp.MustCompile(`^/cdn/([a-z0-9]+)/(\d+)/(\d+)$`)
)

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.asked = append(s.asked, r.URL.Path)
	s.mu.Unlock()
	p := r.URL.Path
	if m := cdnPath.FindStringSubmatch(p); m != nil {
		s.download(w, r, m)
		return
	}
	if r.Header.Get("apikey") != Key {
		answer(w, http.StatusUnauthorized, map[string]string{"message": "Please provide a valid API Key"})
		return
	}
	if s.Limited {
		w.Header().Set("X-RL-Hourly-Limit", "100")
		w.Header().Set("X-RL-Hourly-Remaining", "0")
		w.Header().Set("X-RL-Hourly-Reset", s.Reset.UTC().Format("2006-01-02T15:04:05-07:00"))
		answer(w, http.StatusTooManyRequests, map[string]string{"msg": "You have fired too many requests. Please wait for some time."})
		return
	}
	w.Header().Set("X-RL-Hourly-Remaining", "96")
	switch {
	case modPath.MatchString(p):
		m := modPath.FindStringSubmatch(p)
		mod, ok := s.mod(m[1], m[2])
		if !ok {
			answer(w, http.StatusNotFound, map[string]any{"code": 404, "message": "Mod not found"})
			return
		}
		id, _ := strconv.Atoi(m[2])
		answer(w, http.StatusOK, map[string]any{"mod_id": id, "domain_name": m[1], "name": mod.Name, "available": true, "status": "published"})
	case filesPath.MatchString(p):
		m := filesPath.FindStringSubmatch(p)
		mod, ok := s.mod(m[1], m[2])
		if !ok {
			answer(w, http.StatusNotFound, map[string]any{"code": 404, "message": "Mod not found"})
			return
		}
		files := []map[string]any{}
		for _, f := range mod.Files {
			files = append(files, info(f))
		}
		answer(w, http.StatusOK, map[string]any{"files": files, "file_updates": []any{}})
	case filePath.MatchString(p):
		m := filePath.FindStringSubmatch(p)
		f, ok := s.file(m[1], m[2], m[3])
		if !ok {
			answer(w, http.StatusNotFound, map[string]string{"error": "File ID '" + m[3] + "' not found"})
			return
		}
		answer(w, http.StatusOK, info(f))
	case linkPath.MatchString(p):
		m := linkPath.FindStringSubmatch(p)
		if _, ok := s.file(m[1], m[2], m[3]); !ok {
			answer(w, http.StatusNotFound, map[string]string{"error": "File ID '" + m[3] + "' not found"})
			return
		}
		if !s.Premium {
			answer(w, http.StatusForbidden, map[string]any{"code": 403, "message": "You don't have permission to get download links from the API without visting nexusmods.com - this is for premium users only."})
			return
		}
		u := fmt.Sprintf("%s/cdn/%s/%s/%s", s.URL, m[1], m[2], m[3])
		answer(w, http.StatusOK, []map[string]string{
			{"name": "Nexus CDN", "short_name": "Nexus CDN", "URI": u + "?md5=Zm9v&expires=1797717224&user_id=1"},
			{"name": "Amsterdam", "short_name": "Amsterdam", "URI": u + "?mirror=ams"},
		})
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) mod(game, id string) (Mod, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.mods[game+"/"+id]
	return m, ok
}

func (s *Server) file(game, mod, id string) (File, bool) {
	m, ok := s.mod(game, mod)
	if !ok {
		return File{}, false
	}
	for _, f := range m.Files {
		if strconv.Itoa(f.ID) == id {
			return f, true
		}
	}
	return File{}, false
}

func info(f File) map[string]any {
	category, id := f.Category, 1
	switch category {
	case "":
		category = "MAIN"
	case "OPTIONAL":
		id = 3
	case "OLD_VERSION":
		id = 4
	case "ARCHIVED":
		id = 7
	}
	return map[string]any{
		"id": []int{f.ID, 1704}, "uid": 7318624272650 + f.ID, "file_id": f.ID, "name": f.Name, "version": "1.2",
		"category_id": id, "category_name": category, "is_primary": category == "MAIN", "size": len(f.Body) / 1024,
		"file_name": f.FileName, "uploaded_timestamp": 1797717224, "uploaded_time": "2026-12-19T21:53:44.000+00:00",
		"mod_version": "1.2", "external_virus_scan_url": nil, "description": "", "size_kb": len(f.Body) / 1024,
		"size_in_bytes": len(f.Body), "changelog_html": nil, "content_preview_link": "",
	}
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, m []string) {
	f, ok := s.file(m[1], m[2], m[3])
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, f.FileName, time.Time{}, bytes.NewReader(f.Body))
}
