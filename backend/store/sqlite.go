package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	sqlitedriver "modernc.org/sqlite"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

// SQLite implements domain.Store on top of database/sql and modernc.org/sqlite.
//
// modernc.org/sqlite is a pure-Go translation of SQLite, so nothing here needs
// cgo and the shipped product is one static binary and one file. The database
// is that file: there is no server to install, no port to open and no password
// to keep.
//
// Four rules hold across every statement in this file:
//
//   - Every value is bound as a ? placeholder. No SQL is built by concatenating
//     or formatting a value in, and no identifier comes from input. (SQLite's
//     positional placeholder is ?, not $1; that is the only thing this file
//     borrows from the driver's dialect.)
//   - Every statement filters on profile_id, and every write to a
//     provenance-bearing table sets source = 'user' explicitly in the same
//     statement. The flip is permanent: nothing here ever writes 'seed'. That
//     is what makes the reference seed safe to re-apply on every start.
//   - A date crosses this boundary as the strict YYYY-MM-DD text the domain
//     already parses and prints. SQLite has no date type, so the column is TEXT
//     with a GLOB shape check, and the semantic rule (a month is 01 to 12) is
//     domain.NewDate's, where it can be answered with a 400 rather than a 500.
//   - A timestamp is TEXT in ISO-8601 UTC to the second, written by the Go side
//     or by the column default, and read back through time.Parse.
type SQLite struct {
	db *sql.DB
}

// timestampLayout is the one accepted form for a stored timestamp: ISO-8601,
// UTC, to the second. db/migrations spells the same shape as a GLOB check, and
// db/migrations' column defaults produce it with strftime.
const timestampLayout = "2006-01-02T15:04:05Z"

// nowTimestamp is what every write stores in an updated_at column.
func nowTimestamp() string { return time.Now().UTC().Format(timestampLayout) }

// parseTimestamp reads a stored timestamp back. A column that does not hold the
// shape is an error rather than a zero time: a silently zeroed timestamp is a
// wrong figure presented as a fact.
func parseTimestamp(s string) (time.Time, error) {
	t, err := time.Parse(timestampLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("timestamp %q is not %s: %w", s, timestampLayout, err)
	}
	return t, nil
}

// DSN builds the connection string for a database file.
//
// The three pragmas are not optional, and each one is a defect this stack has
// already paid for somewhere:
//
//   - busy_timeout: a lock that is held is waited for rather than reported as a
//     failure straight away. It is set FIRST, before the other two, because the
//     pragmas are applied in the order they appear and setting journal_mode
//     itself takes a lock: with busy_timeout last, two processes opening the
//     same fresh file race on the WAL conversion and one of them fails its very
//     first ping with SQLITE_BUSY.
//   - foreign_keys(1): SQLite enforces no foreign key at all unless the
//     connection asks it to, and the default is OFF. Without this the composite
//     tenancy keys in db/migrations are decoration.
//   - journal_mode(WAL): a reader does not block the writer, so the interface
//     can read while a save is in flight. WAL is a property of the file, so it
//     survives the connection that set it.
//
// _txlock=immediate makes every explicit transaction begin as BEGIN IMMEDIATE,
// which takes the database's write lock at BEGIN rather than at the first
// write. That is what lets backend/store/migrate.go read the ledger and apply a
// migration as one atomic unit: a second process starting against the same
// fresh file waits for the first to commit and then reads a ledger that already
// names the migration, instead of deciding to apply it too and dying on the
// ledger's UNIQUE constraint. Every transaction this package opens is a write
// transaction, so nothing pays for the stricter lock.
func DSN(path string) string {
	return "file:" + path +
		"?_txlock=immediate" +
		"&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
}

// Open creates the database file's directory if it is missing, connects,
// verifies the connection and returns the store. It does not migrate or seed;
// the caller does that, in that order, so the sequence is visible at the call
// site.
func Open(ctx context.Context, path string) (*SQLite, error) {
	if path == "" {
		return nil, errors.New("no database path")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
	}
	db, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// One connection, deliberately.
	//
	// This is a single-user local app with one writer, and SQLite takes a
	// database-wide write lock. A pool of connections here does not buy
	// concurrency, it buys SQLITE_BUSY: two pooled connections that both want to
	// write race for the same lock and one of them loses. Serialising at the
	// pool is the cheap, correct answer, and it also means the per-connection
	// pragmas above are set once and stay set.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	if err := pingWithRetry(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping %s: %w", path, err)
	}
	return &SQLite{db: db}, nil
}

