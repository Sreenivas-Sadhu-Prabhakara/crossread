package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/db"
)

// Every test in this file runs against a real database, and none of them skips.
//
// That is the whole point of the SQLite edition: the database is a file this
// process creates in t.TempDir(), so there is no server to install, no
// container to wait for and no DATABASE_URL to set. A test that would have been
// skipped for want of a server is a test that was not run.
//
// backend/domain has no test in it that needs any of this, which is the point
// of the split: the engine is tested with no database at all.

const (
	profileOne = domain.DefaultProfileID
	profileTwo = int64(2)
)

func freshStore(t *testing.T) *SQLite {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return st
}

func migrated(t *testing.T) *SQLite {
	t.Helper()
	st := freshStore(t)
	if _, err := Migrate(context.Background(), st.DB()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

func seeded(t *testing.T) *SQLite {
	t.Helper()
	st := migrated(t)
	if err := Seed(context.Background(), st.DB(), SeedNone); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return st
}

func demoSeeded(t *testing.T) *SQLite {
	t.Helper()
	st := migrated(t)
	if err := Seed(context.Background(), st.DB(), SeedDemo); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return st
}

func mustDate(t *testing.T, s string) domain.Date {
	t.Helper()
	d, err := domain.ParseDate(s)
	if err != nil {
		t.Fatalf("fixture date %q: %v", s, err)
	}
	return d
}

func countRows(t *testing.T, st *SQLite, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := st.DB().QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count (%s): %v", query, err)
	}
	return n
}

func tableExists(t *testing.T, st *SQLite, name string) bool {
	t.Helper()
	var n int64
	if err := st.DB().QueryRowContext(context.Background(),
		`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&n); err != nil {
		t.Fatalf("look up %s: %v", name, err)
	}
	return n == 1
}

func migrationFileCount(t *testing.T) int {
	t.Helper()
	files, err := migrationFiles(db.Migrations, db.MigrationsDir)
	if err != nil {
		t.Fatalf("list migrations: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("db/migrations is empty")
	}
	return len(files)
}

// addSecondProfile gives the database a second tenant, so the isolation tests
// have somebody to be isolated from.
func addSecondProfile(t *testing.T, st *SQLite) {
	t.Helper()
	if _, err := st.DB().ExecContext(context.Background(),
		`INSERT INTO profiles (id, name) VALUES (?, 'second')`, profileTwo); err != nil {
		t.Fatalf("add a second profile: %v", err)
	}
}

// --- the engine -------------------------------------------------------------

// The three things SQLite will not do unless asked, each of which silently
// changes what every other test in this file proves.
func TestOpen_SetsThePragmasTheSchemaDependsOn(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	// Foreign keys are OFF by default in SQLite. Without this pragma the
	// composite tenancy keys in db/migrations are decoration, and
	// TestStore_CrossTenantInsertMustFail below would pass for no reason.
	var fk int
	if err := st.DB().QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys is %d, want 1: no foreign key in this schema is being enforced", fk)
	}

	var mode string
	if err := st.DB().QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode is %q, want \"wal\"", mode)
	}

	if got := st.DB().Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("MaxOpenConnections is %d, want 1", got)
	}
}

// The reference seed's merge rule is written as ON CONFLICT ... DO UPDATE ...
// WHERE, which SQLite gained in 3.24.0, and this package uses RETURNING, which
// arrived in 3.35.0. Both are exercised against the real schema rather than
// version-checked: a version string is a claim, and this is the thing itself.
func TestVersion_IsNewEnoughForTheSQLThisAppShips(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	v, err := st.Version(ctx)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	t.Logf("bundled SQLite version: %s", v)

	var major, minor, patch int
	if _, err := fmt.Sscanf(v, "%d.%d.%d", &major, &minor, &patch); err != nil {
		t.Fatalf("cannot read the version %q: %v", v, err)
	}
	if major < 3 || (major == 3 && minor < 35) {
		t.Fatalf("SQLite %d.%d.%d is too old: ON CONFLICT ... DO UPDATE needs 3.24 "+
			"and RETURNING needs 3.35", major, minor, patch)
	}

	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO read_setting (profile_id, setting_key, label, unit, value_int, source)
		VALUES (?, 'version_probe', 'Probe', 'count', 1, 'seed')
		ON CONFLICT (profile_id, setting_key) DO UPDATE
		   SET value_int = excluded.value_int
		 WHERE read_setting.source = 'seed'`, profileOne); err != nil {
		t.Fatalf("ON CONFLICT ... DO UPDATE ... WHERE is not available: %v", err)
	}
	var got int64
	if err := st.DB().QueryRowContext(ctx,
		`UPDATE read_setting SET value_int = 2
		  WHERE profile_id = ? AND setting_key = 'version_probe'
		 RETURNING value_int`, profileOne).Scan(&got); err != nil {
		t.Fatalf("RETURNING is not available: %v", err)
	}
	if got != 2 {
		t.Fatalf("RETURNING gave %d, want 2", got)
	}
}

// --- migrations -------------------------------------------------------------

func TestMigrate_AppliesToAnEmptyDatabase(t *testing.T) {
	st := freshStore(t)
	ctx := context.Background()

	applied, err := Migrate(ctx, st.DB())
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	want := migrationFileCount(t)
	if len(applied) != want {
		t.Fatalf("applied %d migrations (%v), want %d", len(applied), applied, want)
	}
	if n := countRows(t, st, `SELECT count(*) FROM schema_migrations`); n != int64(want) {
		t.Fatalf("schema_migrations holds %d rows, want %d", n, want)
	}
	for _, table := range []string{"profiles", "consumer", "divergence_rule",
		"read_setting", "read_report", "read_finding"} {
		if !tableExists(t, st, table) {
			t.Fatalf("table %s was not created", table)
		}
	}
	if n := countRows(t, st, `SELECT count(*) FROM profiles WHERE id = 1 AND name = 'default'`); n != 1 {
		t.Fatal("migration 0001 did not create the default profile")
	}
	// Schema only: the migration seeds nothing but that one profile.
	if n := countRows(t, st, `SELECT count(*) FROM consumer`); n != 0 {
		t.Fatalf("migrations inserted %d consumer rows; the corpus belongs in db/seed", n)
	}
}

func TestMigrate_IsIdempotent(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	before := ledger(t, st)
	applied, err := Migrate(ctx, st.DB())
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("the second run applied %v", applied)
	}
	if after := ledger(t, st); strings.Join(after, "|") != strings.Join(before, "|") {
		t.Fatalf("the ledger changed:\n  %v\n  %v", before, after)
	}
}

