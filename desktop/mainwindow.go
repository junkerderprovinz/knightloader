package main

import (
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// mainMinWidth leaves the page the 768px that keep it out of the phone layout
// (web/src/lib/phoneLayout.ts), since the settings here have no row for its
// bottom bar, with 16px to spare for a display scale that rounds down.
const (
	mainWidth     = 1100
	mainHeight    = 780
	mainMinWidth  = 784
	mainMinHeight = 480
)

// WindowPlace is where the main window was left. Size and position are those
// it returns to when it is no longer maximised.
type WindowPlace struct {
	X int `json:"x"`
	Y int `json:"y"`
	// Placed is whether X and Y were ever known.
	Placed    bool `json:"placed"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

// windowPlace is where the main window opens: where it was left, or at the
// default size on a first start.
func (t *Tray) windowPlace() WindowPlace {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.cfg.Window
	if p.Width == 0 || p.Height == 0 {
		p.Width, p.Height = mainWidth, mainHeight
	}
	p.Width, p.Height = max(p.Width, mainMinWidth), max(p.Height, mainMinHeight)
	return p
}

// keepWindow saves where the main window was left. Without placed only its
// size is known.
func (t *Tray) keepWindow(at application.Rect, maximised, placed bool) {
	if at.Width <= 0 || at.Height <= 0 {
		return
	}
	t.mu.Lock()
	before := t.cfg.Window
	t.mu.Unlock()
	p := before
	p.Maximised = maximised
	if !maximised {
		p.Width, p.Height = at.Width, at.Height
		if placed {
			p.X, p.Y, p.Placed = at.X, at.Y, true
		}
	}
	if p != before {
		t.mutate(func(c *Config) { c.Window = p })
	}
}

// placeWindow puts p into the options of a window that is still to be made.
func placeWindow(o *application.WebviewWindowOptions, p WindowPlace) {
	o.Width, o.Height = p.Width, p.Height
	o.MinWidth, o.MinHeight = mainMinWidth, mainMinHeight
	if p.Placed {
		o.InitialPosition, o.X, o.Y = application.WindowXY, p.X, p.Y
	}
	if runtime.GOOS != "linux" {
		return
	}
	if p.Placed {
		// Without a screen Wails counts from the corner of the current monitor,
		// and the saved position counts from the corner of the whole desktop.
		o.Screen = &application.Screen{}
	}
	if p.Maximised {
		o.StartState = application.WindowStateMaximised
	}
}

// bringBack finishes what the options cannot do before the program runs. It
// fits the window to the screens there are, and maximises on Windows and
// macOS, where Wails would move a window that starts maximised off its
// screen's corner.
func (t *Tray) bringBack(win *application.WebviewWindow, screens []*application.Screen) {
	p := t.windowPlace()
	if p.Maximised && runtime.GOOS == "linux" {
		return
	}
	areas := make([]application.Rect, 0, len(screens))
	for _, s := range screens {
		areas = append(areas, s.WorkArea)
	}
	// On macOS a new window gets its title bar on top of the height asked for.
	if fit := p.fitted(areas); fit != p || p.Placed && runtime.GOOS == "darwin" {
		win.SetSize(fit.Width, fit.Height)
		win.SetPosition(fit.X, fit.Y)
	}
	if !p.Maximised {
		return
	}
	t.mu.Lock()
	shown := t.shown
	// Maximising shows the window, so one that starts hidden waits for show.
	t.maximise = !shown
	t.mu.Unlock()
	if shown {
		win.Maximise()
	}
}

// fitted is p on the screens there are. A window too large for its screen is
// made smaller and centred, and so is one without enough title bar on any
// screen to drag it by.
func (p WindowPlace) fitted(areas []application.Rect) WindowPlace {
	// A window snapped to the edge reaches past it with its invisible frame.
	const bar, grip, frame = 40, 120, 20
	if len(areas) == 0 {
		return p
	}
	home, found := areas[0], false
	for _, a := range areas {
		across := min(p.X+p.Width, a.X+a.Width) - max(p.X, a.X)
		if p.Placed && across >= grip && p.Y > a.Y-frame && p.Y+bar <= a.Y+a.Height {
			home, found = a, true
			break
		}
	}
	fits := p.Width <= home.Width+frame && p.Height <= home.Height+frame
	if fits && (found || !p.Placed) {
		return p
	}
	p.Width, p.Height = min(p.Width, home.Width), min(p.Height, home.Height)
	p.X, p.Y = home.X+(home.Width-p.Width)/2, home.Y+(home.Height-p.Height)/2
	p.Placed = true
	return p
}

// followWindow saves the main window's place whenever it has changed.
func (t *Tray) followWindow(win *application.WebviewWindow) {
	placed := true
	if runtime.GOOS == "linux" {
		_, wayland := gdkWaylandSocket(os.Getenv)
		placed = !wayland
	}
	settle := time.AfterFunc(sizeSettles, func() {
		if win.IsVisible() && !win.IsMinimised() && !win.IsFullscreen() {
			t.keepWindow(win.Bounds(), win.IsMaximised(), placed)
		}
	})
	for _, e := range []events.WindowEventType{
		events.Common.WindowDidMove, events.Common.WindowDidResize,
		events.Common.WindowMaximise, events.Common.WindowUnMaximise,
	} {
		win.OnWindowEvent(e, func(*application.WindowEvent) { settle.Reset(sizeSettles) })
	}
}