// openBusyRetryFor is how long Open waits out a database another process is
// still setting up. It matches the busy_timeout in DSN, so the two ways of
// waiting for a lock give up after the same interval.
const openBusyRetryFor = 5 * time.Second

// pingWithRetry pings, and retries while the answer is SQLITE_BUSY.
//
// The retry is not belt-and-braces over the busy_timeout in DSN; it covers a
// case that pragma provably cannot. The first connection to a brand-new file
// runs PRAGMA journal_mode(WAL), which converts the file and needs the
// database's exclusive lock, and SQLite answers that one SQLITE_BUSY straight
// away instead of invoking the busy handler. So two processes started together
// against a path that does not exist yet -- `find . -name '*.ics' | xargs -P4
// -n1 <app>`, or a second instance starting while the first is coming up --
// could have one of them fail its very first ping in a couple of milliseconds
// with a driver error, on a database that was about to be perfectly usable.
// Measured before this retry: 5 first-run failures in 100 concurrent
// invocations against a fresh file.
//
// A ping that fails for any other reason is returned at once: a missing
// directory or a corrupt file is not something waiting fixes.
func pingWithRetry(ctx context.Context, db *sql.DB) error {
	deadline := time.Now().Add(openBusyRetryFor)
	delay := 2 * time.Millisecond
	for {
		err := db.PingContext(ctx)
		if err == nil || !isBusy(err) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		if delay < 100*time.Millisecond {
			delay *= 2
		}
	}
}

// isBusy reports whether err is SQLITE_BUSY in any of its extended forms. The
// extended codes are the primary code in the low byte plus a reason in the high
// bits, so the low byte is what identifies the family.
func isBusy(err error) bool {
	var sqlErr *sqlitedriver.Error
	if !errors.As(err, &sqlErr) {
		return false
	}
	return sqlErr.Code()&0xff == sqliteBusy
}

// sqliteBusy is SQLITE_BUSY, the primary result code for "the database file is
// locked by another connection".
const sqliteBusy = 5

// New wraps an existing handle. Tests use it; the server uses Open.
func New(db *sql.DB) *SQLite { return &SQLite{db: db} }

// DB exposes the handle for the migration and seed runners.
func (s *SQLite) DB() *sql.DB { return s.db }

// Close releases the handle.
func (s *SQLite) Close() error { return s.db.Close() }

// Version returns the SQLite library version the binary was built against.
//
// It is not decoration: the reference seed's merge rule is written as
// ON CONFLICT ... DO UPDATE ... WHERE, which arrived in SQLite 3.24.0, and the
// RETURNING clauses in this file arrived in 3.35.0. On a library older than
// that the seed would not parse, so the server prints what it actually got.
func (s *SQLite) Version(ctx context.Context) (string, error) {
	var v string
	if err := s.db.QueryRowContext(ctx, `SELECT sqlite_version()`).Scan(&v); err != nil {
		return "", fmt.Errorf("read sqlite_version: %w", err)
	}
	return v, nil
}

// Compile-time proof that the SQLite implementation satisfies the interface the
// domain declared. This is the only place the two meet.
var _ domain.Store = (*SQLite)(nil)

// maxListLimit caps any list query, so a client cannot ask for the whole table.
const maxListLimit = 500

const rateColumns = `id, code, label, unit, rate_paise, min_qty_milli, step_qty_milli,
	                 max_qty_milli, active, source, updated_at`

// ListRates returns the rate card ordered by code.
func (s *SQLite) ListRates(ctx context.Context, profileID int64, includeInactive bool) ([]domain.Rate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+rateColumns+`
		  FROM rate_card
		 WHERE profile_id = ?
		   AND (active = 1 OR ? = 1)
		 ORDER BY code`, profileID, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("list rates: %w", err)
	}
	defer rows.Close()

	out := []domain.Rate{}
	for rows.Next() {
		r, err := scanRate(rows)
		if err != nil {
			return nil, fmt.Errorf("list rates: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list rates: %w", err)
	}
	return out, nil
}

