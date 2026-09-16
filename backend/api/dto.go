// Package api is the HTTP boundary: request and response shapes, validation of
// everything that arrives from a client, and the mapping from domain errors to
// status codes.
//
// It depends on domain.Store, never on the concrete pgx type in backend/store.
package api

import "github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"

// rateDTO is one rate-card row on the wire.
//
// Source is on it deliberately. A screen that shows a reference-seeded figure
// has to show whether it is still the shipped default or the shopkeeper's own
// number, and it can only do that if the API says which.
type rateDTO struct {
	Code         string `json:"code"`
	Label        string `json:"label"`
	Unit         string `json:"unit"`
	RatePaise    int64  `json:"ratePaise"`
	RateDisplay  string `json:"rateDisplay"`
	MinQtyMilli  int64  `json:"minQtyMilli"`
	StepQtyMilli int64  `json:"stepQtyMilli"`
	MaxQtyMilli  int64  `json:"maxQtyMilli"`
	Active       bool   `json:"active"`
	Source       string `json:"source"`
	IsDefault    bool   `json:"isDefault"`
}

func rateToDTO(r domain.Rate) rateDTO {
	return rateDTO{
		Code: r.Code, Label: r.Label, Unit: r.Unit,
		RatePaise: r.RatePaise, RateDisplay: domain.FormatINR(r.RatePaise),
		MinQtyMilli: r.MinQtyMilli, StepQtyMilli: r.StepQtyMilli, MaxQtyMilli: r.MaxQtyMilli,
		Active: r.Active, Source: string(r.Source), IsDefault: r.Source.IsDefault(),
	}
}

func ratesToDTO(rates []domain.Rate) []rateDTO {
	out := make([]rateDTO, 0, len(rates))
	for _, r := range rates {
		out = append(out, rateToDTO(r))
	}
	return out
}

// rateUpdateRequest is the body of PUT /api/rates/{code}. Every field is
// required: the whole row is replaced, so there is no partial update whose
// omitted fields have to be guessed at.
type rateUpdateRequest struct {
	Label        *string `json:"label"`
	Unit         *string `json:"unit"`
	RatePaise    *int64  `json:"ratePaise"`
	MinQtyMilli  *int64  `json:"minQtyMilli"`
	StepQtyMilli *int64  `json:"stepQtyMilli"`
	MaxQtyMilli  *int64  `json:"maxQtyMilli"`
}

// toDomain reports every missing field by name before any of them is read.
func (r rateUpdateRequest) toDomain() (domain.RateUpdate, domain.FieldErrors) {
	errs := domain.FieldErrors{}
	required := map[string]bool{
		"label":        r.Label != nil,
		"unit":         r.Unit != nil,
		"ratePaise":    r.RatePaise != nil,
		"minQtyMilli":  r.MinQtyMilli != nil,
		"stepQtyMilli": r.StepQtyMilli != nil,
		"maxQtyMilli":  r.MaxQtyMilli != nil,
	}
	for field, present := range required {
		if !present {
			errs.Add(field, "this field is required")
		}
	}
	if !errs.OK() {
		return domain.RateUpdate{}, errs
	}
	return domain.RateUpdate{
		Label: *r.Label, Unit: *r.Unit, RatePaise: *r.RatePaise,
		MinQtyMilli: *r.MinQtyMilli, StepQtyMilli: *r.StepQtyMilli, MaxQtyMilli: *r.MaxQtyMilli,
	}, errs
}

// rateActiveRequest is the body of PUT /api/rates/{code}/active. Retiring a
// rate is how a reference row is taken out of use; there is no delete, because
// the next reference seed would put a deleted row back.
type rateActiveRequest struct {
	Active *bool `json:"active"`
}

type settingDTO struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Unit      string `json:"unit"`
	ValueInt  int64  `json:"valueInt"`
	Source    string `json:"source"`
	IsDefault bool   `json:"isDefault"`
}

func settingToDTO(s domain.Setting) settingDTO {
	return settingDTO{
		Key: s.Key, Label: s.Label, Unit: s.Unit, ValueInt: s.ValueInt,
		Source: string(s.Source), IsDefault: s.Source.IsDefault(),
	}
}

func settingsToDTO(settings []domain.Setting) []settingDTO {
	out := make([]settingDTO, 0, len(settings))
	for _, s := range settings {
		out = append(out, settingToDTO(s))
	}
	return out
}

