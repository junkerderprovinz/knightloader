package xfs

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Downloader is the byte-transfer backend the download link is handed to.
type Downloader interface {
	// Handover starts the transfer of url. relink reads the file's page again
	// for a fresh url, for what is left when this one stops working part way.
	Handover(taskID, url string, conns int, relink func(context.Context) (string, error))
	// HandoverOnce is Handover over one connection for a url that answers a
	// single request.
	HandoverOnce(taskID, url string, relink func(context.Context) (string, error))
	Pause(taskID string)
	Resume(taskID string)
	Remove(taskID string, deleteFiles bool)
}

// maxCaptchaTries is how often a free download asks for a captcha again after
// the site turned an answer down, before it fails.
const maxCaptchaTries = 3

// maxSteps is how many forms a download sends before it gives up on a site
// that keeps answering with another one.
const maxSteps = 4

// answerLife is how long a captcha's answer is sure to be taken. A countdown
// longer than that is sat out mostly before the captcha is asked, so the
// answer is still fresh when the form goes in.
const answerLife = 100 * time.Second

// LoginState is what the backend found out about the stored login.
type LoginState struct {
	// Checked is set once the account page was read.
	Checked bool
	// Refused is a login the site turned down.
	Refused bool
	// SignInHere is a login that waits for the user to sign in on the site's
	// own page, through the sign-in browser.
	SignInHere bool
	// Activate is a refusal until the user activates the account through
	// the site's welcome mail.
	Activate bool
	// Code is a refusal until the user enters the one-time code of a second
	// factor, "" for none.
	Code ownlogin.CodeAsk
	// Err is why the last look found nothing out, nil when it did. What an
	// earlier look found is kept beside it.
	Err error
	Account
}

// Kept is a signed-in session as LoadSession and SaveSession keep it.
type Kept struct {
	// Cookies are what Session.Cookies wrote, "" for none.
	Cookies string
	// OwnPage is a login the user signs in to on the site's own page. It
	// outlives the session's cookies, so after a restart the login asks for
	// that page again rather than sending the password.
	OwnPage bool
}

// Backend signs in with the user's login, reads a file's page, waits out
// whatever the site asks for, sends the download forms and hands the link to
// the engine. A wait keeps the task running with the time left in its note.
type Backend struct {
	*hoster.Runs

	client   *Client
	site     *Site
	eng      Downloader
	onUpdate func(taskID string, u core.Update)

	// Password returns the download password a task carries, "" for none.
	Password func(taskID string) string
	// Login returns the stored login, ok false for none or one that is
	// switched off.
	Login func() (user, password string, ok bool)
	// Solve answers a captcha. taskID is the download waiting on it, "" for a
	// sign-in no download waits on.
	Solve func(ctx context.Context, taskID string, c Captcha) (string, error)
	// LoadSession and SaveSession keep a signed-in session across restarts,
	// so a restart needs no sign-in and no captcha.
	LoadSession func() Kept
	SaveSession func(Kept)
	// OnLogin hears every change to what is known about the login.
	OnLogin func(LoginState)
	// Sleep sits out a wait. Tests shorten it.
	Sleep func(ctx context.Context, d time.Duration) error
	// Now is the clock. Tests move it along with their waits.
	Now func() time.Time

	pause *sitePause

	// signMu lets one sign-in run at a time, so downloads that start together
	// share its captcha.
	signMu  sync.Mutex
	session *Session
	resumed bool
	// ownPage is a session the user signed in to on the site's own page,
	// which once it ends wants that again rather than the password.
	ownPage bool
	// asked is the sign-in that waits for a second factor's code.
	asked *CodeError

	stateMu sync.Mutex
	state   LoginState
	known   bool
	signing bool
}

func NewBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{client: c, site: c.site, eng: eng, onUpdate: onUpdate, Sleep: hoster.Sleep, Now: time.Now, pause: newSitePause()}
	b.Runs = hoster.NewRuns(eng, onUpdate, b.run, func(ctx context.Context, d time.Duration) error { return b.Sleep(ctx, d) })
	return b
}

// Client is the page client the backend and its resolver share.
func (b *Backend) Client() *Client { return b.client }

// Premium reports whether the stored login was last found with premium and
// traffic left. It asks nothing, so the app may
// call it holding its lock.
func (b *Backend) Premium() bool {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	st := b.state
	return b.known && !st.Refused && st.Premium && (st.TrafficLeft > 0 || st.TrafficMax == 0 && !st.TrafficKnown)
}

// LoginStatus is what is known about the stored login, and whether a sign-in
// is under way. It asks nothing, so the app may call it holding its lock.
func (b *Backend) LoginStatus() (st LoginState, signingIn bool) {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	return b.state, b.signing
}

