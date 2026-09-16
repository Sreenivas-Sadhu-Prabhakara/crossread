package domain

import (
	"strings"
	"testing"
)

// TestParseDecimalReadsTheNumberAndRefusesTheRest.
//
// The refusals matter as much as the readings. Go's own floating-point parser
// accepts "Inf", "NaN" and a hexadecimal float, and a column total that had
// silently taken one of those in would be wrong in a way nothing downstream
// could see.
func TestParseDecimalReadsTheNumberAndRefusesTheRest(t *testing.T) {
	good := []struct {
		in    string
		plain string
	}{
		{"0", "0"},
		{"-0", "0"},
		{"0.0", "0"},
		{"1", "1"},
		{"007", "7"},
		{"+7", "7"},
		{"1.10", "1.1"},
		{"-1.005", "-1.005"},
		{".5", "0.5"},
		{"1e3", "1000"},
		{"1E3", "1000"},
		{"1.5e-3", "0.0015"},
		{"1e-3", "0.001"},
		{"9007199254740993", "9007199254740993"},
		{"0.000000000000000001", "0.000000000000000001"},
	}
	for _, tc := range good {
		d, ok := parseDecimal(tc.in)
		if !ok {
			t.Errorf("%q was refused", tc.in)
			continue
		}
		if got := d.plain(); got != tc.plain {
			t.Errorf("%q reads as %q, expected %q", tc.in, got, tc.plain)
		}
	}

	bad := []string{"", " ", "abc", "1.2.3", "1e", "1e+", "--1", "1,5", "0x1p3",
		"Inf", "-Inf", "NaN", "1 2", "１", "1_000", "1.5f"}
	for _, in := range bad {
		if _, ok := parseDecimal(in); ok {
			t.Errorf("%q was read as a number", in)
		}
	}
}

// TestDecimalEqualityIsAboutTheNumber.
func TestDecimalEqualityIsAboutTheNumber(t *testing.T) {
	same := [][2]string{{"1.10", "1.1"}, {"007", "7"}, {"1e3", "1000"}, {"-0", "0.0"},
		{"0.50", "5e-1"}}
	for _, p := range same {
		a, _ := parseDecimal(p[0])
		b, _ := parseDecimal(p[1])
		if !a.equal(b) {
			t.Errorf("%q and %q are the same number and were not read as one", p[0], p[1])
		}
	}
	different := [][2]string{{"1.1", "1.2"}, {"9007199254740993", "9007199254740992"},
		{"1", "-1"}, {"1e3", "1e4"}, {"0", "0.0001"}}
	for _, p := range different {
		a, _ := parseDecimal(p[0])
		b, _ := parseDecimal(p[1])
		if a.equal(b) {
			t.Errorf("%q and %q are different numbers and were read as one", p[0], p[1])
		}
	}
}

// TestAgreeingDigitsIsRelative: the measure the rounded-cell examples are
// ranked by has to say that two numbers differing in the second digit are
// further apart than two differing in the fifteenth.
func TestAgreeingDigitsIsRelative(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"9007199254740993", "9007199254740992", 15},
		{"1.005", "1.01", 2},
		{"1000", "2000", 0},
		{"1", "-1", 0},
		{"1", "10", 0},
		{"1.23", "1.23", 3},
		{"0", "1", 0},
		{"123456", "123999", 3},
	}
	for _, tc := range cases {
		a, okA := parseDecimal(tc.a)
		b, okB := parseDecimal(tc.b)
		if !okA || !okB {
			t.Fatalf("fixture %q/%q did not parse", tc.a, tc.b)
		}
		if got := agreeingDigits(a, b); got != tc.want {
			t.Errorf("%q and %q agree to %d digits, expected %d", tc.a, tc.b, got, tc.want)
		}
	}
}

// TestRoundToScaleTakesTiesAwayFromZero is the rule a fixed-point column
// applies, and the one a binary floating-point sum does not.
func TestRoundToScaleTakesTiesAwayFromZero(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"1.005", "1.01"},
		{"-1.005", "-1.01"},
		{"1.004", "1.00"},
		{"2.675", "2.68"},
		{"0.005", "0.01"},
		{"-0.005", "-0.01"},
		{"0.004", "0.00"},
		{"0.0004", "0.00"},
		{"9.999", "10.00"},
		{"10", "10.00"},
		{"0", "0.00"},
	}
	for _, tc := range cases {
		d, ok := parseDecimal(tc.in)
		if !ok {
			t.Fatalf("fixture %q did not parse", tc.in)
		}
		units, ok := d.roundToScale(2)
		if !ok {
			t.Errorf("%q did not fit", tc.in)
			continue
		}
		if got := formatUnits(units, 2); got != tc.want {
			t.Errorf("%q rounds to %q, expected %q", tc.in, got, tc.want)
		}
	}
}

// TestRewrittenSeparatesSpellingFromValue.
func TestRewrittenSeparatesSpellingFromValue(t *testing.T) {
	cases := []struct {
		regime  ValueRegime
		in      string
		changed bool
	}{
		{ValueIEEE754, "1.10", false},
		{ValueIEEE754, "007", false},
		{ValueIEEE754, "1e3", false},
		{ValueIEEE754, "9007199254740993", true},
		{ValueSig15, "1234567890123456", true},
		{ValueSig15, "0.1", false},
		{ValueInt64, "007", false},
		{ValueInt64, "42", false},
		{ValueFixed2, "10", false},
		{ValueFixed2, "10.00", false},
		{ValueFixed2, "1.005", true},
		{ValueText, "anything", false},
	}
	for _, tc := range cases {
		r := ReadCell(tc.regime, tc.in)
		got, _ := r.Rewritten()
		if got != tc.changed {
			t.Errorf("%s reading %q: rewritten=%v, expected %v (canonical %q)",
				tc.regime, tc.in, got, tc.changed, r.Canonical)
		}
	}
}

