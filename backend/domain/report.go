package domain

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// SampleReferencePrefix marks a saved run as made up.
//
// db/seed/demo.sql gives every run it inserts this prefix, and the interface
// shows a SAMPLE marker on any run whose reference carries it. That only means
// anything while both directions hold: a made-up run must always carry it, and
// a real one must never be able to. RunInput.Validate enforces the second half,
// so nobody can save a run over their own file that the interface would then
// label as fiction. The first half is checked against the live demo seed by
// scripts/verify.sh.
//
// The Flutter side declares the same string in app/lib/domain/models.dart, and
// the gate fails if the two disagree.
const SampleReferencePrefix = "DEMO-"

// Finding is one thing this run has to say.
//
// Every finding is an AGGREGATE over the file: a count of keys that merged, a
// count of rows a page never served, a count of cells that came back as a
// different number. None of them is about one cell on its own, and that is a
// design rule rather than a habit -- a view that makes sense with a single
// value pasted into it is a different tool, and this one would be worse for
// having it.
//
// Row and Line anchor the finding at the FIRST place in the file it covers, so
// a reader can open the file where the story starts. Evidence carries the top
// few examples, each with its own row number.
type Finding struct {
	// FindingNo is the finding's 1-based position in the report, in report
	// order. It is what a saved run's rows are keyed by.
	FindingNo int
	// RuleCode is the corpus row this finding is explained by.
	RuleCode string
	// ConsumerCode is the consumer the finding is about, or empty for a finding
	// about the file itself.
	ConsumerCode string
	// OtherConsumer is the second consumer, for a finding about a pair of them.
	OtherConsumer string
	// Row is the 1-based data row the finding first touches, or 0 when it is
	// about the whole file.
	Row int
	// Line is the physical line in the file that row starts on, or 0.
	Line int
	// Column is the column the finding is about, or empty.
	Column string
	// AffectedRows is how many rows of the file the finding covers. It is what
	// the interface ranks by, and it is the honest size of the problem.
	AffectedRows int
	// Detail is the finding in one sentence: what was found, in this file, in
	// these numbers.
	Detail string
	// Evidence is the examples, one per line, each anchored to a row.
	Evidence string
	// InRollup is false for a finding produced by a consumer with no captured
	// fixture behind it. Such a finding is shown, and is never counted in the
	// headline.
	InRollup bool

	// The next three are copied from the corpus row at evaluation time, so a
	// saved run keeps the wording it was produced under even if the corpus is
	// edited afterwards.
	Tier       Tier
	RuleTitle  string
	LeavesOpen string
}

// Consequence is one sentence the app is willing to put in a headline: a
// finding that changes rows or values, produced by a consumer with a captured
// fixture behind it.
type Consequence struct {
	RuleCode     string
	Sentence     string
	AffectedRows int
}

// Report is everything one run found.
type Report struct {
	// Filename is what the caller called the file. It is a label, not a path
	// this app opens: the domain does no file I/O.
	Filename string
	// DelimiterName is the separator the file was read with.
	DelimiterName string
	// KeyColumn is the column asked for, and KeyColumnUsed is the header name
	// that actually matched it.
	KeyColumn     string
	KeyColumnUsed string
	// LineCount is the number of physical lines in the file; RowCount is the
	// number of data rows, header excluded.
	LineCount   int
	RowCount    int
	ColumnCount int
	// DistinctKeys is how many byte-distinct key cells the file carries. It is
	// the figure every consumer's own distinct count is measured against.
	DistinctKeys int
	// ConsumersConsidered is how many active consumers the run was given;
	// ConsumersVerified is how many of them carry a captured fixture.
	ConsumersConsidered int
	ConsumersVerified   int
	// RulesConsidered is how many rules were in use.
	RulesConsidered int
	// Findings are in report order.
	Findings []Finding
	// TierCounts holds how many findings landed in each tier, indexed by tier
	// number 1 to 4. Index 0 counts findings whose rule carries a tier outside
	// the four-way scale.
	TierCounts [5]int
	// Truncated is true when the findings list was cut at the max-findings
	// setting, so a reader is never shown a short list as if it were the whole
	// one.
	Truncated   bool
	TruncatedAt int
	// TooLarge is true when the file was longer than the max-file-bytes setting
	// and was not read at all.
	TooLarge   bool
	SizeBytes  int
	LimitBytes int
	// TooManyRows is true when the file carries more data rows than the run was
	// allowed to read. Nothing is computed in that state.
	TooManyRows bool
	RowLimit    int
	// Unreadable is true when the file could not be read as a delimited table
	// at all, or the key column is not in it.
	Unreadable       bool
	UnreadableReason string
	// NotComparable is true when the file has fewer than two data rows. There
	// is then nothing to aggregate over, and the report says so instead of
	// reporting a clean file.
	NotComparable bool
	// KeyColumnNote says whether the consumers that read numbers were applied
	// to the key column at all, and why.
	KeyColumnNote string
	// Page is the keyset walk the run was asked for, and PageNote says why it
	// was not run when it was not.
	Page     PageConfig
	PageNote string
}

