package app

import (
	"net/url"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/extract"
)

// volumeInLink is the name of the archive part a link's address ends in, or "".
// Hosters put a page ending or a tag after it, such as
// /file/ID/film.part1.rar.html/tag/example.org.
func volumeInLink(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	for _, seg := range strings.Split(u.Path, "/") {
		seg = strings.TrimSuffix(strings.TrimSuffix(seg, ".html"), ".htm")
		if extract.KeepVolume("x.rar", seg) != "x.rar" ||
			extract.KeepVolume("x.7z", seg) != "x.7z" ||
			extract.KeepVolume("x.zip", seg) != "x.zip" {
			return seg
		}
	}
	return ""
}

// keepVolumeOf is name with the part number that task id's link still has.
func (a *App) keepVolumeOf(id, name string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.tasks[id]
	if t == nil {
		return name
	}
	return extract.KeepVolume(name, volumeInLink(t.URL))
}

// restoreVolumeName gives a stored row without bytes the part number its link
// names, and reports whether it did. Parts with one name and size pass for
// copies of each other, so a row parked as a copy goes back to the queue. A row
// with bytes on disk keeps the name its file has.
func restoreVolumeName(t *core.Task) bool {
	switch t.Status {
	case core.StatusQueued, core.StatusCollected, core.StatusPaused, core.StatusError:
	default:
		return false
	}
	if t.Loaded > 0 || t.File != "" {
		return false
	}
	part := volumeInLink(t.URL)
	if part == "" {
		return false
	}
	changed := false
	for _, name := range []*string{&t.Name, &t.Filename} {
		if *name == "" || *name == t.URL {
			continue
		}
		if kept := extract.KeepVolume(*name, part); kept != *name {
			*name, changed = kept, true
		}
	}
	if changed && t.MirrorOf != "" && !t.Enabled {
		t.MirrorOf, t.Enabled = "", true
	}
	return changed
}