// Forget drops the session and what is known about the login, for a login
// that was changed, switched off or removed.
func (b *Backend) Forget() {
	b.signMu.Lock()
	b.session, b.resumed, b.ownPage, b.asked = nil, true, false, nil
	b.signMu.Unlock()
	b.save(Kept{})
	b.stateMu.Lock()
	b.state, b.known = LoginState{}, false
	b.stateMu.Unlock()
}

// UseSession takes up the session the user signed in to on the site's own
// page, cookies as the sign-in browser read them, and reads the account it
// belongs to.
func (b *Backend) UseSession(ctx context.Context, cookies string) {
	b.signMu.Lock()
	b.session, b.resumed, b.ownPage, b.asked = b.client.Resume(cookies), true, true, nil
	b.signMu.Unlock()
	b.save(Kept{Cookies: cookies, OwnPage: true})
	b.CheckLogin(ctx, false)
}

// CheckLogin reads the account page for the plan and the traffic left. It
// signs in for that only when signIn is set, since a sign-in can ask for a
// captcha.
func (b *Backend) CheckLogin(ctx context.Context, signIn bool) {
	if _, _, ok := b.credentials(); !ok {
		b.Forget()
		return
	}
	for range 2 {
		s, err := b.signedIn(ctx, "", signIn)
		if s == nil && err == nil {
			return
		}
		if err != nil {
			b.learn(err, nil)
			return
		}
		acct, err := b.client.Account(ctx, s)
		if errors.Is(err, errSignedOut) {
			b.dropSession(s)
			continue
		}
		b.learn(err, &acct)
		return
	}
}

// signedIn returns the session to download on: the one in use, the saved one,
// or a new sign-in when signIn is set. It is nil without an error when there
// is none and no sign-in was wanted.
func (b *Backend) signedIn(ctx context.Context, taskID string, signIn bool) (*Session, error) {
	b.signMu.Lock()
	defer b.signMu.Unlock()
	if b.session != nil {
		return b.session, nil
	}
	if !b.resumed {
		b.resumed = true
		kept := b.loadSession()
		b.ownPage = kept.OwnPage
		if kept.Cookies != "" {
			b.session = b.client.Resume(kept.Cookies)
			return b.session, nil
		}
	}
	// A password alone would get no further, and some sites mail a code for
	// every try.
	if b.ownPage || b.waitsForOwnPage() {
		return nil, ErrSignInHere
	}
	if b.asked != nil {
		return nil, b.asked
	}
	if !signIn {
		return nil, nil
	}
	user, password, ok := b.credentials()
	if !ok {
		return nil, ErrNoLogin
	}
	b.setSigning(true)
	s, err := b.client.SignIn(ctx, user, password, func(ctx context.Context, c Captcha) (string, error) {
		return b.solve(ctx, taskID, c)
	})
	b.setSigning(false)
	if err != nil {
		var asked *CodeError
		if errors.As(err, &asked) {
			b.asked = asked
		}
		return nil, err
	}
	b.signedInAs(s)
	return s, nil
}

// signedInAs takes up s, a session the password opened. The caller holds
// signMu.
func (b *Backend) signedInAs(s *Session) {
	b.session, b.resumed, b.ownPage, b.asked = s, true, false, nil
	b.save(Kept{Cookies: s.Cookies()})
}

// SignInCode signs the stored login in with the one-time code of its second
// factor: into the form the last sign-in brought up where there is one, and
// right after the password otherwise. The code is used once and kept nowhere.
func (b *Backend) SignInCode(ctx context.Context, code string) {
	if _, _, ok := b.credentials(); !ok {
		b.Forget()
		return
	}
	if err := b.sendCode(ctx, code); err != nil {
		b.learn(err, nil)
		return
	}
	b.CheckLogin(ctx, false)
}

func (b *Backend) sendCode(ctx context.Context, code string) error {
	b.signMu.Lock()
	defer b.signMu.Unlock()
	b.setSigning(true)
	defer b.setSigning(false)
	asked := b.asked
	if asked == nil {
		user, password, _ := b.credentials()
		s, err := b.client.SignIn(ctx, user, password, func(ctx context.Context, c Captcha) (string, error) {
			return b.solve(ctx, "", c)
		})
		if err == nil {
			b.signedInAs(s)
			return nil
		}
		if !errors.As(err, &asked) {
			return err
		}
	}
	s, err := b.client.SendCode(ctx, asked, code)
	if err != nil {
		// A code that did not reach the site can go into the same form again.
		var again *CodeError
		switch {
		case errors.As(err, &again):
			b.asked = again
		case errors.Is(err, ErrSignInHere):
			b.asked = nil
		}
		return err
	}
	b.signedInAs(s)
	return nil
}

