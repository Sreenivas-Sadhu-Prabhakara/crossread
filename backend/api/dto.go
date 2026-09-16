package api

import (
	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

// The shapes that cross the HTTP boundary.
//
// They are separate types from the domain's on purpose. The domain speaks in
// its own terms, and a JSON field name is a promise to a client: keeping them
// apart means a rename in one is not a silent break in the other, and it is
// where the provenance marker and the "unverified" flag are made explicit for
// an interface that has to draw them.

// --- consumers --------------------------------------------------------------

type consumerDTO struct {
	Code           string   `json:"code"`
	Label          string   `json:"label"`
	ValueRegime    string   `json:"valueRegime"`
	IdentityRegime string   `json:"identityRegime"`
	OrderRegime    string   `json:"orderRegime"`
	FixtureID      string   `json:"fixtureId"`
	CapturedBy     string   `json:"capturedBy"`
	Basis          string   `json:"basis"`
	Verified       bool     `json:"verified"`
	Computable     bool     `json:"computable"`
	Active         bool     `json:"active"`
	Source         string   `json:"source"`
	IsDefault      bool     `json:"isDefault"`
	UpdatedAt      string   `json:"updatedAt"`
	UnknownRegimes []string `json:"unknownRegimes"`
}

func consumerToDTO(c domain.Consumer) consumerDTO {
	unknown := c.UnknownRegimes()
	if unknown == nil {
		unknown = []string{}
	}
	return consumerDTO{
		Code:           c.Code,
		Label:          c.Label,
		ValueRegime:    string(c.Value),
		IdentityRegime: string(c.Identity),
		OrderRegime:    string(c.Order),
		FixtureID:      c.FixtureID,
		CapturedBy:     c.CapturedBy,
		Basis:          c.Basis,
		Verified:       c.Verified(),
		Computable:     c.Computable(),
		Active:         c.Active,
		Source:         string(c.Source),
		IsDefault:      c.Source.IsDefault(),
		UpdatedAt:      c.UpdatedAt.Format(timeLayout),
		UnknownRegimes: unknown,
	}
}

func consumersToDTO(in []domain.Consumer) []consumerDTO {
	out := make([]consumerDTO, 0, len(in))
	for _, c := range in {
		out = append(out, consumerToDTO(c))
	}
	return out
}

type consumersResponse struct {
	Consumers []consumerDTO `json:"consumers"`
}

type consumerResponse struct {
	Consumer consumerDTO `json:"consumer"`
}

// consumerUpdateRequest is the whole editable row. Every field is a pointer so
// that a missing field is told apart from an empty one and reported as missing
// rather than silently blanking a value somebody wrote.
type consumerUpdateRequest struct {
	Label          *string `json:"label"`
	ValueRegime    *string `json:"valueRegime"`
	IdentityRegime *string `json:"identityRegime"`
	OrderRegime    *string `json:"orderRegime"`
	FixtureID      *string `json:"fixtureId"`
	CapturedBy     *string `json:"capturedBy"`
	Basis          *string `json:"basis"`
}

func (r consumerUpdateRequest) toDomain() (domain.ConsumerUpdate, domain.FieldErrors) {
	errs := domain.FieldErrors{}
	required := map[string]*string{
		"label":          r.Label,
		"valueRegime":    r.ValueRegime,
		"identityRegime": r.IdentityRegime,
		"orderRegime":    r.OrderRegime,
		"basis":          r.Basis,
	}
	for field, value := range required {
		if value == nil {
			errs.Add(field, "this field is required")
		}
	}
	if !errs.OK() {
		return domain.ConsumerUpdate{}, errs
	}
	out := domain.ConsumerUpdate{
		Label:    *r.Label,
		Value:    domain.ValueRegime(*r.ValueRegime),
		Identity: domain.IdentityRegime(*r.IdentityRegime),
		Order:    domain.OrderRegime(*r.OrderRegime),
		Basis:    *r.Basis,
	}
	if r.FixtureID != nil {
		out.FixtureID = *r.FixtureID
	}
	if r.CapturedBy != nil {
		out.CapturedBy = *r.CapturedBy
	}
	return out, errs
}

type activeRequest struct {
	Active *bool `json:"active"`
}

// --- rules ------------------------------------------------------------------

type ruleDTO struct {
	Code       string `json:"code"`
	Title      string `json:"title"`
	Tier       int    `json:"tier"`
	TierLabel  string `json:"tierLabel"`
	Meaning    string `json:"meaning"`
	LeavesOpen string `json:"leavesOpen"`
	Active     bool   `json:"active"`
	Source     string `json:"source"`
	IsDefault  bool   `json:"isDefault"`
	UpdatedAt  string `json:"updatedAt"`
}

func ruleToDTO(r domain.Rule) ruleDTO {
	return ruleDTO{
		Code:       r.Code,
		Title:      r.Title,
		Tier:       int(r.Tier),
		TierLabel:  r.Tier.Label(),
		Meaning:    r.Meaning,
		LeavesOpen: r.LeavesOpen,
		Active:     r.Active,
		Source:     string(r.Source),
		IsDefault:  r.Source.IsDefault(),
		UpdatedAt:  r.UpdatedAt.Format(timeLayout),
	}
}

func rulesToDTO(in []domain.Rule) []ruleDTO {
	out := make([]ruleDTO, 0, len(in))
	for _, r := range in {
		out = append(out, ruleToDTO(r))
	}
	return out
}

type rulesResponse struct {
	Rules []ruleDTO `json:"rules"`
}

type ruleResponse struct {
	Rule ruleDTO `json:"rule"`
}

type ruleUpdateRequest struct {
	Title      *string `json:"title"`
	Tier       *int    `json:"tier"`
	Meaning    *string `json:"meaning"`
	LeavesOpen *string `json:"leavesOpen"`
}

func (r ruleUpdateRequest) toDomain() (domain.RuleUpdate, domain.FieldErrors) {
	errs := domain.FieldErrors{}
	if r.Title == nil {
		errs.Add("title", "this field is required")
	}
	if r.Tier == nil {
		errs.Add("tier", "this field is required")
	}
	if r.Meaning == nil {
		errs.Add("meaning", "this field is required")
	}
	if r.LeavesOpen == nil {
		errs.Add("leavesOpen", "this field is required")
	}
	if !errs.OK() {
		return domain.RuleUpdate{}, errs
	}
	return domain.RuleUpdate{
		Title:      *r.Title,
		Tier:       domain.Tier(*r.Tier),
		Meaning:    *r.Meaning,
		LeavesOpen: *r.LeavesOpen,
	}, errs
}

// --- settings ---------------------------------------------------------------

type settingDTO struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Unit      string `json:"unit"`
	ValueInt  int64  `json:"valueInt"`
	Source    string `json:"source"`
	IsDefault bool   `json:"isDefault"`
	UpdatedAt string `json:"updatedAt"`
}

