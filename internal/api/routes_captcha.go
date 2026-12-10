package api

// The prompt side of a captcha: listing what is pending and answering it.
// Skipping lives in routes_captcha_skip.go and the widget page in
// routes_captcha_widget.go. GET /api/captcha answers captcha.Challenge values
// as they are; the type holds only what a browser needs.

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/captcha"
)

// turnstileAppWindow is how lately a phone app that shows a Turnstile must
// have called for the captcha window to count on it. A phone in a pocket
// checks in only now and then.
const turnstileAppWindow = 15 * time.Minute

func registerCaptcha(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/captcha", "every captcha challenge currently pending on this instance; reading it counts as watching them for a few seconds, for the kinds listed in watch (image, click, widget, and turnstile from a reader that runs Cloudflare Turnstile as well) or for all of them, and not at all with watch=0; payload=0 leaves out each picture and widget, for a reader that only compares which captchas wait",
		func(w http.ResponseWriter, r *http.Request) {
			// An app that polls this list, over the relay as well, holds no
			// socket to report itself on, so its reads say it is watching,
			// for the kinds it can answer when it lists them. The web
			// interface reports over its socket and reads with watch=0.
			switch watch := r.URL.Query().Get("watch"); watch {
			case "0":
			case "":
				a.CaptchaSeen(nil)
			default:
				a.CaptchaSeen(strings.Split(watch, ","))
			}
			list := a.CaptchaChallenges()
			// A phone's background watch reads this list every few seconds,
			// often over mobile data, and needs no picture to tell that a
			// captcha is still waiting.
			if r.URL.Query().Get("payload") == "0" {
				for i := range list {
					list[i].Payload = nil
				}
			}
			writeJSON(w, list)
		})

	reg.Add(http.MethodGet, "/api/captcha/phone", "whether a phone app that shows a Cloudflare Turnstile called this instance within the last 15 minutes, which a Turnstile waits for",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, struct {
				Turnstile bool `json:"turnstile"`
			}{a.TurnstileAppSeen(turnstileAppWindow)})
		})

	// A POST because it makes a live call to the JD sidecar, like every other
	// "ask again now" route.
	reg.Add(http.MethodPost, "/api/captcha/refresh", "poll the captcha source right now instead of waiting for the next automatic check",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, a.RefreshCaptchas(r.Context()))
		})

	reg.Add(http.MethodPost, "/api/captcha/{id}/answer", "submit an answer to one captcha challenge",
		func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			if id == "" {
				http.Error(w, "which challenge is this an answer to?", http.StatusBadRequest)
				return
			}
			var body struct {
				Text string `json:"text"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			res, err := a.AnswerCaptcha(r.Context(), id, body.Text)
			if err != nil {
				if errors.Is(err, captcha.ErrJDNotConfigured) {
					writeRefusal(w, http.StatusServiceUnavailable, "noJD", err.Error(), nil)
					return
				}
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			// Answered directly as well as broadcast, so the submitting
			// browser learns at once whether the answer came too late, and
			// for a test captcha whether it was right.
			writeJSON(w, res)
		})

	reg.Add(http.MethodPost, "/api/captcha/test", "put up a test captcha of kind image (the default, a picture of five characters this instance drew), turnstile, hcaptcha or recaptcha (the vendor's widget on its always-passing test key), which arrives and is answered like a real one and says whether the answer was right; it goes to the paid captcha accounts only with solvers set, since they bill it",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Kind    string `json:"kind"`
				Solvers bool   `json:"solvers"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Kind == "" {
				body.Kind = captcha.TestImage
			}
			c, err := a.CreateTestCaptcha(body.Kind, body.Solvers)
			if errors.Is(err, captcha.ErrTestKind) {
				http.Error(w, err.Error()+": "+body.Kind, http.StatusBadRequest)
				return
			}
			if errors.Is(err, app.ErrNoCaptchaAccount) {
				writeRefusal(w, http.StatusConflict, "noCaptchaAccount", err.Error(), nil)
				return
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, c)
		})

	// The phone app reports on a path of its own, not with a parameter: an
	// older instance would ignore the parameter and count it as a window.
	report := func(by app.CaptchaViewer) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			a.ReportCaptchaUnanswerable(r.PathValue("id"), by)
			w.WriteHeader(http.StatusNoContent)
		}
	}
	withdraw := func(by app.CaptchaViewer) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			a.WithdrawCaptchaUnanswerable(r.PathValue("id"), by)
			w.WriteHeader(http.StatusNoContent)
		}
	}
	reg.Add(http.MethodPost, "/api/captcha/{id}/unanswerable", "say that a web window could not load this challenge, so the windows watching stop holding the paid solvers back for it",
		report(app.CaptchaWindow))
	reg.Add(http.MethodDelete, "/api/captcha/{id}/unanswerable", "withdraw a web window's report that it could not load this challenge, after a refresh has loaded it, so the windows hold the paid solvers back again; a solver already at work carries on",
		withdraw(app.CaptchaWindow))
	reg.Add(http.MethodPost, "/api/captcha/{id}/unanswerable/phone", "say that the phone app could not load this challenge, so its reads of the captcha list stop holding the paid solvers back for it",
		report(app.CaptchaPhone))
	reg.Add(http.MethodDelete, "/api/captcha/{id}/unanswerable/phone", "withdraw the phone app's report that it could not load this challenge, after a refresh has loaded it, so its reads hold the paid solvers back again; a solver already at work carries on",
		withdraw(app.CaptchaPhone))
}