func (b *Backend) waitsForOwnPage() bool {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	return b.state.SignInHere
}

func (b *Backend) setSigning(on bool) {
	b.stateMu.Lock()
	b.signing = on
	b.stateMu.Unlock()
}

// dropSession forgets s once the site has ended it.
func (b *Backend) dropSession(s *Session) {
	b.signMu.Lock()
	defer b.signMu.Unlock()
	if b.session == s {
		b.session = nil
		b.save(Kept{OwnPage: b.ownPage})
	}
}

// learn folds what a look at the login found into what is known: the account
// page read, or the error that kept it from being read.
func (b *Backend) learn(err error, acct *Account) {
	if errors.Is(err, context.Canceled) {
		return
	}
	b.stateMu.Lock()
	switch {
	case acct != nil && err == nil:
		b.state = LoginState{Checked: true, Account: *acct}
	case errors.Is(err, ErrLoginRefused):
		b.state = LoginState{Refused: true}
	case errors.Is(err, ErrSignInHere):
		b.state = LoginState{SignInHere: true}
	case errors.Is(err, ErrNotActivated):
		b.state = LoginState{Refused: true, Activate: true}
	case errors.Is(err, ownlogin.ErrWrongCode):
		b.state = LoginState{Refused: true, Code: ownlogin.CodeWrong}
	case errors.Is(err, ownlogin.ErrNeedsCode):
		b.state = LoginState{Refused: true, Code: ownlogin.CodeNeeded}
	default:
		b.state.Err = err
	}
	b.known = true
	st := b.state
	b.stateMu.Unlock()
	if b.OnLogin != nil {
		b.OnLogin(st)
	}
}

// learnAccount changes what is known about the plan after a download ran into
// its end.
func (b *Backend) learnAccount(change func(*Account)) {
	b.stateMu.Lock()
	change(&b.state.Account)
	acct := b.state.Account
	b.stateMu.Unlock()
	b.learn(nil, &acct)
}

// maxHeld is the longest wait a download sits out in its place. After a longer
// one the queue starts it again, and other downloads run meanwhile.
const maxHeld = 3 * time.Hour

// run is one go at a download, with the connections the site allows rather
// than those the task asks for.
func (b *Backend) run(ctx context.Context, taskID, link string, _ int) {
	premium := b.Premium()
	captchas := 1
	for {
		direct, terms, err := b.unlock(ctx, taskID, link, premium, func(d time.Duration) error { return b.wait(ctx, taskID, d) })
		var w *WaitError
		var limit *limitError
		switch {
		case ctx.Err() != nil:
			// Pause and Remove set the task's state themselves.
			return
		case err == nil:
			b.handOn(ctx, taskID, link, direct, terms)
			return
		case errors.As(err, &limit):
			b.onUpdate(taskID, core.Update{Status: core.StatusError, Err: b.site.Name + ": " + err.Error(), Reason: core.ReasonLimit,
				Retry: max(limit.wait, time.Second), KeepAddress: limit.known})
			return
		case errors.As(err, &w) && w.Wait > maxHeld:
			b.onUpdate(taskID, core.Update{Status: core.StatusError, Err: b.site.Name + ": " + err.Error(), Reason: core.ReasonLimit, Retry: w.Wait})
			return
		case errors.As(err, &w):
			if b.wait(ctx, taskID, w.Wait) != nil {
				return
			}
		case errors.Is(err, ErrCaptchaRefused) && captchas < maxCaptchaTries:
			captchas++
		case b.PassOnBrowserCheck(taskID, b.site.Name, err):
			return
		case errors.Is(err, ErrNoPlayer):
			b.passOn(taskID, err)
			return
		default:
			b.fail(taskID, link, err)
			return
		}
	}
}

// terms are what the site allows with a download link.
type terms struct {
	conns int
	// once is set for a link that answers a single request (see
	// Site.FreeOnce).
	once bool
	// stream is what a video site's player plays or an image host's page
	// shows, when the link is that.
	stream *Stream
	// premium is set for a link the login fetched.
	premium bool
}

// unlock fetches the download link and what it may be used for, on the
// login when premium is set and for free otherwise. countdown sits out the
// free page's countdown.
func (b *Backend) unlock(ctx context.Context, taskID, link string, premium bool, countdown func(time.Duration) error) (string, terms, error) {
	if premium {
		direct, err := b.unlockPremium(ctx, taskID, link)
		return direct, terms{conns: b.site.PremiumConns, premium: true}, err
	}
	p, err := b.unlockFree(ctx, taskID, link, countdown)
	t := terms{conns: b.site.FreeConns, once: b.site.FreeOnce}
	if err != nil {
		return "", t, err
	}
	t.stream = p.Stream
	return p.Direct, t, nil
}

