# crossread

Read one delimited file the way every system that will consume it reads it, and
list the places where two of them disagree: the identifiers that merge into one
another, the distinct count that moves, the column total that changes, and the
rows a paginated reader would serve twice or never serve at all.

It is one Go binary with two ways to run it. Name some files and it prints what
diverges; start it with none and it serves a JSON API and a browser interface on
localhost. Both read the same corpus, out of one SQLite file it makes for you.

Nothing it does reaches a network.

## Run it

Read some files:

```
go run ./backend/cmd/server --key=order_id orders.csv
```

Every finding is an aggregate over the file, anchored to the first row it covers,
with the sentence about what it does not settle underneath:

```
orders.csv:2: rows   CR-KEY-MERGE  under "ieee754", 4 distinct keys collapse into 2 keys, so 4 rows end up sharing a key with a row that had a different one in the file
        column:    order_id
        | row 1 (line 2): "9007199254740993" ×1 + "9007199254740992" ×1 become one key over 2 rows
        | row 3 (line 4): "1000000000000000001" ×1 + "1000000000000000002" ×1 become one key over 2 rows
        leaves open: Which of the two readings is right for your data. It says two readers disagree about how many keys there are; it does not say the file is wrong, and it does not say the consumer is wrong.
```

To walk the keys as a paginated reader would, name the two rules separately —
they are two different questions and they have two different answers:

```
go run ./backend/cmd/server --page=split --order-by=ascii_ci --cursor-under=bytes_exact orders.csv
```

Flags go before the file names. Go's flag package stops reading flags at the
first argument that is not one, so a flag after a file name would be read as
another file and the option silently not applied; it is refused instead.

It exits `0` when nothing diverged, `1` when something did, and `2` when it could
not do the job at all.

Serve the JSON API and the interface instead:

```
go run ./backend/cmd/server
```

The browser interface is built separately, by `scripts/build-web.sh`, which writes
the published page into `docs/`. The binary serves whatever has been copied into
`backend/cmd/server/webdist/`, and what is checked in there is a placeholder page
that says so, so a fresh clone serves the API and nothing else.

There is nothing to install and nothing to start first. The database is a single
file, created on the first run under your own config directory
(`~/Library/Application Support/crossread/crossread.db` on macOS, `~/.config/crossread/`
on Linux); `--db /some/other/path.db` puts it wherever you like.

The server applies any unapplied migrations, applies the reference seed, and only
then does anything else. A start that cannot migrate or seed exits non-zero rather
than working against a schema it is not sure of.

To save a copy of your data, copy that file while nothing is running. There is no
import and no restore button, so this is a copy you make and keep, not a backup
the app manages.

To fill the database with sample runs for a first look:

```
go run ./backend/cmd/server --seed=demo
```

Every run it puts there is labelled `DEMO-`, the files behind them are made up,
and the interface keeps a SAMPLE banner up while any of them are present. `DEMO-`
is reserved: a run you keep yourself is refused if its reference starts with it,
so nothing of yours is ever shown to you as made up.

## The corpus

`db/seed/reference.sql` is the product. It carries one row per **consumer** — one
way of reading a delimited file — and each consumer names three rules that are
three separate questions:

| Rule | The question it answers |
|------|-------------------------|
| value | How does a cell's text become a value, and what does that value look like written back out? |
| identity | When do two key cells count as the same key? |
| order | How are two keys put in order? |

Keeping the last two apart is the whole reason the paginated walk can say
anything true. A reader that orders on one rule and compares its cursor under
another is the configuration that skips rows outright; a reader that merely
believes a different order can serve a row twice and **cannot** skip one, and
that is provable rather than lucky — the cursor is always a row of the page just
served. Both claims are held by tests before either sentence is printed anywhere.

A walk that runs out of the work one run is allowed is a third outcome, and it is
reported as itself. The keys no page had served when it stopped are counted as
**not reached**, never as skipped: the walk stopped, so nothing was established
about the pages it never got to. Without that distinction the one-rule
configuration would print "N keys are never served at all" in the same report as
its own proof that it cannot skip one, which
`TestSingleModeNeverReportsASkipAtScale` now makes impossible.

Six consumers ship:

| Consumer | What it is |
|----------|------------|
| `bytes_exact` | the bytes as they stand: a C-collation column, a hash join, two files compared with `cmp` |
| `ascii_ci` | A-Z folded to a-z and every other byte left alone: SQLite's `NOCASE`, and older collations that fold the same way |
| `int64` | a signed 64-bit whole number, and nothing read at all from a cell that is not one or does not fit |
| `ieee754` | an IEEE-754 binary64 value, written back with the fewest digits that read as the same value |
| `sig15` | the same, rounded to fifteen significant decimal digits with a half going away from zero |
| `numeric2` | an exact decimal at two places, ties away from zero, refusing anything over sixteen digits to the left of the point |

### What "verified" means here, and what it does not

Each consumer carries a **golden file** in `backend/domain/testdata`, produced by
running its stated rule through a second engine already on this machine —
`python3` for the four numeric rules, the `sqlite3` shell for the two text ones —
and recording only what the two engines agreed on. `scripts/capture_fixtures.sh`
is that capture, and `backend/domain/fixtures_test.go` replays every captured case
on every test run. Each file names the engines that produced it.