// Clean reports whether the run found nothing to say. It is false for a file
// that was not read, or not comparable: nothing was compared, so nothing is
// clean.
func (r Report) Clean() bool {
	return !r.TooLarge && !r.TooManyRows && !r.Unreadable && !r.NotComparable &&
		len(r.Findings) == 0
}

// Read reports whether the file was read at all.
func (r Report) Read() bool { return !r.TooLarge && !r.TooManyRows && !r.Unreadable }

// Count is how many findings the report carries.
func (r Report) Count() int { return len(r.Findings) }

// CountAtTier is how many findings landed in one tier.
func (r Report) CountAtTier(t Tier) int {
	if t < 0 || int(t) >= len(r.TierCounts) {
		return 0
	}
	return r.TierCounts[t]
}

// Worst is the most serious tier present, taking tier 1 as most serious, and
// false when the report carries no finding at all.
func (r Report) Worst() (Tier, bool) {
	for t := TierLowest; t <= TierHighest; t++ {
		if r.TierCounts[t] > 0 {
			return Tier(t), true
		}
	}
	if r.TierCounts[0] > 0 {
		return Tier(0), true
	}
	return 0, false
}

// Consequences is the headline: the findings that change rows or values, from
// consumers with a captured fixture behind them, worst first.
//
// A consumer nobody has run anything through is left out of this list entirely.
// Its findings are still in the report, still visible, still labelled -- but a
// guess about how something reads a file does not get to be counted alongside a
// rule somebody has actually captured, because the two are not the same kind of
// statement.
func (r Report) Consequences() []Consequence {
	out := []Consequence{}
	for _, f := range r.Findings {
		if !f.InRollup || f.Tier > TierValues {
			continue
		}
		out = append(out, Consequence{
			RuleCode:     f.RuleCode,
			Sentence:     f.Detail,
			AffectedRows: f.AffectedRows,
		})
	}
	return out
}

// ExcludedFromRollup is how many findings were left out of the headline because
// the consumer that produced them carries no fixture.
func (r Report) ExcludedFromRollup() int {
	n := 0
	for _, f := range r.Findings {
		if !f.InRollup {
			n++
		}
	}
	return n
}