type settingUpdateRequest struct {
	ValueInt *int64 `json:"valueInt"`
}

// lineRequest is one requested line. The price is not in it: it comes from the
// rate card, so a client cannot quote a rate the shop does not have.
type lineRequest struct {
	RateCode      string `json:"rateCode"`
	Description   string `json:"description"`
	QuantityMilli int64  `json:"quantityMilli"`
}

// estimateRequest is the body of POST /api/quotes/estimate: price a job without
// saving it.
type estimateRequest struct {
	JobDate string        `json:"jobDate"`
	Lines   []lineRequest `json:"lines"`
}

// createJobRequest is the body of POST /api/jobs.
type createJobRequest struct {
	Reference string        `json:"reference"`
	Title     string        `json:"title"`
	Customer  string        `json:"customer"`
	JobDate   string        `json:"jobDate"`
	Notes     string        `json:"notes"`
	Lines     []lineRequest `json:"lines"`
}

// quoteLineDTO is one priced line.
//
// The three adjustment flags and NotBillable are on the wire because a billed
// quantity that differs from the requested one is a different figure, and the
// screen has to be able to say which rule changed it.
type quoteLineDTO struct {
	LineNo              int    `json:"lineNo"`
	RateCode            string `json:"rateCode"`
	Label               string `json:"label"`
	Description         string `json:"description"`
	Unit                string `json:"unit"`
	QuantityMilli       int64  `json:"quantityMilli"`
	QuantityDisplay     string `json:"quantityDisplay"`
	BilledQuantityMilli int64  `json:"billedQuantityMilli"`
	BilledDisplay       string `json:"billedDisplay"`
	UnitRatePaise       int64  `json:"unitRatePaise"`
	UnitRateDisplay     string `json:"unitRateDisplay"`
	AmountPaise         int64  `json:"amountPaise"`
	AmountDisplay       string `json:"amountDisplay"`
	MinimumApplied      bool   `json:"minimumApplied"`
	RoundedUpToStep     bool   `json:"roundedUpToStep"`
	ClampedAtMaximum    bool   `json:"clampedAtMaximum"`
	NotBillable         bool   `json:"notBillable"`
}

// quoteDTO is a priced job.
//
// When ok is false there is no price: total is zero and note carries the
// neutral wording the screen shows instead of a figure.
type quoteDTO struct {
	Lines                []quoteLineDTO `json:"lines"`
	SubtotalPaise        int64          `json:"subtotalPaise"`
	SubtotalDisplay      string         `json:"subtotalDisplay"`
	MinimumChargePaise   int64          `json:"minimumChargePaise"`
	MinimumChargeDisplay string         `json:"minimumChargeDisplay"`
	MinimumApplied       bool           `json:"minimumApplied"`
	TotalPaise           int64          `json:"totalPaise"`
	TotalDisplay         string         `json:"totalDisplay"`
	BillableLines        int            `json:"billableLines"`
	ValidUntil           string         `json:"validUntil"`
	OK                   bool           `json:"ok"`
	Note                 string         `json:"note"`
}

func quoteToDTO(q domain.Quote) quoteDTO {
	lines := make([]quoteLineDTO, 0, len(q.Lines))
	for _, l := range q.Lines {
		lines = append(lines, quoteLineDTO{
			LineNo: l.LineNo, RateCode: l.RateCode, Label: l.Label, Description: l.Description,
			Unit:            l.Unit,
			QuantityMilli:   l.QuantityMilli,
			QuantityDisplay: domain.FormatQuantity(l.QuantityMilli),

			BilledQuantityMilli: l.BilledQuantityMilli,
			BilledDisplay:       domain.FormatQuantity(l.BilledQuantityMilli),
			UnitRatePaise:       l.UnitRatePaise,
			UnitRateDisplay:     domain.FormatINR(l.UnitRatePaise),
			AmountPaise:         l.AmountPaise,
			AmountDisplay:       domain.FormatINR(l.AmountPaise),
			MinimumApplied:      l.MinimumApplied,
			RoundedUpToStep:     l.RoundedUpToStep,
			ClampedAtMaximum:    l.ClampedAtMaximum,
			NotBillable:         l.NotBillable,
		})
	}
	return quoteDTO{
		Lines:                lines,
		SubtotalPaise:        q.SubtotalPaise,
		SubtotalDisplay:      domain.FormatINR(q.SubtotalPaise),
		MinimumChargePaise:   q.MinimumChargePaise,
		MinimumChargeDisplay: domain.FormatINR(q.MinimumChargePaise),
		MinimumApplied:       q.MinimumApplied,
		TotalPaise:           q.TotalPaise,
		TotalDisplay:         domain.FormatINR(q.TotalPaise),
		BillableLines:        q.BillableLines,
		ValidUntil:           q.ValidUntil.String(),
		OK:                   q.OK,
		Note:                 q.Note,
	}
}