func settingToDTO(s domain.Setting) settingDTO {
	return settingDTO{
		Key:       s.Key,
		Label:     s.Label,
		Unit:      s.Unit,
		ValueInt:  s.ValueInt,
		Source:    string(s.Source),
		IsDefault: s.Source.IsDefault(),
		UpdatedAt: s.UpdatedAt.Format(timeLayout),
	}
}

func settingsToDTO(in []domain.Setting) []settingDTO {
	out := make([]settingDTO, 0, len(in))
	for _, s := range in {
		out = append(out, settingToDTO(s))
	}
	return out
}

type settingsResponse struct {
	Settings []settingDTO `json:"settings"`
}

type settingResponse struct {
	Setting settingDTO `json:"setting"`
}

type settingUpdateRequest struct {
	ValueInt *int64 `json:"valueInt"`
}

// --- reading a file ---------------------------------------------------------

type findingDTO struct {
	FindingNo     int    `json:"findingNo"`
	RuleCode      string `json:"ruleCode"`
	ConsumerCode  string `json:"consumerCode"`
	OtherConsumer string `json:"otherConsumer"`
	Row           int    `json:"row"`
	Line          int    `json:"line"`
	Column        string `json:"column"`
	AffectedRows  int    `json:"affectedRows"`
	Detail        string `json:"detail"`
	Evidence      string `json:"evidence"`
	Tier          int    `json:"tier"`
	TierLabel     string `json:"tierLabel"`
	RuleTitle     string `json:"ruleTitle"`
	LeavesOpen    string `json:"leavesOpen"`
	InRollup      bool   `json:"inRollup"`
}

func findingToDTO(f domain.Finding) findingDTO {
	return findingDTO{
		FindingNo:     f.FindingNo,
		RuleCode:      f.RuleCode,
		ConsumerCode:  f.ConsumerCode,
		OtherConsumer: f.OtherConsumer,
		Row:           f.Row,
		Line:          f.Line,
		Column:        f.Column,
		AffectedRows:  f.AffectedRows,
		Detail:        f.Detail,
		Evidence:      f.Evidence,
		Tier:          int(f.Tier),
		TierLabel:     f.Tier.Label(),
		RuleTitle:     f.RuleTitle,
		LeavesOpen:    f.LeavesOpen,
		InRollup:      f.InRollup,
	}
}

