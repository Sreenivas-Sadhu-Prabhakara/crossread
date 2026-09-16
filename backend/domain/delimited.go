package domain

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"
)

// Delimiter is one field separator this app knows how to look for.
type Delimiter struct {
	// Name is what the report and the database call it.
	Name string
	// Rune is the separator itself.
	Rune rune
}

// Delimiters are the separators auto-detection considers, in the order it
// prefers them when two of them fit equally well.
//
// The semicolon is on the list for a reason worth stating: a spreadsheet run
// under a locale whose decimal mark is the comma exports its "CSV" with
// semicolons, and a reader that assumes the comma reads the whole file as one
// column and reports nothing wrong with it.
func Delimiters() []Delimiter {
	return []Delimiter{
		{Name: "comma", Rune: ','},
		{Name: "semicolon", Rune: ';'},
		{Name: "tab", Rune: '\t'},
		{Name: "pipe", Rune: '|'},
	}
}

// DelimiterByName finds a delimiter by the name the database stores.
func DelimiterByName(name string) (Delimiter, bool) {
	for _, d := range Delimiters() {
		if d.Name == name {
			return d, true
		}
	}
	return Delimiter{}, false
}

// DelimiterNames lists the names a caller may ask for.
func DelimiterNames() []string {
	out := []string{}
	for _, d := range Delimiters() {
		out = append(out, d.Name)
	}
	return out
}

// Cell is one field of one row, with the place in the file it came from.
//
// Line and Column are the file's own numbering, taken from the reader rather
// than counted again afterwards: a finding that points at the wrong line is a
// false statement, and the one way to be sure is to never recompute the number.
type Cell struct {
	Text   string
	Line   int
	Column int
}

// Row is one data row, numbered from 1, with the physical line it starts on.
type Row struct {
	Number int
	Line   int
	Cells  []Cell
}

// Cell returns the cell at index i, or an empty cell with the row's own
// position when the row is short.
func (r Row) Cell(i int) Cell {
	if i < 0 || i >= len(r.Cells) {
		return Cell{Line: r.Line, Column: 1}
	}
	return r.Cells[i]
}

// Ragged is one row whose field count is not the header's.
type Ragged struct {
	Row    int
	Line   int
	Fields int
}

// Table is a delimited file as this app read it.
type Table struct {
	// Columns are the header names, with any byte-order mark already removed
	// from the first one. BOM says whether there was one.
	Columns []string
	Rows    []Row
	// Delimiter is the separator the file was read with.
	Delimiter Delimiter
	// LineCount is the number of physical lines in the file.
	LineCount int
	// BOM is true when a UTF-8 byte-order mark sat in front of the first column
	// name.
	BOM bool
	// Ragged lists the rows whose field count is not the header's.
	Ragged []Ragged
	// Lenient is true when the file could not be read by the strict reader and
	// the lenient one was used instead. LenientFrom is the line the strict
	// reader stopped at.
	Lenient     bool
	LenientFrom int
	// TooManyRows is true when the file carries more data rows than the run was
	// allowed to read. Nothing is computed from a table in that state: an
	// aggregate over part of a file, presented as an aggregate over the file,
	// is a wrong answer rather than a partial one.
	TooManyRows bool
	RowLimit    int
}

// ColumnIndex finds a column by name, matching byte for byte first and, failing
// that, ignoring case and surrounding space.
//
// The two-step is not sloppiness: a header that reads "  ID " in the file and
// "id" in a script is exactly the sort of disagreement this app is about, so the
// looser match is offered and the exact name that matched is reported back.
func (t Table) ColumnIndex(name string) (int, bool) {
	for i, c := range t.Columns {
		if c == name {
			return i, true
		}
	}
	want := strings.ToLower(strings.TrimSpace(name))
	for i, c := range t.Columns {
		if strings.ToLower(strings.TrimSpace(c)) == want {
			return i, true
		}
	}
	return 0, false
}

// ErrNoHeader is returned when the source carries no header row at all.
var ErrNoHeader = errors.New("the file carries no header row")

// utf8BOM is the byte-order mark as it appears at the head of a UTF-8 file.
const utf8BOM = "\ufeff"

