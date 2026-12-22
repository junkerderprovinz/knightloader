package api

// The fortress: every app of a household under one phrase. A paired
// KnightLoader is in the fortress of its pairing's phrase from the start, and
// steps out and back in without the phrase. It joins the fortress of another
// phrase with the twelve words, and its own pairing moves along: the
// instances, phones and browsers it was paired with stay paired, now under
// the fortress phrase. The group on the old phrase stays open until every
// member of it followed or 30 days have passed, handing the fortress phrase
// to the instances in reach and the keys of the pairing to the phones and
// browsers that ask. Whoever had not followed by then is listed as left
// behind.

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/lan"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/phrase"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/fortress"
)

const appID = "knightloader"

// fortressLAN finds the members on this network as well as through the
// relay. The tests leave it off, so that none of them joins the multicast
// group.
var fortressLAN = true

// followEvery is how often the members still on the old phrase are offered
// the fortress, and the kit asked whether the old group closes.
var followEvery = time.Minute

// movedPath is where a phone or a browser on the old phrase asks for the
// keys of the pairing in the fortress. Newer ones ask kit/fortress's Moved,
// which the group on the old phrase serves beside it (openPhraseGroup).
const movedPath = "/api/group/peer/moved"

var (
	errInFortress = errors.New("KnightLoader is in a fortress already")
	errNoFortress = errors.New("KnightLoader is in no fortress")
	errShutOut    = errors.New("the fortress takes no new app until its phrase changes")
)

const (
	// joinWait bounds how long a join waits for the members to take this
	// instance or turn it away, as long as the kit's own command waits.
	joinWait = 5 * time.Second
	// relaySettle is how long the relay gets to list the members once this
	// instance is on it, before a join counts as the first in its fortress.
	relaySettle = 1500 * time.Millisecond
)

// fortressSecret is the secret of the fortress this instance is in, nil
// outside one.
func fortressSecret(a *app.App) []byte {
	return storedSecret(a.Accounts, federation.FortressAccount)
}

func storedSecret(acc *accounts.Store, account string) []byte {
	v, err := acc.Get(account)
	if err != nil || v == "" {
		return nil
	}
	secret, err := hex.DecodeString(v)
	if err != nil || len(secret) != phrase.SecretLen {
		return nil
	}
	return secret
}

// fortressGroup is the pairing a fortress opened, as the federation reaches
// the members in it. It closes the fortress, and the group on the old
// phrase while there is one, with it.
type fortressGroup struct {
	a      *app.App
	f      *kitfortress.Fortress
	lan    *lan.Service
	secret []byte
	// direct answers the direct calls of the fortress, the pairing and the
	// group on the old phrase, which all arrive at group.DirectPath.
	direct http.Handler

	// admitted closes once the members took this instance. Until then the
	// pairing stays where it is: nobody on the old phrase is offered the
	// fortress or handed its keys.
	admitted chan struct{}

	mu     sync.Mutex
	former *formerGroup
	stop   chan struct{}
	wg     sync.WaitGroup
}

// formerGroup is the group on the old phrase beside the fortress. It
// announces itself on a network service of its own, since closing a group
// takes back what it announced and the pairing announces on a.Discovery().
type formerGroup struct {
	*group.Group
	lan *lan.Service
}

func (f *formerGroup) Close() error {
	err := f.Group.Close()
	if f.lan != nil {
		err = errors.Join(err, f.lan.Close())
	}
	return err
}

func (g *fortressGroup) Pairing() *group.Group { return g.f.Pairing() }

func (g *fortressGroup) Members() []group.Member { return g.f.Pairing().Members() }

func (g *fortressGroup) Call(ctx context.Context, id, method, path string, body []byte) (int, []byte, error) {
	return g.f.Pairing().Call(ctx, id, method, path, body)
}

func (g *fortressGroup) RelayConnected() bool { return g.f.Pairing().RelayConnected() }

func (g *fortressGroup) Close() error {
	close(g.stop)
	g.wg.Wait()
	g.a.SetFortress(nil)
	var errs []error
	if f := g.formerGroup(); f != nil {
		errs = append(errs, f.Close())
	}
	errs = append(errs, g.f.Close())
	if g.lan != nil {
		errs = append(errs, g.lan.Close())
	}
	return errors.Join(errs...)
}

func (g *fortressGroup) taken() bool {
	select {
	case <-g.admitted:
		return true
	default:
		return false
	}
}

// admit lets the pairing move along once the members took this instance.
func (g *fortressGroup) admit() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.taken() {
		close(g.admitted)
	}
}

func (g *fortressGroup) formerGroup() *formerGroup {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.former
}

// left names the approved members of the group on the old phrase that have
// not followed it into the fortress yet.
func (g *fortressGroup) left() []string {
	former := g.formerGroup()
	if former == nil {
		return nil
	}
	var out []string
	for _, m := range g.f.Left(former.Group) {
		out = append(out, cmp.Or(m.Name, m.ID))
	}
	slices.Sort(out)
	return out
}

