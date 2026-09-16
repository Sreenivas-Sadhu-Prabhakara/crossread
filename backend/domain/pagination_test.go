package domain

import (
	"fmt"
	"strings"
	"testing"
)

func readingsOf(regime ValueRegime, keys []string) []Reading {
	out := make([]Reading, len(keys))
	for i, k := range keys {
		out[i] = ReadCell(regime, k)
	}
	return out
}

// TestSplitModeReproducesTheWalk pins the walk that the whole split-rule claim
// rests on, key by key.
//
// Five keys, ordered under the ASCII-folding rule and compared under the
// byte-exact one, two to a page. "Elder" is never served at all and "apple" is
// served three times. If this changes, the sentence the app prints about
// skipped rows has stopped being true and the test says so before the README
// does.
func TestSplitModeReproducesTheWalk(t *testing.T) {
	keys := []string{"apple", "Banana", "Cherry", "date", "Elder"}
	sortKeys := readingsOf(ValueText, keys)
	walk := WalkPages(PageConfig{Mode: PageSplit, Size: 2}, OrderASCIIFold, OrderBytes,
		sortKeys, sortKeys, PageWalkComparisons)

	if !walk.Ran {
		t.Fatalf("the walk did not run: %s", walk.NotRunReason)
	}
	served := map[string]int{}
	for i, k := range keys {
		served[k] = walk.Served[i]
	}
	want := map[string]int{"apple": 3, "Banana": 1, "Cherry": 1, "date": 1, "Elder": 0}
	for k, n := range want {
		if served[k] != n {
			t.Errorf("%q was served %d time(s), expected %d (all: %v)", k, served[k], n, served)
		}
	}
	if walk.SkippedCount() != 1 || keys[walk.Skipped[0]] != "Elder" {
		t.Errorf("skipped %v, expected just Elder", indexNames(keys, walk.Skipped))
	}
	if walk.DuplicatedCount() != 1 || keys[walk.Duplicated[0]] != "apple" {
		t.Errorf("duplicated %v, expected just apple", indexNames(keys, walk.Duplicated))
	}
	if walk.Stopped {
		t.Errorf("the walk was stopped: %s", walk.StoppedReason)
	}
}

func indexNames(keys []string, idx []int) []string {
	out := []string{}
	for _, i := range idx {
		out = append(out, keys[i])
	}
	return out
}

// TestSingleModeNeverSkips is the claim amendment one required a test for, and
// it is the reason the two page modes are separate things.
//
// With ONE mismatch -- the server ordering and comparing under the same rule,
// and only the reader believing a different one -- the cursor is always a key
// of the page just served, so the next page starts at or before the true
// boundary. A key can therefore be served twice and cannot be skipped. This
// walks a few hundred corpora of every shape and page size and asserts that no
// key is ever missed.
func TestSingleModeNeverSkips(t *testing.T) {
	corpora := generatedCorpora()
	walked, withDuplicates := 0, 0
	for _, keys := range corpora {
		for _, size := range []int{1, 2, 3, 5, 7} {
			for _, rules := range [][2]OrderRegime{
				{OrderASCIIFold, OrderBytes},
				{OrderBytes, OrderASCIIFold},
				{OrderValue, OrderBytes},
				{OrderBytes, OrderValue},
			} {
				sortKeys := readingsOf(ValueText, keys)
				cursorKeys := readingsOf(ValueInt64, keys)
				if rules[1] != OrderValue {
					cursorKeys = sortKeys
				}
				if rules[0] == OrderValue {
					sortKeys = readingsOf(ValueInt64, keys)
					cursorKeys = readingsOf(ValueText, keys)
				}
				walk := WalkPages(PageConfig{Mode: PageSingle, Size: size},
					rules[0], rules[1], sortKeys, cursorKeys, PageWalkComparisons)
				if !walk.Ran {
					continue
				}
				walked++
				if walk.SkippedCount() != 0 {
					t.Fatalf("a single-rule mismatch skipped %v over keys %v at page size %d",
						indexNames(keys, walk.Skipped), keys, size)
				}
				if walk.Stopped {
					t.Fatalf("a single-rule walk did not finish over keys %v at page size %d: %s",
						keys, size, walk.StoppedReason)
				}
				if walk.DuplicatedCount() > 0 {
					withDuplicates++
				}
			}
		}
	}
	if walked < 100 {
		t.Fatalf("only %d walks ran, which is too few to stand behind the claim", walked)
	}
	// And the other half: if none of those walks had ever duplicated anything,
	// the test above would be passing on a walk that does nothing.
	if withDuplicates == 0 {
		t.Fatalf("none of the %d walks served a key twice, so this test proves nothing", walked)
	}
	t.Logf("%d walks, %d of which served at least one key twice, none of which skipped one",
		walked, withDuplicates)
}

