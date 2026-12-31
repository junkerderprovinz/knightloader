package main

import (
	"slices"
	"strings"
)

// withHomebrew adds the folders Homebrew links its programs into to a PATH
// that lacks them. An app started from the Finder does not get the PATH of the
// terminal and would miss an ffmpeg installed there.
func withHomebrew(path string) string {
	var dirs []string
	if path != "" {
		dirs = strings.Split(path, ":")
	}
	for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return strings.Join(dirs, ":")
}
