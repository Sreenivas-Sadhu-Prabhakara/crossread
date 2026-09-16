package domain

import (
	"strconv"
	"strings"
)

// Reading is what one consumer made of one cell.
//
// It is the only place in this package where a cell stops being text, and every
// aggregate above it is built from Readings and nothing else. A Reading never
// says whether the consumer was right to read the cell that way; it says what
// the consumer read, and what it would write back out.
type Reading struct {
	// Text is the cell exactly as the file carries it.
	Text string
	// Canonical is what this consumer would write back out for that cell.
	Canonical string
	// Ok is false when the consumer cannot read the cell at all. A row whose
	// key cell is not Ok never arrives at that consumer.
	Ok bool
	// Reason says why not, when Ok is false, in the consumer's own terms.
	Reason string
	// Numeric is true when the reading is a number this consumer can order and
	// add up.
	Numeric bool

	// exact is the number the cell spells, held exactly, regardless of what the
	// consumer made of it. It is what "did this come back as a different
	// number" is answered against.
	exact   decimal
	hasText bool // exact was readable as a numeral at all

	// canon is Canonical read back as an exact numeral, which is what this
	// reading is ordered by. Ordering on the value the consumer would write out
	// -- rather than on a machine number -- is what lets the browser build,
	// written in another language, order a file exactly as the service does.
	canon    decimal
	hasCanon bool

	// The exact integer behind a whole-number or fixed-point reading, for
	// adding a column up without losing anything, and the binary64 value behind
	// a floating-point one, for adding it up the way that consumer would.
	intOK  bool
	intVal int64
	fltOK  bool
	fltVal float64 // binary64 is the regime being modelled here, not a money type
}

// scaleFixed2 is the number of decimal places ValueFixed2 keeps.
const scaleFixed2 = 2

// sig15Digits is how many significant decimal digits ValueSig15 keeps.
const sig15Digits = 15

// maxFixed2IntegerDigits is how many digits ValueFixed2 allows to the left of
// the point. Eighteen digits in all, two of them after the point, is the
// commonest declared shape for a money column, and the remaining sixteen are
// what a value has to fit in.
const maxFixed2IntegerDigits = 16

// ReadCell reads one cell under one value regime.
//
// Every regime here is a rule stated in words in the corpus and implemented
// once, here. Nothing in this function knows what a consumer is called or what
// product it stands for: it applies the rule the corpus row names, and the app
// never claims more than the rule.
func ReadCell(regime ValueRegime, text string) Reading {
	r := Reading{Text: text}
	trimmed := strings.TrimSpace(text)
	if d, ok := parseDecimal(trimmed); ok {
		r.exact, r.hasText = d, true
	}

	switch regime {
	case ValueText:
		r.Canonical = text
		r.Ok = true
		return r

	case ValueInt64:
		if trimmed == "" {
			r.Reason = "the cell is empty, and a whole-number column has nothing to put in it"
			return r
		}
		v, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			if numErr, isNum := err.(*strconv.NumError); isNum && numErr.Err == strconv.ErrRange {
				r.Reason = "outside the range of a 64-bit whole number"
			} else {
				r.Reason = "not a whole number"
			}
			return r
		}
		r.Canonical = strconv.FormatInt(v, 10)
		r.canon, r.hasCanon = parseDecimal(r.Canonical)
		r.Ok, r.Numeric, r.intOK, r.intVal = true, true, true, v
		return r

	case ValueIEEE754, ValueSig15:
		if trimmed == "" {
			r.Reason = "the cell is empty, and a number column has nothing to put in it"
			return r
		}
		if !r.hasText {
			// Refused here rather than handed to the standard parser, which
			// also accepts "Inf", "NaN" and a hexadecimal float -- three
			// spellings no delimited file means, and each one would otherwise
			// join a column total.
			r.Reason = "not a decimal numeral"
			return r
		}
		f, err := strconv.ParseFloat(trimmed, 64) // binary64: the regime itself
		if err != nil {
			r.Reason = "outside the range of a 64-bit floating-point number"
			return r
		}
		// The shortest form that reads back as the same value, as a plain
		// numeral. Both halves matter. The shortest form is the one every
		// binary64 implementation produces the same digits for; writing it out
		// plainly, rather than in whatever exponent shape a language's
		// formatter prefers, is what makes this app's answer the same answer in
		// the service and in the browser build.
		shortest, ok := parseDecimal(strconv.FormatFloat(f, 'g', -1, 64))
		if !ok {
			r.Reason = "the value could not be written back out as a numeral"
			return r
		}
		if regime == ValueSig15 {
			shortest = shortest.roundToSignificant(sig15Digits)
		}
		r.Canonical = shortest.text()
		r.canon, r.hasCanon = shortest, true
		r.Ok, r.Numeric, r.fltOK, r.fltVal = true, true, true, f
		return r

	case ValueFixed2:
		if trimmed == "" {
			r.Reason = "the cell is empty, and a fixed-point column has nothing to put in it"
			return r
		}
		if !r.hasText {
			r.Reason = "not a decimal numeral"
			return r
		}
		if r.exact.magnitude() > maxFixed2IntegerDigits {
			r.Reason = "more than 16 digits to the left of the point, which does not fit"
			return r
		}
		units, ok := r.exact.roundToScale(scaleFixed2)
		if !ok {
			r.Reason = "too large for a fixed-point column of this width"
			return r
		}
		r.Canonical = formatUnits(units, scaleFixed2)
		r.canon, r.hasCanon = parseDecimal(r.Canonical)
		r.Ok, r.Numeric, r.intOK, r.intVal = true, true, true, units
		return r

	case ValueNone:
		r.Reason = "this build carries no engine for that reading rule"
		return r
	}

	r.Reason = "unknown reading rule " + strconv.Quote(string(regime))
	return r
}

