package domain

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Tier is how much a divergence costs the reader, on a four-way axis this app
// defines and can settle from the file alone.
//
// The axis is deliberately NOT "how badly some named product breaks". That
// would be a claim about software this app cannot see, cannot run offline, and
// which changes under it without notice. What two stated reading rules do to
// one file, on the other hand, is computable, repeatable and the same next
// year.
type Tier int

const (
	// TierRows is a divergence that changes which rows exist: a key that
	// disappears into another one, a row a page never serves, a row a consumer
	// refuses outright.
	TierRows Tier = 1
	// TierValues is a divergence that changes a value while every row survives.
	TierValues Tier = 2
	// TierOrder is a divergence in order alone: same rows, same values, a
	// different sequence.
	TierOrder Tier = 3
	// TierFile is a fact about the file itself, or about the corpus a run was
	// given, rather than a disagreement between two ways of reading it.
	TierFile Tier = 4
)

// TierLowest and TierHighest bound the axis. The database column is not
// constrained to this range on purpose: the range is a semantic rule, and a
// semantic rule belongs where it can be answered with a message naming the
// field rather than as a driver error. Tier.Known is that answer.
const (
	TierLowest  = 1
	TierHighest = 4
)

// Known reports whether t is one of the four tiers this app defines.
func (t Tier) Known() bool { return t >= TierLowest && t <= TierHighest }

// Phrase is the tier in words, with its verb agreed to a count of findings, so
// that a summary line reads as English rather than as a template. A tier outside
// the four says so rather than rendering as a number the reader has no way to
// interpret.
func (t Tier) Phrase(n int) string {
	switch t {
	case TierRows:
		return verb(n, "changes which rows exist", "change which rows exist")
	case TierValues:
		return verb(n, "changes a value and loses no row", "change a value and lose no row")
	case TierOrder:
		return verb(n, "changes only the order", "change only the order")
	case TierFile:
		return verb(n, "is about the file itself, not about a disagreement",
			"are about the file itself, not about a disagreement")
	default:
		return verb(n, "sits at a severity outside the four-way scale",
			"sit at a severity outside the four-way scale")
	}
}

// Label is the tier in words for one finding, which is how a screen showing one
// rule renders it.
func (t Tier) Label() string { return t.Phrase(1) }

// Short is the one-word form used in the command line's left column.
func (t Tier) Short() string {
	switch t {
	case TierRows:
		return "rows"
	case TierValues:
		return "value"
	case TierOrder:
		return "order"
	case TierFile:
		return "file"
	default:
		return "other"
	}
}

// The rule codes this engine can produce.
//
// Every one of them is a row in the corpus, and a code with no active row
// reports nothing. The list here is what the ENGINE knows how to notice; the
// corpus is what the app is willing to say. TestEveryEmittedCodeIsInTheCorpus
// holds the two together, and TestEveryEmittedCodeHasAFixture makes sure none
// of them is a sentence with nothing behind it.
const (
	// RuleKeyMerge: two or more byte-distinct keys become one under a
	// consumer's identity rule.
	RuleKeyMerge = "CR-KEY-MERGE"
	// RuleKeyDistinctDrop: the number of distinct keys falls under a consumer.
	RuleKeyDistinctDrop = "CR-KEY-DISTINCT-DROP"
	// RuleKeyRejected: key cells a consumer cannot read at all, so the rows
	// carrying them never arrive.
	RuleKeyRejected = "CR-KEY-REJECTED"
	// RulePageSkip: a keyset page walk never serves some keys.
	RulePageSkip = "CR-PAGE-SKIP"
	// RulePageDuplicate: a keyset page walk serves some keys more than once.
	RulePageDuplicate = "CR-PAGE-DUPLICATE"
	// RulePageNoProgress: the page walk does not finish.
	RulePageNoProgress = "CR-PAGE-NO-PROGRESS"
	// RuleCellRounded: a consumer writes some cells back out as a different
	// number from the one in the file.
	RuleCellRounded = "CR-CELL-ROUNDED"
	// RuleCellRejected: a consumer cannot read some cells outside the key
	// column.
	RuleCellRejected = "CR-CELL-REJECTED"
	// RuleTotalDiverges: a column's total is not the same figure for every
	// consumer that could add it up.
	RuleTotalDiverges = "CR-TOTAL-DIVERGES"
	// RuleOrderDiscordant: two consumers put the same keys in a different
	// order.
	RuleOrderDiscordant = "CR-ORDER-DISCORDANT"
	// RuleKeyDuplicateExact: the file repeats a key byte for byte, before any
	// consumer has read it.
	RuleKeyDuplicateExact = "CR-KEY-DUPLICATE-EXACT"
	// RuleRowRagged: a row carries a different number of fields from the
	// header.
	RuleRowRagged = "CR-ROW-RAGGED"
	// RuleBOMPresent: a byte-order mark sits in front of the first column name.
	RuleBOMPresent = "CR-BOM-PRESENT"
	// RuleQuoteLenient: the strict reader refused the file and the lenient one
	// was used instead, so two readers can disagree about the table itself.
	RuleQuoteLenient = "CR-QUOTE-LENIENT"
	// RuleConsumerUnverified: an enabled consumer has no captured fixture, so
	// its findings are kept out of the rollup.
	RuleConsumerUnverified = "CR-CONSUMER-UNVERIFIED"
	// RuleConsumerNoEngine: an enabled consumer names a regime this build has
	// no engine for, so nothing was computed for it.
	RuleConsumerNoEngine = "CR-CONSUMER-NO-ENGINE"
	// RuleCorpusTooSmall: fewer than two data rows, so there is no corpus to
	// aggregate over and no comparison to make.
	RuleCorpusTooSmall = "CR-CORPUS-TOO-SMALL"
)

