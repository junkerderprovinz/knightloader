package rules

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

// testCandidate is one link with every field populated differently, so a
// condition reading the wrong field fails the test instead of accidentally
// matching the right value.
func testCandidate() Candidate {
	return Candidate{
		Filename: "The.Show.S01E02.1080p.mkv",
		URL:      "https://www.example.org/files/abc123/The.Show.S01E02.1080p.mkv",
		Source:   "https://tracker.example.net/tv/season-1/index.html",
		Filesize: 1_400_000_000,
		Package:  "The Show",
		Added:    time.Date(2026, 3, 7, 9, 5, 4, 0, time.UTC),
	}
}

// TestCompileRejectsUnusableRules: every case is a rule a web form can produce
// that would otherwise crash, match nothing without explanation, or match
// everything.
func TestCompileRejectsUnusableRules(t *testing.T) {
	long := strings.Repeat("a", maxPattern+1)
	cases := []struct {
		name string
		rule Rule
		want string // substring of the message shown to the user
	}{
		{"unknown field", Rule{Conditions: []Condition{{Field: "colour", Op: OpContains, Value: "red"}}}, "unknown field"},
		{"unknown operator", Rule{Conditions: []Condition{{Field: FieldFilename, Op: "starts-with", Value: "x"}}}, "unknown operator"},
		{"empty value", Rule{Conditions: []Condition{{Field: FieldFilename, Op: OpContains}}}, "no value"},
		{"blank value", Rule{Conditions: []Condition{{Field: FieldFilename, Op: OpEquals, Value: "   "}}}, "no value"},
		{"invalid regex", Rule{Conditions: []Condition{{Field: FieldFilename, Op: OpMatches, Value: "(unclosed"}}}, "invalid regular expression"},
		{"regex too long", Rule{Conditions: []Condition{{Field: FieldFilename, Op: OpMatches, Value: long}}}, "the limit is"},
		{"between on text", Rule{Conditions: []Condition{{Field: FieldFilename, Op: OpBetween, Min: 1, Max: 2}}}, "only works on filesize"},
		{"contains on size", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpContains, Value: "100"}}}, "cannot compare a file size"},
		{"regex on size", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpMatches, Value: "^1"}}}, "cannot compare a file size"},
		{"size is not a number", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpEquals, Value: "700 MB"}}}, "not a size in bytes"},
		{"negative bound", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpBetween, Min: -1, Max: 10}}}, "negative size"},
		// Both boxes empty would hold for every link.
		{"range with no bounds", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpBetween}}}, "no bounds"},
		{"bounds swapped", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpBetween, Min: 100, Max: 10}}}, "above the upper bound"},
		// Spelled from the constants, so changing the range moves the message
		// and the expectation together.
		{"priority too high", Rule{Action: Action{Priority: ptr(PriorityMax + 7)}}, fmt.Sprintf("outside %d..%d", PriorityMin, PriorityMax)},
		{"priority too low", Rule{Action: Action{Priority: ptr(PriorityMin - 7)}}, fmt.Sprintf("outside %d..%d", PriorityMin, PriorityMax)},
		{"no chunks", Rule{Action: Action{Chunks: ptr(0)}}, "outside 1..16"},
		{"too many chunks", Rule{Action: Action{Chunks: ptr(99)}}, "outside 1..16"},
		{"unterminated folder", Rule{Action: Action{DownloadDir: "/dl/<jd:packagename"}}, "never closes"},
		{"unterminated second tag", Rule{Action: Action{DownloadDir: "/dl/<jd:packagename>/<jd:hoster"}}, "never closes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, problems := Compile(Set{Rules: []Rule{c.rule}})
			if len(problems) != 1 {
				t.Fatalf("Compile reported %d problems, want 1: %v", len(problems), problems)
			}
			if !strings.Contains(problems[0].Message, c.want) {
				t.Errorf("message = %q, want it to contain %q", problems[0].Message, c.want)
			}
			// The rule is dropped whole, never half-applied.
			if !m.Empty() {
				t.Errorf("the broken rule was kept in the matcher")
			}
		})
	}
}

