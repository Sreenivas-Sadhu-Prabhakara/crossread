package domain

// This file is the whole of the calculation. It imports nothing but the rest of
// this package: no pgx, no net/http, no database/sql. Everything it needs is
// passed in, so every figure the app ever shows can be reproduced in a test
// with no database running.

// Overflow guards. A billed quantity and a unit rate are multiplied in int64,
// so both are bounded well below the point where the product could wrap. The
// same bounds are column constraints in db/migrations/0001_init.sql, so the
// domain rejects an out-of-range value with a named field before the column
// rejects it with a driver error.
const (
	// MaxRatePaise is the highest unit rate the app will carry: Rs 1,00,00,000
	// per unit.
	MaxRatePaise int64 = 1_000_000_000
	// MaxQuantityMilli is the highest quantity one line will carry: 1,000,000
	// units.
	MaxQuantityMilli int64 = 1_000_000_000
)

// QuantityAdjustment is what a rate's quantity rules did to a requested
// quantity, and which rule did it.
//
// At most one of NotBillable, ClampedAtMaximum, MinimumApplied and
// RoundedUpToStep is true, and the true one names the rule that decided
// BilledMilli. A quantity that hit a boundary must never be rendered as an
// ordinary number: it is a different figure from the one that was asked for,
// and the screen has to say so.
type QuantityAdjustment struct {
	RequestedMilli int64
	BilledMilli    int64

	// NotBillable is the low boundary: nothing to bill. BilledMilli is 0 and no
	// minimum has been applied, because applying a minimum to a quantity of
	// nothing would invent a charge.
	NotBillable bool
	// ClampedAtMaximum is the high boundary: the rate's maximum decided the
	// billed quantity, and it is below what was asked for.
	ClampedAtMaximum bool
	// MinimumApplied means the rate's minimum decided the billed quantity.
	MinimumApplied bool
	// RoundedUpToStep means the rate's billing step decided the billed quantity.
	RoundedUpToStep bool
}

// Adjusted reports whether the billed quantity differs from the requested one
// for any reason.
func (a QuantityAdjustment) Adjusted() bool {
	return a.NotBillable || a.ClampedAtMaximum || a.MinimumApplied || a.RoundedUpToStep
}

// BillQuantity applies a rate's quantity rules to a requested quantity.
//
// The rules are applied in this order, and each one that fires clears the flags
// of the rules before it, because only the last rule to touch the number
// decided it:
//
//  1. requested <= 0            -> NotBillable, billed 0
//  2. round up to the step      -> RoundedUpToStep
//  3. raise to the minimum      -> MinimumApplied
//  4. lower to the maximum      -> ClampedAtMaximum
//  5. result still <= 0         -> NotBillable, billed 0
//
// Step 5 is reachable: a rate whose maximum is zero clamps everything to zero,
// and a zero quantity billed silently at a positive rate would be a charge of
// nothing presented as a charge.
func BillQuantity(r Rate, requestedMilli int64) QuantityAdjustment {
	adj := QuantityAdjustment{RequestedMilli: requestedMilli}

	if requestedMilli <= 0 {
		adj.NotBillable = true
		return adj
	}

	// The column constraint keeps the step above zero. If a row ever arrives
	// without it, bill in whole thousandths rather than divide by zero.
	step := r.StepQtyMilli
	if step <= 0 {
		step = 1
	}

	billed := ceilToStep(requestedMilli, step)
	adj.RoundedUpToStep = billed > requestedMilli

	if billed < r.MinQtyMilli {
		billed = r.MinQtyMilli
		adj.MinimumApplied = true
		adj.RoundedUpToStep = false
	}

	if billed > r.MaxQtyMilli {
		billed = r.MaxQtyMilli
		adj.ClampedAtMaximum = true
		adj.MinimumApplied = false
		adj.RoundedUpToStep = false
	}

	if billed <= 0 {
		return QuantityAdjustment{RequestedMilli: requestedMilli, NotBillable: true}
	}

	adj.BilledMilli = billed
	return adj
}

// ceilToStep rounds q up to the next whole multiple of step. Both arguments
// must be positive.
func ceilToStep(q, step int64) int64 {
	whole := q / step
	if q%step != 0 {
		whole++
	}
	return whole * step
}

