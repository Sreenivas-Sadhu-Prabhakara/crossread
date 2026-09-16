package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

// quietLogger keeps the expected-failure tests from printing to the test log.
func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newTestServer builds a server over a fresh in-memory store.
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	return NewServer(newFakeStore(), WithLogger(quietLogger()))
}

// newTestServerWithStore also hands back the store, for the tests that need to
// look at what the handler wrote or to bend the fixture.
func newTestServerWithStore(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	return NewServer(store, WithLogger(quietLogger())), store
}

func do(t *testing.T, srv http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

// fieldErrors reads the {"errors":{...}} body every non-2xx response carries.
func fieldErrors(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	body := decode[struct {
		Errors map[string]string `json:"errors"`
	}](t, rec)
	if len(body.Errors) == 0 {
		t.Fatalf("an error response carried no field errors: %s", rec.Body.String())
	}
	return body.Errors
}

func requireStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type %q, want JSON", ct)
	}
}

// --- health and routing ----------------------------------------------------

func TestHealth(t *testing.T) {
	srv := newTestServer(t)
	requireStatus(t, do(t, srv, http.MethodGet, "/api/health", ""), http.StatusOK)
}

func TestUnknownAPIPathIs404JSON(t *testing.T) {
	srv := newTestServer(t)
	rec := do(t, srv, http.MethodGet, "/api/nothing-here", "")
	requireStatus(t, rec, http.StatusNotFound)
	fieldErrors(t, rec)
}

func TestWrongMethodIsRejected(t *testing.T) {
	srv := newTestServer(t)
	rec := do(t, srv, http.MethodDelete, "/api/rates/labour_hour", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d, want 405; body %s", rec.Code, rec.Body.String())
	}
}

// --- the rate card ---------------------------------------------------------

// The API exposes provenance because the screen has to show it: a shopkeeper
// must be able to tell a shipped default from their own figure.
func TestListRates_ExposesProvenanceAndHidesRetiredRates(t *testing.T) {
	srv := newTestServer(t)

	rec := do(t, srv, http.MethodGet, "/api/rates", "")
	requireStatus(t, rec, http.StatusOK)
	body := decode[struct {
		Rates []rateDTO `json:"rates"`
	}](t, rec)

	if len(body.Rates) == 0 {
		t.Fatal("no rates were returned")
	}
	for _, r := range body.Rates {
		if r.Code == "retired_rate" {
			t.Fatal("a retired rate was listed without being asked for")
		}
		if r.Source != string(domain.SourceSeed) && r.Source != string(domain.SourceUser) {
			t.Fatalf("rate %s has source %q", r.Code, r.Source)
		}
		if r.IsDefault != (r.Source == string(domain.SourceSeed)) {
			t.Fatalf("rate %s: isDefault %v disagrees with source %q", r.Code, r.IsDefault, r.Source)
		}
	}

	withRetired := do(t, srv, http.MethodGet, "/api/rates?includeRetired=true", "")
	requireStatus(t, withRetired, http.StatusOK)
	all := decode[struct {
		Rates []rateDTO `json:"rates"`
	}](t, withRetired)
	if len(all.Rates) != len(body.Rates)+1 {
		t.Fatalf("asking for retired rates gave %d, active gave %d", len(all.Rates), len(body.Rates))
	}
}

func TestUpdateRate_HappyPathFlipsProvenance(t *testing.T) {
	srv, store := newTestServerWithStore(t)
	rec := do(t, srv, http.MethodPut, "/api/rates/labour_hour", `{
		"label":"Labour, per hour","unit":"hour","ratePaise":30000,
		"minQtyMilli":1000,"stepQtyMilli":500,"maxQtyMilli":12000}`)
	requireStatus(t, rec, http.StatusOK)

	got := decode[rateDTO](t, rec)
	if got.RatePaise != 30000 {
		t.Fatalf("ratePaise = %d, want 30000", got.RatePaise)
	}
	if got.RateDisplay != "300.00" {
		t.Fatalf("rateDisplay = %q, want %q", got.RateDisplay, "300.00")
	}
	if got.Source != string(domain.SourceUser) || got.IsDefault {
		t.Fatalf("after an edit the row is %q (isDefault %v), want the user's", got.Source, got.IsDefault)
	}
	if store.rates["labour_hour"].Source != domain.SourceUser {
		t.Fatal("the store was not asked to mark the row as the user's")
	}
}

