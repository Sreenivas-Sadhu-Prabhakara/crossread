package api

import (
	"net/http"
	"strconv"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- rate card -------------------------------------------------------------

func (s *Server) handleListRates(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	includeRetired := r.URL.Query().Get("includeRetired") == "true"

	rates, err := s.store.ListRates(r.Context(), pid, includeRetired)
	if err != nil {
		s.writeStoreError(w, r, "ListRates", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rates": ratesToDTO(rates)})
}

func (s *Server) handleGetRate(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	rate, err := s.store.GetRate(r.Context(), pid, r.PathValue("code"))
	if err != nil {
		s.writeStoreError(w, r, "GetRate", err)
		return
	}
	writeJSON(w, http.StatusOK, rateToDTO(rate))
}

func (s *Server) handleUpdateRate(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req rateUpdateRequest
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

	rate, err := s.store.UpdateRate(r.Context(), pid, r.PathValue("code"), update)
	if err != nil {
		s.writeStoreError(w, r, "UpdateRate", err)
		return
	}
	writeJSON(w, http.StatusOK, rateToDTO(rate))
}

func (s *Server) handleSetRateActive(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req rateActiveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.Active == nil {
		writeError(w, http.StatusBadRequest, "active", "this field is required")
		return
	}

	rate, err := s.store.SetRateActive(r.Context(), pid, r.PathValue("code"), *req.Active)
	if err != nil {
		s.writeStoreError(w, r, "SetRateActive", err)
		return
	}
	writeJSON(w, http.StatusOK, rateToDTO(rate))
}

// --- settings --------------------------------------------------------------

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
	writeJSON(w, http.StatusOK, map[string]any{"settings": settingsToDTO(settings)})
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
	if *req.ValueInt < 0 {
		writeError(w, http.StatusBadRequest, "valueInt", "this value cannot be negative")
		return
	}

	setting, err := s.store.UpdateSetting(r.Context(), pid, r.PathValue("key"), *req.ValueInt)
	if err != nil {
		s.writeStoreError(w, r, "UpdateSetting", err)
		return
	}
	writeJSON(w, http.StatusOK, settingToDTO(setting))
}

// --- pricing ---------------------------------------------------------------

func (s *Server) handleEstimate(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req estimateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}

	errs := domain.FieldErrors{}
	jobDate, dateErr := domain.ParseDate(req.JobDate)
	if dateErr != nil {
		errs.Add("jobDate", dateErr.Error())
	}
	if len(req.Lines) == 0 {
		errs.Add("lines", "a job needs at least one line item")
	}
	if len(req.Lines) > domain.MaxJobLines {
		errs.Add("lines", "a job can carry at most "+strconv.Itoa(domain.MaxJobLines)+" line items")
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	quoteInput, errs, err := s.buildQuoteInput(r, pid, jobDate, req.Lines)
	if err != nil {
		s.writeStoreError(w, r, "ListRates", err)
		return
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	writeJSON(w, http.StatusOK, quoteToDTO(domain.PriceJob(quoteInput)))
}

// --- jobs ------------------------------------------------------------------

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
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

	jobs, err := s.store.ListJobs(r.Context(), pid, limit)
	if err != nil {
		s.writeStoreError(w, r, "ListJobs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobsToDTO(jobs)})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	id, parseErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if parseErr != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id", "the job id must be a positive whole number")
		return
	}

	job, err := s.store.GetJob(r.Context(), pid, id)
	if err != nil {
		s.writeStoreError(w, r, "GetJob", err)
		return
	}
	writeJSON(w, http.StatusOK, jobToDTO(job))
}

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req createJobRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}

	errs := domain.FieldErrors{}
	jobDate, dateErr := domain.ParseDate(req.JobDate)
	if dateErr != nil {
		errs.Add("jobDate", dateErr.Error())
	}

	in := domain.JobInput{
		Reference: req.Reference,
		Title:     req.Title,
		Customer:  req.Customer,
		JobDate:   jobDate,
		Notes:     req.Notes,
		Lines:     make([]domain.JobLineInput, 0, len(req.Lines)),
	}
	for _, l := range req.Lines {
		in.Lines = append(in.Lines, domain.JobLineInput{
			RateCode: l.RateCode, Description: l.Description, QuantityMilli: l.QuantityMilli,
		})
	}
	for field, msg := range in.Validate() {
		// A missing job date is already reported above, in the parser's own
		// words; do not also report it as "required".
		if field == "jobDate" && dateErr != nil {
			continue
		}
		errs.Add(field, msg)
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	quoteInput, errs, err := s.buildQuoteInput(r, pid, jobDate, req.Lines)
	if err != nil {
		s.writeStoreError(w, r, "ListRates", err)
		return
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	quote := domain.PriceJob(quoteInput)
	if !quote.OK {
		writeError(w, http.StatusBadRequest, "lines", quote.Note)
		return
	}
	for i, line := range quote.Lines {
		if line.NotBillable {
			errs.Add("lines["+strconv.Itoa(i)+"].quantityMilli",
				"this rate cannot be billed at any quantity; check its maximum on the rate card")
		}
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	job, err := s.store.CreateJob(r.Context(), pid, in, quote)
	if err != nil {
		s.writeStoreError(w, r, "CreateJob", err)
		return
	}
	writeJSON(w, http.StatusCreated, jobToDTO(job))
}

// buildQuoteInput resolves each requested line against the rate card and
// assembles the calculation's input.
//
// Rates are read once and looked up in memory, so a job of two hundred lines is
// two queries rather than two hundred. Retired rates are not in the map, so a
// rate the shopkeeper has taken out of use cannot be quoted.
func (s *Server) buildQuoteInput(r *http.Request, pid int64, jobDate domain.Date, lines []lineRequest) (domain.QuoteInput, domain.FieldErrors, error) {
	errs := domain.FieldErrors{}

	rates, err := s.store.ListRates(r.Context(), pid, false)
	if err != nil {
		return domain.QuoteInput{}, errs, err
	}
	byCode := make(map[string]domain.Rate, len(rates))
	for _, rate := range rates {
		byCode[rate.Code] = rate
	}

	settings, err := s.store.ListSettings(r.Context(), pid)
	if err != nil {
		return domain.QuoteInput{}, errs, err
	}

	in := domain.QuoteInput{
		JobDate:  jobDate,
		Settings: domain.PricingSettingsFrom(settings),
		Lines:    make([]domain.QuoteLineInput, 0, len(lines)),
	}
	for i, l := range lines {
		field := "lines[" + strconv.Itoa(i) + "]"
		rate, known := byCode[l.RateCode]
		if !known {
			errs.Add(field+".rateCode", "there is no rate with this code on the rate card")
			continue
		}
		if l.QuantityMilli <= 0 {
			errs.Add(field+".quantityMilli", "quantity must be greater than zero")
			continue
		}
		if l.QuantityMilli > domain.MaxQuantityMilli {
			errs.Add(field+".quantityMilli", "quantity is above the highest quantity this app carries")
			continue
		}
		in.Lines = append(in.Lines, domain.QuoteLineInput{
			Rate: rate, Description: l.Description, QuantityMilli: l.QuantityMilli,
		})
	}
	return in, errs, nil
}
