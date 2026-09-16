package domain

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxJobLines caps one job. It exists so a malformed or hostile request cannot
// ask the server to price ten thousand lines.
const MaxJobLines = 200

// SampleReferencePrefix marks a row as made up.
//
// db/seed/demo.sql gives every job it inserts this prefix, and the interface
// shows a SAMPLE marker on any job whose reference carries it. That only means
// anything while the two directions both hold: a made-up job must always carry
// it, and a real one must never be able to. Validate enforces the second half,
// so a shopkeeper cannot save a job that the interface would then label as
// fiction. The first half is checked against the live demo seed by
// scripts/verify.sh.
//
// The Flutter side declares the same string in app/lib/domain/models.dart, and
// the gate fails if the two disagree.
const SampleReferencePrefix = "DEMO-"

// JobLineInput is one requested line of a job: a quantity of one rate-card
// rate. The price is not in here -- it comes from the rate card, so a customer
// cannot be quoted a rate the shop does not have.
type JobLineInput struct {
	RateCode      string
	Description   string
	QuantityMilli int64
}

// JobInput is a job as the shopkeeper entered it.
type JobInput struct {
	Reference string
	Title     string
	Customer  string
	JobDate   Date
	Notes     string
	Lines     []JobLineInput
}

// Validate checks a job against the same rules the column constraints enforce,
// plus the cross-field rules no column constraint can express.
func (in JobInput) Validate() FieldErrors {
	errs := FieldErrors{}

	if n := utf8.RuneCountInString(in.Reference); n < 1 || n > 40 {
		errs.Add("reference", "reference must be between 1 and 40 characters")
	}
	// The sample marker is reserved. Without this, a real customer's quote
	// referenced DEMO-KITCHEN-JAN is accepted and then shown to the shopkeeper
	// under a SAMPLE badge, which is a false statement about their own work.
	if strings.HasPrefix(strings.ToUpper(in.Reference), SampleReferencePrefix) {
		errs.Add("reference", "reference cannot start with "+SampleReferencePrefix+
			", which marks the sample data this app ships with")
	}
	if n := utf8.RuneCountInString(in.Title); n < 1 || n > 120 {
		errs.Add("title", "title must be between 1 and 120 characters")
	}
	if utf8.RuneCountInString(in.Customer) > 120 {
		errs.Add("customer", "customer must be at most 120 characters")
	}
	if utf8.RuneCountInString(in.Notes) > 2000 {
		errs.Add("notes", "notes must be at most 2000 characters")
	}
	if in.JobDate.IsZero() {
		errs.Add("jobDate", "job date is required, as YYYY-MM-DD")
	}
	if len(in.Lines) == 0 {
		errs.Add("lines", "a job needs at least one line item")
	}
	if len(in.Lines) > MaxJobLines {
		errs.Add("lines", "a job can carry at most "+strconv.Itoa(MaxJobLines)+" line items")
	}

	seen := make(map[string]bool, len(in.Lines))
	for i, line := range in.Lines {
		field := "lines[" + strconv.Itoa(i) + "]"
		if n := utf8.RuneCountInString(line.RateCode); n < 1 || n > 64 {
			errs.Add(field+".rateCode", "rate code must be between 1 and 64 characters")
		}
		if utf8.RuneCountInString(line.Description) > 200 {
			errs.Add(field+".description", "description must be at most 200 characters")
		}
		if line.QuantityMilli <= 0 {
			errs.Add(field+".quantityMilli", "quantity must be greater than zero")
		}
		if line.QuantityMilli > MaxQuantityMilli {
			errs.Add(field+".quantityMilli", "quantity is above the highest quantity this app carries")
		}
		if seen[line.RateCode] {
			errs.Add(field+".rateCode", "the same rate appears on more than one line; combine them")
		}
		seen[line.RateCode] = true
	}

	return errs
}

// JobLine is one saved line of a saved job.
//
// Every figure on it is a snapshot taken when the job was priced. A quote given
// to a customer must not change because the rate card was edited afterwards, so
// the line carries the rate it was priced at and the quantity it was billed at,
// not a reference to whatever the rate card says today.
type JobLine struct {
	LineNo              int
	RateCode            string
	Description         string
	Unit                string
	QuantityMilli       int64
	BilledQuantityMilli int64
	UnitRatePaise       int64
	AmountPaise         int64
	MinimumApplied      bool
	RoundedUpToStep     bool
	ClampedAtMaximum    bool
}

// Job is a saved, priced job.
type Job struct {
	ID                 int64
	Reference          string
	Title              string
	Customer           string
	JobDate            Date
	ValidUntil         Date
	Notes              string
	SubtotalPaise      int64
	MinimumChargePaise int64
	MinimumApplied     bool
	TotalPaise         int64
	Source             Source
	CreatedAt          time.Time
	// Lines is populated by GetJob and left empty by ListJobs.
	Lines []JobLine
}
