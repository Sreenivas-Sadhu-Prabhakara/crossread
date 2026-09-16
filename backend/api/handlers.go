package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

// maxSourceBytes caps how much file text one request may carry, before the
// max-file-bytes setting is even consulted. It is the request-size rule, and it
// exists so that a client cannot make the server hold an arbitrary amount of
// text in memory while the setting is read out of the database.
const maxSourceBytes = 4 << 20

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	// The health endpoint counts the corpus rather than echoing a constant. A
	// server that is listening but has not seeded is not healthy for this app's
	// purposes, and a fixed "ok" would not say so.
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	consumers, err := s.store.ListConsumers(r.Context(), pid, true)
	if err != nil {
		s.writeStoreError(w, r, "ListConsumers", err)
		return
	}
	rules, err := s.store.ListRules(r.Context(), pid, true)
	if err != nil {
		s.writeStoreError(w, r, "ListRules", err)
		return
	}
	verified := 0
	for _, c := range consumers {
		if c.Verified() {
			verified++
		}
	}
	writeJSON(w, http.StatusOK, healthResponse{
		Status: "ok", Consumers: len(consumers), Verified: verified, Rules: len(rules),
	})
}

// --- the consumer corpus ----------------------------------------------------

func (s *Server) handleListConsumers(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	consumers, err := s.store.ListConsumers(r.Context(), pid, r.URL.Query().Get("includeRetired") == "true")
	if err != nil {
		s.writeStoreError(w, r, "ListConsumers", err)
		return
	}
	writeJSON(w, http.StatusOK, consumersResponse{Consumers: consumersToDTO(consumers)})
}

func (s *Server) handleGetConsumer(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	c, err := s.store.GetConsumer(r.Context(), pid, r.PathValue("code"))
	if err != nil {
		s.writeStoreError(w, r, "GetConsumer", err)
		return
	}
	writeJSON(w, http.StatusOK, consumerResponse{Consumer: consumerToDTO(c)})
}

func (s *Server) handleUpdateConsumer(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	var req consumerUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	update, errs := req.toDomain()
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	if errs := update.Validate(); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	c, err := s.store.UpdateConsumer(r.Context(), pid, r.PathValue("code"), update)
	if err != nil {
		s.writeStoreError(w, r, "UpdateConsumer", err)
		return
	}
	writeJSON(w, http.StatusOK, consumerResponse{Consumer: consumerToDTO(c)})
}

func (s *Server) handleSetConsumerActive(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	var req activeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.Active == nil {
		writeError(w, http.StatusBadRequest, "active", "this field is required")
		return
	}
	c, err := s.store.SetConsumerActive(r.Context(), pid, r.PathValue("code"), *req.Active)
	if err != nil {
		s.writeStoreError(w, r, "SetConsumerActive", err)
		return
	}
	writeJSON(w, http.StatusOK, consumerResponse{Consumer: consumerToDTO(c)})
}

// --- the divergence corpus --------------------------------------------------

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	rules, err := s.store.ListRules(r.Context(), pid, r.URL.Query().Get("includeRetired") == "true")
	if err != nil {
		s.writeStoreError(w, r, "ListRules", err)
		return
	}
	writeJSON(w, http.StatusOK, rulesResponse{Rules: rulesToDTO(rules)})
}

