package hosterauth

import (
	"errors"
	"slices"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
)

// LoginStatus is the state one stored login is in. Queued and rejected stay
// apart because a queued login is about to start working on its own while a
// rejected one needs a different password.
type LoginStatus string

const (
	// StatusQueued is a login the hoster has not answered for yet.
	StatusQueued LoginStatus = "queued"
	// StatusActive is a login the hoster took.
	StatusActive LoginStatus = "active"
	// StatusRejected is a login the hoster turned down.
	StatusRejected LoginStatus = "rejected"
	// StatusOff is a login nothing signs in with: the user switched it off,
	// or KnightLoader has no client for its hoster.
	StatusOff LoginStatus = "off"
)

// The codes a LoginState's Detail comes with, which the accounts page words in
// the reader's language.
const (
	codeWaiting = "waiting"
	// codeNoClient is a login stored for a hoster KnightLoader has no client
	// of its own for, so nothing signs in with it.
	codeNoClient = "noClient"

	codeOwnChecking = "ownChecking"
	codeOwnInvalid  = "ownInvalid"
	codeOwnCaptcha  = "ownCaptcha"
	codeOwnOff      = "ownOff"
	codeSigningIn   = "signingIn"

	// The codes of a login waiting for the user to open a link the hoster
	// mailed, by OwnState.Activate and OwnState.NewAddress.
	codeOwnActivate   = "ownActivate"
	codeOwnNewAddress = "ownNewAddress"

	// The codes of a login waiting for the one-time code of a second factor,
	// by OwnState.Code.
	codeOwnCodeNeeded = "ownCodeNeeded"
	codeOwnCodeWrong  = "ownCodeWrong"
	codeOwnCodeEnded  = "ownCodeEnded"
	codeOwnSignInHere = "ownSignInHere"
)

var codeAsks = map[string]string{"needed": codeOwnCodeNeeded, "wrong": codeOwnCodeWrong, "ended": codeOwnCodeEnded}

// LoginState is one row the accounts page shows. It has no field that could
// carry a password, so a snapshot cannot leak one even where a redaction step
// is forgotten.
type LoginState struct {
	Host     string      `json:"host"`
	Label    string      `json:"label"`
	Username string      `json:"username"`
	Status   LoginStatus `json:"status"`
	Detail   string      `json:"detail,omitempty"`
	// Code names Detail, so the interface can translate it.
	Code string `json:"code,omitempty"`
	// Enabled is the user's own switch.
	Enabled bool `json:"enabled"`
	// AskCode is a login that signs in again only once the user enters the
	// one-time code of its second factor, and CodeMayHelp one refused for
	// another reason that a code may get past.
	AskCode     bool `json:"askCode,omitempty"`
	CodeMayHelp bool `json:"codeMayHelp,omitempty"`
	// SignInSite is the sign-in browser's id for the login's site, for a
	// login that can be signed in on the site's own page, and SignInHere is
	// one that waits for that.
	SignInSite string `json:"signInSite,omitempty"`
	SignInHere bool   `json:"signInHere,omitempty"`

	// What the hoster said about the account itself. Every field is optional.
	//
	// Tier is "premium" or "free", "" until the hoster has answered.
	Tier string `json:"tier,omitempty"`
	// Expiry is RFC3339, or "" for an account with nothing to expire.
	Expiry string `json:"expiry,omitempty"`
	// TrafficLeft and TrafficMax are bytes, 0 when the hoster states neither.
	TrafficLeft int64 `json:"trafficLeft,omitempty"`
	TrafficMax  int64 `json:"trafficMax,omitempty"`
	// TrafficKnown is a remainder the hoster stated, including zero. Without
	// it a missing trafficLeft is "nothing said", not "none left".
	TrafficKnown bool `json:"trafficKnown,omitempty"`
	// QuotaReset is RFC3339, when a daily allowance comes back.
	QuotaReset string `json:"quotaReset,omitempty"`
}

