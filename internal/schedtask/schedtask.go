// Package schedtask lets the people signed in to Windows start one scheduled
// task that runs with more rights than they have, and starts and watches it.
package schedtask

import (
	"errors"
	"regexp"
	"strings"
)

var (
	ErrNoTask = errors.New("the scheduled task does not exist")
	ErrDenied = errors.New("this account may not start the scheduled task")
)

// signedIn lets everyone signed in to this computer, at it or over Remote
// Desktop, read the task and start it. Changing it stays with the
// administrators and the system.
const signedIn = "(A;;GRGX;;;IU)"

// aceFor matches an entry of a security descriptor for the signed-in users,
// by the SDDL alias or by the SID.
var aceFor = regexp.MustCompile(`\([^()]*;(IU|S-1-5-4)\)`)

// withSignedIn returns sddl with signedIn in its access list, and whether it
// had to be added. Any entry for the signed-in users already there stands, a
// deny one included. Without an access list everyone is let in already.
func withSignedIn(sddl string) (string, bool) {
	start := strings.Index(sddl, "D:")
	if start < 0 {
		return sddl, false
	}
	end := len(sddl)
	if i := strings.Index(sddl[start:], "S:"); i >= 0 {
		end = start + i
	}
	if aceFor.MatchString(sddl[start:end]) {
		return sddl, false
	}
	return sddl[:end] + signedIn + sddl[end:], true
}
