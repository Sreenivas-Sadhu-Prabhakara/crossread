# Job pricing

Price a job from a rate card you keep yourself: enter the lines, get a total,
save the quote at the figure you gave the customer.

It is one Go binary that serves a JSON API and the browser interface built into
it, against one SQLite file it makes for you. Money is carried as whole paise and
quantities as thousandths of a unit, so no figure on a quote has ever been
through a floating-point number.

## Run it

```
go run ./backend/cmd/server
```

There is nothing to install and nothing to start first. The database is a single
file, created on the first run under your own config directory
(`~/Library/Application Support/<name>/<name>.db` on macOS, `~/.config/<name>/`
on Linux); `--db /some/other/path.db` puts it wherever you like.

The server applies any unapplied migrations, applies the reference seed, and
only then starts listening on `127.0.0.1:8080`. A start that cannot migrate or
seed exits non-zero rather than serving against a schema it is not sure of.

To save a copy of your data, copy that file while the server is not running.
There is no import and no restore button, so this is a copy you make and keep,
not a backup the app manages.

To fill the database with sample jobs for a first look:

```
go run ./backend/cmd/server --seed=demo
```

Every row it puts there is labelled `DEMO-` and the interface keeps a SAMPLE
banner up while any of them are present. `DEMO-` is reserved: a job you save
yourself is refused if it starts with it, so nothing real is ever shown to you
as made up. There is no delete — the banner goes when you use a database file the
sample rows were never applied to.

## The two seed layers

`db/seed/reference.sql` is the rate card and the whole-job settings the app is
useless without. It is applied on every start. Each row it writes is marked
`source = 'seed'`, and the moment you change a value through the app that row is
marked `source = 'user'` and the seed never touches it again. So a later version
can improve a default you never looked at without overwriting one you chose.

`db/seed/demo.sql` is sample jobs, applied only under `--seed=demo`.

## Layout

```
backend/domain/     the calculation: no SQL driver, no net/http, no database/sql
backend/store/      SQLite, migrations and seeding
backend/api/        HTTP handlers, request shapes, validation
backend/cmd/server/ flags and wiring
db/migrations/      numbered SQL, forward only, applied in one transaction each
db/seed/            reference.sql and demo.sql
app/                the browser interface
explainer/          the page that shows the arithmetic in full
docs/               the built demo and its landing page
scripts/            verify.sh, test.sh, build-web.sh, check_explainer.sh
```

`scripts/verify.sh` is the gate: Go, Flutter, the built page in a real browser,
the migrations and both seeds against a throwaway SQLite file, and both
reader-facing pages. It prints `ALL VERIFY GREEN` only when every check passes.

## Honest limits

<!-- limits:start -->
- This tool prices a job from a rate card you keep yourself, and it cannot know what a job ought to cost.
- Every rate it ships with is a round placeholder, not a researched market rate, and you are expected to replace each one with your own.
- It does not raise an invoice, work out tax, track payments or keep a ledger.
- It holds one shop's rate card and jobs, on one machine, with no account and no second person.
- Your data lives in one SQLite file on your own machine, nothing here copies it anywhere, and there is no backup.
- A price it has already quoted is a snapshot, so editing a rate afterwards does not move a quote you have already given someone.
- It is wrong for any trade whose price is not a quantity times a rate: anything sold by negotiation, by weight band, or against a published tariff.
<!-- limits:end -->

## Licence

MIT. See `LICENSE`.