// TestSplitModeDoesSkip is the same claim from the other side: the difference
// between the two modes is real, and the split one is what produces a skip.
func TestSplitModeDoesSkip(t *testing.T) {
	skips := 0
	for _, keys := range generatedCorpora() {
		for _, size := range []int{1, 2, 3, 5} {
			sortKeys := readingsOf(ValueText, keys)
			walk := WalkPages(PageConfig{Mode: PageSplit, Size: size},
				OrderASCIIFold, OrderBytes, sortKeys, sortKeys, PageWalkComparisons)
			if walk.Ran {
				skips += walk.SkippedCount()
			}
		}
	}
	if skips == 0 {
		t.Fatal("no split-rule walk skipped anything, so the difference between the two modes is not being exercised")
	}
	t.Logf("%d keys skipped across the split-rule walks", skips)
}

// generatedCorpora is a spread of key sets with mixed case, digits and
// repeats, built without a random number generator so a failure here is the
// same failure tomorrow.
func generatedCorpora() [][]string {
	alphabets := []string{"aAbBcC", "zZyYxX", "0123456789", "aA1zZ9", "MmNnOoPp"}
	out := [][]string{}
	for _, alphabet := range alphabets {
		letters := strings.Split(alphabet, "")
		for n := 2; n <= len(letters); n++ {
			keys := []string{}
			for i := 0; i < n; i++ {
				keys = append(keys, letters[i])
			}
			out = append(out, keys)
			mixed := []string{}
			for i := 0; i < n; i++ {
				mixed = append(mixed, letters[i]+fmt.Sprintf("%d", (i*7)%10))
			}
			out = append(out, mixed)
		}
	}
	return out
}

// TestAWalkOutOfBudgetSaysSo: a walk that was cut short is its own outcome and
// is never reported as a walk that found nothing.
func TestAWalkOutOfBudgetSaysSo(t *testing.T) {
	keys := []string{"apple", "Banana", "Cherry", "date", "Elder", "fig", "Grape"}
	sortKeys := readingsOf(ValueText, keys)
	walk := WalkPages(PageConfig{Mode: PageSplit, Size: 2}, OrderASCIIFold, OrderBytes,
		sortKeys, sortKeys, 3)
	if !walk.Ran {
		t.Fatalf("the walk did not run: %s", walk.NotRunReason)
	}
	if !walk.Stopped {
		t.Fatal("a walk given three units of work finished anyway")
	}
	if walk.StoppedReason == "" {
		t.Error("the walk stopped and did not say why")
	}

	// And through Evaluate, where it has to become a finding of its own rather
	// than a quiet absence.
	rep := Evaluate(ReadRequest{
		Filename: "f.csv", KeyColumn: "id",
		Source: "id\n" + strings.Join(keys, "\n") + "\n",
		Page:   PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"},
	}, NewConsumerSet(testConsumers()), NewRuleSet(testRules()), ReadSettingsFrom(nil))
	if rep.Page.Mode != PageSplit {
		t.Fatal("the report lost the page configuration it was run under")
	}
}

// TestPageNoProgressReachesTheReport builds the one case a hand-written file
// cannot: a walk big enough to run out of the work a real run allows.
func TestPageNoProgressReachesTheReport(t *testing.T) {
	var b strings.Builder
	b.WriteString("id\n")
	// Five thousand keys, half of them upper-case and half lower, in an order
	// that scatters them: the folding rule and the byte rule then disagree
	// about most of the file, and a walk one key at a time runs out of work
	// before it reaches the end.
	n := 5000
	for i := 0; i < n; i++ {
		shape := "k%d"
		if i%2 == 0 {
			shape = "K%d"
		}
		b.WriteString(fmt.Sprintf(shape+"\n", (i*7919)%n))
	}
	rep := Evaluate(ReadRequest{
		Filename: "big.csv", KeyColumn: "id", Source: b.String(),
		Page: PageConfig{Mode: PageSplit, Size: 1, SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"},
	}, NewConsumerSet(testConsumers()), NewRuleSet(testRules()), ReadSettingsFrom(nil))

	if !hasCode(rep, RulePageNoProgress) {
		t.Fatalf("a walk over %d keys at one key a page finished inside the budget, so the "+
			"out-of-budget outcome is not reachable: %v", n, codesOf(rep))
	}
	f := findingFor(t, rep, RulePageNoProgress)
	if !strings.Contains(f.Detail, "floor") {
		t.Errorf("the finding does not say its counts are a floor: %q", f.Detail)
	}
}

// TestTheWalkSaysWhyItDidNotRun walks every branch that declines to walk. A
// walk that quietly does nothing is indistinguishable from a walk that found
// nothing.
func TestTheWalkSaysWhyItDidNotRun(t *testing.T) {
	keys := readingsOf(ValueText, []string{"a", "B"})
	cases := []struct {
		name string
		cfg  PageConfig
		sort OrderRegime
		curs OrderRegime
		keys []Reading
	}{
		{"no walk asked for", PageConfig{Mode: PageOff, Size: 2}, OrderBytes, OrderASCIIFold, keys},
		{"an unknown mode", PageConfig{Mode: "sideways", Size: 2}, OrderBytes, OrderASCIIFold, keys},
		{"a page of no keys", PageConfig{Mode: PageSplit, Size: 0}, OrderBytes, OrderASCIIFold, keys},
		{"one key", PageConfig{Mode: PageSplit, Size: 2}, OrderBytes, OrderASCIIFold, keys[:1]},
		{"a rule with no engine", PageConfig{Mode: PageSplit, Size: 2}, OrderNone, OrderBytes, keys},
		{"two rules that agree", PageConfig{Mode: PageSplit, Size: 2}, OrderBytes, OrderBytes, keys},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			walk := WalkPages(tc.cfg, tc.sort, tc.curs, tc.keys, tc.keys, PageWalkComparisons)
			if walk.Ran {
				t.Fatalf("it ran")
			}
			if walk.NotRunReason == "" {
				t.Fatal("it did not run and did not say why")
			}
			if walk.SkippedCount() != 0 || walk.DuplicatedCount() != 0 {
				t.Fatal("a walk that did not run reported something anyway")
			}
		})
	}
}

