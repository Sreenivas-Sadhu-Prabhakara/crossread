import '../domain/models.dart';

/// The corpus the browser demonstration carries.
///
/// The demonstration has no service behind it, so it ships its own copy of what
/// db/seed/reference.sql puts in the database. A copy that has drifted is a
/// page saying something about a file that the product does not say, which is
/// the one thing a demonstration must never do, so
/// app/test/data/seed_parity_test.dart reads the SQL that ships and holds this
/// list to it, field by field.
///
/// NOT WRITTEN BY HAND: this file is generated from db/seed/reference.sql by
/// scripts/dart_seed.py. Edit the SQL and run that, never the other way round.

/// The consumers: one row per way of reading a delimited file.
const List<Consumer> referenceConsumers = [
  Consumer(
    code: 'bytes_exact',
    label: 'Byte-exact text — a C-collation column, a hash join, two files compared with cmp',
    valueRegime: 'text',
    identityRegime: 'exact',
    orderRegime: 'bytes',
    fixtureId: 'fixture_bytes_exact.json',
    capturedBy: 'go1.26.0 (this build) and sqlite3 3.51.0',
    basis: 'The cell is not parsed at all. Two cells are one key when their bytes are identical, and the order is the order of those bytes. This is the baseline every other consumer here is measured against: it is what the file says, before anybody reads it as anything.',
  ),
  Consumer(
    code: 'ascii_ci',
    label: 'ASCII case-insensitive text — SQLite NOCASE, and older collations that fold the same way',
    valueRegime: 'text',
    identityRegime: 'ascii_fold',
    orderRegime: 'ascii_fold',
    fixtureId: 'fixture_ascii_ci.json',
    capturedBy: 'go1.26.0 (this build) and sqlite3 3.51.0',
    basis: 'The cell is not parsed. A-Z fold to a-z and every other byte is left exactly as it is, so STRASSE and strasse are one key while Ä and ä are two. The ASCII-only limit is the point rather than a shortcut: it is what the captured collation does, and a consumer that folded more would be a different collation with this one\'\'s name on it.',
  ),
  Consumer(
    code: 'int64',
    label: 'Whole numbers, signed 64-bit — a BIGINT column, a Go or Java integer',
    valueRegime: 'int64',
    identityRegime: 'value',
    orderRegime: 'value',
    fixtureId: 'fixture_int64.json',
    capturedBy: 'go1.26.0 (this build) and python3 3.14.7',
    basis: 'The cell is read as a signed 64-bit whole number after surrounding space is dropped. A cell that is not a whole number, or that does not fit between -9223372036854775808 and 9223372036854775807, is not read at all. Two cells are one key when the numbers are equal, so 007 and 7 are one key. The order is the order of the numbers.',
  ),
  Consumer(
    code: 'ieee754',
    label: 'IEEE-754 binary64 — JSON, JavaScript, and most readers that decide a column is a number',
    valueRegime: 'ieee754',
    identityRegime: 'value',
    orderRegime: 'value',
    fixtureId: 'fixture_ieee754.json',
    capturedBy: 'go1.26.0 (this build) and python3 3.14.7',
    basis: 'The cell is read into an IEEE-754 binary64 value and written back with the fewest digits that read as the same value, plainly where a number is read plainly and with an exponent past that. Only a decimal numeral is read: a hexadecimal float, Inf and NaN are not. Two cells are one key when they land on the same binary64 value, which is how two ids that differ in the file become one key. The order is the order of the values.',
  ),
  Consumer(
    code: 'sig15',
    label: 'Fifteen significant decimal digits — a number that has been through a round trip keeping fifteen',
    valueRegime: 'sig15',
    identityRegime: 'value',
    orderRegime: 'value',
    fixtureId: 'fixture_sig15.json',
    capturedBy: 'go1.26.0 (this build) and python3 3.14.7',
    basis: 'The cell is read into an IEEE-754 binary64 value, written back with the fewest digits that read as the same value, and those digits are rounded to fifteen significant decimal places with a half going away from zero. Two cells are one key when the fifteen digits are the same. The rule is stated in digits rather than as a formatting verb because this app is implemented twice, in two languages, and both have to round the same digits the same way. It is the rule, not a product: nothing was run through a spreadsheet to capture it, and this app never says what any spreadsheet would do.',
  ),
  Consumer(
    code: 'numeric2',
    label: 'Fixed point, two decimal places — a declared money column, eighteen digits with two after the point',
    valueRegime: 'fixed_2dp',
    identityRegime: 'value',
    orderRegime: 'value',
    fixtureId: 'fixture_numeric2.json',
    capturedBy: 'go1.26.0 (this build) and python3 3.14.7',
    basis: 'The cell is read as an exact decimal and rounded to two places with ties going away from zero, which is what a fixed-point column does and what adding binary floating-point numbers does not. A value needing more than sixteen digits to the left of the point is not read at all. Two cells are one key when the rounded values are equal.',
  ),
];