// GetRate returns one rate by code, retired or not.
func (s *SQLite) GetRate(ctx context.Context, profileID int64, code string) (domain.Rate, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT `+rateColumns+`
		  FROM rate_card
		 WHERE profile_id = ? AND code = ?`, profileID, code)
	r, err := scanRate(row)
	if err != nil {
		return domain.Rate{}, wrapNotFound("get rate", err)
	}
	return r, nil
}

// UpdateRate replaces the editable fields of one rate. It sets source = 'user',
// which takes the row out of the reference seed's reach for good.
func (s *SQLite) UpdateRate(ctx context.Context, profileID int64, code string, in domain.RateUpdate) (domain.Rate, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE rate_card
		   SET label          = ?,
		       unit           = ?,
		       rate_paise     = ?,
		       min_qty_milli  = ?,
		       step_qty_milli = ?,
		       max_qty_milli  = ?,
		       source         = 'user',
		       updated_at     = ?
		 WHERE profile_id = ? AND code = ?
		RETURNING `+rateColumns,
		in.Label, in.Unit, in.RatePaise, in.MinQtyMilli, in.StepQtyMilli, in.MaxQtyMilli,
		nowTimestamp(), profileID, code)
	r, err := scanRate(row)
	if err != nil {
		return domain.Rate{}, wrapNotFound("update rate", err)
	}
	return r, nil
}

// SetRateActive retires or restores one rate. It also sets source = 'user': a
// retirement is the shopkeeper's decision, and the next reference seed must not
// undo it.
func (s *SQLite) SetRateActive(ctx context.Context, profileID int64, code string, active bool) (domain.Rate, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE rate_card
		   SET active     = ?,
		       source     = 'user',
		       updated_at = ?
		 WHERE profile_id = ? AND code = ?
		RETURNING `+rateColumns, active, nowTimestamp(), profileID, code)
	r, err := scanRate(row)
	if err != nil {
		return domain.Rate{}, wrapNotFound("set rate active", err)
	}
	return r, nil
}

const settingColumns = `id, setting_key, label, unit, value_int, source, updated_at`

// ListSettings returns the pricing settings ordered by key.
func (s *SQLite) ListSettings(ctx context.Context, profileID int64) ([]domain.Setting, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+settingColumns+`
		  FROM pricing_setting
		 WHERE profile_id = ?
		 ORDER BY setting_key`, profileID)
	if err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	defer rows.Close()

	out := []domain.Setting{}
	for rows.Next() {
		st, err := scanSetting(rows)
		if err != nil {
			return nil, fmt.Errorf("list settings: %w", err)
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	return out, nil
}

// UpdateSetting replaces one setting's value and marks it as the user's.
func (s *SQLite) UpdateSetting(ctx context.Context, profileID int64, key string, valueInt int64) (domain.Setting, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE pricing_setting
		   SET value_int  = ?,
		       source     = 'user',
		       updated_at = ?
		 WHERE profile_id = ? AND setting_key = ?
		RETURNING `+settingColumns, valueInt, nowTimestamp(), profileID, key)
	st, err := scanSetting(row)
	if err != nil {
		return domain.Setting{}, wrapNotFound("update setting", err)
	}
	return st, nil
}

const jobColumns = `id, reference, title, customer, job_date, valid_until, notes,
	                subtotal_paise, minimum_charge_paise, minimum_applied, total_paise,
	                source, created_at`

// ListJobs returns saved jobs, newest first, without their lines.
func (s *SQLite) ListJobs(ctx context.Context, profileID int64, limit int) ([]domain.Job, error) {
	if limit <= 0 || limit > maxListLimit {
		limit = maxListLimit
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+jobColumns+`
		  FROM jobs
		 WHERE profile_id = ?
		 ORDER BY job_date DESC, id DESC
		 LIMIT ?`, profileID, limit)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	out := []domain.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("list jobs: %w", err)
		}
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	return out, nil
}

