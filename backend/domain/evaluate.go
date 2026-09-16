package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ReadRequest is one file, read one way. It is what both the command line and
// the interface hand to Evaluate, and it carries no reference and no date: a
// read is a question, and only a SAVED read is a record.
type ReadRequest struct {
	Filename      string
	Source        string
	KeyColumn     string
	DelimiterName string
	Page          PageConfig
}

// Evaluate reads one file under every consumer in the corpus and reports where
// two of them disagree.
//
// Everything it produces is an aggregate over the whole file: how many keys
// merge into another, how many rows a page never serves, how many cells come
// back as a different number, how many pairs of keys two rules order the other
// way round. There is deliberately nothing here that inspects one value on its
// own -- a single cell has no divergence to report, only a spelling, and a tool
// that showed the spelling would be answering a different question.
//
// Nothing here opens a file, reaches a database or makes a network call. The
// corpus and the settings arrive as arguments, so the whole of this package can
// be tested with nothing running.
func Evaluate(req ReadRequest, consumers ConsumerSet, rules RuleSet, settings ReadSettings) Report {
	rep := Report{
		Filename:        strings.TrimSpace(req.Filename),
		KeyColumn:       req.KeyColumn,
		Page:            req.Page,
		RulesConsidered: rules.ActiveLen(),
		SizeBytes:       len(req.Source),
		LimitBytes:      settings.MaxFileBytes,
		RowLimit:        settings.MaxRows,
		Findings:        []Finding{},
	}
	if rep.Filename == "" {
		rep.Filename = "(unnamed)"
	}

	active := consumers.Active()
	rep.ConsumersConsidered = len(active)
	for _, c := range active {
		if c.Verified() {
			rep.ConsumersVerified++
		}
	}

	var findings []Finding
	add := func(code string, inRollup bool, f Finding) {
		rule, ok := rules.Lookup(code)
		if !ok {
			return
		}
		f.RuleCode = code
		f.Tier = rule.Tier
		f.RuleTitle = rule.Title
		f.LeavesOpen = rule.LeavesOpen
		f.InRollup = inRollup
		findings = append(findings, f)
	}

	if settings.MaxFileBytes > 0 && len(req.Source) > settings.MaxFileBytes {
		rep.TooLarge = true
		return rep
	}

	var delim Delimiter
	if req.DelimiterName != "" {
		if d, ok := DelimiterByName(req.DelimiterName); ok {
			delim = d
		}
	}
	table, err := ParseTable(req.Source, delim, settings.MaxRows)
	rep.LineCount = table.LineCount
	rep.DelimiterName = table.Delimiter.Name
	if err != nil {
		rep.Unreadable = true
		rep.UnreadableReason = err.Error()
		return rep
	}
	if table.TooManyRows {
		rep.TooManyRows = true
		return rep
	}
	rep.RowCount = len(table.Rows)
	rep.ColumnCount = len(table.Columns)

	keyIndex := 0
	if strings.TrimSpace(req.KeyColumn) != "" {
		i, ok := table.ColumnIndex(req.KeyColumn)
		if !ok {
			rep.Unreadable = true
			rep.UnreadableReason = fmt.Sprintf("there is no column called %q; this file has %s",
				req.KeyColumn, quotedList(table.Columns))
			return rep
		}
		keyIndex = i
	}
	if len(table.Columns) == 0 {
		rep.Unreadable = true
		rep.UnreadableReason = "the header row carries no column names"
		return rep
	}
	rep.KeyColumnUsed = table.Columns[keyIndex]

	if len(table.Rows) < 2 {
		// The neutral state. Every figure this app produces is an aggregate
		// over a corpus of rows, and one row is not a corpus: reporting "no
		// divergence found" here would be a verdict nothing was computed for.
		rep.NotComparable = true
		add(RuleCorpusTooSmall, true, Finding{
			Detail: fmt.Sprintf("this file has %s under the header, and every figure this app "+
				"produces compares rows against each other, so there is nothing to compare",
				plural(len(table.Rows), "row", "rows")),
		})
		rep.Findings = sortFindings(findings)
		countTiers(&rep)
		return rep
	}

	keys := newKeyIndexOf(table, keyIndex)
	rep.DistinctKeys = len(keys.texts)

	// --- what is true of the file itself, before any consumer reads it ------
	if table.BOM {
		add(RuleBOMPresent, true, Finding{
			Row: 0, Line: 1, Column: table.Columns[0], AffectedRows: rep.RowCount,
			Detail: fmt.Sprintf("a byte-order mark sits in front of the first column name, so one "+
				"reader calls that column %q and another calls it the same name with three "+
				"invisible bytes on the front", table.Columns[0]),
			Evidence: "every row of the file is read under whichever of the two names the reader arrived at",
		})
	}
	if table.Lenient {
		add(RuleQuoteLenient, true, Finding{
			Row: 0, Line: table.LenientFrom, AffectedRows: rep.RowCount,
			Detail: fmt.Sprintf("the strict reader stopped at line %d, so the file was read again "+
				"by the lenient one, which takes a stray quote as an ordinary character",
				table.LenientFrom),
			Evidence: "a reader that refuses the file and a reader that accepts it are not reading the same table",
		})
	}
	if len(table.Ragged) > 0 {
		rows := 0
		for range table.Ragged {
			rows++
		}
		add(RuleRowRagged, true, Finding{
			Row: table.Ragged[0].Row, Line: table.Ragged[0].Line, AffectedRows: rows,
			Detail: fmt.Sprintf("%s of the %d %s a different number of fields from the header's %d",
				plural(rows, "row", "rows"), rep.RowCount, verb(rows, "carries", "carry"),
				len(table.Columns)),
			Evidence: raggedEvidence(table.Ragged, settings.ExampleKeys, len(table.Columns)),
		})
	}
	if dupes := keys.repeatedTexts(); len(dupes) > 0 {
		rows := 0
		for _, i := range dupes {
			rows += keys.counts[i]
		}
		add(RuleKeyDuplicateExact, true, Finding{
			Row: keys.rows[dupes[0]], Line: keys.lines[dupes[0]], Column: rep.KeyColumnUsed,
			AffectedRows: rows,
			Detail: fmt.Sprintf("%s in %s already %s before any consumer reads it, over %s",
				plural(len(dupes), "key", "keys"), quoted(rep.KeyColumnUsed),
				verb(len(dupes), "repeats", "repeat"), plural(rows, "row", "rows")),
			Evidence: keys.evidenceFor(dupes, settings.ExampleKeys, func(i int) string {
				return fmt.Sprintf("appears in %s", plural(keys.counts[i], "row", "rows"))
			}),
		})
	}

	// --- what each consumer makes of it ------------------------------------
	numericColumns := numericColumnsOf(table)
	keyIsNumeric := numericEnough(table, keyIndex)
	if keyIsNumeric {
		rep.KeyColumnNote = "the key column is numerals, so the consumers that read numbers were applied to it"
	} else {
		rep.KeyColumnNote = "fewer than half the key cells are numerals, so the consumers that read " +
			"numbers were not applied to the key column: that a number reader cannot read a column " +
			"of names is true of every such column and says nothing about this file"
	}
	readings := map[string][]Reading{}
	for _, c := range active {
		if !c.Computable() {
			add(RuleConsumerNoEngine, false, Finding{
				ConsumerCode: c.Code,
				Detail: fmt.Sprintf("%s names a reading rule this build has no engine for, so "+
					"nothing at all was computed for it", quoted(c.Code)),
				Evidence: consumerRegimeLine(c),
			})
			continue
		}
		inRollup := c.Verified()
		if !inRollup {
			detail := fmt.Sprintf("%s carries no captured fixture, so everything below it is "+
				"kept out of the headline", quoted(c.Code))
			evidence := "a reading rule nobody has run anything through is a guess, and a guess is not counted beside a capture"
			if c.FixtureMismatch() {
				detail = fmt.Sprintf("%s names the fixture %s, but that file was captured against a "+
					"different reading rule from the one this consumer now holds, so it carries no "+
					"captured fixture for what it does today and everything below it is kept out of "+
					"the headline", quoted(c.Code), quoted(c.FixtureID))
				evidence = "a capture stands behind the rule it was captured against and behind nothing else; " +
					"changing the rule does not carry the capture across"
			}
			add(RuleConsumerUnverified, false, Finding{
				ConsumerCode: c.Code,
				Detail:       detail,
				Evidence:     evidence,
			})
		}

		if c.Value == ValueText || keyIsNumeric {
			keyReadings := keys.readUnder(c.Value)
			readings[c.Code] = keyReadings
			evaluateKeys(c, keys, keyReadings, rep.KeyColumnUsed, rep.DistinctKeys, settings, inRollup, add)
		}
		evaluateCells(c, table, keys, keyIndex, numericColumns, settings, inRollup, add)
	}

	evaluateTotals(active, table, numericColumns, keyIndex, add)
	evaluateOrder(active, keys, readings, settings, add)
	evaluatePaging(req.Page, consumers, keys, readings, settings, &rep, add)

	// --- assemble ----------------------------------------------------------
	findings = sortFindings(findings)
	if settings.MaxFindings > 0 && len(findings) > settings.MaxFindings {
		rep.Truncated = true
		rep.TruncatedAt = settings.MaxFindings
		findings = findings[:settings.MaxFindings]
	}
	rep.Findings = findings
	countTiers(&rep)
	return rep
}

