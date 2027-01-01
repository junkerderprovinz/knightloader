package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestTheMainWindowComesBackWhereItWasLeft(t *testing.T) {
	tr := newTestTray(t)
	if p := tr.windowPlace(); p != (WindowPlace{Width: mainWidth, Height: mainHeight}) {
		t.Fatalf("a first start opens at %+v, want the default", p)
	}
	tr.keepWindow(application.Rect{X: 40, Y: 60, Width: 1400, Height: 900}, false, true)
	next := &Tray{cfg: loadConfig(tr.cfgPath)}
	if p := next.windowPlace(); p != (WindowPlace{X: 40, Y: 60, Placed: true, Width: 1400, Height: 900}) {
		t.Errorf("the next start opens at %+v", p)
	}
}

func TestAMaximisedWindowKeepsTheSizeItReturnsTo(t *testing.T) {
	tr := newTestTray(t)
	tr.keepWindow(application.Rect{X: 40, Y: 60, Width: 1400, Height: 900}, false, true)
	tr.keepWindow(application.Rect{X: -8, Y: -8, Width: 2576, Height: 1416}, true, true)
	want := WindowPlace{X: 40, Y: 60, Placed: true, Width: 1400, Height: 900, Maximised: true}
	if p := tr.windowPlace(); p != want {
		t.Errorf("the next start opens at %+v, want %+v", p, want)
	}
}

// Wayland tells no program where its window is.
func TestAWindowWithoutAKnownPositionKeepsItsSize(t *testing.T) {
	tr := newTestTray(t)
	tr.keepWindow(application.Rect{Width: 1400, Height: 900}, false, false)
	if p := tr.windowPlace(); p.Placed || p.Width != 1400 || p.Height != 900 {
		t.Errorf("the next start opens at %+v, want 1400x900 and no position", p)
	}
}

func TestTheMainWindowNeverOpensBelowItsLeastSize(t *testing.T) {
	tr := newTestTray(t)
	tr.cfg.Window = WindowPlace{Width: 100, Height: 50}
	if p := tr.windowPlace(); p.Width != mainMinWidth || p.Height != mainMinHeight {
		t.Errorf("opens at %dx%d, want at least %dx%d", p.Width, p.Height, mainMinWidth, mainMinHeight)
	}
}

func TestTheMainWindowOpensOnTheScreensThereAre(t *testing.T) {
	left := application.Rect{Width: 1920, Height: 1040}
	right := application.Rect{X: 1920, Width: 1920, Height: 1040}
	small := application.Rect{Width: 1024, Height: 728}
	at := func(x, y, w, h int) WindowPlace {
		return WindowPlace{X: x, Y: y, Placed: true, Width: w, Height: h}
	}
	centred := at(410, 130, 1100, 780)
	for name, tc := range map[string]struct {
		left  WindowPlace
		areas []application.Rect
		want  WindowPlace
	}{
		"the only screen":             {at(100, 100, 1100, 780), []application.Rect{left}, at(100, 100, 1100, 780)},
		"the second screen":           {at(2000, 100, 1100, 780), []application.Rect{left, right}, at(2000, 100, 1100, 780)},
		"the second screen unplugged": {at(2000, 100, 1100, 780), []application.Rect{left}, centred},
		"snapped to the left half":    {at(-7, 0, 974, 1047), []application.Rect{left}, at(-7, 0, 974, 1047)},
		"title bar above the screen":  {at(100, -200, 1100, 780), []application.Rect{left}, centred},
		"only a sliver to grab":       {at(1900, 100, 1100, 780), []application.Rect{left}, centred},
		"larger than the screen":      {at(0, 0, 1900, 1000), []application.Rect{small}, at(0, 0, 1024, 728)},
		"first start, small screen":   {WindowPlace{Width: 1100, Height: 780}, []application.Rect{small}, at(0, 0, 1024, 728)},
		"first start":                 {WindowPlace{Width: 1100, Height: 780}, []application.Rect{left}, WindowPlace{Width: 1100, Height: 780}},
		"no screen named":             {at(2000, 100, 1100, 780), nil, at(2000, 100, 1100, 780)},
	} {
		if got := tc.left.fitted(tc.areas); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}
