package api

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

// fakeStore is an in-memory domain.Store.
//
// The handlers are tested against this rather than against SQLite, which is the
// whole reason domain.Store is declared in the domain: this package has never
// heard of a database, so a handler test is about the handler.
type fakeStore struct {
	mu        sync.Mutex
	consumers map[string]domain.Consumer
	rules     map[string]domain.Rule
	settings  map[string]domain.Setting
	runs      map[int64]domain.Run
	nextID    int64

	// failWith, when set, is returned by every method, so the mapping from a
	// store failure to a status code can be exercised.
	failWith error
}

func newFakeStore() *fakeStore {
	f := &fakeStore{
		consumers: map[string]domain.Consumer{},
		rules:     map[string]domain.Rule{},
		settings:  map[string]domain.Setting{},
		runs:      map[int64]domain.Run{},
		nextID:    1,
	}
	now := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	add := func(c domain.Consumer) {
		c.Active, c.Source, c.UpdatedAt = true, domain.SourceSeed, now
		f.consumers[c.Code] = c
	}
	add(domain.Consumer{ID: 1, Code: "bytes_exact", Label: "Byte-exact text",
		Value: domain.ValueText, Identity: domain.IdentityExact, Order: domain.OrderBytes,
		FixtureID: "fixture_bytes_exact.json", CapturedBy: "two engines", Basis: "the bytes as they stand"})
	add(domain.Consumer{ID: 2, Code: "ascii_ci", Label: "ASCII case-insensitive text",
		Value: domain.ValueText, Identity: domain.IdentityASCIIFold, Order: domain.OrderASCIIFold,
		FixtureID: "fixture_ascii_ci.json", CapturedBy: "two engines", Basis: "A-Z fold to a-z"})
	add(domain.Consumer{ID: 3, Code: "ieee754", Label: "IEEE-754 binary64",
		Value: domain.ValueIEEE754, Identity: domain.IdentityValue, Order: domain.OrderValue,
		FixtureID: "fixture_ieee754.json", CapturedBy: "two engines", Basis: "a binary64 value"})

	for i, code := range domain.EmittedRuleCodes() {
		f.rules[code] = domain.Rule{
			ID: int64(i + 1), Code: code, Title: "title for " + code, Tier: domain.TierRows,
			Meaning: "meaning", LeavesOpen: "what it does not settle",
			Active: true, Source: domain.SourceSeed, UpdatedAt: now,
		}
	}
	for i, key := range []string{domain.SettingMaxFindings, domain.SettingMaxFileBytes,
		domain.SettingMaxRows, domain.SettingExampleKeys, domain.SettingPageSize,
		domain.SettingPageWalkMaxKeys} {
		f.settings[key] = domain.Setting{
			ID: int64(i + 1), Key: key, Label: "label", Unit: "count",
			ValueInt: defaultFor(key), Source: domain.SourceSeed, UpdatedAt: now,
		}
	}
	return f
}

func defaultFor(key string) int64 {
	switch key {
	case domain.SettingMaxFindings:
		return domain.DefaultMaxFindings
	case domain.SettingMaxFileBytes:
		return domain.DefaultMaxFileBytes
	case domain.SettingMaxRows:
		return domain.DefaultMaxRows
	case domain.SettingExampleKeys:
		return domain.DefaultExampleKeys
	case domain.SettingPageSize:
		return domain.DefaultPageSize
	default:
		return domain.DefaultPageWalkMaxKeys
	}
}

func (f *fakeStore) fail() error { return f.failWith }

