package rules

import (
	"strings"
	"testing"
)

// TestTheGrammarOffersTheBareSpelling: the editor inserts exactly these tags,
// so each has to be the spelling users see and has to resolve once its
// parameters are filled in.
func TestTheGrammarOffersTheBareSpelling(t *testing.T) {
	c := testCandidate().filled()
	g := groups{FieldFilename: {"The.Show.S01E02", "The.Show"}}
	fill := strings.NewReplacer("FIELD", string(FieldFilename), "N", "1")
	for _, v := range Describe().Variables {
		if strings.Contains(strings.ToLower(v.Tag), "jd:") {
			t.Errorf("%s offers %q, want the spelling without jd:", v.ID, v.Tag)
		}
		tag := fill.Replace(v.Tag)
		if got := (&Matcher{}).expand(tag, "test", c, g); got == tag {
			t.Errorf("%s: %q does not resolve", v.ID, tag)
		}
	}
}
