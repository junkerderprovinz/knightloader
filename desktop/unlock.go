package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/junkerderprovinz/knightloader/internal/api"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
)

// unlockedFlag follows afterFlag when the program before unlocked the data
// folder and writes a handover to this one's standard input.
const unlockedFlag = "--unlocked"

// Wails binds its services before it runs, and they all need the app, which
// needs the key. So a start on a locked folder only asks for the password, then
// starts the program again. That one opens the key by itself, and hears through
// a pipe, which nothing but the two processes can read, that the password was
// typed a moment ago.

// askForPassword shows the window with the unlock screen alone, and starts
// the program again once the right password is entered.
func askForPassword(wails *application.App, assets *lateHandler, box *lockbox.Box) {
	var typed atomic.Pointer[string]
	assets.Handler = api.LockedHandler(box.Unlock, func(secret string) {
		if typed.CompareAndSwap(nil, &secret) {
			// After the answer has left, so the page does not report a failure.
			time.AfterFunc(200*time.Millisecond, wails.Quit)
		}
	})
	window := wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "KnightLoader",
		Width:            1100,
		Height:           780,
		MinWidth:         784,
		MinHeight:        480,
		Frameless:        runtime.GOOS != "darwin",
		BackgroundColour: application.NewRGB(22, 22, 22),
		URL:              startURL(installerLanguage()),
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { wails.Quit() })
	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
	if secret := typed.Load(); secret != nil {
		if err := startUnlocked(handover{Key: box.Key().ID(), Secret: *secret}); err != nil {
			log.Printf("desktop password: could not start with the unlocked data: %v", err)
		}
	}
}

// handover is what the program that asked for the password tells the one it
// starts: the key it opened and what was typed.
type handover struct {
	Key    string `json:"key"`
	Secret string `json:"secret"`
}

// startUnlocked starts the program again with h on its standard input.
func startUnlocked(h handover) error {
	exe, err := restartTarget()
	if err != nil {
		return err
	}
	c := exec.Command(exe, afterFlag, strconv.Itoa(os.Getpid()), unlockedFlag)
	in, err := c.StdinPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(in).Encode(h), in.Close())
}

// readHandover reads what the program before wrote to r, and takes it only
// for the folder it unlocked.
func readHandover(r io.Reader, box *lockbox.Box) (handover, error) {
	var h handover
	if err := json.NewDecoder(io.LimitReader(r, 8<<10)).Decode(&h); err != nil {
		return handover{}, errors.New("nothing came with the start")
	}
	if box.Locked() || h.Key != box.Key().ID() {
		return handover{}, errors.New("the start was not for this data folder")
	}
	return h, nil
}

// masterLockEvent tells every page that the window locked or unlocked.
const masterLockEvent = "masterLock"
