package hosterauth

// Desired state (what Store holds) against actual state (JD's own account
// list), reconciled by adding what JD is missing and removing what was deleted
// here. It runs as a loop because a recreated or updated JD sidecar comes back
// with an empty account list, and downloads then fall back to free-user speeds
// without an error anywhere.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	jdresolver "github.com/junkerderprovinz/knightloader/internal/resolver/jd"
)

// LoginStatus is the state one stored login is in against JD. Queued and
// rejected stay apart because a queued login is about to start working on its
// own while a rejected one needs a different password.
type LoginStatus string

const (
	// StatusQueued is desired here and either not yet present on JD, or present
	// but not yet validated by JD's own account checker.
	StatusQueued LoginStatus = "queued"
	// StatusActive is confirmed present and valid on JD.
	StatusActive LoginStatus = "active"
	// StatusRejected is present on JD and has stayed invalid past rejectGrace.
	StatusRejected LoginStatus = "rejected"
	// StatusOff is a login the user switched off. JD does not have it at all,
	// so it is none of the other three.
	StatusOff LoginStatus = "off"
)

// The codes a LoginState's Detail comes with, which the accounts page words in
// the reader's language.
const (
	codeAdding   = "adding"
	codeChecking = "checking"
	codeInvalid  = "invalid"
	codeOff      = "off"
	codeWaiting  = "waiting"

	// The codes of a login KnightLoader signs in with itself.
	codeOwnChecking = "ownChecking"
	codeOwnInvalid  = "ownInvalid"
	codeOwnCaptcha  = "ownCaptcha"
	codeOwnOff      = "ownOff"
	codeSigningIn   = "signingIn"

	// The codes of such a login waiting for the user to open a link the
	// hoster mailed, by OwnState.Activate and OwnState.NewAddress.
	codeOwnActivate   = "ownActivate"
	codeOwnNewAddress = "ownNewAddress"

	// The codes of such a login waiting for the one-time code of a second
	// factor, by OwnState.Code.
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
	Username string      `json:"username"`
	Status   LoginStatus `json:"status"`
	Detail   string      `json:"detail,omitempty"`
	// Code names Detail, so the interface can translate it.
	Code string `json:"code,omitempty"`
	// Enabled is the user's own switch: Status says what JD thinks, Enabled
	// says whether JD was ever asked. The row needs both.
	Enabled bool `json:"enabled"`
	// HandedOver is a login KnightLoader signs in with itself whose client
	// could not use it, so JD has it and the row says what JD thinks.
	HandedOver bool `json:"handedOver,omitempty"`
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

	// What JD knows about the account itself. Every field is optional: JD
	// answers -1 or 0 for an account it has nothing to say about, and that has
	// to reach the page as "nothing said" rather than as a zero.
	//
	// Tier is "premium" or "free", derived from validUntil and trafficMax,
	// the only two things JD reports about a plan. "" means JD has not
	// answered yet.
	Tier string `json:"tier,omitempty"`
	// Expiry is RFC3339, or "" for an account with nothing to expire.
	Expiry string `json:"expiry,omitempty"`
	// TrafficLeft and TrafficMax are bytes, 0 when JD states neither.
	TrafficLeft int64 `json:"trafficLeft,omitempty"`
	TrafficMax  int64 `json:"trafficMax,omitempty"`
	// TrafficKnown is a remainder the hoster stated, including zero. Without
	// it a missing trafficLeft is "nothing said", not "none left".
	TrafficKnown bool `json:"trafficKnown,omitempty"`
	// QuotaReset is RFC3339, when a daily allowance comes back.
	QuotaReset string `json:"quotaReset,omitempty"`
}

// DesiredLogin is one row Store wants JD to have. The password travels only as
// far as the one addAccount call it is used for.
type DesiredLogin struct {
	Host     string
	Username string
	Password string

	// sum fingerprints this credential and pushed the one last handed to JD
	// for the host, "" when this process has handed none.
	sum, pushed string
}

// printKey keys the fingerprints, so the ones held in memory cannot be tested
// against guessed passwords.
var printKey = func() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}()

