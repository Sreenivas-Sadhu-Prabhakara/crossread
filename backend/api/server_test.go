package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

func newTestServer(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	return NewServer(store), store
}

func do(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else if raw, ok := body.(string); ok {
		reader = bytes.NewReader([]byte(raw))
	} else {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode request: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, into any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
}

func fieldErrors(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body struct {
		Errors map[string]string `json:"errors"`
	}
	decode(t, rec, &body)
	if len(body.Errors) == 0 {
		t.Fatalf("a %d came back with no field errors: %s", rec.Code, rec.Body.String())
	}
	return body.Errors
}

// TestHealthCountsTheCorpus: a server that is listening but has not seeded is
// not healthy for this app's purposes, and a fixed "ok" would not say so.
func TestHealthCountsTheCorpus(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, "GET", "/api/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	var body healthResponse
	decode(t, rec, &body)
	if body.Consumers != 3 || body.Verified != 3 || body.Rules != len(domain.EmittedRuleCodes()) {
		t.Fatalf("%+v", body)
	}
}

// TestReadingAFileReturnsAnAggregateReport is the happy path.
func TestReadingAFileReturnsAnAggregateReport(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, "POST", "/api/reads", map[string]any{
		"filename":  "orders.csv",
		"source":    "id,amount\n9007199254740993,1\n9007199254740992,2\n7,3\n",
		"keyColumn": "id",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	var body reportResponse
	decode(t, rec, &body)
	r := body.Report
	if r.RowCount != 3 || r.DistinctKeys != 3 || r.Delimiter != "comma" || r.KeyColumnUsed != "id" {
		t.Fatalf("%+v", r)
	}
	if r.FindingCount == 0 {
		t.Fatal("two ids that land on the same binary64 value produced no finding")
	}
	found := false
	for _, f := range r.Findings {
		if f.RuleCode == domain.RuleKeyMerge {
			found = true
			if f.AffectedRows != 2 {
				t.Errorf("the merge covers %d rows", f.AffectedRows)
			}
			if f.LeavesOpen == "" {
				t.Error("a finding came back with nothing about what it does not settle")
			}
			if !f.InRollup {
				t.Error("a finding from a captured consumer was kept out of the rollup")
			}
		}
	}
	if !found {
		t.Fatalf("no merge finding: %s", r.Text)
	}
	if len(r.Consequences) == 0 {
		t.Error("the headline is empty")
	}
	if r.Text == "" {
		t.Error("the rendered report is empty")
	}
}

// TestReadingRejectsBadInput walks every boundary check on the read endpoint.
func TestReadingRejectsBadInput(t *testing.T) {
	h, _ := newTestServer(t)
	cases := []struct {
		name  string
		body  any
		field string
	}{
		{"no file at all", map[string]any{"source": ""}, "source"},
		{"a separator this app does not read",
			map[string]any{"source": "id\n1\n2\n", "delimiter": "colon"}, "delimiter"},
		{"a page walk nobody named a mode for",
			map[string]any{"source": "id\n1\n2\n", "pageMode": "sideways"}, "pageMode"},
		{"a page walk with no ORDER BY consumer",
			map[string]any{"source": "id\n1\n2\n", "pageMode": "split", "cursorConsumer": "ascii_ci"}, "sortConsumer"},
		{"a page walk with no cursor consumer",
			map[string]any{"source": "id\n1\n2\n", "pageMode": "split", "sortConsumer": "ascii_ci"}, "cursorConsumer"},
		{"a page bigger than this app walks",
			map[string]any{"source": "id\n1\n2\n", "pageMode": "split", "sortConsumer": "a",
				"cursorConsumer": "b", "pageSize": 100001}, "pageSize"},
		{"a key column name longer than the column allows",
			map[string]any{"source": "id\n1\n2\n", "keyColumn": strings.Repeat("x", 300)}, "keyColumn"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, "POST", "/api/reads", tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%d: %s", rec.Code, rec.Body.String())
			}
			if _, named := fieldErrors(t, rec)[tc.field]; !named {
				t.Fatalf("the 400 does not name %q: %s", tc.field, rec.Body.String())
			}
		})
	}
}