func ledger(t *testing.T, st *SQLite) []string {
	t.Helper()
	rows, err := st.DB().QueryContext(context.Background(),
		`SELECT version || '@' || applied_at FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan ledger: %v", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	return out
}

func TestMigrate_FailingFileLeavesNothingBehind(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	// The first statement succeeds and the second does not. The object the
	// first one creates is a view rather than a table, so this fixture does not
	// put a stray DDL statement anywhere outside db/.
	broken := fstest.MapFS{
		"migrations/0002_broken.sql": &fstest.MapFile{Data: []byte(
			"CREATE VIEW half_applied_view AS SELECT 1 AS one;\n" +
				"THIS IS NOT SQL;\n")},
	}
	applied, err := MigrateFS(ctx, st.DB(), broken, db.MigrationsDir, db.SchemaMigrationsDDL)
	if err == nil {
		t.Fatal("a broken migration was accepted")
	}
	if len(applied) != 0 {
		t.Fatalf("applied %v before failing, want nothing", applied)
	}
	if n := countRows(t, st, `SELECT count(*) FROM schema_migrations WHERE version = '0002'`); n != 0 {
		t.Fatal("the failed migration was recorded in schema_migrations")
	}
	if n := countRows(t, st,
		`SELECT count(*) FROM sqlite_master WHERE type = 'view' AND name = 'half_applied_view'`); n != 0 {
		t.Fatal("the failed migration left an object behind; the file was not one transaction")
	}
}

func TestMigrate_RejectsMisnamedAndDuplicateFiles(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	tests := []struct {
		name string
		fsys fstest.MapFS
	}{
		{"a file with no version prefix",
			fstest.MapFS{"migrations/add_index.sql": &fstest.MapFile{Data: []byte("SELECT 1;")}}},
		{"a version prefix that is not four digits",
			fstest.MapFS{"migrations/2_init.sql": &fstest.MapFile{Data: []byte("SELECT 1;")}}},
		{"two files sharing a version",
			fstest.MapFS{
				"migrations/0002_one.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
				"migrations/0002_two.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := MigrateFS(ctx, st.DB(), tc.fsys, db.MigrationsDir, db.SchemaMigrationsDDL); err == nil {
				t.Fatal("accepted, want an error")
			}
		})
	}
}

// --- the reference seed -----------------------------------------------------

func TestReferenceSeed_IsIdempotent(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	// Compare values row by row, not just counts: a seed that quietly rewrote a
	// value on every start would pass a count.
	before := snapshot(t, st)
	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("second seed: %v", err)
	}
	after := snapshot(t, st)
	if before != after {
		t.Fatalf("re-applying the reference seed changed something:\n%s\n---\n%s", before, after)
	}
	if n := countRows(t, st, `SELECT count(*) FROM consumer WHERE source = 'seed'`); n < 6 {
		t.Fatalf("the corpus carries %d seeded consumers", n)
	}
	if n := countRows(t, st, `SELECT count(*) FROM divergence_rule WHERE source = 'seed'`); n < 16 {
		t.Fatalf("the corpus carries %d seeded rules", n)
	}
}

func snapshot(t *testing.T, st *SQLite) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []string{
		`SELECT code || '|' || label || '|' || value_regime || '|' || identity_regime || '|' ||
		        order_regime || '|' || fixture_id || '|' || captured_by || '|' || basis || '|' ||
		        active || '|' || source FROM consumer ORDER BY code`,
		`SELECT code || '|' || title || '|' || tier || '|' || meaning || '|' || leaves_open || '|' ||
		        active || '|' || source FROM divergence_rule ORDER BY code`,
		`SELECT setting_key || '|' || label || '|' || unit || '|' || value_int || '|' || source
		   FROM read_setting ORDER BY setting_key`,
	} {
		rows, err := st.DB().QueryContext(context.Background(), q)
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				rows.Close()
				t.Fatalf("snapshot: %v", err)
			}
			b.WriteString(s)
			b.WriteString("\n")
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("snapshot: %v", err)
		}
		rows.Close()
	}
	return b.String()
}

// TestReferenceSeed_ProvenanceMerge is the whole of the merge rule, in one
// test: a row somebody edited is untouchable, and a row nobody edited is
// brought up to date.
func TestReferenceSeed_ProvenanceMerge(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	// One row edited through the app, which sets source = 'user'.
	edited, err := st.UpdateConsumer(ctx, profileOne, "sig15", domain.ConsumerUpdate{
		Label: "My own name for it", Value: domain.ValueSig15,
		Identity: domain.IdentityValue, Order: domain.OrderValue,
		FixtureID: "fixture_sig15.json", CapturedBy: "mine", Basis: "my own words",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if edited.Source != domain.SourceUser {
		t.Fatalf("a write through the app left the row as %q", edited.Source)
	}

	// And one row changed BEHIND the app's back, left at source = 'seed', so
	// the check below cannot pass by the seed being a no-op.
	if _, err := st.DB().ExecContext(ctx,
		`UPDATE consumer SET label = 'stale' WHERE profile_id = ? AND code = 'int64'`,
		profileOne); err != nil {
		t.Fatalf("make a stale row: %v", err)
	}

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	after, err := st.GetConsumer(ctx, profileOne, "sig15")
	if err != nil {
		t.Fatal(err)
	}
	if after.Label != "My own name for it" || after.Basis != "my own words" {
		t.Fatalf("the reference seed overwrote an edited row: %+v", after)
	}
	if after.Source != domain.SourceUser {
		t.Fatalf("the edited row's provenance changed to %q", after.Source)
	}

	stale, err := st.GetConsumer(ctx, profileOne, "int64")
	if err != nil {
		t.Fatal(err)
	}
	if stale.Label == "stale" {
		t.Fatal("an untouched default was not brought up to date, so the check above proves nothing")
	}
	if stale.Source != domain.SourceSeed {
		t.Fatalf("an untouched default's provenance changed to %q", stale.Source)
	}
}

func TestReferenceSeed_ProtectsAnEditedRuleAndAnEditedSetting(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.UpdateRule(ctx, profileOne, domain.RuleOrderDiscordant, domain.RuleUpdate{
		Title: "My own wording", Tier: domain.TierFile,
		Meaning: "what it means to me", LeavesOpen: "what it leaves to me",
	}); err != nil {
		t.Fatalf("update rule: %v", err)
	}
	if _, err := st.UpdateSetting(ctx, profileOne, domain.SettingExampleKeys, 9); err != nil {
		t.Fatalf("update setting: %v", err)
	}
	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	rule, err := st.GetRule(ctx, profileOne, domain.RuleOrderDiscordant)
	if err != nil {
		t.Fatal(err)
	}
	if rule.Title != "My own wording" || rule.Tier != domain.TierFile {
		t.Fatalf("an edited rule was overwritten: %+v", rule)
	}
	settings, err := st.ListSettings(ctx, profileOne)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range settings {
		if s.Key == domain.SettingExampleKeys && s.ValueInt != 9 {
			t.Fatalf("an edited setting was overwritten, it reads %d", s.ValueInt)
		}
	}
}

// TestReferenceSeed_DoesNotRestoreARetiredRow: retiring is how a corpus row is
// taken out of use, and a seed that switched it back on would make retiring
// pointless.
func TestReferenceSeed_DoesNotRestoreARetiredRow(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.SetConsumerActive(ctx, profileOne, "ieee754", false); err != nil {
		t.Fatalf("retire: %v", err)
	}
	if _, err := st.SetRuleActive(ctx, profileOne, domain.RuleKeyMerge, false); err != nil {
		t.Fatalf("retire rule: %v", err)
	}
	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	c, err := st.GetConsumer(ctx, profileOne, "ieee754")
	if err != nil {
		t.Fatal(err)
	}
	if c.Active {
		t.Fatal("the reference seed switched a retired consumer back on")
	}
	r, err := st.GetRule(ctx, profileOne, domain.RuleKeyMerge)
	if err != nil {
		t.Fatal(err)
	}
	if r.Active {
		t.Fatal("the reference seed switched a retired rule back on")
	}

	// And a retired row is out of the list the engine is given.
	active, err := st.ListConsumers(ctx, profileOne, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range active {
		if c.Code == "ieee754" {
			t.Fatal("a retired consumer is still in the active list")
		}
	}
}

// TestReferenceSeed_EveryShippedConsumerIsVerified: the word "verified" on a
// row means a fixture stands behind it, and every row this app ships has one.
func TestReferenceSeed_EveryShippedConsumerIsVerified(t *testing.T) {
	st := seeded(t)
	consumers, err := st.ListConsumers(context.Background(), profileOne, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(consumers) != 6 {
		t.Fatalf("the corpus ships %d consumers; the cap on the menu is six", len(consumers))
	}
	for _, c := range consumers {
		if !c.Verified() {
			t.Errorf("%s ships without a fixture", c.Code)
		}
		if !c.Computable() {
			t.Errorf("%s names a regime this build has no engine for: %s/%s/%s",
				c.Code, c.Value, c.Identity, c.Order)
		}
		if c.CapturedBy == "" {
			t.Errorf("%s does not say which engines its fixture was captured with", c.Code)
		}
		if c.Basis == "" {
			t.Errorf("%s does not state its reading rule", c.Code)
		}
	}
}

// --- the demo seed ----------------------------------------------------------

func TestDemoSeed_IsOptIn(t *testing.T) {
	plain := seeded(t)
	if n := countRows(t, plain, `SELECT count(*) FROM read_report`); n != 0 {
		t.Fatalf("%d sample runs arrived without --seed=demo", n)
	}
	if n := countRows(t, plain, `SELECT count(*) FROM read_finding`); n != 0 {
		t.Fatalf("%d sample findings arrived without --seed=demo", n)
	}

	withDemo := demoSeeded(t)
	if n := countRows(t, withDemo, `SELECT count(*) FROM read_report`); n < 3 {
		t.Fatalf("--seed=demo left %d sample runs", n)
	}
	if n := countRows(t, withDemo, `SELECT count(*) FROM read_finding`); n < 1 {
		t.Fatal("--seed=demo left no sample findings")
	}
}

// TestDemoSeed_EverySampleIsMarkedAsOne: the marker the interface keys its
// SAMPLE banner off has to be on every made-up row, and a real run must not be
// able to wear it.
func TestDemoSeed_EverySampleIsMarkedAsOne(t *testing.T) {
	st := demoSeeded(t)
	runs, err := st.ListRuns(context.Background(), profileOne, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) == 0 {
		t.Fatal("no sample runs")
	}
	for _, r := range runs {
		if !r.IsSample() {
			t.Errorf("the sample run %q does not carry the marker", r.Reference)
		}
		if r.Provenance != domain.SourceUser {
			t.Errorf("the sample run %q is marked %q; a sample stands for somebody's own file",
				r.Reference, r.Provenance)
		}
	}
	// The other half: a real run cannot be given the marker.
	errs := domain.RunInput{
		Reference: domain.SampleReferencePrefix + "9999", Title: "mine",
		Filename: "mine.csv", RunDate: mustDate(t, "2026-03-01"), Source: "id\n1\n2\n",
	}.Validate()
	if _, taken := errs["reference"]; !taken {
		t.Fatal("a real run can be saved under the sample marker, so the marker means nothing")
	}
}

// TestDemoSeed_FindingsAreRederivedFromTheStoredBytes is what keeps the sample
// honest.
//
// Every finding in db/seed/demo.sql is re-derived here by running the real
// engine over the bytes stored beside it, through the real corpus. If the
// engine changes and db/seed/demo.sql is not written again, this goes red
// rather than the sample quietly becoming a fiction about what the app does.
func TestDemoSeed_FindingsAreRederivedFromTheStoredBytes(t *testing.T) {
	st := demoSeeded(t)
	ctx := context.Background()

	consumers, err := st.ListConsumers(ctx, profileOne, true)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := st.ListRules(ctx, profileOne, true)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.ListSettings(ctx, profileOne)
	if err != nil {
		t.Fatal(err)
	}
	corpus := domain.NewConsumerSet(consumers)
	ruleSet := domain.NewRuleSet(rules)
	read := domain.ReadSettingsFrom(settings)

	summaries, err := st.ListRuns(ctx, profileOne, 0)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, summary := range summaries {
		run, err := st.GetRun(ctx, profileOne, summary.ID)
		if err != nil {
			t.Fatalf("read %s: %v", summary.Reference, err)
		}
		fresh := domain.Evaluate(domain.ReadRequest{
			Filename: run.Filename, Source: run.Source, KeyColumn: run.KeyColumn,
			DelimiterName: run.DelimiterName, Page: run.Page,
		}, corpus, ruleSet, read)

		if fresh.RowCount != run.RowCount {
			t.Errorf("%s: the stored file has %d rows and the sample says %d",
				run.Reference, fresh.RowCount, run.RowCount)
		}
		if fresh.Count() != run.FindingCount || fresh.Count() != len(run.Findings) {
			t.Fatalf("%s: the engine finds %d, the sample says %d and stores %d",
				run.Reference, fresh.Count(), run.FindingCount, len(run.Findings))
		}
		for i, want := range fresh.Findings {
			got := run.Findings[i]
			if got.RuleCode != want.RuleCode || got.Line != want.Line || got.Row != want.Row ||
				got.Detail != want.Detail || got.ConsumerCode != want.ConsumerCode ||
				got.AffectedRows != want.AffectedRows || got.Evidence != want.Evidence {
				t.Errorf("%s finding %d:\n  stored: %+v\n  engine: %+v", run.Reference, i+1, got, want)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no sample finding was re-derived, so this test proves nothing")
	}
	t.Logf("re-derived %d sample findings over %d sample runs", checked, len(summaries))
}

// TestDemoSeed_CarriesACleanSample: one of the samples has to break nothing, or
// the interface has never shown what "nothing diverged" looks like.
func TestDemoSeed_CarriesACleanSample(t *testing.T) {
	st := demoSeeded(t)
	runs, err := st.ListRuns(context.Background(), profileOne, 0)
	if err != nil {
		t.Fatal(err)
	}
	clean := 0
	for _, r := range runs {
		if r.FindingCount == 0 {
			clean++
		}
	}
	if clean == 0 {
		t.Fatal("every sample run has findings in it")
	}
}

// --- saved runs -------------------------------------------------------------

func sampleReport(t *testing.T, st *SQLite, source, key string) domain.Report {
	t.Helper()
	ctx := context.Background()
	consumers, err := st.ListConsumers(ctx, profileOne, true)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := st.ListRules(ctx, profileOne, true)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.ListSettings(ctx, profileOne)
	if err != nil {
		t.Fatal(err)
	}
	return domain.Evaluate(domain.ReadRequest{Filename: "mine.csv", Source: source, KeyColumn: key},
		domain.NewConsumerSet(consumers), domain.NewRuleSet(rules), domain.ReadSettingsFrom(settings))
}

func TestStore_SaveAndReadBackARun(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	source := "id,amount\r\n9007199254740993,1.005\r\n9007199254740992,2\r\n7,3\r\n"
	report := sampleReport(t, st, source, "id")
	if report.Count() == 0 {
		t.Fatal("the fixture produced no findings, so saving it proves nothing")
	}

	in := domain.RunInput{
		Reference: "RUN-0001", Title: "Monday's export", Filename: "mine.csv",
		RunDate: mustDate(t, "2026-03-02"), Source: source, KeyColumn: "id",
	}
	saved, err := st.CreateRun(ctx, profileOne, in, report)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved.ID == 0 || saved.FindingCount != report.Count() {
		t.Fatalf("saved %+v", saved)
	}

	back, err := st.GetRun(ctx, profileOne, saved.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if back.Source != source {
		t.Error("the file was not stored verbatim")
	}
	if back.RunDate.String() != "2026-03-02" {
		t.Errorf("the date came back as %s", back.RunDate)
	}
	if len(back.Findings) != report.Count() {
		t.Fatalf("%d findings came back, %d were saved", len(back.Findings), report.Count())
	}
	for i, want := range report.Findings {
		got := back.Findings[i]
		if got.RuleCode != want.RuleCode || got.Detail != want.Detail ||
			got.RuleTitle != want.RuleTitle || got.LeavesOpen != want.LeavesOpen ||
			got.Tier != want.Tier || got.Line != want.Line {
			t.Fatalf("finding %d came back as %+v, was %+v", i+1, got, want)
		}
	}

	// A saved run keeps the words it was produced under: editing the corpus
	// afterwards changes what the NEXT run says, never what an old one said.
	if _, err := st.UpdateRule(ctx, profileOne, back.Findings[0].RuleCode, domain.RuleUpdate{
		Title: "Rewritten afterwards", Tier: domain.TierFile,
		Meaning: "changed", LeavesOpen: "changed",
	}); err != nil {
		t.Fatalf("edit the corpus: %v", err)
	}
	again, err := st.GetRun(ctx, profileOne, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Findings[0].RuleTitle == "Rewritten afterwards" {
		t.Fatal("editing a rule rewrote a report somebody had already acted on")
	}
}

func TestStore_DuplicateReferenceIsRejected(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	source := "id\n1\n2\n"
	report := sampleReport(t, st, source, "id")
	in := domain.RunInput{Reference: "RUN-0001", Title: "One", Filename: "a.csv",
		RunDate: mustDate(t, "2026-03-02"), Source: source, KeyColumn: "id"}

	if _, err := st.CreateRun(ctx, profileOne, in, report); err != nil {
		t.Fatalf("first save: %v", err)
	}
	_, err := st.CreateRun(ctx, profileOne, in, report)
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("the second save gave %v, want ErrDuplicate", err)
	}
}

// TestStore_RefusesToSaveAReportThatIsNotTheWholeStory walks every branch that
// refuses a save. A half report saved as a whole one is the defect this guards.
func TestStore_RefusesToSaveAReportThatIsNotTheWholeStory(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	in := domain.RunInput{Reference: "RUN-0009", Title: "One", Filename: "a.csv",
		RunDate: mustDate(t, "2026-03-02"), Source: "id\n1\n2\n", KeyColumn: "id"}

	cases := []struct {
		name   string
		report domain.Report
	}{
		{"a file that was too large to read", domain.Report{TooLarge: true}},
		{"a file with more rows than one run covers", domain.Report{TooManyRows: true}},
		{"a file that is not a delimited table", domain.Report{Unreadable: true}},
		{"a list cut at the findings limit", domain.Report{Truncated: true, TruncatedAt: 2}},
		{"a finding from a consumer with no fixture", domain.Report{
			Findings: []domain.Finding{{RuleCode: "CR-KEY-MERGE", ConsumerCode: "guessed", InRollup: false}},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := st.CreateRun(ctx, profileOne, in, tc.report); err == nil {
				t.Fatal("it was saved")
			}
		})
	}
}

func TestStore_MissingRowsAreNotFound(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.GetConsumer(ctx, profileOne, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetConsumer gave %v", err)
	}
	if _, err := st.GetRule(ctx, profileOne, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetRule gave %v", err)
	}
	if _, err := st.GetRun(ctx, profileOne, 4242); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetRun gave %v", err)
	}
	if _, err := st.UpdateSetting(ctx, profileOne, "nope", 5); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("UpdateSetting gave %v", err)
	}
}

// TestStore_AStoredDateThatIsNotADateIsAnError: a run dated 0001-01-01 because
// the text was unreadable is a wrong figure shown as a fact.
func TestStore_AStoredDateThatIsNotADateIsAnError(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	source := "id\n1\n2\n"
	report := sampleReport(t, st, source, "id")
	saved, err := st.CreateRun(ctx, profileOne, domain.RunInput{
		Reference: "RUN-0002", Title: "One", Filename: "a.csv",
		RunDate: mustDate(t, "2026-03-02"), Source: source, KeyColumn: "id"}, report)
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	// The column's GLOB check is a shape check, so 2026-13-01 passes it. The
	// semantic rule is the domain's, and this is where the two meet.
	if _, err := st.DB().ExecContext(ctx,
		`UPDATE read_report SET run_date = '2026-13-01' WHERE profile_id = ? AND id = ?`,
		profileOne, saved.ID); err != nil {
		t.Fatalf("plant a bad date: %v", err)
	}
	if _, err := st.GetRun(ctx, profileOne, saved.ID); err == nil {
		t.Fatal("a stored month of 13 was read back as a date")
	}
}

// --- tenancy ----------------------------------------------------------------

func TestStore_ProfileIsolationOnReads(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	addSecondProfile(t, st)

	source := "id\n1\n2\n"
	report := sampleReport(t, st, source, "id")
	saved, err := st.CreateRun(ctx, profileOne, domain.RunInput{
		Reference: "RUN-0003", Title: "One", Filename: "a.csv",
		RunDate: mustDate(t, "2026-03-02"), Source: source, KeyColumn: "id"}, report)
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	// The second profile cannot see it, and is told it is not there rather than
	// that it is forbidden.
	if _, err := st.GetRun(ctx, profileTwo, saved.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the second profile read another profile's run: %v", err)
	}
	runs, err := st.ListRuns(ctx, profileTwo, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("the second profile can list %d of the first profile's runs", len(runs))
	}
	consumers, err := st.ListConsumers(ctx, profileTwo, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(consumers) != 0 {
		t.Fatalf("the second profile can see %d of the first profile's consumers", len(consumers))
	}
	if _, err := st.UpdateConsumer(ctx, profileTwo, "int64", domain.ConsumerUpdate{
		Label: "theirs", Value: domain.ValueInt64, Identity: domain.IdentityValue,
		Order: domain.OrderValue, Basis: "theirs",
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the second profile edited the first profile's consumer: %v", err)
	}
}

// TestStore_CrossTenantInsertMustFail: a single-column REFERENCES parent(id)
// does not enforce tenancy, and the read-side isolation test above does not
// catch it. This is the must-fail case.
func TestStore_CrossTenantInsertMustFail(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	addSecondProfile(t, st)

	source := "id\n1\n2\n"
	report := sampleReport(t, st, source, "id")
	first, err := st.CreateRun(ctx, profileOne, domain.RunInput{
		Reference: "RUN-0004", Title: "One", Filename: "a.csv",
		RunDate: mustDate(t, "2026-03-02"), Source: source, KeyColumn: "id"}, report)
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	// Give the second profile its own rule and consumer with the same codes, so
	// those references are satisfiable and the only thing left to reject the
	// insert is the composite key on the report.
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
		VALUES (?, 'CR-KEY-MERGE', 'theirs', 1, 'theirs', 'theirs', 'user')`, profileTwo); err != nil {
		t.Fatalf("give the second profile a rule: %v", err)
	}

	_, err = st.DB().ExecContext(ctx, `
		INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, row_no, line_no, tier)
		VALUES (?, ?, 1, 'CR-KEY-MERGE', 1, 2, 1)`, profileTwo, first.ID)
	if err == nil {
		t.Fatal("a finding for one profile was attached to another profile's run")
	}

	// The same insert for the right profile is accepted, so the test above is
	// not passing for some unrelated reason.
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, row_no, line_no, tier)
		VALUES (?, ?, 99, 'CR-KEY-MERGE', 1, 2, 1)`, profileOne, first.ID); err != nil {
		t.Fatalf("the same insert for the owning profile was rejected: %v", err)
	}
}

// TestStore_ANameCanStillBeRenamedAfterAnInstallHasUsedIt: the foreign keys
// onto the two corpus codes cascade an update, so a later version can rename or
// withdraw a shipped default on a database somebody has already saved runs to.
func TestStore_ANameCanStillBeRenamedAfterAnInstallHasUsedIt(t *testing.T) {
	st := demoSeeded(t)
	ctx := context.Background()

	before := countRows(t, st,
		`SELECT count(*) FROM read_finding WHERE profile_id = ? AND rule_code = 'CR-KEY-MERGE'`, profileOne)
	if before == 0 {
		t.Fatal("the demo seed saves no finding under that rule, so the rename proves nothing")
	}
	if _, err := st.DB().ExecContext(ctx,
		`UPDATE divergence_rule SET code = 'CR-KEY-MERGE-V2' WHERE profile_id = ? AND code = 'CR-KEY-MERGE'`,
		profileOne); err != nil {
		t.Fatalf("rename a shipped rule on a database that has used it: %v", err)
	}
	after := countRows(t, st,
		`SELECT count(*) FROM read_finding WHERE profile_id = ? AND rule_code = 'CR-KEY-MERGE-V2'`, profileOne)
	if after != before {
		t.Fatalf("%d of %d saved findings followed the rename", after, before)
	}

	// And the same for a consumer code.
	usedBy := countRows(t, st,
		`SELECT count(*) FROM read_finding WHERE profile_id = ? AND consumer_code = 'ieee754'`, profileOne)
	if usedBy == 0 {
		t.Fatal("the demo seed saves no finding naming that consumer")
	}
	if _, err := st.DB().ExecContext(ctx,
		`UPDATE consumer SET code = 'ieee754_v2' WHERE profile_id = ? AND code = 'ieee754'`,
		profileOne); err != nil {
		t.Fatalf("rename a shipped consumer: %v", err)
	}
	if n := countRows(t, st,
		`SELECT count(*) FROM read_finding WHERE profile_id = ? AND consumer_code = 'ieee754_v2'`,
		profileOne); n != usedBy {
		t.Fatalf("%d of %d saved findings followed the consumer rename", n, usedBy)
	}
}

// Two processes starting against the same brand-new file both migrate it. The
// check that decides whether a migration is needed and the act of applying it
// have to be one transaction, or both decide to apply 0001 and the loser dies
// on the ledger's UNIQUE constraint with a raw driver error on its first run.
func TestMigrate_TwoConnectionsAgainstOneFreshFileApplyItOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "race.db")
	const n = 6

	stores := make([]*SQLite, n)
	for i := range stores {
		st, err := Open(context.Background(), path)
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		defer st.Close()
		stores[i] = st
	}

	var wg sync.WaitGroup
	applied := make([][]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i, st := range stores {
		wg.Add(1)
		go func(i int, st *SQLite) {
			defer wg.Done()
			<-start
			applied[i], errs[i] = Migrate(context.Background(), st.DB())
		}(i, st)
	}
	close(start)
	wg.Wait()

	ran := 0
	for i := range stores {
		if errs[i] != nil {
			t.Errorf("connection %d failed to migrate a fresh database: %v", i, errs[i])
		}
		ran += len(applied[i])
	}
	if ran != migrationFileCount(t) {
		t.Fatalf("%d migrations were applied in all, want %d", ran, migrationFileCount(t))
	}
}

// TestEveryReferenceConsumerIsVerified is the other half of the shippedFixtures
// table in backend/domain: the domain test checks the table against the golden
// files on disk, and this one checks it against the corpus the app actually
// ships.
//
// If the reference seed and the table ever disagree about a consumer's reading
// rule, every shipped consumer stops being verified and every finding in the app
// falls out of the headline. That failure would otherwise be silent -- the app
// would keep running and just quietly claim less -- so it is caught here.
func TestEveryReferenceConsumerIsVerified(t *testing.T) {
	st := seeded(t)
	consumers, err := st.ListConsumers(context.Background(), profileOne, true)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(consumers) == 0 {
		t.Fatal("the reference seed shipped no consumers at all")
	}
	for _, c := range consumers {
		if !c.Verified() {
			t.Errorf("the shipped consumer %q (%s/%s/%s) names the fixture %q and is not verified "+
				"against it, so nothing it finds can reach the headline",
				c.Code, c.Value, c.Identity, c.Order, c.FixtureID)
		}
	}
}

// TestAnEditThatRewritesTheRuleLosesTheCapture is the reviewer's edit, all the
// way through the store: the row is saved, it keeps the fixture name the user
// sent, and it stops reporting itself as verified, because the named golden file
// was captured against a different reading rule.
func TestAnEditThatRewritesTheRuleLosesTheCapture(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	before, err := st.GetConsumer(ctx, profileOne, "bytes_exact")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !before.Verified() {
		t.Fatalf("the shipped row is not verified, so this test starts from the wrong place")
	}

	after, err := st.UpdateConsumer(ctx, profileOne, "bytes_exact", domain.ConsumerUpdate{
		Label: "Byte-exact text", Value: domain.ValueIEEE754,
		Identity: domain.IdentityValue, Order: domain.OrderValue,
		FixtureID: before.FixtureID, CapturedBy: before.CapturedBy,
		Basis: "totally different rule now",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if after.Verified() {
		t.Fatalf("a row rewritten to %s/%s/%s still claims %q stands behind it",
			after.Value, after.Identity, after.Order, after.FixtureID)
	}
	if !after.FixtureMismatch() {
		t.Error("the row does not report that the fixture it names no longer fits its rule")
	}

	// And it survives the round trip: this is a property of the row, not of the
	// value UpdateConsumer happened to return.
	reread, err := st.GetConsumer(ctx, profileOne, "bytes_exact")
	if err != nil {
		t.Fatalf("re-get: %v", err)
	}
	if reread.Verified() {
		t.Error("the row read back out of the database is verified again")
	}

	// Putting the rule back restores the capture, because the capture stands
	// behind that rule and always did.
	restored, err := st.UpdateConsumer(ctx, profileOne, "bytes_exact", domain.ConsumerUpdate{
		Label: before.Label, Value: before.Value, Identity: before.Identity, Order: before.Order,
		FixtureID: before.FixtureID, CapturedBy: before.CapturedBy, Basis: before.Basis,
	})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !restored.Verified() {
		t.Error("putting the reading rule back did not restore the capture that stands behind it")
	}
}
