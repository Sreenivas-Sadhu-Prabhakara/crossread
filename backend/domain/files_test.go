package domain

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The hand-written files in testdata/files, each written to trigger particular
// findings, with the exact codes and the exact places asserted.
//
// They are the same files scripts/README shows the command line being run
// against, so what a reader sees in a terminal and what this test asserts are
// the same thing.

type fileCase struct {
	name  string
	file  string
	key   string
	page  PageConfig
	codes []string
	// anchors maps a rule code to the row and line the finding must be at, so a
	// finding that drifted one row down fails here rather than in a report
	// somebody was reading.
	anchors map[string][2]int
}

func fileCases() []fileCase {
	return []fileCase{
		{
			name:  "a file every consumer reads the same way",
			file:  "clean.csv",
			key:   "id",
			codes: []string{},
		},
		{
			name: "order ids two of the consumers cannot tell apart",
			file: "merging-ids.csv",
			key:  "order_id",
			codes: []string{RuleKeyDistinctDrop, RuleKeyMerge, RuleCellRounded,
				RuleCellRejected, RuleTotalDiverges},
			anchors: map[string][2]int{
				// The merge is anchored at the first row of the biggest group,
				// which is the first data row, on the second physical line.
				RuleKeyMerge: {1, 2},
			},
		},
		{
			name: "keys a paginated reader serves twice and never serves",
			file: "paging-keys.csv",
			key:  "page_key",
			page: PageConfig{Mode: PageSplit, Size: 2,
				SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"},
			codes: []string{RuleOrderDiscordant, RulePageDuplicate, RulePageSkip},
			anchors: map[string][2]int{
				// "apple" is the first row; "Elder" is the fifth, on line six.
				RulePageDuplicate: {1, 2},
				RulePageSkip:      {5, 6},
			},
		},
		{
			name:  "a semicolon file whose key already repeats",
			file:  "semicolon-and-repeats.csv",
			key:   "id",
			codes: []string{RuleKeyDuplicateExact},
			anchors: map[string][2]int{
				RuleKeyDuplicateExact: {1, 2},
			},
		},
		{
			name: "a ragged row and a key a whole-number reader refuses",
			file: "ragged-and-refused.csv",
			key:  "id",
			codes: []string{RuleKeyDistinctDrop, RuleKeyRejected, RuleOrderDiscordant,
				RuleRowRagged},
			anchors: map[string][2]int{
				RuleRowRagged:   {3, 4},
				RuleKeyRejected: {3, 4},
			},
		},
	}
}

func TestHandWrittenFiles(t *testing.T) {
	consumers, rules, settings := testCorpus()
	for _, tc := range fileCases() {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join("testdata", "files", tc.file)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			rep := Evaluate(ReadRequest{
				Filename: tc.file, Source: string(raw), KeyColumn: tc.key, Page: tc.page,
			}, consumers, rules, settings)

			got := codesOf(rep)
			want := append([]string{}, tc.codes...)
			sort.Strings(want)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("codes\n  got:  %v\n  want: %v\n\n%s", got, want,
					rep.Text(TextOptions{Verbose: true}))
			}
			for code, at := range tc.anchors {
				f := findingFor(t, rep, code)
				if f.Row != at[0] || f.Line != at[1] {
					t.Errorf("%s is anchored at row %d line %d, expected row %d line %d",
						code, f.Row, f.Line, at[0], at[1])
				}
			}
			if len(tc.codes) == 0 && !rep.Clean() {
				t.Fatalf("a file meant to say nothing said something:\n%s",
					rep.Text(TextOptions{Verbose: true}))
			}
		})
	}
}

// TestTheSemicolonFileIsReadAsSemicolons: a spreadsheet run under a locale whose
// decimal mark is the comma exports its "CSV" with semicolons, and a reader that
// assumes the comma reads the whole file as one column and reports nothing wrong
// with it.
func TestTheSemicolonFileIsReadAsSemicolons(t *testing.T) {
	consumers, rules, settings := testCorpus()
	raw, err := os.ReadFile(filepath.Join("testdata", "files", "semicolon-and-repeats.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rep := Evaluate(ReadRequest{Filename: "f.csv", Source: string(raw), KeyColumn: "id"},
		consumers, rules, settings)
	if rep.DelimiterName != "semicolon" || rep.ColumnCount != 2 {
		t.Fatalf("read as %s with %d columns", rep.DelimiterName, rep.ColumnCount)
	}
	// And told to read it as commas, it is one column and the key column is the
	// whole row -- which is what the reader that assumed the comma saw.
	asCommas := Evaluate(ReadRequest{Filename: "f.csv", Source: string(raw),
		DelimiterName: "comma"}, consumers, rules, settings)
	if asCommas.ColumnCount != 1 {
		t.Fatalf("forced to commas it read %d columns", asCommas.ColumnCount)
	}
}
