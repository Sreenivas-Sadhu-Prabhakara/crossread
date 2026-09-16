package domain

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// referenceSeedPath is the shipped corpus, read from the tests so that the
// corpus the tests reason about and the corpus the app ships cannot drift
// apart. Nothing in the package itself reads a file.
const referenceSeedPath = "../../db/seed/reference.sql"

// testConsumers is the six shipped consumers, written out here so that the
// tests can build a corpus with no database.
//
// TestTestCorpusMatchesTheShippedSeed holds this list against
// db/seed/reference.sql, so a regime changed in one place and not the other is
// a red rather than a pair of tests quietly agreeing with each other.
func testConsumers() []Consumer {
	return []Consumer{
		{ID: 1, Code: "ascii_ci", Label: "ASCII case-insensitive text", Value: ValueText,
			Identity: IdentityASCIIFold, Order: OrderASCIIFold,
			FixtureID: "fixture_ascii_ci.json", Active: true, Source: SourceSeed},
		{ID: 2, Code: "bytes_exact", Label: "Byte-exact text", Value: ValueText,
			Identity: IdentityExact, Order: OrderBytes,
			FixtureID: "fixture_bytes_exact.json", Active: true, Source: SourceSeed},
		{ID: 3, Code: "ieee754", Label: "IEEE-754 binary64", Value: ValueIEEE754,
			Identity: IdentityValue, Order: OrderValue,
			FixtureID: "fixture_ieee754.json", Active: true, Source: SourceSeed},
		{ID: 4, Code: "int64", Label: "Whole numbers, signed 64-bit", Value: ValueInt64,
			Identity: IdentityValue, Order: OrderValue,
			FixtureID: "fixture_int64.json", Active: true, Source: SourceSeed},
		{ID: 5, Code: "numeric2", Label: "Fixed point, two decimal places", Value: ValueFixed2,
			Identity: IdentityValue, Order: OrderValue,
			FixtureID: "fixture_numeric2.json", Active: true, Source: SourceSeed},
		{ID: 6, Code: "sig15", Label: "Fifteen significant decimal digits", Value: ValueSig15,
			Identity: IdentityValue, Order: OrderValue,
			FixtureID: "fixture_sig15.json", Active: true, Source: SourceSeed},
	}
}

// testRules is one active rule per code the engine can emit, so a test can see
// every finding the engine is able to produce.
func testRules() []Rule {
	out := []Rule{}
	for i, code := range EmittedRuleCodes() {
		out = append(out, Rule{
			ID: int64(i + 1), Code: code, Title: "title for " + code,
			Tier: tierForTest(code), Meaning: "meaning", LeavesOpen: "what " + code + " does not settle",
			Active: true, Source: SourceSeed,
		})
	}
	return out
}

func tierForTest(code string) Tier {
	switch code {
	case RuleKeyMerge, RuleKeyDistinctDrop, RuleKeyRejected,
		RulePageSkip, RulePageDuplicate, RulePageNoProgress:
		return TierRows
	case RuleCellRounded, RuleCellRejected, RuleTotalDiverges:
		return TierValues
	case RuleOrderDiscordant:
		return TierOrder
	}
	return TierFile
}

func testCorpus() (ConsumerSet, RuleSet, ReadSettings) {
	return NewConsumerSet(testConsumers()), NewRuleSet(testRules()), ReadSettingsFrom(nil)
}

var seedConsumerRE = regexp.MustCompile(
	`(?s)INSERT INTO consumer .*?VALUES \(1, '([^']+)', '(?:[^']|'')*', '([^']+)', '([^']+)', '([^']+)',\s*'([^']*)'`)

var seedRuleRE = regexp.MustCompile(`(?s)INSERT INTO divergence_rule .*?VALUES \(1, '([^']+)'`)

func readSeed(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(referenceSeedPath)
	if err != nil {
		t.Fatalf("read %s: %v", referenceSeedPath, err)
	}
	return string(raw)
}