// TestCompileAcceptsTheEdgesOfEveryBound pins the legal edge values, so a
// tightened check cannot start refusing stored rules.
func TestCompileAcceptsTheEdgesOfEveryBound(t *testing.T) {
	cases := []struct {
		name string
		rule Rule
	}{
		{"no conditions at all", Rule{Action: Action{PackageName: "everything"}}},
		{"pattern at the length limit", Rule{Conditions: []Condition{{Field: FieldURL, Op: OpMatches, Value: strings.Repeat("a", maxPattern)}}}},
		{"open ended range", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpBetween, Min: 500}}}},
		{"range with only a ceiling", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpBetween, Max: 500}}}},
		{"size of zero", Rule{Conditions: []Condition{{Field: FieldFilesize, Op: OpEquals, Value: "0"}}}},
		{"lowest priority", Rule{Action: Action{Priority: ptr(PriorityMin)}}},
		{"highest priority", Rule{Action: Action{Priority: ptr(PriorityMax)}}},
		{"one chunk", Rule{Action: Action{Chunks: ptr(1)}}},
		{"most chunks", Rule{Action: Action{Chunks: ptr(MaxChunks)}}},
		{"auto extract off", Rule{Action: Action{AutoExtract: ptr(false)}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, problems := Compile(Set{Rules: []Rule{c.rule}})
			if len(problems) != 0 {
				t.Fatalf("Compile refused a usable rule: %v", problems)
			}
			if m.Empty() {
				t.Errorf("the rule compiled without problems but is not in the matcher")
			}
		})
	}
}

// TestBrokenRuleNeverEatsLinks: a filter rule whose regex does not compile is
// reported, and the rest of the filter keeps working.
func TestBrokenRuleNeverEatsLinks(t *testing.T) {
	m, problems := Compile(Set{
		StopAfterMatch: true,
		Rules: []Rule{
			{Name: "broken", Conditions: []Condition{{Field: FieldFilename, Op: OpMatches, Value: "*.mkv"}}, Action: Action{Reject: true}},
			{Name: "no samples", Conditions: []Condition{{Field: FieldFilename, Op: OpContains, Value: "sample"}}, Action: Action{Reject: true, Reason: "samples are noise"}},
		},
	})
	if len(problems) != 1 || problems[0].Rule != "broken" {
		t.Fatalf("problems = %v, want exactly the broken rule reported", problems)
	}
	// The link the broken rule was aimed at survives; a kept link can still be
	// deleted by hand.
	if v := m.Check(testCandidate()); v.Rejected {
		t.Errorf("a link was rejected by a rule that failed to compile: %+v", v)
	}
	c := testCandidate()
	c.Filename = "The.Show.S01E02-sample.mkv"
	v := m.Check(c)
	if !v.Rejected || v.Rule != "no samples" || v.Reason != "samples are noise" {
		t.Errorf("Check = %+v, want a rejection naming \"no samples\"", v)
	}
}

// TestCompileNeverReturnsNil: a caller that ignores the problems still gets a
// matcher it can call.
func TestCompileNeverReturnsNil(t *testing.T) {
	for _, s := range []Set{
		{},
		{Rules: []Rule{}},
		{Rules: []Rule{{Conditions: []Condition{{Field: "nonsense", Op: OpContains, Value: "x"}}}}},
	} {
		m, _ := Compile(s)
		if m == nil {
			t.Fatalf("Compile(%+v) returned a nil matcher", s)
		}
		if !m.Empty() {
			t.Errorf("Compile(%+v) produced usable rules, want none", s)
		}
		if e := m.Apply(testCandidate()); len(e.Matched) != 0 {
			t.Errorf("Apply on an empty matcher matched %v", e.Matched)
		}
		if v := m.Check(testCandidate()); v.Rejected {
			t.Errorf("Check on an empty matcher rejected the link")
		}
	}
}

// TestZeroValueRuleIsEnabled pins the flag's polarity through the JSON rules
// arrive as: a rule posted without the field is live.
func TestZeroValueRuleIsEnabled(t *testing.T) {
	var s Set
	if err := json.Unmarshal([]byte(`{"rules":[{"name":"keep","action":{"packageName":"x"}}]}`), &s); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	m, problems := Compile(s)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	if m.Empty() {
		t.Fatalf("a rule posted without \"disabled\" was compiled as disabled")
	}
	// The round trip does not write the default back out.
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if strings.Contains(string(b), "disabled") {
		t.Errorf("marshalled set carries the default flag: %s", b)
	}
}

