package keep2share

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Downloader is the byte-transfer backend the download link is handed to.
type Downloader = ownlogin.Downloader

// Status is what the site made of the stored login the last time it was
// asked.
type Status = ownlogin.Status

const (
	// loginWait is how long a download waits when the site counted too many
	// sign-ins, as long as JDownloader's plugin waits.
	loginWait = 31 * time.Minute
)

// Backend downloads the files of one site on the stored premium login: it
// asks the API for the download link and hands it to the engine. The token
// is kept for as long as the site takes it, as JDownloader's plugin keeps it,
// since the sites ask for a captcha at sign-ins that come too often.
type Backend struct {
	*ownlogin.Login
	*ownlogin.Tasks

	// Solve answers a captcha a sign-in asks for. Nil answers none, which
	// turns such a login down.
	Solve hoster.Solve

	host     Host
	client   *Client
	onUpdate func(taskID string, u core.Update)
	// inspectPause spaces the questions of one Inspect, as JDownloader's
	// plugin spaces its calls to the API.
	inspectPause time.Duration

	// OnQuota is told when this login's daily allowance is spent, as the
	// time it comes back, and told again with the zero time once a reading
	// shows traffic. Nil in tests.
	OnQuota func(until time.Time)
	// quotaUntil is that time in Unix nanoseconds, 0 when downloads may run.
	quotaUntil atomic.Int64
	// forced is a getUrl that already refused for the daily limit. The
	// account can still list a remainder too small for the file, and that
	// reading must not start the downloads again before the reset.
	forced atomic.Bool
	// resumed is set once a reading with traffic has been reported, so later
	// downloads do not report it again.
	resumed atomic.Bool

	// OnAllowance is told what the readings taught about the daily
	// allowance whenever that changes, so it can outlive the process. Nil
	// in tests.
	OnAllowance func(Allowance)
	allowMu     sync.Mutex
	allowance   Allowance
}

// SetAllowance hands back what an earlier process learned about the daily
// allowance. Call it before the first account reading.
func (b *Backend) SetAllowance(al Allowance) {
	b.allowMu.Lock()
	b.allowance = al
	b.allowMu.Unlock()
}

// withAllowance learns from one reading and gives the account the learned
// daily total, so the accounts row can draw a bar without a fixed plan size.
func (b *Backend) withAllowance(acct Account) Account {
	b.allowMu.Lock()
	next := b.allowance.learn(acct, time.Now())
	changed := next != b.allowance
	b.allowance = next
	b.allowMu.Unlock()
	if changed && b.OnAllowance != nil {
		b.OnAllowance(next)
	}
	return next.withTotal(acct)
}

func NewBackend(h Host, c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	b := &Backend{host: h, client: c, onUpdate: onUpdate, inspectPause: 2 * time.Second}
	b.Login = ownlogin.NewLogin(ownlogin.Signer{
		// The API has no second factor to send a code with.
		Login: func(ctx context.Context, user, password, _ string) (string, Account, error) {
			token, acct, err := c.Login(ctx, user, password, b.ask(ctx))
			if err == nil {
				acct = b.withAllowance(acct)
				b.noteAccount(acct)
			}
			return token, acct, b.named(err)
		},
		Account: func(ctx context.Context, token string) (Account, error) {
			acct, err := c.Account(ctx, token)
			if err == nil {
				acct = b.withAllowance(acct)
				b.noteAccount(acct)
			}
			return acct, b.named(err)
		},
		Reason:  reason,
		Expired: func(err error) bool { return errors.Is(err, errSession) },
		None:    b.named(ErrNoLogin),
	})
	b.Tasks = ownlogin.NewTasks(b.Login, eng, onUpdate, ownlogin.Config{
		Name:   h.Name,
		Unlock: b.unlock,
		Busy:   ErrBusy, BusyWait: loginWait, MaxBusy: 1,
		BusyNote: h.Name + " counted too many sign-ins and asks for a pause, next try in %s",
	})
	return b
}

// named puts the site in front of err, so the three sites' errors tell which
// one answered. The sign-in names its own.
func (b *Backend) named(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", b.host.Name, err)
}

// ask answers the captchas of a sign-in through Solve, nil without one.
func (b *Backend) ask(ctx context.Context) func(hoster.Captcha) (string, error) {
	if b.Solve == nil {
		return nil
	}
	return func(c hoster.Captcha) (string, error) { return hoster.AskAlone(ctx, b.Solve, c) }
}

// QuotaHeld reports whether this login is waiting for its daily allowance.
func (b *Backend) QuotaHeld() bool {
	n := b.quotaUntil.Load()
	return n > time.Now().UnixNano()
}

// noteAccount holds every download of this host while the reading shows no
// traffic left, and lets them go again once the site shows traffic, unless
// a download was already refused for the limit and the reset is still ahead.
func (b *Backend) noteAccount(acct Account) {
	if b.forced.Load() && b.QuotaHeld() {
		if acct.QuotaReset.After(time.Unix(0, b.quotaUntil.Load())) {
			b.arm(acct.QuotaReset, true)
		}
		return
	}
	if acct.Premium && acct.TrafficKnown && acct.TrafficLeft <= 0 {
		b.arm(acct.QuotaReset, false)
		return
	}
	b.forced.Store(false)
	if b.quotaUntil.Load() != 0 {
		b.clearQuota()
		return
	}
	// Traffic is available and nothing is held. Reported once, so the app
	// can resume downloads that stopped for the quota before this process
	// started. Later readings stay quiet.
	if b.resumed.CompareAndSwap(false, true) {
		b.tellQuota(time.Time{})
	}
}

