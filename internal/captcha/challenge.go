// Package captcha describes a hoster, or for an OAuth-style login gate an
// account, demanding something a human has to answer before a download can
// continue.
//
// It owns the vocabulary (Challenge, Kind), TestSource, which draws captchas
// of its own for trying the prompts and solvers out, and Desk, which answers
// the captchas KnightLoader's own hoster clients meet. It does not poll or
// read settings.
package captcha

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// Kind is how a Challenge has to be rendered.
type Kind string

const (
	// KindImage is a picture plus a typed answer. Payload is *ImagePayload.
	KindImage Kind = "image"
	// KindClick is a picture answered by clicking points rather than typing.
	// Payload is *ImagePayload as well; see ClickPayload.
	KindClick Kind = "click"
	// KindWidget is a hosted third-party JS challenge (reCAPTCHA, hCaptcha,
	// Cloudflare Turnstile) that has to be embedded and solved in a browser
	// context. Payload is *WidgetPayload.
	KindWidget Kind = "widget"
	// KindUnsupported is a real challenge that cannot be described as one of
	// the above. Payload is *UnsupportedPayload, which names the origin so the
	// interface can say more than "unsupported".
	KindUnsupported Kind = "unsupported"
	// KindPassword is the password of a folder behind a link protector,
	// asked of a person only. Payload is *PasswordPayload.
	KindPassword Kind = "password"
	// KindBrowser is a page behind a browser check that a person works
	// through in KnightLoader's own browser, which only the web interface
	// shows. Payload is *BrowserPayload.
	KindBrowser Kind = "browser"
)

// BrowserPayload is Challenge.Payload for KindBrowser.
type BrowserPayload struct {
	// Site is the sign-in browser site the page opens as.
	Site string `json:"site"`
	URL  string `json:"url"`
}

// PasswordPayload is Challenge.Payload for KindPassword.
type PasswordPayload struct {
	// Folder is the name the protector shows for the folder, empty when it
	// shows none.
	Folder string `json:"folder,omitempty"`
	// Wrong is set once a password for this folder was turned down.
	Wrong bool `json:"wrong,omitempty"`
}

// ImagePayload is Challenge.Payload for KindImage. DataURL is always a complete
// "data:image/...;base64,..." string, ready for an <img src> with no assembly
// left to the caller.
type ImagePayload struct {
	DataURL string `json:"dataUrl"`
}

// ClickPayload is Challenge.Payload for KindClick. It is an alias of
// ImagePayload because a click-to-answer challenge comes as the same image data
// with no click regions, so Kind alone tells a renderer to offer a click
// surface.
type ClickPayload = ImagePayload

// The vendors a KindWidget challenge can come from, as WidgetPayload.Vendor
// names them.
const (
	VendorRecaptcha = "recaptcha"
	VendorHCaptcha  = "hcaptcha"
	VendorTurnstile = "turnstile"
)

// WidgetPayload is Challenge.Payload for KindWidget: the sitekey data a hosted
// reCAPTCHA (v2, v3 or Enterprise), hCaptcha or Turnstile widget needs to
// render and solve itself in a browser.
type WidgetPayload struct {
	// Vendor is one of the Vendor constants. The vendors load different
	// scripts from different origins, and nothing else in the payload tells
	// them apart for certain.
	Vendor     string `json:"vendor"`
	SiteKey    string `json:"siteKey"`
	SiteURL    string `json:"siteUrl"`
	ContextURL string `json:"contextUrl"`
	// Type is the widget variant found on the hoster's page, "NORMAL" or
	// "INVISIBLE" for either vendor. It is passed on as it arrives.
	Type string `json:"type,omitempty"`
	// Enterprise and V3Action apply to reCAPTCHA; hCaptcha leaves them at the
	// zero value. Enterprise means the hoster loads reCAPTCHA Enterprise.
	// V3Action is set for a score-based key and is what the hoster hands to
	// execute, a bare name or a JSON object such as {"action":"login"}.
	Enterprise bool   `json:"enterprise,omitempty"`
	V3Action   string `json:"v3Action,omitempty"`
	// SecureToken is reCAPTCHA's "stoken", which a few older sites still set.
	SecureToken string `json:"secureToken,omitempty"`
}

// recaptchaActionName is what reCAPTCHA accepts as an action: letters, digits,
// slashes and underscores.
var recaptchaActionName = regexp.MustCompile(`^[A-Za-z0-9/_]{1,100}$`)