// moveOn hands the fortress phrase to the instances on the old phrase in
// reach, and ends the old group once the kit settles it: every member
// followed, or 30 days have passed. It reports whether there is nobody left
// to wait for.
func (g *fortressGroup) moveOn() bool {
	former := g.formerGroup()
	if former == nil {
		return true
	}
	if g.f.Settle(former.Group) {
		g.mu.Lock()
		g.former = nil
		g.mu.Unlock()
		if err := former.Close(); err != nil {
			log.Printf("fortress: close the group on the old phrase: %v", err)
		}
		endFormerGroup(g.a, len(g.f.Behind()))
		g.a.Hub.Broadcast("group", nil)
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	kitfortress.Move(ctx, former.Group, g.secret)
	return false
}

func (g *fortressGroup) follow() {
	defer g.wg.Done()
	select {
	case <-g.admitted:
	case <-g.stop:
		return
	}
	t := time.NewTicker(followEvery)
	defer t.Stop()
	for {
		if g.moveOn() {
			return
		}
		select {
		case <-g.stop:
			return
		case <-t.C:
		}
	}
}

// endFormerGroup forgets the old phrase and what its group kept, so nobody
// comes in with it any more. behind is how many members never followed.
func endFormerGroup(a *app.App, behind int) {
	for _, account := range []string{federation.SeedAccount, federation.GroupAccount} {
		if err := a.Accounts.Set(account, ""); err != nil {
			log.Printf("fortress: forget the old phrase: %v", err)
			return
		}
	}
	if behind > 0 {
		log.Printf("fortress: the old group closed with %d members that never followed, the old phrase is gone", behind)
		return
	}
	log.Printf("fortress: every member of the old group is in the fortress, the old phrase is gone")
}

// leaveFortressWhenTakenOut forgets the fortress once another member took
// this instance out of it, and keeps that it did. Close waits for it, since
// both write the accounts file.
func leaveFortressWhenTakenOut(a *app.App) func() {
	return func() {
		log.Printf("fortress: another member took this instance out of the fortress")
		a.Go(func() {
			if err := regroup(a, func() error { return quitFortress(a) }); err != nil {
				log.Printf("fortress: forget the fortress: %v", err)
			}
			if err := a.Accounts.Set(federation.FortressRemovedHereAccount, "1"); err != nil {
				log.Printf("fortress: keep that another member took this instance out: %v", err)
			}
		})
	}
}

// heldPhrase is the secret of the fortress this instance is in: the fortress
// phrase it joined, else its pairing's own phrase, since whoever holds a
// phrase is in the fortress of it. own says it is the pairing's.
func heldPhrase(a *app.App) (secret []byte, own bool) {
	if secret := fortressSecret(a); secret != nil {
		return secret, false
	}
	return groupSecret(a), true
}

// fortressStore keeps the fortress, and whether this instance stepped out of
// it.
func fortressStore(a *app.App) group.Store {
	return accountStore{a.Accounts, federation.FortressGroupAccount}
}

// steppedOut reports whether this instance stepped out of its fortress and
// has not rejoined.
func steppedOut(a *app.App) bool {
	out, err := kitfortress.SteppedOut(fortressStore(a))
	if err != nil {
		log.Printf("fortress: read whether this instance stepped out: %v", err)
	}
	return out
}

// fortressConfig is the fortress of secret with the pairing in it, false
// before there is a handler or a member key. On the pairing's own phrase the
// pairing keeps its store and keys as they are.
func fortressConfig(a *app.App, secret []byte, own bool) (kitfortress.Config, bool) {
	serve := a.SelfServeHandler()
	identity := memberKey(a)
	if serve == nil || identity == nil {
		return kitfortress.Config{}, false
	}
	mode, url := relayOf(a)
	handler := memberHandler(a, serve)
	var pairing group.Config
	var previous []byte
	if own {
		pairing = pairingConfig(a, serve, groupStore{a.Accounts})
		// A paired instance hands over the phrase of a fortress it joins, and
		// one on an older release the group's new phrase.
		pairing.OnNewPhrase = takeNewPhrase(a)
		handler = kitfortress.Moving(handler, moveKeeper{a})
	} else {
		pairing = pairingConfig(a, serve, pairingStore{a.Accounts})
		pairing.Previous = groupSecret(a)
		previous = fortressPrevious(a)
	}
	return kitfortress.Config{
		App:                 kitfortress.App{ID: appID, Name: "KnightLoader", Version: buildinfo.Version, Icon: app.Icon},
		Host:                unraidHost(),
		Secret:              secret,
		Previous:            previous,
		Identity:            *identity,
		Self:                fortressSelf(a),
		Relay:               mode,
		RelayURL:            url,
		Store:               fortressStore(a),
		Keeper:              fortressKeeper{a},
		Pairing:             &kitfortress.Pairing{Group: pairing, Serve: handler},
		Status:              fortress.Source{Events: a.FortressLog, Read: a.FortressSnapshot},
		Actions:             []kitfortress.Action{fortressToolsAction(a)},
		Uses:                fortressUses,
		UI:                  fortressUI(a, serve),
		Export:              a.FortressExport,
		Import:              a.FortressImport,
		MaxAnswerBytes:      maxAnswer,
		MaxRelayAnswerBytes: maxRelayAnswer,
		OnRemoved:           leaveFortressWhenTakenOut(a),
	}, true
}

// openFortress opens the fortress of secret with the pairing in it, and the
// group on the old phrase beside it while this instance still has one. own
// says secret is the pairing's own phrase.
func openFortress(a *app.App, secret []byte, own bool) (federation.GroupView, error) {
	cfg, ok := fortressConfig(a, secret, own)
	if !ok {
		return nil, nil
	}
	var kept []byte
	if own {
		var err error
		if kept, err = (groupStore{a.Accounts}).Load(); err != nil {
			return nil, err
		}
	}
	var l *lan.Service
	if fortressLAN {
		l = lan.New(lan.Config{Group: kitfortress.Multicast})
		l.Start()
		cfg.LAN = l
	}
	f, err := kitfortress.Open(cfg)
	if err != nil {
		if l != nil {
			_ = l.Close()
		}
		return nil, err
	}
	if own {
		takeOverOldGroup(a, f.Pairing(), kept)
	}
	g := &fortressGroup{a: a, f: f, lan: l, secret: bytes.Clone(secret), admitted: make(chan struct{}), stop: make(chan struct{})}
	if _, ok := joining.Load(a); !ok {
		close(g.admitted)
	}
	var former *group.Group
	if !own && groupSecret(a) != nil {
		g.former = openFormerGroup(a)
		if g.former != nil {
			former = g.former.Group
			g.wg.Add(1)
			go g.follow()
		}
	}
	g.direct = f.DirectHandler(former)
	a.SetFortress(f)
	return g, nil
}

// openPairingAlone opens the pairing of an instance that stepped out of the
// fortress of secret, so its instances, phones and browsers stay paired.
func openPairingAlone(a *app.App, secret []byte, own bool) (federation.GroupView, error) {
	cfg, ok := fortressConfig(a, secret, own)
	if !ok {
		return nil, nil
	}
	g, err := kitfortress.OpenPairing(cfg)
	if err != nil {
		return nil, err
	}
	return beside(a, g), nil
}

// openFormerGroup opens the group on the old phrase beside the fortress, nil
// where there is none or it does not open.
func openFormerGroup(a *app.App) *formerGroup {
	var l *lan.Service
	if fortressLAN && a.Discovery() != nil {
		l = lan.New(federation.LAN)
		l.Start()
	}
	g, err := openPhraseGroup(a, l)
	if g == nil {
		if err != nil {
			log.Printf("fortress: open the group on the old phrase: %v", err)
		}
		if l != nil {
			_ = l.Close()
		}
		return nil
	}
	return &formerGroup{Group: g, lan: l}
}

// fortressOf is the fortress this instance is in now, nil outside one.
func fortressOf(a *app.App) *fortressGroup {
	g, _ := a.Federation.View().(*fortressGroup)
	return g
}

// accountStore keeps what kit/group writes in one credential-store entry.
type accountStore struct {
	acc     *accounts.Store
	account string
}

func (s accountStore) Load() ([]byte, error) {
	v, err := s.acc.Get(s.account)
	return []byte(v), err
}

func (s accountStore) Save(b []byte) error { return s.acc.Set(s.account, string(b)) }

// pairingStore keeps the pairing in the fortress. Until it holds anything it
// reads the group's state on the old phrase, which the kit moves over.
type pairingStore struct{ acc *accounts.Store }

func (p pairingStore) Load() ([]byte, error) {
	if v, err := p.acc.Get(federation.FortressPairingAccount); err != nil || v != "" {
		return []byte(v), err
	}
	return accountStore{p.acc, federation.GroupAccount}.Load()
}

func (p pairingStore) Save(b []byte) error {
	return p.acc.Set(federation.FortressPairingAccount, string(b))
}

// changing marks the instances changing the phrase themselves, whose keeper
// then leaves opening the fortress again to the change.
var changing sync.Map

// joining marks the instances waiting to hear whether the fortress they
// joined takes them, whose fortress holds the pairing back until it does.
var joining sync.Map

// previousKept is how long the phrase before a change still opens the
// fortress, for the members that hold only its keys to follow the change.
const previousKept = 30 * 24 * time.Hour

// fortressPrevious is the secret before the last phrase change, nil once
// previousKept has passed, when it is forgotten.
func fortressPrevious(a *app.App) []byte {
	previous := storedSecret(a.Accounts, federation.FortressPreviousAccount)
	if previous == nil {
		return nil
	}
	raw, _ := a.Accounts.Get(federation.FortressPreviousSinceAccount)
	since, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		// Without a time the days start now, rather than the members that
		// hold only keys losing the way to the new phrase.
		if err := a.Accounts.Set(federation.FortressPreviousSinceAccount, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
			log.Printf("fortress: keep when the phrase changed: %v", err)
		}
		return previous
	}
	if time.Since(time.Unix(since, 0)) < previousKept {
		return previous
	}
	for _, account := range []string{federation.FortressPreviousAccount, federation.FortressPreviousSinceAccount} {
		if err := a.Accounts.Set(account, ""); err != nil {
			log.Printf("fortress: forget the phrase before the change: %v", err)
		}
	}
	log.Printf("fortress: the phrase before the change opens nothing any more")
	return nil
}

