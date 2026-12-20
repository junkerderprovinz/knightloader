// Package hostos names the system an instance runs on, such as "Windows 11",
// "macOS 15", "Ubuntu 24.04" or "Android 15", for the other instances of its
// group to show.
package hostos

import (
	"bufio"
	"os"
	"strings"
)

// Name is the system this instance runs on, or "" when it cannot tell. A
// container learns it only from HOST_OS, which Unraid's templates pass in.
func Name(deployment string) string {
	if host := strings.TrimSpace(os.Getenv("HOST_OS")); host != "" {
		return host
	}
	if deployment == "container" {
		return ""
	}
	return local()
}

// fromOSRelease reads NAME and VERSION_ID from an os-release file.
func fromOSRelease(text string) string {
	var name, version string
	lines := bufio.NewScanner(strings.NewReader(text))
	for lines.Scan() {
		key, value, ok := strings.Cut(strings.TrimSpace(lines.Text()), "=")
		if !ok {
			continue
		}
		value = strings.Trim(value, `"'`)
		switch key {
		case "NAME":
			name = value
		case "VERSION_ID":
			version = value
		}
	}
	if name == "" || version == "" {
		return name
	}
	return name + " " + version
}

// windowsName tells the two systems apart by build, since Windows 11 still
// calls itself version 10.
func windowsName(build int) string {
	if build >= 22000 {
		return "Windows 11"
	}
	return "Windows 10"
}

func macName(version string) string {
	major, _, _ := strings.Cut(strings.TrimSpace(version), ".")
	if major == "" {
		return ""
	}
	return "macOS " + major
}

func androidName(release string) string {
	release = strings.TrimSpace(release)
	if release == "" {
		return ""
	}
	return "Android " + release
}