Where a product is named in that column — the `sqlite3` shell — it is named
because the file beside it was captured by running that shell. No spreadsheet and
no hosted warehouse appears there at all, because neither is on this machine, so
no consumer stands in for one and nothing anywhere says what such a product will
do with your file. A consumer
added with no golden file is labelled UNVERIFIED in the interface, its findings
are shown but kept out of the headline, and a kept run carrying one is refused.

A capture stands behind the reading rule it was captured against and behind
nothing else. Naming a golden file is therefore not enough: the name has to be
one of the files this build replays, and that file has to have been captured
against the three regimes the consumer holds **right now**. Edit a consumer's
value, identity or order rule and it goes back to UNVERIFIED on the spot,
keeping the fixture name you typed but making no claim for it — because the
alternative is an interface that goes on naming a golden file and two engines
behind a rule nobody ever ran. `TestAnEditedReadingRuleLosesItsCapture` and
`TestEditingAConsumersRuleDropsItsVerifiedFlag` hold that, and
`TestShippedFixturesMatchTheirFiles` holds the table of what each golden file
was captured against to the files themselves.

### Why not just run the query twice?

You can, and for one question you should. DuckDB will count distinct keys under
two collations in about one line, free, local and offline:

```sql
SELECT count(DISTINCT k), count(DISTINCT k COLLATE NOCASE.NOACCENT)
  FROM read_csv('f.csv', all_varchar=true);
```

It stops being the answer in three places. You have to already suspect the
collation to test for it; you get a scalar rather than the merge groups that
produced it; and it cannot model a reader it is not — it reads a long identifier
as a `BIGINT`, so it can tell you what DuckDB does with it and never what a
reader that keeps fifteen significant digits does with the same one.

### The rules are yours

`db/seed/reference.sql` also carries one row per finding this program is willing
to make, each with its severity and a sentence saying what it does **not** settle.
Nothing in that list is cited: it is this program's own words, and the interface
and the published page both label it an editable default with no source.

Re-grade a rule or switch it off and that row is marked as yours, permanently: a
later version can correct a row you never touched and will never overwrite one you
chose. A code with no active row reports nothing at all, so switching a rule off
stops the findings it explained on the very next read.

## The two seed layers

`db/seed/reference.sql` is applied on every start. Each row it writes is marked
`source = 'seed'`, and the moment you change one through the app that row is
marked `source = 'user'` and the seed never touches it again.

`db/seed/demo.sql` is three made-up files and the reports this program produced
for them, applied only under `--seed=demo`. It is not typed out by hand: it is
written by `go run ./backend/cmd/demoseed`, which runs the real engine over the
three files through the real corpus, and a test in `backend/store` re-derives
every finding in it from the bytes stored beside it on every run.

## Layout

```
backend/domain/     the reader and the comparison engine: no SQL driver, no net/http, no database/sql
backend/store/      SQLite, migrations and seeding
backend/api/        HTTP handlers, request shapes, validation
backend/cmd/server/ flags, wiring, and the command-line mode
backend/cmd/capture/    a development tool: reads the fixture cases with this build's engine
backend/cmd/demoseed/   a development tool: writes db/seed/demo.sql
db/migrations/      numbered SQL, forward only, applied in one transaction each
db/seed/            reference.sql and demo.sql
app/                the browser interface, and a Dart port of the engine for the published demonstration
explainer/          the page that shows how the reading is done, in full
docs/               the built demonstration and its landing page
scripts/            verify.sh, test.sh, build-web.sh, check_explainer.sh, capture_fixtures.sh
```

`scripts/verify.sh` is the gate: Go, Flutter, the built page in a real browser,
the migrations and both seeds against a throwaway SQLite file, and both
reader-facing pages. It prints `ALL VERIFY GREEN` only when every check passes.

## Honest limits

<!-- limits:start -->
- crossread reads one delimited file under the ways of reading it that its corpus names, and reports where two of them disagree. It never says which reading is the right one for your data.
- It is not a prediction of what any named product will do with your file. Each reading rule names the engines it was actually captured against, and no spreadsheet and no hosted warehouse was among them.
- A reading rule with no captured file behind it is labelled UNVERIFIED, its findings are kept out of the headline, and a run carrying one cannot be saved.
- Every figure it produces is a count over the rows. There is no per-value inspector and there is not meant to be one, because a single cell has no divergence to report.
- A page walk here is a walk over the distinct keys in your file under the two rules you name. It is not a measurement of a query you have running.
- It carries no ICU collation and no locale data, so it says nothing about accent-insensitive or language-specific ordering.
- It reads your file with one reader and reports when the strict form of that reader refuses the file, rather than choosing for you what the file means.
- It repairs nothing. There is no fix, no rewrite and no corrected file: it reads what you gave it and tells you, and the editing is yours.
- Your files and your kept runs live in one SQLite file on your own machine, nothing here copies it anywhere, and there is no backup.
<!-- limits:end -->

## Licence

MIT. See `LICENSE`.