// fortressKeeper takes a fortress phrase: one a member of the old group hands
// over as the group moves into a fortress, or a new one when the phrase
// changes.
type fortressKeeper struct{ a *app.App }

func (k fortressKeeper) Keep(secret []byte) error {
	current, _ := heldPhrase(k.a)
	if bytes.Equal(current, secret) {
		return nil
	}
	if current != nil {
		if err := k.a.Accounts.Set(federation.FortressPreviousAccount, hex.EncodeToString(current)); err != nil {
			return err
		}
		if err := k.a.Accounts.Set(federation.FortressPreviousSinceAccount, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
			return err
		}
	}
	if err := k.a.Accounts.Set(federation.FortressAccount, hex.EncodeToString(secret)); err != nil {
		return err
	}
	// The new phrase locks out the members removed under the old one.
	if err := k.a.Accounts.Set(federation.FortressRemovedAccount, ""); err != nil {
		return err
	}
	if _, ok := changing.Load(k.a); !ok {
		// The member that hands it over waits for this answer.
		k.a.Go(func() { applyRelay(k.a) })
	}
	return nil
}

// moveKeeper takes the fortress phrase an instance of the group hands over as
// the group moves into a fortress, and follows it there. It turns away the
// phrase of another fortress than the one this instance is in. One that
// stepped out stays out there until it rejoins.
type moveKeeper struct{ a *app.App }