// LineAmountPaise is the money a billed quantity at a unit rate comes to.
//
// The quantity is in thousandths, so the product is divided by 1000. Integer
// division truncates, which drops any fraction of a paisa: the computed amount
// is therefore never more than the exact product, and rounding can only ever
// favour the customer.
func LineAmountPaise(billedMilli, ratePaise int64) int64 {
	if billedMilli <= 0 || ratePaise <= 0 {
		return 0
	}
	return billedMilli * ratePaise / QuantityScale
}

// QuoteLineInput is one line to be priced: a rate, taken from the rate card,
// and how much of it was asked for.
type QuoteLineInput struct {
	Rate          Rate
	Description   string
	QuantityMilli int64
}

// QuoteInput is everything the calculation needs. Nothing else is read: there
// is no clock, no database and no global state in here, so the same input
// always produces the same quote.
type QuoteInput struct {
	JobDate  Date
	Settings PricingSettings
	Lines    []QuoteLineInput
}

// QuoteLine is one priced line.
type QuoteLine struct {
	LineNo              int
	RateCode            string
	Label               string
	Description         string
	Unit                string
	QuantityMilli       int64
	BilledQuantityMilli int64
	UnitRatePaise       int64
	AmountPaise         int64
	MinimumApplied      bool
	RoundedUpToStep     bool
	ClampedAtMaximum    bool
	NotBillable         bool
}

// Quote is a priced job.
//
// OK is false whenever there is no price to show. When OK is false, TotalPaise
// is zero and Note carries the neutral wording the screen shows instead: a job
// with nothing billable on it gets no figure at all, not a figure computed from
// nothing.
type Quote struct {
	Lines              []QuoteLine
	SubtotalPaise      int64
	MinimumChargePaise int64
	MinimumApplied     bool
	TotalPaise         int64
	BillableLines      int
	ValidUntil         Date
	OK                 bool
	Note               string
}

// Neutral wordings for the states that have no price.
const (
	NoteNoLines       = "No line items entered — no price to show."
	NoteNothingToBill = "No line item has a billable quantity — no price to show."
)

// PriceJob prices a job: every line is billed at its rate's quantity rules, the
// line amounts are summed, and the shop's minimum charge is applied to the
// total if the lines came to less than it.
//
// The minimum charge is applied to the job, never to a line, and never to a job
// with nothing billable on it.
func PriceJob(in QuoteInput) Quote {
	q := Quote{
		MinimumChargePaise: in.Settings.MinimumJobChargePaise,
		ValidUntil:         in.JobDate.AddDays(in.Settings.QuoteValidityDays),
		Lines:              make([]QuoteLine, 0, len(in.Lines)),
	}

	for i, li := range in.Lines {
		adj := BillQuantity(li.Rate, li.QuantityMilli)
		line := QuoteLine{
			LineNo:              i + 1,
			RateCode:            li.Rate.Code,
			Label:               li.Rate.Label,
			Description:         li.Description,
			Unit:                li.Rate.Unit,
			QuantityMilli:       li.QuantityMilli,
			BilledQuantityMilli: adj.BilledMilli,
			UnitRatePaise:       li.Rate.RatePaise,
			AmountPaise:         LineAmountPaise(adj.BilledMilli, li.Rate.RatePaise),
			MinimumApplied:      adj.MinimumApplied,
			RoundedUpToStep:     adj.RoundedUpToStep,
			ClampedAtMaximum:    adj.ClampedAtMaximum,
			NotBillable:         adj.NotBillable,
		}
		if !line.NotBillable {
			q.BillableLines++
			q.SubtotalPaise += line.AmountPaise
		}
		q.Lines = append(q.Lines, line)
	}

	// Degenerate inputs get a neutral state, never a computed verdict.
	if len(in.Lines) == 0 {
		q.Note = NoteNoLines
		return q
	}
	if q.BillableLines == 0 {
		q.Note = NoteNothingToBill
		return q
	}

	q.OK = true
	q.TotalPaise = q.SubtotalPaise
	if q.MinimumChargePaise > 0 && q.SubtotalPaise < q.MinimumChargePaise {
		q.TotalPaise = q.MinimumChargePaise
		q.MinimumApplied = true
	}
	return q
}