func fingerprint(username, password string) string {
	m := hmac.New(sha256.New, printKey)
	m.Write([]byte(username))
	m.Write([]byte{0})
	m.Write([]byte(password))
	return string(m.Sum(nil))
}

// rejectGrace is how long a JD account may sit at valid=false before Reconcile
// reads that as a rejection rather than "still checking". JD validates a
// freshly added account asynchronously through its own account checker and
// reports it invalid in the meantime. Long enough that a hoster's checker
// queue does not read as a wrong password, short enough that a wrong password
// does not sit at "still checking".
const rejectGrace = 2 * time.Minute

// reconcileInterval is how often Run re-checks JD without being asked. Nothing
// here is told when JD comes back after being recreated or updated, so it
// keeps asking instead of trying to detect that moment.
const reconcileInterval = 30 * time.Second

var errJDNotConfigured = errors.New("hosterauth: no JDownloader backend is configured (KL_JD is unset)")

// curatedHosts keeps the "add a login" picker usable while JD is unreachable
// or none is configured yet. JD's own listPremiumHoster is the live list and
// wins whenever it answers.
var curatedHosts = []string{
	"rapidgator.net", "uploaded.net", "nitroflare.com", "turbobit.net",
	"keep2share.cc", "katfile.com", "ddownload.com", "1fichier.com",
	"mega.nz", "filefactory.com", "hitfile.net", "fikper.com",
	"fileboom.me", "tezfiles.com", "pixeldrain.com", "gofile.io", "mediafire.com", "filer.net",
}

// Curated reports whether host is one of curatedHosts or an alias domain of
// one, such as rg.to. Every one of them is a file hoster, which routing needs
// to know before JD has sent its own list.
func Curated(host string) bool {
	return slices.Contains(curatedHosts, hostalias.Canonical(host))
}

// Host is one entry the "add a login" picker offers.
type Host struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Reconciler owns one App's hoster-login state: the desired side (Store) and
// what JD said on the last reconcile pass.
type Reconciler struct {
	store  *Store
	jdBase func() string // read live, so a changed JD address is picked up without a restart
	// newJD builds the jdAccounts a reconcile pass talks to, as a field so a
	// test can inject a fake.
	newJD func(base string) jdAccounts
	// Enabled answers the user's own on/off switch for one host. nil means
	// every stored login is on.
	//
	// A function rather than a flag stored here: the switch lives in the app's
	// own account_meta.json beside every other account's Enabled (see
	// App.accountEnabled), and a copy here would be a second thing to keep in
	// step with it.
	Enabled func(host string) bool

	// Own answers for the hosts KnightLoader signs in to itself, with what
	// the hoster said about the login. Their logins are kept from JD, which
	// would otherwise sign in with the same account a second time and get it
	// blocked for sharing. Nil leaves every login to JD.
	Own func(host string) (OwnState, bool)

	// Reconciled is called after a pass that changed which hosts JD fetches on
	// a login and which in free mode: a login confirmed or lost, or JD's hoster
	// list read for the first time or changed. nil calls nothing.
	Reconciled func()

	mu        sync.Mutex
	states    map[string]LoginState
	firstFail map[string]time.Time // host -> when Reconcile first saw it present but invalid
	// pushed is the fingerprint of the login JD holds for each host, so a
	// changed password or username replaces the account JD already has.
	pushed map[string]string
	// active and hosters are what the last pass handed to routing, so a pass
	// that hands over the same again calls no Reconciled.
	active  map[string]bool
	hosters []string
	// listed is not under mu, since dispatch reads it while holding the app's
	// lock.
	listed atomic.Bool
}

// NewReconciler builds a Reconciler against the app's shared credential store
// and a live JD base URL. jdBase is called fresh on every reconcile pass.
func NewReconciler(store *Store, jdBase func() string) *Reconciler {
	return &Reconciler{
		store:     store,
		jdBase:    jdBase,
		newJD:     func(base string) jdAccounts { return newJDClient(base) },
		states:    map[string]LoginState{},
		firstFail: map[string]time.Time{},
	}
}