// Host is one entry the "add a login" picker offers.
type Host struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Key is a login that is an API key or token alone, stored as its password.
	Key bool `json:"key,omitempty"`
}

// Logins holds one App's hoster logins: what Store keeps, and through Own what
// the hoster's client said about each.
type Logins struct {
	store *Store
	// Enabled answers the user's own on/off switch for one host. nil means
	// every stored login is on.
	//
	// A function rather than a flag stored here: the switch lives in the app's
	// own account_meta.json beside every other account's Enabled (see
	// App.accountEnabled), and a copy here would be a second thing to keep in
	// step with it.
	Enabled func(host string) bool
	// Own answers for the hosts KnightLoader has a client for, with what the
	// hoster said about the login. A host it does not answer for has no
	// client, and its login is not used.
	Own func(host string) (OwnState, bool)
}

// NewLogins builds the logins over the app's shared credential store.
func NewLogins(store *Store) *Logins {
	return &Logins{store: store}
}

// own is Own with its nil case folded in.
func (r *Logins) own(host string) (OwnState, bool) {
	if r.Own == nil {
		return OwnState{}, false
	}
	return r.Own(host)
}

// enabled is Enabled with its nil case folded in.
func (r *Logins) enabled(host string) bool {
	if r.Enabled == nil {
		return true
	}
	return r.Enabled(host)
}

// States lists every stored login's current status.
func (r *Logins) States() []LoginState {
	hosts := r.store.Hosts()
	out := make([]LoginState, 0, len(hosts))
	for _, h := range hosts {
		cred, _ := r.store.Get(h)
		own, isOwn := r.own(h)
		switch {
		case !isOwn:
			out = append(out, LoginState{Host: h, Username: cred.Username, Status: StatusOff, Enabled: r.enabled(h),
				Detail: "KnightLoader has no client for this hoster, so it does not use this login", Code: codeNoClient})
		case !r.enabled(h):
			out = append(out, LoginState{Host: h, Username: cred.Username, Status: StatusOff,
				Detail: "switched off, so KnightLoader is not using this login", Code: codeOwnOff})
		default:
			out = append(out, own.row(h, cred.Username))
		}
	}
	return out
}

// OwnState is what a hoster KnightLoader signs in to itself said about a
// login.
type OwnState struct {
	// Checked is set once the hoster has answered.
	Checked bool
	// Waiting is an unchecked login no check is under way for, before the
	// first one or after one that could not reach the hoster.
	Waiting bool
	// SigningIn is a check that signs in, which can wait on a captcha the
	// prompts show.
	SigningIn bool
	// Key is a login whose password is an API key or token the client sends
	// along with its calls. Nothing checks it before a download.
	Key bool
	// Refused is the hoster turning the login down, and Detail says why.
	Refused bool
	Detail  string
	// Captcha is a refusal until the user solves a captcha at the hoster.
	Captcha bool
	// Activate is a refusal until the user activates the account through
	// the hoster's activation mail, and NewAddress one until the user confirms
	// the address the sign-in came from through the link the hoster mailed.
	Activate, NewAddress bool
	// CodeMayHelp is such a refusal that the hoster also gives a login with
	// a second factor that came without its code.
	CodeMayHelp bool
	// Code is a refusal until the user enters the one-time code of a second
	// factor: "needed", "wrong" or "ended", as ownlogin.CodeAsk words it.
	Code string
	// SignInHere is a refusal until the user signs in on the site's own
	// page, and SignInSite the sign-in browser's id for that page.
	SignInHere bool
	SignInSite string
	Premium    bool
	// NoPlans is a site without paid plans, whose row names none.
	NoPlans bool
	Expiry  time.Time
	// TrafficLeft and TrafficMax are bytes, 0 when the plan has no quota.
	TrafficLeft, TrafficMax int64
	TrafficKnown            bool
	// QuotaReset is when a daily allowance comes back.
	QuotaReset time.Time
}