// GetJob returns one saved job with its lines.
func (s *SQLite) GetJob(ctx context.Context, profileID int64, id int64) (domain.Job, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT `+jobColumns+`
		  FROM jobs
		 WHERE profile_id = ? AND id = ?`, profileID, id)
	job, err := scanJob(row)
	if err != nil {
		return domain.Job{}, wrapNotFound("get job", err)
	}

	lines, err := s.jobLines(ctx, profileID, id)
	if err != nil {
		return domain.Job{}, err
	}
	job.Lines = lines
	return job, nil
}

func (s *SQLite) jobLines(ctx context.Context, profileID, jobID int64) ([]domain.JobLine, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT line_no, rate_code, description, unit, quantity_milli, billed_quantity_milli,
		       unit_rate_paise, amount_paise, minimum_applied, rounded_up_to_step, clamped_at_maximum
		  FROM job_lines
		 WHERE profile_id = ? AND job_id = ?
		 ORDER BY line_no`, profileID, jobID)
	if err != nil {
		return nil, fmt.Errorf("get job lines: %w", err)
	}
	defer rows.Close()

	out := []domain.JobLine{}
	for rows.Next() {
		var l domain.JobLine
		if err := rows.Scan(&l.LineNo, &l.RateCode, &l.Description, &l.Unit, &l.QuantityMilli,
			&l.BilledQuantityMilli, &l.UnitRatePaise, &l.AmountPaise,
			&l.MinimumApplied, &l.RoundedUpToStep, &l.ClampedAtMaximum); err != nil {
			return nil, fmt.Errorf("get job lines: %w", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get job lines: %w", err)
	}
	return out, nil
}

// CreateJob saves a job and the quote it was priced at, in one transaction.
//
// The figures come from the quote the caller computed, not from a second
// calculation in here: the price a customer was given is a snapshot, and there
// must be exactly one place it is derived.
func (s *SQLite) CreateJob(ctx context.Context, profileID int64, in domain.JobInput, quote domain.Quote) (domain.Job, error) {
	if !quote.OK {
		return domain.Job{}, fmt.Errorf("refusing to save a job with no price: %s", quote.Note)
	}
	for _, line := range quote.Lines {
		if line.NotBillable {
			return domain.Job{}, fmt.Errorf("refusing to save a job with an unbillable line (%s)", line.RateCode)
		}
	}

	var job domain.Job
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `
			INSERT INTO jobs (profile_id, reference, title, customer, job_date, valid_until, notes,
			                  subtotal_paise, minimum_charge_paise, minimum_applied, total_paise, source)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'user')
			RETURNING `+jobColumns,
			profileID, in.Reference, in.Title, in.Customer, in.JobDate.String(), quote.ValidUntil.String(),
			in.Notes, quote.SubtotalPaise, quote.MinimumChargePaise, quote.MinimumApplied, quote.TotalPaise)
		saved, err := scanJob(row)
		if err != nil {
			return err
		}

		for _, line := range quote.Lines {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
				                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise,
				                       minimum_applied, rounded_up_to_step, clamped_at_maximum)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				profileID, saved.ID, line.LineNo, line.RateCode, line.Description, line.Unit,
				line.QuantityMilli, line.BilledQuantityMilli, line.UnitRatePaise, line.AmountPaise,
				line.MinimumApplied, line.RoundedUpToStep, line.ClampedAtMaximum); err != nil {
				return err
			}
			saved.Lines = append(saved.Lines, domain.JobLine{
				LineNo: line.LineNo, RateCode: line.RateCode, Description: line.Description,
				Unit: line.Unit, QuantityMilli: line.QuantityMilli,
				BilledQuantityMilli: line.BilledQuantityMilli, UnitRatePaise: line.UnitRatePaise,
				AmountPaise: line.AmountPaise, MinimumApplied: line.MinimumApplied,
				RoundedUpToStep: line.RoundedUpToStep, ClampedAtMaximum: line.ClampedAtMaximum,
			})
		}

		job = saved
		return nil
	})
	if err != nil {
		if isUniqueViolation(err) {
			return domain.Job{}, fmt.Errorf("create job %q: %w", in.Reference, domain.ErrDuplicate)
		}
		return domain.Job{}, fmt.Errorf("create job: %w", err)
	}
	return job, nil
}

