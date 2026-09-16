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

// TestShippedFixturesMatchTheirFiles is what keeps the shippedFixtures table in
// consumer.go from being a claim nobody checked.
//
// domain reads no files, so the table of "which golden file was captured
// against which reading rule" has to be written out in Go. This test reads every
// golden file on disk and fails if the table names one that is not there, misses
// one that is, or disagrees with a regime the file itself records. A fixture
// records only the regimes it captured -- a numeric fixture its value regime, a
// collation fixture its identity and order regimes -- so only those are compared
// here; the rest of each entry is held by TestEveryReferenceConsumerIsVerified in
// backend/store, which checks it against the corpus the app actually ships.
func TestShippedFixturesMatchTheirFiles(t *testing.T) {
	onDisk := map[string]bool{}
	for _, path := range fixturePaths(t) {
		name := filepath.Base(path)
		onDisk[name] = true

		want, ok := shippedFixtures[name]
		if !ok {
			t.Errorf("testdata carries %s and consumer.go's shippedFixtures does not name it, "+
				"so no consumer can ever be verified against it", name)
			continue
		}
		var f struct {
			ValueRegime    string `json:"valueRegime"`
			IdentityRegime string `json:"identityRegime"`
			OrderRegime    string `json:"orderRegime"`
		}
		readFixture(t, path, &f)
		recorded := 0
		if f.ValueRegime != "" {
			recorded++
			if ValueRegime(f.ValueRegime) != want.Value {
				t.Errorf("%s records valueRegime %q and the table says %q",
					name, f.ValueRegime, want.Value)
			}
		}
		if f.IdentityRegime != "" {
			recorded++
			if IdentityRegime(f.IdentityRegime) != want.Identity {
				t.Errorf("%s records identityRegime %q and the table says %q",
					name, f.IdentityRegime, want.Identity)
			}
		}
		if f.OrderRegime != "" {
			recorded++
			if OrderRegime(f.OrderRegime) != want.Order {
				t.Errorf("%s records orderRegime %q and the table says %q",
					name, f.OrderRegime, want.Order)
			}
		}
		if recorded == 0 {
			t.Errorf("%s records no regime at all, so nothing in it can be checked against the table", name)
		}
	}
	for name := range shippedFixtures {
		if !onDisk[name] {
			t.Errorf("consumer.go's shippedFixtures names %s and there is no such file under "+
				"testdata, so a consumer could be called verified against a file that does not exist", name)
		}
	}
	if len(shippedFixtures) == 0 {
		t.Fatal("no fixture is registered at all, so Verified() can never be true")
	}
}

// TestAnEditedReadingRuleLosesItsCapture is the honesty rule at the point where
// it used to break: a capture stands behind the rule it was captured against and
// behind nothing else.
//
// Before this, Verified() was "the fixture_id field is not empty", which is a
// free-text field the user controls. A user could change all three regimes and
// keep the previous rule's fixture name and capture note, and the interface went
// on printing "Captured with <engines>, replayed on every test run from
// <file>" over a rule nobody ever ran.
func TestAnEditedReadingRuleLosesItsCapture(t *testing.T) {
	base := Consumer{ID: 1, Code: "bytes_exact", Label: "Byte-exact text",
		Value: ValueText, Identity: IdentityExact, Order: OrderBytes,
		FixtureID: "fixture_bytes_exact.json", CapturedBy: "two engines",
		Basis: "the bytes as they stand", Active: true, Source: SourceSeed}
	if !base.Verified() {
		t.Fatal("the shipped row is not verified, so this test starts from the wrong place")
	}
	if base.FixtureMismatch() {
		t.Fatal("the shipped row reports a fixture mismatch")
	}

	for _, tc := range []struct {
		name string
		edit func(*Consumer)
	}{
		{"the value regime changes", func(c *Consumer) { c.Value = ValueIEEE754 }},
		{"the identity regime changes", func(c *Consumer) { c.Identity = IdentityValue }},
		{"the order regime changes", func(c *Consumer) { c.Order = OrderValue }},
		{"the reviewer's edit: all three at once", func(c *Consumer) {
			c.Value, c.Identity, c.Order = ValueIEEE754, IdentityValue, OrderValue
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			tc.edit(&c)
			if c.Verified() {
				t.Errorf("a row reading %s/%s/%s still claims %s stands behind it",
					c.Value, c.Identity, c.Order, c.FixtureID)
			}
			if !c.FixtureMismatch() {
				t.Error("the row does not report that the fixture it names no longer fits")
			}
		})
	}

	// A fixture name nobody ships is not a capture either, however plausible it
	// looks: the name is free text and the user types it.
	invented := base
	invented.FixtureID = "fixture_bytes_exact_v2.json"
	if invented.Verified() {
		t.Error("a fixture name this build does not ship counted as a capture")
	}
	if !invented.FixtureMismatch() {
		t.Error("an invented fixture name is not reported as a mismatch")
	}

	// An empty name is the plain unverified case and is NOT a mismatch: nothing
	// is being claimed, so there is nothing to contradict.
	empty := base
	empty.FixtureID = ""
	if empty.Verified() || empty.FixtureMismatch() {
		t.Error("an empty fixture name is being reported as a mismatch rather than as no claim")
	}

	// And the edit that is allowed: everything a capture does not stand behind
	// can change and the capture survives.
	relabelled := base
	relabelled.Label, relabelled.Basis, relabelled.Source = "my name for it", "my words", SourceUser
	if !relabelled.Verified() {
		t.Error("renaming a consumer threw away a capture that still stands behind its rule")
	}
}