func (s *Server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	rule, err := s.store.GetRule(r.Context(), pid, r.PathValue("code"))
	if err != nil {
		s.writeStoreError(w, r, "GetRule", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleResponse{Rule: ruleToDTO(rule)})
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	var req ruleUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	update, errs := req.toDomain()
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	if errs := update.Validate(); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	rule, err := s.store.UpdateRule(r.Context(), pid, r.PathValue("code"), update)
	if err != nil {
		s.writeStoreError(w, r, "UpdateRule", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleResponse{Rule: ruleToDTO(rule)})
}

func (s *Server) handleSetRuleActive(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	var req activeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.Active == nil {
		writeError(w, http.StatusBadRequest, "active", "this field is required")
		return
	}
	rule, err := s.store.SetRuleActive(r.Context(), pid, r.PathValue("code"), *req.Active)
	if err != nil {
		s.writeStoreError(w, r, "SetRuleActive", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleResponse{Rule: ruleToDTO(rule)})
}

// --- settings ---------------------------------------------------------------

func (s *Server) handleListSettings(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	settings, err := s.store.ListSettings(r.Context(), pid)
	if err != nil {
		s.writeStoreError(w, r, "ListSettings", err)
		return
	}
	writeJSON(w, http.StatusOK, settingsResponse{Settings: settingsToDTO(settings)})
}

func (s *Server) handleUpdateSetting(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	var req settingUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.ValueInt == nil {
		writeError(w, http.StatusBadRequest, "valueInt", "this field is required")
		return
	}
	key := r.PathValue("key")
	if errs := domain.ValidateSettingValue(key, *req.ValueInt); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	setting, err := s.store.UpdateSetting(r.Context(), pid, key, *req.ValueInt)
	if err != nil {
		s.writeStoreError(w, r, "UpdateSetting", err)
		return
	}
	writeJSON(w, http.StatusOK, settingResponse{Setting: settingToDTO(setting)})
}

// --- reading ----------------------------------------------------------------

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	var req readRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}

	errs := domain.FieldErrors{}
	if req.Source == "" {
		errs.Add("source", "there is no file content to read")
	}
	if len(req.Source) > maxSourceBytes {
		errs.Add("source", "this request is larger than the "+strconv.Itoa(maxSourceBytes)+
			" bytes one request may carry")
	}
	if len(req.Filename) > domain.MaxFilenameChars {
		errs.Add("filename", "the file name must be 200 characters or fewer")
	}
	for field, msg := range domain.ValidateReadOptions(req.KeyColumn, req.Delimiter, req.page()) {
		errs.Add(field, msg)
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	report, err := s.read(r, pid, domain.ReadRequest{
		Filename: req.Filename, Source: req.Source, KeyColumn: req.KeyColumn,
		DelimiterName: req.Delimiter, Page: req.page(),
	})
	if err != nil {
		s.writeStoreError(w, r, "read", err)
		return
	}
	writeJSON(w, http.StatusOK, reportResponse{Report: reportToDTO(report)})
}

// read loads the two corpora and the settings and runs the engine. It is the
// one place a report is produced, so the interface, the command line and the
// saved runs cannot disagree about what this app says about a file.
func (s *Server) read(r *http.Request, pid int64, req domain.ReadRequest) (domain.Report, error) {
	consumers, err := s.store.ListConsumers(r.Context(), pid, true)
	if err != nil {
		return domain.Report{}, err
	}
	rules, err := s.store.ListRules(r.Context(), pid, true)
	if err != nil {
		return domain.Report{}, err
	}
	settings, err := s.store.ListSettings(r.Context(), pid)
	if err != nil {
		return domain.Report{}, err
	}
	read := domain.ReadSettingsFrom(settings)
	if req.Page.Size < 1 {
		req.Page.Size = read.PageSize
	}
	if strings.TrimSpace(req.Filename) == "" {
		req.Filename = "(pasted text)"
	}
	return domain.Evaluate(req, domain.NewConsumerSet(consumers), domain.NewRuleSet(rules), read), nil
}

// --- saved runs -------------------------------------------------------------

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "limit", "limit must be a positive whole number")
			return
		}
		limit = parsed
	}
	runs, err := s.store.ListRuns(r.Context(), pid, limit)
	if err != nil {
		s.writeStoreError(w, r, "ListRuns", err)
		return
	}
	writeJSON(w, http.StatusOK, runsResponse{Runs: runsToDTO(runs)})
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	id, parseErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if parseErr != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id", "the run id must be a positive whole number")
		return
	}
	run, err := s.store.GetRun(r.Context(), pid, id)
	if err != nil {
		s.writeStoreError(w, r, "GetRun", err)
		return
	}
	writeJSON(w, http.StatusOK, runToDTO(run))
}

func (s *Server) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	var req saveRunRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}

	errs := domain.FieldErrors{}
	runDate, dateErr := domain.ParseDate(req.RunDate)
	if dateErr != nil {
		errs.Add("runDate", dateErr.Error())
	}
	if len(req.Source) > maxSourceBytes {
		errs.Add("source", "this request is larger than the "+strconv.Itoa(maxSourceBytes)+
			" bytes one request may carry")
	}

	in := domain.RunInput{
		Reference:     strings.TrimSpace(req.Reference),
		Title:         strings.TrimSpace(req.Title),
		Filename:      strings.TrimSpace(req.Filename),
		RunDate:       runDate,
		Source:        req.Source,
		KeyColumn:     req.KeyColumn,
		DelimiterName: req.Delimiter,
		Page:          req.page(),
	}
	for field, msg := range in.Validate() {
		// A missing date is already reported above, in the parser's own words;
		// do not also report it as "required".
		if field == "runDate" && dateErr != nil {
			continue
		}
		errs.Add(field, msg)
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	report, err := s.read(r, pid, domain.ReadRequest{
		Filename: in.Filename, Source: in.Source, KeyColumn: in.KeyColumn,
		DelimiterName: in.DelimiterName, Page: in.Page,
	})
	if err != nil {
		s.writeStoreError(w, r, "read", err)
		return
	}
	switch {
	case report.TooLarge:
		writeError(w, http.StatusBadRequest, "source",
			"this file is larger than the limit in the settings, so it was not read and there is no report to save")
		return
	case report.TooManyRows:
		writeError(w, http.StatusBadRequest, "source",
			"this file carries more rows than the limit in the settings, so it was not read and there is no report to save")
		return
	case report.Unreadable:
		writeError(w, http.StatusBadRequest, "source",
			"this file could not be read as a delimited table: "+report.UnreadableReason)
		return
	case report.Truncated:
		writeError(w, http.StatusBadRequest, "source",
			"this file produced more findings than the limit in the settings, so the list is not the whole one and saving it would be saving a part as if it were all")
		return
	case report.ExcludedFromRollup() > 0:
		writeError(w, http.StatusBadRequest, "source",
			"this report carries findings from a consumer with no captured fixture standing behind the reading rule it now holds; retire it, put the rule back, or capture a fixture for it, because a saved run must not record a guess beside a capture")
		return
	}

	// The page configuration a run is SAVED under is the one it was actually
	// read under, not the one that was asked for: a walk that did not run is
	// recorded as not run.
	in.Page = report.Page
	run, err := s.store.CreateRun(r.Context(), pid, in, report)
	if err != nil {
		s.writeStoreError(w, r, "CreateRun", err)
		return
	}
	writeJSON(w, http.StatusCreated, runToDTO(run))
}