func (b *Backend) unlockPremium(ctx context.Context, taskID, link string) (string, error) {
	for try := 0; ; try++ {
		s, err := b.signedIn(ctx, taskID, true)
		if err != nil {
			b.learn(err, nil)
			return "", err
		}
		p, err := b.open(ctx, taskID, s, link)
		direct := ""
		for step := 0; err == nil && direct == ""; step++ {
			switch {
			case p.Direct != "":
				direct = p.Direct
			case p.free() && !p.signedIn:
				// The free page of a session that ended.
				err = errSignedOut
			case p.free():
				// The free page while signed in: the account has no premium
				// any more.
				b.learnAccount(func(a *Account) { a.Premium = false })
				return "", ErrPremiumExpired
			case step == maxSteps:
				err = errTooManySteps
			default:
				var answer string
				if answer, err = b.pass(ctx, taskID, p, func(d time.Duration) error { return b.Sleep(ctx, d) }); err == nil {
					p, err = p.Send(ctx, Input{Password: b.password(taskID), Answer: answer})
				}
			}
		}
		switch {
		case errors.Is(err, errSignedOut) && try == 0:
			b.dropSession(s)
			continue
		case errors.Is(err, ErrTraffic):
			b.learnAccount(func(a *Account) {
				a.TrafficLeft, a.TrafficKnown = 0, true
				a.TrafficMax = max(a.TrafficMax, b.site.DailyTraffic)
			})
		case errors.Is(err, errSignedOut):
			err = ErrSignInFailed
		}
		return direct, err
	}
}

var errTooManySteps = errors.New("the site kept answering with another form and never with the download")

// unlockFree returns the page that hands out the download link.
func (b *Backend) unlockFree(ctx context.Context, taskID, link string, countdown func(time.Duration) error) (*Page, error) {
	p, err := b.openFree(ctx, taskID, link)
	for step := 0; err == nil; step++ {
		if p.Direct != "" {
			return p, nil
		}
		if step == maxSteps {
			return nil, errTooManySteps
		}
		var answer string
		if answer, err = b.passFree(ctx, taskID, p, countdown); err == nil {
			solved := p.Captcha != nil
			p, err = p.Send(ctx, Input{Password: b.password(taskID), Answer: answer})
			var w *WaitError
			if solved && errors.As(err, &w) {
				if w.Day {
					var limit *limitError
					if _, again := b.openFree(ctx, taskID, link); errors.As(again, &limit) {
						return nil, limit
					}
				}
				b.pause.start(b.Now().Add(w.Wait))
			}
		}
	}
	return nil, err
}

// pass answers the page's captcha and sits out its countdown. The time the
// captcha takes counts towards the countdown, as in a browser.
func (b *Backend) pass(ctx context.Context, taskID string, p *Page, countdown func(time.Duration) error) (string, error) {
	if p.Captcha == nil {
		return "", sitOut(p.Countdown, countdown)
	}
	if p.check != nil {
		b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Note: "Waiting for the captcha " + b.site.Name + " asks for"})
		answer, err := b.solve(ctx, taskID, *p.Captcha)
		if err == nil {
			err = p.confirm(ctx, answer)
		}
		if err != nil {
			return "", err
		}
		return answer, sitOut(p.Countdown, countdown)
	}
	if err := sitOut(p.Countdown-answerLife, countdown); err != nil {
		return "", err
	}
	start := time.Now()
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Note: "Waiting for the captcha " + b.site.Name + " asks for"})
	answer, err := b.solve(ctx, taskID, *p.Captcha)
	if err != nil {
		return "", err
	}
	return answer, sitOut(min(p.Countdown, answerLife)-time.Since(start), countdown)
}

// sitOut waits d, if there is anything to wait.
func sitOut(d time.Duration, countdown func(time.Duration) error) error {
	if d > 0 {
		return countdown(d)
	}
	return nil
}

// open reads the file's page and puts the name and size it gives on the task.
func (b *Backend) open(ctx context.Context, taskID string, s *Session, link string) (*Page, error) {
	p, err := b.client.Open(ctx, s, link)
	if p != nil && p.Name != "" {
		b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: p.Name, Size: p.Size})
	}
	return p, err
}

