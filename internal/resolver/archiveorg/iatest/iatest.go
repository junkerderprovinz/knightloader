// Package iatest is a stand-in for the Internet Archive: the metadata API,
// the download links with their redirect to a storage server, and the
// sign-in. The answers are shaped as the live archive's are, those of a
// sign-in as the archive's own client reads them.
package iatest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Email and Password are the login the archive takes.
const (
	Email    = "john@example.com"
	Password = "swordfish"
)

const session = "logged-in-user=john%40example.com; logged-in-sig=0123abcd"

// File is one file of an item, by its path in it.
type File struct {
	Source, Format string
	// Original is the file the archive made a derivative from.
	Original string
	Body     string
	// Members files are shown to signed-in visitors only, Kept files to
	// nobody.
	Members, Kept bool
}

// Item is one item the server holds under its identifier.
type Item struct {
	Title      string
	MediaType  string
	Collection []string
	Files      map[string]File
}

// Server is a fake archive.
type Server struct {
	*httptest.Server

	mu      sync.Mutex
	items   map[string]Item
	refusal string
	signIns int
	asked   int
}

func New(t *testing.T) *Server {
	s := &Server{items: map[string]Item{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *Server) Add(id string, it Item) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[id] = it
}

// Refuse makes the sign-in answer with reason, whatever the login.
func (s *Server) Refuse(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusal = reason
}

// SignIns is how often somebody signed in or tried to, and Asked how often an
// item was read.
func (s *Server) SignIns() int { s.mu.Lock(); defer s.mu.Unlock(); return s.signIns }
func (s *Server) Asked() int   { s.mu.Lock(); defer s.mu.Unlock(); return s.asked }

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kind, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	switch kind {
	case "metadata":
		s.asked++
		s.metadata(w, rest)
	case "download":
		http.Redirect(w, r, "/0/items/"+strings.TrimPrefix(r.URL.EscapedPath(), "/download/"), http.StatusFound)
	case "0":
		s.file(w, r, strings.TrimPrefix(rest, "items/"))
	case "services":
		s.signIn(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) metadata(w http.ResponseWriter, id string) {
	it, ok := s.items[id]
	if !ok {
		_, _ = w.Write([]byte("{}"))
		return
	}
	files := []map[string]string{{"name": "__ia_thumb.jpg", "source": "original", "format": "JPEG Thumb", "size": "7"},
		{"name": id + "_meta.xml", "source": "original", "format": "Metadata"},
		{"name": id + "_archive.torrent", "source": "metadata", "format": "Archive BitTorrent", "size": "9"}}
	for name, f := range it.Files {
		e := map[string]string{"name": name, "source": f.Source, "format": f.Format, "size": strconv.Itoa(len(f.Body))}
		if f.Original != "" {
			e["original"] = f.Original
		}
		if f.Members || f.Kept {
			e["private"] = "true"
		}
		files = append(files, e)
	}
	meta := map[string]any{"identifier": id, "title": it.Title, "mediatype": it.MediaType}
	switch len(it.Collection) {
	case 0:
	case 1:
		meta["collection"] = it.Collection[0]
	default:
		meta["collection"] = it.Collection
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"metadata": meta, "files": files})
}

func (s *Server) file(w http.ResponseWriter, r *http.Request, place string) {
	id, name, _ := strings.Cut(place, "/")
	f, ok := s.items[id].Files[name]
	switch {
	case !ok:
		http.NotFound(w, r)
		return
	case f.Kept, f.Members && r.Header.Get("Cookie") != session:
		http.Error(w, "<html><title>401 Authorization Required</title></html>", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if strings.HasSuffix(name, ".html") {
		w.Header().Set("Content-Type", "text/html")
	}
	if r.Header.Get("Range") == "bytes=0-0" {
		w.Header().Set("Content-Range", "bytes 0-0/"+strconv.Itoa(len(f.Body)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte(f.Body[:1]))
		return
	}
	_, _ = w.Write([]byte(f.Body))
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	s.signIns++
	reason := s.refusal
	switch {
	case reason != "":
	case r.FormValue("email") != Email:
		reason = "account_not_found"
	case r.FormValue("password") != Password:
		reason = "account_bad_password"
	default:
		user, sig, _ := strings.Cut(session, "; ")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "values": map[string]any{
			"screenname": "john",
			"cookies": map[string]string{
				"logged-in-user": strings.TrimPrefix(user, "logged-in-user=") + "; expires=Thu, 23-Dec-2027 10:00:00 GMT; path=/; domain=.archive.org",
				"logged-in-sig":  strings.TrimPrefix(sig, "logged-in-sig=") + "; expires=Thu, 23-Dec-2027 10:00:00 GMT; path=/; domain=.archive.org",
			},
		}})
		return
	}
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "values": map[string]string{"reason": reason}})
}
