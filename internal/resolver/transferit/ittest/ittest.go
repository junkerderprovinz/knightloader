// Package ittest is a stand-in for the part of MEGA's API transfer.it runs
// on, answering in the shapes JDownloader's TransferIt plugins and
// transfer.it's own web client read: transfer info, the node listing with
// plain node keys and attributes sealed under them, and download addresses
// that serve the plain file.
package ittest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// Server is a fake API. URL is its base, as the client takes it.
type Server struct {
	URL string
	srv *httptest.Server

	mu        sync.Mutex
	transfers map[string]*Transfer
	quota     int64
	queries   []string
}

// Transfer is one transfer: its title, the token its password derives to,
// "" for an open one, and its nodes.
type Transfer struct {
	Title   string
	Token   string
	Expired bool
	Nodes   []Node
}

// Node is a file or folder of a transfer. A folder has no body.
type Node struct {
	Handle, Parent, Name string
	Body                 []byte
	Folder               bool
	key                  []byte
}

func New(t *testing.T) *Server {
	s := &Server{transfers: map[string]*Transfer{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /cs", s.api)
	mux.HandleFunc("GET /dl/{handle}", s.download)
	s.srv = httptest.NewServer(mux)
	s.URL = s.srv.URL
	t.Cleanup(s.srv.Close)
	return s
}

func (s *Server) Client() *http.Client { return s.srv.Client() }

// Add publishes t under the transfer handle xh.
func (s *Server) Add(xh string, t *Transfer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range t.Nodes {
		n := 32
		if t.Nodes[i].Folder {
			n = 16
		}
		t.Nodes[i].key = make([]byte, n)
		rand.Read(t.Nodes[i].key)
	}
	s.transfers[xh] = t
}

// SpendQuota makes every request for a download address answer that the
// transfer quota is used up for seconds more.
func (s *Server) SpendQuota(seconds int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quota = seconds
}

// Queries are the query strings of the API calls, in order.
func (s *Server) Queries() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.queries)
}

func seal(key []byte, name string) string {
	if len(key) == 32 {
		k := make([]byte, 16)
		subtle.XORBytes(k, key[:16], key[16:])
		key = k
	}
	raw, _ := json.Marshal(map[string]string{"n": name})
	plain := append([]byte("MEGA"), raw...)
	plain = append(plain, make([]byte, (16-len(plain)%16)%16)...)
	b, _ := aes.NewCipher(key)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(b, make([]byte, 16)).CryptBlocks(out, plain)
	return base64.RawURLEncoding.EncodeToString(out)
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := r.URL.Query()
	q.Del("id")
	s.queries = append(s.queries, q.Encode())
	var cmds []map[string]any
	if err := json.NewDecoder(r.Body).Decode(&cmds); err != nil || len(cmds) != 1 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	cmd := cmds[0]
	answer := func(v any) { json.NewEncoder(w).Encode([]any{v}) }

	if cmd["a"] == "xi" {
		xh, _ := cmd["xh"].(string)
		t := s.transfers[xh]
		switch {
		case t == nil:
			answer(-9)
		case t.Expired:
			answer(-8)
		default:
			info := map[string]any{"t": base64.RawURLEncoding.EncodeToString([]byte(t.Title)), "size": []int{0, len(t.Nodes), 0, 0, 0}}
			if t.Token != "" {
				info["pw"] = 1
			}
			answer(info)
		}
		return
	}
	t := s.transfers[q.Get("x")]
	switch {
	case t == nil:
		answer(-9)
		return
	case t.Expired:
		answer(-8)
		return
	case t.Token != "" && q.Get("pw") != t.Token:
		answer(-14)
		return
	}
	switch cmd["a"] {
	case "f":
		var list []map[string]any
		for _, n := range t.Nodes {
			e := map[string]any{"h": n.Handle, "t": 0, "a": seal(n.key, n.Name), "k": base64.RawURLEncoding.EncodeToString(n.key)}
			if n.Parent != "" {
				e["p"] = n.Parent
			}
			if n.Folder {
				e["t"] = 1
			} else {
				e["s"] = len(n.Body)
			}
			list = append(list, e)
		}
		answer(map[string]any{"f": list})
	case "g":
		h, _ := cmd["n"].(string)
		i := slices.IndexFunc(t.Nodes, func(n Node) bool { return n.Handle == h && !n.Folder })
		switch {
		case i < 0:
			answer(-9)
		case s.quota > 0:
			answer(map[string]any{"e": -17, "tl": s.quota})
		case cmd["pt"] != 1.0 || cmd["g"] != 1.0:
			answer(-2)
		default:
			n := t.Nodes[i]
			answer(map[string]any{"s": len(n.Body), "at": seal(n.key, n.Name), "g": s.URL + "/dl/" + n.Handle})
		}
	default:
		answer(-2)
	}
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.transfers {
		for _, n := range t.Nodes {
			if n.Handle == r.PathValue("handle") && !n.Folder {
				w.Write(n.Body)
				return
			}
		}
	}
	http.NotFound(w, r)
}