func TestUpdateRate_RejectsBadInput(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{
			"an unknown field is a misspelling, not something to ignore",
			`{"label":"x","unit":"hour","ratePaise":1,"minQtyMilli":0,"stepQtyMilli":500,"maxQtyMilli":1000,"ratePase":9}`,
			"body",
		},
		{"malformed JSON", `{not json`, "body"},
		{"two JSON objects in one body", `{"label":"x"} {"label":"y"}`, "body"},
		{
			"a missing field",
			`{"unit":"hour","ratePaise":1,"minQtyMilli":0,"stepQtyMilli":500,"maxQtyMilli":1000}`,
			"label",
		},
		{
			"an empty label",
			`{"label":"","unit":"hour","ratePaise":1,"minQtyMilli":0,"stepQtyMilli":500,"maxQtyMilli":1000}`,
			"label",
		},
		{
			"a negative rate",
			`{"label":"x","unit":"hour","ratePaise":-1,"minQtyMilli":0,"stepQtyMilli":500,"maxQtyMilli":1000}`,
			"ratePaise",
		},
		{
			"a zero billing step",
			`{"label":"x","unit":"hour","ratePaise":1,"minQtyMilli":0,"stepQtyMilli":0,"maxQtyMilli":1000}`,
			"stepQtyMilli",
		},
		{
			"a maximum below the minimum",
			`{"label":"x","unit":"hour","ratePaise":1,"minQtyMilli":5000,"stepQtyMilli":500,"maxQtyMilli":1000}`,
			"maxQtyMilli",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			rec := do(t, srv, http.MethodPut, "/api/rates/labour_hour", tc.body)
			requireStatus(t, rec, http.StatusBadRequest)
			if _, named := fieldErrors(t, rec)[tc.wantField]; !named {
				t.Fatalf("expected a rejection naming %q, got %s", tc.wantField, rec.Body.String())
			}
		})
	}
}

func TestUpdateRate_UnknownCodeIs404(t *testing.T) {
	srv := newTestServer(t)
	rec := do(t, srv, http.MethodPut, "/api/rates/no_such_rate", `{
		"label":"x","unit":"hour","ratePaise":1,
		"minQtyMilli":0,"stepQtyMilli":500,"maxQtyMilli":1000}`)
	requireStatus(t, rec, http.StatusNotFound)
}

func TestSetRateActive(t *testing.T) {
	srv := newTestServer(t)
	rec := do(t, srv, http.MethodPut, "/api/rates/labour_hour/active", `{"active":false}`)
	requireStatus(t, rec, http.StatusOK)
	if got := decode[rateDTO](t, rec); got.Active {
		t.Fatal("the rate was not retired")
	}

	missing := do(t, srv, http.MethodPut, "/api/rates/labour_hour/active", `{}`)
	requireStatus(t, missing, http.StatusBadRequest)
	if _, named := fieldErrors(t, missing)["active"]; !named {
		t.Fatalf("expected a rejection naming active, got %s", missing.Body.String())
	}
}

// --- settings --------------------------------------------------------------

func TestSettings(t *testing.T) {
	srv := newTestServer(t)

	rec := do(t, srv, http.MethodGet, "/api/settings", "")
	requireStatus(t, rec, http.StatusOK)
	listed := decode[struct {
		Settings []settingDTO `json:"settings"`
	}](t, rec)
	if len(listed.Settings) == 0 {
		t.Fatal("no settings were returned")
	}
	for _, s := range listed.Settings {
		if s.IsDefault != (s.Source == string(domain.SourceSeed)) {
			t.Fatalf("setting %s: isDefault %v disagrees with source %q", s.Key, s.IsDefault, s.Source)
		}
	}

	updated := do(t, srv, http.MethodPut, "/api/settings/minimum_job_charge_paise", `{"valueInt":75000}`)
	requireStatus(t, updated, http.StatusOK)
	got := decode[settingDTO](t, updated)
	if got.ValueInt != 75000 || got.Source != string(domain.SourceUser) {
		t.Fatalf("after an edit: %+v", got)
	}

	negative := do(t, srv, http.MethodPut, "/api/settings/minimum_job_charge_paise", `{"valueInt":-1}`)
	requireStatus(t, negative, http.StatusBadRequest)

	unknown := do(t, srv, http.MethodPut, "/api/settings/no_such_setting", `{"valueInt":1}`)
	requireStatus(t, unknown, http.StatusNotFound)
}

// --- pricing ---------------------------------------------------------------