/// The divergence corpus: one row per thing this app is willing to say.
const List<Rule> referenceRules = [
  Rule(
    code: 'CR-KEY-MERGE',
    title: 'Keys that differ in the file become one key under a consumer.',
    tier: Tier(1),
    meaning: 'The file carries these as separate keys, byte for byte. The consumer named reads them into the same value, so a join, a GROUP BY or a unique index under that consumer sees fewer keys than the file has, and rows that sat under separate keys end up together. The finding counts the groups, the keys lost and the rows covered, and names the biggest groups.',
    leavesOpen: 'Which of the two readings is right for your data. It says two readers disagree about how many keys there are; it does not say the file is wrong, and it does not say the consumer is wrong.',
  ),
  Rule(
    code: 'CR-KEY-DISTINCT-DROP',
    title: 'Counting the distinct keys gives a different answer under this consumer.',
    tier: Tier(1),
    meaning: 'The same count of distinct keys, run under two readers, comes back as two numbers. The drop is broken into the part lost to keys that merged into another key and the part lost to keys the consumer cannot read at all, because those are different problems with the same arithmetic.',
    leavesOpen: 'Which count belongs in a report. Both numbers are correct about their own reader, and nothing here chooses between them.',
  ),
  Rule(
    code: 'CR-KEY-REJECTED',
    title: 'A consumer reads no value at all from some key cells, so those rows never arrive.',
    tier: Tier(1),
    meaning: 'Under the stated rule the key cell has no value: it is not a whole number, or it does not fit, or it is empty. A row whose key cannot be read does not arrive at that consumer, which is a larger problem than a wrong value because nothing downstream has anything to notice.',
    leavesOpen: 'What the loading tool does next — refuse the file, write a null, stop at the first bad row, or carry on. The finding says the value cannot be read under the rule; it does not say what is done about it.',
  ),
  Rule(
    code: 'CR-PAGE-SKIP',
    title: 'Paging through the keys never serves some of them.',
    tier: Tier(1),
    meaning: 'The walk orders by one consumer\'\'s rule and compares its cursor under another. A key the ordering rule puts after the cursor can be put before it by the comparison rule, and then no page ever contains it. The count is over distinct keys, at the page size asked for.',
    leavesOpen: 'Whether your own reader pages this way. This is a walk over the keys in this file under the two rules named; it is not a measurement of any query you have running.',
  ),
  Rule(
    code: 'CR-PAGE-DUPLICATE',
    title: 'Paging through the keys serves some of them more than once.',
    tier: Tier(1),
    meaning: 'A cursor that sits before the true end of the page it came from makes the next page start early, and the overlap is served again. Both page configurations can do this: the one where the reader merely believes a different order, and the one where the query itself orders by one rule and compares under another.',
    leavesOpen: 'Whether a row arriving twice matters where it is going. That depends on what is downstream, which this app cannot see.',
  ),
  Rule(
    code: 'CR-PAGE-NO-PROGRESS',
    title: 'The page walk did not finish inside the work one run is allowed.',
    tier: Tier(1),
    meaning: 'A walk whose cursor comparison disagrees with its ordering is not guaranteed to move forward, so the walk is given a fixed amount of work and stops when it runs out. This is reported as its own outcome. A walk that was cut short is never reported as a walk that found nothing. The keys no page had served when it stopped are counted here as not reached, and never as skipped: the walk stopped, so nothing was established about the pages it never got to.',
    leavesOpen: 'What the walk would have found had it been allowed to run on. The counts beside this finding are a floor and not a total.',
  ),
  Rule(
    code: 'CR-CELL-ROUNDED',
    title: 'A consumer writes some numbers back out as a different number from the one the file spells.',
    tier: Tier(2),
    meaning: 'The comparison is on the number, not on the spelling: a consumer that turns 1.10 into 1.1 has changed nothing. The examples are ranked by how few leading significant digits the two numbers still share, so the worst case is the one shown first rather than the first one met.',
    leavesOpen: 'Whether the difference matters at the size the number is. A change in the fifteenth digit of an amount and a change in the second are the same finding here, which is why the number of agreeing digits is printed beside each example.',
  ),
  Rule(
    code: 'CR-CELL-REJECTED',
    title: 'A consumer reads no value at all from some cells outside the key column.',
    tier: Tier(2),
    meaning: 'The column is numeric throughout — every non-empty cell in it is a numeral — and this consumer still cannot read some of them under its own rule. The row survives; the value does not.',
    leavesOpen: 'What the loading tool puts in the column instead. The finding says the value cannot be read under the rule, not what is stored in its place.',
  ),
  Rule(
    code: 'CR-TOTAL-DIVERGES',
    title: 'Adding a column up gives more than one answer.',
    tier: Tier(2),
    meaning: 'Every consumer that can read the whole column adds it up and the answers are compared as numbers, not as text, so a whole-number 100 and a fixed-point 100.00 do not count as a disagreement. A consumer that cannot read part of the column has no total at all rather than a total of the part it could read.',
    leavesOpen: 'Which total is the true one. Adding binary floating-point numbers in a different row order gives a different answer again, and this app adds them in the order the file has them.',
  ),
  Rule(
    code: 'CR-ORDER-DISCORDANT',
    title: 'Two consumers put the same keys in a different order.',
    tier: Tier(3),
    meaning: 'The exact number of pairs of keys that come out the other way round, counted by counting the inversions of one ordering read in the other\'\'s sequence. It is a count, not a sample. Nothing moves and nothing is lost: the same rows are there, in a different sequence.',
    leavesOpen: 'Whether the sequence matters. It matters a great deal for a page walk and not at all for a set, and this finding does not know which one is downstream.',
  ),
  Rule(
    code: 'CR-KEY-DUPLICATE-EXACT',
    title: 'The file already repeats a key, before any consumer has read it.',
    tier: Tier(4),
    meaning: 'This is a fact about the file rather than a disagreement between readers. It is worth saying first, because keyset paging over a key that repeats is unsound whatever the collations do, and a merge finding on top of it is measuring something else.',
    leavesOpen: 'Whether the repeats are wrong. A file may carry a repeating key on purpose; this only says the column is not unique as it stands.',
  ),
  Rule(
    code: 'CR-ROW-RAGGED',
    title: 'Some rows carry a different number of fields from the header.',
    tier: Tier(4),
    meaning: 'Readers disagree about a ragged row more than about almost anything else: some refuse the file, some pad the row out, some drop the extra fields, some shift every value one column left from there on. This app reads them, counts them and points at them.',
    leavesOpen: 'What any particular reader does with the row. The finding says the row does not match the header, and the columns to its right should be treated as unknown.',
  ),
  Rule(
    code: 'CR-BOM-PRESENT',
    title: 'A byte-order mark sits in front of the first column name.',
    tier: Tier(4),
    meaning: 'The first column is then called one thing by a reader that strips the mark and another by a reader that does not, and a script naming the column by hand matches one of them and not the other. Every row of the file is read through whichever name the reader arrived at.',
    leavesOpen: 'Which reader you will be using. The mark is in the file either way; this says only that its name is not the one it looks like.',
  ),
  Rule(
    code: 'CR-QUOTE-LENIENT',
    title: 'The file needed the lenient reader, so two readers can disagree about the table itself.',
    tier: Tier(4),
    meaning: 'The strict reader stopped at the line named, and the file was read again by the lenient one, which takes a stray quote as an ordinary character. A reader that refuses the file and a reader that accepts it are not reading the same table, and everything below this finding was computed from the lenient reading.',
    leavesOpen: 'Which reading is the one your loader will take. The file is ambiguous at that line and this app does not resolve it; it says where the ambiguity starts.',
  ),
  Rule(
    code: 'CR-CONSUMER-UNVERIFIED',
    title: 'A consumer in use carries no captured fixture, so its findings are kept out of the headline.',
    tier: Tier(4),
    meaning: 'A consumer is verified when a golden file beside it records what a second, independent engine made of the same cases, and the test suite replays that file on every run. A capture stands behind the reading rule it was captured against and behind nothing else, so a consumer that names a file this build does not ship, or whose value, identity or order rule has been changed away from the one that file was captured against, is unverified too. Without a capture the rule is a description nobody has run anything through. Its findings are still shown and still labelled; they are not counted in the headline.',
    leavesOpen: 'Whether the rule is right. An unverified rule is not a wrong rule — it is one with nothing behind it, and this app will not let it stand beside one that has.',
  ),
  Rule(
    code: 'CR-CONSUMER-NO-ENGINE',
    title: 'A consumer in use names a reading rule this build has no engine for.',
    tier: Tier(4),
    meaning: 'Nothing at all was computed for it. The row is kept, because retiring it is the reader\'\'s decision and not this program\'\'s, but no finding anywhere is based on it.',
    leavesOpen: 'What that rule would say about this file. Nothing here is an estimate of it: a rule with no engine produces no findings rather than findings from some fallback nobody asked for.',
  ),
  Rule(
    code: 'CR-CORPUS-TOO-SMALL',
    title: 'There are fewer than two rows under the header, so there is nothing to compare.',
    tier: Tier(4),
    meaning: 'Every figure this app produces is an aggregate over rows measured against each other: merge groups, distinct counts, discordant pairs, rows a page never served. One row has none of those. The report says so rather than reporting a file with no divergences.',
    leavesOpen: 'Whether the file is fine. Nothing was compared, so nothing here says it is.',
  ),
];

/// The operational settings: six round numbers, drawn from nothing.
const List<Setting> referenceSettings = [
  Setting(key: 'max_findings_per_report', label: 'Most findings one report carries', unit: 'findings', valueInt: 500),
  Setting(key: 'max_file_bytes', label: 'Largest file this app will read', unit: 'bytes', valueInt: 2000000),
  Setting(key: 'max_rows', label: 'Most data rows one run reads', unit: 'rows', valueInt: 200000),
  Setting(key: 'example_keys_per_finding', label: 'How many examples a finding shows', unit: 'examples', valueInt: 5),
  Setting(key: 'page_size', label: 'Keys per page when a page walk is asked for', unit: 'keys', valueInt: 100),
  Setting(key: 'page_walk_max_keys', label: 'Most distinct keys one page walk covers', unit: 'keys', valueInt: 5000),
];
