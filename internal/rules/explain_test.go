package rules

import "testing"

func TestADryRunExpandsTheBareSpelling(t *testing.T) {
	rep := Preview(Set{Rules: []Rule{{
		Name:   "rename",
		Action: Action{PackageName: "<packagename> (<hoster>)", Filename: "<orgfilenamewithoutext>-<source:1>.<orgfiletype>"},
	}}}, []Candidate{testCandidate()})
	if len(rep.Problems) != 0 {
		t.Fatalf("problems = %v", rep.Problems)
	}
	got := rep.Links[0].Result
	if want := "The Show (example.org)"; got.Package != want {
		t.Errorf("package = %q, want %q", got.Package, want)
	}
	if want := "The.Show.S01E02.1080p-tv.mkv"; got.Filename != want {
		t.Errorf("file name = %q, want %q", got.Filename, want)
	}
}
