// Package smashtest is a stand-in for Smash: the calls for a visitor's
// account, for the transfer behind a link, for its files and for a file's
// signed link, and the storage behind that link. The calls and their answers
// follow Smash's published SDK, its website's script and JDownloader's
// plugin. None of them was recorded from the live API.
package smashtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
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

// Transfer is one transfer the server holds.
type Transfer struct {
	Title string
	Files []File
	// Link is the address the transfer was given in place of its id, host
	// and path.
	Link string
	// Password is asked for as the website sends it, URL-encoded.
	Password string
	// Email has the sender ask every recipient for an email address.
	Email bool
	// Status is what the preview says, Uploaded unless set.
	Status string
	// Refuse is the name of an error the preview answers with instead.
	Refuse string
}

// Region is where the server holds its transfers. No other region knows
// them.
const Region = "eu-west-3"

// pageSize is how many files one page of a listing holds.
const pageSize = 2

// Server is a fake Smash. URL is its account service, its link service and
// its storage, and Transfers the template of its transfer services.
type Server struct {
	URL       string
	Transfers string
	srv       *httptest.Server

	mu        sync.Mutex
	life      time.Duration
	transfers map[string]Transfer
	links     map[string]string
	token     string
	refresh   string
	issued    int
	asked     []string
}

func New(t *testing.T) *Server {
	s := &Server{life: 24 * time.Hour, transfers: map[string]Transfer{}, links: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /account", s.account)
	mux.HandleFunc("PUT /token", s.renew)
	mux.HandleFunc("GET /target/{link}", s.known(s.target))
	mux.HandleFunc("GET /in/{region}/transfer/{id}/preview", s.known(s.open(s.preview)))
	mux.HandleFunc("GET /in/{region}/transfer/{id}/files/preview", s.known(s.open(s.files)))
	mux.HandleFunc("PUT /in/{region}/transfer/{id}/urls", s.known(s.open(s.urls)))
	mux.HandleFunc("GET /bucket/{id}/{file}", s.storage)
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.Method+" "+r.URL.RequestURI())
		s.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	s.Transfers = s.URL + "/in/{region}"
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// Add stores a transfer under id and returns its link.
func (s *Server) Add(id string, tr Transfer) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tr.Link == "" {
		tr.Link = "fromsmash.com/" + id
	}
	s.transfers[id] = tr
	s.links[tr.Link] = id
	return "https://" + tr.Link
}

// SetLife is how long a token handed out from here on is valid.
func (s *Server) SetLife(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.life = d
}

// Revoke has the server refuse the token it handed out last.
func (s *Server) Revoke() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = ""
}

// Forget has the server drop the account it made, refresh token and all.
func (s *Server) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token, s.refresh = "", ""
}

// Asked counts the requests that start with prefix, a method and a path.
func (s *Server) Asked(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, a := range s.asked {
		if strings.HasPrefix(a, prefix) {
			n++
		}
	}
	return n
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, status int, name, message string) {
	answer(w, status, map[string]any{"code": status, "name": name, "error": message, "requestId": "5d0c2c1e"})
}

// identity hands out the next token of the one account the server keeps.
func (s *Server) identity() map[string]any {
	s.issued++
	s.token, s.refresh = fmt.Sprintf("token-%d", s.issued), fmt.Sprintf("refresh-%d", s.issued)
	stamp := func(d time.Duration) string { return time.Now().Add(d).UTC().Format("2006-01-02T15:04:05.000Z") }
	return map[string]any{
		"id": "3f0c5b1e-8f3e-4c43-9d0a-1b7f7d6f2a11-ad", "username": nil, "region": "eu-central-1",
		"token":        map[string]string{"type": "Bearer", "token": s.token, "issuedAt": stamp(0), "expiration": stamp(s.life)},
		"refreshToken": map[string]string{"token": s.refresh, "issuedAt": stamp(0), "expiration": stamp(30 * 24 * time.Hour)},
	}
}

func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var body map[string]any
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) > 0 {
		refuse(w, http.StatusBadRequest, "InvalidParameterError", "a visitor's account carries no name")
		return
	}
	answer(w, http.StatusCreated, map[string]any{"account": s.identity()})
}

