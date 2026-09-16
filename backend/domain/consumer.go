package domain

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Source records where a row's current values came from. It is the whole of the
// reference-seed merge rule: the seed updates rows that are still 'seed' and
// never touches rows that are 'user', and any write through the app flips a row
// to 'user' permanently.
type Source string

const (
	// SourceSeed marks a row whose values are still the shipped ones. The
	// reference seed may update it.
	SourceSeed Source = "seed"
	// SourceUser marks a row somebody has written to. The reference seed must
	// never touch it again.
	SourceUser Source = "user"
)

// Valid reports whether s is one of the two permitted values.
func (s Source) Valid() bool { return s == SourceSeed || s == SourceUser }

// IsDefault reports whether the row still carries the shipped values. Every
// screen that shows a consumer has to show this, so a reader can tell a regime
// they chose from one that arrived in the box.
func (s Source) IsDefault() bool { return s == SourceSeed }

// ValueRegime says how one cell's text becomes a value, and what that value
// looks like when the consumer writes it back out.
type ValueRegime string

const (
	// ValueText keeps the bytes exactly as they stand. Nothing is parsed and
	// nothing is rewritten.
	ValueText ValueRegime = "text"
	// ValueInt64 reads a whole number into a signed 64-bit integer. A cell that
	// is not a whole number, or that does not fit, is not read at all.
	ValueInt64 ValueRegime = "int64"
	// ValueIEEE754 reads a number into a binary64 floating-point value and
	// writes it back out with the fewest digits that read back as the same
	// value.
	ValueIEEE754 ValueRegime = "ieee754"
	// ValueSig15 reads a number into a binary64 floating-point value and writes
	// it back out to fifteen significant decimal digits.
	ValueSig15 ValueRegime = "sig15"
	// ValueFixed2 reads a number into a fixed-point value with two decimal
	// places, rounding halves away from zero, and refuses anything that needs
	// more than sixteen digits to the left of the point.
	ValueFixed2 ValueRegime = "fixed_2dp"
	// ValueNone is a regime this build carries no engine for. A consumer that
	// names it computes nothing and says so.
	ValueNone ValueRegime = "none"
)

// Known reports whether this build has an engine for the regime.
func (v ValueRegime) Known() bool {
	switch v {
	case ValueText, ValueInt64, ValueIEEE754, ValueSig15, ValueFixed2, ValueNone:
		return true
	}
	return false
}

// Computable reports whether the regime produces readings at all.
func (v ValueRegime) Computable() bool { return v.Known() && v != ValueNone }

// IdentityRegime says when two key cells count as the same key.
type IdentityRegime string

const (
	// IdentityExact is byte-for-byte equality: what a join on a C-collation
	// column does.
	IdentityExact IdentityRegime = "exact"
	// IdentityValue is equality of the value the consumer read. Two cells whose
	// texts differ but whose values are the same are one key.
	IdentityValue IdentityRegime = "value"
	// IdentityASCIIFold folds A-Z to a-z and leaves every other byte alone. It
	// is what SQLite's NOCASE does, and what a good many older collations do.
	IdentityASCIIFold IdentityRegime = "ascii_fold"
	// IdentityNone is an identity rule this build carries no engine for.
	IdentityNone IdentityRegime = "none"
)

// Known reports whether this build has an engine for the rule.
func (i IdentityRegime) Known() bool {
	switch i {
	case IdentityExact, IdentityValue, IdentityASCIIFold, IdentityNone:
		return true
	}
	return false
}

// Computable reports whether the rule groups keys at all.
func (i IdentityRegime) Computable() bool { return i.Known() && i != IdentityNone }

// OrderRegime says how two keys are put in order.
type OrderRegime string

const (
	// OrderBytes compares the raw bytes of the cell.
	OrderBytes OrderRegime = "bytes"
	// OrderASCIIFold compares with A-Z folded to a-z, breaking a tie on the raw
	// bytes so the order is total.
	OrderASCIIFold OrderRegime = "ascii_fold"
	// OrderValue compares the values the consumer read, putting cells it could
	// not read after every cell it could and breaking a tie on the raw bytes.
	OrderValue OrderRegime = "value"
	// OrderNone is an ordering rule this build carries no engine for.
	OrderNone OrderRegime = "none"
)

