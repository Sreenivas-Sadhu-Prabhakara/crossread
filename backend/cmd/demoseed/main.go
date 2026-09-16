// Command demoseed writes db/seed/demo.sql.
//
// The sample runs in the demo seed are not typed out by hand. They are what
// this build's own engine produced for the three sample files below, read
// through the real corpus out of a real (throwaway) database, and printed as
// SQL. A sample report somebody wrote by hand is a claim about what the app
// does; this one is the thing itself.
//
// backend/store/store_test.go re-derives every finding in db/seed/demo.sql from
// the bytes stored beside it on every test run, so if the engine changes and
// this file is not run again, the suite goes red rather than the sample quietly
// becoming a fiction.
//
// It is a development tool, not part of the product. The shipped binary is
// backend/cmd/server, and nothing in the app calls this.
//
// Usage: go run ./backend/cmd/demoseed > db/seed/demo.sql
package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/store"
)

// sample is one made-up file and how it is read.
//
// Every one of them is self-evidently fictional: the references start with the
// sample marker, the names in them are not names of anybody, and the interface
// keeps a SAMPLE banner up while any of these rows are present.
type sample struct {
	reference string
	title     string
	filename  string
	runDate   string
	key       string
	page      domain.PageConfig
	source    string
}

func samples() []sample {
	return []sample{
		{
			reference: domain.SampleReferencePrefix + "0001",
			title:     "Sample: an order export whose ids are too long for a double",
			filename:  "sample-orders.csv",
			runDate:   "2026-02-03",
			key:       "order_id",
			source: joinCRLF(
				"order_id,customer,amount",
				"9007199254740993,Sample Trading,1.005",
				"9007199254740992,SAMPLE TRADING,2.675",
				"1000000000000000001,Made Up Supplies,10.00",
				"1000000000000000002,made up supplies,0.1",
				"7,Not A Real Firm,0.2",
			),
		},
		{
			reference: domain.SampleReferencePrefix + "0002",
			title:     "Sample: a file every consumer reads the same way",
			filename:  "sample-agreed.csv",
			runDate:   "2026-02-03",
			key:       "id",
			source: joinCRLF(
				"id,amount",
				"1,10",
				"2,20",
				"3,30",
			),
		},
		{
			reference: domain.SampleReferencePrefix + "0004",
			title:     "Sample: one of everything, so every sentence is read once in the singular",
			filename:  "sample-singular.csv",
			runDate:   "2026-02-05",
			key:       "id",
			source: joinCRLF(
				"id,amount,note",
				"A-1,1.005,first",
				"a-1,2,second",
				"A-1,3,third",
				"B-2,4,fourth,extra",
			),
		},
		{
			reference: domain.SampleReferencePrefix + "0003",
			title:     "Sample: paging with the ORDER BY and the cursor under two rules",
			filename:  "sample-paging.csv",
			runDate:   "2026-02-04",
			key:       "page_key",
			page: domain.PageConfig{Mode: domain.PageSplit, Size: 2,
				SortConsumer: "ascii_ci", CursorConsumer: "bytes_exact"},
			source: joinCRLF(
				"page_key",
				"apple",
				"Banana",
				"Cherry",
				"date",
				"Elder",
			),
		},
	}
}

// joinCRLF joins the lines with CRLF and ends the file with one, so the sample
// carries the terminators a file exported from a spreadsheet actually carries
// and an editor tidying up db/seed/demo.sql cannot rewrite them.
func joinCRLF(lines ...string) string {
	return strings.Join(lines, "\r\n") + "\r\n"
}

func main() {
	os.Exit(run())
}

func run() int {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	dir, err := os.MkdirTemp("", "demoseed")
	if err != nil {
		slog.Error("temp dir", "err", err)
		return 1
	}
	defer os.RemoveAll(dir)

	db, err := store.Open(ctx, filepath.Join(dir, "demoseed.db"))
	if err != nil {
		slog.Error("open", "err", err)
		return 1
	}
	defer db.Close()
	if _, err := store.Migrate(ctx, db.DB()); err != nil {
		slog.Error("migrate", "err", err)
		return 1
	}
	if err := store.Seed(ctx, db.DB(), store.SeedNone); err != nil {
		slog.Error("seed", "err", err)
		return 1
	}

	consumers, err := db.ListConsumers(ctx, domain.DefaultProfileID, true)
	if err != nil {
		slog.Error("consumers", "err", err)
		return 1
	}
	rules, err := db.ListRules(ctx, domain.DefaultProfileID, true)
	if err != nil {
		slog.Error("rules", "err", err)
		return 1
	}
	settings, err := db.ListSettings(ctx, domain.DefaultProfileID)
	if err != nil {
		slog.Error("settings", "err", err)
		return 1
	}
	corpus := domain.NewConsumerSet(consumers)
	ruleSet := domain.NewRuleSet(rules)
	read := domain.ReadSettingsFrom(settings)

	var out bytes.Buffer
	out.WriteString(header)
	for _, s := range samples() {
		page := s.page
		if page.Mode == "" {
			page.Mode = domain.PageOff
		}
		if page.Size < 1 {
			page.Size = read.PageSize
		}
		report := domain.Evaluate(domain.ReadRequest{
			Filename: s.filename, Source: s.source, KeyColumn: s.key, Page: page,
		}, corpus, ruleSet, read)
		if !report.Read() {
			slog.Error("a sample file was not read", "reference", s.reference)
			return 1
		}
		if report.ExcludedFromRollup() > 0 {
			slog.Error("a sample carries a finding from a consumer with no fixture", "reference", s.reference)
			return 1
		}
		writeRun(&out, s, report)
	}

	if _, err := os.Stdout.Write(out.Bytes()); err != nil {
		slog.Error("write", "err", err)
		return 1
	}
	return 0
}

