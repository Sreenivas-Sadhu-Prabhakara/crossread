package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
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
// of the split: the calculation is tested with no database at all.

const profileOne = domain.DefaultProfileID

// freshStore returns a store onto a brand-new, empty database file. Each test
// gets its own file, so the order tests run in cannot matter.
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

// migrated returns a store with every migration applied and nothing seeded.
func migrated(t *testing.T) *SQLite {
	t.Helper()
	st := freshStore(t)
	if _, err := Migrate(context.Background(), st.DB()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

// seeded returns a store with every migration applied and the reference seed
// applied once.
func seeded(t *testing.T) *SQLite {
	t.Helper()
	st := migrated(t)
	if err := Seed(context.Background(), st.DB(), SeedNone); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return st
}

// mustDate parses a fixture date and fails the test rather than discarding the
// error.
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

// migrationFileCount is how many files db/migrations holds, read from the
// embedded filesystem rather than hard-coded, so adding a migration does not
// silently make the test assert the old number.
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

// --- the engine ------------------------------------------------------------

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

	// One connection, so two writers cannot race for SQLite's database-wide
	// write lock and turn a save into SQLITE_BUSY.
	if got := st.DB().Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("MaxOpenConnections is %d, want 1", got)
	}
}

// The reference seed's merge rule is written as ON CONFLICT ... DO UPDATE ...
// WHERE, which SQLite gained in 3.24.0, and this package uses RETURNING, which
// arrived in 3.35.0. The version is asserted rather than assumed, and printed,
// because on an older library the seed would fail to parse at run time.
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

	// And both features are exercised against the real schema, not just
	// version-checked. A version string is a claim; this is the thing itself.
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO pricing_setting (profile_id, setting_key, label, unit, value_int, source)
		VALUES (?, 'version_probe', 'Probe', 'count', 1, 'seed')
		ON CONFLICT (profile_id, setting_key) DO UPDATE
		   SET value_int = excluded.value_int
		 WHERE pricing_setting.source = 'seed'`, profileOne); err != nil {
		t.Fatalf("ON CONFLICT ... DO UPDATE ... WHERE is not available: %v", err)
	}
	var got int64
	if err := st.DB().QueryRowContext(ctx,
		`UPDATE pricing_setting SET value_int = 2
		  WHERE profile_id = ? AND setting_key = 'version_probe'
		 RETURNING value_int`, profileOne).Scan(&got); err != nil {
		t.Fatalf("RETURNING is not available: %v", err)
	}
	if got != 2 {
		t.Fatalf("RETURNING gave %d, want 2", got)
	}
}

// --- migrations ------------------------------------------------------------

// Every constraint test in this file rests on the migrations having applied, so
// this is the first thing asserted. A constraint test that runs against a
// database whose migration failed proves nothing.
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

	// Every table the app needs exists, and the profile every foreign key
	// points at is there.
	for _, table := range []string{"profiles", "rate_card", "pricing_setting", "jobs", "job_lines"} {
		if !tableExists(t, st, table) {
			t.Fatalf("table %s was not created", table)
		}
	}
	if n := countRows(t, st, `SELECT count(*) FROM profiles WHERE id = 1 AND name = 'default'`); n != 1 {
		t.Fatal("migration 0001 did not create the default profile")
	}

	// Schema only: the migration seeds nothing but that one profile.
	if n := countRows(t, st, `SELECT count(*) FROM rate_card`); n != 0 {
		t.Fatalf("migrations inserted %d rate_card rows; reference data belongs in db/seed", n)
	}
}

func TestMigrate_IsIdempotent(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	type ledgerRow struct {
		version   string
		appliedAt string
	}
	read := func() []ledgerRow {
		rows, err := st.DB().QueryContext(ctx, `SELECT version, applied_at FROM schema_migrations ORDER BY version`)
		if err != nil {
			t.Fatalf("read ledger: %v", err)
		}
		defer rows.Close()
		var out []ledgerRow
		for rows.Next() {
			var r ledgerRow
			if err := rows.Scan(&r.version, &r.appliedAt); err != nil {
				t.Fatalf("scan ledger: %v", err)
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("read ledger: %v", err)
		}
		return out
	}

	before := read()
	applied, err := Migrate(ctx, st.DB())
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("second run applied %v, want nothing", applied)
	}
	after := read()
	if len(before) != len(after) {
		t.Fatalf("ledger went from %d rows to %d", len(before), len(after))
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("ledger row %d changed: %+v -> %+v", i, before[i], after[i])
		}
	}
}

// A migration that fails must leave nothing behind: not a partial object, not a
// ledger row. One transaction per file is what guarantees it, and SQLite honours
// it for schema changes as well as for rows.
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
		{
			"a file with no version prefix",
			fstest.MapFS{"migrations/add_index.sql": &fstest.MapFile{Data: []byte("SELECT 1;")}},
		},
		{
			"a version prefix that is not four digits",
			fstest.MapFS{"migrations/2_init.sql": &fstest.MapFile{Data: []byte("SELECT 1;")}},
		},
		{
			"two files sharing a version",
			fstest.MapFS{
				"migrations/0002_one.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
				"migrations/0002_two.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := MigrateFS(ctx, st.DB(), tc.fsys, db.MigrationsDir, db.SchemaMigrationsDDL); err == nil {
				t.Fatal("accepted, want an error")
			}
		})
	}
}

// --- the reference seed ----------------------------------------------------

func TestReferenceSeed_IsIdempotent(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	// Compare values row by row, not just counts: a seed that quietly rewrote a
	// value would keep the count identical.
	type snapshot struct {
		key  string
		text string
	}
	read := func(query string) []snapshot {
		rows, err := st.DB().QueryContext(ctx, query)
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		defer rows.Close()
		var out []snapshot
		for rows.Next() {
			var s snapshot
			if err := rows.Scan(&s.key, &s.text); err != nil {
				t.Fatalf("snapshot scan: %v", err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		return out
	}

	const rateSQL = `SELECT code,
	                        label || '|' || unit || '|' || rate_paise || '|' || min_qty_milli || '|' ||
	                        step_qty_milli || '|' || max_qty_milli || '|' || active || '|' || source || '|' ||
	                        updated_at
	                   FROM rate_card ORDER BY code`
	const settingSQL = `SELECT setting_key,
	                           label || '|' || unit || '|' || value_int || '|' || source || '|' || updated_at
	                      FROM pricing_setting ORDER BY setting_key`

	ratesBefore, settingsBefore := read(rateSQL), read(settingSQL)
	if len(ratesBefore) == 0 || len(settingsBefore) == 0 {
		t.Fatal("the reference seed produced no rows; it is supposed to be the app's onboarding")
	}

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("second seed: %v", err)
	}

	ratesAfter, settingsAfter := read(rateSQL), read(settingSQL)
	if len(ratesBefore) != len(ratesAfter) || len(settingsBefore) != len(settingsAfter) {
		t.Fatalf("row counts changed: rates %d->%d, settings %d->%d",
			len(ratesBefore), len(ratesAfter), len(settingsBefore), len(settingsAfter))
	}
	for i := range ratesBefore {
		if ratesBefore[i] != ratesAfter[i] {
			t.Errorf("rate %s changed on re-seed:\n before %s\n  after %s",
				ratesBefore[i].key, ratesBefore[i].text, ratesAfter[i].text)
		}
	}
	for i := range settingsBefore {
		if settingsBefore[i] != settingsAfter[i] {
			t.Errorf("setting %s changed on re-seed:\n before %s\n  after %s",
				settingsBefore[i].key, settingsBefore[i].text, settingsAfter[i].text)
		}
	}

	// Every seeded row is marked as the shipped default until somebody edits it.
	if n := countRows(t, st, `SELECT count(*) FROM rate_card WHERE source <> 'seed'`); n != 0 {
		t.Fatalf("%d freshly seeded rate rows are not marked 'seed'", n)
	}
}

// The merge rule, in one test.
//
// A shipped default must reach a shopkeeper who never touched that row, and
// must never overwrite one who deliberately changed it. Both halves are
// asserted in the same run: if only the first were checked, the test would pass
// just as well on a seed that does nothing at all.
func TestReferenceSeed_ProvenanceMerge(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	const edited = "labour_hour"
	const untouched = "material_sheet"

	before, err := st.GetRate(ctx, profileOne, edited)
	if err != nil {
		t.Fatalf("get %s: %v", edited, err)
	}
	if before.Source != domain.SourceSeed {
		t.Fatalf("%s starts as %q, want %q", edited, before.Source, domain.SourceSeed)
	}

	// The shopkeeper changes a rate. Any write through the store flips the row
	// to the user's, permanently.
	userRate := before.RatePaise + 8888
	afterEdit, err := st.UpdateRate(ctx, profileOne, edited, domain.RateUpdate{
		Label: before.Label, Unit: before.Unit, RatePaise: userRate,
		MinQtyMilli: before.MinQtyMilli, StepQtyMilli: before.StepQtyMilli, MaxQtyMilli: before.MaxQtyMilli,
	})
	if err != nil {
		t.Fatalf("update %s: %v", edited, err)
	}
	if afterEdit.Source != domain.SourceUser {
		t.Fatalf("after a write %s is %q, want %q", edited, afterEdit.Source, domain.SourceUser)
	}

	// A sibling row is left as the shopkeeper found it, but its shipped value is
	// changed underneath, standing in for a new version of the app arriving with
	// a better default. Its source stays 'seed', because nobody edited it.
	shipped, err := st.GetRate(ctx, profileOne, untouched)
	if err != nil {
		t.Fatalf("get %s: %v", untouched, err)
	}
	if _, err := st.DB().ExecContext(ctx,
		`UPDATE rate_card SET rate_paise = ? WHERE profile_id = ? AND code = ?`,
		shipped.RatePaise-4321, profileOne, untouched); err != nil {
		t.Fatalf("stale the untouched row: %v", err)
	}

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	// The shopkeeper's figure survived, and is still theirs.
	gotEdited, err := st.GetRate(ctx, profileOne, edited)
	if err != nil {
		t.Fatalf("get %s: %v", edited, err)
	}
	if gotEdited.RatePaise != userRate {
		t.Errorf("the re-seed overwrote an edited row: %s is %d, want %d",
			edited, gotEdited.RatePaise, userRate)
	}
	if gotEdited.Source != domain.SourceUser {
		t.Errorf("the re-seed reset provenance: %s is %q, want %q",
			edited, gotEdited.Source, domain.SourceUser)
	}

	// The untouched row did get the shipped value, so this test cannot pass by
	// the seed being a no-op.
	gotUntouched, err := st.GetRate(ctx, profileOne, untouched)
	if err != nil {
		t.Fatalf("get %s: %v", untouched, err)
	}
	if gotUntouched.RatePaise != shipped.RatePaise {
		t.Errorf("the re-seed did not update an untouched row: %s is %d, want %d",
			untouched, gotUntouched.RatePaise, shipped.RatePaise)
	}
	if gotUntouched.Source != domain.SourceSeed {
		t.Errorf("%s is %q, want %q", untouched, gotUntouched.Source, domain.SourceSeed)
	}
}

// A setting the shopkeeper changed is protected by the same rule.
func TestReferenceSeed_ProtectsAnEditedSetting(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	updated, err := st.UpdateSetting(ctx, profileOne, domain.SettingMinimumJobChargePaise, 77777)
	if err != nil {
		t.Fatalf("update setting: %v", err)
	}
	if updated.Source != domain.SourceUser {
		t.Fatalf("after a write the setting is %q, want %q", updated.Source, domain.SourceUser)
	}

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	settings, err := st.ListSettings(ctx, profileOne)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	for _, s := range settings {
		if s.Key != domain.SettingMinimumJobChargePaise {
			continue
		}
		if s.ValueInt != 77777 || s.Source != domain.SourceUser {
			t.Fatalf("the re-seed overwrote an edited setting: %+v", s)
		}
		return
	}
	t.Fatalf("%s is missing from the settings table", domain.SettingMinimumJobChargePaise)
}

// A retired reference row stays retired. Deletion is a retirement here for
// exactly this reason: a deleted row would be resurrected by the next seed.
func TestReferenceSeed_DoesNotRestoreARetiredRate(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.SetRateActive(ctx, profileOne, "delivery_local", false); err != nil {
		t.Fatalf("retire: %v", err)
	}
	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	r, err := st.GetRate(ctx, profileOne, "delivery_local")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if r.Active {
		t.Fatal("the re-seed brought a retired rate back")
	}

	active, err := st.ListRates(ctx, profileOne, false)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, x := range active {
		if x.Code == "delivery_local" {
			t.Fatal("a retired rate is still listed as active")
		}
	}
	all, err := st.ListRates(ctx, profileOne, true)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != len(active)+1 {
		t.Fatalf("listing with retired rows gave %d, active gave %d", len(all), len(active))
	}
}

// --- the demo seed ---------------------------------------------------------

func TestDemoSeed_IsOptIn(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()

	if err := Seed(ctx, st.DB(), SeedNone); err != nil {
		t.Fatalf("seed none: %v", err)
	}
	if n := countRows(t, st, `SELECT count(*) FROM jobs`); n != 0 {
		t.Fatalf("%d demo jobs appeared without --seed=demo", n)
	}
	if n := countRows(t, st, `SELECT count(*) FROM job_lines`); n != 0 {
		t.Fatalf("%d demo job lines appeared without --seed=demo", n)
	}
	if n := countRows(t, st, `SELECT count(*) FROM rate_card`); n == 0 {
		t.Fatal("the reference seed did not run")
	}

	if err := Seed(ctx, st.DB(), SeedDemo); err != nil {
		t.Fatalf("seed demo: %v", err)
	}
	jobs := countRows(t, st, `SELECT count(*) FROM jobs`)
	lines := countRows(t, st, `SELECT count(*) FROM job_lines`)
	if jobs == 0 || lines == 0 {
		t.Fatalf("--seed=demo produced %d jobs and %d lines", jobs, lines)
	}

	// Demo rows stand for the shopkeeper's own entries, so they must not
	// masquerade as shipped defaults.
	if n := countRows(t, st, `SELECT count(*) FROM jobs WHERE source <> 'user'`); n != 0 {
		t.Fatalf("%d demo jobs are marked as seed data", n)
	}
	// They are also self-evidently fictional.
	if n := countRows(t, st, `SELECT count(*) FROM jobs WHERE reference NOT LIKE 'DEMO-%'`); n != 0 {
		t.Fatalf("%d demo jobs are not labelled as samples", n)
	}

	// Applying it again changes nothing.
	if err := Seed(ctx, st.DB(), SeedDemo); err != nil {
		t.Fatalf("second seed demo: %v", err)
	}
	if got := countRows(t, st, `SELECT count(*) FROM jobs`); got != jobs {
		t.Fatalf("re-running the demo seed took jobs from %d to %d", jobs, got)
	}
	if got := countRows(t, st, `SELECT count(*) FROM job_lines`); got != lines {
		t.Fatalf("re-running the demo seed took job lines from %d to %d", lines, got)
	}
}

// The totals db/seed/demo.sql stores are the ones backend/domain computes from
// the same inputs. If either side is edited without the other, this goes red.
func TestDemoSeed_TotalsMatchTheCalculation(t *testing.T) {
	st := migrated(t)
	ctx := context.Background()
	if err := Seed(ctx, st.DB(), SeedDemo); err != nil {
		t.Fatalf("seed demo: %v", err)
	}

	settings, err := st.ListSettings(ctx, profileOne)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	pricing := domain.PricingSettingsFrom(settings)

	jobs, err := st.ListJobs(ctx, profileOne, 0)
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs) == 0 {
		t.Fatal("the demo seed produced no jobs")
	}

	for _, listed := range jobs {
		job, err := st.GetJob(ctx, profileOne, listed.ID)
		if err != nil {
			t.Fatalf("get job %d: %v", listed.ID, err)
		}
		lines := make([]domain.QuoteLineInput, 0, len(job.Lines))
		for _, l := range job.Lines {
			r, err := st.GetRate(ctx, profileOne, l.RateCode)
			if err != nil {
				t.Fatalf("get rate %s: %v", l.RateCode, err)
			}
			lines = append(lines, domain.QuoteLineInput{
				Rate: r, Description: l.Description, QuantityMilli: l.QuantityMilli,
			})
		}
		q := domain.PriceJob(domain.QuoteInput{JobDate: job.JobDate, Settings: pricing, Lines: lines})
		if !q.OK {
			t.Fatalf("%s: the calculation gives no price (%s)", job.Reference, q.Note)
		}
		if q.SubtotalPaise != job.SubtotalPaise {
			t.Errorf("%s: stored subtotal %d, calculated %d", job.Reference, job.SubtotalPaise, q.SubtotalPaise)
		}
		if q.TotalPaise != job.TotalPaise {
			t.Errorf("%s: stored total %d, calculated %d", job.Reference, job.TotalPaise, q.TotalPaise)
		}
		if q.MinimumApplied != job.MinimumApplied {
			t.Errorf("%s: stored minimumApplied %v, calculated %v", job.Reference, job.MinimumApplied, q.MinimumApplied)
		}
		if q.ValidUntil != job.ValidUntil {
			t.Errorf("%s: stored validUntil %s, calculated %s", job.Reference, job.ValidUntil, q.ValidUntil)
		}
		for i, l := range job.Lines {
			if q.Lines[i].AmountPaise != l.AmountPaise {
				t.Errorf("%s line %d: stored amount %d, calculated %d",
					job.Reference, l.LineNo, l.AmountPaise, q.Lines[i].AmountPaise)
			}
			if q.Lines[i].BilledQuantityMilli != l.BilledQuantityMilli {
				t.Errorf("%s line %d: stored billed quantity %d, calculated %d",
					job.Reference, l.LineNo, l.BilledQuantityMilli, q.Lines[i].BilledQuantityMilli)
			}
			if q.Lines[i].RoundedUpToStep != l.RoundedUpToStep {
				t.Errorf("%s line %d: stored roundedUpToStep %v, calculated %v",
					job.Reference, l.LineNo, l.RoundedUpToStep, q.Lines[i].RoundedUpToStep)
			}
		}
	}
}

// --- the store -------------------------------------------------------------

func TestStore_CreateAndReadBackAJob(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	labour, err := st.GetRate(ctx, profileOne, "labour_hour")
	if err != nil {
		t.Fatalf("get rate: %v", err)
	}
	jobDate, err := domain.ParseDate("2026-03-02")
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.ListSettings(ctx, profileOne)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}

	in := domain.JobInput{
		Reference: "JOB-0007", Title: "A gate", Customer: "A customer", JobDate: jobDate,
		Lines: []domain.JobLineInput{{RateCode: labour.Code, Description: "Fitting", QuantityMilli: 2200}},
	}
	if errs := in.Validate(); !errs.OK() {
		t.Fatalf("fixture is invalid: %v", errs)
	}
	quote := domain.PriceJob(domain.QuoteInput{
		JobDate:  jobDate,
		Settings: domain.PricingSettingsFrom(settings),
		Lines:    []domain.QuoteLineInput{{Rate: labour, Description: "Fitting", QuantityMilli: 2200}},
	})

	saved, err := st.CreateJob(ctx, profileOne, in, quote)
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	if saved.ID == 0 {
		t.Fatal("no id was assigned")
	}
	if saved.Source != domain.SourceUser {
		t.Fatalf("a saved job is %q, want %q", saved.Source, domain.SourceUser)
	}

	got, err := st.GetJob(ctx, profileOne, saved.ID)
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if got.Reference != in.Reference || got.JobDate != jobDate {
		t.Fatalf("round trip lost the job: %+v", got)
	}
	if got.TotalPaise != quote.TotalPaise || got.SubtotalPaise != quote.SubtotalPaise {
		t.Fatalf("round trip lost the totals: stored %d/%d, quoted %d/%d",
			got.SubtotalPaise, got.TotalPaise, quote.SubtotalPaise, quote.TotalPaise)
	}
	if len(got.Lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(got.Lines))
	}
	line := got.Lines[0]
	if line.BilledQuantityMilli != 2500 || !line.RoundedUpToStep {
		t.Fatalf("the quantity adjustment was not stored: %+v", line)
	}
	if line.UnitRatePaise != labour.RatePaise {
		t.Fatalf("the line did not snapshot the rate: %d, want %d", line.UnitRatePaise, labour.RatePaise)
	}

	// The snapshot is the point: editing the rate card afterwards must not move
	// a price the customer has already been given.
	if _, err := st.UpdateRate(ctx, profileOne, labour.Code, domain.RateUpdate{
		Label: labour.Label, Unit: labour.Unit, RatePaise: labour.RatePaise * 2,
		MinQtyMilli: labour.MinQtyMilli, StepQtyMilli: labour.StepQtyMilli, MaxQtyMilli: labour.MaxQtyMilli,
	}); err != nil {
		t.Fatalf("update rate: %v", err)
	}
	after, err := st.GetJob(ctx, profileOne, saved.ID)
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if after.TotalPaise != got.TotalPaise {
		t.Fatalf("a rate-card edit moved a quoted price: %d -> %d", got.TotalPaise, after.TotalPaise)
	}
}

func TestStore_DuplicateJobReferenceIsRejected(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	labour, err := st.GetRate(ctx, profileOne, "labour_hour")
	if err != nil {
		t.Fatal(err)
	}
	jobDate := mustDate(t, "2026-03-02")
	in := domain.JobInput{Reference: "JOB-0001", Title: "One", JobDate: jobDate,
		Lines: []domain.JobLineInput{{RateCode: labour.Code, QuantityMilli: 1000}}}
	quote := domain.PriceJob(domain.QuoteInput{JobDate: jobDate,
		Lines: []domain.QuoteLineInput{{Rate: labour, QuantityMilli: 1000}}})

	if _, err := st.CreateJob(ctx, profileOne, in, quote); err != nil {
		t.Fatalf("first create: %v", err)
	}
	_, err = st.CreateJob(ctx, profileOne, in, quote)
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("second create gave %v, want ErrDuplicate", err)
	}
}

func TestStore_RefusesToSaveAJobWithNoPrice(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	jobDate := mustDate(t, "2026-03-02")
	in := domain.JobInput{Reference: "JOB-EMPTY", Title: "Nothing", JobDate: jobDate}
	quote := domain.PriceJob(domain.QuoteInput{JobDate: jobDate})
	if _, err := st.CreateJob(ctx, profileOne, in, quote); err == nil {
		t.Fatal("a job with no price was saved")
	}
}

func TestStore_MissingRowsAreNotFound(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.GetRate(ctx, profileOne, "no_such_rate"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetRate gave %v, want ErrNotFound", err)
	}
	if _, err := st.GetJob(ctx, profileOne, 987654); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetJob gave %v, want ErrNotFound", err)
	}
	if _, err := st.UpdateSetting(ctx, profileOne, "no_such_setting", 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("UpdateSetting gave %v, want ErrNotFound", err)
	}
	if _, err := st.UpdateRate(ctx, profileOne, "no_such_rate", domain.RateUpdate{
		Label: "x", Unit: "u", RatePaise: 1, MinQtyMilli: 0, StepQtyMilli: 1000, MaxQtyMilli: 1000,
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("UpdateRate gave %v, want ErrNotFound", err)
	}
}

// The store stores a date as text and reads it back through the domain's strict
// parser, so a value the column's GLOB check would let through still cannot
// become a Date. The column check is a shape check; 2026-13-01 has the right
// shape and is not a date.
func TestStore_AStoredDateThatIsNotADateIsAnError(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()

	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO jobs (profile_id, reference, title, customer, job_date, valid_until, notes,
		                  subtotal_paise, minimum_charge_paise, minimum_applied, total_paise, source)
		VALUES (?, 'JOB-BAD-DATE', 'Shaped like a date', '', '2026-13-01', '2026-13-02', '',
		        1000, 0, 0, 1000, 'user')`, profileOne); err != nil {
		t.Fatalf("the GLOB shape check rejected 2026-13-01, so this test cannot say anything "+
			"about the domain: %v", err)
	}

	var id int64
	if err := st.DB().QueryRowContext(ctx,
		`SELECT id FROM jobs WHERE profile_id = ? AND reference = 'JOB-BAD-DATE'`, profileOne).Scan(&id); err != nil {
		t.Fatalf("read the row back: %v", err)
	}
	if _, err := st.GetJob(ctx, profileOne, id); err == nil {
		t.Fatal("a job dated 2026-13-01 was read back as a valid date; a shape check is not a semantic rule")
	}
}