// ByRule counts the findings per rule code, most first, then by code.
func (r Report) ByRule() []RuleCount {
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.RuleCode]++
	}
	out := make([]RuleCount, 0, len(counts))
	for code, n := range counts {
		out = append(out, RuleCount{Code: code, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// RuleCount is one row of Report.ByRule.
type RuleCount struct {
	Code  string
	Count int
}

// sortFindings puts the list in report order and numbers it.
//
// Worst tier first, then the finding that covers the most rows, then by rule and
// consumer so the order is total. A total order is what lets a saved run be
// compared against a fresh one in a test: the same bytes always produce the same
// report in the same sequence.
func sortFindings(findings []Finding) []Finding {
	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Tier != b.Tier {
			return a.Tier < b.Tier
		}
		if a.AffectedRows != b.AffectedRows {
			return a.AffectedRows > b.AffectedRows
		}
		if a.RuleCode != b.RuleCode {
			return a.RuleCode < b.RuleCode
		}
		if a.ConsumerCode != b.ConsumerCode {
			return a.ConsumerCode < b.ConsumerCode
		}
		if a.OtherConsumer != b.OtherConsumer {
			return a.OtherConsumer < b.OtherConsumer
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		return a.Row < b.Row
	})
	for i := range findings {
		findings[i].FindingNo = i + 1
	}
	return findings
}

// Input limits. They restate the column CHECKs, so a rejection names the field
// instead of arriving as a driver error.
const (
	MaxReferenceChars  = 40
	MaxTitleChars      = 120
	MaxFilenameChars   = 200
	MaxKeyColumnChars  = 120
	MaxSourceChars     = 2000000
	MaxPageSizeAllowed = 100000
)

// RunInput is a run somebody asked to save: which file, read how, under what
// reference, on what date.
type RunInput struct {
	Reference     string
	Title         string
	Filename      string
	RunDate       Date
	Source        string
	KeyColumn     string
	DelimiterName string
	Page          PageConfig
}

// Validate checks a save request against the same rules the column constraints
// enforce, plus the cross-field rules no column constraint can express.
func (in RunInput) Validate() FieldErrors {
	errs := FieldErrors{}

	ref := strings.TrimSpace(in.Reference)
	switch {
	case ref == "":
		errs.Add("reference", "a reference is needed so the run can be found again")
	case utf8.RuneCountInString(ref) > MaxReferenceChars:
		errs.Add("reference", "the reference must be 40 characters or fewer")
	case strings.HasPrefix(strings.ToUpper(ref), SampleReferencePrefix):
		// The interface labels a run whose reference starts with the marker as
		// sample data. A real run must not be able to wear that label, or the
		// marker stops meaning anything in either direction.
		errs.Add("reference", "a reference starting with "+SampleReferencePrefix+
			" is reserved for the sample runs, which are made up")
	}

	if n := utf8.RuneCountInString(strings.TrimSpace(in.Title)); n < 1 || n > MaxTitleChars {
		errs.Add("title", "the title must be between 1 and 120 characters")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(in.Filename)); n < 1 || n > MaxFilenameChars {
		errs.Add("filename", "the file name must be between 1 and 200 characters")
	}
	if in.RunDate.IsZero() {
		errs.Add("runDate", "the date the file was read is needed")
	}
	if in.Source == "" {
		errs.Add("source", "there is no file content to read")
	} else if utf8.RuneCountInString(in.Source) > MaxSourceChars {
		errs.Add("source", "this app does not save a file longer than 2000000 characters")
	}
	for field, msg := range ValidateReadOptions(in.KeyColumn, in.DelimiterName, in.Page) {
		errs.Add(field, msg)
	}
	return errs
}

// ValidateReadOptions checks the three things that say HOW a file is read. The
// save path and the one-off read path both go through it, so the two cannot
// drift apart and start accepting different requests.
func ValidateReadOptions(keyColumn, delimiterName string, page PageConfig) FieldErrors {
	errs := FieldErrors{}
	if utf8.RuneCountInString(keyColumn) > MaxKeyColumnChars {
		errs.Add("keyColumn", "the key column name must be 120 characters or fewer")
	}
	if delimiterName != "" {
		if _, ok := DelimiterByName(delimiterName); !ok {
			errs.Add("delimiter", "the separator must be one of: "+strings.Join(DelimiterNames(), ", "))
		}
	}
	if page.Mode != "" && !page.Mode.Known() {
		errs.Add("pageMode", "the page walk must be one of: "+strings.Join(PageModeNames(), ", "))
	}
	if page.Mode == PageSingle || page.Mode == PageSplit {
		// Zero means "whatever the setting says", which is what both the
		// command line and the interface send when nobody has chosen. It is
		// resolved before the walk runs, and a walk is never run at a page size
		// of zero: WalkPages refuses that outright.
		if page.Size < 0 || page.Size > MaxPageSizeAllowed {
			errs.Add("pageSize", "a page must hold between 1 and 100000 keys, or nothing at all to use the setting")
		}
		if strings.TrimSpace(page.SortConsumer) == "" {
			errs.Add("sortConsumer", "a page walk needs the consumer whose order the ORDER BY uses")
		}
		if strings.TrimSpace(page.CursorConsumer) == "" {
			errs.Add("cursorConsumer", "a page walk needs the consumer whose order the cursor comparison uses")
		}
	}
	return errs
}

// Run is a saved run: the input it was produced from, and the findings it
// produced.
type Run struct {
	ID            int64
	Reference     string
	Title         string
	Filename      string
	RunDate       Date
	Source        string
	DelimiterName string
	KeyColumn     string
	Page          PageConfig
	RowCount      int
	FindingCount  int
	Provenance    Source
	Findings      []Finding
}

// IsSample reports whether this run is one of the made-up ones.
func (r Run) IsSample() bool {
	return strings.HasPrefix(strings.ToUpper(r.Reference), SampleReferencePrefix)
}