// TestTestCorpusMatchesTheShippedSeed proves the consumers these tests reason
// about are the consumers the app ships, regime for regime.
func TestTestCorpusMatchesTheShippedSeed(t *testing.T) {
	seed := readSeed(t)
	matches := seedConsumerRE.FindAllStringSubmatch(seed, -1)
	if len(matches) == 0 {
		t.Fatalf("no consumer statement could be read out of %s", referenceSeedPath)
	}
	fromSeed := map[string][4]string{}
	for _, m := range matches {
		fromSeed[m[1]] = [4]string{m[2], m[3], m[4], m[5]}
	}
	if len(fromSeed) != len(testConsumers()) {
		t.Fatalf("the seed ships %d consumers and the tests know %d", len(fromSeed), len(testConsumers()))
	}
	for _, c := range testConsumers() {
		got, ok := fromSeed[c.Code]
		if !ok {
			t.Fatalf("the tests know a consumer %q that the seed does not ship", c.Code)
		}
		want := [4]string{string(c.Value), string(c.Identity), string(c.Order), c.FixtureID}
		if got != want {
			t.Errorf("consumer %q: the seed says %v, the tests say %v", c.Code, got, want)
		}
	}
}

// TestEveryEmittedCodeIsInTheShippedCorpus proves the app ships a row for every
// code the engine can produce. A code with no row reports nothing at all, so a
// missing row is a finding that silently stops being made.
func TestEveryEmittedCodeIsInTheShippedCorpus(t *testing.T) {
	seed := readSeed(t)
	shipped := map[string]bool{}
	for _, m := range seedRuleRE.FindAllStringSubmatch(seed, -1) {
		shipped[m[1]] = true
	}
	if len(shipped) == 0 {
		t.Fatalf("no divergence_rule statement could be read out of %s", referenceSeedPath)
	}
	for _, code := range EmittedRuleCodes() {
		if !shipped[code] {
			t.Errorf("the engine can emit %s and db/seed/reference.sql ships no row for it", code)
		}
		delete(shipped, code)
	}
	for code := range shipped {
		t.Errorf("db/seed/reference.sql ships a rule %s that the engine never emits", code)
	}
}

// TestEveryShippedConsumerNamesAFixtureThatExists proves the word "verified" on
// a consumer row is backed by a file, not by the word.
func TestEveryShippedConsumerNamesAFixtureThatExists(t *testing.T) {
	for _, c := range testConsumers() {
		if !c.Verified() {
			t.Errorf("consumer %q ships with no fixture", c.Code)
			continue
		}
		if _, err := os.Stat("testdata/" + c.FixtureID); err != nil {
			t.Errorf("consumer %q names the fixture %q and it is not there: %v", c.Code, c.FixtureID, err)
		}
	}
}

// TestNoShippedConsumerNamesAProduct is the honesty rule of amendment three,
// mechanised. This app has captured no reading from a spreadsheet, a hosted
// warehouse or a database server, so no consumer may wear one of their names.
func TestNoShippedConsumerNamesAProduct(t *testing.T) {
	seed := strings.ToLower(readSeed(t))
	for _, name := range []string{"excel", "google sheets", "bigquery", "snowflake",
		"postgres", "postgresql", "mysql", "oracle", "duckdb", "pandas"} {
		for _, m := range seedConsumerRE.FindAllStringSubmatch(readSeed(t), -1) {
			if strings.Contains(strings.ToLower(m[1]), name) {
				t.Errorf("the consumer code %q names %q, and nothing was captured from it", m[1], name)
			}
		}
		_ = seed
	}
}

// mustDate parses a fixture date and fails the test rather than discarding the
// error, so a typo in a fixture is a red rather than a zero date quietly
// flowing through the assertions.
func mustDate(t *testing.T, s string) Date {
	t.Helper()
	d, err := ParseDate(s)
	if err != nil {
		t.Fatalf("fixture date %q: %v", s, err)
	}
	return d
}
