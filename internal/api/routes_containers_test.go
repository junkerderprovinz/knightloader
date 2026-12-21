package api

import (
	"bytes"
	"encoding/json"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

// An encrypted container KnightLoader cannot open is refused with a code, so
// the upload's toast can say why in the reader's language.
func TestAContainerThatWillNotOpenIsRefusedWithACode(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	reg := newRegistry()
	registerContainers(reg, a)
	h := http.NewServeMux()
	reg.attach(h, http.NotFoundHandler())

	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, err := mw.CreateFormFile("file", "links.ccf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("encrypted bytes")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/containers", &form)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var body struct{ Error, Code string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("answered %d with %q, want a JSON refusal: %v", rec.Code, rec.Body.String(), err)
	}
	if rec.Code != http.StatusUnprocessableEntity || body.Code != "containerUnreadable" || body.Error == "" {
		t.Errorf("answered %d %+v, want 422 with the code containerUnreadable and the English sentence", rec.Code, body)
	}
}

// sampleRSDF holds https://host.example/one.bin and two.bin, encrypted under
// the format's fixed key.
const sampleRSDF = "6F59654632575A57447757717573666A61427539393349506F77326A345143357762773348513D3D0D0A2B647A44787A30762F396E756B36666A583679312F3164314A6D616F717463587576796F67673D3D"

func TestAnRSDFIsOpenedHere(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	code, body := uploadContainer(t, srv.URL, "release.rsdf", []byte(sampleRSDF))
	if code != http.StatusOK {
		t.Fatalf("uploading an RSDF = %d, want it opened here: %s", code, body)
	}
	var got struct {
		Kind  string
		Links int
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.Kind != "rsdf" || got.Links != 2 || len(a.Tasks()) != 2 {
		t.Errorf("answered %+v with %d tasks, want both links of the rsdf staged", got, len(a.Tasks()))
	}
}

func TestAnUploadedFileNameCannotStartALogLineOfItsOwn(t *testing.T) {
	var logged bytes.Buffer
	// Put back the log ring's writer, or the log tests that run after this one
	// in a second round read an empty ring.
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })
	a := testApp(t)
	reg := newRegistry()
	registerContainers(reg, a)
	h := http.NewServeMux()
	reg.attach(h, http.NotFoundHandler())

	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	head := textproto.MIMEHeader{}
	head.Set("Content-Disposition", `form-data; name="file"; filename*=UTF-8''inj%0AFORGED%20LINE%0Ax.rsdf`)
	part, err := mw.CreatePart(head)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(sampleRSDF)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/containers", &form)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}

	for _, line := range strings.Split(strings.TrimSpace(logged.String()), "\n") {
		if strings.HasPrefix(line, "FORGED") || strings.HasPrefix(line, "x.rsdf") {
			t.Errorf("the file name began a log line of its own: %q", line)
		}
	}
}
