package main

import (
	"os"
	"testing"
)

// GTK in an AppImage has to load images through the loaders the AppImage
// carries: the system's are built against a newer librsvg than the bundled one,
// and GTK aborts on the first SVG icon it cannot load.
func TestAnAppImageLoadsImagesThroughItsOwnLoaders(t *testing.T) {
	t.Setenv("APPDIR", "/tmp/.mount_KnightA1b2c3")
	t.Setenv("GDK_PIXBUF_MODULE_FILE", "/usr/lib/x86_64-linux-gnu/gdk-pixbuf-2.0/2.10.0/loaders.cache")

	useAppImageLoaders()

	const want = "/tmp/.mount_KnightA1b2c3/usr/lib/gdk-pixbuf-2.0/2.10.0/loaders.cache"
	if got := os.Getenv("GDK_PIXBUF_MODULE_FILE"); got != want {
		t.Errorf("GTK loads images through %q, want %q", got, want)
	}
}

func TestOutsideAnAppImageGTKKeepsTheSystemLoaders(t *testing.T) {
	t.Setenv("APPDIR", "")
	t.Setenv("GDK_PIXBUF_MODULE_FILE", "")

	useAppImageLoaders()

	if got := os.Getenv("GDK_PIXBUF_MODULE_FILE"); got != "" {
		t.Errorf("GTK loads images through %q, want the system's loaders", got)
	}
}
