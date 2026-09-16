package domain

import (
	"strings"
	"testing"
)

// TestFieldPositionsComeFromTheReader: an anchor that points at the wrong line
// is a false statement, so the line numbers are taken from the reader and never
// counted again afterwards.
func TestFieldPositionsComeFromTheReader(t *testing.T) {
	// The third row's key is inside a quoted field carrying two line breaks, so
	// anything that counted rows instead of asking would be three lines out by
	// the end.
	source := "id,note\r\nA,one\r\nB,\"two\r\nlines\r\nhere\"\r\nC,three\r\n"
	table, err := ParseTable(source, Delimiter{}, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(table.Rows) != 3 {
		t.Fatalf("%d rows", len(table.Rows))
	}
	want := []struct {
		key  string
		line int
	}{{"A", 2}, {"B", 3}, {"C", 6}}
	for i, w := range want {
		cell := table.Rows[i].Cell(0)
		if cell.Text != w.key || cell.Line != w.line {
			t.Errorf("row %d: key %q on line %d, expected %q on line %d",
				i+1, cell.Text, cell.Line, w.key, w.line)
		}
	}
	if table.LineCount != 6 {
		t.Errorf("the file has %d physical lines, expected 6", table.LineCount)
	}
}

// TestDelimiterDetection.
func TestDelimiterDetection(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   string
	}{
		{"commas", "id,amount\n1,2\n3,4\n", "comma"},
		{"semicolons, as a spreadsheet under a comma-decimal locale writes them",
			"id;amount\n1;2,50\n3;4,75\n", "semicolon"},
		{"tabs", "id\tamount\n1\t2\n3\t4\n", "tab"},
		{"pipes", "id|amount\n1|2\n3|4\n", "pipe"},
		{"one column and a comma in the prose", "note\n\"a, b\"\n\"c, d\"\n", "comma"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			table, err := ParseTable(tc.source, Delimiter{}, 0)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if table.Delimiter.Name != tc.want {
				t.Fatalf("read as %s, expected %s (columns %v)", table.Delimiter.Name, tc.want, table.Columns)
			}
		})
	}
}

// TestANamedDelimiterIsUsedAsGiven: detection is a convenience, and a caller
// that names one is obeyed even when the guess would have been different.
func TestANamedDelimiterIsUsedAsGiven(t *testing.T) {
	source := "id;amount\n1;2\n3;4\n"
	table, err := ParseTable(source, Delimiter{Name: "comma", Rune: ','}, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(table.Columns) != 1 || table.Columns[0] != "id;amount" {
		t.Fatalf("columns %v", table.Columns)
	}
}

// TestByteOrderMarkIsStrippedAndReported.
func TestByteOrderMarkIsStrippedAndReported(t *testing.T) {
	table, err := ParseTable("\ufeffid,amount\n1,2\n3,4\n", Delimiter{}, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !table.BOM {
		t.Error("the mark was not reported")
	}
	if table.Columns[0] != "id" {
		t.Errorf("the first column is %q", table.Columns[0])
	}
	plain, _ := ParseTable("id,amount\n1,2\n3,4\n", Delimiter{}, 0)
	if plain.BOM {
		t.Error("a file with no mark was reported as having one")
	}
}

// TestRaggedRowsAreCountedNotFatal: a reader that stopped at the first ragged
// row could never say how many there were.
func TestRaggedRowsAreCountedNotFatal(t *testing.T) {
	table, err := ParseTable("id,amount\n1,2\n3,4,5\n6\n7,8\n", Delimiter{}, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(table.Rows) != 4 {
		t.Fatalf("%d rows were read", len(table.Rows))
	}
	if len(table.Ragged) != 2 {
		t.Fatalf("%d ragged rows, expected 2", len(table.Ragged))
	}
	if table.Ragged[0].Row != 2 || table.Ragged[0].Line != 3 || table.Ragged[0].Fields != 3 {
		t.Errorf("first ragged row: %+v", table.Ragged[0])
	}
	if table.Ragged[1].Row != 3 || table.Ragged[1].Fields != 1 {
		t.Errorf("second ragged row: %+v", table.Ragged[1])
	}
}

// TestTheLenientReaderIsReportedWhenItIsUsed: a file two readers can disagree
// about is a finding, not a silent choice.
func TestTheLenientReaderIsReportedWhenItIsUsed(t *testing.T) {
	table, err := ParseTable("id,note\nA,un\"quoted\nB,fine\n", Delimiter{}, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !table.Lenient {
		t.Fatal("the lenient reader was used and did not say so")
	}
	if table.LenientFrom < 1 {
		t.Errorf("the strict reader's stopping point was not recorded: %d", table.LenientFrom)
	}

	plain, _ := ParseTable("id,note\nA,ordinary\n", Delimiter{}, 0)
	if plain.Lenient {
		t.Error("a file the strict reader takes was reported as needing the lenient one")
	}
}

// TestRowLimitRefusesRatherThanTruncates: an aggregate over part of a file,
// presented as an aggregate over the file, is a wrong answer and not a partial
// one.
func TestRowLimitRefusesRatherThanTruncates(t *testing.T) {
	table, err := ParseTable("id\n1\n2\n3\n4\n", Delimiter{}, 2)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !table.TooManyRows {
		t.Fatal("a file over the row limit was read anyway")
	}
	if len(table.Rows) != 0 {
		t.Errorf("%d rows were kept from a file that was refused", len(table.Rows))
	}
	exact, _ := ParseTable("id\n1\n2\n", Delimiter{}, 2)
	if exact.TooManyRows || len(exact.Rows) != 2 {
		t.Errorf("a file exactly at the limit was refused: %v %d", exact.TooManyRows, len(exact.Rows))
	}
}

// TestColumnLookupIsExactFirst: the looser match is offered, and the exact one
// wins, because a header that differs only in case is precisely the sort of
// disagreement this app is about.
func TestColumnLookupIsExactFirst(t *testing.T) {
	table, err := ParseTable("ID, id \n1,2\n3,4\n", Delimiter{}, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if i, ok := table.ColumnIndex("ID"); !ok || i != 0 {
		t.Errorf("exact match found column %d (%v)", i, ok)
	}
	if i, ok := table.ColumnIndex(" id "); !ok || i != 1 {
		t.Errorf("exact match on the second column found %d (%v)", i, ok)
	}
	if i, ok := table.ColumnIndex("Id"); !ok || i != 0 {
		t.Errorf("the loose match found column %d (%v)", i, ok)
	}
	if _, ok := table.ColumnIndex("nope"); ok {
		t.Error("a column that is not there was found")
	}
}

// TestAFileWithNoHeaderIsAnError.
func TestAFileWithNoHeaderIsAnError(t *testing.T) {
	for _, source := range []string{"", "   ", "\n\n"} {
		if _, err := ParseTable(source, Delimiter{}, 0); err == nil {
			t.Errorf("%q was read as a table", source)
		}
	}
}

// TestDelimiterNamesAreTheOnesTheDatabaseStores.
func TestDelimiterNamesAreTheOnesTheDatabaseStores(t *testing.T) {
	for _, name := range DelimiterNames() {
		if _, ok := DelimiterByName(name); !ok {
			t.Errorf("%q is offered and cannot be looked up", name)
		}
	}
	if _, ok := DelimiterByName("colon"); ok {
		t.Error("a separator this app does not read was found")
	}
	if !strings.Contains(strings.Join(DelimiterNames(), ","), "semicolon") {
		t.Error("the semicolon is not on the list")
	}
}