func writeRun(out *bytes.Buffer, s sample, report domain.Report) {
	fmt.Fprintf(out, `
INSERT INTO read_report (profile_id, reference, title, filename, run_date, source_text,
                         delimiter_name, key_column, page_size, page_mode,
                         sort_consumer, cursor_consumer, row_count, finding_count, source)
VALUES (1, %s, %s, %s, %s,
        %s,
        %s, %s, %d, %s, %s, %s, %d, %d, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;
`,
		q(s.reference), q(s.title), q(s.filename), q(s.runDate),
		sqlText(s.source),
		q(report.DelimiterName), q(report.KeyColumnUsed), report.Page.Size,
		q(string(report.Page.Mode)), q(report.Page.SortConsumer), q(report.Page.CursorConsumer),
		report.RowCount, report.Count())

	for _, f := range report.Findings {
		consumer := "NULL"
		if f.ConsumerCode != "" {
			consumer = q(f.ConsumerCode)
		}
		fmt.Fprintf(out, `
INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, %d, %s, %s, %s, %d, %d, %s, %d, %d,
       %s,
       %s,
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = %s
   AND dr.profile_id = 1 AND dr.code = %s
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;
`,
			f.FindingNo, q(f.RuleCode), consumer, q(f.OtherConsumer),
			f.Row, f.Line, q(f.Column), int(f.Tier), f.AffectedRows,
			q(f.Detail), q(f.Evidence),
			q(s.reference), q(f.RuleCode))
	}
}

// q quotes a string as a SQL literal.
func q(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// sqlText writes a file's bytes as an expression that cannot be rewritten by an
// editor.
//
// The line terminators are the point: a sample file whose CRLFs were quietly
// turned into LFs by a tidying editor would be a different file from the one
// the findings beside it were produced from. So every terminator is written as
// char(13) || char(10) rather than as a literal line break inside a quoted
// string.
func sqlText(source string) string {
	lines := strings.Split(strings.TrimSuffix(source, "\r\n"), "\r\n")
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		parts = append(parts, q(line))
	}
	return strings.Join(parts, " || char(13) || char(10) ||\n       ") +
		" || char(13) || char(10)"
}

const header = `-- Demo seed: three made-up files and the reports this build produced for them,
-- so a first run, a screenshot and the explainer's worked example have
-- something to show.
--
-- Applied ONLY when the server is started with --seed=demo, after the reference
-- seed. With no --seed=demo these tables stay empty.
--
-- Every row is self-evidently fictional: the references start with DEMO-, the
-- titles say so, the names in the files are not names of anybody, and the
-- interface shows a SAMPLE marker while any of these rows are present. A demo
-- row presented as real is a false claim.
--
-- These rows are source = 'user'. They stand for somebody's own files, not for
-- shipped defaults, so the reference seed never treats them as its own.
--
-- NOT TYPED OUT BY HAND. This file is written by
--
--     go run ./backend/cmd/demoseed > db/seed/demo.sql
--
-- which runs the real engine over the three files below through the real
-- corpus. TestDemoSeed_FindingsAreRederivedFromTheStoredBytes in
-- backend/store re-derives every finding here from the bytes stored beside it
-- on every test run: if the engine changes and this file is not written again,
-- the suite goes red rather than the sample quietly becoming a fiction about
-- what the app does.
--
-- The file text is written as its lines joined with char(13) || char(10), so
-- that the CRLF terminators are in the data and cannot be rewritten by an
-- editor tidying up this file.
--
-- The title and the sentence about what a finding does not settle are joined
-- from divergence_rule rather than written out, so a sample report and the
-- corpus cannot say two different things about the same rule.
`
