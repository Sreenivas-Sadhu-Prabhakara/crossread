package api

import (
	"context"
	"fmt"
	"sort"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

// fakeStore is an in-memory domain.Store. The handler tests run against it, so
// they need no Postgres: that is what declaring the interface in the domain
// buys. The pgx implementation is tested separately, against a real database.
type fakeStore struct {
	rates    map[string]domain.Rate
	settings map[string]domain.Setting
	jobs     map[int64]domain.Job
	nextID   int64

	// failWith, when set, is returned by every method, so the handlers' 500
	// path can be exercised.
	failWith error
}

var _ domain.Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore {
	f := &fakeStore{
		rates:    map[string]domain.Rate{},
		settings: map[string]domain.Setting{},
		jobs:     map[int64]domain.Job{},
		nextID:   1,
	}
	// The same values db/seed/reference.sql ships, so the handler tests and the
	// seed cannot disagree about what a fresh install looks like.
	for _, r := range []domain.Rate{
		{Code: "labour_hour", Label: "Labour, per hour", Unit: "hour", RatePaise: 25000,
			MinQtyMilli: 1000, StepQtyMilli: 500, MaxQtyMilli: 12000, Active: true, Source: domain.SourceSeed},
		{Code: "material_sheet", Label: "Sheet material", Unit: "sheet", RatePaise: 120000,
			MinQtyMilli: 1000, StepQtyMilli: 1000, MaxQtyMilli: 100000, Active: true, Source: domain.SourceSeed},
		{Code: "edge_finish_ft", Label: "Edge finishing, per running foot", Unit: "running ft", RatePaise: 4000,
			MinQtyMilli: 1000, StepQtyMilli: 1000, MaxQtyMilli: 500000, Active: true, Source: domain.SourceSeed},
		{Code: "retired_rate", Label: "Something no longer offered", Unit: "job", RatePaise: 10000,
			MinQtyMilli: 1000, StepQtyMilli: 1000, MaxQtyMilli: 1000, Active: false, Source: domain.SourceUser},
	} {
		f.rates[r.Code] = r
	}
	for _, s := range []domain.Setting{
		{Key: domain.SettingMinimumJobChargePaise, Label: "Minimum charge for any job", Unit: "paise",
			ValueInt: 50000, Source: domain.SourceSeed},
		{Key: domain.SettingQuoteValidityDays, Label: "Days a quoted price stays valid", Unit: "days",
			ValueInt: 30, Source: domain.SourceSeed},
	} {
		f.settings[s.Key] = s
	}
	return f
}

func (f *fakeStore) ListRates(_ context.Context, _ int64, includeInactive bool) ([]domain.Rate, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.Rate{}
	for _, r := range f.rates {
		if r.Active || includeInactive {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (f *fakeStore) GetRate(_ context.Context, _ int64, code string) (domain.Rate, error) {
	if f.failWith != nil {
		return domain.Rate{}, f.failWith
	}
	r, ok := f.rates[code]
	if !ok {
		return domain.Rate{}, fmt.Errorf("get rate: %w", domain.ErrNotFound)
	}
	return r, nil
}

func (f *fakeStore) UpdateRate(_ context.Context, _ int64, code string, in domain.RateUpdate) (domain.Rate, error) {
	if f.failWith != nil {
		return domain.Rate{}, f.failWith
	}
	r, ok := f.rates[code]
	if !ok {
		return domain.Rate{}, fmt.Errorf("update rate: %w", domain.ErrNotFound)
	}
	r.Label, r.Unit, r.RatePaise = in.Label, in.Unit, in.RatePaise
	r.MinQtyMilli, r.StepQtyMilli, r.MaxQtyMilli = in.MinQtyMilli, in.StepQtyMilli, in.MaxQtyMilli
	r.Source = domain.SourceUser
	f.rates[code] = r
	return r, nil
}

func (f *fakeStore) SetRateActive(_ context.Context, _ int64, code string, active bool) (domain.Rate, error) {
	if f.failWith != nil {
		return domain.Rate{}, f.failWith
	}
	r, ok := f.rates[code]
	if !ok {
		return domain.Rate{}, fmt.Errorf("set rate active: %w", domain.ErrNotFound)
	}
	r.Active = active
	r.Source = domain.SourceUser
	f.rates[code] = r
	return r, nil
}

func (f *fakeStore) ListSettings(_ context.Context, _ int64) ([]domain.Setting, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.Setting{}
	for _, s := range f.settings {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (f *fakeStore) UpdateSetting(_ context.Context, _ int64, key string, valueInt int64) (domain.Setting, error) {
	if f.failWith != nil {
		return domain.Setting{}, f.failWith
	}
	s, ok := f.settings[key]
	if !ok {
		return domain.Setting{}, fmt.Errorf("update setting: %w", domain.ErrNotFound)
	}
	s.ValueInt = valueInt
	s.Source = domain.SourceUser
	f.settings[key] = s
	return s, nil
}

func (f *fakeStore) ListJobs(_ context.Context, _ int64, limit int) ([]domain.Job, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.Job{}
	for _, j := range f.jobs {
		j.Lines = nil
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) GetJob(_ context.Context, _ int64, id int64) (domain.Job, error) {
	if f.failWith != nil {
		return domain.Job{}, f.failWith
	}
	j, ok := f.jobs[id]
	if !ok {
		return domain.Job{}, fmt.Errorf("get job: %w", domain.ErrNotFound)
	}
	return j, nil
}

func (f *fakeStore) CreateJob(_ context.Context, _ int64, in domain.JobInput, quote domain.Quote) (domain.Job, error) {
	if f.failWith != nil {
		return domain.Job{}, f.failWith
	}
	for _, j := range f.jobs {
		if j.Reference == in.Reference {
			return domain.Job{}, fmt.Errorf("create job: %w", domain.ErrDuplicate)
		}
	}
	job := domain.Job{
		ID: f.nextID, Reference: in.Reference, Title: in.Title, Customer: in.Customer,
		JobDate: in.JobDate, ValidUntil: quote.ValidUntil, Notes: in.Notes,
		SubtotalPaise: quote.SubtotalPaise, MinimumChargePaise: quote.MinimumChargePaise,
		MinimumApplied: quote.MinimumApplied, TotalPaise: quote.TotalPaise,
		Source: domain.SourceUser,
	}
	for _, l := range quote.Lines {
		job.Lines = append(job.Lines, domain.JobLine{
			LineNo: l.LineNo, RateCode: l.RateCode, Description: l.Description, Unit: l.Unit,
			QuantityMilli: l.QuantityMilli, BilledQuantityMilli: l.BilledQuantityMilli,
			UnitRatePaise: l.UnitRatePaise, AmountPaise: l.AmountPaise,
			MinimumApplied: l.MinimumApplied, RoundedUpToStep: l.RoundedUpToStep,
			ClampedAtMaximum: l.ClampedAtMaximum,
		})
	}
	f.jobs[job.ID] = job
	f.nextID++
	return job, nil
}

// errStoreDown stands in for a driver failure.
var errStoreDown = fmt.Errorf("the database is not reachable")
