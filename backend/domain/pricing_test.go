package domain

import "testing"

// labourHour mirrors the seeded rate the tests lean on: Rs 250.00 an hour,
// billed in half hours, never under one hour, never over twelve on one line.
func labourHour() Rate {
	return Rate{
		Code: "labour_hour", Label: "Labour, per hour", Unit: "hour",
		RatePaise: 25000, MinQtyMilli: 1000, StepQtyMilli: 500, MaxQtyMilli: 12000,
		Active: true, Source: SourceSeed,
	}
}

// TestBillQuantity covers every branch that can reach a boundary. There is one
// case per branch, including both ends: a quantity that comes out at zero and a
// quantity that comes out clamped at the maximum. A quantity that hit a
// boundary and was reported as an ordinary number would be a wrong figure
// presented as a fact, so each case asserts the flags as well as the number.
func TestBillQuantity(t *testing.T) {
	wide := labourHour()
	wide.MinQtyMilli = 0
	wide.MaxQtyMilli = 1000000

	stepPastMax := labourHour()
	stepPastMax.MaxQtyMilli = 11800 // 11.800, not a multiple of the 0.5 step

	minAboveMax := labourHour()
	minAboveMax.MinQtyMilli = 8000
	minAboveMax.MaxQtyMilli = 4000 // bad data the column constraint rejects

	zeroMax := labourHour()
	zeroMax.MinQtyMilli = 0
	zeroMax.MaxQtyMilli = 0

	noStep := labourHour()
	noStep.StepQtyMilli = 0 // bad data the column constraint rejects

	tests := []struct {
		name      string
		rate      Rate
		requested int64
		want      QuantityAdjustment
	}{
		{
			name: "exact multiple inside the bounds is billed as asked",
			rate: labourHour(), requested: 4500,
			want: QuantityAdjustment{RequestedMilli: 4500, BilledMilli: 4500},
		},
		{
			name: "part of a step rounds up to the next step",
			rate: labourHour(), requested: 2200,
			want: QuantityAdjustment{RequestedMilli: 2200, BilledMilli: 2500, RoundedUpToStep: true},
		},
		{
			name: "below the minimum is raised to the minimum, and the step flag does not also claim it",
			rate: labourHour(), requested: 200,
			want: QuantityAdjustment{RequestedMilli: 200, BilledMilli: 1000, MinimumApplied: true},
		},
		{
			name: "exactly the minimum is not reported as adjusted",
			rate: labourHour(), requested: 1000,
			want: QuantityAdjustment{RequestedMilli: 1000, BilledMilli: 1000},
		},
		{
			name: "above the maximum is clamped at the maximum",
			rate: labourHour(), requested: 20000,
			want: QuantityAdjustment{RequestedMilli: 20000, BilledMilli: 12000, ClampedAtMaximum: true},
		},
		{
			name: "exactly the maximum is not reported as clamped",
			rate: labourHour(), requested: 12000,
			want: QuantityAdjustment{RequestedMilli: 12000, BilledMilli: 12000},
		},
		{
			name: "step rounding that crosses the maximum reports the clamp, not the step",
			rate: stepPastMax, requested: 11700,
			want: QuantityAdjustment{RequestedMilli: 11700, BilledMilli: 11800, ClampedAtMaximum: true},
		},
		{
			name: "a maximum below the minimum reports the clamp, not the minimum",
			rate: minAboveMax, requested: 1000,
			want: QuantityAdjustment{RequestedMilli: 1000, BilledMilli: 4000, ClampedAtMaximum: true},
		},
		{
			name: "zero is not billable",
			rate: labourHour(), requested: 0,
			want: QuantityAdjustment{RequestedMilli: 0, NotBillable: true},
		},
		{
			name: "a negative quantity is not billable and no minimum is invented for it",
			rate: labourHour(), requested: -500,
			want: QuantityAdjustment{RequestedMilli: -500, NotBillable: true},
		},
		{
			name: "a rate whose maximum is zero bills nothing rather than zero units at a price",
			rate: zeroMax, requested: 3000,
			want: QuantityAdjustment{RequestedMilli: 3000, NotBillable: true},
		},
		{
			name: "a rate with no billing step falls back to thousandths rather than dividing by zero",
			rate: noStep, requested: 2201,
			want: QuantityAdjustment{RequestedMilli: 2201, BilledMilli: 2201},
		},
		{
			name: "a rate with no minimum bills the exact quantity",
			rate: wide, requested: 500,
			want: QuantityAdjustment{RequestedMilli: 500, BilledMilli: 500},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := BillQuantity(tc.rate, tc.requested)
			if got != tc.want {
				t.Fatalf("BillQuantity(%q, %d)\n got %+v\nwant %+v", tc.rate.Code, tc.requested, got, tc.want)
			}
			flags := 0
			for _, f := range []bool{got.NotBillable, got.ClampedAtMaximum, got.MinimumApplied, got.RoundedUpToStep} {
				if f {
					flags++
				}
			}
			if flags > 1 {
				t.Fatalf("%d adjustment flags set at once: %+v", flags, got)
			}
			if got.NotBillable && got.BilledMilli != 0 {
				t.Fatalf("not billable but billed %d", got.BilledMilli)
			}
		})
	}
}