// --- tenancy ---------------------------------------------------------------

const profileTwo int64 = 2

func addSecondProfile(t *testing.T, st *SQLite) {
	t.Helper()
	if _, err := st.DB().ExecContext(context.Background(),
		`INSERT INTO profiles (id, name) VALUES (?, 'second')`, profileTwo); err != nil {
		t.Fatalf("create the second profile: %v", err)
	}
}

func TestStore_ProfileIsolationOnReads(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	addSecondProfile(t, st)

	labour, err := st.GetRate(ctx, profileOne, "labour_hour")
	if err != nil {
		t.Fatal(err)
	}
	jobDate := mustDate(t, "2026-03-02")
	in := domain.JobInput{Reference: "JOB-0001", Title: "One", JobDate: jobDate,
		Lines: []domain.JobLineInput{{RateCode: labour.Code, QuantityMilli: 1000}}}
	quote := domain.PriceJob(domain.QuoteInput{JobDate: jobDate,
		Lines: []domain.QuoteLineInput{{Rate: labour, QuantityMilli: 1000}}})
	saved, err := st.CreateJob(ctx, profileOne, in, quote)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	jobs, err := st.ListJobs(ctx, profileTwo, 0)
	if err != nil {
		t.Fatalf("list for the second profile: %v", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("the second profile can see %d of the first profile's jobs", len(jobs))
	}
	if _, err := st.GetJob(ctx, profileTwo, saved.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the second profile read the first profile's job (%v)", err)
	}

	rates, err := st.ListRates(ctx, profileTwo, true)
	if err != nil {
		t.Fatalf("list rates for the second profile: %v", err)
	}
	if len(rates) != 0 {
		t.Fatalf("the second profile can see %d of the first profile's rates", len(rates))
	}
	if _, err := st.UpdateRate(ctx, profileTwo, "labour_hour", domain.RateUpdate{
		Label: "hijacked", Unit: "hour", RatePaise: 1, MinQtyMilli: 0, StepQtyMilli: 500, MaxQtyMilli: 1000,
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the second profile wrote to the first profile's rate (%v)", err)
	}
	stillMine, err := st.GetRate(ctx, profileOne, "labour_hour")
	if err != nil {
		t.Fatal(err)
	}
	if stillMine.Label == "hijacked" {
		t.Fatal("a cross-profile update went through")
	}
}

// A single-column REFERENCES parent(id) does not enforce tenancy: a child row
// for one profile can point at another profile's parent. The composite foreign
// key is what stops it, and the read-side isolation test above does not catch
// it, so this must-fail insert is asserted directly.
//
// In SQLite it also rests on PRAGMA foreign_keys being ON, which is why
// TestOpen_SetsThePragmasTheSchemaDependsOn exists: with the default OFF this
// insert would be accepted and this test would go green with nothing enforced.
func TestStore_CrossTenantInsertMustFail(t *testing.T) {
	st := seeded(t)
	ctx := context.Background()
	addSecondProfile(t, st)

	labour, err := st.GetRate(ctx, profileOne, "labour_hour")
	if err != nil {
		t.Fatal(err)
	}
	jobDate := mustDate(t, "2026-03-02")
	in := domain.JobInput{Reference: "JOB-0001", Title: "One", JobDate: jobDate,
		Lines: []domain.JobLineInput{{RateCode: labour.Code, QuantityMilli: 1000}}}
	quote := domain.PriceJob(domain.QuoteInput{JobDate: jobDate,
		Lines: []domain.QuoteLineInput{{Rate: labour, QuantityMilli: 1000}}})
	firstJob, err := st.CreateJob(ctx, profileOne, in, quote)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Give the second profile its own rate with the same code, so the rate
	// reference is satisfiable and the only thing left to reject the insert is
	// the composite key on the job.
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO rate_card (profile_id, code, label, unit, rate_paise,
		                       min_qty_milli, step_qty_milli, max_qty_milli, source)
		VALUES (?, 'labour_hour', 'Labour', 'hour', 25000, 1000, 500, 12000, 'user')`,
		profileTwo); err != nil {
		t.Fatalf("give the second profile a rate: %v", err)
	}

	_, err = st.DB().ExecContext(ctx, `
		INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
		                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise)
		VALUES (?, ?, 1, 'labour_hour', 'stolen', 'hour', 1000, 1000, 25000, 25000)`,
		profileTwo, firstJob.ID)
	if err == nil {
		t.Fatal("a job line for one profile was attached to another profile's job")
	}

	// The same insert for the right profile is accepted, so the test above is
	// not passing for some unrelated reason.
	if _, err := st.DB().ExecContext(ctx, `
		INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
		                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise)
		VALUES (?, ?, 2, 'labour_hour', 'mine', 'hour', 1000, 1000, 25000, 25000)`,
		profileOne, firstJob.ID); err != nil {
		t.Fatalf("the same insert for the owning profile was rejected: %v", err)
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
	if t.Failed() {
		return
	}
	// Every migration ran exactly once across all of them.
	var rows int
	if err := stores[0].DB().QueryRowContext(context.Background(),
		`SELECT count(*) FROM schema_migrations`).Scan(&rows); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if ran != rows {
		t.Errorf("%d migration(s) reported as applied across %d connections, but "+
			"schema_migrations holds %d row(s)", ran, n, rows)
	}
}