// The figures asserted here are the ones db/seed/demo.sql stores for DEMO-0001.
func TestEstimate_HappyPath(t *testing.T) {
	srv := newTestServer(t)
	rec := do(t, srv, http.MethodPost, "/api/quotes/estimate", `{
		"jobDate":"2026-01-06",
		"lines":[
			{"rateCode":"material_sheet","description":"Sample line","quantityMilli":3000},
			{"rateCode":"labour_hour","description":"Sample line","quantityMilli":4500},
			{"rateCode":"edge_finish_ft","description":"Sample line","quantityMilli":18000}
		]}`)
	requireStatus(t, rec, http.StatusOK)

	q := decode[quoteDTO](t, rec)
	if !q.OK {
		t.Fatalf("no price was returned: %q", q.Note)
	}
	if q.SubtotalPaise != 544500 || q.TotalPaise != 544500 {
		t.Fatalf("subtotal %d, total %d; want 544500 and 544500", q.SubtotalPaise, q.TotalPaise)
	}
	if q.TotalDisplay != "5,445.00" {
		t.Fatalf("totalDisplay = %q, want %q", q.TotalDisplay, "5,445.00")
	}
	if q.ValidUntil != "2026-02-05" {
		t.Fatalf("validUntil = %q, want %q", q.ValidUntil, "2026-02-05")
	}
	if q.MinimumApplied {
		t.Error("the minimum charge was applied to a job well above it")
	}
	if len(q.Lines) != 3 {
		t.Fatalf("got %d lines, want 3", len(q.Lines))
	}
}

// A quantity that hit a boundary must arrive at the screen flagged, not as an
// ordinary number.
func TestEstimate_ReportsQuantityAdjustments(t *testing.T) {
	srv := newTestServer(t)
	rec := do(t, srv, http.MethodPost, "/api/quotes/estimate", `{
		"jobDate":"2026-01-13",
		"lines":[
			{"rateCode":"labour_hour","quantityMilli":2200},
			{"rateCode":"labour_hour","quantityMilli":200},
			{"rateCode":"labour_hour","quantityMilli":99000}
		]}`)
	requireStatus(t, rec, http.StatusOK)
	q := decode[quoteDTO](t, rec)

	rounded, minimum, clamped := q.Lines[0], q.Lines[1], q.Lines[2]
	if !rounded.RoundedUpToStep || rounded.BilledQuantityMilli != 2500 || rounded.BilledDisplay != "2.500" {
		t.Errorf("step rounding was not reported: %+v", rounded)
	}
	if !minimum.MinimumApplied || minimum.BilledQuantityMilli != 1000 {
		t.Errorf("the minimum was not reported: %+v", minimum)
	}
	if !clamped.ClampedAtMaximum || clamped.BilledQuantityMilli != 12000 {
		t.Errorf("the clamp at the maximum was not reported: %+v", clamped)
	}
}

// Nothing billable gets the neutral wording and no figure, not the minimum
// charge dressed up as a price.
func TestEstimate_NothingBillableIsNeutral(t *testing.T) {
	srv, store := newTestServerWithStore(t)
	dead := store.rates["labour_hour"]
	dead.Code = "dead_rate"
	dead.MinQtyMilli, dead.MaxQtyMilli = 0, 0
	store.rates["dead_rate"] = dead

	rec := do(t, srv, http.MethodPost, "/api/quotes/estimate",
		`{"jobDate":"2026-01-06","lines":[{"rateCode":"dead_rate","quantityMilli":5000}]}`)
	requireStatus(t, rec, http.StatusOK)

	q := decode[quoteDTO](t, rec)
	if q.OK {
		t.Fatal("a price was computed for a job with nothing billable on it")
	}
	if q.TotalPaise != 0 || q.MinimumApplied {
		t.Fatalf("total %d, minimumApplied %v; want no figure at all", q.TotalPaise, q.MinimumApplied)
	}
	if q.Note == "" {
		t.Fatal("no neutral wording was returned in place of a price")
	}
}