// withTx runs fn inside one transaction and rolls back on any error or panic.
//
// database/sql has no BeginFunc, so this is it: five lines, in one place, so no
// call site has to remember the rollback.
func withTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				err = fmt.Errorf("rollback after panic: %w", rbErr)
			}
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			return fmt.Errorf("%w (rollback also failed: %v)", err, rbErr)
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// rowScanner is satisfied by both *sql.Row and *sql.Rows, so one scan helper
// serves the single-row and the many-row queries.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanRate(row rowScanner) (domain.Rate, error) {
	var (
		r         domain.Rate
		source    string
		updatedAt string
	)
	err := row.Scan(&r.ID, &r.Code, &r.Label, &r.Unit, &r.RatePaise, &r.MinQtyMilli,
		&r.StepQtyMilli, &r.MaxQtyMilli, &r.Active, &source, &updatedAt)
	if err != nil {
		return domain.Rate{}, err
	}
	r.Source = domain.Source(source)
	if r.UpdatedAt, err = parseTimestamp(updatedAt); err != nil {
		return domain.Rate{}, err
	}
	return r, nil
}

func scanSetting(row rowScanner) (domain.Setting, error) {
	var (
		st        domain.Setting
		source    string
		updatedAt string
	)
	err := row.Scan(&st.ID, &st.Key, &st.Label, &st.Unit, &st.ValueInt, &source, &updatedAt)
	if err != nil {
		return domain.Setting{}, err
	}
	st.Source = domain.Source(source)
	if st.UpdatedAt, err = parseTimestamp(updatedAt); err != nil {
		return domain.Setting{}, err
	}
	return st, nil
}

func scanJob(row rowScanner) (domain.Job, error) {
	var (
		j                   domain.Job
		source              string
		jobDate, validUntil string
		createdAt           string
	)
	err := row.Scan(&j.ID, &j.Reference, &j.Title, &j.Customer, &jobDate, &validUntil, &j.Notes,
		&j.SubtotalPaise, &j.MinimumChargePaise, &j.MinimumApplied, &j.TotalPaise,
		&source, &createdAt)
	if err != nil {
		return domain.Job{}, err
	}
	j.Source = domain.Source(source)
	// The column is TEXT with a GLOB shape check, so a stored date is parsed
	// back through the same strict parser the API boundary uses. A date that
	// does not parse is an error, not a zero date: a job dated 0001-01-01
	// because the text was unreadable is a wrong figure shown as a fact.
	if j.JobDate, err = domain.ParseDate(jobDate); err != nil {
		return domain.Job{}, fmt.Errorf("stored job_date: %w", err)
	}
	if j.ValidUntil, err = domain.ParseDate(validUntil); err != nil {
		return domain.Job{}, fmt.Errorf("stored valid_until: %w", err)
	}
	if j.CreatedAt, err = parseTimestamp(createdAt); err != nil {
		return domain.Job{}, err
	}
	return j, nil
}

// wrapNotFound turns "no rows" into the domain's not-found sentinel. A row that
// belongs to another profile produces no rows here, so it is reported as
// missing rather than as forbidden: the caller must not be able to tell the two
// apart.
func wrapNotFound(op string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s: %w", op, domain.ErrNotFound)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// SQLite's extended result codes for the two constraint failures that mean
// "this key is already taken". The primary-key form is listed as well as the
// unique-index form because a natural key declared as the PRIMARY KEY raises
// the other one, and a duplicate that arrives as a 500 instead of a 409 is a
// defect the caller cannot do anything about.
const (
	sqliteConstraintUnique     = 2067
	sqliteConstraintPrimaryKey = 1555
)

// isUniqueViolation reports whether err is a uniqueness failure.
func isUniqueViolation(err error) bool {
	var sqlErr *sqlitedriver.Error
	if !errors.As(err, &sqlErr) {
		return false
	}
	code := sqlErr.Code()
	return code == sqliteConstraintUnique || code == sqliteConstraintPrimaryKey
}
