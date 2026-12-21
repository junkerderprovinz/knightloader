package api

// Giving up on one captcha challenge: POST /api/captcha/{id}/skip. The client
// that waits on it is told the captcha was skipped. The body is not read, so
// an older app that still sends a scope keeps working.

import (
	"net/http"

	"github.com/junkerderprovinz/knightloader/internal/app"
)

func registerCaptchaSkip(reg *Registry, a *app.App) {
	reg.Add(http.MethodPost, "/api/captcha/{id}/skip", "give up on one captcha challenge",
		func(w http.ResponseWriter, r *http.Request) {
			a.AbortCaptcha(r.PathValue("id"))
			// Also covers a challenge that was already gone.
			w.WriteHeader(http.StatusNoContent)
		})
}