// Rewritten reports whether this consumer would write the cell back out as a
// DIFFERENT NUMBER from the one the file spells, and how many leading
// significant digits the two still share.
//
// It is about the number, never about the spelling. A consumer that turns
// "1.10" into "1.1" has rewritten nothing: the second return is the full digit
// count and the first is false. A consumer that turns "9007199254740993" into
// "9007199254740992" has, and says so with fifteen agreeing digits.
//
// A cell that is not a numeral at all, or that the consumer refused, is not
// rewritten: there is no number to have changed.
func (r Reading) Rewritten() (bool, int) {
	if !r.Ok || !r.Numeric || !r.hasText {
		return false, 0
	}
	got, ok := parseDecimal(strings.TrimSpace(r.Canonical))
	if !ok {
		return false, 0
	}
	if r.exact.equal(got) {
		return false, len(r.exact.digits)
	}
	return true, agreeingDigits(r.exact, got)
}

// Exact is the number the cell spells, rendered without an exponent, and
// whether the cell spells a number at all. It is what a finding shows on the
// left of an arrow.
func (r Reading) Exact() (string, bool) {
	if !r.hasText {
		return "", false
	}
	return r.exact.plain(), true
}

// Identity is the key this reading counts as, under one identity rule.
//
// Two cells with the same identity are one key to that consumer. The value rule
// is deliberately folded in: a consumer that reads a key column as a 64-bit
// float has an identity rule of "the value", and the two cells 9007199254740992
// and 9007199254740993 are then one key, which is the whole point.
//
// The second return is false when this reading has no identity at all, which
// happens when the consumer could not read the cell. Such a row never arrives
// at that consumer and is counted as refused, not as a key of its own: putting
// it in the key set would make the distinct count look right while the rows
// were being dropped.
func Identity(rule IdentityRegime, r Reading) (string, bool) {
	switch rule {
	case IdentityExact:
		return r.Text, true
	case IdentityASCIIFold:
		return asciiFold(r.Text), true
	case IdentityValue:
		if !r.Ok {
			return "", false
		}
		return r.Canonical, true
	}
	return "", false
}

// CompareKeys orders two readings under one ordering rule, returning the usual
// negative, zero or positive.
//
// Every rule here is TOTAL: where the rule itself would call two keys equal,
// the raw bytes break the tie. That is not a detail. A page walk over an order
// with ties is a page walk whose answer depends on which row the database
// happened to return first, and a tool that reported such an answer as a
// property of the file would be reporting a coin toss.
func CompareKeys(rule OrderRegime, a, b Reading) int {
	switch rule {
	case OrderBytes:
		return strings.Compare(a.Text, b.Text)

	case OrderASCIIFold:
		if c := strings.Compare(asciiFold(a.Text), asciiFold(b.Text)); c != 0 {
			return c
		}
		return strings.Compare(a.Text, b.Text)

	case OrderValue:
		// A cell the consumer could not read sorts after every cell it could.
		// It is not "smallest" and it is not "largest": it is not in the
		// ordering at all, and putting it at the end is the one placement that
		// does not pretend otherwise.
		if a.Ok != b.Ok {
			if a.Ok {
				return -1
			}
			return 1
		}
		switch {
		case a.hasCanon && b.hasCanon:
			// The value the consumer would write out, compared as a number.
			if c := a.canon.cmp(b.canon); c != 0 {
				return c
			}
		default:
			if c := strings.Compare(a.Canonical, b.Canonical); c != 0 {
				return c
			}
		}
		return strings.Compare(a.Text, b.Text)
	}
	return strings.Compare(a.Text, b.Text)
}

// asciiFold folds A-Z to a-z and leaves every other byte exactly as it is.
//
// ASCII and nothing more, on purpose. It is what SQLite's NOCASE collation
// does, and a good many older collations with it, and the limit is the
// interesting part: under this rule "STRASSE" and "strasse" are one key while
// "ÄPFEL" and "äpfel" are two. A folder that quietly handled the second case
// would be describing a different collation from the one the corpus row names.
func asciiFold(s string) string {
	hasUpper := false
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		return s
	}
	out := []byte(s)
	for i := range out {
		if out[i] >= 'A' && out[i] <= 'Z' {
			out[i] += 'a' - 'A'
		}
	}
	return string(out)
}

// SortKeysUnder puts plain key texts in the order one rule gives them, reading
// each one as text.
//
// It exists for the fixtures: a real database's ORDER BY hands back a list of
// keys, and this is the list to hold it against.
func SortKeysUnder(rule OrderRegime, keys []string) []string {
	readings := make([]Reading, len(keys))
	for i, k := range keys {
		readings[i] = ReadCell(ValueText, k)
	}
	out := make([]string, 0, len(keys))
	for _, i := range orderIndices(rule, readings) {
		out = append(out, keys[i])
	}
	return out
}
