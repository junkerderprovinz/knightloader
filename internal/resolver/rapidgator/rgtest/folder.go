package rgtest

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Folder is one public folder. Files and Folders name what is in it by id.
type Folder struct {
	Name    string
	Files   []string
	Folders []string
}

// folderRow is one line of a folder page.
type folderRow struct {
	Path string
	Name string
	Size string
}

// AddFolder puts f under id, a number, and returns its link as people paste
// it.
func (s *Server) AddFolder(id string, f Folder) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.folders[id] = f
	return "https://rapidgator.net" + folderPath(id, f)
}

// RowsPerPage sets how many lines a folder page shows.
func (s *Server) RowsPerPage(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rowsPerPage = n
}

func folderPath(id string, f Folder) string {
	return "/folder/" + id + "/" + url.PathEscape(f.Name) + ".html"
}

// folder answers a folder page, subfolders first. A folder inside that the
// server does not hold is still listed, as one deleted since.
func (s *Server) folder(w http.ResponseWriter, r *http.Request, rest string) {
	id, _, _ := strings.Cut(rest, "/")
	f, ok := s.folders[id]
	w.Header().Set("Content-Type", "text/html; charset=UTF-8")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "<html><head><title>Error 404</title></head><body>E_FOLDERNOTFOUND</body></html>")
		return
	}
	var rows []folderRow
	for _, sub := range f.Folders {
		rows = append(rows, folderRow{Path: folderPath(sub, s.folders[sub]), Name: s.folders[sub].Name})
	}
	for _, file := range f.Files {
		row := folderRow{Path: "/file/" + file + "/" + url.PathEscape(s.files[file].Name) + ".html", Name: s.files[file].Name}
		if n := len(s.files[file].Body); n > 0 {
			row.Size = fmt.Sprintf("%.2f KB", float64(n)/1024)
		}
		rows = append(rows, row)
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = max(page, 1)
	last := max((len(rows)+s.rowsPerPage-1)/s.rowsPerPage, 1)
	var others []string
	for n := 1; n <= last && last > 1; n++ {
		others = append(others, folderPath(id, f)+"?page="+strconv.Itoa(n))
	}
	from := min((page-1)*s.rowsPerPage, len(rows))
	_ = pages.ExecuteTemplate(w, "folder.html", map[string]any{
		"Name":  f.Name,
		"Rows":  rows[from:min(from+s.rowsPerPage, len(rows))],
		"Pages": others,
	})
}