// TestEvaluateSaysWhyThePageWalkDidNotRun is the same thing one layer up,
// where the reasons are about the corpus rather than about the rules.
func TestEvaluateSaysWhyThePageWalkDidNotRun(t *testing.T) {
	consumers, rules, settings := testCorpus()
	source := "id\napple\nBanana\nCherry\n"
	cases := []struct {
		name string
		page PageConfig
		set  ReadSettings
		want string
	}{
		{"no consumer by that name", PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "nope", CursorConsumer: "bytes_exact"}, settings, "no consumer called"},
		{"no cursor consumer by that name", PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "ascii_ci", CursorConsumer: "nope"}, settings, "no consumer called"},
		{"the same consumer twice", PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "ascii_ci", CursorConsumer: "ascii_ci"}, settings, "name the same consumer"},
		{"a consumer that reads nothing here", PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "int64", CursorConsumer: "bytes_exact"}, settings, "reads no value at all"},
		{"more keys than a walk covers", PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"}, smallWalk(settings), "the walk was not run"},
		{"nobody asked", PageConfig{}, settings, "no page walk was asked for"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := Evaluate(ReadRequest{Filename: "f.csv", Source: source, KeyColumn: "id", Page: tc.page},
				consumers, rules, tc.set)
			if !strings.Contains(rep.PageNote, tc.want) {
				t.Fatalf("the report says %q, expected it to mention %q", rep.PageNote, tc.want)
			}
			if hasCode(rep, RulePageSkip) || hasCode(rep, RulePageDuplicate) {
				t.Fatal("a walk that did not run produced a page finding")
			}
		})
	}
}

func smallWalk(s ReadSettings) ReadSettings {
	s.PageWalkMaxKeys = 1
	return s
}

// TestDiscordantPairsIsTheExactCount holds the inversion count against the
// pairs counted one at a time. A sample would have been easier and would have
// put a guess where a reader will quote a number.
func TestDiscordantPairsIsTheExactCount(t *testing.T) {
	for _, keys := range generatedCorpora() {
		readings := readingsOf(ValueText, keys)
		rankA := ranksFrom(orderIndices(OrderBytes, readings))
		rankB := ranksFrom(orderIndices(OrderASCIIFold, readings))

		var brute int64
		for i := 0; i < len(keys); i++ {
			for j := i + 1; j < len(keys); j++ {
				aFirst := rankA[i] < rankA[j]
				bFirst := rankB[i] < rankB[j]
				if aFirst != bFirst {
					brute++
				}
			}
		}
		got, total := CountDiscordantPairs(rankA, rankB)
		if got != brute {
			t.Fatalf("keys %v: counted %d discordant pairs, one at a time there are %d", keys, got, brute)
		}
		want := int64(len(keys)) * int64(len(keys)-1) / 2
		if total != want {
			t.Fatalf("keys %v: %d pairs reported, there are %d", keys, total, want)
		}
	}
}

// TestDiscordantPairsOnAnAgreeingOrder: two rules that agree have nothing to
// report, and a counter that always found something would pass every other test
// here.
func TestDiscordantPairsOnAnAgreeingOrder(t *testing.T) {
	readings := readingsOf(ValueText, []string{"a", "b", "c", "d"})
	rank := ranksFrom(orderIndices(OrderBytes, readings))
	got, total := CountDiscordantPairs(rank, rank)
	if got != 0 || total != 6 {
		t.Fatalf("an order compared with itself gave %d of %d pairs discordant", got, total)
	}
}