// Known reports whether this build has an engine for the rule.
func (o OrderRegime) Known() bool {
	switch o {
	case OrderBytes, OrderASCIIFold, OrderValue, OrderNone:
		return true
	}
	return false
}

// Computable reports whether the rule orders keys at all.
func (o OrderRegime) Computable() bool { return o.Known() && o != OrderNone }

// Consumer is one row of the corpus: one way of reading a delimited file, named
// and editable.
//
// The three regimes are three separate questions on purpose. A reader that
// pages through a table by ORDERing on one rule and comparing its cursor under
// another is the configuration that skips rows outright, and a corpus that
// models identity and order as one thing cannot describe it.
type Consumer struct {
	ID int64
	// Code is the stable identifier a finding reports and a script greps for.
	Code string
	// Label is the consumer in plain words.
	Label string
	// Value, Identity and Order are the three regimes.
	Value    ValueRegime
	Identity IdentityRegime
	Order    OrderRegime
	// FixtureID names the golden file in backend/domain/testdata that was
	// captured by running this regime and that the test suite replays on every
	// run. An empty FixtureID means nobody has run anything through it, and
	// Verified is then false.
	FixtureID string
	// CapturedBy records which engines produced that fixture, so a reader can
	// see what the word "verified" rests on.
	CapturedBy string
	// Basis is the reading rule in words: what this consumer does, stated
	// plainly enough that somebody could implement it again and get the same
	// answers.
	Basis string
	// Active is false for a consumer that has been retired. A retired consumer
	// is read by nothing. Retiring is how a corpus row is taken out of use;
	// deleting it would only invite the next reference seed to put it back.
	Active    bool
	Source    Source
	UpdatedAt time.Time
}

// FixtureRegimes is the reading rule one shipped golden file was captured
// against.
type FixtureRegimes struct {
	Value    ValueRegime
	Identity IdentityRegime
	Order    OrderRegime
}

// shippedFixtures is every golden file this build carries under
// backend/domain/testdata, against the reading rule it was captured for.
//
// It is a hard-coded table rather than a directory listing because domain reads
// no files. It is not an unchecked claim either: TestShippedFixturesMatchTheirFiles
// reads every fixture on disk and fails if this table names one that is not
// there, misses one that is, or disagrees with a regime the file itself records.
//
// The entries carry all three regimes even though a numeric fixture records only
// its value regime and a collation fixture only its identity and order regimes.
// The other two are not invented: they are the rest of the rule the capture
// script ran, and TestEveryReferenceConsumerIsVerified in backend/store fails if
// the shipped corpus and this table ever drift apart.
var shippedFixtures = map[string]FixtureRegimes{
	"fixture_bytes_exact.json": {ValueText, IdentityExact, OrderBytes},
	"fixture_ascii_ci.json":    {ValueText, IdentityASCIIFold, OrderASCIIFold},
	"fixture_int64.json":       {ValueInt64, IdentityValue, OrderValue},
	"fixture_ieee754.json":     {ValueIEEE754, IdentityValue, OrderValue},
	"fixture_sig15.json":       {ValueSig15, IdentityValue, OrderValue},
	"fixture_numeric2.json":    {ValueFixed2, IdentityValue, OrderValue},
}