func (k moveKeeper) Keep(secret []byte) error {
	current := fortressSecret(k.a)
	if current != nil {
		if bytes.Equal(current, secret) {
			return nil
		}
		return errInFortress
	}
	out := steppedOut(k.a)
	if err := enterOtherFortress(k.a, secret); err != nil {
		return err
	}
	if out {
		if err := kitfortress.MarkOut(fortressStore(k.a)); err != nil {
			return err
		}
	}
	// The instance that hands it over waits for this answer.
	k.a.Go(func() { applyRelay(k.a) })
	return nil
}

// joinFortress joins the fortress of secret. The pairing moves along with
// the same member key, which the members already know, once they take this
// instance. A fortress that took a member out turns everybody new away until
// its phrase changes, and then nothing of the join stays.
func joinFortress(a *app.App, secret []byte) error {
	held, own := heldPhrase(a)
	if held != nil && bytes.Equal(held, secret) {
		if steppedOut(a) {
			return rejoinFortress(a)
		}
		return errInFortress
	}
	if _, busy := joining.LoadOrStore(a, true); busy {
		return errInFortress
	}
	defer joining.Delete(a)
	if !own {
		// The members took this instance before the phrase changed.
		err := followPhrase(a, secret)
		if g := fortressOf(a); err == nil && g != nil {
			g.admit()
		}
		return err
	}
	removedHere, err := a.Accounts.Get(federation.FortressRemovedHereAccount)
	if err != nil {
		return err
	}
	// The fortress on the pairing's phrase, which a join turned away goes
	// back to.
	before, err := a.Accounts.Get(federation.FortressGroupAccount)
	if err != nil {
		return err
	}
	err = regroup(a, func() error {
		if err := a.Accounts.Set(federation.FortressRemovedHereAccount, ""); err != nil {
			return err
		}
		return enterOtherFortress(a, secret)
	})
	if err != nil {
		return err
	}
	if !turnedAway(a) {
		if g := fortressOf(a); g != nil {
			g.admit()
		}
		return nil
	}
	log.Printf("fortress: the members take no new app until the phrase changes, so KnightLoader stays out")
	return errors.Join(errShutOut, regroup(a, func() error {
		if err := forgetFortress(a); err != nil {
			return err
		}
		if err := a.Accounts.Set(federation.FortressGroupAccount, before); err != nil {
			return err
		}
		return a.Accounts.Set(federation.FortressRemovedHereAccount, removedHere)
	}))
}

// enterOtherFortress keeps secret as the phrase of a fortress this instance
// moves into from the one on its pairing's phrase, whose members and
// permissions stay behind.
func enterOtherFortress(a *app.App, secret []byte) error {
	if err := a.Accounts.Set(federation.FortressGroupAccount, ""); err != nil {
		return err
	}
	return a.Accounts.Set(federation.FortressAccount, hex.EncodeToString(secret))
}

// followPhrase takes the new words of the fortress this instance is in, once
// a member said the phrase changed and nobody in reach hands it over. The
// members know the member key, so it comes back as the member it was.
func followPhrase(a *app.App, secret []byte) error {
	if g := fortressOf(a); g == nil || !g.f.PhraseChanged() {
		return errInFortress
	}
	changing.Store(a, true)
	defer changing.Delete(a)
	return regroup(a, func() error { return fortressKeeper{a}.Keep(secret) })
}

// turnedAway waits until the members of the fortress just joined turn this
// instance away, one of them takes it, the relay lists nobody, or joinWait has
// passed. Without the relay and the network there is nobody to wait for.
func turnedAway(a *app.App) bool {
	if mode, _ := relayOf(a); mode == group.RelayOff && !fortressLAN {
		return false
	}
	deadline := time.Now().Add(joinWait)
	var connected time.Time
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		g := fortressOf(a)
		if g == nil {
			return false
		}
		if g.f.ShutOut() {
			return true
		}
		members := g.f.Members()
		if slices.ContainsFunc(members, func(m kitfortress.Member) bool { return m.State == group.StateApproved && m.App.ID != "" }) {
			return false
		}
		if connected.IsZero() && g.f.RelayConnected() {
			connected = time.Now()
		}
		alone := !fortressLAN && len(members) == 0 && !connected.IsZero() && time.Since(connected) >= relaySettle
		if alone || time.Now().After(deadline) {
			return false
		}
		<-tick.C
	}
}

