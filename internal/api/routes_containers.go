package api

// Link containers: the .txt/.dlc/.ccf/.rsdf files people are handed instead of
// links, and the .nzb, which goes to a Usenet-capable account.
//
// A plain list, an RSDF and a CCF are read here and staged like any paste,
// since the keys of both formats are public. A DLC is read here too when the
// build carries KnightLoader's own key for the DLC service (see
// internal/container). One that still will not open is refused with the
// reason.

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/container"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
)

func registerContainers(reg *Registry, a *app.App) {
	reg.Add(http.MethodPost, "/api/containers", "upload a link container: a text list, RSDF, CCF or DLC is staged, one that does not open here is refused with the reason, an .nzb goes to the own Usenet servers, TorBox, Premiumize.me or Deepbrid",
		func(w http.ResponseWriter, r *http.Request) {
			// The cap is on the request, not on the part: without it the multipart
			// reader will happily buffer whatever is sent before the size of the file
			// inside it is known. It is the larger of the two; the file's own cap
			// follows from its name.
			r.Body = http.MaxBytesReader(w, r.Body, usenet.MaxNZBBytes+1<<20)
			file, header, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "send the container as a multipart form field named \"file\"", http.StatusBadRequest)
				return
			}
			defer file.Close()
			name := path.Base(header.Filename)
			data, err := io.ReadAll(io.LimitReader(file, int64(containerLimit(name))+1))
			if err != nil {
				http.Error(w, "could not read the uploaded file", http.StatusBadRequest)
				return
			}
			takeContainer(w, r, a, name, data, r.FormValue("package"))
		})

	reg.Add(http.MethodPost, "/api/containers/phone",
		"upload a link container as the phone app sends one, JSON with the file's name and its bytes in base64; handled as POST /api/containers handles the multipart upload",
		func(w http.ResponseWriter, r *http.Request) {
			var f phoneFile
			if !decodePhoneFile(w, r, &f) {
				return
			}
			takeContainer(w, r, a, path.Base(f.Name), f.Data, f.Package)
		})
}

// phoneFile is a file as the phone app sends it. The group carries a call's
// body as JSON, so the file comes as base64 rather than as a multipart part.
type phoneFile struct {
	Name    string `json:"name"`
	Data    []byte `json:"data"`
	Package string `json:"package"`
}

// decodePhoneFile reads a phoneFile and answers 400 itself when the body holds
// none.
func decodePhoneFile(w http.ResponseWriter, r *http.Request, f *phoneFile) bool {
	if !decodeJSON(w, r, f) {
		return false
	}
	if len(f.Data) == 0 {
		http.Error(w, "send the file as JSON with its name and its bytes in base64 under \"data\"", http.StatusBadRequest)
		return false
	}
	return true
}

// containerLimit is the most an uploaded file named name may hold: an .nzb
// lists a whole release, a container only links.
func containerLimit(name string) int {
	if strings.EqualFold(path.Ext(name), ".nzb") {
		return usenet.MaxNZBBytes
	}
	return container.MaxBytes
}

// takeContainer stages, hands on or refuses an uploaded container, however it
// arrived.
func takeContainer(w http.ResponseWriter, r *http.Request, a *app.App, name string, data []byte, pkg string) {
	if limit := containerLimit(name); len(data) > limit {
		tooBig := "a container over %d bytes is not one"
		if limit == usenet.MaxNZBBytes {
			tooBig = "an .nzb over %d bytes is refused"
		}
		http.Error(w, fmt.Sprintf(tooBig, limit), http.StatusRequestEntityTooLarge)
		return
	}
	if usenet.IsNZB(data) {
		sendNZB(w, a, name, data, pkg)
		return
	}
	kind := container.Detect(name, data)
	c, err := container.Read(r.Context(), name, data)
	switch {
	case err == nil:
		if kind != container.KindText {
			log.Printf("container %q: opened here as %s, %d links", name, kind, len(c.Links))
		}
		var created []*core.Task
		if c.Files != nil {
			created = a.AddDLCLinks(c, pkg, app.OriginContainer)
		} else {
			created = a.AddLinksFrom(c.Links, pkg, app.OriginContainer)
		}
		// An empty result is [] for clients, never null.
		writeJSON(w, map[string]any{
			"kind":    kind,
			"links":   len(c.Links),
			"created": shownTasks(r, append([]*core.Task{}, created...)),
		})
	case errors.Is(err, container.ErrCannotOpen):
		// The code lets the upload's toast say it in the reader's language.
		log.Printf("container %q: %v", name, err)
		writeJSONStatus(w, http.StatusUnprocessableEntity,
			map[string]string{"error": err.Error(), "code": "containerUnreadable"})
	default:
		// Verbatim: the container package's errors say which check
		// failed, and a generic failure leaves somebody re-downloading
		// the same broken file.
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

// sendNZB queues an uploaded .nzb for a Usenet-capable account. Nothing is
// staged yet; the files arrive over the websocket once the service has them.
// The refusal carries a code, as an unreadable container's does, for the
// upload's toast.
func sendNZB(w http.ResponseWriter, a *app.App, name string, data []byte, pkg string) {
	service, ok := a.UsenetService()
	if !ok {
		writeJSONStatus(w, http.StatusServiceUnavailable,
			map[string]string{"error": app.ErrNZBNeedsUsenet.Error(), "code": "noUsenet"})
		return
	}
	if _, err := a.AddNZB(app.NZB{Name: releaseName(name), Data: data, Package: pkg, Origin: app.OriginContainer}); err != nil {
		http.Error(w, "the .nzb could not be queued: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]any{
		"kind":     "nzb",
		"handedTo": "usenet",
		"service":  service,
		// The own servers stage the files at once, so the upload says so.
		"own": service == a.OwnUsenetServers().Label(),
	})
}