type jobLineDTO struct {
	LineNo              int    `json:"lineNo"`
	RateCode            string `json:"rateCode"`
	Description         string `json:"description"`
	Unit                string `json:"unit"`
	QuantityMilli       int64  `json:"quantityMilli"`
	QuantityDisplay     string `json:"quantityDisplay"`
	BilledQuantityMilli int64  `json:"billedQuantityMilli"`
	BilledDisplay       string `json:"billedDisplay"`
	UnitRatePaise       int64  `json:"unitRatePaise"`
	UnitRateDisplay     string `json:"unitRateDisplay"`
	AmountPaise         int64  `json:"amountPaise"`
	AmountDisplay       string `json:"amountDisplay"`
	MinimumApplied      bool   `json:"minimumApplied"`
	RoundedUpToStep     bool   `json:"roundedUpToStep"`
	ClampedAtMaximum    bool   `json:"clampedAtMaximum"`
}

// jobDTO is a saved job. Its figures are the snapshot taken when it was priced,
// not a fresh calculation, so a rate-card edit cannot move a price a customer
// has already been given.
type jobDTO struct {
	ID                   int64        `json:"id"`
	Reference            string       `json:"reference"`
	Title                string       `json:"title"`
	Customer             string       `json:"customer"`
	JobDate              string       `json:"jobDate"`
	ValidUntil           string       `json:"validUntil"`
	Notes                string       `json:"notes"`
	SubtotalPaise        int64        `json:"subtotalPaise"`
	SubtotalDisplay      string       `json:"subtotalDisplay"`
	MinimumChargePaise   int64        `json:"minimumChargePaise"`
	MinimumChargeDisplay string       `json:"minimumChargeDisplay"`
	MinimumApplied       bool         `json:"minimumApplied"`
	TotalPaise           int64        `json:"totalPaise"`
	TotalDisplay         string       `json:"totalDisplay"`
	Source               string       `json:"source"`
	Lines                []jobLineDTO `json:"lines"`
}

func jobToDTO(j domain.Job) jobDTO {
	lines := make([]jobLineDTO, 0, len(j.Lines))
	for _, l := range j.Lines {
		lines = append(lines, jobLineDTO{
			LineNo: l.LineNo, RateCode: l.RateCode, Description: l.Description, Unit: l.Unit,
			QuantityMilli:       l.QuantityMilli,
			QuantityDisplay:     domain.FormatQuantity(l.QuantityMilli),
			BilledQuantityMilli: l.BilledQuantityMilli,
			BilledDisplay:       domain.FormatQuantity(l.BilledQuantityMilli),
			UnitRatePaise:       l.UnitRatePaise,
			UnitRateDisplay:     domain.FormatINR(l.UnitRatePaise),
			AmountPaise:         l.AmountPaise,
			AmountDisplay:       domain.FormatINR(l.AmountPaise),
			MinimumApplied:      l.MinimumApplied,
			RoundedUpToStep:     l.RoundedUpToStep,
			ClampedAtMaximum:    l.ClampedAtMaximum,
		})
	}
	return jobDTO{
		ID: j.ID, Reference: j.Reference, Title: j.Title, Customer: j.Customer,
		JobDate: j.JobDate.String(), ValidUntil: j.ValidUntil.String(), Notes: j.Notes,
		SubtotalPaise:        j.SubtotalPaise,
		SubtotalDisplay:      domain.FormatINR(j.SubtotalPaise),
		MinimumChargePaise:   j.MinimumChargePaise,
		MinimumChargeDisplay: domain.FormatINR(j.MinimumChargePaise),
		MinimumApplied:       j.MinimumApplied,
		TotalPaise:           j.TotalPaise,
		TotalDisplay:         domain.FormatINR(j.TotalPaise),
		Source:               string(j.Source),
		Lines:                lines,
	}
}

func jobsToDTO(jobs []domain.Job) []jobDTO {
	out := make([]jobDTO, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, jobToDTO(j))
	}
	return out
}
