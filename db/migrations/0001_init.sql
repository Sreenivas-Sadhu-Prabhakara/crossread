-- Initial schema.
--
-- Shape rules this file obeys, and every later migration must too:
--   * all column definitions precede all table-level constraints (a table-level
--     constraint followed by a column definition is a parse error, which would
--     abort the rest of the script and make every later constraint test pass
--     vacuously);
--   * every table carries profile_id, and every tenant-scoped foreign key is
--     COMPOSITE -- a single-column REFERENCES parent(id) does not enforce
--     tenancy;
--   * every reference-seeded table carries the provenance column verbatim and a
--     natural UNIQUE key that seed files can target;
--   * no BEGIN/COMMIT: the runner owns the transaction.
--
-- Three things SQLite makes the author decide, which a server database decides
-- for you:
--
--   * There is no BIGSERIAL. Every id here is `id INTEGER NOT NULL` with
--     `PRIMARY KEY (id)`, which makes the column an alias for the table's rowid:
--     insert without it (or with NULL) and SQLite assigns the next integer.
--     AUTOINCREMENT is deliberately NOT used. Its only effect is to stop a
--     deleted row's id being reused, and it costs a write to sqlite_sequence on
--     every insert. Nothing in this app deletes a row -- a reference row is
--     retired with active = 0 and a job is kept -- so there is no id to reuse.
--   * There is no DATE and no TIMESTAMPTZ. A date is TEXT in strict YYYY-MM-DD
--     and a timestamp is TEXT in ISO-8601 UTC to the second. Both shapes are
--     checked with GLOB, never with LIKE: `_` is a LIKE wildcard but an ordinary
--     character to GLOB, so the familiar `'____-__-__'` form silently matches
--     nothing and the column ends up with no check at all. A GLOB check is only
--     a shape check either way, so the semantic rule -- a month is 01 to 12, a
--     day is inside that month -- is domain.NewDate's, where it can be answered
--     with a 400 instead of a 500.
--   * There is no BOOLEAN. A flag is INTEGER constrained to (0, 1), which is
--     what Go's database/sql binds a bool as and scans a bool back from.

CREATE TABLE IF NOT EXISTS profiles (
    id          INTEGER NOT NULL,
    name        TEXT    NOT NULL,
    created_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (name),
    CHECK (length(name) BETWEEN 1 AND 60),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- The FK target for everything else must exist before anything else. This is
-- the only row any migration is allowed to insert; all other data comes from
-- db/seed/.
--
-- There is no sequence to fast-forward afterwards: an INTEGER PRIMARY KEY takes
-- its next value from max(rowid), so an explicit id = 1 needs no setval.
INSERT INTO profiles (id, name) VALUES (1, 'default')
ON CONFLICT (id) DO NOTHING;

-- The rate card: named unit rates the price of every job is built from.
--
-- Reference-seeded, so it carries `source`. rate_paise is money in integer
-- minor units. The three *_qty_milli columns are quantities in thousandths of a
-- unit, so no float ever touches a billable quantity:
--   min_qty_milli   the smallest quantity this rate is ever billed at
--   step_qty_milli  the increment it is billed in
--   max_qty_milli   the largest quantity one line of it can carry
CREATE TABLE IF NOT EXISTS rate_card (
    id              INTEGER NOT NULL,
    profile_id      INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    code            TEXT    NOT NULL,
    label           TEXT    NOT NULL,
    unit            TEXT    NOT NULL,
    rate_paise      INTEGER NOT NULL,
    min_qty_milli   INTEGER NOT NULL,
    step_qty_milli  INTEGER NOT NULL,
    max_qty_milli   INTEGER NOT NULL,
    active          INTEGER NOT NULL DEFAULT 1,
    source          TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at      TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, code),
    CHECK (active IN (0, 1)),
    CHECK (length(code) BETWEEN 1 AND 64),
    CHECK (length(label) BETWEEN 1 AND 120),
    CHECK (length(unit) BETWEEN 1 AND 24),
    CHECK (rate_paise >= 0),
    CHECK (min_qty_milli >= 0),
    CHECK (step_qty_milli > 0),
    CHECK (max_qty_milli >= min_qty_milli),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    -- Overflow guards. quantity x rate is computed in int64; these bounds keep
    -- the product below 10^18 with room to spare. They match the constants in
    -- backend/domain, so the domain rejects with a 400 before the column does.
    CHECK (rate_paise <= 1000000000),
    CHECK (max_qty_milli <= 1000000000)
);