func findingsToDTO(in []domain.Finding) []findingDTO {
	out := make([]findingDTO, 0, len(in))
	for _, f := range in {
		out = append(out, findingToDTO(f))
	}
	return out
}

type consequenceDTO struct {
	RuleCode     string `json:"ruleCode"`
	Sentence     string `json:"sentence"`
	AffectedRows int    `json:"affectedRows"`
}

type reportDTO struct {
	Filename            string           `json:"filename"`
	Delimiter           string           `json:"delimiter"`
	KeyColumn           string           `json:"keyColumn"`
	KeyColumnUsed       string           `json:"keyColumnUsed"`
	KeyColumnNote       string           `json:"keyColumnNote"`
	LineCount           int              `json:"lineCount"`
	RowCount            int              `json:"rowCount"`
	ColumnCount         int              `json:"columnCount"`
	DistinctKeys        int              `json:"distinctKeys"`
	ConsumersConsidered int              `json:"consumersConsidered"`
	ConsumersVerified   int              `json:"consumersVerified"`
	RulesConsidered     int              `json:"rulesConsidered"`
	Findings            []findingDTO     `json:"findings"`
	Consequences        []consequenceDTO `json:"consequences"`
	ExcludedFromRollup  int              `json:"excludedFromRollup"`
	TierCounts          map[string]int   `json:"tierCounts"`
	FindingCount        int              `json:"findingCount"`
	Clean               bool             `json:"clean"`
	Truncated           bool             `json:"truncated"`
	TruncatedAt         int              `json:"truncatedAt"`
	TooLarge            bool             `json:"tooLarge"`
	SizeBytes           int              `json:"sizeBytes"`
	LimitBytes          int              `json:"limitBytes"`
	TooManyRows         bool             `json:"tooManyRows"`
	RowLimit            int              `json:"rowLimit"`
	Unreadable          bool             `json:"unreadable"`
	UnreadableReason    string           `json:"unreadableReason"`
	NotComparable       bool             `json:"notComparable"`
	PageMode            string           `json:"pageMode"`
	PageSize            int              `json:"pageSize"`
	SortConsumer        string           `json:"sortConsumer"`
	CursorConsumer      string           `json:"cursorConsumer"`
	PageNote            string           `json:"pageNote"`
	Text                string           `json:"text"`
}

func reportToDTO(r domain.Report) reportDTO {
	tiers := map[string]int{}
	for t := domain.TierLowest; t <= domain.TierHighest; t++ {
		tiers[domain.Tier(t).Short()] = r.CountAtTier(domain.Tier(t))
	}
	consequences := make([]consequenceDTO, 0)
	for _, c := range r.Consequences() {
		consequences = append(consequences, consequenceDTO{
			RuleCode: c.RuleCode, Sentence: c.Sentence, AffectedRows: c.AffectedRows,
		})
	}
	return reportDTO{
		Filename:            r.Filename,
		Delimiter:           r.DelimiterName,
		KeyColumn:           r.KeyColumn,
		KeyColumnUsed:       r.KeyColumnUsed,
		KeyColumnNote:       r.KeyColumnNote,
		LineCount:           r.LineCount,
		RowCount:            r.RowCount,
		ColumnCount:         r.ColumnCount,
		DistinctKeys:        r.DistinctKeys,
		ConsumersConsidered: r.ConsumersConsidered,
		ConsumersVerified:   r.ConsumersVerified,
		RulesConsidered:     r.RulesConsidered,
		Findings:            findingsToDTO(r.Findings),
		Consequences:        consequences,
		ExcludedFromRollup:  r.ExcludedFromRollup(),
		TierCounts:          tiers,
		FindingCount:        r.Count(),
		Clean:               r.Clean(),
		Truncated:           r.Truncated,
		TruncatedAt:         r.TruncatedAt,
		TooLarge:            r.TooLarge,
		SizeBytes:           r.SizeBytes,
		LimitBytes:          r.LimitBytes,
		TooManyRows:         r.TooManyRows,
		RowLimit:            r.RowLimit,
		Unreadable:          r.Unreadable,
		UnreadableReason:    r.UnreadableReason,
		NotComparable:       r.NotComparable,
		PageMode:            string(r.Page.Mode),
		PageSize:            r.Page.Size,
		SortConsumer:        r.Page.SortConsumer,
		CursorConsumer:      r.Page.CursorConsumer,
		PageNote:            r.PageNote,
		Text:                r.Text(domain.TextOptions{Verbose: true}),
	}
}

