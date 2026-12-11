package main

import (
	"os"
	"path"
)

// useAppImageLoaders points GTK at the image loaders the AppImage carries, which
// linuxdeploy sets in a hook that Wails' AppRun never runs. The system's loaders
// fail against the AppImage's older librsvg, and GTK aborts on an SVG icon.
func useAppImageLoaders() {
	if dir := os.Getenv("APPDIR"); dir != "" {
		os.Setenv("GDK_PIXBUF_MODULE_FILE", path.Join(dir, "usr/lib/gdk-pixbuf-2.0/2.10.0/loaders.cache"))
	}
}
