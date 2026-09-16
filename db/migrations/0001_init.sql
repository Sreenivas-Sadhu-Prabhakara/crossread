-- Initial schema.
--
-- Shape rules this file obeys, and every later migration must too:
--   * all column definitions precede all table-level constraints (a table-level
--     constraint followed by a column definition is a parse error, which aborts
--     the rest of the script and makes every later constraint test pass
--     vacuously);
--   * every table carries profile_id, and every tenant-scoped foreign key is
--     COMPOSITE. A single-column REFERENCES parent(id) does not enforce
--     tenancy;
--   * every reference-seeded table carries the provenance column verbatim and a
--     natural UNIQUE key that seed files can target;
--   * no BEGIN/COMMIT: the runner owns the transaction.
--
-- Three things SQLite makes the author decide, which a server database decides
-- for you:
--
--   * There is no BIGSERIAL. Every id here is `id INTEGER NOT NULL` with
--     `PRIMARY KEY (id)`, which makes the column an alias for the table's
--     rowid: insert without it and SQLite assigns the next integer.
--     AUTOINCREMENT is deliberately NOT used -- its only effect is to stop a
--     deleted row's id being reused, and nothing in this app deletes a row: a
--     consumer or a rule is retired with active = 0, and a saved run is kept.
--   * There is no DATE and no TIMESTAMPTZ. A date is TEXT in strict YYYY-MM-DD
--     and a timestamp is TEXT in ISO-8601 UTC to the second. Both shapes are
--     checked with GLOB, never with LIKE: `_` is a LIKE wildcard but an
--     ordinary character to GLOB, so the familiar `'____-__-__'` form silently
--     matches nothing and the column ends up with no check at all. A GLOB check
--     is only a shape check either way, so the semantic rule (a month is 01 to
--     12, a day is inside that month) is domain.NewDate's, where it can be
--     answered with a 400 instead of a 500.
--   * There is no BOOLEAN. A flag is INTEGER constrained to (0, 1), which is
--     what Go's database/sql binds a bool as and scans a bool back from.
--
-- One rule this file deliberately does NOT enforce: the set of reading regimes
-- a consumer may name. Those are spelled in backend/domain, where an unknown
-- regime is answered with a message naming the field and a consumer that
-- computes nothing, rather than as a driver error on somebody's own edit.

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
INSERT INTO profiles (id, name) VALUES (1, 'default')
ON CONFLICT (id) DO NOTHING;

-- The consumer corpus: one row per way of reading a cell.
--
-- This table is the product. The engine in backend/domain can compare any two
-- readings, but it only ever reads a file the ways this table names, so
-- retiring a consumer here stops every finding that mentioned it on the next
-- run, and editing one changes what the next run says, with no new version of
-- the program.
--
-- A consumer declares three regimes, and they are three separate questions:
--
--   value_regime     how a cell's text becomes a value, and what that value
--                    looks like when the consumer writes it back out
--   identity_regime  when two cells count as the SAME key
--   order_regime     how two keys are put in order
--
-- Keeping the last two apart is not tidiness. A keyset-paginated reader that
-- ORDERs BY one regime and compares its cursor under another is the
-- configuration that skips rows outright, and a tool that models identity and
-- order as one thing cannot describe it.
--
-- fixture_id names the golden file in backend/domain/testdata that was captured
-- by running this regime and that the test suite replays on every run. A row
-- with an empty fixture_id is UNVERIFIED: the interface says so, and it is left
-- out of the headline rollup entirely.
--
-- captured_by records which engines produced that fixture, so a reader can see
-- what the claim rests on rather than taking the word "verified" for it.
CREATE TABLE IF NOT EXISTS consumer (
    id               INTEGER NOT NULL,
    profile_id       INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    code             TEXT    NOT NULL,
    label            TEXT    NOT NULL,
    value_regime     TEXT    NOT NULL,
    identity_regime  TEXT    NOT NULL,
    order_regime     TEXT    NOT NULL,
    fixture_id       TEXT    NOT NULL DEFAULT '',
    captured_by      TEXT    NOT NULL DEFAULT '',
    basis            TEXT    NOT NULL,
    active           INTEGER NOT NULL DEFAULT 1,
    source           TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at       TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at       TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, code),
    CHECK (active IN (0, 1)),
    CHECK (length(code) BETWEEN 1 AND 64),
    CHECK (length(label) BETWEEN 1 AND 120),
    CHECK (length(value_regime) BETWEEN 1 AND 40),
    CHECK (length(identity_regime) BETWEEN 1 AND 40),
    CHECK (length(order_regime) BETWEEN 1 AND 40),
    CHECK (length(fixture_id) <= 80),
    CHECK (length(captured_by) <= 300),
    CHECK (length(basis) BETWEEN 1 AND 600),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- The divergence corpus: one row per thing this program is willing to say.
