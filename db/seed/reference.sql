-- Reference seed: the corpus this app is.
--
-- Applied on EVERY start, inside its own transaction, after all migrations.
--
-- The provenance rule, which every statement below follows exactly:
--
--   INSERT ... VALUES (..., 'seed')
--   ON CONFLICT (<natural key>) DO UPDATE
--      SET <value columns>
--    WHERE <table>.source = 'seed';
--
-- The WHERE clause is on the TARGET TABLE's source, not EXCLUDED.source. That
-- is what makes a row somebody edited untouchable: any write through the app
-- sets source = 'user', and this statement then never reaches it again.
--
-- The DO UPDATE SET list never assigns source, and never assigns updated_at or
-- active:
--   * source, because a 'seed' row must stay 'seed' and a 'user' row is not
--     reached at all;
--   * updated_at, because it records somebody's edits, and re-applying an
--     unchanged seed must leave every value identical (the idempotency gate
--     compares values row by row, not just counts);
--   * active, because a retired row must stay retired. The seed must not switch
--     a consumer or a rule back on that somebody switched off.
--
-- WHERE THE CONSUMER ROWS COME FROM.
--
-- Each consumer below names a reading rule in words, and a fixture file in
-- backend/domain/testdata that was captured by running that rule through a
-- SECOND engine already on the machine -- python3 for the four numeric rules,
-- the sqlite3 shell for the two text ones -- and writing down only what the two
-- engines agreed on. scripts/capture_fixtures.sh is that capture, and
-- backend/domain/fixtures_test.go replays every file on every test run.
--
-- Nothing here was captured from a spreadsheet, a hosted warehouse or a
-- database server, because none of those is on the machine this was captured
-- on. So no row below carries a product's name as its label, and no screen and
-- no page says what any product would do with a file. A consumer with an empty
-- fixture_id is UNVERIFIED: the interface says so on the row, and every finding
-- it produces is kept out of the headline rollup. Every consumer shipped here
-- has one; the mechanism is there for the seventh consumer somebody adds.
--
-- WHERE THE RULE ROWS COME FROM.
--
-- Nowhere. They are this app's own words for the sixteen things it is willing
-- to say, they cite nothing, and the interface and the published explainer both
-- label them editable defaults with no source. The tier on each one is a
-- judgement about how much a divergence costs the reader, and a reader who
-- disagrees changes it -- at which point the row is theirs and no later version
-- of this app touches it again.
--
-- read_setting is the third kind entirely: six round numbers that keep a report
-- readable and a run bounded. They are drawn from nothing, they are labelled as
-- editable defaults with no source, and no screen presents them as researched.


INSERT INTO consumer (profile_id, code, label, value_regime, identity_regime, order_regime,
                      fixture_id, captured_by, basis, source)