// forgetFortress drops what this instance keeps of its fortress. The pairing
// ends with it, since it lived under the fortress phrase.
func forgetFortress(a *app.App) error {
	for _, account := range []string{
		federation.FortressAccount, federation.FortressPreviousAccount, federation.FortressPreviousSinceAccount,
		federation.FortressGroupAccount, federation.FortressPairingAccount, federation.FortressRemovedAccount,
	} {
		if err := a.Accounts.Set(account, ""); err != nil {
			return err
		}
	}
	return nil
}

// endFortressPairing starts the pairing in the fortress over with nobody
// approved, and closes the group on the old phrase beside it, so every phone,
// browser and instance paired here is approved again before it acts. The
// fortress and this instance's place in it stay.
func endFortressPairing(a *app.App) error {
	return regroup(a, func() error {
		for _, account := range []string{federation.FortressPairingAccount, federation.GroupAccount, federation.SeedAccount} {
			if err := a.Accounts.Set(account, ""); err != nil {
				return err
			}
		}
		forgetPreviousPhrase(a)
		return nil
	})
}

// leaveFortress takes the instance out of its fortress for good. The members
// in reach drop it at once, the others when they hear it from them. Only an
// instance that is in can tell them, so one that stepped out rejoins first.
func leaveFortress(a *app.App) error {
	if held, _ := heldPhrase(a); held == nil {
		return errNoFortress
	}
	if steppedOut(a) {
		paired := pairedInstances(a.Federation.Group(), false)
		if err := rejoinFortress(a); err != nil {
			return err
		}
		awaitReach(a, paired)
	}
	if g := fortressOf(a); g != nil {
		g.f.Leave()
	}
	return regroup(a, func() error { return quitFortress(a) })
}

// pairedInstances are the instances p approved, only those it reaches now
// where online says so.
func pairedInstances(p *group.Group, online bool) []string {
	var out []string
	if p != nil {
		for _, m := range p.Members() {
			if m.Kind == member.KindInstance && m.State == group.StateApproved && (!online || m.Online()) {
				out = append(out, m.ID)
			}
		}
	}
	return out
}

// awaitReach waits until the fortress just opened reaches the instances ids,
// in the fortress and in the pairing, joinWait at most. A group that opens
// has met nobody yet, and only the members in reach hear a leave.
func awaitReach(a *app.App, ids []string) {
	deadline := time.Now().Add(joinWait)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for time.Now().Before(deadline) {
		g := fortressOf(a)
		if g == nil {
			return
		}
		paired := pairedInstances(g.f.Pairing(), true)
		in := map[string]bool{}
		for _, m := range g.f.Members() {
			in[m.ID] = m.Online()
		}
		if !slices.ContainsFunc(ids, func(id string) bool { return !in[id] || !slices.Contains(paired, id) }) {
			return
		}
		<-tick.C
	}
}

// quitFortress forgets the fortress this instance is in, and the pairing's
// phrase too where that is what put it there.
func quitFortress(a *app.App) error {
	held, own := heldPhrase(a)
	if err := forgetFortress(a); err != nil {
		return err
	}
	if own && held != nil {
		return keepGroup(a, nil)
	}
	return nil
}

// stepOutOfFortress takes this instance out of its fortress until it rejoins.
// The members keep its place, and the pairing goes on alone meanwhile.
func stepOutOfFortress(a *app.App) error {
	g := fortressOf(a)
	if g == nil {
		if held, _ := heldPhrase(a); held != nil && steppedOut(a) {
			return nil
		}
		return errNoFortress
	}
	if err := g.f.StepOut(); err != nil {
		return err
	}
	return regroup(a, nil)
}

// rejoinFortress brings an instance that stepped out back into its fortress
// on the phrase it holds.
func rejoinFortress(a *app.App) error {
	if held, _ := heldPhrase(a); held == nil {
		return errNoFortress
	}
	if !steppedOut(a) {
		return nil
	}
	return regroup(a, func() error { return kitfortress.Rejoin(fortressStore(a)) })
}

// changeFortressPhrase gives the fortress a new phrase and opens it on that.
// It returns the new words and the members out of reach, which keep the old
// ones.
func changeFortressPhrase(ctx context.Context, a *app.App) (string, []leftMember, error) {
	g := fortressOf(a)
	if g == nil {
		return "", nil, errNoFortress
	}
	changing.Store(a, true)
	took, err := g.f.ChangePhrase(ctx)
	changing.Delete(a)
	if err != nil {
		return "", nil, err
	}
	left := leftOnOldPhrase(took, g.f.Members(), g.f.Pairing().Members(), g.f.Behind())
	if err := regroup(a, nil); err != nil {
		return "", nil, err
	}
	words, err := phrase.Encode(fortressSecret(a))
	return words, left, err
}