// TestUnknownFieldsAreRejected: a client sending "identity" for
// "identityRegime" is told it was misspelled rather than having the rule
// silently left alone.
func TestUnknownFieldsAreRejected(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, "PUT", "/api/consumers/int64", `{"label":"x","identity":"exact"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	if _, named := fieldErrors(t, rec)["body"]; !named {
		t.Fatalf("%s", rec.Body.String())
	}

	rec = do(t, h, "POST", "/api/reads", `{"source":"id\n1\n2\n"}{"source":"again"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("two objects in one body gave %d", rec.Code)
	}
}

// TestEditingAConsumerMarksItAsTheUsers is the provenance flip at the boundary.
func TestEditingAConsumerMarksItAsTheUsers(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, "GET", "/api/consumers/ieee754", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	var before consumerResponse
	decode(t, rec, &before)
	if !before.Consumer.IsDefault || !before.Consumer.Verified {
		t.Fatalf("%+v", before.Consumer)
	}

	rec = do(t, h, "PUT", "/api/consumers/ieee754", map[string]any{
		"label": "My own name", "valueRegime": "ieee754", "identityRegime": "value",
		"orderRegime": "value", "fixtureId": "fixture_ieee754.json",
		"capturedBy": "two engines", "basis": "my own words",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	var after consumerResponse
	decode(t, rec, &after)
	if after.Consumer.IsDefault || after.Consumer.Source != "user" {
		t.Fatalf("a write left the row as %+v", after.Consumer)
	}
}

// TestEditingAConsumerValidates walks the boundary checks on the edit.
func TestEditingAConsumerValidates(t *testing.T) {
	h, _ := newTestServer(t)
	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"a missing field", map[string]any{"label": "x"}, "valueRegime"},
		{"a reading rule with no engine", map[string]any{
			"label": "x", "valueRegime": "float128", "identityRegime": "value",
			"orderRegime": "value", "basis": "x"}, "valueRegime"},
		{"an identity rule with no engine", map[string]any{
			"label": "x", "valueRegime": "text", "identityRegime": "icu",
			"orderRegime": "bytes", "basis": "x"}, "identityRegime"},
		{"an ordering rule with no engine", map[string]any{
			"label": "x", "valueRegime": "text", "identityRegime": "exact",
			"orderRegime": "icu", "basis": "x"}, "orderRegime"},
		{"an empty label", map[string]any{
			"label": "", "valueRegime": "text", "identityRegime": "exact",
			"orderRegime": "bytes", "basis": "x"}, "label"},
		{"no reading rule in words", map[string]any{
			"label": "x", "valueRegime": "text", "identityRegime": "exact",
			"orderRegime": "bytes", "basis": "  "}, "basis"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, "PUT", "/api/consumers/ieee754", tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%d: %s", rec.Code, rec.Body.String())
			}
			if _, named := fieldErrors(t, rec)[tc.field]; !named {
				t.Fatalf("the 400 does not name %q: %s", tc.field, rec.Body.String())
			}
		})
	}
}