// row is the accounts page's row for an enabled login in state o.
func (o OwnState) row(host, username string) LoginState {
	st := LoginState{Host: host, Username: username, Enabled: true, SignInSite: o.SignInSite}
	switch {
	case o.Key:
		st.Status = StatusActive
	case o.SigningIn:
		st.Status, st.Code, st.Detail = StatusQueued, codeSigningIn, "signing in with this login"
	case o.Waiting && !o.Checked:
		st.Status, st.Code, st.Detail = StatusQueued, codeWaiting, "waiting for the next check"
	case !o.Checked:
		st.Status, st.Code, st.Detail = StatusQueued, codeOwnChecking, "KnightLoader is checking this login"
	case o.Refused && o.SignInHere:
		st.Status, st.Code, st.Detail, st.SignInHere = StatusRejected, codeOwnSignInHere, o.Detail, true
	case o.Refused && codeAsks[o.Code] != "":
		st.Status, st.Code, st.Detail, st.AskCode = StatusRejected, codeAsks[o.Code], o.Detail, true
	case o.Refused && o.Captcha:
		st.Status, st.Code, st.Detail = StatusRejected, codeOwnCaptcha, o.Detail
	case o.Refused && o.Activate:
		st.Status, st.Code, st.Detail, st.CodeMayHelp = StatusRejected, codeOwnActivate, o.Detail, o.CodeMayHelp
	case o.Refused && o.NewAddress:
		st.Status, st.Code, st.Detail, st.CodeMayHelp = StatusRejected, codeOwnNewAddress, o.Detail, o.CodeMayHelp
	case o.Refused:
		st.Status, st.Code, st.Detail = StatusRejected, codeOwnInvalid, o.Detail
	default:
		st.Status = StatusActive
		switch {
		case o.Premium:
			st.Tier = "premium"
		case !o.NoPlans:
			st.Tier = "free"
		}
		if !o.Expiry.IsZero() {
			st.Expiry = o.Expiry.UTC().Format(time.RFC3339)
		}
		st.TrafficLeft, st.TrafficMax = o.TrafficLeft, o.TrafficMax
		st.TrafficKnown = o.TrafficKnown
		if o.QuotaReset.After(time.Now()) {
			st.QuotaReset = o.QuotaReset.UTC().Format(time.RFC3339)
		}
	}
	return st
}

// TrafficSpent reports whether the login for host has none of its traffic
// left. Only a plan that states a quota counts, and a premium login whose page
// stated the remainder, since some pages name no total. It takes no lock, so
// the app may ask while holding its own as long as Own takes none of it.
func (r *Logins) TrafficSpent(host string) bool {
	key := accountKey(host)
	for _, h := range r.store.Hosts() {
		if accountKey(h) != key {
			continue
		}
		if o, ok := r.own(h); ok && o.Checked && !o.Refused && o.TrafficLeft <= 0 &&
			(o.TrafficMax > 0 || o.Premium && o.TrafficKnown) {
			return true
		}
	}
	return false
}

// SetLogin stores or updates one host's login. A password equal to
// accounts.Redacted means the caller did not retype it, so re-saving a row
// whose password field only ever showed asterisks keeps the stored secret.
func (r *Logins) SetLogin(host, username, password string) error {
	host = normalizeHost(host)
	if host == "" {
		return errors.New("hosterauth: host is required")
	}
	// A hoster has one login, so a login for another of its domains replaces
	// the stored one rather than taking turns with it.
	if hosts := r.store.Hosts(); !slices.Contains(hosts, host) {
		if i := slices.IndexFunc(hosts, func(h string) bool { return accountKey(h) == accountKey(host) }); i >= 0 {
			host = hosts[i]
		}
	}
	prev, err := r.store.Get(host)
	if err != nil {
		return err
	}
	cred := accounts.Credential{Username: username, Password: password}.WithSecretsFrom(prev)
	return r.store.Set(host, cred)
}

// RemoveLogin clears host's stored login.
func (r *Logins) RemoveLogin(host string) error {
	return r.store.Remove(normalizeHost(host))
}