func TestDisabledRuleIsSkipped(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{
		// Disabled and broken: a switched-off rule reports no errors.
		{Name: "off", Disabled: true, Conditions: []Condition{{Field: FieldFilename, Op: OpMatches, Value: "("}}, Action: Action{Reject: true}},
	}})
	if len(problems) != 0 {
		t.Errorf("a disabled rule was validated anyway: %v", problems)
	}
	if v := m.Check(testCandidate()); v.Rejected {
		t.Errorf("a disabled rule rejected a link")
	}
}

// TestConditionMatching walks every field and operator against one link.
func TestConditionMatching(t *testing.T) {
	cases := []struct {
		name string
		cond Condition
		want bool
	}{
		{"filename contains", Condition{Field: FieldFilename, Op: OpContains, Value: "S01E02"}, true},
		{"filename contains folds case", Condition{Field: FieldFilename, Op: OpContains, Value: "s01e02"}, true},
		{"filename contains misses", Condition{Field: FieldFilename, Op: OpContains, Value: "S02"}, false},
		{"filename contains-not", Condition{Field: FieldFilename, Op: OpContainsNot, Value: "sample"}, true},
		{"filename contains-not misses", Condition{Field: FieldFilename, Op: OpContainsNot, Value: "1080P"}, false},
		{"filename equals folds case", Condition{Field: FieldFilename, Op: OpEquals, Value: "the.show.s01e02.1080p.mkv"}, true},
		{"filename equals is not a substring test", Condition{Field: FieldFilename, Op: OpEquals, Value: "The.Show"}, false},
		{"filename equals-not", Condition{Field: FieldFilename, Op: OpEqualsNot, Value: "other.mkv"}, true},

		{"url contains", Condition{Field: FieldURL, Op: OpContains, Value: "/files/"}, true},

		// The hoster is derived from the URL without "www.", as in internal/app.
		{"hoster equals without www", Condition{Field: FieldHoster, Op: OpEquals, Value: "example.org"}, true},
		{"hoster equals with www", Condition{Field: FieldHoster, Op: OpEquals, Value: "www.example.org"}, false},

		{"source contains", Condition{Field: FieldSource, Op: OpContains, Value: "tracker.example.net"}, true},
		{"source is not the url", Condition{Field: FieldSource, Op: OpContains, Value: "example.org"}, false},

		// The extension is derived from the file name, and a value typed with
		// the dot means the same thing as one without.
		{"filetype equals", Condition{Field: FieldFiletype, Op: OpEquals, Value: "mkv"}, true},
		{"filetype equals with a dot", Condition{Field: FieldFiletype, Op: OpEquals, Value: ".mkv"}, true},
		{"filetype equals-not", Condition{Field: FieldFiletype, Op: OpEqualsNot, Value: "rar"}, true},

		{"package contains", Condition{Field: FieldPackage, Op: OpContains, Value: "show"}, true},

		{"size in range", Condition{Field: FieldFilesize, Op: OpBetween, Min: 1_000_000_000, Max: 2_000_000_000}, true},
		{"size below range", Condition{Field: FieldFilesize, Op: OpBetween, Min: 2_000_000_000, Max: 3_000_000_000}, false},
		{"size on the lower bound", Condition{Field: FieldFilesize, Op: OpBetween, Min: 1_400_000_000, Max: 2_000_000_000}, true},
		{"size on the upper bound", Condition{Field: FieldFilesize, Op: OpBetween, Min: 1, Max: 1_400_000_000}, true},
		// An empty upper box means "no ceiling", not "up to zero bytes".
		{"size with no ceiling", Condition{Field: FieldFilesize, Op: OpBetween, Min: 1_000_000_000}, true},
		{"size with no ceiling below floor", Condition{Field: FieldFilesize, Op: OpBetween, Min: 9_000_000_000}, false},
		{"size equals", Condition{Field: FieldFilesize, Op: OpEquals, Value: "1400000000"}, true},
		{"size equals-not", Condition{Field: FieldFilesize, Op: OpEqualsNot, Value: "0"}, true},

		// A bare pattern stays case sensitive and (?i) is honoured.
		{"regex is case sensitive", Condition{Field: FieldFilename, Op: OpMatches, Value: `the\.show`}, false},
		{"regex honours the flag", Condition{Field: FieldFilename, Op: OpMatches, Value: `(?i)the\.show`}, true},
		{"regex is unanchored", Condition{Field: FieldFilename, Op: OpMatches, Value: `S01E\d\d`}, true},
		{"regex anchored by the user", Condition{Field: FieldFilename, Op: OpMatches, Value: `^S01E\d\d$`}, false},
		{"regex end anchor", Condition{Field: FieldFilename, Op: OpMatches, Value: `\.mkv$`}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, problems := Compile(Set{Rules: []Rule{{Name: "r", Conditions: []Condition{c.cond}, Action: Action{Reject: true}}}})
			if len(problems) != 0 {
				t.Fatalf("Compile: %v", problems)
			}
			if got := m.Check(testCandidate()).Rejected; got != c.want {
				t.Errorf("matched = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRuleConditionsAreAnded(t *testing.T) {
	both := []Condition{
		{Field: FieldFiletype, Op: OpEquals, Value: "mkv"},
		{Field: FieldFilesize, Op: OpBetween, Min: 9_000_000_000},
	}
	m, problems := Compile(Set{Rules: []Rule{{Name: "r", Conditions: both, Action: Action{Reject: true}}}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	if m.Check(testCandidate()).Rejected {
		t.Errorf("a rule fired with only one of its two conditions holding")
	}
}

// TestRuleWithoutConditionsMatchesEverything pins the catch-all, which is how a
// default folder or a closing blanket reject is written.
func TestRuleWithoutConditionsMatchesEverything(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{{Name: "catch all", Action: Action{PackageName: "misc"}}}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	for _, c := range []Candidate{{}, testCandidate(), {URL: "magnet:?xt=urn:btih:abc"}} {
		if e := m.Apply(c); e.Package != "misc" {
			t.Errorf("Apply(%+v).Package = %q, want misc", c, e.Package)
		}
	}
}

// TestApplyLaterRuleWinsPerField: every matching rule contributes, and a rule
// that says nothing about a field keeps what an earlier one put there.
func TestApplyLaterRuleWinsPerField(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{
		{Name: "first", Action: Action{PackageName: "first pkg", DownloadDir: "/dl/first", Priority: ptr(1)}},
		{Name: "second", Action: Action{PackageName: "second pkg", Chunks: ptr(2)}},
	}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	e := m.Apply(testCandidate())
	if e.Package != "second pkg" {
		t.Errorf("Package = %q, want the later rule's value", e.Package)
	}
	if e.Dir != "/dl/first" {
		t.Errorf("Dir = %q, want the earlier rule's value to survive", e.Dir)
	}
	if e.Priority == nil || *e.Priority != 1 {
		t.Errorf("Priority = %v, want the earlier rule's value to survive", e.Priority)
	}
	if e.Chunks == nil || *e.Chunks != 2 {
		t.Errorf("Chunks = %v, want 2", e.Chunks)
	}
	want := []string{"first", "second"}
	if len(e.Matched) != 2 || e.Matched[0] != want[0] || e.Matched[1] != want[1] {
		t.Errorf("Matched = %v, want %v", e.Matched, want)
	}
}

func TestApplyStopAfterMatch(t *testing.T) {
	set := Set{StopAfterMatch: true, Rules: []Rule{
		{Name: "first", Action: Action{PackageName: "first pkg"}},
		{Name: "second", Action: Action{PackageName: "second pkg", DownloadDir: "/dl/second"}},
	}}
	m, problems := Compile(set)
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	e := m.Apply(testCandidate())
	if e.Package != "first pkg" || e.Dir != "" {
		t.Errorf("Apply = %+v, want only the first rule applied", e)
	}
	if len(e.Matched) != 1 {
		t.Errorf("Matched = %v, want one rule", e.Matched)
	}
}

// TestApplyDoesNotAliasRuleValues: writing through the Effect must not change
// the compiled rule for later links.
func TestApplyDoesNotAliasRuleValues(t *testing.T) {
	prio, chunks, extract := 2, 8, true
	m, problems := Compile(Set{Rules: []Rule{
		{Name: "r", Action: Action{Priority: &prio, Chunks: &chunks, AutoExtract: &extract}},
	}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	first := m.Apply(testCandidate())
	*first.Priority = -2
	*first.Chunks = 1
	*first.AutoExtract = false

	second := m.Apply(testCandidate())
	if *second.Priority != 2 || *second.Chunks != 8 || !*second.AutoExtract {
		t.Errorf("the rule was rewritten through the effect: priority %d, chunks %d, extract %v",
			*second.Priority, *second.Chunks, *second.AutoExtract)
	}
	if prio != 2 || chunks != 8 || !extract {
		t.Errorf("the caller's own values were rewritten: %d, %d, %v", prio, chunks, extract)
	}
}

// TestCheckAlwaysExplainsARejection: however sparse the rule, a rejected link
// comes back with a rule name and a reason. The default reason carries a code,
// so an interface can word it in its own language; a reason somebody wrote
// carries none.
func TestCheckAlwaysExplainsARejection(t *testing.T) {
	cases := []struct {
		name       string
		rule       Rule
		wantRule   string
		wantReason string
		wantCode   string
	}{
		{
			name:       "reason given",
			rule:       Rule{Name: "no samples", Action: Action{Reject: true, Reason: "samples are noise"}},
			wantRule:   "no samples",
			wantReason: "samples are noise",
		},
		{
			name:       "no reason given",
			rule:       Rule{Name: "no samples", Action: Action{Reject: true}},
			wantRule:   "no samples",
			wantReason: `rejected by link filter rule "no samples"`,
			wantCode:   CodeFilterRule,
		},
		{
			// An unnamed rule is named by its position.
			name:       "no name given",
			rule:       Rule{Action: Action{Reject: true}},
			wantRule:   "rule 1",
			wantReason: `rejected by link filter rule "rule 1"`,
			wantCode:   CodeFilterRule,
		},
		{
			name:       "reason is whitespace",
			rule:       Rule{Name: "x", Action: Action{Reject: true, Reason: "   "}},
			wantRule:   "x",
			wantReason: `rejected by link filter rule "x"`,
			wantCode:   CodeFilterRule,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, problems := Compile(Set{Rules: []Rule{c.rule}})
			if len(problems) != 0 {
				t.Fatalf("Compile: %v", problems)
			}
			v := m.Check(testCandidate())
			if !v.Rejected {
				t.Fatalf("Check did not reject")
			}
			if v.Rule != c.wantRule {
				t.Errorf("Rule = %q, want %q", v.Rule, c.wantRule)
			}
			if v.Reason != c.wantReason {
				t.Errorf("Reason = %q, want %q", v.Reason, c.wantReason)
			}
			if v.Code != c.wantCode {
				t.Errorf("Code = %q, want %q", v.Code, c.wantCode)
			}
			if c.wantCode != "" && v.Params["rule"] != c.wantRule {
				t.Errorf("Params = %v, want the rule %q", v.Params, c.wantRule)
			}
		})
	}
}

// TestCheckOrdering: with the stop flag on, an accept above a broad reject
// protects the link; with it off, the reject wins.
func TestCheckOrdering(t *testing.T) {
	rules := []Rule{
		{Name: "keep mkv", Conditions: []Condition{{Field: FieldFiletype, Op: OpEquals, Value: "mkv"}}},
		{Name: "drop everything", Action: Action{Reject: true, Reason: "not on the list"}},
	}
	stop, problems := Compile(Set{StopAfterMatch: true, Rules: rules})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	if v := stop.Check(testCandidate()); v.Rejected || v.Rule != "keep mkv" {
		t.Errorf("Check = %+v, want an accept naming \"keep mkv\"", v)
	}
	// A link the accept does not cover still hits the blanket reject.
	other := testCandidate()
	other.Filename = "The.Show.S01E02.1080p.rar"
	other.Filetype = ""
	if v := stop.Check(other); !v.Rejected || v.Rule != "drop everything" {
		t.Errorf("Check = %+v, want the blanket reject", v)
	}

	run, problems := Compile(Set{Rules: rules})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	if v := run.Check(testCandidate()); !v.Rejected || v.Rule != "drop everything" {
		t.Errorf("Check = %+v, want the reject to win when evaluation does not stop", v)
	}
}

func TestCheckAcceptsWhatNoRuleMatched(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{
		{Name: "no samples", Conditions: []Condition{{Field: FieldFilename, Op: OpContains, Value: "sample"}}, Action: Action{Reject: true}},
	}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	v := m.Check(testCandidate())
	if v.Rejected || v.Rule != "" || v.Reason != "" {
		t.Errorf("Check = %+v, want a plain accept", v)
	}
}

func TestProblemNamesTheRule(t *testing.T) {
	_, problems := Compile(Set{Rules: []Rule{
		{Name: "ok"},
		{Name: "bad regex", Conditions: []Condition{{Field: FieldURL, Op: OpMatches, Value: "("}}},
	}})
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want 1", problems)
	}
	p := problems[0]
	if p.Index != 1 || p.Rule != "bad regex" {
		t.Errorf("problem = %+v, want index 1 and the rule's name", p)
	}
	if !strings.Contains(p.Error(), "bad regex") || !strings.Contains(p.Error(), "condition 1") {
		t.Errorf("Error() = %q, want the rule and the condition in it", p.Error())
	}
}

// TestCandidateDerivesWhatTheCallerOmits: a caller with only a URL and a name
// can still be matched on hoster and extension.
func TestCandidateDerivesWhatTheCallerOmits(t *testing.T) {
	cases := []struct {
		name             string
		in               Candidate
		hoster, filetype string
	}{
		{"from url and name", Candidate{URL: "https://WWW.Example.ORG/a/b.mkv", Filename: "b.mkv"}, "example.org", "mkv"},
		{"explicit values win", Candidate{URL: "https://example.org/a", Filename: "b.mkv", Hoster: "cdn.example.org", Filetype: "iso"}, "cdn.example.org", "iso"},
		{"no extension", Candidate{URL: "https://example.org/a", Filename: "README"}, "example.org", ""},
		// A magnet link has no host, so the raw string is used.
		{"magnet keeps the raw link", Candidate{URL: "magnet:?xt=urn:btih:abc"}, "magnet:?xt=urn:btih:abc", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.in.filled()
			if got.Hoster != c.hoster {
				t.Errorf("Hoster = %q, want %q", got.Hoster, c.hoster)
			}
			if got.Filetype != c.filetype {
				t.Errorf("Filetype = %q, want %q", got.Filetype, c.filetype)
			}
		})
	}
}

// TestPatternIsCompiledOnce: a regexp rebuilt per link would hang the server on
// a large paste. Allocations show it from outside, since regexp.Compile
// allocates dozens of objects and matching a compiled pattern none.
func TestPatternIsCompiledOnce(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{{
		Name:       "big pattern",
		Conditions: []Condition{{Field: FieldFilename, Op: OpMatches, Value: `(?i)^(the|a)\.[a-z.]+\.s\d\d(e\d\d)+\.(720|1080|2160)p\.(web|bluray)`}},
		Action:     Action{Reject: true},
	}}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	// A candidate that does not match, so no rejection message is built.
	c := Candidate{Filename: "unrelated.file.txt", Hoster: "example.org", Filetype: "txt"}
	if v := m.Check(c); v.Rejected {
		t.Fatalf("the probe candidate matched: %+v", v)
	}
	if n := testing.AllocsPerRun(100, func() { m.Check(c) }); n > 4 {
		t.Errorf("Check allocates %v objects per link, which is a pattern being rebuilt per link rather than at compile time", n)
	}
}

// TestCompiledRuleDoesNotFollowTheCallersSet: the optional action values arrive
// as pointers, and editing the settings in place must not change a compiled
// rule.
func TestCompiledRuleDoesNotFollowTheCallersSet(t *testing.T) {
	prio, chunks, extract := 2, 8, true
	m, problems := Compile(Set{Rules: []Rule{
		{Name: "r", Action: Action{Priority: &prio, Chunks: &chunks, AutoExtract: &extract}},
	}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	prio, chunks, extract = -2, 1, false

	e := m.Apply(testCandidate())
	if *e.Priority != 2 || *e.Chunks != 8 || !*e.AutoExtract {
		t.Errorf("the compiled rule followed the caller's edit: priority %d, chunks %d, extract %v",
			*e.Priority, *e.Chunks, *e.AutoExtract)
	}
}

// TestMatcherIsSafeForConcurrentUse exercises the shared append counter from
// several goroutines. The runtime throws on a concurrent map write even
// without the race detector, so this catches a dropped lock without cgo.
func TestMatcherIsSafeForConcurrentUse(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{
		{Name: "pack", Conditions: []Condition{{Field: FieldFiletype, Op: OpEquals, Value: "mkv"}}, Action: Action{PackageName: "<jd:hoster><jd:append>"}},
		{Name: "drop", Conditions: []Condition{{Field: FieldFilename, Op: OpMatches, Value: `(?i)sample`}}, Action: Action{Reject: true}},
	}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := testCandidate()
			c.Package = "pkg" + strconv.Itoa(i)
			for range 250 {
				m.Apply(c)
				m.Check(c)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 250 {
			m.ResetAppend()
		}
	}()
	wg.Wait()
}

// TestApplyFilenameIsOneSegment: a rename carrying a separator would lead out
// of the folder the caller picked.
func TestApplyFilenameIsOneSegment(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{
		{Name: "rename", Action: Action{Filename: `../../etc/<jd:orgfilename>`}},
	}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	got := m.Apply(testCandidate()).Filename
	if strings.ContainsAny(got, `/\`) {
		t.Errorf("Filename = %q, which is a path and not a name", got)
	}
	if !strings.Contains(got, "The.Show") {
		t.Errorf("Filename = %q, want the expanded name still in it", got)
	}
}

func TestUnterminatedPlaceholder(t *testing.T) {
	cases := map[string]bool{
		"":                                 false,
		"/downloads":                       false,
		"/downloads/<jd:packagename>":      false,
		"/downloads/<jd:packagename>/<x>":  false,
		"/downloads/<jd:packagename":       true,
		"/dl/<jd:packagename>/<jd:hoster":  true,
		"/dl/<JD:PackageName>/<JD:Hoster":  true,
		"/dl/<jd:hoster>/<jd:packagename>": false,
	}
	for in, want := range cases {
		if got := unterminated(in); got != want {
			t.Errorf("unterminated(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestARuleCanNameWhereTheUnpackedFilesGo keeps ExtractDir apart from
// DownloadDir, where the archive is fetched to.
func TestARuleCanNameWhereTheUnpackedFilesGo(t *testing.T) {
	m, problems := Compile(Set{Rules: []Rule{{
		Name: "series",
		Conditions: []Condition{
			{Field: FieldFilename, Op: OpMatches, Value: `^(.+)\.S(\d\d)E\d\d`},
		},
		Action: Action{
			DownloadDir: "/downloads/<jd:packagename>",
			ExtractDir:  "/serien/<jd:match:filename:1>/Staffel <jd:match:filename:2>",
		},
	}}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	e := m.Apply(testCandidate())
	if want := "/serien/The.Show/Staffel 01"; e.ExtractDir != want {
		t.Errorf("ExtractDir = %q, want %q", e.ExtractDir, want)
	}
	if want := "/downloads/The Show"; e.Dir != want {
		t.Errorf("Dir = %q, want %q; the two folders must not be reading one template", e.Dir, want)
	}
}

// TestTheUnpackFolderIsValidatedLikeEveryOtherTemplate: a field left out of
// templates() would let a missing capture group through into the folder name.
func TestTheUnpackFolderIsValidatedLikeEveryOtherTemplate(t *testing.T) {
	_, problems := Compile(Set{Rules: []Rule{{
		Name:   "broken",
		Action: Action{ExtractDir: "/serien/<jd:match:hoster:1>"},
	}}})
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want the unpack folder refused", problems)
	}
	if !strings.Contains(problems[0].Message, "unpack folder") {
		t.Errorf("the problem reads %q, want the box the user has to fix named", problems[0].Message)
	}

	_, problems = Compile(Set{Rules: []Rule{{
		Name:   "unclosed",
		Action: Action{ExtractDir: "/serien/<jd:packagename"},
	}}})
	if len(problems) != 1 || !strings.Contains(problems[0].Message, "unpack folder") {
		t.Fatalf("problems = %v, want the unterminated placeholder caught in the unpack folder", problems)
	}
}

func TestAnEmptyUnpackFolderLeavesAnEarlierOneStanding(t *testing.T) {
	prio := 2
	m, problems := Compile(Set{Rules: []Rule{
		{Name: "folder", Action: Action{ExtractDir: "/serien/<jd:packagename>"}},
		{Name: "priority", Action: Action{Priority: &prio}},
	}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	if got := m.Apply(testCandidate()).ExtractDir; got != "/serien/The Show" {
		t.Errorf("ExtractDir = %q; a later rule with nothing to say cleared it", got)
	}
}

// A rule can add a link switched off, which is how a rule for recovery files
// keeps them in the list without fetching them.
func TestApplySwitchesTheLinkOff(t *testing.T) {
	off := false
	m, problems := Compile(Set{Rules: []Rule{{
		Name:       "no par2",
		Conditions: []Condition{{Field: FieldFiletype, Op: OpMatches, Value: "(?i)^(?:par|par2)$"}},
		Action:     Action{LinkEnabled: &off},
	}}})
	if len(problems) != 0 {
		t.Fatalf("Compile: %v", problems)
	}
	c := testCandidate()
	c.Filename = "Show.vol03+04.par2"
	e := m.Apply(c)
	if e.LinkEnabled == nil || *e.LinkEnabled {
		t.Fatalf("link enabled = %v, want the rule to switch the link off", e.LinkEnabled)
	}
	*e.LinkEnabled = true
	if again := m.Apply(c); again.LinkEnabled == nil || *again.LinkEnabled {
		t.Error("writing through the effect changed the compiled rule")
	}
	if e := m.Apply(testCandidate()); e.LinkEnabled != nil {
		t.Errorf("a link the rule does not match got link enabled %v", *e.LinkEnabled)
	}
}

func TestGrammarOffersTheLinkSwitch(t *testing.T) {
	for _, a := range Describe().Actions {
		if a.ID == "linkEnabled" {
			if a.Kind != "bool" || a.Flavour != "packagizer" {
				t.Errorf("the linkEnabled action is %+v, want a packagizer bool", a)
			}
			return
		}
	}
	t.Error("the grammar has no linkEnabled action, so the rule editor cannot offer it")
}

// A size of 0 is one not known yet, as for a magnet before its metadata or a
// hoster that did not answer, so no size condition holds for it and a filter
// on small files leaves such a link alone.
func TestASizeConditionDoesNotHoldForASizeNotKnownYet(t *testing.T) {
	unknown := testCandidate()
	unknown.Filesize = 0
	for _, c := range []Condition{
		{Field: FieldFilesize, Op: OpBetween, Max: 50_000_000},
		{Field: FieldFilesize, Op: OpBetween, Min: 1, Max: 50_000_000},
		{Field: FieldFilesize, Op: OpEquals, Value: "0"},
		{Field: FieldFilesize, Op: OpEqualsNot, Value: "1400000000"},
	} {
		m, problems := Compile(Set{Rules: []Rule{{Name: "drop samples", Conditions: []Condition{c}, Action: Action{Reject: true}}}})
		if len(problems) != 0 {
			t.Fatalf("Compile: %v", problems)
		}
		if v := m.Check(unknown); v.Rejected {
			t.Errorf("%s %s %d..%d %q rejected a link whose size is not known yet", c.Field, c.Op, c.Min, c.Max, c.Value)
		}
	}
}

func TestUnterminatedBarePlaceholder(t *testing.T) {
	cases := map[string]bool{
		"/downloads/<packagename":       true,
		"/dl/<packagename>/<source:1":   true,
		"/dl/<Hoster":                   true,
		"/dl/<match:url:1":              true,
		"/dl/<packagename>/<hoster>":    false,
		"/dl/<x":                        false,
		"/dl/a < b":                     false,
		"/dl/<packagename>/<dates":      false,
		"/dl/<jd:packagename>/<hoster>": false,
	}
	for in, want := range cases {
		if got := unterminated(in); got != want {
			t.Errorf("unterminated(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestABareCaptureGroupIsCheckedLikeTheOldOne: a group no pattern provides is
// refused at save time in either spelling, and one that exists resolves.
func TestABareCaptureGroupIsCheckedLikeTheOldOne(t *testing.T) {
	_, probs := Compile(Set{Rules: []Rule{{
		Name:   "no pattern",
		Action: Action{DownloadDir: "/dl/<match:source:1>"},
	}}})
	if len(probs) != 1 || !strings.Contains(probs[0].Message, "capture group 1") {
		t.Errorf("problems = %v, want the missing group named", probs)
	}
	m, probs := Compile(Set{Rules: []Rule{{
		Name:       "season",
		Conditions: []Condition{{Field: FieldFilename, Op: OpMatches, Value: `S([0-9]+)E`}},
		Action:     Action{DownloadDir: "/serien/Staffel <match:filename:1>"},
	}}})
	if len(probs) != 0 {
		t.Fatalf("the rule did not compile: %v", probs)
	}
	if got := m.Apply(testCandidate()).Dir; got != "/serien/Staffel 01" {
		t.Errorf("Dir = %q, want %q", got, "/serien/Staffel 01")
	}
}