// quotaProbe is how long a spent allowance is waited when the site did not
// name when it comes back. A short probe is cheaper than assuming a boundary:
// midnight UTC is right only for some accounts, and a wrong guess means a day
// without downloads. A var so tests need not wait it out.
var quotaProbe = 15 * time.Minute

// arm holds downloads until reset. forced keeps a later reading that still
// lists a remainder from starting them again.
func (b *Backend) arm(reset time.Time, forced bool) {
	b.resumed.Store(false)
	probe := false
	if !reset.After(time.Now()) {
		// The site named no reset, or one already past. Ask again soon instead
		// of skipping to a boundary that may be hours off.
		reset = time.Now().Add(quotaProbe)
		probe = true
	}
	b.quotaUntil.Store(reset.UnixNano())
	if forced {
		b.forced.Store(true)
	}
	if b.Login != nil && !probe {
		b.Login.NoteReset(reset)
	}
	b.tellQuota(reset)
}

// clearQuota lets downloads of this host run again.
func (b *Backend) clearQuota() {
	b.quotaUntil.Store(0)
	b.forced.Store(false)
	b.tellQuota(time.Time{})
}

// tellQuota reports the hold away from the sign-in lock, so pausing a
// download cannot wait on the session that noticed the allowance.
func (b *Backend) tellQuota(until time.Time) {
	if b.OnQuota == nil {
		return
	}
	go b.OnQuota(until)
}

// unlock asks the API for the file's download link. The traffic left is not
// held against the file's size: the site counts a file once a day, so one
// that went out before goes out again on less, and getUrl knows.
func (b *Backend) unlock(ctx context.Context, taskID, link string, _ func(time.Duration) error) (string, int64, error) {
	if b.QuotaHeld() {
		return "", 0, b.named(ErrQuota)
	}
	norm, ok := b.host.Normalize(link)
	if !ok {
		return "", 0, fmt.Errorf("%s: %s is not a link to a file", b.host.Name, link)
	}
	id := b.host.fileIDOf(norm)
	files, err := b.client.Files(ctx, []string{id})
	if err != nil {
		return "", 0, b.named(err)
	}
	f, ok := files[id]
	if !ok || !f.Available || f.Folder {
		return "", 0, b.named(ErrGone)
	}
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: f.Name, Size: f.Size})
	for retried := false; ; retried = true {
		s, err := b.Session(ctx, retried)
		if err != nil {
			return "", 0, err
		}
		if !s.Account.Premium {
			return "", 0, b.named(ErrNotPremium)
		}
		direct, err := b.client.Link(ctx, s.Token, id)
		if errors.Is(err, errSession) && !retried {
			continue
		}
		if errors.Is(err, ErrTraffic) || errors.Is(err, ErrQuota) {
			// Refused for the limit while the account still lists traffic:
			// the file does not fit in what is left, which Keep2Share words
			// as either refusal. Only this file waits, and smaller ones go on
			// until the remainder is spent.
			if pause := b.fileTooBig(ctx, s.Token, f.Size, errors.Is(err, ErrTraffic)); pause != nil {
				return "", 0, pause
			}
			// Stay on this login until the allowance comes back. The free
			// client would ask for a captcha for the same file.
			b.arm(b.Status().QuotaReset, true)
		}
		return direct, f.Size, b.named(err)
	}
}

// fileTooBig reads the account after getUrl refused a file for the daily
// limit. When the account still lists traffic left, the refusal is the file's
// alone: it waits for the refill when it is larger than what is left. A file
// that fits waits for a short probe when the refusal was for traffic, since
// downloads already running may have taken the rest. Nil when the account
// shows nothing left or cannot be read, or when a file that fits met the
// download limit, which holds the whole host as before.
func (b *Backend) fileTooBig(ctx context.Context, token string, size int64, traffic bool) error {
	acct, err := b.client.Account(ctx, token)
	if err != nil || !acct.TrafficKnown || acct.TrafficLeft <= 0 {
		return nil
	}
	wait := quotaProbe
	switch {
	case size > acct.TrafficLeft:
		if until := time.Until(acct.QuotaReset); until > 0 {
			wait = until + time.Second
		}
	case !traffic:
		return nil
	}
	return &ownlogin.PauseError{Wait: wait, Msg: fmt.Sprintf("%s: the file (%s) does not fit in the %s of traffic left today, so it waits while smaller files go on",
		b.host.Name, ownlogin.SizeText(size), ownlogin.SizeText(acct.TrafficLeft))}
}

// reason is the cause a failed download is reported with.
func reason(err error) core.Reason {
	var refused *LoginError
	var api *APIError
	switch {
	case errors.Is(err, ErrGone), errors.Is(err, ErrBlocked):
		return core.ReasonGone
	case errors.As(err, &refused), errors.Is(err, ErrNotPremium), errors.Is(err, ErrNoLogin), errors.Is(err, ErrRestricted):
		return core.ReasonAuth
	case errors.Is(err, ErrTraffic), errors.Is(err, ErrQuota), errors.Is(err, ErrDenied):
		return core.ReasonLimit
	case errors.Is(err, hoster.ErrNoAnswer), errors.Is(err, errCaptchaRefused):
		return core.ReasonCaptcha
	case errors.Is(err, ErrBusy), errors.Is(err, errSession), errors.As(err, &api) && api.Status >= http.StatusInternalServerError:
		return core.ReasonUnavailable
	}
	return core.ReasonUnknown
}
