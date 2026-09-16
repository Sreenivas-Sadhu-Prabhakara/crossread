package domain

import "strings"

// An exact decimal numeral, held as a sign, the significant digits and a power
// of ten, so that two numerals can be compared for being the same NUMBER rather
// than the same spelling.
//
// This is the whole reason the app can say "this cell came back as a different
// number" without ever saying it about a cell that merely came back spelled
// differently. "1.10" and "1.1" are the same number; "9007199254740993" and
// "9007199254740992" are not, and no amount of formatting makes them so.
//
// Nothing here uses floating point. The point of the type is to be the fixed
// reference the floating-point regimes are measured against.
type decimal struct {
	neg bool
	// digits are the significant digits with no leading and no trailing zero.
	// The empty string is zero, and zero is never negative here.
	digits string
	// exp is the power of ten the digits are multiplied by:
	// value = digits * 10^exp.
	exp int
}

// maxDecimalDigits bounds what parseDecimal will accept, so a pathological cell
// cannot make the rest of this package do unbounded work. A numeral with more
// significant digits than this is refused rather than truncated: a truncated
// numeral compared against its own source would report a change this app
// invented.
const maxDecimalDigits = 400

// maxDecimalExponent bounds the exponent for the same reason. It is well past
// the range of a 64-bit floating-point number, so nothing a consumer can read
// is refused by it.
const maxDecimalExponent = 4000

// isZero reports whether the numeral is zero.
func (d decimal) isZero() bool { return d.digits == "" }

// equal reports whether two numerals are the same number.
func (d decimal) equal(o decimal) bool {
	if d.isZero() || o.isZero() {
		return d.isZero() && o.isZero()
	}
	return d.neg == o.neg && d.digits == o.digits && d.exp == o.exp
}

// magnitude is the exponent of the leading significant digit: the number of
// places the point sits to the right of it. Two numerals of different magnitude
// disagree from their first digit.
func (d decimal) magnitude() int { return d.exp + len(d.digits) }

// agreeingDigits is how many leading significant digits two numerals share.
//
// It is the app's measure of how far apart two readings of the same cell are,
// and it is a RELATIVE measure on purpose: a cell that comes back
// 9007199254740992 instead of 9007199254740993 agrees to fifteen digits and
// matters far less than one that comes back 1e+21 instead of 999999999999999999999
// -- even though the second difference is smaller in absolute terms nowhere.
// Different signs, different magnitudes, or one numeral being zero and the
// other not, all agree on nothing.
func agreeingDigits(a, b decimal) int {
	if a.equal(b) {
		return len(a.digits)
	}
	if a.isZero() || b.isZero() || a.neg != b.neg || a.magnitude() != b.magnitude() {
		return 0
	}
	n := 0
	for n < len(a.digits) && n < len(b.digits) && a.digits[n] == b.digits[n] {
		n++
	}
	return n
}

// parseDecimal reads a decimal numeral exactly.
//
// It accepts what a delimited file actually carries -- an optional sign, digits
// with an optional point, and an optional decimal exponent -- and nothing else.
// In particular it refuses the three spellings Go's own parser accepts that no
// consumer of a CSV file would ever mean: a hexadecimal float, "Inf" and "NaN".
// A parser that quietly accepted "Inf" would let a cell reading "Infinity" join
// a column total.
func parseDecimal(s string) (decimal, bool) {
	if s == "" {
		return decimal{}, false
	}
	i := 0
	neg := false
	if s[i] == '+' || s[i] == '-' {
		neg = s[i] == '-'
		i++
	}
	var intPart, fracPart strings.Builder
	sawDigit := false
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		intPart.WriteByte(s[i])
		sawDigit = true
		i++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			fracPart.WriteByte(s[i])
			sawDigit = true
			i++
		}
	}
	if !sawDigit {
		return decimal{}, false
	}
	exp := 0
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		expNeg := false
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			expNeg = s[i] == '-'
			i++
		}
		expDigits := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			if exp <= maxDecimalExponent {
				exp = exp*10 + int(s[i]-'0')
			}
			expDigits++
			i++
		}
		if expDigits == 0 {
			return decimal{}, false
		}
		if expNeg {
			exp = -exp
		}
	}
	if i != len(s) {
		return decimal{}, false
	}

	digits := intPart.String() + fracPart.String()
	exp -= fracPart.Len()

	// Strip leading zeros, then trailing zeros, carrying the exponent. The
	// length guard is applied to what is left, so a numeral written with a long
	// run of leading zeros is not refused for digits that carry no value.
	lead := 0
	for lead < len(digits) && digits[lead] == '0' {
		lead++
	}
	digits = digits[lead:]
	trail := len(digits)
	for trail > 0 && digits[trail-1] == '0' {
		trail--
	}
	exp += len(digits) - trail
	digits = digits[:trail]

	if digits == "" {
		return decimal{}, true // a zero, however it was spelled
	}
	if len(digits) > maxDecimalDigits {
		return decimal{}, false
	}
	if exp > maxDecimalExponent || exp < -maxDecimalExponent {
		return decimal{}, false
	}
	return decimal{neg: neg, digits: digits, exp: exp}, true
}