// leftOnOldPhrase lists the instances of the fortress and the pairing that
// did not take the new phrase, but for those left behind, which are listed
// apart. The fortress may list a member before it learned its name and app,
// so what the pairing knows of it fills the gaps.
func leftOnOldPhrase(took []string, members []kitfortress.Member, paired, behind []group.Member) []leftMember {
	left := []leftMember{}
	at := map[string]int{}
	note := func(id, app, device string) {
		if slices.Contains(took, id) {
			return
		}
		if i, ok := at[id]; ok {
			left[i].App, left[i].Device = cmp.Or(left[i].App, app), cmp.Or(left[i].Device, device)
			return
		}
		at[id] = len(left)
		left = append(left, leftMember{App: app, Device: device})
	}
	for _, m := range members {
		if m.Kind == member.KindInstance {
			name := ""
			if m.App.ID != "" {
				name = appName(m.App)
			}
			note(m.ID, name, m.Device)
		}
	}
	// Every instance the pairing approved counts, whether or not it has met
	// the pairing in the fortress yet: one still moving in holds the phrase
	// from before.
	gone := map[string]bool{}
	for _, m := range behind {
		gone[m.ID] = true
	}
	for _, m := range paired {
		if m.Kind == member.KindInstance && m.State == group.StateApproved && !gone[m.ID] {
			note(m.ID, "KnightLoader", cmp.Or(m.Name, m.ID))
		}
	}
	slices.SortFunc(left, func(x, y leftMember) int {
		return cmp.Or(cmp.Compare(x.Device, y.Device), cmp.Compare(x.App, y.App))
	})
	return left
}

// leftMember is a member the phrase change did not reach. App is empty for
// one that never said which app it runs.
type leftMember struct {
	App    string `json:"app"`
	Device string `json:"device"`
}

// fortressMemberView is another instance of the fortress. App and Name are
// empty for one known by its device alone, which never said which app it
// runs.
type fortressMemberView struct {
	ID         string `json:"id"`
	App        string `json:"app"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	Device     string `json:"device"`
	Deployment string `json:"deployment"`
	Kind       string `json:"kind"`
	Online     bool   `json:"online"`
	// Relay means it is reached through the relay alone.
	Relay    bool  `json:"relay"`
	LastSeen int64 `json:"lastSeen,omitempty"`
	// Host is the server it says it runs on, which two members claiming the
	// same app should not share.
	Host string `json:"host,omitempty"`
	// Open means its pages open through the fortress.
	Open bool `json:"open"`
}

type fortressPermissionView struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Action string `json:"action"`
	On     bool   `json:"on"`
}

// fortressView is what GET /api/fortress answers. It never carries the
// phrase, which has its own route behind the password.
type fortressView struct {
	// Joined says the instance is in a fortress: one it joined with its
	// phrase, or the one its pairing's phrase puts it in.
	Joined bool `json:"joined"`
	// SteppedOut says it stepped out of the fortress its phrase puts it in,
	// and its pairing goes on alone until it rejoins.
	SteppedOut bool `json:"steppedOut"`
	// Phrase says whether the phrase can be shown and changed here.
	Phrase bool   `json:"phrase"`
	Device string `json:"device"`
	// DefaultDevice is the name Device falls back to when none is set.
	DefaultDevice string                   `json:"defaultDevice"`
	PasswordSet   bool                     `json:"passwordSet"`
	Members       []fortressMemberView     `json:"members"`
	Permissions   []fortressPermissionView `json:"permissions"`
	// PairedWith names the devices of this instance's pairing, which moves
	// into the fortress on joining and ends on leaving.
	PairedWith []string `json:"pairedWith"`
	// Left names the members of the pairing that have not followed it into
	// the fortress yet.
	Left []string `json:"left"`
	// Behind is every device of the pairing that had not followed it into the
	// fortress when the group on the old phrase closed.
	Behind []behindDevice `json:"behind"`
	// Removed are the members taken out here since the phrase last changed.
	// Until it changes, the fortress takes no new app.
	Removed []fortressRemoved `json:"removed"`
	// RemovedHere says another member took this instance out.
	RemovedHere bool `json:"removedHere"`
	// PhraseChanged says a member told this instance that the fortress has a
	// new phrase, which nobody in reach hands over, so the owner enters it.
	PhraseChanged bool `json:"phraseChanged"`
}

// behindDevice carries no address: the owner finds the device by its name.
type behindDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is "instance", "mobile" or "extension".
	Kind       string `json:"kind"`
	Deployment string `json:"deployment"`
}

// behindOf lists the devices left behind by the move into the fortress, empty
// outside one.
func behindOf(a *app.App) []behindDevice {
	out := []behindDevice{}
	if g := fortressOf(a); g != nil {
		for _, m := range g.f.Behind() {
			out = append(out, behindDevice{ID: m.ID, Name: m.Name, Kind: string(m.Kind), Deployment: m.Deployment})
		}
	}
	return out
}

func fortressViewOf(a *app.App) fortressView {
	held, _ := heldPhrase(a)
	out := held != nil && steppedOut(a)
	v := fortressView{
		Joined:        !out && (fortressSecret(a) != nil || fortressOf(a) != nil),
		SteppedOut:    out,
		Phrase:        fortressSecret(a) != nil,
		Device:        fortressDevice(a),
		DefaultDevice: defaultFortressDevice(a),
		PasswordSet:   closed(a),
		Members:       []fortressMemberView{},
		Permissions:   []fortressPermissionView{},
		PairedWith:    []string{},
		Left:          []string{},
		Behind:        behindOf(a),
		Removed:       removedOf(a),
		RemovedHere:   takenOut(a),
	}
	behind := map[string]bool{}
	for _, d := range v.Behind {
		behind[d.ID] = true
	}
	if p := a.Federation.Group(); p != nil {
		for _, m := range p.Members() {
			if m.State == group.StateApproved && !behind[m.ID] {
				v.PairedWith = append(v.PairedWith, cmp.Or(m.Name, m.ID))
			}
		}
		slices.Sort(v.PairedWith)
	}
	g := fortressOf(a)
	if g == nil {
		return v
	}
	if left := g.left(); left != nil {
		v.Left = left
	}
	v.PhraseChanged = g.f.PhraseChanged()
	v.Members = memberViews(g.f.Members())
	for _, p := range g.f.Permissions() {
		if p.From == appID || p.To == appID {
			v.Permissions = append(v.Permissions, fortressPermissionView{From: p.From, To: p.To, Action: p.Action, On: p.On})
		}
	}
	return v
}

func memberViews(members []kitfortress.Member) []fortressMemberView {
	out := []fortressMemberView{}
	for _, m := range members {
		if m.State != group.StateApproved {
			continue
		}
		mv := fortressMemberView{
			ID: m.ID, Device: m.Device, Deployment: m.Deployment, Kind: string(m.Kind),
			Online: m.Online(), Relay: m.Relay && !m.Direct, Host: m.Host,
		}
		if m.App.ID != "" {
			mv.App, mv.Name, mv.Version = m.App.ID, appName(m.App), m.App.Version
			mv.Open = m.Kind == member.KindInstance && slices.Contains(m.Actions, kitfortress.OpenAction)
		}
		if !m.LastSeen.IsZero() {
			mv.LastSeen = m.LastSeen.Unix()
		}
		out = append(out, mv)
	}
	return out
}

// unraidFlash is where the Unraid template mounts the flash, read-only and at
// the same place as in BombVault.
var unraidFlash = "/host/boot"

// maxDeviceName bounds the name in the fortress, as the kit bounds an app's.
const maxDeviceName = 64

// fortressDevice is the name the other members know this server by, the
// server's unless the owner gives another.
func fortressDevice(a *app.App) string {
	if name := a.Settings.Get().FortressDevice; name != "" {
		return name
	}
	return defaultFortressDevice(a)
}

// defaultFortressDevice is the name of the Unraid server, else the name this
// instance goes by in its group. ident.cfg is root's alone, so under the
// template's 99:100 the name comes from HOST_HOSTNAME, which Unraid sets on
// every container.
func defaultFortressDevice(a *app.App) string {
	return cmp.Or(unraidHost(), instanceDisplayName(a))
}

// unraidHost is the Unraid server's name, empty off Unraid. The apps of a
// fortress on one server find each other by it, whatever each calls itself.
func unraidHost() string {
	return cmp.Or(unraidServerName(unraidFlash), strings.TrimSpace(os.Getenv("HOST_HOSTNAME")))
}

// unraidServerName reads the server's name from config/ident.cfg on the
// flash, empty where there is none.
func unraidServerName(flash string) string {
	raw, err := os.ReadFile(filepath.Join(flash, "config", "ident.cfg"))
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "NAME="); ok {
			return strings.TrimSpace(strings.Trim(strings.TrimSpace(v), `"`))
		}
	}
	return ""
}