func TestLineAmountPaise(t *testing.T) {
	tests := []struct {
		name      string
		billed    int64
		ratePaise int64
		wantPaise int64
	}{
		{"three sheets at 1200.00", 3000, 120000, 360000},
		{"four and a half hours at 250.00", 4500, 25000, 112500},
		{"eighteen feet at 40.00", 18000, 4000, 72000},
		{"one whole unit", 1000, 12345, 12345},
		{"a fraction of a paisa is dropped, never rounded up", 1, 1, 0},
		{"a third of a unit truncates downwards", 333, 100, 33},
		{"zero quantity is zero money", 0, 25000, 0},
		{"a free rate is zero money", 4500, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := LineAmountPaise(tc.billed, tc.ratePaise); got != tc.wantPaise {
				t.Fatalf("LineAmountPaise(%d, %d) = %d, want %d", tc.billed, tc.ratePaise, got, tc.wantPaise)
			}
		})
	}
}

// mustDate parses a fixture date and fails the test rather than discarding the
// error, so a typo in a fixture cannot quietly become the zero date.
func mustDate(t *testing.T, s string) Date {
	t.Helper()
	d, err := ParseDate(s)
	if err != nil {
		t.Fatalf("fixture date %q: %v", s, err)
	}
	return d
}

func demoSettings() PricingSettings {
	return PricingSettings{MinimumJobChargePaise: 50000, QuoteValidityDays: 30}
}

func rate(code string, ratePaise, min, step, max int64) Rate {
	return Rate{Code: code, Label: code, Unit: "unit", RatePaise: ratePaise,
		MinQtyMilli: min, StepQtyMilli: step, MaxQtyMilli: max, Active: true}
}

