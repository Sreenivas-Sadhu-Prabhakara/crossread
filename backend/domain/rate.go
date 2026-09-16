package domain

import (
	"time"
	"unicode/utf8"
)

// Source records where a row's current values came from. It is the whole of the
// reference-seed merge rule: the seed updates rows that are still 'seed' and
// never touches rows that are 'user', and any write through the app flips a row
// to 'user' permanently.
type Source string

const (
	// SourceSeed marks a row whose values are still the shipped defaults. The
	// reference seed may update it.
	SourceSeed Source = "seed"
	// SourceUser marks a row the shopkeeper has written to. The reference seed
	// must never touch it again.
	SourceUser Source = "user"
)

// Valid reports whether s is one of the two permitted values.
func (s Source) Valid() bool { return s == SourceSeed || s == SourceUser }

// IsDefault reports whether the row still carries shipped values. Every screen
// that shows a reference-seeded figure must show this, so the shopkeeper can
// tell an editable default from their own number at a glance.
func (s Source) IsDefault() bool { return s == SourceSeed }

// Rate is one named unit rate on the rate card: what one hour, one sheet or one
// running foot costs, and the quantity rules that go with it.
//
// MinQtyMilli, StepQtyMilli and MaxQtyMilli are the three quantity rules every
// trade has some form of: the smallest quantity worth billing, the increment
// the quantity is billed in, and the largest one line can carry.
type Rate struct {
	ID           int64
	Code         string
	Label        string
	Unit         string
	RatePaise    int64
	MinQtyMilli  int64
	StepQtyMilli int64
	MaxQtyMilli  int64
	Active       bool
	Source       Source
	UpdatedAt    time.Time
}

// RateUpdate is an edit to one rate-card row. Every field is replaced, so the
// caller sends the whole row back; there is no partial update to reason about.
type RateUpdate struct {
	Label        string
	Unit         string
	RatePaise    int64
	MinQtyMilli  int64
	StepQtyMilli int64
	MaxQtyMilli  int64
}

// Validate checks a rate edit against the same rules the column constraints
// enforce, so the rejection arrives as a 400 naming the field rather than as a
// driver error.
func (u RateUpdate) Validate() FieldErrors {
	errs := FieldErrors{}
	// Rune counts, not byte counts: the column constraints use SQL length(),
	// which counts characters, and a Devanagari label is multi-byte.
	if n := utf8.RuneCountInString(u.Label); n < 1 || n > 120 {
		errs.Add("label", "label must be between 1 and 120 characters")
	}
	if n := utf8.RuneCountInString(u.Unit); n < 1 || n > 24 {
		errs.Add("unit", "unit must be between 1 and 24 characters")
	}
	if u.RatePaise < 0 {
		errs.Add("ratePaise", "rate cannot be negative")
	}
	if u.RatePaise > MaxRatePaise {
		errs.Add("ratePaise", "rate is above the highest rate this app carries")
	}
	if u.MinQtyMilli < 0 {
		errs.Add("minQtyMilli", "minimum quantity cannot be negative")
	}
	if u.StepQtyMilli <= 0 {
		errs.Add("stepQtyMilli", "billing step must be greater than zero")
	}
	if u.MaxQtyMilli < u.MinQtyMilli {
		errs.Add("maxQtyMilli", "maximum quantity cannot be below the minimum quantity")
	}
	if u.MaxQtyMilli > MaxQuantityMilli {
		errs.Add("maxQtyMilli", "maximum quantity is above the highest quantity this app carries")
	}
	return errs
}

// Setting names used by the pricing calculation. A setting missing from the
// database is not an error: the calculation treats it as zero and says so.
const (
	SettingMinimumJobChargePaise = "minimum_job_charge_paise"
	SettingQuoteValidityDays     = "quote_validity_days"
)

// Setting is one whole-job pricing setting. Like Rate it is reference-seeded,
// so it carries provenance.
type Setting struct {
	ID        int64
	Key       string
	Label     string
	Unit      string
	ValueInt  int64
	Source    Source
	UpdatedAt time.Time
}

// PricingSettings is the settings the calculation actually uses, resolved from
// the stored rows.
type PricingSettings struct {
	// MinimumJobChargePaise is the least any job is charged at. Zero means the
	// shop has no minimum, not that the minimum is unknown.
	MinimumJobChargePaise int64
	// QuoteValidityDays is how long a quoted price stands.
	QuoteValidityDays int
}

// PricingSettingsFrom resolves the stored rows into the values the calculation
// needs. Unknown keys are ignored and missing keys stay zero, so a settings
// table that has not been seeded yet produces a price with no minimum rather
// than an error.
func PricingSettingsFrom(settings []Setting) PricingSettings {
	var out PricingSettings
	for _, s := range settings {
		switch s.Key {
		case SettingMinimumJobChargePaise:
			if s.ValueInt > 0 {
				out.MinimumJobChargePaise = s.ValueInt
			}
		case SettingQuoteValidityDays:
			if s.ValueInt > 0 {
				out.QuoteValidityDays = int(s.ValueInt)
			}
		}
	}
	return out
}