// TestRetiringAConsumerTakesItOutOfTheNextRead: the corpus is the product, and
// this is the proof at the boundary.
func TestRetiringAConsumerTakesItOutOfTheNextRead(t *testing.T) {
	h, _ := newTestServer(t)
	source := "id\n9007199254740993\n9007199254740992\n"

	rec := do(t, h, "POST", "/api/reads", map[string]any{"source": source, "keyColumn": "id"})
	var before reportResponse
	decode(t, rec, &before)
	if before.Report.FindingCount == 0 {
		t.Fatal("nothing was found in the first place")
	}

	rec = do(t, h, "PUT", "/api/consumers/ieee754/active", map[string]any{"active": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, h, "POST", "/api/reads", map[string]any{"source": source, "keyColumn": "id"})
	var after reportResponse
	decode(t, rec, &after)
	if after.Report.FindingCount >= before.Report.FindingCount {
		t.Fatalf("retiring the consumer changed nothing: %d then %d",
			before.Report.FindingCount, after.Report.FindingCount)
	}
	if after.Report.ConsumersConsidered != 2 {
		t.Errorf("%d consumers were considered", after.Report.ConsumersConsidered)
	}
}

// TestSettingsAreValidatedAtTheBoundary.
func TestSettingsAreValidatedAtTheBoundary(t *testing.T) {
	h, _ := newTestServer(t)
	for _, tc := range []struct {
		name  string
		key   string
		value int64
	}{
		{"zero", domain.SettingMaxFindings, 0},
		{"negative", domain.SettingPageSize, -1},
		{"a read limit past the length the save path accepts", domain.SettingMaxFileBytes, domain.MaxSourceChars + 1},
		{"more findings than one report carries", domain.SettingMaxFindings, domain.MaxSettingFindings + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, "PUT", "/api/settings/"+tc.key, map[string]any{"valueInt": tc.value})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%d: %s", rec.Code, rec.Body.String())
			}
			if _, named := fieldErrors(t, rec)["valueInt"]; !named {
				t.Fatalf("%s", rec.Body.String())
			}
		})
	}
	rec := do(t, h, "PUT", "/api/settings/"+domain.SettingExampleKeys, map[string]any{"valueInt": 3})
	if rec.Code != http.StatusOK {
		t.Fatalf("a good value gave %d: %s", rec.Code, rec.Body.String())
	}
	var body settingResponse
	decode(t, rec, &body)
	if body.Setting.IsDefault {
		t.Error("a written setting is still marked a default")
	}
}

// TestSavingARun is the happy path of the save, and the read back.
func TestSavingARun(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, "POST", "/api/runs", map[string]any{
		"reference": "RUN-0001", "title": "Monday", "filename": "orders.csv",
		"runDate": "2026-03-02", "keyColumn": "id",
		"source": "id\n9007199254740993\n9007199254740992\n",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	var saved runDTO
	decode(t, rec, &saved)
	if saved.ID == 0 || saved.FindingCount == 0 || saved.IsSample {
		t.Fatalf("%+v", saved)
	}

	rec = do(t, h, "GET", "/api/runs", nil)
	var list runsResponse
	decode(t, rec, &list)
	if len(list.Runs) != 1 {
		t.Fatalf("%d runs came back", len(list.Runs))
	}
	if list.Runs[0].SourceText != "" || len(list.Runs[0].Findings) != 0 {
		t.Error("the list endpoint returned whole files and findings")
	}

	rec = do(t, h, "GET", "/api/runs/1", nil)
	var one runDTO
	decode(t, rec, &one)
	if one.SourceText == "" || len(one.Findings) == 0 {
		t.Fatalf("%+v", one)
	}
}

// TestSavingARunRejectsBadInput walks every boundary check on the save,
// including the one that matters most: the sample marker is reserved.
func TestSavingARunRejectsBadInput(t *testing.T) {
	h, _ := newTestServer(t)
	base := func() map[string]any {
		return map[string]any{
			"reference": "RUN-0002", "title": "Monday", "filename": "orders.csv",
			"runDate": "2026-03-02", "keyColumn": "id", "source": "id\n1\n2\n",
		}
	}
	cases := []struct {
		name  string
		edit  func(map[string]any)
		field string
	}{
		{"no reference", func(m map[string]any) { m["reference"] = "" }, "reference"},
		{"the sample marker, which is reserved",
			func(m map[string]any) { m["reference"] = domain.SampleReferencePrefix + "0009" }, "reference"},
		{"no title", func(m map[string]any) { m["title"] = "" }, "title"},
		{"no file name", func(m map[string]any) { m["filename"] = "" }, "filename"},
		{"a date that is not a date", func(m map[string]any) { m["runDate"] = "2026-13-01" }, "runDate"},
		{"no date", func(m map[string]any) { m["runDate"] = "" }, "runDate"},
		{"no file", func(m map[string]any) { m["source"] = "" }, "source"},
		{"a key column that is not in the file", func(m map[string]any) { m["keyColumn"] = "nope" }, "source"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := base()
			tc.edit(body)
			rec := do(t, h, "POST", "/api/runs", body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%d: %s", rec.Code, rec.Body.String())
			}
			if _, named := fieldErrors(t, rec)[tc.field]; !named {
				t.Fatalf("the 400 does not name %q: %s", tc.field, rec.Body.String())
			}
		})
	}
}