func TestEstimate_RejectsBadInput(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{"a date with the right shape that is not a date",
			`{"jobDate":"2026-13-01","lines":[{"rateCode":"labour_hour","quantityMilli":1000}]}`, "jobDate"},
		{"the thirty-first of April",
			`{"jobDate":"2026-04-31","lines":[{"rateCode":"labour_hour","quantityMilli":1000}]}`, "jobDate"},
		{"no date at all",
			`{"lines":[{"rateCode":"labour_hour","quantityMilli":1000}]}`, "jobDate"},
		{"no lines", `{"jobDate":"2026-01-06","lines":[]}`, "lines"},
		{"a rate that is not on the rate card",
			`{"jobDate":"2026-01-06","lines":[{"rateCode":"nonsense","quantityMilli":1000}]}`, "lines[0].rateCode"},
		{"a rate that has been retired",
			`{"jobDate":"2026-01-06","lines":[{"rateCode":"retired_rate","quantityMilli":1000}]}`, "lines[0].rateCode"},
		{"a zero quantity",
			`{"jobDate":"2026-01-06","lines":[{"rateCode":"labour_hour","quantityMilli":0}]}`, "lines[0].quantityMilli"},
		{"a negative quantity",
			`{"jobDate":"2026-01-06","lines":[{"rateCode":"labour_hour","quantityMilli":-5}]}`, "lines[0].quantityMilli"},
		{"an absurd quantity",
			`{"jobDate":"2026-01-06","lines":[{"rateCode":"labour_hour","quantityMilli":9999999999999}]}`, "lines[0].quantityMilli"},
		{"a misspelled field",
			`{"jobDate":"2026-01-06","lines":[{"rateCode":"labour_hour","quantityMili":1000}]}`, "body"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			rec := do(t, srv, http.MethodPost, "/api/quotes/estimate", tc.body)
			requireStatus(t, rec, http.StatusBadRequest)
			if _, named := fieldErrors(t, rec)[tc.wantField]; !named {
				t.Fatalf("expected a rejection naming %q, got %s", tc.wantField, rec.Body.String())
			}
		})
	}
}

// --- jobs ------------------------------------------------------------------

func TestCreateAndReadJob(t *testing.T) {
	srv := newTestServer(t)
	const body = `{
		"reference":"JOB-0001","title":"A gate","customer":"A customer",
		"jobDate":"2026-01-09","notes":"",
		"lines":[{"rateCode":"labour_hour","description":"Fitting","quantityMilli":1000}]}`

	rec := do(t, srv, http.MethodPost, "/api/jobs", body)
	requireStatus(t, rec, http.StatusCreated)
	created := decode[jobDTO](t, rec)

	// One line at Rs 250.00 is under the Rs 500.00 minimum, so the job is
	// charged at the minimum. These are DEMO-0002's figures.
	if created.SubtotalPaise != 25000 || created.TotalPaise != 50000 || !created.MinimumApplied {
		t.Fatalf("subtotal %d, total %d, minimumApplied %v; want 25000, 50000, true",
			created.SubtotalPaise, created.TotalPaise, created.MinimumApplied)
	}
	if created.TotalDisplay != "500.00" {
		t.Fatalf("totalDisplay = %q, want %q", created.TotalDisplay, "500.00")
	}
	if created.ValidUntil != "2026-02-08" {
		t.Fatalf("validUntil = %q, want %q", created.ValidUntil, "2026-02-08")
	}
	if created.Source != string(domain.SourceUser) {
		t.Fatalf("a saved job is %q, want the user's", created.Source)
	}

	got := do(t, srv, http.MethodGet, "/api/jobs/"+itoa(created.ID), "")
	requireStatus(t, got, http.StatusOK)
	if read := decode[jobDTO](t, got); read.Reference != created.Reference || read.TotalPaise != created.TotalPaise {
		t.Fatalf("round trip lost the job: %+v", read)
	}

	list := do(t, srv, http.MethodGet, "/api/jobs", "")
	requireStatus(t, list, http.StatusOK)
	listed := decode[struct {
		Jobs []jobDTO `json:"jobs"`
	}](t, list)
	if len(listed.Jobs) != 1 {
		t.Fatalf("listed %d jobs, want 1", len(listed.Jobs))
	}

	// The same reference twice is a conflict, not a second job.
	again := do(t, srv, http.MethodPost, "/api/jobs", body)
	requireStatus(t, again, http.StatusConflict)
}

func TestCreateJob_RejectsBadInput(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{"no reference",
			`{"reference":"","title":"t","jobDate":"2026-01-09","lines":[{"rateCode":"labour_hour","quantityMilli":1000}]}`,
			"reference"},
		{"no title",
			`{"reference":"R","title":"","jobDate":"2026-01-09","lines":[{"rateCode":"labour_hour","quantityMilli":1000}]}`,
			"title"},
		{"a date with the right shape that is not a date",
			`{"reference":"R","title":"t","jobDate":"2026-02-30","lines":[{"rateCode":"labour_hour","quantityMilli":1000}]}`,
			"jobDate"},
		{"no lines", `{"reference":"R","title":"t","jobDate":"2026-01-09","lines":[]}`, "lines"},
		{"the same rate twice",
			`{"reference":"R","title":"t","jobDate":"2026-01-09","lines":[
				{"rateCode":"labour_hour","quantityMilli":1000},
				{"rateCode":"labour_hour","quantityMilli":2000}]}`,
			"lines[1].rateCode"},
		{"a rate that is not on the rate card",
			`{"reference":"R","title":"t","jobDate":"2026-01-09","lines":[{"rateCode":"nonsense","quantityMilli":1000}]}`,
			"lines[0].rateCode"},
		{"a misspelled field",
			`{"reference":"R","title":"t","jobDate":"2026-01-09","note":"oops","lines":[{"rateCode":"labour_hour","quantityMilli":1000}]}`,
			"body"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			rec := do(t, srv, http.MethodPost, "/api/jobs", tc.body)
			requireStatus(t, rec, http.StatusBadRequest)
			if _, named := fieldErrors(t, rec)[tc.wantField]; !named {
				t.Fatalf("expected a rejection naming %q, got %s", tc.wantField, rec.Body.String())
			}
		})
	}
}