type reportResponse struct {
	Report reportDTO `json:"report"`
}

// readRequest is a one-off read: a file, and how to read it. Nothing is saved.
type readRequest struct {
	Filename       string `json:"filename"`
	Source         string `json:"source"`
	KeyColumn      string `json:"keyColumn"`
	Delimiter      string `json:"delimiter"`
	PageMode       string `json:"pageMode"`
	PageSize       int    `json:"pageSize"`
	SortConsumer   string `json:"sortConsumer"`
	CursorConsumer string `json:"cursorConsumer"`
}

func (r readRequest) page() domain.PageConfig {
	return domain.PageConfig{
		Mode:           domain.PageMode(r.PageMode),
		Size:           r.PageSize,
		SortConsumer:   r.SortConsumer,
		CursorConsumer: r.CursorConsumer,
	}
}

// --- saved runs -------------------------------------------------------------

type runDTO struct {
	ID             int64        `json:"id"`
	Reference      string       `json:"reference"`
	Title          string       `json:"title"`
	Filename       string       `json:"filename"`
	RunDate        string       `json:"runDate"`
	Delimiter      string       `json:"delimiter"`
	KeyColumn      string       `json:"keyColumn"`
	PageMode       string       `json:"pageMode"`
	PageSize       int          `json:"pageSize"`
	SortConsumer   string       `json:"sortConsumer"`
	CursorConsumer string       `json:"cursorConsumer"`
	RowCount       int          `json:"rowCount"`
	FindingCount   int          `json:"findingCount"`
	IsSample       bool         `json:"isSample"`
	Source         string       `json:"source"`
	SourceText     string       `json:"sourceText,omitempty"`
	Findings       []findingDTO `json:"findings,omitempty"`
}

func runToDTO(r domain.Run) runDTO {
	return runDTO{
		ID:             r.ID,
		Reference:      r.Reference,
		Title:          r.Title,
		Filename:       r.Filename,
		RunDate:        r.RunDate.String(),
		Delimiter:      r.DelimiterName,
		KeyColumn:      r.KeyColumn,
		PageMode:       string(r.Page.Mode),
		PageSize:       r.Page.Size,
		SortConsumer:   r.Page.SortConsumer,
		CursorConsumer: r.Page.CursorConsumer,
		RowCount:       r.RowCount,
		FindingCount:   r.FindingCount,
		IsSample:       r.IsSample(),
		Source:         r.Source,
		SourceText:     r.Source,
		Findings:       findingsToDTO(r.Findings),
	}
}

func runsToDTO(in []domain.Run) []runDTO {
	out := make([]runDTO, 0, len(in))
	for _, r := range in {
		dto := runToDTO(r)
		// A list is a list. The file itself and the findings are on the one
		// endpoint that returns a single run.
		dto.SourceText = ""
		dto.Source = ""
		dto.Findings = nil
		out = append(out, dto)
	}
	return out
}

type runsResponse struct {
	Runs []runDTO `json:"runs"`
}

type saveRunRequest struct {
	Reference      string `json:"reference"`
	Title          string `json:"title"`
	Filename       string `json:"filename"`
	RunDate        string `json:"runDate"`
	Source         string `json:"source"`
	KeyColumn      string `json:"keyColumn"`
	Delimiter      string `json:"delimiter"`
	PageMode       string `json:"pageMode"`
	PageSize       int    `json:"pageSize"`
	SortConsumer   string `json:"sortConsumer"`
	CursorConsumer string `json:"cursorConsumer"`
}

func (r saveRunRequest) page() domain.PageConfig {
	return domain.PageConfig{
		Mode:           domain.PageMode(r.PageMode),
		Size:           r.PageSize,
		SortConsumer:   r.SortConsumer,
		CursorConsumer: r.CursorConsumer,
	}
}

// --- health -----------------------------------------------------------------

type healthResponse struct {
	Status    string `json:"status"`
	Consumers int    `json:"consumers"`
	Verified  int    `json:"verified"`
	Rules     int    `json:"rules"`
}

// timeLayout is how a timestamp is rendered to a client: ISO-8601, UTC, to the
// second, the same shape the database stores.
const timeLayout = "2006-01-02T15:04:05Z"
