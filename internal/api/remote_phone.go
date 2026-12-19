package api

// A window a phone of the group opened on another instance. The phone shows
// the member's interface in a web view of its own and carries each of its
// requests here as a call of the group, which carries no headers and a body
// of text, so the request travels as JSON and the answer comes back as a
// frame of head and body. The window's key opens for the phone it was made
// for alone, and only while that phone keeps its place in the group.

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
)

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
	// Only the phone reaches the window, and it signs every call with its
	// key, so the window is as guarded as a signed-in browser's.
	prefix := phoneBase(id, key)
	answer, content, ok := o.ask(r.Context(), w, g, id, remoteAsk{
		Method:  ask.Method,
		Target:  ask.Target,
		Header:  onlyHeaders(ask.Header, remoteHeadersIn),
		Prefix:  prefix,
		Guarded: true,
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
