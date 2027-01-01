package extract

import (
	"strings"
	"testing"
)

func TestKeepVolumePutsALostPartNumberBack(t *testing.T) {
	long := strings.Repeat("ñ", 125) + ".rar"
	for _, c := range []struct{ name, source, want string }{
		{"A Long Title_a.long.ti.rar", "a.long.title.part1.rar", "A Long Title_a.long.ti.part1.rar"},
		{"A Long Title_a.long.ti.rar", "a.long.title.part02.RAR", "A Long Title_a.long.ti.part02.rar"},
		{"A Long Title..rar", "a.long.title.part2.rar", "A Long Title.part2.rar"},
		{"Title.rar", "title.r00", "Title.r00"},
		{"Title.7z", "title.7z.003", "Title.7z.003"},
		{"Title.zip", "title.z01", "Title.z01"},
		{"Title.part1.rar", "title.part2.rar", "Title.part1.rar"},
		{"Title.rar", "title.rar", "Title.rar"},
		{"Title.rar", "", "Title.rar"},
		{"Title.mkv", "title.part1.rar", "Title.mkv"},
		{"Title.zip", "title.part1.rar", "Title.zip"},
		{".rar", "title.part1.rar", ".rar"},
		{"Title.rar", "title.part" + strings.Repeat("1", 300) + ".rar", "Title.rar"},
		{long, "title.part1.rar", strings.Repeat("ñ", 122) + ".part1.rar"},
	} {
		if got := KeepVolume(c.name, c.source); got != c.want {
			t.Errorf("KeepVolume(%q, %q) = %q, want %q", c.name, c.source, got, c.want)
		}
	}
}