// fortressSelf is what the other members see of this instance, under the
// name of the server.
func fortressSelf(a *app.App) group.Self {
	s := groupSelf(a)
	s.Name = fortressDevice(a)
	return s
}

// changeFortress runs fn, a change that makes or ends a lasting way in, for
// a visitor who signed in moments ago, and reports whether it ran and worked.
func changeFortress(a *app.App, w http.ResponseWriter, r *http.Request, fn func() error) bool {
	ran, err := lasting(a, w, r, fn)
	return ran && !refuseFortress(w, err)
}

// refuseFortress answers a failed fortress change and reports whether err
// was one.
func refuseFortress(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, errInFortress):
		writeRefusal(w, http.StatusConflict, "fortress.inFortress", err.Error(), nil)
	case errors.Is(err, errNoFortress):
		writeRefusal(w, http.StatusNotFound, "fortress.noFortress", err.Error(), nil)
	case errors.Is(err, errNoMember):
		writeRefusal(w, http.StatusNotFound, "fortress.noMember", err.Error(), nil)
	case errors.Is(err, errShutOut):
		// GlimStone words the code itself.
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"ok": false, "code": group.ClosedUntilNewPhrase})
	case errors.Is(err, errStale):
		http.Error(w, err.Error(), http.StatusUnauthorized)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
	return true
}