// A job with no price is not saved: an empty quote must not become a row that
// looks like a Rs 0.00 job.
func TestCreateJob_WithNothingBillableIsRejected(t *testing.T) {
	srv, store := newTestServerWithStore(t)
	dead := store.rates["labour_hour"]
	dead.Code = "dead_rate"
	dead.MinQtyMilli, dead.MaxQtyMilli = 0, 0
	store.rates["dead_rate"] = dead

	rec := do(t, srv, http.MethodPost, "/api/jobs", `{
		"reference":"JOB-DEAD","title":"t","jobDate":"2026-01-09",
		"lines":[{"rateCode":"dead_rate","quantityMilli":5000}]}`)
	requireStatus(t, rec, http.StatusBadRequest)
	if len(store.jobs) != 0 {
		t.Fatal("a job with no price was saved")
	}
}

func TestGetJob_BadAndMissingIDs(t *testing.T) {
	srv := newTestServer(t)
	requireStatus(t, do(t, srv, http.MethodGet, "/api/jobs/not-a-number", ""), http.StatusBadRequest)
	requireStatus(t, do(t, srv, http.MethodGet, "/api/jobs/0", ""), http.StatusBadRequest)
	requireStatus(t, do(t, srv, http.MethodGet, "/api/jobs/404", ""), http.StatusNotFound)
	requireStatus(t, do(t, srv, http.MethodGet, "/api/jobs?limit=0", ""), http.StatusBadRequest)
	requireStatus(t, do(t, srv, http.MethodGet, "/api/jobs?limit=abc", ""), http.StatusBadRequest)
}

// --- boundaries ------------------------------------------------------------

func TestProfileHeader(t *testing.T) {
	srv := newTestServer(t)
	for _, bad := range []string{"0", "-1", "abc", "1.5"} {
		req := httptest.NewRequest(http.MethodGet, "/api/rates", nil)
		req.Header.Set("X-Profile-Id", bad)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("X-Profile-Id %q gave %d, want 400", bad, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/rates", nil)
	req.Header.Set("X-Profile-Id", "7")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("a valid profile header gave %d", rec.Code)
	}
}

// A store failure is a 500 with a plain message. The driver's own error is
// logged, never returned: it would leak the schema to the client.
func TestStoreFailureIs500WithoutDetail(t *testing.T) {
	store := newFakeStore()
	store.failWith = errStoreDown
	srv := NewServer(store, WithLogger(quietLogger()))

	rec := do(t, srv, http.MethodGet, "/api/rates", "")
	requireStatus(t, rec, http.StatusInternalServerError)
	if strings.Contains(rec.Body.String(), errStoreDown.Error()) {
		t.Fatalf("the driver error was returned to the client: %s", rec.Body.String())
	}
}

func TestOversizedBodyIsRejected(t *testing.T) {
	srv := newTestServer(t)
	huge := `{"reference":"R","title":"` + strings.Repeat("x", maxRequestBytes+16) + `"}`
	requireStatus(t, do(t, srv, http.MethodPost, "/api/jobs", huge), http.StatusBadRequest)
}

func TestWebUIIsServedOutsideTheAPI(t *testing.T) {
	store := newFakeStore()
	srv := NewServer(store, WithLogger(quietLogger()), WithWebUI(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write([]byte("the web build")); err != nil {
				return
			}
		})))

	rec := do(t, srv, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "the web build" {
		t.Fatalf("the web handler was not reached: %d %s", rec.Code, rec.Body.String())
	}
	// /api/ still belongs to the API, even with a web handler mounted at the
	// root.
	requireStatus(t, do(t, srv, http.MethodGet, "/api/nope", ""), http.StatusNotFound)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