// plain renders the numeral without an exponent, which is how a finding shows
// it. Zero is "0".
func (d decimal) plain() string {
	if d.isZero() {
		return "0"
	}
	var b strings.Builder
	if d.neg {
		b.WriteByte('-')
	}
	switch {
	case d.exp >= 0:
		b.WriteString(d.digits)
		b.WriteString(strings.Repeat("0", d.exp))
	case -d.exp < len(d.digits):
		cut := len(d.digits) + d.exp
		b.WriteString(d.digits[:cut])
		b.WriteByte('.')
		b.WriteString(d.digits[cut:])
	default:
		b.WriteString("0.")
		b.WriteString(strings.Repeat("0", -d.exp-len(d.digits)))
		b.WriteString(d.digits)
	}
	return b.String()
}

// roundToScale rounds the numeral to scale decimal places, taking a half away
// from zero, and reports the result as a count of units at that scale.
//
// Half away from zero is the rule a fixed-point column applies, and it is the
// rule people expect from a receipt: 1.005 at two places is 1.01, not 1.00.
// Rounding to even -- what a binary floating-point addition does -- is a
// different answer, and telling the two apart is part of what this app is for.
//
// The second return is false when the result does not fit in an int64, which is
// how the caller learns a value is out of range for the column it was going
// into.
func (d decimal) roundToScale(scale int) (int64, bool) {
	if d.isZero() {
		return 0, true
	}
	// Digits at the target scale: value * 10^scale, as an integer.
	shift := d.exp + scale
	digits := d.digits
	var units string
	roundUp := false
	switch {
	case shift >= 0:
		if shift > maxDecimalDigits {
			return 0, false
		}
		units = digits + strings.Repeat("0", shift)
	case -shift >= len(digits):
		// Everything is below the target scale.
		units = "0"
		// The first dropped digit sits at position -shift-len(digits) zeros in.
		if -shift == len(digits) {
			roundUp = digits[0] >= '5'
		}
	default:
		cut := len(digits) + shift
		units = digits[:cut]
		roundUp = digits[cut] >= '5'
	}
	n, ok := parseUnits(units)
	if !ok {
		return 0, false
	}
	if roundUp {
		if n == maxInt64Units {
			return 0, false
		}
		n++
	}
	if d.neg {
		return -n, true
	}
	return n, true
}

// maxInt64Units is the largest magnitude parseUnits will return.
const maxInt64Units int64 = 9223372036854775807

// parseUnits reads a run of digits into an int64, reporting overflow rather
// than wrapping.
func parseUnits(digits string) (int64, bool) {
	var n int64
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		if n > (maxInt64Units-int64(c-'0'))/10 {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}

// formatUnits renders a count of units at the given scale as a plain decimal
// numeral with exactly that many places.
func formatUnits(units int64, scale int) string {
	neg := units < 0
	var mag uint64
	if neg {
		mag = uint64(-(units + 1)) + 1
	} else {
		mag = uint64(units)
	}
	digits := formatUint(mag)
	for len(digits) <= scale {
		digits = "0" + digits
	}
	out := digits[:len(digits)-scale]
	if scale > 0 {
		out += "." + digits[len(digits)-scale:]
	}
	if neg {
		out = "-" + out
	}
	return out
}

// formatUint renders an unsigned integer in base ten.
func formatUint(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
