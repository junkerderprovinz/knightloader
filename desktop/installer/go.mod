module github.com/junkerderprovinz/knightloader/desktop/installer

// Never older than the root module's go directive, which the replace below
// pulls in, as in ../go.mod.
go 1.27.3

toolchain go1.27.5

require (
	github.com/junkerderprovinz/knightloader v0.0.0
	github.com/junkerderprovinz/pommelporter v1.3.5
)

require (
	github.com/coder/websocket v1.8.17 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/wailsapp/wails/v3 v3.2.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
)

// The installer opens the update task with the app's own code from the parent
// checkout.
replace github.com/junkerderprovinz/knightloader => ../../

// The same gopeed fork as the server module, since a dependency's replace
// does not reach this one.
replace github.com/GopeedLab/gopeed => github.com/junkerderprovinz/gopeed v0.0.0-20261231204156-5c05766fcb0d