// TestPriceJob_DemoSeedFigures prices the three jobs in db/seed/demo.sql from
// their inputs and asserts the totals the seed file stores. The seed and the
// calculation therefore cannot drift apart without a test going red.
func TestPriceJob_DemoSeedFigures(t *testing.T) {
	sheet := rate("material_sheet", 120000, 1000, 1000, 100000)
	labour := labourHour()
	edge := rate("edge_finish_ft", 4000, 1000, 1000, 500000)
	delivery := rate("delivery_local", 30000, 1000, 1000, 10000)

	tests := []struct {
		name          string
		jobDate       string
		lines         []QuoteLineInput
		wantSubtotal  int64
		wantTotal     int64
		wantMinimum   bool
		wantValidTill string
	}{
		{
			name: "DEMO-0001 three lines, comfortably over the minimum", jobDate: "2026-01-06",
			lines: []QuoteLineInput{
				{Rate: sheet, QuantityMilli: 3000},
				{Rate: labour, QuantityMilli: 4500},
				{Rate: edge, QuantityMilli: 18000},
			},
			wantSubtotal: 544500, wantTotal: 544500, wantMinimum: false, wantValidTill: "2026-02-05",
		},
		{
			name: "DEMO-0002 one small line, raised to the minimum charge", jobDate: "2026-01-09",
			lines: []QuoteLineInput{
				{Rate: labour, QuantityMilli: 1000},
			},
			wantSubtotal: 25000, wantTotal: 50000, wantMinimum: true, wantValidTill: "2026-02-08",
		},
		{
			name: "DEMO-0003 a quantity rounded up to the billing step", jobDate: "2026-01-13",
			lines: []QuoteLineInput{
				{Rate: labour, QuantityMilli: 2200},
				{Rate: delivery, QuantityMilli: 1000},
			},
			wantSubtotal: 92500, wantTotal: 92500, wantMinimum: false, wantValidTill: "2026-02-12",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			jobDate, err := ParseDate(tc.jobDate)
			if err != nil {
				t.Fatalf("fixture date %q: %v", tc.jobDate, err)
			}
			q := PriceJob(QuoteInput{JobDate: jobDate, Settings: demoSettings(), Lines: tc.lines})
			if !q.OK {
				t.Fatalf("quote not OK: %q", q.Note)
			}
			if q.SubtotalPaise != tc.wantSubtotal {
				t.Errorf("subtotal = %d, want %d", q.SubtotalPaise, tc.wantSubtotal)
			}
			if q.TotalPaise != tc.wantTotal {
				t.Errorf("total = %d, want %d", q.TotalPaise, tc.wantTotal)
			}
			if q.MinimumApplied != tc.wantMinimum {
				t.Errorf("minimumApplied = %v, want %v", q.MinimumApplied, tc.wantMinimum)
			}
			if got := q.ValidUntil.String(); got != tc.wantValidTill {
				t.Errorf("validUntil = %q, want %q", got, tc.wantValidTill)
			}
			if q.BillableLines != len(tc.lines) {
				t.Errorf("billableLines = %d, want %d", q.BillableLines, len(tc.lines))
			}
		})
	}
}

// TestPriceJob_DegenerateInputs asserts the neutral state. A job with nothing
// billable on it must not be handed the minimum charge as though it were a
// price: that would be a computed recommendation built out of nothing.
func TestPriceJob_DegenerateInputs(t *testing.T) {
	jobDate, err := ParseDate("2026-01-06")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		lines    []QuoteLineInput
		wantNote string
	}{
		{"no lines at all", nil, NoteNoLines},
		{"an empty line list", []QuoteLineInput{}, NoteNoLines},
		{
			"every line has a zero quantity",
			[]QuoteLineInput{
				{Rate: labourHour(), QuantityMilli: 0},
				{Rate: labourHour(), QuantityMilli: -3},
			},
			NoteNothingToBill,
		},
		{
			"the only line is on a rate whose maximum is zero",
			[]QuoteLineInput{
				{Rate: rate("dead", 25000, 0, 1000, 0), QuantityMilli: 5000},
			},
			NoteNothingToBill,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q := PriceJob(QuoteInput{JobDate: jobDate, Settings: demoSettings(), Lines: tc.lines})
			if q.OK {
				t.Fatalf("expected a neutral state, got OK with total %d", q.TotalPaise)
			}
			if q.Note != tc.wantNote {
				t.Errorf("note = %q, want %q", q.Note, tc.wantNote)
			}
			if q.TotalPaise != 0 {
				t.Errorf("total = %d, want 0", q.TotalPaise)
			}
			if q.MinimumApplied {
				t.Error("the minimum charge was applied to a job with nothing billable on it")
			}
			if q.BillableLines != 0 {
				t.Errorf("billableLines = %d, want 0", q.BillableLines)
			}
		})
	}
}