func (s *Server) renew(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.RefreshToken == "" || body.RefreshToken != s.refresh {
		refuse(w, http.StatusForbidden, "InvalidRefreshTokenError", "Invalid refresh token")
		return
	}
	answer(w, http.StatusOK, map[string]any{"identity": s.identity()})
}

// known lets a request through that carries the account's token.
func (s *Server) known(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		ok := s.token != "" && r.Header.Get("Authorization") == "Bearer "+s.token
		s.mu.Unlock()
		if !ok {
			refuse(w, http.StatusUnauthorized, "UnauthorizedError", "Unauthorized")
			return
		}
		next(w, r)
	}
}

func (s *Server) target(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	id, ok := s.links[r.PathValue("link")]
	s.mu.Unlock()
	if !ok {
		refuse(w, http.StatusNotFound, "NotFoundError", "Target "+r.PathValue("link")+" not found")
		return
	}
	answer(w, http.StatusOK, map[string]any{"target": map[string]string{
		"source": r.PathValue("link"), "target": id, "region": Region,
		"url": "https://transfer." + Region + ".fromsmash.co/transfer/" + id,
	}})
}

// open hands a request on with its transfer, past the password and the email
// address the transfer asks for.
func (s *Server) open(next func(http.ResponseWriter, *http.Request, Transfer)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		s.mu.Lock()
		tr, ok := s.transfers[id]
		s.mu.Unlock()
		password, _ := url.PathUnescape(r.Header.Get("Smash-Authorization"))
		switch {
		case !ok || r.PathValue("region") != Region:
			refuse(w, http.StatusNotFound, "NotFoundError", "Transfer "+id+" not found")
		case tr.Refuse != "":
			refuse(w, http.StatusForbidden, tr.Refuse, tr.Refuse)
		case password != tr.Password:
			refuse(w, http.StatusForbidden, "PasswordDoesNotMatchError", "Password does not match for "+id)
		case tr.Email && r.URL.Query().Get("e") == "":
			refuse(w, http.StatusForbidden, "InvalidEmailError", "Invalid email")
		default:
			next(w, r, tr)
		}
	}
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request, tr Transfer) {
	status := tr.Status
	if status == "" {
		status = "Uploaded"
	}
	answer(w, http.StatusOK, map[string]any{"transfer": map[string]any{
		"id": r.PathValue("id"), "title": tr.Title, "status": status, "region": Region,
		"preview": "Full", "filesNumber": len(tr.Files), "transferUrl": "https://" + tr.Link,
	}})
}

func (s *Server) files(w http.ResponseWriter, r *http.Request, tr Transfer) {
	from, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Query().Get("start"), "after-"))
	to := min(from+pageSize, len(tr.Files))
	files := []map[string]any{}
	for _, f := range tr.Files[from:to] {
		files = append(files, map[string]any{"id": f.ID, "name": f.Name, "size": len(f.Body), "crc32": 0})
	}
	body := map[string]any{"files": files}
	if to < len(tr.Files) {
		body["next"] = fmt.Sprintf("after-%d", to)
	}
	answer(w, http.StatusOK, body)
}

func (s *Server) urls(w http.ResponseWriter, r *http.Request, tr Transfer) {
	var body struct {
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	signed := []map[string]string{}
	for _, want := range body.Files {
		if slices.ContainsFunc(tr.Files, func(f File) bool { return f.ID == want.ID }) {
			signed = append(signed, map[string]string{
				"id": want.ID, "url": s.URL + "/bucket/" + r.PathValue("id") + "/" + want.ID + "?Expires=1797600000&Signature=5c1f0e",
			})
		}
	}
	answer(w, http.StatusOK, map[string]any{"transfer": map[string]any{"id": r.PathValue("id"), "files": signed}})
}

func (s *Server) storage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	tr := s.transfers[r.PathValue("id")]
	s.mu.Unlock()
	for _, f := range tr.Files {
		if f.ID == r.PathValue("file") {
			http.ServeContent(w, r, f.Name, time.Time{}, bytes.NewReader(f.Body))
			return
		}
	}
	http.NotFound(w, r)
}