// TestSavingARunRefusesAReportFromAnUnverifiedConsumer is amendment three at the
// boundary: a guess is shown and is never written down beside a capture.
func TestSavingARunRefusesAReportFromAnUnverifiedConsumer(t *testing.T) {
	h, store := newTestServer(t)
	c := store.consumers["ieee754"]
	c.FixtureID = ""
	store.consumers["ieee754"] = c

	rec := do(t, h, "POST", "/api/runs", map[string]any{
		"reference": "RUN-0003", "title": "Monday", "filename": "orders.csv",
		"runDate": "2026-03-02", "keyColumn": "id",
		"source": "id\n9007199254740993\n9007199254740992\n",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "captured fixture") {
		t.Fatalf("%s", rec.Body.String())
	}

	// And the read endpoint still shows it, labelled.
	rec = do(t, h, "POST", "/api/reads", map[string]any{
		"source": "id\n9007199254740993\n9007199254740992\n", "keyColumn": "id"})
	var body reportResponse
	decode(t, rec, &body)
	if body.Report.ExcludedFromRollup == 0 {
		t.Fatal("a finding from an unverified consumer was counted in the headline")
	}
	if body.Report.ConsumersVerified != 2 {
		t.Errorf("%d consumers are reported as captured", body.Report.ConsumersVerified)
	}
}

// TestDuplicateReferenceIsAConflict.
func TestDuplicateReferenceIsAConflict(t *testing.T) {
	h, _ := newTestServer(t)
	body := map[string]any{
		"reference": "RUN-0004", "title": "Monday", "filename": "orders.csv",
		"runDate": "2026-03-02", "keyColumn": "id", "source": "id\n1\n2\n",
	}
	if rec := do(t, h, "POST", "/api/runs", body); rec.Code != http.StatusCreated {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	rec := do(t, h, "POST", "/api/runs", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
}

// TestNotFoundAndMethodNotAllowedAreJSON: a client that parses every response
// as JSON must not be handed "404 page not found" by the router.
func TestNotFoundAndMethodNotAllowedAreJSON(t *testing.T) {
	h, _ := newTestServer(t)
	rec := do(t, h, "GET", "/api/nothing-here", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content type %q", ct)
	}
	fieldErrors(t, rec)

	rec = do(t, h, "DELETE", "/api/consumers/int64", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	fieldErrors(t, rec)
}

// TestAStoreFailureIsA500WithNoDriverDetail.
func TestAStoreFailureIsA500WithNoDriverDetail(t *testing.T) {
	h, store := newTestServer(t)
	store.failWith = errors.New("sqlite: disk I/O error at page 42")

	rec := do(t, h, "GET", "/api/consumers", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "page 42") {
		t.Fatalf("the driver error reached the client: %s", rec.Body.String())
	}
	fieldErrors(t, rec)
}

// TestAMissingRowIsA404.
func TestAMissingRowIsA404(t *testing.T) {
	h, _ := newTestServer(t)
	for _, path := range []string{"/api/consumers/nope", "/api/rules/nope", "/api/runs/999"} {
		rec := do(t, h, "GET", path, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s gave %d", path, rec.Code)
		}
	}
	rec := do(t, h, "GET", "/api/runs/not-a-number", nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("a run id that is not a number gave %d", rec.Code)
	}
}

// TestTheProfileHeaderIsValidated.
func TestTheProfileHeaderIsValidated(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest("GET", "/api/consumers", nil)
	req.Header.Set("X-Profile-Id", "not-a-number")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	if _, named := fieldErrors(t, rec)["X-Profile-Id"]; !named {
		t.Fatalf("%s", rec.Body.String())
	}
}

// TestEditingAConsumersRuleDropsItsVerifiedFlag is the reviewer's PUT, verbatim.
//
// A user rewrote all three reading rules of bytes_exact and kept the fixture
// name and capture note the shipped row came with. The API sent the row back
// with "verified": true, the consumers screen went on printing "Captured with
// go1.26.0 (this build) and sqlite3 3.51.0, replayed on every test run from
// fixture_bytes_exact.json", and the guard that refuses to SAVE a run carrying
// an unverified consumer never fired, because the row still reported verified.
func TestEditingAConsumersRuleDropsItsVerifiedFlag(t *testing.T) {
	h, _ := newTestServer(t)

	rec := do(t, h, "PUT", "/api/consumers/bytes_exact", map[string]any{
		"label": "Byte-exact text", "valueRegime": "ieee754",
		"identityRegime": "value", "orderRegime": "value",
		"fixtureId": "fixture_bytes_exact.json", "capturedBy": "two engines",
		"basis": "totally different rule now",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Consumer struct {
			Verified  bool   `json:"verified"`
			FixtureID string `json:"fixtureId"`
		} `json:"consumer"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Consumer.Verified {
		t.Fatalf("a row whose three reading rules were rewritten still reports itself verified "+
			"against %q: %s", got.Consumer.FixtureID, rec.Body.String())
	}

	// And the boundary the flag governs: a run carrying that consumer is now
	// refused, which is what the README and the honest-limits block say happens.
	run := do(t, h, "POST", "/api/runs", map[string]any{
		"reference": "RUN-0004", "title": "Monday", "filename": "orders.csv",
		"runDate": "2026-03-02", "keyColumn": "id",
		"source": "id\n9007199254740993\n9007199254740992\n",
	})
	if run.Code != http.StatusBadRequest {
		t.Fatalf("a run carrying a consumer nothing stands behind was saved: %d %s",
			run.Code, run.Body.String())
	}
	if !strings.Contains(run.Body.String(), "captured fixture") {
		t.Fatalf("%s", run.Body.String())
	}

	// The other half: putting the rule back makes the row verified again and the
	// same run saveable, so the test above is not passing on an API that refuses
	// everything.
	back := do(t, h, "PUT", "/api/consumers/bytes_exact", map[string]any{
		"label": "Byte-exact text", "valueRegime": "text",
		"identityRegime": "exact", "orderRegime": "bytes",
		"fixtureId": "fixture_bytes_exact.json", "capturedBy": "two engines",
		"basis": "the bytes as they stand",
	})
	if back.Code != http.StatusOK {
		t.Fatalf("%d: %s", back.Code, back.Body.String())
	}
	if err := json.Unmarshal(back.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.Consumer.Verified {
		t.Fatalf("putting the reading rule back did not restore the capture: %s", back.Body.String())
	}
	saved := do(t, h, "POST", "/api/runs", map[string]any{
		"reference": "RUN-0005", "title": "Monday", "filename": "orders.csv",
		"runDate": "2026-03-02", "keyColumn": "id",
		"source": "id\n9007199254740993\n9007199254740992\n",
	})
	if saved.Code != http.StatusCreated {
		t.Fatalf("a run over the shipped corpus was refused: %d %s", saved.Code, saved.Body.String())
	}
}
