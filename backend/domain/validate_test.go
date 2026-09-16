package domain

import (
	"strings"
	"testing"
)

func validJobInput(t *testing.T) JobInput {
	t.Helper()
	d := mustDate(t, "2026-01-06")
	return JobInput{
		Reference: "JOB-0001",
		Title:     "A job",
		Customer:  "A customer",
		JobDate:   d,
		Lines: []JobLineInput{
			{RateCode: "labour_hour", QuantityMilli: 4500},
		},
	}
}

func TestJobInputValidate_Accepts(t *testing.T) {
	if errs := validJobInput(t).Validate(); !errs.OK() {
		t.Fatalf("a valid job was rejected: %v", errs)
	}
}

func TestJobInputValidate_Rejects(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*JobInput)
		wantField string
	}{
		{"no reference", func(in *JobInput) { in.Reference = "" }, "reference"},
		{"over-long reference", func(in *JobInput) { in.Reference = strings.Repeat("x", 41) }, "reference"},
		// A real job must not be able to claim the sample marker: the interface
		// labels anything carrying it SAMPLE, so accepting this would put a
		// made-up badge on a genuine customer's quote.
		{
			"reference claiming the sample marker",
			func(in *JobInput) { in.Reference = SampleReferencePrefix + "KITCHEN-JAN" },
			"reference",
		},
		{
			"reference claiming the sample marker in lower case",
			func(in *JobInput) { in.Reference = strings.ToLower(SampleReferencePrefix) + "kitchen-jan" },
			"reference",
		},
		{"no title", func(in *JobInput) { in.Title = "" }, "title"},
		{"over-long title", func(in *JobInput) { in.Title = strings.Repeat("x", 121) }, "title"},
		{"over-long customer", func(in *JobInput) { in.Customer = strings.Repeat("x", 121) }, "customer"},
		{"over-long notes", func(in *JobInput) { in.Notes = strings.Repeat("x", 2001) }, "notes"},
		{"no job date", func(in *JobInput) { in.JobDate = Date{} }, "jobDate"},
		{"no lines", func(in *JobInput) { in.Lines = nil }, "lines"},
		{
			"too many lines",
			func(in *JobInput) {
				in.Lines = make([]JobLineInput, MaxJobLines+1)
				for i := range in.Lines {
					in.Lines[i] = JobLineInput{RateCode: "r" + string(rune('a'+i%26)) + string(rune('a'+i/26)), QuantityMilli: 1000}
				}
			},
			"lines",
		},
		{"line with no rate code", func(in *JobInput) { in.Lines[0].RateCode = "" }, "lines[0].rateCode"},
		{"line with a zero quantity", func(in *JobInput) { in.Lines[0].QuantityMilli = 0 }, "lines[0].quantityMilli"},
		{"line with a negative quantity", func(in *JobInput) { in.Lines[0].QuantityMilli = -1 }, "lines[0].quantityMilli"},
		{
			"line with an absurd quantity",
			func(in *JobInput) { in.Lines[0].QuantityMilli = MaxQuantityMilli + 1 },
			"lines[0].quantityMilli",
		},
		{
			"over-long line description",
			func(in *JobInput) { in.Lines[0].Description = strings.Repeat("x", 201) },
			"lines[0].description",
		},
		{
			"the same rate on two lines",
			func(in *JobInput) {
				in.Lines = append(in.Lines, JobLineInput{RateCode: "labour_hour", QuantityMilli: 1000})
			},
			"lines[1].rateCode",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := validJobInput(t)
			tc.mutate(&in)
			errs := in.Validate()
			if errs.OK() {
				t.Fatalf("expected a rejection on %q, got none", tc.wantField)
			}
			if _, named := errs[tc.wantField]; !named {
				t.Fatalf("expected a rejection naming %q, got %v", tc.wantField, errs)
			}
		})
	}
}

func validRateUpdate() RateUpdate {
	return RateUpdate{Label: "Labour, per hour", Unit: "hour", RatePaise: 25000,
		MinQtyMilli: 1000, StepQtyMilli: 500, MaxQtyMilli: 12000}
}

func TestRateUpdateValidate(t *testing.T) {
	if errs := validRateUpdate().Validate(); !errs.OK() {
		t.Fatalf("a valid rate edit was rejected: %v", errs)
	}

	tests := []struct {
		name      string
		mutate    func(*RateUpdate)
		wantField string
	}{
		{"no label", func(u *RateUpdate) { u.Label = "" }, "label"},
		{"over-long label", func(u *RateUpdate) { u.Label = strings.Repeat("x", 121) }, "label"},
		{"no unit", func(u *RateUpdate) { u.Unit = "" }, "unit"},
		{"over-long unit", func(u *RateUpdate) { u.Unit = strings.Repeat("x", 25) }, "unit"},
		{"negative rate", func(u *RateUpdate) { u.RatePaise = -1 }, "ratePaise"},
		{"absurd rate", func(u *RateUpdate) { u.RatePaise = MaxRatePaise + 1 }, "ratePaise"},
		{"negative minimum", func(u *RateUpdate) { u.MinQtyMilli = -1 }, "minQtyMilli"},
		{"zero step", func(u *RateUpdate) { u.StepQtyMilli = 0 }, "stepQtyMilli"},
		{"negative step", func(u *RateUpdate) { u.StepQtyMilli = -500 }, "stepQtyMilli"},
		{"maximum below minimum", func(u *RateUpdate) { u.MaxQtyMilli = 500 }, "maxQtyMilli"},
		{"absurd maximum", func(u *RateUpdate) { u.MaxQtyMilli = MaxQuantityMilli + 1 }, "maxQtyMilli"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := validRateUpdate()
			tc.mutate(&u)
			errs := u.Validate()
			if _, named := errs[tc.wantField]; !named {
				t.Fatalf("expected a rejection naming %q, got %v", tc.wantField, errs)
			}
		})
	}
}

// A label exactly at the limit in multi-byte characters must be accepted: the
// column constraint counts characters, so counting bytes here would reject a
// Devanagari label the database would have taken.
func TestRateUpdateValidate_CountsCharactersNotBytes(t *testing.T) {
	u := validRateUpdate()
	u.Label = strings.Repeat("क", 120)
	if errs := u.Validate(); !errs.OK() {
		t.Fatalf("a 120-character label was rejected: %v", errs)
	}
	u.Label = strings.Repeat("क", 121)
	if errs := u.Validate(); errs.OK() {
		t.Fatal("a 121-character label was accepted")
	}
}

func TestFieldErrors(t *testing.T) {
	errs := FieldErrors{}
	if !errs.OK() {
		t.Fatal("an empty FieldErrors is OK")
	}
	if err := errs.Err(); err != nil {
		t.Fatalf("an empty FieldErrors must convert to a nil error, got %v", err)
	}

	errs.Add("b", "second")
	errs.Add("a", "first")
	errs.Add("a", "ignored, the first reason for a field wins")
	if errs.OK() {
		t.Fatal("a populated FieldErrors is not OK")
	}
	if errs["a"] != "first" {
		t.Fatalf("a = %q, want the first reason recorded", errs["a"])
	}
	if got, want := errs.Error(), "a: first; b: second"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if errs.Err() == nil {
		t.Fatal("a populated FieldErrors must convert to a non-nil error")
	}
}
