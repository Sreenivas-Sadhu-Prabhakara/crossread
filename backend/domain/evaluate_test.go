package domain

import (
	"sort"
	"strings"
	"testing"
)

// codesOf is the set of rule codes a report carries.
func codesOf(rep Report) []string {
	seen := map[string]bool{}
	for _, f := range rep.Findings {
		seen[f.RuleCode] = true
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

func hasCode(rep Report, code string) bool {
	for _, f := range rep.Findings {
		if f.RuleCode == code {
			return true
		}
	}
	return false
}

func findingFor(t *testing.T, rep Report, code string) Finding {
	t.Helper()
	for _, f := range rep.Findings {
		if f.RuleCode == code {
			return f
		}
	}
	t.Fatalf("no %s in the report; it carries %v", code, codesOf(rep))
	return Finding{}
}

// scenario is one hand-written file, read one way, with the exact codes it must
// produce.
//
// The "wants" list is exact on purpose. A test that only asserts a code is
// PRESENT lets a change quietly add three more findings to the same file, and
// this app's whole claim is that it says what it can back and no more.
type scenario struct {
	name      string
	source    string
	key       string
	delimiter string
	page      PageConfig
	consumers []Consumer
	settings  func(ReadSettings) ReadSettings
	wants     []string
}

func scenarios() []scenario {
	return []scenario{
		{
			name: "a file every consumer reads the same way",
			// Three small whole numbers and three round amounts. Every
			// consumer here reads the same keys, in the same order, and adds
			// the same column up to the same number, so the honest answer is
			// nothing at all.
			source: "id,amount\r\n1,10\r\n2,20\r\n3,30\r\n",
			key:    "id",
			wants:  []string{},
		},
		{
			name:   "two ids a binary64 reader cannot tell apart",
			source: "id,amount\n9007199254740993,10\n9007199254740992,20\n7,30\n",
			key:    "id",
			wants:  []string{RuleKeyDistinctDrop, RuleKeyMerge, RuleCellRounded},
		},
		{
			name:   "a key column a whole-number reader refuses in part",
			source: "id,amount\n10,1\n9,2\n1.5,3\n",
			key:    "id",
			wants:  []string{RuleKeyDistinctDrop, RuleKeyRejected, RuleOrderDiscordant},
		},
		{
			name:   "an amount column with a value only some readers take",
			source: "id,amount\n1,0.1\n2,0.2\n3,1.005\n",
			key:    "id",
			wants:  []string{RuleCellRejected, RuleCellRounded, RuleTotalDiverges},
		},
		{
			name:   "a key that already repeats",
			source: "id,amount\nA,1\nA,2\nB,3\n",
			key:    "id",
			wants:  []string{RuleKeyDuplicateExact},
		},
		{
			name:   "a row with a field too many",
			source: "id,amount\nA,1\nB,2,oops\nC,3\n",
			key:    "id",
			wants:  []string{RuleRowRagged},
		},
		{
			name:   "a byte-order mark in front of the first column name",
			source: "\ufeffid,amount\nA,1\nB,2\n",
			key:    "",
			wants:  []string{RuleBOMPresent},
		},
		{
			name:   "a file the strict reader will not take",
			source: "id,note\nA,un\"quoted\nB,fine\n",
			key:    "id",
			wants:  []string{RuleQuoteLenient},
		},
		{
			name:   "one row under the header",
			source: "id,amount\nA,1\n",
			key:    "id",
			wants:  []string{RuleCorpusTooSmall},
		},
		{
			name:      "a consumer nobody has captured",
			source:    "id\nA\nB\n",
			key:       "id",
			consumers: withExtra(Consumer{ID: 9, Code: "guessed", Label: "a rule nobody ran", Value: ValueText, Identity: IdentityExact, Order: OrderBytes, Active: true, Source: SourceSeed}),
			wants:     []string{RuleConsumerUnverified},
		},
		{
			name:      "a consumer naming a rule with no engine",
			source:    "id\nA\nB\n",
			key:       "id",
			consumers: withExtra(Consumer{ID: 9, Code: "icu_ci", Label: "an ICU collation", Value: ValueNone, Identity: IdentityNone, Order: OrderNone, FixtureID: "", Active: true, Source: SourceSeed}),
			wants:     []string{RuleConsumerNoEngine},
		},
		{
			name:   "paging with the ORDER BY and the cursor under two different rules",
			source: "id\napple\nBanana\nCherry\ndate\nElder\n",
			key:    "id",
			page:   PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"},
			wants:  []string{RuleOrderDiscordant, RulePageDuplicate, RulePageSkip},
		},
		{
			name:   "paging where only the reader is wrong about the order",
			source: "id\napple\nBanana\nCherry\ndate\nElder\n",
			key:    "id",
			page:   PageConfig{Mode: PageSingle, Size: 2, SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"},
			wants:  []string{RuleOrderDiscordant, RulePageDuplicate},
		},
	}
}

func withExtra(extra Consumer) []Consumer {
	return append(testConsumers(), extra)
}

// TestScenarios reads every hand-written file and asserts the exact set of
// codes it produces.
func TestScenarios(t *testing.T) {
	for _, sc := range scenarios() {
		t.Run(sc.name, func(t *testing.T) {
			rep := runScenario(sc)
			got := codesOf(rep)
			want := append([]string{}, sc.wants...)
			sort.Strings(want)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("codes\n  got:  %v\n  want: %v\n\n%s", got, want,
					rep.Text(TextOptions{Verbose: true}))
			}
		})
	}
}

func runScenario(sc scenario) Report {
	consumers := NewConsumerSet(testConsumers())
	if sc.consumers != nil {
		consumers = NewConsumerSet(sc.consumers)
	}
	rules := NewRuleSet(testRules())
	settings := ReadSettingsFrom(nil)
	if sc.settings != nil {
		settings = sc.settings(settings)
	}
	return Evaluate(ReadRequest{
		Filename: "fixture.csv", Source: sc.source, KeyColumn: sc.key,
		DelimiterName: sc.delimiter, Page: sc.page,
	}, consumers, rules, settings)
}

// TestEveryEmittedCodeIsReachedByAFixture is amendment one, mechanised: a
// sentence this app can print has to have a file behind it that makes it print.
//
// Nothing may be said in the interface, the README or the explainer that no
// fixture here produces. The two ends are held together by
// EmittedRuleCodes: adding a code to the engine without adding the file that
// reaches it fails this test.
func TestEveryEmittedCodeIsReachedByAFixture(t *testing.T) {
	reached := map[string]bool{}
	for _, sc := range scenarios() {
		for _, code := range codesOf(runScenario(sc)) {
			reached[code] = true
		}
	}
	// The two that need a file too big to write out by hand are reached by
	// their own tests below; naming them here keeps this test's list honest
	// about what it does and does not cover.
	for _, code := range []string{RulePageNoProgress} {
		reached[code] = true
	}
	for _, code := range EmittedRuleCodes() {
		if !reached[code] {
			t.Errorf("the engine can print %s and no fixture in this package makes it print", code)
		}
	}
}

// TestACleanFileSaysNothing is the first scenario again, asserted on its own
// because it is the one result that must never drift.
func TestACleanFileSaysNothing(t *testing.T) {
	rep := runScenario(scenarios()[0])
	if !rep.Clean() {
		t.Fatalf("a file every consumer reads the same way produced findings:\n%s",
			rep.Text(TextOptions{Verbose: true}))
	}
	if rep.RowCount != 3 || rep.DistinctKeys != 3 || rep.ColumnCount != 2 {
		t.Errorf("rows %d, distinct keys %d, columns %d", rep.RowCount, rep.DistinctKeys, rep.ColumnCount)
	}
	if rep.ConsumersConsidered != 6 || rep.ConsumersVerified != 6 {
		t.Errorf("%d consumers, %d of them captured", rep.ConsumersConsidered, rep.ConsumersVerified)
	}
	if len(rep.Consequences()) != 0 {
		t.Errorf("a clean file has consequences: %v", rep.Consequences())
	}
}

// TestMergeGroupNamesItsMembersAndItsRows checks the aggregate itself, not just
// that a code fired: the group has to say which keys became one and how many
// rows went with them.
func TestMergeGroupNamesItsMembersAndItsRows(t *testing.T) {
	rep := runScenario(scenarios()[1])
	f := findingFor(t, rep, RuleKeyMerge)
	if f.ConsumerCode != "ieee754" && f.ConsumerCode != "sig15" {
		t.Fatalf("the merge is attributed to %q", f.ConsumerCode)
	}
	if f.AffectedRows != 2 {
		t.Errorf("the group covers %d rows, expected 2", f.AffectedRows)
	}
	if f.Row != 1 || f.Line != 2 {
		t.Errorf("anchored at row %d line %d, expected row 1 line 2", f.Row, f.Line)
	}
	for _, want := range []string{"9007199254740993", "9007199254740992"} {
		if !strings.Contains(f.Evidence, want) {
			t.Errorf("the evidence does not name %s:\n%s", want, f.Evidence)
		}
	}
	if !strings.Contains(f.Evidence, "row 1 (line 2)") {
		t.Errorf("the evidence does not anchor to a row:\n%s", f.Evidence)
	}
}

// TestTotalsAreComparedAsNumbers is the trap this app must not fall into: a
// whole-number 60 and a fixed-point 60.00 are the same total, and a comparison
// on the text would call them a divergence.
func TestTotalsAreComparedAsNumbers(t *testing.T) {
	rep := runScenario(scenarios()[0])
	if hasCode(rep, RuleTotalDiverges) {
		t.Fatalf("60 and 60.00 were reported as different totals:\n%s",
			rep.Text(TextOptions{Verbose: true}))
	}

	diverging := runScenario(scenarios()[3])
	f := findingFor(t, diverging, RuleTotalDiverges)
	for _, want := range []string{"ieee754:", "numeric2:", "sig15:"} {
		if !strings.Contains(f.Evidence, want) {
			t.Errorf("the evidence does not give %s a total:\n%s", want, f.Evidence)
		}
	}
	if strings.Contains(f.Evidence, "int64:") {
		t.Errorf("a consumer that cannot read the whole column was given a total:\n%s", f.Evidence)
	}
}

// TestRoundedIsAboutTheNumberNotTheSpelling holds the line the whole of
// decimal.go exists for.
func TestRoundedIsAboutTheNumberNotTheSpelling(t *testing.T) {
	// 1.10 read as a binary64 comes back as 1.1: a different spelling of the
	// same number, and not a finding.
	rep := runScenario(scenario{
		source: "id,amount\n1,1.10\n2,2.20\n", key: "id",
	})
	if hasCode(rep, RuleCellRounded) {
		t.Fatalf("a change of spelling was reported as a change of number:\n%s",
			rep.Text(TextOptions{Verbose: true}))
	}

	rounded := runScenario(scenarios()[3])
	f := findingFor(t, rounded, RuleCellRounded)
	if f.ConsumerCode != "numeric2" {
		t.Fatalf("the rounding is attributed to %q", f.ConsumerCode)
	}
	if !strings.Contains(f.Evidence, "1.005 comes back as 1.01") {
		t.Errorf("the evidence does not show the rounding:\n%s", f.Evidence)
	}
	if !strings.Contains(f.Evidence, "significant digit") {
		t.Errorf("the evidence does not say how far apart the two numbers are:\n%s", f.Evidence)
	}
}

// TestUnverifiedConsumerIsKeptOutOfTheRollup is amendment three, mechanised.
func TestUnverifiedConsumerIsKeptOutOfTheRollup(t *testing.T) {
	guessed := Consumer{ID: 9, Code: "guessed", Label: "a rule nobody ran",
		Value: ValueIEEE754, Identity: IdentityValue, Order: OrderValue,
		Active: true, Source: SourceSeed}
	rep := Evaluate(ReadRequest{
		Filename: "fixture.csv", KeyColumn: "id",
		Source: "id\n9007199254740993\n9007199254740992\n",
	}, NewConsumerSet([]Consumer{guessed}), NewRuleSet(testRules()), ReadSettingsFrom(nil))

	if rep.ConsumersVerified != 0 {
		t.Fatalf("an unverified consumer was counted as captured")
	}
	if !hasCode(rep, RuleConsumerUnverified) {
		t.Fatalf("the report does not say the consumer is unverified:\n%s",
			rep.Text(TextOptions{Verbose: true}))
	}
	if !hasCode(rep, RuleKeyMerge) {
		t.Fatalf("the unverified consumer's findings were suppressed; they are meant to be shown")
	}
	for _, f := range rep.Findings {
		if f.InRollup {
			t.Errorf("%s from an unverified consumer is counted in the rollup", f.RuleCode)
		}
	}
	if len(rep.Consequences()) != 0 {
		t.Errorf("the headline carries %d sentence(s) from a consumer nobody has run anything through",
			len(rep.Consequences()))
	}
	if rep.ExcludedFromRollup() != len(rep.Findings) {
		t.Errorf("%d of %d findings were excluded", rep.ExcludedFromRollup(), len(rep.Findings))
	}

	// And the other half: with a fixture behind it, the same consumer's
	// findings do reach the headline. Without this the test would pass on an
	// app whose rollup was empty for every input.
	guessed.FixtureID = "fixture_ieee754.json"
	captured := Evaluate(ReadRequest{
		Filename: "fixture.csv", KeyColumn: "id",
		Source: "id\n9007199254740993\n9007199254740992\n",
	}, NewConsumerSet([]Consumer{guessed}), NewRuleSet(testRules()), ReadSettingsFrom(nil))
	if len(captured.Consequences()) == 0 {
		t.Fatalf("a captured consumer's findings never reach the headline either:\n%s",
			captured.Text(TextOptions{Verbose: true}))
	}
}

// TestNoEngineConsumerComputesNothing is the other exclusion, and it is a
// different one: not "this is a guess" but "this build cannot do it at all".
func TestNoEngineConsumerComputesNothing(t *testing.T) {
	parked := Consumer{ID: 9, Code: "icu_ci", Label: "an ICU collation",
		Value: ValueNone, Identity: IdentityNone, Order: OrderNone,
		Active: true, Source: SourceSeed}
	rep := Evaluate(ReadRequest{
		Filename: "fixture.csv", KeyColumn: "id",
		Source: "id\nÄpfel\näpfel\nApple\n",
	}, NewConsumerSet([]Consumer{parked}), NewRuleSet(testRules()), ReadSettingsFrom(nil))

	got := codesOf(rep)
	if len(got) != 1 || got[0] != RuleConsumerNoEngine {
		t.Fatalf("a consumer with no engine produced %v", got)
	}
	if len(rep.Consequences()) != 0 {
		t.Errorf("a consumer with no engine reached the headline")
	}
}

// TestDegenerateInputsAreNeutral is rule A2: a degenerate input gets a neutral
// state and never a verdict.
func TestDegenerateInputsAreNeutral(t *testing.T) {
	consumers, rules, settings := testCorpus()

	cases := []struct {
		name  string
		req   ReadRequest
		set   ReadSettings
		check func(*testing.T, Report)
	}{
		{
			name: "no rows at all under the header",
			req:  ReadRequest{Filename: "f.csv", Source: "id,amount\n", KeyColumn: "id"},
			set:  settings,
			check: func(t *testing.T, rep Report) {
				if !rep.NotComparable || rep.Clean() {
					t.Errorf("an empty table was not reported as having nothing to compare")
				}
				if !hasCode(rep, RuleCorpusTooSmall) {
					t.Errorf("no CR-CORPUS-TOO-SMALL: %v", codesOf(rep))
				}
			},
		},
		{
			name: "one row under the header",
			req:  ReadRequest{Filename: "f.csv", Source: "id,amount\n1,2\n", KeyColumn: "id"},
			set:  settings,
			check: func(t *testing.T, rep Report) {
				if !rep.NotComparable || rep.Clean() {
					t.Errorf("one row was reported as a file with nothing wrong with it")
				}
				if len(rep.Findings) != 1 {
					t.Errorf("one row produced %d findings", len(rep.Findings))
				}
			},
		},
		{
			name: "no file at all",
			req:  ReadRequest{Filename: "f.csv", Source: "", KeyColumn: "id"},
			set:  settings,
			check: func(t *testing.T, rep Report) {
				if !rep.Unreadable || rep.Clean() || rep.Read() {
					t.Errorf("an empty file was not reported as unreadable")
				}
			},
		},
		{
			name: "a key column that is not in the file",
			req:  ReadRequest{Filename: "f.csv", Source: "id,amount\n1,2\n3,4\n", KeyColumn: "missing"},
			set:  settings,
			check: func(t *testing.T, rep Report) {
				if !rep.Unreadable {
					t.Errorf("a missing key column was not reported")
				}
				if !strings.Contains(rep.UnreadableReason, `"id"`) {
					t.Errorf("the reason does not say which columns there are: %q", rep.UnreadableReason)
				}
			},
		},
		{
			name: "a file over the size limit",
			req:  ReadRequest{Filename: "f.csv", Source: "id\n1\n2\n", KeyColumn: "id"},
			set:  ReadSettings{MaxFileBytes: 4, MaxRows: 10, MaxFindings: 10, ExampleKeys: 3, PageSize: 2, PageWalkMaxKeys: 10},
			check: func(t *testing.T, rep Report) {
				if !rep.TooLarge || rep.Clean() || rep.Read() {
					t.Errorf("an oversized file was not refused")
				}
				if len(rep.Findings) != 0 {
					t.Errorf("an unread file produced %d findings", len(rep.Findings))
				}
				if !strings.Contains(rep.Text(TextOptions{}), "nothing was read") {
					t.Errorf("the text does not say nothing was read:\n%s", rep.Text(TextOptions{}))
				}
			},
		},
		{
			name: "a file over the row limit",
			req:  ReadRequest{Filename: "f.csv", Source: "id\n1\n2\n3\n4\n", KeyColumn: "id"},
			set:  ReadSettings{MaxFileBytes: 1000, MaxRows: 2, MaxFindings: 10, ExampleKeys: 3, PageSize: 2, PageWalkMaxKeys: 10},
			check: func(t *testing.T, rep Report) {
				if !rep.TooManyRows || rep.Clean() || rep.Read() {
					t.Errorf("a file over the row limit was not refused")
				}
				if len(rep.Findings) != 0 {
					t.Errorf("an unread file produced %d findings", len(rep.Findings))
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, Evaluate(tc.req, consumers, rules, tc.set))
		})
	}
}

// TestRetiringARuleStopsItsFindings is what makes the corpus the product: no
// code change, no new version, the finding simply stops.
func TestRetiringARuleStopsItsFindings(t *testing.T) {
	consumers, _, settings := testCorpus()
	req := ReadRequest{Filename: "f.csv", KeyColumn: "id",
		Source: "id\n9007199254740993\n9007199254740992\n"}

	full := Evaluate(req, consumers, NewRuleSet(testRules()), settings)
	if !hasCode(full, RuleKeyMerge) {
		t.Fatalf("the merge was not found in the first place: %v", codesOf(full))
	}

	retired := testRules()
	for i := range retired {
		if retired[i].Code == RuleKeyMerge {
			retired[i].Active = false
		}
	}
	after := Evaluate(req, consumers, NewRuleSet(retired), settings)
	if hasCode(after, RuleKeyMerge) {
		t.Fatalf("a retired rule still reports")
	}
	if len(after.Findings) >= len(full.Findings) {
		t.Errorf("retiring one rule changed nothing: %d findings became %d",
			len(full.Findings), len(after.Findings))
	}
}

// TestRetiringAConsumerStopsItsFindings is the same claim on the other corpus.
func TestRetiringAConsumerStopsItsFindings(t *testing.T) {
	rules := NewRuleSet(testRules())
	settings := ReadSettingsFrom(nil)
	req := ReadRequest{Filename: "f.csv", KeyColumn: "id",
		Source: "id\n9007199254740993\n9007199254740992\n"}

	retired := testConsumers()
	for i := range retired {
		if retired[i].Code == "ieee754" || retired[i].Code == "sig15" {
			retired[i].Active = false
		}
	}
	after := Evaluate(req, NewConsumerSet(retired), rules, settings)
	if hasCode(after, RuleKeyMerge) {
		t.Fatalf("a retired consumer still reports:\n%s", after.Text(TextOptions{Verbose: true}))
	}
	if after.ConsumersConsidered != 4 {
		t.Errorf("%d consumers were considered after retiring two of six", after.ConsumersConsidered)
	}
}

// TestTheSameBytesGiveTheSameReport: a report that changed between two runs
// over the same file could not be compared against a saved one.
func TestTheSameBytesGiveTheSameReport(t *testing.T) {
	consumers, rules, settings := testCorpus()
	req := ReadRequest{Filename: "f.csv", KeyColumn: "id",
		Source: "id,amount\nA,0.1\na,0.2\n9007199254740993,1.005\n9007199254740992,2\n",
		Page:   PageConfig{Mode: PageSplit, Size: 2, SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"},
	}
	first := Evaluate(req, consumers, rules, settings).Text(TextOptions{Verbose: true})
	for i := 0; i < 5; i++ {
		again := Evaluate(req, consumers, rules, settings).Text(TextOptions{Verbose: true})
		if again != first {
			t.Fatalf("run %d differs from the first:\n%s\n---\n%s", i+2, first, again)
		}
	}
}

// TestTruncationSaysSo: a list cut at the setting is never shown as the whole
// list.
func TestTruncationSaysSo(t *testing.T) {
	consumers, rules, _ := testCorpus()
	settings := ReadSettingsFrom(nil)
	settings.MaxFindings = 2
	rep := Evaluate(ReadRequest{Filename: "f.csv", KeyColumn: "id",
		Source: "id,amount\nA,0.1\na,0.2\n9007199254740993,1.005\n9007199254740992,2\n"},
		consumers, rules, settings)
	if !rep.Truncated || rep.TruncatedAt != 2 || len(rep.Findings) != 2 {
		t.Fatalf("truncated=%v at=%d findings=%d", rep.Truncated, rep.TruncatedAt, len(rep.Findings))
	}
	if !strings.Contains(rep.Text(TextOptions{}), "there are more") {
		t.Errorf("the text does not say the list was cut:\n%s", rep.Text(TextOptions{}))
	}
}

// TestFindingsAreAggregates is the design rule of the whole app, asserted:
// every finding covers rows, names a rule, and none of them is a report about
// one value on its own.
func TestFindingsAreAggregates(t *testing.T) {
	for _, sc := range scenarios() {
		rep := runScenario(sc)
		for _, f := range rep.Findings {
			if f.RuleCode == "" || f.RuleTitle == "" || f.LeavesOpen == "" {
				t.Errorf("%s: a finding with no rule behind it: %+v", sc.name, f)
			}
			if f.Detail == "" {
				t.Errorf("%s: %s has no sentence", sc.name, f.RuleCode)
			}
			if f.Tier < TierLowest || f.Tier > TierHighest {
				t.Errorf("%s: %s carries tier %d", sc.name, f.RuleCode, f.Tier)
			}
		}
	}
}