--
-- The engine can notice a disagreement, but it cannot report it unless this
-- table carries a row with that code and the row is active. That is what makes
-- these rows load-bearing rather than documentation.
--
-- leaves_open is not decoration either. Every finding here is a statement about
-- two readings differing, never about which reading is right, and the column is
-- where that boundary is written down in the reader's own language.
--
-- tier is the four-way severity axis:
--   1  rows change: a key disappears into another, or a page never serves it
--   2  a value changes, and no row is lost
--   3  the order changes, and no value and no row changes
--   4  a fact about the file itself, or nothing could be compared
--
-- The column is CHECKed only for tier >= 1, not for tier <= 4, on purpose: the
-- upper bound is a semantic rule about a scale this app defines, and a semantic
-- rule belongs in backend/domain where it can be answered with a message naming
-- the field.
CREATE TABLE IF NOT EXISTS divergence_rule (
    id           INTEGER NOT NULL,
    profile_id   INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    code         TEXT    NOT NULL,
    title        TEXT    NOT NULL,
    tier         INTEGER NOT NULL,
    meaning      TEXT    NOT NULL,
    leaves_open  TEXT    NOT NULL,
    active       INTEGER NOT NULL DEFAULT 1,
    source       TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, code),
    CHECK (active IN (0, 1)),
    CHECK (length(code) BETWEEN 1 AND 64),
    CHECK (length(title) BETWEEN 1 AND 200),
    CHECK (tier >= 1),
    CHECK (length(meaning) BETWEEN 1 AND 800),
    CHECK (length(leaves_open) BETWEEN 1 AND 600),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- The operational settings, one row per named setting.