-- Whole-job pricing settings, one row per named setting. Reference-seeded, so
-- it carries `source` too. value_int is an integer in the unit named by `unit`
-- (paise for money, a plain count otherwise).
CREATE TABLE IF NOT EXISTS pricing_setting (
    id           INTEGER NOT NULL,
    profile_id   INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    setting_key  TEXT    NOT NULL,
    label        TEXT    NOT NULL,
    unit         TEXT    NOT NULL,
    value_int    INTEGER NOT NULL,
    source       TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, setting_key),
    CHECK (length(setting_key) BETWEEN 1 AND 64),
    CHECK (length(label) BETWEEN 1 AND 120),
    CHECK (length(unit) BETWEEN 1 AND 24),
    CHECK (value_int >= 0),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- A priced job. The totals are snapshots taken when the job was saved, not
-- derived on read: a price quoted to a customer must not change because the
-- rate card was edited afterwards.
CREATE TABLE IF NOT EXISTS jobs (
    id                    INTEGER NOT NULL,
    profile_id            INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    reference             TEXT    NOT NULL,
    title                 TEXT    NOT NULL,
    customer              TEXT    NOT NULL DEFAULT '',
    job_date              TEXT    NOT NULL,
    valid_until           TEXT    NOT NULL,
    notes                 TEXT    NOT NULL DEFAULT '',
    subtotal_paise        INTEGER NOT NULL,
    minimum_charge_paise  INTEGER NOT NULL,
    minimum_applied       INTEGER NOT NULL DEFAULT 0,
    total_paise           INTEGER NOT NULL,
    source                TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at            TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at            TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, reference),
    CHECK (minimum_applied IN (0, 1)),
    CHECK (length(reference) BETWEEN 1 AND 40),
    CHECK (length(title) BETWEEN 1 AND 120),
    CHECK (length(customer) <= 120),
    CHECK (length(notes) <= 2000),
    CHECK (subtotal_paise >= 0),
    CHECK (minimum_charge_paise >= 0),
    CHECK (total_paise >= 0),
    -- A date is TEXT here, so the column can only check the shape. GLOB, not
    -- LIKE: `_` is not a wildcard to GLOB. Comparing two dates in this form as
    -- text is correct because a fixed-width ISO date sorts in calendar order.
    CHECK (job_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    CHECK (valid_until GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    CHECK (valid_until >= job_date),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- One line of a job: a quantity of one rate-card rate.
--
-- quantity_milli is what the shopkeeper asked for; billed_quantity_milli is
-- what the rate's minimum, step and maximum turned it into, and the three
-- boolean flags say which of them did it. A quantity that hit a boundary is
-- never presented as an ordinary number.
CREATE TABLE IF NOT EXISTS job_lines (
    id                     INTEGER NOT NULL,
    profile_id             INTEGER NOT NULL,
    job_id                 INTEGER NOT NULL,
    line_no                INTEGER NOT NULL,
    rate_code              TEXT    NOT NULL,
    description            TEXT    NOT NULL DEFAULT '',
    unit                   TEXT    NOT NULL,
    quantity_milli         INTEGER NOT NULL,
    billed_quantity_milli  INTEGER NOT NULL,
    unit_rate_paise        INTEGER NOT NULL,
    amount_paise           INTEGER NOT NULL,
    minimum_applied        INTEGER NOT NULL DEFAULT 0,
    rounded_up_to_step     INTEGER NOT NULL DEFAULT 0,
    clamped_at_maximum     INTEGER NOT NULL DEFAULT 0,
    created_at             TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, job_id, line_no),
    FOREIGN KEY (profile_id, job_id) REFERENCES jobs (profile_id, id) ON DELETE CASCADE,
    -- ON UPDATE CASCADE because rate_code points at a NAME, not at a surrogate
    -- id, and a name is the thing a later version renames. Without it, a v2
    -- that renames a shipped rate code aborts its migration on every install
    -- that has saved a job using that rate -- and the server then refuses to
    -- start for good. ON DELETE stays RESTRICT: a rate a saved job was priced
    -- at is retired with active = 0, never removed underneath it.
    FOREIGN KEY (profile_id, rate_code) REFERENCES rate_card (profile_id, code)
        ON DELETE RESTRICT ON UPDATE CASCADE,
    CHECK (minimum_applied IN (0, 1)),
    CHECK (rounded_up_to_step IN (0, 1)),
    CHECK (clamped_at_maximum IN (0, 1)),
    CHECK (line_no >= 1),
    CHECK (length(description) <= 200),
    CHECK (length(unit) BETWEEN 1 AND 24),
    CHECK (quantity_milli > 0),
    CHECK (quantity_milli <= 1000000000),
    CHECK (billed_quantity_milli > 0),
    CHECK (billed_quantity_milli <= 1000000000),
    CHECK (unit_rate_paise >= 0),
    CHECK (unit_rate_paise <= 1000000000),
    CHECK (amount_paise >= 0),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

CREATE INDEX IF NOT EXISTS jobs_profile_date_idx ON jobs (profile_id, job_date DESC, id DESC);