// solve asks Solve and turns its failures into ErrNoAnswer, other than a
// download that stopped meanwhile.
func (b *Backend) solve(ctx context.Context, taskID string, c Captcha) (string, error) {
	if b.Solve == nil {
		return "", ErrNoAnswer
	}
	token, err := b.Solve(ctx, taskID, c)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case err != nil:
		return "", fmt.Errorf("%w: %v", ErrNoAnswer, err)
	}
	return token, nil
}

// handOn gives the link to the engine.
func (b *Backend) handOn(ctx context.Context, taskID, link, direct string, t terms) {
	if !b.Handing(ctx, taskID) {
		return
	}
	if t.stream != nil {
		b.handStream(taskID, link, *t.stream, t.conns)
		return
	}
	relink := func(ctx context.Context) (string, error) {
		// A premium download whose traffic has run out fails with that, so
		// the app decides whether it may go on as a free one.
		direct, _, err := b.unlock(ctx, taskID, link, t.premium || b.Premium(), func(d time.Duration) error { return b.Sleep(ctx, d) })
		return direct, err
	}
	if t.once {
		b.eng.HandoverOnce(taskID, direct, relink)
		return
	}
	b.eng.Handover(taskID, direct, t.conns, relink)
}

// handStream gives what a video site's player plays or an image host's
// page shows to the engine, or to yt-dlp for a stream.
func (b *Backend) handStream(taskID, link string, s Stream, conns int) {
	md, ok := b.eng.(MediaDownloader)
	if !ok {
		b.passOn(taskID, ErrNoStreams)
		return
	}
	relink := func(ctx context.Context) (Stream, error) {
		_, t, err := b.unlock(ctx, taskID, link, false, func(d time.Duration) error { return b.Sleep(ctx, d) })
		switch {
		case err != nil:
			return Stream{}, err
		case t.stream == nil:
			return Stream{}, errors.New("the player no longer plays the video")
		}
		return *t.stream, nil
	}
	if err := md.HandoverStream(taskID, s, conns, relink); err != nil {
		b.passOn(taskID, err)
	}
}

// passOn hands the task to the next backend, for a video or picture the
// client cannot fetch while another backend may.
func (b *Backend) passOn(taskID string, err error) {
	b.onUpdate(taskID, core.Update{Status: core.StatusError, Err: b.site.Name + ": " + err.Error(), Unsupported: true})
}

// wait sits out d, keeping the time left in the task's note.
func (b *Backend) wait(ctx context.Context, taskID string, d time.Duration) error {
	return b.Wait(ctx, taskID, d, func(left time.Duration) string {
		return "Waiting for " + b.site.Name + ": " + hoster.Span(left) + " left"
	})
}

func (b *Backend) password(taskID string) string {
	if b.Password == nil {
		return ""
	}
	return b.Password(taskID)
}

func (b *Backend) credentials() (string, string, bool) {
	if b.Login == nil {
		return "", "", false
	}
	return b.Login()
}

func (b *Backend) loadSession() Kept {
	if b.LoadSession == nil {
		return Kept{}
	}
	return b.LoadSession()
}

func (b *Backend) save(k Kept) {
	if b.SaveSession != nil {
		b.SaveSession(k)
	}
}

// fail reports err, named after the site, with the cause the backend knows.
func (b *Backend) fail(taskID, link string, err error) {
	var none *noLinkError
	final := errors.As(err, &none) && none.captcha
	if final {
		norm, _ := b.site.Normalize(link)
		log.Printf("%s: no download link after the captcha for file %s: %s", b.site.ID, path.Base(norm), none.page)
	}
	b.onUpdate(taskID, core.Update{Status: core.StatusError, Err: b.site.Name + ": " + err.Error(), Reason: reasonOf(err), Final: final})
}

func reasonOf(err error) core.Reason {
	var w *WaitError
	switch {
	case errors.Is(err, ErrGone):
		return core.ReasonGone
	case errors.Is(err, ErrTraffic):
		return core.ReasonLimit
	case errors.Is(err, ErrNoAnswer), errors.Is(err, ErrCaptchaRefused):
		return core.ReasonCaptcha
	case errors.Is(err, ErrPremiumOnly), errors.Is(err, ErrPassword), errors.Is(err, ErrPasswordRefused),
		errors.Is(err, ErrPremiumExpired), errors.Is(err, ErrLoginRefused), errors.Is(err, ErrSignInBlocked),
		errors.Is(err, ErrSignInFailed), errors.Is(err, ErrNoLogin), errors.Is(err, ErrSignInHere), errors.Is(err, ErrNotActivated),
		errors.Is(err, ownlogin.ErrNeedsCode), errors.Is(err, ownlogin.ErrWrongCode):
		return core.ReasonAuth
	case errors.As(err, &w):
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}