// ShippedFixtureIDs names every golden file this build can verify a consumer
// against, so an interface can say what the word "verified" is available for
// rather than leaving the field looking like free text.
func ShippedFixtureIDs() []string {
	out := make([]string, 0, len(shippedFixtures))
	for id := range shippedFixtures {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Verified reports whether a golden fixture stands behind this consumer AS IT
// IS NOW WRITTEN.
//
// It is not enough that the row names a fixture. The name has to be one of the
// golden files this build actually replays on every test run, AND that file has
// to have been captured against the three regimes the row holds right now.
// Anything weaker would let an edit that rewrites the reading rule keep the
// previous rule's capture note: the interface would go on saying a named golden
// file and two named engines stand behind a rule nobody ever ran, which is the
// one thing this app is not allowed to do.
//
// An unverified consumer is still run, and its findings are still shown, but
// they are kept out of the headline rollup: a guess about how something reads a
// file must not be counted alongside a regime somebody has actually captured.
func (c Consumer) Verified() bool {
	want, ok := shippedFixtures[strings.TrimSpace(c.FixtureID)]
	if !ok {
		return false
	}
	return want.Value == c.Value && want.Identity == c.Identity && want.Order == c.Order
}

// FixtureMismatch reports the case that is worse than carrying no fixture at
// all: the row names a real golden file, and that file was captured against a
// different reading rule. The interface says so in those words rather than
// saying "nobody has run anything through this rule", because the reader is
// looking at a fixture name and needs to know why it does not count.
func (c Consumer) FixtureMismatch() bool {
	return strings.TrimSpace(c.FixtureID) != "" && !c.Verified()
}

// Computable reports whether this build can run the consumer at all. A consumer
// naming a regime with no engine behind it produces no findings and says so,
// rather than quietly producing findings from a fallback nobody asked for.
func (c Consumer) Computable() bool {
	return c.Value.Computable() && c.Identity.Computable() && c.Order.Computable()
}

// UnknownRegimes lists the regime fields this build does not recognise at all,
// which is different from recognising them as "none".
func (c Consumer) UnknownRegimes() []string {
	out := []string{}
	if !c.Value.Known() {
		out = append(out, "valueRegime")
	}
	if !c.Identity.Known() {
		out = append(out, "identityRegime")
	}
	if !c.Order.Known() {
		out = append(out, "orderRegime")
	}
	return out
}

// ConsumerUpdate is an edit to one consumer. Every editable field is replaced,
// so the caller sends the whole row back and there is no partial update to
// reason about. Code is not here: a consumer's code is its identity.
type ConsumerUpdate struct {
	Label      string
	Value      ValueRegime
	Identity   IdentityRegime
	Order      OrderRegime
	FixtureID  string
	CapturedBy string
	Basis      string
}

// Field length limits. They are the same numbers db/migrations spells as column
// CHECKs, so a rejection arrives as a 400 naming the field rather than as a
// driver error.
const (
	MaxConsumerLabelChars      = 120
	MaxConsumerRegimeChars     = 40
	MaxConsumerFixtureChars    = 80
	MaxConsumerCapturedByChars = 300
	MaxConsumerBasisChars      = 600
)

// Validate checks a consumer edit.
//
// A regime this build has no engine for is rejected here rather than accepted
// and quietly ignored: an edit that leaves a consumer computing nothing, with
// no message, is worse than an edit refused with a list of the regimes that do
// work. Naming "none" on purpose is allowed, and is how a consumer is parked.
func (u ConsumerUpdate) Validate() FieldErrors {
	errs := FieldErrors{}
	if n := utf8.RuneCountInString(strings.TrimSpace(u.Label)); n < 1 || n > MaxConsumerLabelChars {
		errs.Add("label", "the label must be between 1 and 120 characters")
	}
	if !u.Value.Known() {
		errs.Add("valueRegime", "this build reads values as one of: "+
			strings.Join(valueRegimeNames(), ", "))
	}
	if !u.Identity.Known() {
		errs.Add("identityRegime", "this build groups keys by one of: "+
			strings.Join(identityRegimeNames(), ", "))
	}
	if !u.Order.Known() {
		errs.Add("orderRegime", "this build orders keys by one of: "+
			strings.Join(orderRegimeNames(), ", "))
	}
	if utf8.RuneCountInString(u.FixtureID) > MaxConsumerFixtureChars {
		errs.Add("fixtureId", "the fixture name must be 80 characters or fewer")
	}
	if utf8.RuneCountInString(u.CapturedBy) > MaxConsumerCapturedByChars {
		errs.Add("capturedBy", "the capture note must be 300 characters or fewer")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(u.Basis)); n < 1 || n > MaxConsumerBasisChars {
		errs.Add("basis", "the reading rule must be between 1 and 600 characters")
	}
	return errs
}

func valueRegimeNames() []string {
	return []string{string(ValueText), string(ValueInt64), string(ValueIEEE754),
		string(ValueSig15), string(ValueFixed2), string(ValueNone)}
}

func identityRegimeNames() []string {
	return []string{string(IdentityExact), string(IdentityValue),
		string(IdentityASCIIFold), string(IdentityNone)}
}

func orderRegimeNames() []string {
	return []string{string(OrderBytes), string(OrderASCIIFold),
		string(OrderValue), string(OrderNone)}
}

// ConsumerSet is the corpus as a run uses it: consumers by code, in code order.
//
// The corpus is the product. The engine can compare any two readings, but it
// only reads a file the ways this set names, so retiring a consumer stops every
// finding that mentioned it on the very next run, with no code change.
type ConsumerSet struct {
	byCode map[string]Consumer
	order  []string
}

// NewConsumerSet indexes the corpus.
func NewConsumerSet(consumers []Consumer) ConsumerSet {
	byCode := make(map[string]Consumer, len(consumers))
	order := make([]string, 0, len(consumers))
	for _, c := range consumers {
		if _, seen := byCode[c.Code]; !seen {
			order = append(order, c.Code)
		}
		byCode[c.Code] = c
	}
	sort.Strings(order)
	return ConsumerSet{byCode: byCode, order: order}
}

// Lookup returns the consumer with this code and whether it is there at all,
// retired or not.
func (s ConsumerSet) Lookup(code string) (Consumer, bool) {
	c, ok := s.byCode[code]
	return c, ok
}

// Active returns the consumers in use, in code order.
func (s ConsumerSet) Active() []Consumer {
	out := make([]Consumer, 0, len(s.order))
	for _, code := range s.order {
		if c := s.byCode[code]; c.Active {
			out = append(out, c)
		}
	}
	return out
}

// All returns every consumer in the set, retired ones included, in code order.
func (s ConsumerSet) All() []Consumer {
	out := make([]Consumer, 0, len(s.order))
	for _, code := range s.order {
		out = append(out, s.byCode[code])
	}
	return out
}

// Len is how many consumers the set carries, retired ones included.
func (s ConsumerSet) Len() int { return len(s.byCode) }

// Setting keys used by a run. A setting missing from the database is not an
// error: ReadSettingsFrom falls back to the figure named beside each key below,
// and the interface says the figure is a default.
const (
	// SettingMaxFindings caps how many findings one report carries.
	SettingMaxFindings = "max_findings_per_report"
	// SettingMaxFileBytes caps the size of a file this app will read.
	SettingMaxFileBytes = "max_file_bytes"
	// SettingMaxRows caps how many data rows one run will read.
	SettingMaxRows = "max_rows"
	// SettingExampleKeys caps how many example keys one finding shows.
	SettingExampleKeys = "example_keys_per_finding"
	// SettingPageSize is the page size a keyset walk uses when nobody says
	// otherwise.
	SettingPageSize = "page_size"
	// SettingPageWalkMaxKeys caps how many distinct keys one keyset walk will
	// cover. Over that, the walk is not run at all and the report says so: a
	// walk over part of a file, reported as a walk over the file, would be a
	// wrong answer rather than a partial one.
	SettingPageWalkMaxKeys = "page_walk_max_keys"
)

// Fallback values for the five settings, used only when the row is missing.
// They are round numbers chosen so a report stays readable and a run stays
// bounded, not measurements of anything; the interface labels them as editable
// defaults with no source.
const (
	DefaultMaxFindings = 500
	// DefaultMaxFileBytes is MaxSourceChars, deliberately, and the two must
	// stay equal. This is the size of a file the app will READ; MaxSourceChars
	// is the length of one it will SAVE, restated from the read_report
	// source_text column's CHECK. A limit a user is shown has to be one the app
	// can honour, and a file is UTF-8, so a cap in bytes can never admit more
	// characters than itself.
	DefaultMaxFileBytes = MaxSourceChars
	DefaultMaxRows      = 200000
	DefaultExampleKeys  = 5
	DefaultPageSize     = 100
	// DefaultPageWalkMaxKeys keeps one walk inside a second on an ordinary
	// machine. It is a round number picked for that, measured against nothing.
	DefaultPageWalkMaxKeys = 5000
)

// Setting is one operational default. Like Consumer it is reference-seeded, so
// it carries provenance.
type Setting struct {
	ID        int64
	Key       string
	Label     string
	Unit      string
	ValueInt  int64
	Source    Source
	UpdatedAt time.Time
}

// ReadSettings is the five figures a run actually uses, resolved from the
// stored rows.
type ReadSettings struct {
	MaxFindings  int
	MaxFileBytes int
	MaxRows      int
	ExampleKeys  int
	PageSize     int
	// PageWalkMaxKeys caps how many distinct keys one keyset walk covers.
	PageWalkMaxKeys int
}

// ReadSettingsFrom resolves stored rows into the values a run needs. Unknown
// keys are ignored and a missing or non-positive value falls back to the
// constant above, so a database that has not been seeded yet still produces a
// report rather than an error.
func ReadSettingsFrom(settings []Setting) ReadSettings {
	out := ReadSettings{
		MaxFindings:  DefaultMaxFindings,
		MaxFileBytes: DefaultMaxFileBytes,
		MaxRows:      DefaultMaxRows,
		ExampleKeys:  DefaultExampleKeys,
		PageSize:     DefaultPageSize,

		PageWalkMaxKeys: DefaultPageWalkMaxKeys,
	}
	for _, s := range settings {
		if s.ValueInt <= 0 {
			continue
		}
		switch s.Key {
		case SettingMaxFindings:
			out.MaxFindings = int(s.ValueInt)
		case SettingMaxFileBytes:
			out.MaxFileBytes = int(s.ValueInt)
		case SettingMaxRows:
			out.MaxRows = int(s.ValueInt)
		case SettingExampleKeys:
			out.ExampleKeys = int(s.ValueInt)
		case SettingPageSize:
			out.PageSize = int(s.ValueInt)
		case SettingPageWalkMaxKeys:
			out.PageWalkMaxKeys = int(s.ValueInt)
		}
	}
	return out
}

// Upper bounds for the five settings. Each one restates a limit the app can
// actually honour, so a rejection names the field instead of arriving later as
// a refusal the settings screen said would not happen.
const (
	MaxSettingFindings    = 100000
	MaxSettingRows        = 2000000
	MaxSettingExampleKeys = 200
	MaxSettingPageSize    = 100000
	MaxSettingWalkKeys    = 200000
)

// ValidateSettingValue checks a setting edit.
func ValidateSettingValue(key string, value int64) FieldErrors {
	errs := FieldErrors{}
	if value <= 0 {
		errs.Add("valueInt", "the value must be greater than zero")
		return errs
	}
	switch key {
	case SettingMaxFindings:
		if value > MaxSettingFindings {
			errs.Add("valueInt", "a report cannot carry more than 100000 findings")
		}
	case SettingMaxFileBytes:
		if value > MaxSourceChars {
			errs.Add("valueInt", "this app does not read a file larger than "+
				strconv.Itoa(MaxSourceChars)+" bytes")
		}
	case SettingMaxRows:
		if value > MaxSettingRows {
			errs.Add("valueInt", "this app does not read more than 2000000 rows in one run")
		}
	case SettingExampleKeys:
		if value > MaxSettingExampleKeys {
			errs.Add("valueInt", "a finding cannot show more than 200 example keys")
		}
	case SettingPageSize:
		if value > MaxSettingPageSize {
			errs.Add("valueInt", "a page cannot hold more than 100000 keys")
		}
	case SettingPageWalkMaxKeys:
		if value > MaxSettingWalkKeys {
			errs.Add("valueInt", "one page walk does not cover more than 200000 distinct keys")
		}
	}
	return errs
}
