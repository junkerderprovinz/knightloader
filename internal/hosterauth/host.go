package hosterauth

import (
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
)

// normalizeHost lower-cases a domain and strips a leading "www.", so stored
// hosts and pasted URLs compare equal. It keeps an
// alias domain as typed, since a login is stored under the host it was entered
// for; routing folds aliases with internal/hostalias.
func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	return strings.TrimPrefix(h, "www.")
}

// accountKey is what logins of one hoster are matched on: the hoster's main
// domain, so a login saved as rg.to is the one for rapidgator.net.
func accountKey(h string) string {
	return hostalias.Canonical(h)
}