// Run reconciles once immediately, then on reconcileInterval until ctx is
// done. The first pass gives a fresh boot real state instead of an interval's
// worth of "queued"; the loop pushes every login back onto a JD container that
// came back with its account list wiped.
func (r *Reconciler) Run(ctx context.Context) {
	r.reconcileAndLog(ctx)
	t := time.NewTicker(reconcileInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.reconcileAndLog(ctx)
		}
	}
}

// Pass runs one pass at once, keeping a failure in the log as Run does.
func (r *Reconciler) Pass(ctx context.Context) { r.reconcileAndLog(ctx) }

func (r *Reconciler) reconcileAndLog(ctx context.Context) {
	if _, err := r.Reconcile(ctx); err != nil && !errors.Is(err, errJDNotConfigured) {
		log.Printf("hosterauth: reconcile against JD failed (will retry): %v", err)
	}
}

// Plan is what one reconcile pass decided.
type Plan struct {
	Add    []DesiredLogin
	Remove []int64
	States map[string]LoginState
}

// plan compares desired against actual and decides what to add, what to
// remove and each desired host's status. It reads no store, makes no HTTP call
// and mutates nothing, so the decision can be tested against fixed inputs.
//
// A desired host is matched to a JD account on hostname alone, case- and
// www.-insensitively and with alias domains folded (accountKey).
// addAccount's premiumHoster argument is resolved through JD's own
// PluginFinder.assignHost before being stored (see jdclient.go), so a login
// saved as rg.to comes back as rapidgator.net; compared as typed, it would
// look missing on every pass and be added again each time.
//
// A host JD has under a login other than the stored one is replaced: its
// account goes in Remove and the stored login in Add, so a corrected password
// reaches JD.
func plan(desired []DesiredLogin, actual []jdAccount, firstFail map[string]time.Time, now time.Time) Plan {
	byHost := map[string]jdAccount{}
	for _, a := range actual {
		byHost[accountKey(a.Hostname)] = a
	}
	wanted := map[string]bool{}
	p := Plan{States: map[string]LoginState{}}
	for _, d := range desired {
		h := accountKey(d.Host)
		wanted[h] = true
		acc, present := byHost[h]
		switch {
		case !present || replaced(d, acc):
			if present {
				p.Remove = append(p.Remove, acc.UUID)
			}
			p.Add = append(p.Add, d)
			p.States[d.Host] = LoginState{Host: d.Host, Username: d.Username, Status: StatusQueued,
				Detail: "waiting for JDownloader to accept this login", Code: codeAdding}
		case acc.InfoMap != nil && acc.InfoMap.Valid:
			st := LoginState{Host: d.Host, Username: d.Username, Status: StatusActive}
			describeAccount(&st, acc.InfoMap)
			p.States[d.Host] = st
		default:
			// JD reports a freshly added account as invalid until its own
			// account checker has had a turn, so only a rejection that held
			// for the full grace window is reported as one.
			if first, seen := firstFail[h]; seen && now.Sub(first) > rejectGrace {
				p.States[d.Host] = LoginState{Host: d.Host, Username: d.Username, Status: StatusRejected,
					Detail: "JDownloader could not validate this login", Code: codeInvalid}
			} else {
				p.States[d.Host] = LoginState{Host: d.Host, Username: d.Username, Status: StatusQueued,
					Detail: "JDownloader is still checking this login", Code: codeChecking}
			}
		}
	}
	for _, a := range actual {
		h := accountKey(a.Hostname)
		if !wanted[h] {
			p.Remove = append(p.Remove, a.UUID)
		}
	}
	return p
}

// replaced reports whether JD holds a login for d's host other than d. What
// this process pushed decides; after a restart only the username JD reports
// can tell, and a password changed meanwhile goes unnoticed until it is saved
// again.
func replaced(d DesiredLogin, acc jdAccount) bool {
	if d.pushed != "" {
		return d.pushed != d.sum
	}
	return acc.InfoMap != nil && acc.InfoMap.Username != "" &&
		!strings.EqualFold(strings.TrimSpace(acc.InfoMap.Username), strings.TrimSpace(d.Username))
}