// RecaptchaAction reads the action out of a WidgetPayload's V3Action: the
// object {"action":"login"}, or a bare name. ok is false when there
// is no action reCAPTCHA accepts, and a token asked for without the hoster's
// action would be refused by the hoster.
func RecaptchaAction(raw string) (action string, ok bool) {
	action = raw
	if strings.HasPrefix(raw, "{") {
		var v struct {
			Action string `json:"action"`
		}
		if json.Unmarshal([]byte(raw), &v) != nil {
			return "", false
		}
		action = strings.TrimSpace(v.Action)
	}
	return action, recaptchaActionName.MatchString(action)
}

// UnsupportedPayload is Challenge.Payload for KindUnsupported.
type UnsupportedPayload struct {
	// Vendor is the challenge's real origin, so the interface can name it.
	Vendor string `json:"vendor"`
}

// Challenge is one captcha instance blocking a download or a login until a
// human answers it, dismisses it, or it expires on its own.
type Challenge struct {
	// ID identifies this challenge to the source that produced it. It is
	// opaque: callers hand it back to Answer and Abort unchanged.
	ID string `json:"id"`
	// Source names which source produced this challenge, SourceAsk or
	// SourceTest.
	Source string `json:"source"`
	// Host is the hoster the challenge is guarding, e.g. "rapidgator.net".
	Host string `json:"host"`
	// TaskID is the task this challenge blocks, empty for one no task waits
	// on.
	TaskID string `json:"taskId,omitempty"`
	// Kind is how this challenge has to be rendered.
	Kind Kind `json:"kind"`
	// Prompt is the instructions a human reads, in whatever language the hoster
	// wrote them. It can be empty.
	Prompt string `json:"prompt,omitempty"`
	// Payload is the kind-specific data a solver needs: *ImagePayload for
	// KindImage and KindClick, *WidgetPayload for KindWidget,
	// *UnsupportedPayload for KindUnsupported. A concrete type rather than raw
	// JSON, so a same-process consumer can switch on Kind without a second
	// decode; it marshals the same either way.
	Payload any `json:"payload,omitempty"`
	// ExpiresAt is when this challenge stops being answerable. Zero means the
	// source could not say.
	ExpiresAt time.Time `json:"expiresAt,omitempty"`
	// Solver is what the paid solvers have done with this challenge so far,
	// nil until one is set to work on it. Store keeps it across a Sync.
	Solver *SolverReport `json:"solver,omitempty"`
	// Test marks a captcha TestSource drew, which no download waits on, so a
	// prompt can say what it is for.
	Test bool `json:"test,omitempty"`
}

// The states a SolverReport can be in.
const (
	// SolverWaiting holds the solvers back while somebody is watching.
	SolverWaiting = "waiting"
	// SolverSolving means the solver named in the report is working on it.
	SolverSolving = "solving"
	// SolverStopped means no solver will try it any more, and Refusals says
	// why.
	SolverStopped = "stopped"
)

// SolverReport is what the paid solvers have done with one challenge, for the
// prompt to show beside it.
type SolverReport struct {
	// State is SolverWaiting, SolverSolving or SolverStopped.
	State string `json:"state"`
	// Solver names the service at work by its catalogue label, such as
	// "2Captcha", since the report is for a person to read.
	Solver string `json:"solver,omitempty"`
	// Until is when the solvers stop waiting, set while State is
	// SolverWaiting.
	Until time.Time `json:"until,omitzero"`
	// Refusals is every solver that did not deliver, in the order they were
	// tried.
	Refusals []SolverRefusal `json:"refusals,omitempty"`
}

// The codes a SolverRefusal carries for reasons that did not come from the
// provider itself. Anything else is the provider's own error code.
const (
	// RefusalUnsupported is a provider that does not take this kind of
	// captcha. Nothing was sent.
	RefusalUnsupported = "unsupported"
	// RefusalNoAnswer is a provider that may hold the task and sent no
	// answer: the wait ran out, the connection dropped, or the solution came
	// back empty. It may still charge for it.
	RefusalNoAnswer = "noAnswer"
	// RefusalFailed is a provider that could not be reached: the request
	// never left this machine. Detail says what went wrong.
	RefusalFailed = "failed"
)

// SolverRefusal is one solver that did not deliver an answer.
type SolverRefusal struct {
	// Solver is the service's catalogue label, as in SolverReport.
	Solver string `json:"solver"`
	// Code is one of the Refusal constants or the provider's own error code,
	// such as ERROR_ZERO_BALANCE.
	Code string `json:"code"`
	// Detail is the provider's description of Code, or the error for
	// RefusalFailed.
	Detail string `json:"detail,omitempty"`
	// Taken is set when the provider may hold the task and bill it, which is
	// why no other solver was asked after it.
	Taken bool `json:"taken,omitempty"`
}