--
-- These are not drawn from anywhere. They are round numbers picked so a report
-- stays readable and a run stays bounded, the interface labels every one of
-- them an editable default with no source, and no screen presents them as
-- researched.
CREATE TABLE IF NOT EXISTS read_setting (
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
    CHECK (value_int >= 1),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- A saved run: the file that was read, kept verbatim, the settings it was read
-- under, and the counts the run produced.
--
-- The file is kept because a report without the bytes it was made from cannot
-- be re-derived, and a figure nobody can re-derive is a figure that has to be
-- taken on trust.
--
-- sort_consumer and cursor_consumer are plain text and carry no foreign key, on
-- purpose. They record what was ASKED FOR on the day, and a saved run must keep
-- reading the same even if the consumer rows are later renamed, retired or
-- edited out of existence. The findings themselves do point at the corpus,
-- because a finding has to be able to say which consumer it is about.
CREATE TABLE IF NOT EXISTS read_report (
    id              INTEGER NOT NULL,
    profile_id      INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    reference       TEXT    NOT NULL,
    title           TEXT    NOT NULL,
    filename        TEXT    NOT NULL,
    run_date        TEXT    NOT NULL,
    source_text     TEXT    NOT NULL,
    delimiter_name  TEXT    NOT NULL,
    key_column      TEXT    NOT NULL,
    page_size       INTEGER NOT NULL,
    page_mode       TEXT    NOT NULL,
    sort_consumer   TEXT    NOT NULL DEFAULT '',
    cursor_consumer TEXT    NOT NULL DEFAULT '',
    row_count       INTEGER NOT NULL,
    finding_count   INTEGER NOT NULL,
    source          TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at      TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, reference),
    CHECK (length(reference) BETWEEN 1 AND 40),
    CHECK (length(title) BETWEEN 1 AND 120),
    CHECK (length(filename) BETWEEN 1 AND 200),
    CHECK (length(source_text) BETWEEN 1 AND 2000000),
    CHECK (length(delimiter_name) BETWEEN 1 AND 24),
    CHECK (length(key_column) BETWEEN 1 AND 120),
    CHECK (length(page_mode) BETWEEN 1 AND 24),
    CHECK (length(sort_consumer) <= 64),
    CHECK (length(cursor_consumer) <= 64),
    CHECK (page_size >= 1),
    CHECK (row_count >= 0),
    CHECK (finding_count >= 0),
    -- A date is TEXT here, so the column can only check the shape. GLOB, not
    -- LIKE: `_` is not a wildcard to GLOB. Comparing two dates in this form as
    -- text is correct because a fixed-width ISO date sorts in calendar order.
    CHECK (run_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- One finding of one saved run.
--
-- Every finding is an AGGREGATE over the file: a merge group with its members
-- and the rows they cover, a distinct-count delta, a count of discordant pairs,
-- a count of rows a page never served. affected_rows is how many rows of the
-- file the finding is about, and it is the number the interface ranks by.
-- row_no and line_no anchor the finding at the FIRST row it covers, so a
-- reader can open the file at the place the story starts.
--
-- The rule's wording and tier, and the sentence about what the finding does not
-- settle, are copied in rather than joined at read time, so a saved run keeps
-- the words it was produced under. Editing a rule changes what the NEXT run
-- says, never what an old one said. rule_code and consumer_code still point at
-- the corpus, because a finding has to be able to say which rule and which
-- consumer it is about and to follow either one if it is renamed.
--
-- consumer_code is NULL for a finding about the file itself rather than about
-- any one way of reading it -- a ragged row, a byte-order mark, a file with too
-- few rows to compare. SQLite holds a composite foreign key satisfied when any
-- of its columns is NULL, which is exactly the wanted behaviour here.
CREATE TABLE IF NOT EXISTS read_finding (
    id             INTEGER NOT NULL,
    profile_id     INTEGER NOT NULL,
    report_id      INTEGER NOT NULL,
    finding_no     INTEGER NOT NULL,
    rule_code      TEXT    NOT NULL,
    consumer_code  TEXT,
    other_consumer TEXT    NOT NULL DEFAULT '',
    row_no         INTEGER NOT NULL,
    line_no        INTEGER NOT NULL,
    column_name    TEXT    NOT NULL DEFAULT '',
    tier           INTEGER NOT NULL,
    affected_rows  INTEGER NOT NULL DEFAULT 0,
    detail         TEXT    NOT NULL DEFAULT '',
    evidence       TEXT    NOT NULL DEFAULT '',
    rule_title     TEXT    NOT NULL DEFAULT '',
    leaves_open    TEXT    NOT NULL DEFAULT '',
    created_at     TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, report_id, finding_no),
    FOREIGN KEY (profile_id, report_id) REFERENCES read_report (profile_id, id) ON DELETE CASCADE,
    -- ON UPDATE CASCADE because these two point at NAMES, not at surrogate ids,
    -- and a name is the thing a later version renames. Without it, a version
    -- that renames a shipped rule or consumer aborts its migration on every
    -- install that has saved a run mentioning it, and the server then refuses
    -- to start for good. ON DELETE stays RESTRICT: a rule or a consumer a saved
    -- run was produced under is retired with active = 0, never removed from
    -- underneath it.
    FOREIGN KEY (profile_id, rule_code) REFERENCES divergence_rule (profile_id, code)
        ON DELETE RESTRICT ON UPDATE CASCADE,
    FOREIGN KEY (profile_id, consumer_code) REFERENCES consumer (profile_id, code)
        ON DELETE RESTRICT ON UPDATE CASCADE,
    CHECK (finding_no >= 1),
    CHECK (row_no >= 0),
    CHECK (line_no >= 0),
    CHECK (tier >= 0),
    CHECK (affected_rows >= 0),
    CHECK (length(rule_code) BETWEEN 1 AND 64),
    CHECK (consumer_code IS NULL OR length(consumer_code) BETWEEN 1 AND 64),
    CHECK (length(other_consumer) <= 64),
    CHECK (length(column_name) <= 120),
    CHECK (length(detail) <= 600),
    CHECK (length(evidence) <= 2000),
    CHECK (length(rule_title) <= 200),
    CHECK (length(leaves_open) <= 600),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

CREATE INDEX IF NOT EXISTS read_report_profile_date_idx ON read_report (profile_id, run_date DESC, id DESC);
CREATE INDEX IF NOT EXISTS read_finding_rule_idx ON read_finding (profile_id, rule_code);
CREATE INDEX IF NOT EXISTS read_finding_consumer_idx ON read_finding (profile_id, consumer_code);