// EmittedRuleCodes is every code this engine can produce, in a fixed order.
//
// It exists so the test suite can hold three things together that would
// otherwise drift apart: the codes the engine emits, the rows the corpus
// carries, and the fixtures that prove each sentence is reachable.
func EmittedRuleCodes() []string {
	return []string{
		RuleKeyMerge,
		RuleKeyDistinctDrop,
		RuleKeyRejected,
		RulePageSkip,
		RulePageDuplicate,
		RulePageNoProgress,
		RuleCellRounded,
		RuleCellRejected,
		RuleTotalDiverges,
		RuleOrderDiscordant,
		RuleKeyDuplicateExact,
		RuleRowRagged,
		RuleBOMPresent,
		RuleQuoteLenient,
		RuleConsumerUnverified,
		RuleConsumerNoEngine,
		RuleCorpusTooSmall,
	}
}

// Rule is one row of the divergence corpus: a thing this program is willing to
// say, in plain words, with the boundary of the claim written down beside it.
//
// Every field except Code is editable. A reader who thinks a merge is worth
// less than a skipped row in their shop changes the tier, the row flips to
// source 'user', and no later version of this app overwrites that judgement.
type Rule struct {
	ID int64
	// Code is the stable identifier a finding reports and a script greps for.
	Code string
	// Title is the finding in plain words.
	Title string
	// Tier is the severity on the four-way axis.
	Tier Tier
	// Meaning is what the finding is about, at length.
	Meaning string
	// LeavesOpen is what the finding does NOT settle. Every finding here says
	// two readings differ; none of them says which reading is right, and this
	// is where that boundary is written in the reader's own words.
	LeavesOpen string
	// Active is false for a rule that has been retired. A retired rule produces
	// no findings.
	Active    bool
	Source    Source
	UpdatedAt time.Time
}

// RuleUpdate is an edit to one rule. Every editable field is replaced, so the
// caller sends the whole row back and there is no partial update to reason
// about. Code is not here: a rule's code is its identity.
type RuleUpdate struct {
	Title      string
	Tier       Tier
	Meaning    string
	LeavesOpen string
}

// Field length limits. They are the same numbers db/migrations spells as column
// CHECKs, so a rejection arrives as a 400 naming the field rather than as a
// driver error.
const (
	MaxRuleTitleChars      = 200
	MaxRuleMeaningChars    = 800
	MaxRuleLeavesOpenChars = 600
)

// Validate checks a rule edit.
func (u RuleUpdate) Validate() FieldErrors {
	errs := FieldErrors{}
	// Rune counts, not byte counts: the column constraints use SQL length(),
	// which counts characters.
	if n := utf8.RuneCountInString(strings.TrimSpace(u.Title)); n < 1 || n > MaxRuleTitleChars {
		errs.Add("title", "the finding must be between 1 and 200 characters")
	}
	if !u.Tier.Known() {
		errs.Add("tier", "severity must be 1 (rows change), 2 (a value changes), 3 (the order changes) or 4 (about the file)")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(u.Meaning)); n < 1 || n > MaxRuleMeaningChars {
		errs.Add("meaning", "the explanation must be between 1 and 800 characters")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(u.LeavesOpen)); n < 1 || n > MaxRuleLeavesOpenChars {
		errs.Add("leavesOpen", "what the finding does not settle must be between 1 and 600 characters")
	}
	return errs
}

// RuleSet is the divergence corpus as the engine uses it: rules by code.
//
// The engine can notice a disagreement, but it cannot report it unless the
// corpus carries a rule with that code and that rule is active. That is what
// makes the seeded rows load-bearing rather than documentation: retire a rule in
// the interface and the findings for it stop, on the next run, with no code
// change.
type RuleSet struct {
	byCode map[string]Rule
}

// NewRuleSet indexes the corpus.
func NewRuleSet(rules []Rule) RuleSet {
	byCode := make(map[string]Rule, len(rules))
	for _, r := range rules {
		byCode[r.Code] = r
	}
	return RuleSet{byCode: byCode}
}

// Lookup returns the rule with this code and whether it is there and active.
func (s RuleSet) Lookup(code string) (Rule, bool) {
	r, ok := s.byCode[code]
	if !ok || !r.Active {
		return Rule{}, false
	}
	return r, true
}

// Len is how many rules the set carries, retired ones included.
func (s RuleSet) Len() int { return len(s.byCode) }

// ActiveLen is how many rules are in use.
func (s RuleSet) ActiveLen() int {
	n := 0
	for _, r := range s.byCode {
		if r.Active {
			n++
		}
	}
	return n
}

// Codes lists every code in the set, sorted, retired ones included.
func (s RuleSet) Codes() []string {
	out := make([]string, 0, len(s.byCode))
	for c := range s.byCode {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}
