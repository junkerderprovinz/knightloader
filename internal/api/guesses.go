package api

import (
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// guessPause follows a wrong password and doubles with each further one,
	// up to maxGuessPause.
	guessPause    = time.Second
	maxGuessPause = 16 * time.Second
	// maxGuesses is how many checks may stand in line, each a request that is
	// held open.
	maxGuesses = 8
)

var errGuessesFull = errors.New("too many passwords are being tried, wait a moment")

// guesses slows down whoever tries the app's own password. One is checked at
// a time, so it holds for all callers together.
type guesses struct {
	// first replaces guessPause.
	first time.Duration

	line  atomic.Int32
	mu    sync.Mutex
	wrong int
}

// try runs check, which reports whether a password fits, and holds the next
// one back when it does not.
func (g *guesses) try(check func() (bool, error)) (bool, error) {
	defer g.line.Add(-1)
	if g.line.Add(1) > maxGuesses {
		return false, errGuessesFull
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	fits, err := check()
	switch {
	case fits:
		g.wrong = 0
	case err == nil:
		pause := guessPause
		if g.first > 0 {
			pause = g.first
		}
		time.Sleep(min(pause<<min(g.wrong, 8), maxGuessPause))
		g.wrong++
	}
	return fits, err
}

// refuseGuess answers an error of try, if it is one.
func refuseGuess(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, errGuessesFull) {
		return false
	}
	w.Header().Set("Retry-After", "5")
	writeRefusal(w, http.StatusTooManyRequests, "throttled", err.Error(), nil)
	return true
}