// TestUnknownRegimeIsRefusedNotGuessed: a regime with no engine reads nothing,
// rather than falling back to something nobody asked for.
func TestUnknownRegimeIsRefusedNotGuessed(t *testing.T) {
	for _, regime := range []ValueRegime{ValueNone, ValueRegime("float128"), ValueRegime("")} {
		r := ReadCell(regime, "42")
		if r.Ok {
			t.Errorf("%q read the cell anyway, as %q", regime, r.Canonical)
		}
		if r.Reason == "" {
			t.Errorf("%q refused the cell and did not say why", regime)
		}
	}
}

// TestIdentityOfARefusedCellIsNotAKey: a row whose key cannot be read does not
// arrive, and counting it as a key of its own would make the distinct count
// look right while the rows were being dropped.
func TestIdentityOfARefusedCellIsNotAKey(t *testing.T) {
	_, ok := Identity(IdentityValue, ReadCell(ValueInt64, "abc"))
	if ok {
		t.Error("a key an int64 reader cannot read was given an identity")
	}
	id, ok := Identity(IdentityExact, ReadCell(ValueInt64, "abc"))
	if !ok || id != "abc" {
		t.Errorf("a byte-exact identity should not care what a number reader made of the cell, got %q %v", id, ok)
	}
}

// TestOrderIsTotal: every rule here has to break its own ties, or a page walk
// over it is a coin toss reported as a property of the file.
func TestOrderIsTotal(t *testing.T) {
	keys := []string{"A", "a", "B", "b", "", "a ", " a", "10", "9"}
	for _, rule := range []OrderRegime{OrderBytes, OrderASCIIFold, OrderValue} {
		readings := readingsOf(ValueText, keys)
		for i := range keys {
			for j := range keys {
				if i == j {
					continue
				}
				c := CompareKeys(rule, readings[i], readings[j])
				back := CompareKeys(rule, readings[j], readings[i])
				if c == 0 {
					t.Errorf("%s calls %q and %q equal", rule, keys[i], keys[j])
				}
				if (c < 0) == (back < 0) {
					t.Errorf("%s is not antisymmetric on %q and %q", rule, keys[i], keys[j])
				}
			}
		}
	}
}

// TestOrderValuePutsRefusedCellsLast: a cell the consumer cannot read is not
// the smallest and not the largest. It is out of the ordering, and the end is
// the one place that does not pretend otherwise.
func TestOrderValuePutsRefusedCellsLast(t *testing.T) {
	got := SortKeysUnder(OrderValue, []string{"10", "abc", "9", "zz"})
	if strings.Join(got, ",") != "10,9,abc,zz" {
		t.Fatalf("got %v", got)
	}
	// Read as text, nothing is refused and the order is the byte order.
	byBytes := SortKeysUnder(OrderBytes, []string{"10", "abc", "9", "zz"})
	if strings.Join(byBytes, ",") != "10,9,abc,zz" {
		t.Fatalf("got %v", byBytes)
	}
}

// TestSettingsFallBackWithoutAnError: a database that has not been seeded yet
// still produces a report.
func TestSettingsFallBackWithoutAnError(t *testing.T) {
	s := ReadSettingsFrom(nil)
	if s.MaxFindings != DefaultMaxFindings || s.MaxFileBytes != DefaultMaxFileBytes ||
		s.MaxRows != DefaultMaxRows || s.ExampleKeys != DefaultExampleKeys ||
		s.PageSize != DefaultPageSize || s.PageWalkMaxKeys != DefaultPageWalkMaxKeys {
		t.Fatalf("%+v", s)
	}
	// A stored value of zero is not a setting of zero: it falls back too.
	s = ReadSettingsFrom([]Setting{{Key: SettingMaxFindings, ValueInt: 0}})
	if s.MaxFindings != DefaultMaxFindings {
		t.Errorf("a zero was taken as a setting")
	}
	s = ReadSettingsFrom([]Setting{{Key: SettingMaxFindings, ValueInt: 7}, {Key: "nonsense", ValueInt: 3}})
	if s.MaxFindings != 7 {
		t.Errorf("a stored setting was ignored")
	}
}

// TestTheReadLimitIsOneTheSavePathCanHonour: a limit a user is shown has to be
// one the app can keep.
func TestTheReadLimitIsOneTheSavePathCanHonour(t *testing.T) {
	if DefaultMaxFileBytes != MaxSourceChars {
		t.Fatalf("the app reads %d bytes and saves %d characters", DefaultMaxFileBytes, MaxSourceChars)
	}
	if errs := ValidateSettingValue(SettingMaxFileBytes, MaxSourceChars+1); errs.OK() {
		t.Error("the read limit can be raised past the length the save path accepts")
	}
	if errs := ValidateSettingValue(SettingMaxFileBytes, MaxSourceChars); !errs.OK() {
		t.Errorf("the read limit cannot be set to the length the save path accepts: %v", errs)
	}
}
