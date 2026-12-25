package bytesize

import "testing"

func TestTextReadsAsGlimStoneWritesAnEnglishPage(t *testing.T) {
	for _, c := range []struct {
		n    int64
		want string
	}{
		{0, "0 byte"},
		{512, "512 byte"},
		{1000, "1,000 byte"},
		{2_458, "2.4 KB"},
		{16_043_213, "15.3 MB"},
		{3 << 30, "3 GB"},
		{2456 * MB / 10, "246 MB"},
		{98_828_288, "94.3 MB"},
		{100*MB + MB/2, "101 MB"},
		{1023 * MB, "1,023 MB"},
		{4_000_000_000_000, "3.6 TB"},
		{5000 << 40, "5,000 TB"},
	} {
		if got := Text(c.n); got != c.want {
			t.Errorf("Text(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestANegativeCountReadsAsNothing(t *testing.T) {
	if got := Text(-5); got != "0 byte" {
		t.Errorf("Text(-5) = %q, want %q", got, "0 byte")
	}
}