// TestPriceJob_UnbillableLineIsKeptAndFlagged: a line that cannot be billed
// still appears on the quote, flagged, so the shopkeeper sees why it is not in
// the total instead of watching it disappear.
func TestPriceJob_UnbillableLineIsKeptAndFlagged(t *testing.T) {
	jobDate := mustDate(t, "2026-01-06")
	q := PriceJob(QuoteInput{
		JobDate:  jobDate,
		Settings: demoSettings(),
		Lines: []QuoteLineInput{
			{Rate: labourHour(), QuantityMilli: 4500},
			{Rate: rate("dead", 25000, 0, 1000, 0), QuantityMilli: 5000},
		},
	})
	if !q.OK {
		t.Fatalf("quote not OK: %q", q.Note)
	}
	if len(q.Lines) != 2 {
		t.Fatalf("got %d lines, want 2", len(q.Lines))
	}
	if !q.Lines[1].NotBillable {
		t.Error("the unbillable line is not flagged")
	}
	if q.Lines[1].AmountPaise != 0 {
		t.Errorf("unbillable line amount = %d, want 0", q.Lines[1].AmountPaise)
	}
	if q.BillableLines != 1 {
		t.Errorf("billableLines = %d, want 1", q.BillableLines)
	}
	if q.SubtotalPaise != 112500 {
		t.Errorf("subtotal = %d, want 112500", q.SubtotalPaise)
	}
}

// TestPriceJob_NoMinimumConfigured: a shop with no minimum charge gets no
// minimum charge, rather than one invented from a missing setting.
func TestPriceJob_NoMinimumConfigured(t *testing.T) {
	jobDate := mustDate(t, "2026-01-06")
	q := PriceJob(QuoteInput{
		JobDate:  jobDate,
		Settings: PricingSettings{},
		Lines:    []QuoteLineInput{{Rate: labourHour(), QuantityMilli: 1000}},
	})
	if !q.OK {
		t.Fatalf("quote not OK: %q", q.Note)
	}
	if q.MinimumApplied {
		t.Error("a minimum was applied although none is configured")
	}
	if q.TotalPaise != 25000 {
		t.Errorf("total = %d, want 25000", q.TotalPaise)
	}
	if got := q.ValidUntil.String(); got != "2026-01-06" {
		t.Errorf("with no validity setting the quote should not outlive its own date; got %q", got)
	}
}

// TestPriceJob_SubtotalExactlyAtMinimum: the boundary is not a raise.
func TestPriceJob_SubtotalExactlyAtMinimum(t *testing.T) {
	jobDate := mustDate(t, "2026-01-06")
	q := PriceJob(QuoteInput{
		JobDate:  jobDate,
		Settings: PricingSettings{MinimumJobChargePaise: 25000},
		Lines:    []QuoteLineInput{{Rate: labourHour(), QuantityMilli: 1000}},
	})
	if q.MinimumApplied {
		t.Error("a subtotal equal to the minimum should not be reported as raised")
	}
	if q.TotalPaise != 25000 {
		t.Errorf("total = %d, want 25000", q.TotalPaise)
	}
}

func TestPricingSettingsFrom(t *testing.T) {
	tests := []struct {
		name string
		in   []Setting
		want PricingSettings
	}{
		{"nothing seeded yet", nil, PricingSettings{}},
		{
			"both settings present",
			[]Setting{
				{Key: SettingMinimumJobChargePaise, ValueInt: 50000},
				{Key: SettingQuoteValidityDays, ValueInt: 30},
			},
			PricingSettings{MinimumJobChargePaise: 50000, QuoteValidityDays: 30},
		},
		{
			"an unknown key is ignored rather than guessed at",
			[]Setting{{Key: "something_else", ValueInt: 99}},
			PricingSettings{},
		},
		{
			"a zero minimum means no minimum",
			[]Setting{{Key: SettingMinimumJobChargePaise, ValueInt: 0}},
			PricingSettings{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := PricingSettingsFrom(tc.in); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSourceHelpers(t *testing.T) {
	if !SourceSeed.Valid() || !SourceUser.Valid() {
		t.Fatal("the two permitted provenance values must be valid")
	}
	if Source("").Valid() || Source("SEED").Valid() {
		t.Fatal("only the two lowercase values are permitted")
	}
	if !SourceSeed.IsDefault() || SourceUser.IsDefault() {
		t.Fatal("only a seed row is still a shipped default")
	}
}
