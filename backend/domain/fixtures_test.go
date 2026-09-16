package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// The golden files behind the shipped consumers.
//
// Each one was written by scripts/capture_fixtures.sh, which ran the consumer's
// stated reading rule through a SECOND engine already on the machine -- python3
// for the numeric rules, the sqlite3 shell for the collations -- and recorded
// only what the two engines agreed on. This file replays every case on every
// test run.
//
// The two halves of a case are not the same claim, and the tests below keep
// them apart:
//
//	out    is this build's own spelling. Pinning it stops the spelling changing
//	       without anyone noticing.
//	cross  is the other engine's spelling of the same number, and it is
//	       compared as a NUMBER. That comparison is the independent one: it
//	       fails if this build starts reading a cell as a different value from
//	       the engine the rule was captured against.
type valueFixture struct {
	Consumer    string   `json:"consumer"`
	ValueRegime string   `json:"valueRegime"`
	Rule        string   `json:"rule"`
	CapturedBy  []string `json:"capturedBy"`
	CapturedHow string   `json:"capturedHow"`
	NotCaptured string   `json:"notCapturedFrom"`
	Cases       []struct {
		In     string `json:"in"`
		Out    string `json:"out"`
		OK     bool   `json:"ok"`
		Cross  string `json:"cross"`
		Reason string `json:"reason"`
	} `json:"cases"`
}

type collationFixture struct {
	Consumer       string   `json:"consumer"`
	IdentityRegime string   `json:"identityRegime"`
	OrderRegime    string   `json:"orderRegime"`
	Rule           string   `json:"rule"`
	CapturedBy     []string `json:"capturedBy"`
	Equalities     []struct {
		A    string `json:"a"`
		B    string `json:"b"`
		Same bool   `json:"same"`
	} `json:"equalities"`
	Order []string `json:"order"`
}

func fixturePaths(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("testdata/fixture_*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures under testdata/: %v", err)
	}
	sort.Strings(paths)
	return paths
}

func readFixture(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

// TestValueFixturesReplay reads every case in every numeric fixture back
// through this build's engine.
func TestValueFixturesReplay(t *testing.T) {
	seen := 0
	for _, path := range fixturePaths(t) {
		var f valueFixture
		readFixture(t, path, &f)
		if f.ValueRegime == "" {
			continue
		}
		if len(f.CapturedBy) < 2 {
			t.Errorf("%s: a fixture has to record which engines produced it, and it names %d",
				path, len(f.CapturedBy))
		}
		if len(f.Cases) == 0 {
			t.Fatalf("%s: carries no cases, so replaying it proves nothing", path)
		}
		regime := ValueRegime(f.ValueRegime)
		for _, c := range f.Cases {
			seen++
			got := ReadCell(regime, c.In)
			if got.Ok != c.OK {
				t.Errorf("%s: %q — the fixture says ok=%v and this build says ok=%v (%s)",
					path, c.In, c.OK, got.Ok, got.Reason)
				continue
			}
			if !c.OK {
				if got.Reason == "" {
					t.Errorf("%s: %q was refused with no reason", path, c.In)
				}
				continue
			}
			if got.Canonical != c.Out {
				t.Errorf("%s: %q — the fixture spells it %q and this build spells it %q",
					path, c.In, c.Out, got.Canonical)
			}
			mine, okMine := parseDecimal(got.Canonical)
			theirs, okTheirs := parseDecimal(c.Cross)
			if !okMine || !okTheirs {
				t.Errorf("%s: %q — one of %q (this build) and %q (the other engine) is not a numeral",
					path, c.In, got.Canonical, c.Cross)
				continue
			}
			if !mine.equal(theirs) {
				t.Errorf("%s: %q — this build reads it as %s and the engine it was captured "+
					"against reads it as %s", path, c.In, mine.plain(), theirs.plain())
			}
		}
	}
	if seen < 60 {
		t.Fatalf("only %d captured cases were replayed, which is too few to stand behind six consumers", seen)
	}
	t.Logf("replayed %d captured cases", seen)
}

// TestCollationFixturesReplay holds this build's two text rules against what
// sqlite3 actually did with the same keys.
func TestCollationFixturesReplay(t *testing.T) {
	found := 0
	for _, path := range fixturePaths(t) {
		var f collationFixture
		readFixture(t, path, &f)
		if f.IdentityRegime == "" {
			continue
		}
		found++
		rule := IdentityRegime(f.IdentityRegime)
		for _, e := range f.Equalities {
			ia, okA := Identity(rule, ReadCell(ValueText, e.A))
			ib, okB := Identity(rule, ReadCell(ValueText, e.B))
			same := okA && okB && ia == ib
			if same != e.Same {
				t.Errorf("%s: sqlite3 says %q and %q are the same key: %v; this build says %v",
					path, e.A, e.B, e.Same, same)
			}
		}
		if len(f.Order) == 0 {
			t.Fatalf("%s: carries no captured ordering", path)
		}
		got := SortKeysUnder(OrderRegime(f.OrderRegime), append([]string{}, f.Order...))
		for i := range got {
			if got[i] != f.Order[i] {
				t.Fatalf("%s: sqlite3 ordered the keys %v; this build orders them %v",
					path, f.Order, got)
			}
		}
	}
	if found != 2 {
		t.Fatalf("expected two collation fixtures, found %d", found)
	}
}

// TestASCIIFoldStopsAtASCII is the limit the captured fixture proves, stated as
// its own test so that a folder quietly grown to handle more cannot pass.
func TestASCIIFoldStopsAtASCII(t *testing.T) {
	same := func(a, b string) bool {
		ia, _ := Identity(IdentityASCIIFold, ReadCell(ValueText, a))
		ib, _ := Identity(IdentityASCIIFold, ReadCell(ValueText, b))
		return ia == ib
	}
	if !same("STRASSE", "strasse") {
		t.Error("ASCII letters must fold")
	}
	if same("Ä", "ä") {
		t.Error("this rule is ASCII-only, and a fold that reached further would be a different collation")
	}
	if same("ß", "ss") {
		t.Error("this rule folds case, not spelling")
	}
}