func registerFortressMembership(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/fortress",
		"whether this instance is in a fortress, the other apps there, the permissions between them and KnightLoader, and the devices its pairing moves along; never the phrase",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodPost, "/api/fortress/join",
		"join the fortress of a phrase; the pairing of this instance moves along, its instances, phones and browsers stay paired",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Phrase string `json:"phrase"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			secret, err := phrase.Decode(body.Phrase)
			if err != nil {
				var de *phrase.DecodeError
				if errors.As(err, &de) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					writeJSON(w, map[string]any{
						"error": de.Error(), "code": "fortress.phrase", "reason": de.Reason,
						"word": de.Word, "position": de.Position, "count": de.Count,
					})
					return
				}
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if !changeFortress(a, w, r, func() error { return joinFortress(a, secret) }) {
				return
			}
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodPost, "/api/fortress/phrase/show",
		"show the fortress phrase again, with its QR code; with the password again or after a sign-in moments ago, where a password is set, because the phrase opens every app of the fortress",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Password string `json:"password"`
			}
			_ = decodeBody(r, &body)
			if !freshSignIn(a, w, r, body.Password) {
				return
			}
			secret := fortressSecret(a)
			if secret == nil {
				refuseFortress(w, errNoFortress)
				return
			}
			words, err := phrase.Encode(secret)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, map[string]any{"phrase": words, "qr": phraseQR(a, words)})
		})

	reg.Add(http.MethodPost, "/api/fortress/phrase",
		"give the fortress a new phrase, for every instance in reach; answers with it and the devices out of reach, which enter it once; with the password again or after a sign-in moments ago, where a password is set",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Password string `json:"password"`
			}
			_ = decodeBody(r, &body)
			if !freshSignIn(a, w, r, body.Password) {
				return
			}
			words, left, err := changeFortressPhrase(r.Context(), a)
			if refuseFortress(w, err) {
				return
			}
			writeJSON(w, map[string]any{"phrase": words, "qr": phraseQR(a, words), "left": left})
		})

	reg.Add(http.MethodPut, "/api/fortress/device",
		"name this server for the other apps of the fortress; an empty name takes the one KnightLoader finds",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Device string `json:"device"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			name := strings.TrimSpace(body.Device)
			if utf8.RuneCountInString(name) > maxDeviceName || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				writeRefusal(w, http.StatusBadRequest, "fortress.deviceName", "the name must be one line of at most 64 characters", nil)
				return
			}
			if a.Settings.Get().FortressDevice != name {
				raw, _ := json.Marshal(name)
				if _, err := a.Settings.SetPartial(map[string]json.RawMessage{"fortressDevice": raw}); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				// The fortress tells the others its name when it opens.
				if fortressSecret(a) != nil {
					applyRelay(a)
				}
			}
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodPut, "/api/fortress/permissions",
		"switch whether one app of the fortress may run an action at another, here and at every member in reach",
		func(w http.ResponseWriter, r *http.Request) {
			var body fortressPermissionView
			if !decodeJSON(w, r, &body) {
				return
			}
			g := fortressOf(a)
			if g == nil {
				refuseFortress(w, errNoFortress)
				return
			}
			if err := g.f.SetPermission(body.From, body.To, body.Action, body.On); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodDelete, "/api/fortress/members/{id}",
		"take another member out of the fortress, here and at every member in reach; until the phrase changes the fortress takes no new app, so the view names it; only the owner signed in here removes, never an API token",
		func(w http.ResponseWriter, r *http.Request) {
			if _, ok := tokenOf(r); ok {
				writeRefusal(w, http.StatusForbidden, "fortress.removeSignIn",
					"sign in at KnightLoader's web interface to remove a member of the fortress; an API token does not", nil)
				return
			}
			if refuseFortress(w, removeFortressMember(a, r.PathValue("id"))) {
				return
			}
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodDelete, "/api/fortress",
		"leave the fortress for good, also after stepping out; the pairing that lived under its phrase ends with it",
		func(w http.ResponseWriter, r *http.Request) {
			if !changeFortress(a, w, r, func() error { return leaveFortress(a) }) {
				return
			}
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodPost, "/api/fortress/step-out",
		"step out of the fortress the phrase puts this instance in; the members keep its place, so rejoin brings it back without the phrase, and the pairing goes on meanwhile",
		func(w http.ResponseWriter, r *http.Request) {
			if !changeFortress(a, w, r, func() error { return stepOutOfFortress(a) }) {
				return
			}
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodPost, "/api/fortress/rejoin",
		"come back into the fortress after stepping out, on the phrase this instance holds",
		func(w http.ResponseWriter, r *http.Request) {
			if !changeFortress(a, w, r, func() error { return rejoinFortress(a) }) {
				return
			}
			writeJSON(w, fortressViewOf(a))
		})

	reg.Add(http.MethodGet, movedPath,
		"the keys of the pairing in the fortress, for a phone or browser of the group on the old phrase to follow it there without pairing again",
		func(w http.ResponseWriter, r *http.Request) {
			c, ok := memberOf(r)
			if !ok || (c.Kind != member.KindMobile && c.Kind != member.KindExtension) {
				writeRefusal(w, http.StatusForbidden, "movedForDevices", "only a phone or browser of the group asks where it moved", nil)
				return
			}
			secret := fortressSecret(a)
			if g := fortressOf(a); secret == nil || g != nil && !g.taken() {
				writeRefusal(w, http.StatusNotFound, "notMoved", "the group has not moved into a fortress", nil)
				return
			}
			writeJSON(w, map[string]string{
				"groupKey":    federation.Domain.GroupKey(secret),
				"frameKey":    hex.EncodeToString(federation.Domain.FrameKey(secret)),
				"peerAuthKey": hex.EncodeToString(federation.Domain.PeerAuthKey(secret)),
			})
		})
}