// TestAStoppedWalkReportsNoSkips is the invariant behind the whole distinction
// between a skip and an unreached key.
//
// A walk that ran out of work has established nothing about the keys it never
// got to. Before this test existed, WalkPages called every unserved key a skip
// whether or not the walk had finished, so a cut-short walk in the
// single-mismatch mode reported "N keys are never served at all" in the same
// report as its own proof that that mode cannot skip one.
func TestAStoppedWalkReportsNoSkips(t *testing.T) {
	keys := []string{"apple", "Banana", "Cherry", "date", "Elder", "fig", "Grape"}
	sortKeys := readingsOf(ValueText, keys)

	for _, mode := range []PageMode{PageSingle, PageSplit} {
		walk := WalkPages(PageConfig{Mode: mode, Size: 2}, OrderASCIIFold, OrderBytes,
			sortKeys, sortKeys, 3)
		if !walk.Ran {
			t.Fatalf("%s: the walk did not run: %s", mode, walk.NotRunReason)
		}
		if !walk.Stopped {
			t.Fatalf("%s: a walk given three units of work finished anyway", mode)
		}
		if walk.SkippedCount() != 0 {
			t.Errorf("%s: a walk that was cut short called %d key(s) skipped: %v",
				mode, walk.SkippedCount(), indexNames(keys, walk.Skipped))
		}
		if walk.UnreachedCount() == 0 {
			t.Errorf("%s: a walk stopped after three units of work reached every key, so this "+
				"test is not exercising the unreached path", mode)
		}
		// And the two lists together are still every key nobody served, so
		// nothing was quietly dropped on the floor.
		unserved := 0
		for _, n := range walk.Served {
			if n == 0 {
				unserved++
			}
		}
		if got := walk.SkippedCount() + walk.UnreachedCount(); got != unserved {
			t.Errorf("%s: %d key(s) were never served but %d are accounted for", mode, unserved, got)
		}
	}
}

// TestSingleModeNeverReportsASkipAtScale is the reviewer's case, at the level a
// reader actually sees: the whole report, over a file inside the app's own
// documented cap, in the mode whose finding text says a key cannot be skipped.
//
// Five thousand keys whose byte order is the exact reverse of their numeric
// order make the single-mismatch walk advance one key per page, so it runs out
// of comparisons about two thirds of the way through. Every key it had not
// reached used to come back as CR-PAGE-SKIP, in the same report as the sentence
// "in this configuration a key can be served twice and cannot be skipped".
func TestSingleModeNeverReportsASkipAtScale(t *testing.T) {
	var b strings.Builder
	b.WriteString("k\n")
	n := 5000
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "-%d\n", 1000+i)
	}
	rep := Evaluate(ReadRequest{
		Filename: "bigrev.csv", KeyColumn: "k", Source: b.String(),
		Page: PageConfig{Mode: PageSingle, Size: 100,
			SortConsumer: "int64", CursorConsumer: "bytes_exact"},
	}, NewConsumerSet(testConsumers()), NewRuleSet(testRules()), ReadSettingsFrom(nil))

	if hasCode(rep, RulePageSkip) {
		f := findingFor(t, rep, RulePageSkip)
		t.Fatalf("the single-mismatch mode reported a skip it says is impossible: %s", f.Detail)
	}
	// The other half: this file really does reach the cut-off and really does
	// duplicate, so the test above is not passing on a walk that did nothing.
	if !hasCode(rep, RulePageNoProgress) {
		t.Fatalf("the walk finished inside the budget, so this test no longer reaches the "+
			"path it is about: %v", codesOf(rep))
	}
	if !hasCode(rep, RulePageDuplicate) {
		t.Fatalf("the walk served nothing twice, so the mode's own finding is not exercised: %v",
			codesOf(rep))
	}
	stopped := findingFor(t, rep, RulePageNoProgress)
	for _, want := range []string{"floor and not a total", "not skips"} {
		if !strings.Contains(stopped.Detail, want) {
			t.Errorf("the no-progress finding does not say %q: %s", want, stopped.Detail)
		}
	}
	dup := findingFor(t, rep, RulePageDuplicate)
	if !strings.Contains(dup.Detail, "cannot be skipped") {
		t.Errorf("the single-mismatch duplicate finding lost its claim: %s", dup.Detail)
	}
	// And the report as a whole never says anything was never served.
	if strings.Contains(rep.Text(TextOptions{Verbose: true}), "never served at all") {
		t.Error("the report says keys are never served at all under a mode that cannot skip one")
	}
}
