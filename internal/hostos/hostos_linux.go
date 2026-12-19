package hostos

import (
	"context"
	"os"
	"os/exec"
	"time"
)

// local asks Android first, which has no os-release. A Flatpak sees the
// host's os-release under /run/host and its runtime's under /etc.
func local() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "getprop", "ro.build.version.release").Output(); err == nil {
		if name := androidName(string(out)); name != "" {
			return name
		}
	}
	for _, path := range []string{"/run/host/os-release", "/etc/os-release"} {
		if raw, err := os.ReadFile(path); err == nil {
			if name := fromOSRelease(string(raw)); name != "" {
				return name
			}
		}
	}
	return ""
}
