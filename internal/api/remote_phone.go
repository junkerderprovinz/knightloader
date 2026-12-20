package api

// A window a phone of the group opened on another instance. The phone shows
// the member's interface in a web view of its own and carries each of its
// requests here as a call of the group, which carries no headers and a body
// of text, so the request travels as JSON and the answer comes back as a
// frame of head and body. The window's key opens for the phone it was made
// for alone, and only while that phone keeps its place in the group.
//
// A phone holds the group's phrase and no right of the owner's, so the member
// serves its window as it serves any visitor: behind its own password where
// it has one, which the visitor gives in the window.

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// phoneSignIn are the doors of the sign-in a phone's window opens: signing in
// with the password and its second factor, and out. The rest stays closed as
// to every window, a passkey too, which is bound to this instance's own
// address.
var phoneSignIn = map[string]bool{
	"GET " + signin.APIPrefix + "options":     true,
	"POST " + signin.APIPrefix + "login":      true,
	"POST " + signin.APIPrefix + "login/totp": true,
	"POST " + signin.APIPrefix + "logout":     true,
	"GET " + signin.APIPrefix + "me":          true,
}

// maxPhoneSignIns is how many windows of phones keep a sign-in here at once.
const maxPhoneSignIns = 64

// phoneSignIns keep the cookies of a sign-in made in a phone's window and
// hand them to each request of that window. The page's sandboxed origin keeps
// no cookie, and this way the session never leaves this instance, neither
// for the opener nor for the phone.
type phoneSignIns struct {
	mu   sync.Mutex
	jars map[string]*phoneJar
}

type phoneJar struct {
	cookies    map[string]string
	made, used time.Time
}

func (j *phoneJar) stale(now time.Time) bool {
	return now.Sub(j.used) > phoneWindowIdle || now.Sub(j.made) > windowLife
}

// phoneJarKey names the phone's window that ask comes from, as opener opened it.
func phoneJarKey(opener string, ask remoteAsk) string {
	return opener + "\x00" + ask.Phone + "\x00" + ask.Prefix
}

// into puts the cookies the window key keeps on r.
func (s *phoneSignIns) into(key string, r *http.Request, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jars[key]
	if j == nil {
		return
	}
	if j.stale(now) {
		delete(s.jars, key)
		return
	}
	j.used = now
	for name, value := range j.cookies {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
}

// keep takes the cookies an answer in the window key set and drops those it
// cleared. Once as many windows keep a sign-in as may, the least used gives way.
func (s *phoneSignIns) keep(key string, set []string, now time.Time) {
	if len(set) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jars[key]
	if j == nil {
		if s.jars == nil {
			s.jars = map[string]*phoneJar{}
		}
		for len(s.jars) >= maxPhoneSignIns {
			least := ""
			for k, other := range s.jars {
				if least == "" || other.used.Before(s.jars[least].used) {
					least = k
				}
			}
			delete(s.jars, least)
		}
		j = &phoneJar{cookies: map[string]string{}, made: now}
		s.jars[key] = j
	}
	j.used = now
	for _, line := range set {
		c, err := http.ParseSetCookie(line)
		switch {
		case err != nil:
		case c.MaxAge < 0 || c.Value == "":
			delete(j.cookies, c.Name)
		default:
			j.cookies[c.Name] = c.Value
		}
	}
	if len(j.cookies) == 0 {
		delete(s.jars, key)
	}
}

// phoneHere reports whether id is a phone this instance approved in its group.
func (o *remoteWindows) phoneHere(id string) bool {
	for _, m := range o.a.Federation.GroupMembers() {
		if m.ID == id {
			return m.Kind == member.KindMobile && m.State == group.StateApproved
		}
	}
	return false
}

// phoneAsk is one request of a window's page as the phone carries it.
type phoneAsk struct {
	Method string      `json:"method"`
	Target string      `json:"target"`
	Header http.Header `json:"header,omitempty"`
	Body   []byte      `json:"body,omitempty"`
}

// phoneOf is the phone of the group r comes from. It answers the refusal
// itself.
func phoneOf(w http.ResponseWriter, r *http.Request) (string, bool) {
	c, ok := memberOf(r)
	if !ok || c.Kind != member.KindMobile {
		writeRefusal(w, http.StatusForbidden, "notFromPhone", "only the phone that opened this window reaches it this way", nil)
		return "", false
	}
	return c.ID, true
}

// fromPhone passes one request of a phone's window on to the member it
// shows, once its key opens a window on that member for that phone.
func (o *remoteWindows) fromPhone(w http.ResponseWriter, r *http.Request) {
	phone, ok := phoneOf(w, r)
	if !ok {
		return
	}
	id, key := r.PathValue("id"), r.PathValue("key")
	if !o.opens(key, id, phone, time.Now()) {
		writeRefusal(w, http.StatusGone, "windowClosed", "this window is closed, open the instance again", nil)
		return
	}
	var ask phoneAsk
	if err := json.NewDecoder(io.LimitReader(body(r), group.MaxCallBytes)).Decode(&ask); err != nil {
		badRemoteAsk(w)
		return
	}
	head := http.Header{}
	windowHeaders(head, ask.Header.Get("Origin"))
	if ask.Method == http.MethodOptions {
		preflightHeaders(head, ask.Header.Get("Access-Control-Request-Headers"))
		writePhoneAnswer(w, remoteAnswer{Status: http.StatusNoContent, Header: head}, nil)
		return
	}
	if ask.Header.Get("Upgrade") != "" {
		writeRefusal(w, http.StatusNotImplemented, "windowNoStream", "a window on another instance has no live stream", nil)
		return
	}
	if _, ok := remoteTarget(ask.Target); !ok || !remoteMethods[ask.Method] {
		badRemoteAsk(w)
		return
	}
	g, ok := o.member(w, id)
	if !ok {
		return
	}
	prefix := phoneBase(id, key)
	answer, content, ok := o.ask(r.Context(), w, g, id, remoteAsk{
		Method:  ask.Method,
		Target:  ask.Target,
		Header:  onlyHeaders(ask.Header, remoteHeadersIn),
		Prefix:  prefix,
		Guarded: guarded(o.a),
		Phone:   phone,
	}, ask.Body)
	if !ok {
		return
	}
	remoteHead(head, answer, prefix)
	if ask.Method == http.MethodHead {
		content = nil
	}
	writePhoneAnswer(w, remoteAnswer{Status: answer.Status, Header: head}, content)
}

func writePhoneAnswer(w http.ResponseWriter, a remoteAnswer, content []byte) {
	framed, err := remoteFrame(a, content)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(framed)
}

// closeForPhone closes a window the phone that asks opened, which it says
// once the window is put away.
func (o *remoteWindows) closeForPhone(w http.ResponseWriter, r *http.Request) {
	phone, ok := phoneOf(w, r)
	if !ok {
		return
	}
	o.closeFor(r.PathValue("key"), r.PathValue("id"), phone)
	w.WriteHeader(http.StatusNoContent)
}
