package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func appearanceCall(t *testing.T, method, url string, body []byte) map[string]any {
	t.Helper()
	req, err := http.NewRequest(method, url+"/api/appearance", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s /api/appearance answered %d", method, resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The extension follows the theme the web interface chose last.
func TestAppearanceCarriesTheTheme(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	if got := appearanceCall(t, http.MethodGet, srv.URL, nil)["theme"]; got != "" {
		t.Fatalf("a fresh install answers theme %v, want none", got)
	}
	if got := appearanceCall(t, http.MethodPost, srv.URL, []byte(`{"theme": "light"}`))["theme"]; got != "light" {
		t.Errorf("after choosing light the answer is %v", got)
	}
	if got := a.Settings.Get().Theme; got != "light" {
		t.Errorf("stored theme %q, want light", got)
	}
	if got := appearanceCall(t, http.MethodPost, srv.URL, []byte(`{"theme": "sepia"}`))["theme"]; got != "" {
		t.Errorf("a theme nobody offers answers %v, want none", got)
	}
}

// The app reads the list cards from here, since /api/settings is not on the
// relay's allowlist.
func TestAppearanceCarriesTheListCards(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	got := appearanceCall(t, http.MethodGet, srv.URL, nil)
	if got["torrentCard"] != true || got["finishedCard"] != true {
		t.Fatalf("a fresh install answers torrentCard %v, finishedCard %v, want both true", got["torrentCard"], got["finishedCard"])
	}

	got = appearanceCall(t, http.MethodPost, srv.URL, []byte(`{"finishedCard": false}`))
	if got["finishedCard"] != false || got["torrentCard"] != true {
		t.Errorf("after switching the finished card off the answer is %v", got)
	}
	if s := a.Settings.Get(); s.FinishedCard || !s.TorrentCard {
		t.Errorf("stored finishedCard %v, torrentCard %v", s.FinishedCard, s.TorrentCard)
	}
}

// Light, glyph style and layout follow the instance in every client, like
// the corner shape.
func TestAppearanceCarriesTheLightGlyphsAndLayout(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()

	got := appearanceCall(t, http.MethodGet, srv.URL, nil)
	if got["light"] != "edge" || got["glyphs"] != "filled" || got["layout"] != "cards" {
		t.Fatalf("a fresh install answers light %v, glyphs %v, layout %v, want edge, filled, cards", got["light"], got["glyphs"], got["layout"])
	}

	got = appearanceCall(t, http.MethodPost, srv.URL, []byte(`{"light": "stone", "glyphs": "line", "layout": "flat"}`))
	if got["light"] != "stone" || got["glyphs"] != "line" || got["layout"] != "flat" {
		t.Errorf("after choosing stone, line and flat the answer is %v", got)
	}
	if s := a.Settings.Get(); s.Light != "stone" || s.Glyphs != "line" || s.Layout != "flat" {
		t.Errorf("stored light %q, glyphs %q, layout %q", s.Light, s.Glyphs, s.Layout)
	}

	got = appearanceCall(t, http.MethodPost, srv.URL, []byte(`{"light": "neon", "glyphs": "", "layout": "grid"}`))
	if got["light"] != "edge" || got["glyphs"] != "filled" || got["layout"] != "cards" {
		t.Errorf("values nobody offers answer %v, want edge, filled, cards", got)
	}
}