func (f *fakeStore) ListConsumers(_ context.Context, _ int64, includeRetired bool) ([]domain.Consumer, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []domain.Consumer{}
	for _, c := range f.consumers {
		if c.Active || includeRetired {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (f *fakeStore) GetConsumer(_ context.Context, _ int64, code string) (domain.Consumer, error) {
	if err := f.fail(); err != nil {
		return domain.Consumer{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.consumers[code]
	if !ok {
		return domain.Consumer{}, domain.ErrNotFound
	}
	return c, nil
}

func (f *fakeStore) UpdateConsumer(_ context.Context, _ int64, code string, in domain.ConsumerUpdate) (domain.Consumer, error) {
	if err := f.fail(); err != nil {
		return domain.Consumer{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.consumers[code]
	if !ok {
		return domain.Consumer{}, domain.ErrNotFound
	}
	c.Label, c.Value, c.Identity, c.Order = in.Label, in.Value, in.Identity, in.Order
	c.FixtureID, c.CapturedBy, c.Basis = in.FixtureID, in.CapturedBy, in.Basis
	c.Source = domain.SourceUser
	f.consumers[code] = c
	return c, nil
}

func (f *fakeStore) SetConsumerActive(_ context.Context, _ int64, code string, active bool) (domain.Consumer, error) {
	if err := f.fail(); err != nil {
		return domain.Consumer{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.consumers[code]
	if !ok {
		return domain.Consumer{}, domain.ErrNotFound
	}
	c.Active, c.Source = active, domain.SourceUser
	f.consumers[code] = c
	return c, nil
}

func (f *fakeStore) ListRules(_ context.Context, _ int64, includeRetired bool) ([]domain.Rule, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []domain.Rule{}
	for _, r := range f.rules {
		if r.Active || includeRetired {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (f *fakeStore) GetRule(_ context.Context, _ int64, code string) (domain.Rule, error) {
	if err := f.fail(); err != nil {
		return domain.Rule{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.rules[code]
	if !ok {
		return domain.Rule{}, domain.ErrNotFound
	}
	return r, nil
}

func (f *fakeStore) UpdateRule(_ context.Context, _ int64, code string, in domain.RuleUpdate) (domain.Rule, error) {
	if err := f.fail(); err != nil {
		return domain.Rule{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.rules[code]
	if !ok {
		return domain.Rule{}, domain.ErrNotFound
	}
	r.Title, r.Tier, r.Meaning, r.LeavesOpen = in.Title, in.Tier, in.Meaning, in.LeavesOpen
	r.Source = domain.SourceUser
	f.rules[code] = r
	return r, nil
}

func (f *fakeStore) SetRuleActive(_ context.Context, _ int64, code string, active bool) (domain.Rule, error) {
	if err := f.fail(); err != nil {
		return domain.Rule{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.rules[code]
	if !ok {
		return domain.Rule{}, domain.ErrNotFound
	}
	r.Active, r.Source = active, domain.SourceUser
	f.rules[code] = r
	return r, nil
}

func (f *fakeStore) ListSettings(_ context.Context, _ int64) ([]domain.Setting, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []domain.Setting{}
	for _, s := range f.settings {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (f *fakeStore) UpdateSetting(_ context.Context, _ int64, key string, value int64) (domain.Setting, error) {
	if err := f.fail(); err != nil {
		return domain.Setting{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.settings[key]
	if !ok {
		return domain.Setting{}, domain.ErrNotFound
	}
	s.ValueInt, s.Source = value, domain.SourceUser
	f.settings[key] = s
	return s, nil
}

func (f *fakeStore) ListRuns(_ context.Context, _ int64, limit int) ([]domain.Run, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []domain.Run{}
	for _, r := range f.runs {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) GetRun(_ context.Context, _ int64, id int64) (domain.Run, error) {
	if err := f.fail(); err != nil {
		return domain.Run{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.runs[id]
	if !ok {
		return domain.Run{}, domain.ErrNotFound
	}
	return r, nil
}

func (f *fakeStore) CreateRun(_ context.Context, _ int64, in domain.RunInput, report domain.Report) (domain.Run, error) {
	if err := f.fail(); err != nil {
		return domain.Run{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.runs {
		if strings.EqualFold(r.Reference, in.Reference) {
			return domain.Run{}, domain.ErrDuplicate
		}
	}
	if !report.Read() || report.Truncated {
		return domain.Run{}, errors.New("refusing to save a report that is not the whole story")
	}
	run := domain.Run{
		ID: f.nextID, Reference: in.Reference, Title: in.Title, Filename: in.Filename,
		RunDate: in.RunDate, Source: in.Source, DelimiterName: report.DelimiterName,
		KeyColumn: report.KeyColumnUsed, Page: in.Page, RowCount: report.RowCount,
		FindingCount: report.Count(), Provenance: domain.SourceUser, Findings: report.Findings,
	}
	f.nextID++
	f.runs[run.ID] = run
	return run, nil
}

var _ domain.Store = (*fakeStore)(nil)