func countTiers(rep *Report) {
	rep.TierCounts = [5]int{}
	for _, f := range rep.Findings {
		if f.Tier.Known() {
			rep.TierCounts[f.Tier]++
		} else {
			rep.TierCounts[0]++
		}
	}
}

// --- the key column ---------------------------------------------------------

// keyIndexOf is the key column collapsed to its distinct cells, each with how
// many rows carry it and where the first of them is.
//
// Everything about keys is computed from this, and it is built once: the merge
// groups, the distinct counts and the page walk all work on distinct keys, so
// the cost of a file is one pass rather than one pass per consumer.
type keyIndex struct {
	texts  []string
	counts []int
	rows   []int
	lines  []int
}

func newKeyIndexOf(t Table, column int) *keyIndex {
	k := &keyIndex{}
	at := map[string]int{}
	for _, row := range t.Rows {
		cell := row.Cell(column)
		i, seen := at[cell.Text]
		if !seen {
			i = len(k.texts)
			at[cell.Text] = i
			k.texts = append(k.texts, cell.Text)
			k.counts = append(k.counts, 0)
			k.rows = append(k.rows, row.Number)
			k.lines = append(k.lines, cell.Line)
		}
		k.counts[i]++
	}
	return k
}

// repeatedTexts lists the distinct keys the file carries more than once.
func (k *keyIndex) repeatedTexts() []int {
	out := []int{}
	for i, n := range k.counts {
		if n > 1 {
			out = append(out, i)
		}
	}
	return out
}

