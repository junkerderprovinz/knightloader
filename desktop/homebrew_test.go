package main

import "testing"

func TestHomebrewComesAfterTheRestOfThePath(t *testing.T) {
	for _, c := range []struct{ path, want string }{
		{"/usr/bin:/bin", "/usr/bin:/bin:/opt/homebrew/bin:/usr/local/bin"},
		{"/opt/homebrew/bin:/usr/bin", "/opt/homebrew/bin:/usr/bin:/usr/local/bin"},
		{"", "/opt/homebrew/bin:/usr/local/bin"},
	} {
		if got := withHomebrew(c.path); got != c.want {
			t.Errorf("withHomebrew(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}