// ParseTable reads a delimited file.
//
// delimiter is the separator to use; the zero Delimiter means "work it out".
// rowLimit caps how many data rows are read, and a file with more is returned
// with TooManyRows set and no rows at all.
//
// The reader is Go's encoding/csv, which is documented as reading the format of
// RFC 4180. It is used twice: strictly first, and only if that fails, in its
// lenient mode, with the line the strict reader gave up on recorded. A file
// that needs the lenient reader is a file two readers can disagree about, and
// this app says so rather than quietly picking one.
func ParseTable(source string, delimiter Delimiter, rowLimit int) (Table, error) {
	t := Table{LineCount: countLines(source), RowLimit: rowLimit}
	if strings.HasPrefix(source, utf8BOM) {
		t.BOM = true
		source = strings.TrimPrefix(source, utf8BOM)
	}
	if strings.TrimSpace(source) == "" {
		return t, ErrNoHeader
	}
	if delimiter.Rune == 0 {
		delimiter = detectDelimiter(source)
	}
	t.Delimiter = delimiter

	records, positions, failedAt, err := readAll(source, delimiter, false, rowLimit)
	if err != nil {
		records, positions, _, err = readAll(source, delimiter, true, rowLimit)
		if err != nil {
			return t, err
		}
		t.Lenient, t.LenientFrom = true, failedAt
	}
	if len(records) == 0 {
		return t, ErrNoHeader
	}
	if rowLimit > 0 && len(records)-1 > rowLimit {
		t.TooManyRows = true
		return t, nil
	}

	t.Columns = append([]string{}, records[0]...)
	width := len(t.Columns)
	for i := 1; i < len(records); i++ {
		row := Row{Number: i, Line: positions[i][0].Line}
		for j, text := range records[i] {
			row.Cells = append(row.Cells, Cell{
				Text:   text,
				Line:   positions[i][j].Line,
				Column: positions[i][j].Column,
			})
		}
		if len(records[i]) != width {
			t.Ragged = append(t.Ragged, Ragged{Row: row.Number, Line: row.Line, Fields: len(records[i])})
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

// position is where one field started.
type position struct {
	Line   int
	Column int
}

// readAll reads every record, keeping each field's position.
//
// FieldsPerRecord is -1 so that a row with the wrong number of fields is
// returned and counted rather than ending the read: a ragged row is one of the
// things this app reports, and a reader that stopped at the first one could
// never say how many there were.
func readAll(source string, d Delimiter, lenient bool, rowLimit int) ([][]string, [][]position, int, error) {
	r := csv.NewReader(strings.NewReader(source))
	r.Comma = d.Rune
	r.FieldsPerRecord = -1
	r.LazyQuotes = lenient
	r.ReuseRecord = false

	var (
		records   [][]string
		positions [][]position
	)
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			line := 0
			if errors.As(err, &pe) {
				line = pe.Line
			}
			return nil, nil, line, err
		}
		pos := make([]position, len(rec))
		for i := range rec {
			l, c := r.FieldPos(i)
			pos[i] = position{Line: l, Column: c}
		}
		records = append(records, rec)
		positions = append(positions, pos)
		if rowLimit > 0 && len(records) > rowLimit+1 {
			// One past the limit is enough to know the file is over it.
			break
		}
	}
	return records, positions, 0, nil
}

// detectDelimiter picks the separator that reads the head of the file as the
// widest consistent table.
//
// Consistency first, width second: a file of prose with commas in it reads as
// many columns of wildly varying width under the comma and as one column under
// the tab, and the tab is the better answer. The chosen separator is reported in
// every report, and the caller can always name one instead.
func detectDelimiter(source string) Delimiter {
	const sampleRecords = 10
	best := Delimiters()[0]
	bestScore, bestWidth := -1, 0
	for _, d := range Delimiters() {
		records, _, _, err := readAll(source, d, true, sampleRecords)
		if err != nil || len(records) == 0 {
			continue
		}
		width := len(records[0])
		same := 0
		for _, rec := range records {
			if len(rec) == width {
				same++
			}
		}
		if width < 2 {
			continue
		}
		score := same * 1000
		if score > bestScore || (score == bestScore && width > bestWidth) {
			best, bestScore, bestWidth = d, score, width
		}
	}
	return best
}

// countLines counts physical lines the way an editor does: the number of line
// terminators, plus one more if the last line has no terminator.
func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}