VALUES (1, 'bytes_exact', 'Byte-exact text — a C-collation column, a hash join, two files compared with cmp', 'text', 'exact', 'bytes',
        'fixture_bytes_exact.json',
        'go1.26.0 (this build) and sqlite3 3.51.0',
        'The cell is not parsed at all. Two cells are one key when their bytes are identical, and the order is the order of those bytes. This is the baseline every other consumer here is measured against: it is what the file says, before anybody reads it as anything.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label           = EXCLUDED.label,
       value_regime    = EXCLUDED.value_regime,
       identity_regime = EXCLUDED.identity_regime,
       order_regime    = EXCLUDED.order_regime,
       fixture_id      = EXCLUDED.fixture_id,
       captured_by     = EXCLUDED.captured_by,
       basis           = EXCLUDED.basis
 WHERE consumer.source = 'seed';

INSERT INTO consumer (profile_id, code, label, value_regime, identity_regime, order_regime,
                      fixture_id, captured_by, basis, source)
VALUES (1, 'ascii_ci', 'ASCII case-insensitive text — SQLite NOCASE, and older collations that fold the same way', 'text', 'ascii_fold', 'ascii_fold',
        'fixture_ascii_ci.json',
        'go1.26.0 (this build) and sqlite3 3.51.0',
        'The cell is not parsed. A-Z fold to a-z and every other byte is left exactly as it is, so STRASSE and strasse are one key while Ä and ä are two. The ASCII-only limit is the point rather than a shortcut: it is what the captured collation does, and a consumer that folded more would be a different collation with this one''''s name on it.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label           = EXCLUDED.label,
       value_regime    = EXCLUDED.value_regime,
       identity_regime = EXCLUDED.identity_regime,
       order_regime    = EXCLUDED.order_regime,
       fixture_id      = EXCLUDED.fixture_id,
       captured_by     = EXCLUDED.captured_by,
       basis           = EXCLUDED.basis
 WHERE consumer.source = 'seed';

INSERT INTO consumer (profile_id, code, label, value_regime, identity_regime, order_regime,
                      fixture_id, captured_by, basis, source)
VALUES (1, 'int64', 'Whole numbers, signed 64-bit — a BIGINT column, a Go or Java integer', 'int64', 'value', 'value',
        'fixture_int64.json',
        'go1.26.0 (this build) and python3 3.14.7',
        'The cell is read as a signed 64-bit whole number after surrounding space is dropped. A cell that is not a whole number, or that does not fit between -9223372036854775808 and 9223372036854775807, is not read at all. Two cells are one key when the numbers are equal, so 007 and 7 are one key. The order is the order of the numbers.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label           = EXCLUDED.label,
       value_regime    = EXCLUDED.value_regime,
       identity_regime = EXCLUDED.identity_regime,
       order_regime    = EXCLUDED.order_regime,
       fixture_id      = EXCLUDED.fixture_id,
       captured_by     = EXCLUDED.captured_by,
       basis           = EXCLUDED.basis
 WHERE consumer.source = 'seed';

INSERT INTO consumer (profile_id, code, label, value_regime, identity_regime, order_regime,
                      fixture_id, captured_by, basis, source)
VALUES (1, 'ieee754', 'IEEE-754 binary64 — JSON, JavaScript, and most readers that decide a column is a number', 'ieee754', 'value', 'value',
        'fixture_ieee754.json',
        'go1.26.0 (this build) and python3 3.14.7',
        'The cell is read into an IEEE-754 binary64 value and written back with the fewest digits that read as the same value, plainly where a number is read plainly and with an exponent past that. Only a decimal numeral is read: a hexadecimal float, Inf and NaN are not. Two cells are one key when they land on the same binary64 value, which is how two ids that differ in the file become one key. The order is the order of the values.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label           = EXCLUDED.label,
       value_regime    = EXCLUDED.value_regime,
       identity_regime = EXCLUDED.identity_regime,
       order_regime    = EXCLUDED.order_regime,
       fixture_id      = EXCLUDED.fixture_id,
       captured_by     = EXCLUDED.captured_by,
       basis           = EXCLUDED.basis
 WHERE consumer.source = 'seed';

INSERT INTO consumer (profile_id, code, label, value_regime, identity_regime, order_regime,
                      fixture_id, captured_by, basis, source)
VALUES (1, 'sig15', 'Fifteen significant decimal digits — a number that has been through a round trip keeping fifteen', 'sig15', 'value', 'value',
        'fixture_sig15.json',
        'go1.26.0 (this build) and python3 3.14.7',
        'The cell is read into an IEEE-754 binary64 value, written back with the fewest digits that read as the same value, and those digits are rounded to fifteen significant decimal places with a half going away from zero. Two cells are one key when the fifteen digits are the same. The rule is stated in digits rather than as a formatting verb because this app is implemented twice, in two languages, and both have to round the same digits the same way. It is the rule, not a product: nothing was run through a spreadsheet to capture it, and this app never says what any spreadsheet would do.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label           = EXCLUDED.label,
       value_regime    = EXCLUDED.value_regime,
       identity_regime = EXCLUDED.identity_regime,
       order_regime    = EXCLUDED.order_regime,
       fixture_id      = EXCLUDED.fixture_id,
       captured_by     = EXCLUDED.captured_by,
       basis           = EXCLUDED.basis
 WHERE consumer.source = 'seed';

INSERT INTO consumer (profile_id, code, label, value_regime, identity_regime, order_regime,
                      fixture_id, captured_by, basis, source)
VALUES (1, 'numeric2', 'Fixed point, two decimal places — a declared money column, eighteen digits with two after the point', 'fixed_2dp', 'value', 'value',
        'fixture_numeric2.json',
        'go1.26.0 (this build) and python3 3.14.7',
        'The cell is read as an exact decimal and rounded to two places with ties going away from zero, which is what a fixed-point column does and what adding binary floating-point numbers does not. A value needing more than sixteen digits to the left of the point is not read at all. Two cells are one key when the rounded values are equal.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label           = EXCLUDED.label,
       value_regime    = EXCLUDED.value_regime,
       identity_regime = EXCLUDED.identity_regime,
       order_regime    = EXCLUDED.order_regime,
       fixture_id      = EXCLUDED.fixture_id,
       captured_by     = EXCLUDED.captured_by,
       basis           = EXCLUDED.basis
 WHERE consumer.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-KEY-MERGE', 'Keys that differ in the file become one key under a consumer.', 1,
        'The file carries these as separate keys, byte for byte. The consumer named reads them into the same value, so a join, a GROUP BY or a unique index under that consumer sees fewer keys than the file has, and rows that sat under separate keys end up together. The finding counts the groups, the keys lost and the rows covered, and names the biggest groups.',
        'Which of the two readings is right for your data. It says two readers disagree about how many keys there are; it does not say the file is wrong, and it does not say the consumer is wrong.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-KEY-DISTINCT-DROP', 'Counting the distinct keys gives a different answer under this consumer.', 1,
        'The same count of distinct keys, run under two readers, comes back as two numbers. The drop is broken into the part lost to keys that merged into another key and the part lost to keys the consumer cannot read at all, because those are different problems with the same arithmetic.',
        'Which count belongs in a report. Both numbers are correct about their own reader, and nothing here chooses between them.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-KEY-REJECTED', 'A consumer reads no value at all from some key cells, so those rows never arrive.', 1,
        'Under the stated rule the key cell has no value: it is not a whole number, or it does not fit, or it is empty. A row whose key cannot be read does not arrive at that consumer, which is a larger problem than a wrong value because nothing downstream has anything to notice.',
        'What the loading tool does next — refuse the file, write a null, stop at the first bad row, or carry on. The finding says the value cannot be read under the rule; it does not say what is done about it.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-PAGE-SKIP', 'Paging through the keys never serves some of them.', 1,
        'The walk orders by one consumer''''s rule and compares its cursor under another. A key the ordering rule puts after the cursor can be put before it by the comparison rule, and then no page ever contains it. The count is over distinct keys, at the page size asked for.',
        'Whether your own reader pages this way. This is a walk over the keys in this file under the two rules named; it is not a measurement of any query you have running.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-PAGE-DUPLICATE', 'Paging through the keys serves some of them more than once.', 1,
        'A cursor that sits before the true end of the page it came from makes the next page start early, and the overlap is served again. Both page configurations can do this: the one where the reader merely believes a different order, and the one where the query itself orders by one rule and compares under another.',
        'Whether a row arriving twice matters where it is going. That depends on what is downstream, which this app cannot see.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-PAGE-NO-PROGRESS', 'The page walk did not finish inside the work one run is allowed.', 1,
        'A walk whose cursor comparison disagrees with its ordering is not guaranteed to move forward, so the walk is given a fixed amount of work and stops when it runs out. This is reported as its own outcome. A walk that was cut short is never reported as a walk that found nothing. The keys no page had served when it stopped are counted here as not reached, and never as skipped: the walk stopped, so nothing was established about the pages it never got to.',
        'What the walk would have found had it been allowed to run on. The counts beside this finding are a floor and not a total.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-CELL-ROUNDED', 'A consumer writes some numbers back out as a different number from the one the file spells.', 2,
        'The comparison is on the number, not on the spelling: a consumer that turns 1.10 into 1.1 has changed nothing. The examples are ranked by how few leading significant digits the two numbers still share, so the worst case is the one shown first rather than the first one met.',
        'Whether the difference matters at the size the number is. A change in the fifteenth digit of an amount and a change in the second are the same finding here, which is why the number of agreeing digits is printed beside each example.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-CELL-REJECTED', 'A consumer reads no value at all from some cells outside the key column.', 2,
        'The column is numeric throughout — every non-empty cell in it is a numeral — and this consumer still cannot read some of them under its own rule. The row survives; the value does not.',
        'What the loading tool puts in the column instead. The finding says the value cannot be read under the rule, not what is stored in its place.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-TOTAL-DIVERGES', 'Adding a column up gives more than one answer.', 2,
        'Every consumer that can read the whole column adds it up and the answers are compared as numbers, not as text, so a whole-number 100 and a fixed-point 100.00 do not count as a disagreement. A consumer that cannot read part of the column has no total at all rather than a total of the part it could read.',
        'Which total is the true one. Adding binary floating-point numbers in a different row order gives a different answer again, and this app adds them in the order the file has them.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-ORDER-DISCORDANT', 'Two consumers put the same keys in a different order.', 3,
        'The exact number of pairs of keys that come out the other way round, counted by counting the inversions of one ordering read in the other''''s sequence. It is a count, not a sample. Nothing moves and nothing is lost: the same rows are there, in a different sequence.',
        'Whether the sequence matters. It matters a great deal for a page walk and not at all for a set, and this finding does not know which one is downstream.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-KEY-DUPLICATE-EXACT', 'The file already repeats a key, before any consumer has read it.', 4,
        'This is a fact about the file rather than a disagreement between readers. It is worth saying first, because keyset paging over a key that repeats is unsound whatever the collations do, and a merge finding on top of it is measuring something else.',
        'Whether the repeats are wrong. A file may carry a repeating key on purpose; this only says the column is not unique as it stands.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-ROW-RAGGED', 'Some rows carry a different number of fields from the header.', 4,
        'Readers disagree about a ragged row more than about almost anything else: some refuse the file, some pad the row out, some drop the extra fields, some shift every value one column left from there on. This app reads them, counts them and points at them.',
        'What any particular reader does with the row. The finding says the row does not match the header, and the columns to its right should be treated as unknown.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-BOM-PRESENT', 'A byte-order mark sits in front of the first column name.', 4,
        'The first column is then called one thing by a reader that strips the mark and another by a reader that does not, and a script naming the column by hand matches one of them and not the other. Every row of the file is read through whichever name the reader arrived at.',
        'Which reader you will be using. The mark is in the file either way; this says only that its name is not the one it looks like.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-QUOTE-LENIENT', 'The file needed the lenient reader, so two readers can disagree about the table itself.', 4,
        'The strict reader stopped at the line named, and the file was read again by the lenient one, which takes a stray quote as an ordinary character. A reader that refuses the file and a reader that accepts it are not reading the same table, and everything below this finding was computed from the lenient reading.',
        'Which reading is the one your loader will take. The file is ambiguous at that line and this app does not resolve it; it says where the ambiguity starts.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-CONSUMER-UNVERIFIED', 'A consumer in use carries no captured fixture, so its findings are kept out of the headline.', 4,
        'A consumer is verified when a golden file beside it records what a second, independent engine made of the same cases, and the test suite replays that file on every run. A capture stands behind the reading rule it was captured against and behind nothing else, so a consumer that names a file this build does not ship, or whose value, identity or order rule has been changed away from the one that file was captured against, is unverified too. Without a capture the rule is a description nobody has run anything through. Its findings are still shown and still labelled; they are not counted in the headline.',
        'Whether the rule is right. An unverified rule is not a wrong rule — it is one with nothing behind it, and this app will not let it stand beside one that has.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-CONSUMER-NO-ENGINE', 'A consumer in use names a reading rule this build has no engine for.', 4,
        'Nothing at all was computed for it. The row is kept, because retiring it is the reader''''s decision and not this program''''s, but no finding anywhere is based on it.',
        'What that rule would say about this file. Nothing here is an estimate of it: a rule with no engine produces no findings rather than findings from some fallback nobody asked for.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO divergence_rule (profile_id, code, title, tier, meaning, leaves_open, source)
VALUES (1, 'CR-CORPUS-TOO-SMALL', 'There are fewer than two rows under the header, so there is nothing to compare.', 4,
        'Every figure this app produces is an aggregate over rows measured against each other: merge groups, distinct counts, discordant pairs, rows a page never served. One row has none of those. The report says so rather than reporting a file with no divergences.',
        'Whether the file is fine. Nothing was compared, so nothing here says it is.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       meaning     = EXCLUDED.meaning,
       leaves_open = EXCLUDED.leaves_open
 WHERE divergence_rule.source = 'seed';

INSERT INTO read_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_findings_per_report', 'Most findings one report carries', 'findings', 500, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE read_setting.source = 'seed';

INSERT INTO read_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_file_bytes', 'Largest file this app will read', 'bytes', 2000000, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE read_setting.source = 'seed';

INSERT INTO read_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_rows', 'Most data rows one run reads', 'rows', 200000, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE read_setting.source = 'seed';

INSERT INTO read_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'example_keys_per_finding', 'How many examples a finding shows', 'examples', 5, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE read_setting.source = 'seed';

INSERT INTO read_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'page_size', 'Keys per page when a page walk is asked for', 'keys', 100, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE read_setting.source = 'seed';

INSERT INTO read_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'page_walk_max_keys', 'Most distinct keys one page walk covers', 'keys', 5000, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE read_setting.source = 'seed';