// desired reads Store into the plain-credential rows plan needs, skipping
// anything that no longer carries a secret and anything the user switched off.
//
// Leaving a switched-off login out is the mechanism: plan then sees a JD
// account nobody wants and puts it in Remove, so JD stops using that hoster
// within one pass while the credential stays sealed in the store.
func (r *Reconciler) desired() []DesiredLogin {
	var out []DesiredLogin
	for _, h := range r.store.Hosts() {
		cred, err := r.store.Get(h)
		if err != nil || cred.IsZero() {
			continue
		}
		if o, own := r.own(h); own && !o.Handed || !r.enabled(h) {
			continue
		}
		out = append(out, DesiredLogin{Host: h, Username: cred.Username, Password: cred.Password,
			sum: fingerprint(cred.Username, cred.Password)})
	}
	return out
}

// own is Own with its nil case folded in.
func (r *Reconciler) own(host string) (OwnState, bool) {
	if r.Own == nil {
		return OwnState{}, false
	}
	return r.Own(host)
}

// enabled is Enabled with its nil case folded in.
func (r *Reconciler) enabled(host string) bool {
	if r.Enabled == nil {
		return true
	}
	return r.Enabled(host)
}

// Reconcile runs one pass: read Store, ask JD, add what is missing, remove
// what is no longer desired, and update each host's routing priority
// (internal/resolver/jd.SetHostActive) to match what JD just confirmed. It
// returns the plan it acted on, and errJDNotConfigured when no JD sidecar is
// set up, which Run keeps out of the log.
func (r *Reconciler) Reconcile(ctx context.Context) (Plan, error) {
	base := strings.TrimSpace(r.jdBase())
	if base == "" {
		return Plan{}, errJDNotConfigured
	}
	jd := r.newJD(base)
	desired := r.desired()
	actual, err := jd.queryAccounts(ctx)
	if err != nil {
		return Plan{}, fmt.Errorf("hosterauth: querying JD's accounts: %w", err)
	}

	now := time.Now()
	r.mu.Lock()
	for i := range desired {
		desired[i].pushed = r.pushed[accountKey(desired[i].Host)]
	}
	p := plan(desired, actual, r.firstFail, now)
	updateFirstFail(r.firstFail, p, now)
	r.states = p.States
	// Logins JD already holds keep their fingerprint; one being added gets
	// it once JD has accepted it.
	r.pushed = map[string]string{}
	for _, d := range desired {
		if !slices.ContainsFunc(p.Add, func(a DesiredLogin) bool { return a.Host == d.Host }) {
			r.pushed[accountKey(d.Host)] = d.sum
		}
	}
	r.mu.Unlock()

	// Removed first, so a replaced login is gone before its successor arrives.
	if len(p.Remove) > 0 {
		if err := jd.removeAccounts(ctx, p.Remove); err != nil {
			log.Printf("hosterauth: removing %d stale JD account(s) failed: %v", len(p.Remove), err)
		}
	}
	for _, d := range p.Add {
		ok, err := jd.addAccount(ctx, d.Host, d.Username, d.Password)
		if err != nil {
			log.Printf("hosterauth: adding %s to JD failed: %v", d.Host, err)
			continue
		}
		if ok {
			r.mu.Lock()
			r.pushed[accountKey(d.Host)] = d.sum
			r.mu.Unlock()
		}
	}
	changed := r.setActive(p.States)

	// The hosts JD has a plugin for, pushed on the same pass for a related
	// purpose: JD can fetch those in free mode (the wait, the countdown, the
	// captcha), so they beat an anonymous GET even when nobody has a login for
	// them. See jd.PriorityFor.
	//
	// A failure here is not fatal: the accounts half of the pass is already
	// applied, and keeping the last routing hints beats discarding them.
	if hosts, err := jd.listPremiumHosters(ctx); err != nil {
		log.Printf("hosterauth: could not read JD's hoster list (%v); keeping the last routing hints", err)
	} else if r.setHosters(hosts) {
		changed = true
	}
	if changed {
		r.reconciled()
	}
	return p, nil
}