// readUnder reads every distinct key under one value regime.
func (k *keyIndex) readUnder(regime ValueRegime) []Reading {
	out := make([]Reading, len(k.texts))
	for i, text := range k.texts {
		out[i] = ReadCell(regime, text)
	}
	return out
}

// rowsFor is how many rows of the file these distinct keys cover.
func (k *keyIndex) rowsFor(indices []int) int {
	n := 0
	for _, i := range indices {
		n += k.counts[i]
	}
	return n
}

// evidenceFor renders up to limit example keys, each anchored to the first row
// that carries it.
func (k *keyIndex) evidenceFor(indices []int, limit int, note func(int) string) string {
	if limit < 1 {
		limit = 1
	}
	var b strings.Builder
	for n, i := range indices {
		if n >= limit {
			fmt.Fprintf(&b, "and %s more\n", plural(len(indices)-limit, "key", "keys"))
			break
		}
		fmt.Fprintf(&b, "row %d (line %d): %s — %s\n", k.rows[i], k.lines[i], quoted(k.texts[i]), note(i))
	}
	return strings.TrimRight(b.String(), "\n")
}

// evaluateKeys is everything one consumer does to the key column.
func evaluateKeys(c Consumer, keys *keyIndex, readings []Reading, keyColumn string,
	distinctExact int, settings ReadSettings, inRollup bool, add func(string, bool, Finding)) {

	rejected := []int{}
	groups := map[string][]int{}
	groupOrder := []string{}
	for i, r := range readings {
		id, ok := Identity(c.Identity, r)
		if !ok {
			rejected = append(rejected, i)
			continue
		}
		if _, seen := groups[id]; !seen {
			groupOrder = append(groupOrder, id)
		}
		groups[id] = append(groups[id], i)
	}

	if len(rejected) > 0 {
		rows := keys.rowsFor(rejected)
		detail := fmt.Sprintf("%s reads no value at all from %s in %s: the %s carrying %s "+
			"never %s",
			quoted(c.Code), plural(len(rejected), "distinct key", "distinct keys"),
			quoted(keyColumn), plural(rows, "row", "rows"),
			verb(len(rejected), "it", "them"), verb(rows, "arrives", "arrive"))
		if len(rejected) == len(readings) {
			// Every key refused is a different statement from some of them
			// refused, and it deserves its own sentence: this column does not
			// go into that consumer at all. Nothing else is said about this
			// consumer either -- there is no distinct count to have dropped and
			// nothing left to merge -- so a file keyed on text does not collect
			// four near-identical findings from the four numeric consumers.
			detail = fmt.Sprintf("%s reads no value at all from ANY key in %s: every one of the "+
				"%s in the file would be refused, so this column does not go into it at all",
				quoted(c.Code), quoted(keyColumn), plural(rows, "row", "rows"))
		}
		add(RuleKeyRejected, inRollup, Finding{
			ConsumerCode: c.Code, Column: keyColumn,
			Row: keys.rows[rejected[0]], Line: keys.lines[rejected[0]], AffectedRows: rows,
			Detail: detail,
			Evidence: keys.evidenceFor(rejected, settings.ExampleKeys, func(i int) string {
				return readings[i].Reason
			}),
		})
		if len(rejected) == len(readings) {
			return
		}
	}

	merged := [][]int{}
	for _, id := range groupOrder {
		if len(groups[id]) > 1 {
			merged = append(merged, groups[id])
		}
	}
	sort.SliceStable(merged, func(a, b int) bool {
		return keys.rowsFor(merged[a]) > keys.rowsFor(merged[b])
	})

	if len(merged) > 0 {
		lost, rows := 0, 0
		for _, g := range merged {
			lost += len(g) - 1
			rows += keys.rowsFor(g)
		}
		add(RuleKeyMerge, inRollup, Finding{
			ConsumerCode: c.Code, Column: keyColumn,
			Row: keys.rows[merged[0][0]], Line: keys.lines[merged[0][0]], AffectedRows: rows,
			Detail: fmt.Sprintf("under %s, %s collapse into %s, so %s %s sharing a key with "+
				"a row that had a different one in the file",
				quoted(c.Code), plural(lost+len(merged), "distinct key", "distinct keys"),
				plural(len(merged), "key", "keys"), plural(rows, "row", "rows"),
				verb(rows, "ends up", "end up")),
			Evidence: mergeEvidence(keys, merged, settings.ExampleKeys),
		})
	}

	distinctUnder := len(groupOrder)
	if drop := distinctExact - distinctUnder; drop > 0 {
		lostToMerge := 0
		for _, g := range merged {
			lostToMerge += len(g) - 1
		}
		add(RuleKeyDistinctDrop, inRollup, Finding{
			ConsumerCode: c.Code, Column: keyColumn,
			AffectedRows: keys.rowsFor(flatten(merged)) + keys.rowsFor(rejected),
			Detail: fmt.Sprintf("counting distinct %s gives %d byte for byte and %d under %s — "+
				"%d fewer: %s merged into another, and %s it cannot read",
				quoted(keyColumn), distinctExact, distinctUnder, quoted(c.Code), drop,
				plural(lostToMerge, "key", "keys"), plural(len(rejected), "key", "keys")),
			Evidence: "the same query run twice against two readers returns two counts; neither of them is wrong about its own reader",
		})
	}
}