// setActive hands the logins JD confirmed to routing (jd.SetHostActive) and
// reports whether they differ from the last pass's. A host the last pass made
// active and this one leaves out, such as a login KnightLoader's own client
// took back, leaves routing too.
func (r *Reconciler) setActive(states map[string]LoginState) bool {
	active := map[string]bool{}
	for host, st := range states {
		on := st.Status == StatusActive
		jdresolver.SetHostActive(host, on)
		if on {
			active[hostalias.Canonical(host)] = true
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for host := range r.active {
		if !active[host] {
			jdresolver.SetHostActive(host, false)
		}
	}
	changed := !maps.Equal(active, r.active)
	r.active = active
	return changed
}

// setHosters hands JD's hoster list to routing (jd.SetKnownHosts) and reports
// whether it differs from the last one. The first list is a change even when
// it is empty, since it is the first word JD has said.
func (r *Reconciler) setHosters(hosts []string) bool {
	jdresolver.SetKnownHosts(hosts)
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := !r.listed.Load() || !slices.Equal(hosts, r.hosters)
	r.hosters = hosts
	r.listed.Store(true)
	return changed
}

func (r *Reconciler) reconciled() {
	if r.Reconciled != nil {
		r.Reconciled()
	}
}

// Listed reports whether a pass has read JD's hoster list since start. Until
// one has, jd.HostKnown and jd.HostActive answer false for every host, which
// says nothing about what JD would do with it.
func (r *Reconciler) Listed() bool {
	return r.listed.Load()
}

// describeAccount folds what JD says about an account into the row: the plan,
// when it runs out, and how much traffic is left.
//
// The plan is derived, because JD reports no field called "premium". It does
// report validUntil, a real timestamp on a paid account and -1 on a free one,
// and trafficMax, a quota only a plan with one carries. Either means premium,
// neither means free.
//
// JD states every timestamp in milliseconds. Reading validUntil as seconds
// would put a 2027 expiry in 1970 and draw a working account as expired.
func describeAccount(st *LoginState, info *jdAccountInfo) {
	if info == nil {
		return
	}
	st.TrafficLeft, st.TrafficMax = info.TrafficLeft, info.TrafficMax
	if info.ValidUntil > 0 {
		st.Expiry = time.UnixMilli(info.ValidUntil).UTC().Format(time.RFC3339)
	}
	if info.ValidUntil > 0 || info.TrafficMax > 0 {
		st.Tier = "premium"
	} else {
		st.Tier = "free"
	}
}

// updateFirstFail keeps firstFail in step with what this pass saw. A host that
// JD reports invalid gets a first-seen timestamp; one that came back active or
// is no longer desired has its timestamp cleared, so a login does not inherit
// a stale grace-window clock from an earlier failure.
func updateFirstFail(firstFail map[string]time.Time, p Plan, now time.Time) {
	seen := map[string]bool{}
	for host, st := range p.States {
		h := accountKey(host)
		seen[h] = true
		if st.Status == StatusQueued && st.Code == codeChecking || st.Status == StatusRejected {
			if _, ok := firstFail[h]; !ok {
				firstFail[h] = now
			}
			continue
		}
		delete(firstFail, h)
	}
	for h := range firstFail {
		if !seen[h] {
			delete(firstFail, h)
		}
	}
}

// States lists every stored login's current status, reporting a login no pass
// has covered yet as queued. A switched-off login is answered from here alone:
// no pass writes a state for it, and its last state would still read "active"
// for a login JD has been told to drop.
func (r *Reconciler) States() []LoginState {
	r.mu.Lock()
	defer r.mu.Unlock()
	hosts := r.store.Hosts()
	out := make([]LoginState, 0, len(hosts))
	for _, h := range hosts {
		cred, _ := r.store.Get(h)
		own, isOwn := r.own(h)
		switch {
		case isOwn && !r.enabled(h):
			out = append(out, LoginState{Host: h, Username: cred.Username, Status: StatusOff,
				Detail: "switched off, so KnightLoader is not using this login", Code: codeOwnOff})
			continue
		case isOwn && !own.Handed:
			out = append(out, own.row(h, cred.Username))
			continue
		}
		if !r.enabled(h) {
			out = append(out, LoginState{Host: h, Username: cred.Username, Status: StatusOff,
				Detail: "switched off, so JDownloader is not using this login", Code: codeOff})
			continue
		}
		st, ok := r.states[h]
		if !ok {
			st = LoginState{Host: h, Username: cred.Username, Status: StatusQueued,
				Detail: "waiting for the next check", Code: codeWaiting}
		}
		st.Enabled, st.HandedOver = true, isOwn
		out = append(out, st)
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
	// Handed is a login the client could not use and gave to JD, which
	// then signs in with it and has the row.
	Handed  bool
	Premium bool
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
		st.Status, st.Tier = StatusActive, "free"
		if o.Premium {
			st.Tier = "premium"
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

// TrafficSpent reports whether the login for host, JD's as of the last pass
// or one KnightLoader signs in with itself, has none of its traffic left.
// Only a plan that states a quota counts: JD reports trafficLeft 0 for a free
// account and for one with nothing to meter as well. It calls Own outside
// r.mu, so the app may ask while holding its own lock as long as Own takes
// none of it.
func (r *Reconciler) TrafficSpent(host string) bool {
	key := accountKey(host)
	spent := func(left, total int64) bool { return total > 0 && left <= 0 }
	r.mu.Lock()
	for h, st := range r.states {
		if accountKey(h) == key && st.Status == StatusActive && spent(st.TrafficLeft, st.TrafficMax) {
			r.mu.Unlock()
			return true
		}
	}
	r.mu.Unlock()
	for _, h := range r.store.Hosts() {
		if accountKey(h) != key {
			continue
		}
		if o, ok := r.own(h); ok && o.Checked && !o.Refused && !o.Handed && spent(o.TrafficLeft, o.TrafficMax) {
			return true
		}
	}
	return false
}

// Hosts returns the "add a login" picker's list: JD's own premium-hoster list
// when JD is reachable, curatedHosts otherwise.
func (r *Reconciler) Hosts(ctx context.Context) []Host {
	if base := strings.TrimSpace(r.jdBase()); base != "" {
		if list, err := r.newJD(base).listPremiumHosters(ctx); err == nil && len(list) > 0 {
			out := make([]Host, len(list))
			for i, h := range list {
				out[i] = Host{ID: h, Label: h}
			}
			return out
		}
	}
	out := make([]Host, len(curatedHosts))
	for i, h := range curatedHosts {
		out[i] = Host{ID: h, Label: h}
	}
	return out
}

// SetLogin stores or updates one host's login. A password equal to
// accounts.Redacted means the caller did not retype it, so re-saving a row
// whose password field only ever showed asterisks keeps the stored secret.
func (r *Reconciler) SetLogin(host, username, password string) error {
	host = normalizeHost(host)
	if host == "" {
		return errors.New("hosterauth: host is required")
	}
	prev, err := r.store.Get(host)
	if err != nil {
		return err
	}
	cred := accounts.Credential{Username: username, Password: password}.WithSecretsFrom(prev)
	return r.store.Set(host, cred)
}

// RemoveLogin clears host's stored login, its cached status and its routing
// priority, so a deleted login stops outranking Direct at once instead of
// waiting for the next pass. JD's own account is dropped by that next pass,
// which keeps a Reconcile in flight from racing a removal against an add of
// the same host.
func (r *Reconciler) RemoveLogin(host string) error {
	host = normalizeHost(host)
	if err := r.store.Remove(host); err != nil {
		return err
	}
	r.mu.Lock()
	delete(r.states, host)
	delete(r.firstFail, accountKey(host))
	r.mu.Unlock()
	jdresolver.SetHostActive(host, false)
	return nil
}