func flatten(groups [][]int) []int {
	out := []int{}
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

func mergeEvidence(keys *keyIndex, merged [][]int, limit int) string {
	if limit < 1 {
		limit = 1
	}
	var b strings.Builder
	for n, g := range merged {
		if n >= limit {
			fmt.Fprintf(&b, "and %s more\n", plural(len(merged)-limit, "group", "groups"))
			break
		}
		members := make([]string, 0, len(g))
		for _, i := range g {
			members = append(members, fmt.Sprintf("%s ×%d", quoted(keys.texts[i]), keys.counts[i]))
		}
		fmt.Fprintf(&b, "row %d (line %d): %s become one key over %s\n",
			keys.rows[g[0]], keys.lines[g[0]], strings.Join(members, " + "),
			plural(keys.rowsFor(g), "row", "rows"))
	}
	return strings.TrimRight(b.String(), "\n")
}

func raggedEvidence(ragged []Ragged, limit, width int) string {
	if limit < 1 {
		limit = 1
	}
	var b strings.Builder
	for n, r := range ragged {
		if n >= limit {
			fmt.Fprintf(&b, "and %s more\n", plural(len(ragged)-limit, "row", "rows"))
			break
		}
		fmt.Fprintf(&b, "row %d (line %d): %d fields, not %d\n", r.Row, r.Line, r.Fields, width)
	}
	return strings.TrimRight(b.String(), "\n")
}

func consumerRegimeLine(c Consumer) string {
	return fmt.Sprintf("value %s, identity %s, order %s", quoted(string(c.Value)),
		quoted(string(c.Identity)), quoted(string(c.Order)))
}

// --- the other columns ------------------------------------------------------

// numericEnough reports whether a column is one the number-reading consumers
// are applied to at all: at least half its non-empty cells are decimal
// numerals.
//
// Half, rather than all, and rather than one. All would throw away the case
// this app exists for -- a column of identifiers with one "N/A" in it, where a
// whole-number reader drops exactly that row. One would bring back the case it
// must not report: a column of names, about which four number-reading consumers
// would each say, truly and uselessly, that they cannot read a word of it.
func numericEnough(t Table, column int) bool {
	nonEmpty, numerals := 0, 0
	for _, row := range t.Rows {
		text := strings.TrimSpace(row.Cell(column).Text)
		if text == "" {
			continue
		}
		nonEmpty++
		if _, ok := parseDecimal(text); ok {
			numerals++
		}
	}
	return nonEmpty > 0 && numerals*2 >= nonEmpty
}

// numericColumnsOf lists the columns the number-reading consumers are applied
// to.
func numericColumnsOf(t Table) []int {
	out := []int{}
	for j := range t.Columns {
		if numericEnough(t, j) {
			out = append(out, j)
		}
	}
	return out
}

// evaluateCells reports what one consumer does to the numeric columns: cells it
// rewrites as a different number, and cells it refuses.
func evaluateCells(c Consumer, t Table, keys *keyIndex, keyIndexCol int, numeric []int,
	settings ReadSettings, inRollup bool, add func(string, bool, Finding)) {

	if !c.Value.Computable() || c.Value == ValueText {
		return
	}
	for _, j := range numeric {
		var (
			rounded  []cellExample
			refused  []cellExample
			numCells int
		)
		for _, row := range t.Rows {
			cell := row.Cell(j)
			if strings.TrimSpace(cell.Text) == "" {
				continue
			}
			numCells++
			r := ReadCell(c.Value, cell.Text)
			if !r.Ok {
				refused = append(refused, cellExample{row.Number, cell.Line, cell.Text, r.Reason, 0})
				continue
			}
			changed, agree := r.Rewritten()
			exact, spelled := r.Exact()
			if changed && spelled {
				rounded = append(rounded, cellExample{row.Number, cell.Line, exact, r.Canonical, agree})
			}
		}

		if len(rounded) > 0 {
			sort.SliceStable(rounded, func(a, b int) bool { return rounded[a].agree < rounded[b].agree })
			add(RuleCellRounded, inRollup, Finding{
				ConsumerCode: c.Code, Column: t.Columns[j],
				Row: rounded[0].row, Line: rounded[0].line, AffectedRows: len(rounded),
				Detail: fmt.Sprintf("%s of the %d numbers in %s %s back from %s as a different "+
					"number from the one the file spells",
					plural(len(rounded), "cell", "cells"), numCells, quoted(t.Columns[j]),
					verb(len(rounded), "comes", "come"), quoted(c.Code)),
				Evidence: roundedEvidence(rounded, settings.ExampleKeys),
			})
		}
		if len(refused) > 0 && j != keyIndexCol {
			// The key column has its own rule: a refused key is a row that
			// never arrives, which is a different size of problem from a
			// refused amount.
			add(RuleCellRejected, inRollup, Finding{
				ConsumerCode: c.Code, Column: t.Columns[j],
				Row: refused[0].row, Line: refused[0].line, AffectedRows: len(refused),
				Detail: fmt.Sprintf("%s reads no value at all from %s of the %d numbers in %s",
					quoted(c.Code), plural(len(refused), "cell", "cells"), numCells, quoted(t.Columns[j])),
				Evidence: refusedEvidence(refused, settings.ExampleKeys),
			})
		}
	}
}

type cellExample struct {
	row   int
	line  int
	left  string
	right string
	agree int
}

func roundedEvidence(ex []cellExample, limit int) string {
	if limit < 1 {
		limit = 1
	}
	var b strings.Builder
	for n, e := range ex {
		if n >= limit {
			fmt.Fprintf(&b, "and %s more\n", plural(len(ex)-limit, "cell", "cells"))
			break
		}
		fmt.Fprintf(&b, "row %d (line %d): %s comes back as %s (they agree to the first %s)\n",
			e.row, e.line, e.left, e.right, plural(e.agree, "significant digit", "significant digits"))
	}
	return strings.TrimRight(b.String(), "\n")
}

func refusedEvidence(ex []cellExample, limit int) string {
	if limit < 1 {
		limit = 1
	}
	var b strings.Builder
	for n, e := range ex {
		if n >= limit {
			fmt.Fprintf(&b, "and %s more\n", plural(len(ex)-limit, "cell", "cells"))
			break
		}
		fmt.Fprintf(&b, "row %d (line %d): %s — %s\n", e.row, e.line, quoted(e.left), e.right)
	}
	return strings.TrimRight(b.String(), "\n")
}

// --- column totals ----------------------------------------------------------

// evaluateTotals adds each numeric column up under every consumer that can add
// it up, and reports the column when they do not agree on the answer.
//
// The answers are compared as NUMBERS, not as text. A whole-number consumer
// writing 100 and a fixed-point one writing 100.00 have not disagreed about
// anything, and a comparison on the strings would say they had.
func evaluateTotals(active []Consumer, t Table, numeric []int, keyColumn int,
	add func(string, bool, Finding)) {

	for _, j := range numeric {
		if j == keyColumn {
			// Adding up a key column is arithmetic on an identifier. It is a
			// number this app can compute and a figure nobody has a use for,
			// and printing it would put a meaningless divergence at the top of
			// a report about a real one.
			continue
		}
		type answer struct {
			consumer Consumer
			text     string
			value    decimal
		}
		answers := []answer{}
		cells := 0
		for _, row := range t.Rows {
			if strings.TrimSpace(row.Cell(j).Text) != "" {
				cells++
			}
		}
		for _, c := range active {
			if !c.Computable() || c.Value == ValueText {
				continue
			}
			text, ok := totalUnder(c.Value, t, j)
			if !ok {
				continue
			}
			value, readable := parseDecimal(text)
			if !readable {
				// A total this app wrote and cannot read back is a defect, not
				// a divergence. It is left out rather than compared as a zero.
				continue
			}
			answers = append(answers, answer{consumer: c, text: text, value: value})
		}
		if len(answers) < 2 {
			continue
		}

		distinct := []decimal{}
		for _, a := range answers {
			seen := false
			for _, d := range distinct {
				if d.equal(a.value) {
					seen = true
					break
				}
			}
			if !seen {
				distinct = append(distinct, a.value)
			}
		}
		if len(distinct) < 2 {
			continue
		}

		inRollup := true
		var b strings.Builder
		for _, a := range answers {
			if !a.consumer.Verified() {
				inRollup = false
			}
			fmt.Fprintf(&b, "%s: %s\n", a.consumer.Code, a.text)
		}
		add(RuleTotalDiverges, inRollup, Finding{
			Column: t.Columns[j], AffectedRows: cells,
			ConsumerCode: answers[0].consumer.Code,
			Row:          t.Rows[0].Number, Line: t.Rows[0].Cell(j).Line,
			Detail: fmt.Sprintf("adding up %s over %s gives %s across the %s that can add it up",
				quoted(t.Columns[j]), plural(cells, "cell", "cells"),
				plural(len(distinct), "answer", "different answers"),
				plural(len(answers), "consumer", "consumers")),
			Evidence: strings.TrimRight(b.String(), "\n"),
		})
	}
}

// totalUnder adds one column up under one value regime, and reports false when
// the consumer cannot read every cell in it or the total does not fit.
//
// A consumer that cannot read part of the column has no total, rather than a
// total of the part it could read. The rows it refused are reported separately;
// adding up what is left and calling it the column's total would be the same
// mistake with a number attached.
func totalUnder(regime ValueRegime, t Table, column int) (string, bool) {
	var (
		units int64
		flt   float64 // the floating-point regimes add the way they add
		anyOK bool
	)
	for _, row := range t.Rows {
		text := row.Cell(column).Text
		if strings.TrimSpace(text) == "" {
			continue
		}
		r := ReadCell(regime, text)
		if !r.Ok {
			return "", false
		}
		anyOK = true
		switch {
		case r.intOK:
			sum, ok := addInt64(units, r.intVal)
			if !ok {
				return "", false
			}
			units = sum
		case r.fltOK:
			flt += r.fltVal // adding in row order, as a consumer reading the file would
		}
	}
	if !anyOK {
		return "", false
	}
	switch regime {
	case ValueInt64:
		return strconv.FormatInt(units, 10), true
	case ValueFixed2:
		return formatUnits(units, scaleFixed2), true
	case ValueIEEE754, ValueSig15:
		// Written back out the same way a cell is: the shortest form that reads
		// back as the same value, as a plain numeral, rounded to fifteen
		// significant digits for the consumer that keeps fifteen.
		shortest, ok := parseDecimal(strconv.FormatFloat(flt, 'g', -1, 64))
		if !ok {
			return "", false
		}
		if regime == ValueSig15 {
			shortest = shortest.roundToSignificant(sig15Digits)
		}
		return shortest.text(), true
	}
	return "", false
}

// addInt64 adds two signed integers, reporting overflow rather than wrapping.
func addInt64(a, b int64) (int64, bool) {
	sum := a + b
	if (a > 0 && b > 0 && sum < 0) || (a < 0 && b < 0 && sum >= 0) {
		return 0, false
	}
	return sum, true
}

// --- order ------------------------------------------------------------------

// evaluateOrder counts, for every pair of consumers, the pairs of keys they put
// in a different relative order.
func evaluateOrder(active []Consumer, keys *keyIndex, readings map[string][]Reading,
	settings ReadSettings, add func(string, bool, Finding)) {

	// A consumer that reads no value at all from this column has no ordering of
	// its own here: every key is unreadable to it, so the rule falls back to
	// the byte tie-break and it would be compared against the others as if it
	// were the byte-exact consumer wearing a different name. Four such
	// consumers over a column of text produced four identical findings before
	// this was written, none of which was about the consumer it named.
	usable := []Consumer{}
	for _, c := range active {
		if !c.Computable() || len(readings[c.Code]) == 0 {
			continue
		}
		readable := 0
		for _, r := range readings[c.Code] {
			if r.Ok {
				readable++
			}
		}
		if readable > 0 {
			usable = append(usable, c)
		}
	}
	ranks := map[string][]int{}
	for _, c := range usable {
		ranks[c.Code] = ranksFrom(orderIndices(c.Order, readings[c.Code]))
	}

	for i := 0; i < len(usable); i++ {
		for j := i + 1; j < len(usable); j++ {
			a, b := usable[i], usable[j]
			rankA, rankB := ranks[a.Code], ranks[b.Code]
			discordant, total := CountDiscordantPairs(rankA, rankB)
			if discordant == 0 {
				continue
			}
			moved := []int{}
			for idx := range rankA {
				if rankA[idx] != rankB[idx] {
					moved = append(moved, idx)
				}
			}
			sort.Slice(moved, func(x, y int) bool { return rankA[moved[x]] < rankA[moved[y]] })
			add(RuleOrderDiscordant, a.Verified() && b.Verified(), Finding{
				ConsumerCode: a.Code, OtherConsumer: b.Code,
				AffectedRows: keys.rowsFor(moved),
				Row:          keys.rows[moved[0]], Line: keys.lines[moved[0]],
				Detail: fmt.Sprintf("%s and %s put the same %s in a different order: %d of the "+
					"%d pairs of keys %s out the other way round",
					quoted(a.Code), quoted(b.Code),
					plural(len(keys.texts), "key", "keys"), discordant, total,
					verb(int(discordant), "comes", "come")),
				Evidence: inversionEvidence(keys, rankA, rankB, settings.ExampleKeys),
			})
		}
	}
}

// inversionEvidence names pairs of keys the two rules disagree about, found in
// one pass: walking one rule's order and remembering the highest rank the other
// rule has given so far, every key whose other rank is lower than that high
// water mark is one half of a disagreement, and the key that set the mark is
// the other.
func inversionEvidence(keys *keyIndex, rankA, rankB []int, limit int) string {
	if limit < 1 {
		limit = 1
	}
	order := make([]int, len(rankA))
	for idx, r := range rankA {
		order[r] = idx
	}
	var b strings.Builder
	shown, high := 0, -1
	highIdx := -1
	for _, idx := range order {
		if rankB[idx] > high {
			high, highIdx = rankB[idx], idx
			continue
		}
		if shown >= limit {
			fmt.Fprintf(&b, "and more pairs like it\n")
			break
		}
		fmt.Fprintf(&b, "row %d: %s comes before %s under one rule and after it under the other\n",
			keys.rows[highIdx], quoted(keys.texts[highIdx]), quoted(keys.texts[idx]))
		shown++
	}
	return strings.TrimRight(b.String(), "\n")
}

// --- the page walk ----------------------------------------------------------

// evaluatePaging runs the keyset walk the request asked for and reports what it
// did.
func evaluatePaging(cfg PageConfig, consumers ConsumerSet, keys *keyIndex,
	readings map[string][]Reading, settings ReadSettings, rep *Report,
	add func(string, bool, Finding)) {

	if cfg.Mode == "" || cfg.Mode == PageOff {
		rep.PageNote = "no page walk was asked for"
		return
	}
	sortC, okSort := consumers.Lookup(cfg.SortConsumer)
	cursorC, okCursor := consumers.Lookup(cfg.CursorConsumer)
	switch {
	case !okSort:
		rep.PageNote = fmt.Sprintf("there is no consumer called %s to ORDER BY", quoted(cfg.SortConsumer))
		return
	case !okCursor:
		rep.PageNote = fmt.Sprintf("there is no consumer called %s to compare the cursor under", quoted(cfg.CursorConsumer))
		return
	case !sortC.Active || !cursorC.Active:
		rep.PageNote = "one of the two consumers named has been retired, so the walk was not run"
		return
	case !sortC.Computable() || !cursorC.Computable():
		rep.PageNote = "one of the two consumers named has a reading rule this build has no engine for"
		return
	case sortC.Code == cursorC.Code:
		rep.PageNote = "the ORDER BY and the cursor comparison name the same consumer, so nothing can diverge"
		return
	case len(keys.texts) > settings.PageWalkMaxKeys:
		rep.PageNote = fmt.Sprintf("this file has %d distinct keys and one walk covers %d, so the walk was not run",
			len(keys.texts), settings.PageWalkMaxKeys)
		return
	}

	sortReadings := readings[sortC.Code]
	cursorReadings := readings[cursorC.Code]
	if sortReadings == nil {
		sortReadings = keys.readUnder(sortC.Value)
	}
	if cursorReadings == nil {
		cursorReadings = keys.readUnder(cursorC.Value)
	}
	if readableCount(sortReadings) == 0 || readableCount(cursorReadings) == 0 {
		rep.PageNote = "one of the two consumers named reads no value at all from this column, " +
			"so it has no order of its own here and the walk was not run"
		return
	}

	walk := WalkPages(cfg, sortC.Order, cursorC.Order, sortReadings, cursorReadings, PageWalkComparisons)
	if !walk.Ran {
		rep.PageNote = walk.NotRunReason
		return
	}
	rep.PageNote = fmt.Sprintf("%s served over %s, ordering by %s and comparing the cursor under %s",
		plural(walk.Pages, "page", "pages"), plural(len(keys.texts), "distinct key", "distinct keys"),
		quoted(sortC.Code), quoted(cursorC.Code))
	inRollup := sortC.Verified() && cursorC.Verified()

	if n := walk.SkippedCount(); n > 0 {
		rows := keys.rowsFor(walk.Skipped)
		add(RulePageSkip, inRollup, Finding{
			ConsumerCode: sortC.Code, OtherConsumer: cursorC.Code,
			Row: keys.rows[walk.Skipped[0]], Line: keys.lines[walk.Skipped[0]], AffectedRows: rows,
			Detail: fmt.Sprintf("paging %d at a time, ordering by %s and comparing the cursor "+
				"under %s, %s %s never served at all, covering %s",
				cfg.Size, quoted(sortC.Code), quoted(cursorC.Code),
				plural(n, "key", "keys"), isAre(n), plural(rows, "row", "rows")),
			Evidence: keys.evidenceFor(walk.Skipped, settings.ExampleKeys, func(int) string {
				return "no page ever contains it"
			}),
		})
	}
	if n := walk.DuplicatedCount(); n > 0 {
		rows := keys.rowsFor(walk.Duplicated)
		detail := fmt.Sprintf("paging %d at a time, ordering by %s and comparing the cursor "+
			"under %s, %s %s served on more than one page, covering %s",
			cfg.Size, quoted(sortC.Code), quoted(cursorC.Code),
			plural(n, "key", "keys"), isAre(n), plural(rows, "row", "rows"))
		if cfg.Mode == PageSingle {
			detail = fmt.Sprintf("paging %d at a time, with the server ordering by %s and the "+
				"reader believing %s, %s %s served on more than one page, covering %s; in this "+
				"configuration a key can be served twice and cannot be skipped",
				cfg.Size, quoted(sortC.Code), quoted(cursorC.Code),
				plural(n, "key", "keys"), isAre(n), plural(rows, "row", "rows"))
		}
		add(RulePageDuplicate, inRollup, Finding{
			ConsumerCode: sortC.Code, OtherConsumer: cursorC.Code,
			Row: keys.rows[walk.Duplicated[0]], Line: keys.lines[walk.Duplicated[0]], AffectedRows: rows,
			Detail: detail,
			Evidence: keys.evidenceFor(walk.Duplicated, settings.ExampleKeys, func(i int) string {
				return fmt.Sprintf("served on %s", plural(walk.Served[i], "page", "pages"))
			}),
		})
	}
	if walk.Stopped {
		detail := fmt.Sprintf("the walk did not finish: %s. It served %s before it was stopped, "+
			"so the counts beside it are a floor and not a total",
			walk.StoppedReason, plural(walk.Pages, "page", "pages"))
		if n := walk.UnreachedCount(); n > 0 {
			detail += fmt.Sprintf(", and %s not yet been served when it stopped. "+
				"Those are not skips: the walk stopped, so what a later page would have "+
				"served is not known", plural(n, "key had", "keys had"))
		}
		add(RulePageNoProgress, inRollup, Finding{
			ConsumerCode: sortC.Code, OtherConsumer: cursorC.Code,
			AffectedRows: keys.rowsFor(walk.Unreached),
			Detail:       detail,
			Evidence: "a walk that was cut short is reported as cut short; it is never reported " +
				"as a walk that found nothing, and it is never reported as a walk that skipped something",
		})
	}
}

// --- small helpers ----------------------------------------------------------

func quoted(s string) string { return strconv.Quote(s) }

func quotedList(items []string) string {
	if len(items) == 0 {
		return "no columns at all"
	}
	out := make([]string, 0, len(items))
	for _, s := range items {
		out = append(out, quoted(s))
	}
	return strings.Join(out, ", ")
}

// readableCount is how many of these readings the consumer could read at all.
func readableCount(readings []Reading) int {
	n := 0
	for _, r := range readings {
		if r.Ok {
			n++
		}
	}
	return n
}

// verb agrees a verb with the count that comes before it. A report that says
// "1 cell come back" reads like a report nobody proof-read, and a reader who
// notices that wonders what else nobody checked.
func verb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// isAre is the commonest of those.
func isAre(n int) string { return verb(n, "is", "are") }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
