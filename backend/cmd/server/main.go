// Command crossread reads one delimited file the way every system that will
// consume it reads it, and reports the places where two of them disagree.
//
// It runs two ways from the same binary and the same corpus:
//
//	crossread [flags] data.csv [more.csv ...]   read the files, print what diverges
//	crossread [flags]                           serve the interface on localhost
//
// Flags go before the file names, because Go's flag package stops reading flags
// at the first argument that is not one. A flag that arrived after a file name
// is refused rather than quietly read as another file.
//
// Both read the corpus out of the database, so a consumer somebody has retired
// or re-specified in the interface governs the command line from the next run
// on.
//
// Everything it prints is an aggregate over the file: how many keys merge into
// another, how many rows a page never serves, how many cells come back as a
// different number, how many pairs of keys two rules order the other way round.
// There is no per-value inspector and there is not meant to be one: a single
// cell has no divergence to report.
//
// On every start it applies any unapplied migrations, then applies the reference
// seed, and only then does anything else. A start that cannot migrate or seed
// exits non-zero rather than working against a schema it is not sure of.
//
// The database is one SQLite file. There is nothing to install and nothing to
// start: point --db at a path, and if it does not exist yet it is created,
// migrated and seeded on the first run.
//
// Nothing here opens a network connection to anything.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/api"
	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/store"
)

// webAssets holds the compiled browser interface. The build script writes the
// web build into this directory before the binary is compiled; the file checked
// in is a placeholder that says so, so the server still builds and runs before
// the interface has ever been built.
//
//go:embed all:webdist
var webAssets embed.FS

const webAssetsDir = "webdist"

// minSQLiteVersion is the oldest library this app's SQL is valid against.
//
// It is not a guess. db/seed/reference.sql is written as
// ON CONFLICT ... DO UPDATE ... WHERE, which arrived in SQLite 3.24.0, and
// backend/store uses RETURNING, which arrived in 3.35.0. On anything older the
// seed would not parse, so the server says which library it actually has.
var minSQLiteVersion = [3]int{3, 35, 0}

// Exit codes. The command-line mode follows the convention every other checker
// a developer already runs follows: nothing found is 0, something found is 1,
// and something went wrong is 2.
const (
	exitClean      = 0
	exitDivergence = 1
	exitError      = 2
)

func main() {
	os.Exit(run())
}

func run() int {
	var (
		addr     = flag.String("addr", "127.0.0.1:8080", "address to listen on; localhost by default")
		dbPath   = flag.String("db", defaultDBPath(), "path to the SQLite database file; it is created if it does not exist")
		seedMode = flag.String("seed", string(store.SeedNone), "which seeds to apply: none or demo")
		key      = flag.String("key", "", "the column to treat as the key; the first column by default")
		sep      = flag.String("separator", "", "the field separator: "+strings.Join(domain.DelimiterNames(), ", ")+"; worked out from the file by default")
		pageMode = flag.String("page", string(domain.PageOff), "walk the keys as a paginated reader would: "+strings.Join(domain.PageModeNames(), ", "))
		pageSize = flag.Int("page-size", 0, "keys per page for the walk; the setting in the database by default")
		sortBy   = flag.String("order-by", "", "the consumer whose ordering rule the ORDER BY uses")
		cursorBy = flag.String("cursor-under", "", "the consumer whose ordering rule the cursor comparison uses")
		quiet    = flag.Bool("quiet", false, "print one line per finding and leave out the evidence under it")
	)
	flag.Usage = usage
	flag.Parse()

	if strings.TrimSpace(*dbPath) == "" {
		slog.Error("no database: pass --db with a path to a SQLite file")
		return exitError
	}
	mode, err := store.ParseSeedMode(*seedMode)
	if err != nil {
		slog.Error("bad flag", "err", err)
		return exitError
	}

	page := domain.PageConfig{
		Mode:           domain.PageMode(*pageMode),
		Size:           *pageSize,
		SortConsumer:   *sortBy,
		CursorConsumer: *cursorBy,
	}
	if errs := domain.ValidateReadOptions(*key, *sep, page); !errs.OK() {
		slog.Error("bad flag", "err", errs.Error())
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	db, err := open(startCtx, *dbPath, mode)
	if err != nil {
		slog.Error("start", "err", err)
		return exitError
	}
	defer db.Close()

	// Go's flag package stops reading flags at the first argument that is not
	// one, so `crossread data.csv --key=id` reads "--key=id" as a second FILE
	// and the key column is silently not applied. Silently is the whole
	// problem: the run would go on to produce a report keyed on the wrong
	// column and say nothing about it. So a leftover argument that looks like a
	// flag is refused, with the order it has to go in.
	for _, arg := range flag.Args() {
		if strings.HasPrefix(arg, "-") {
			slog.Error("flags go before the file names",
				"argument", arg,
				"try", "crossread "+arg+" FILE")
			return exitError
		}
	}

	// Files named on the command line put this in reading mode. No files, and
	// it serves.
	if files := flag.Args(); len(files) > 0 {
		code, err := readFiles(ctx, db, os.Stdout, files, *key, *sep, page, !*quiet)
		if err != nil {
			slog.Error("read", "err", err)
			return exitError
		}
		return code
	}

	if err := serve(ctx, db, *addr); err != nil {
		slog.Error("server stopped", "err", err)
		return exitError
	}
	return exitClean
}

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, `crossread: read one delimited file the way every system that will consume it
reads it, and list the places where two of them disagree.

  crossread [flags] FILE [FILE ...]   read the files and print what diverges
  crossread [flags]                   serve the interface on localhost

Flags go BEFORE the file names. Anything after the first file name is taken as
another file name, so a flag there is refused rather than quietly ignored.

Everything it prints is an aggregate over the file: keys that merge into one
another, distinct counts that move, pairs of keys two rules order differently,
and the rows a paginated reader would serve twice or never serve at all. Every
finding says what it does NOT settle, alongside what it does.

To walk the keys as a paginated reader would, name the two rules separately:

  crossread --page=split --order-by=ascii_ci --cursor-under=bytes_exact data.csv

Exit status: %d when nothing diverged, %d when something did, %d on a failure.

Flags:
`, exitClean, exitDivergence, exitError)
	flag.PrintDefaults()
}

// open connects, migrates and seeds, in that order, and says which SQLite
// library did it.
func open(ctx context.Context, dbPath string, mode store.SeedMode) (*store.SQLite, error) {
	db, err := store.Open(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	version, err := db.Version(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	slog.Info("database", "path", dbPath, "engine", "sqlite", "version", version)
	if err := checkSQLiteVersion(version); err != nil {
		db.Close()
		return nil, err
	}

	applied, err := store.Migrate(ctx, db.DB())
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if len(applied) > 0 {
		slog.Info("migrations applied", "versions", applied)
	}

	if err := store.Seed(ctx, db.DB(), mode); err != nil {
		db.Close()
		return nil, fmt.Errorf("seed: %w", err)
	}
	if mode == store.SeedDemo {
		slog.Warn("sample data was applied; every run marked " + domain.SampleReferencePrefix + " is made up")
	}
	return db, nil
}

// readFiles is the command-line mode.
//
// It reads each file against the corpus in the database and writes the report.
// Nothing is saved: a read from the command line is a question, not a record.
// The exit status is the answer to "did anything come back", which is what a
// script downstream of this wants to branch on.
func readFiles(ctx context.Context, db *store.SQLite, out io.Writer, files []string,
	keyColumn, separator string, page domain.PageConfig, verbose bool) (int, error) {

	consumers, err := db.ListConsumers(ctx, domain.DefaultProfileID, true)
	if err != nil {
		return exitError, err
	}
	rules, err := db.ListRules(ctx, domain.DefaultProfileID, true)
	if err != nil {
		return exitError, err
	}
	settings, err := db.ListSettings(ctx, domain.DefaultProfileID)
	if err != nil {
		return exitError, err
	}
	corpus := domain.NewConsumerSet(consumers)
	ruleSet := domain.NewRuleSet(rules)
	read := domain.ReadSettingsFrom(settings)
	if page.Size < 1 {
		page.Size = read.PageSize
	}

	found := 0
	for _, name := range files {
		src, readErr := os.ReadFile(name)
		if readErr != nil {
			return exitError, fmt.Errorf("read %s: %w", name, readErr)
		}
		report := domain.Evaluate(domain.ReadRequest{
			Filename: name, Source: string(src), KeyColumn: keyColumn,
			DelimiterName: separator, Page: page,
		}, corpus, ruleSet, read)
		if _, err := io.WriteString(out, report.Text(domain.TextOptions{Verbose: verbose})); err != nil {
			return exitError, err
		}
		found += report.Count()
		if !report.Read() {
			// A file nothing read is not a file with nothing wrong with it.
			// Reporting it as one is the worst answer available, so it is an
			// error status even though there are no findings to show.
			return exitError, fmt.Errorf("%s was not read: %s", name, whyNotRead(report))
		}
	}
	if found > 0 {
		return exitDivergence, nil
	}
	return exitClean, nil
}

// whyNotRead puts the reason a file produced no report into one clause.
func whyNotRead(r domain.Report) string {
	switch {
	case r.TooLarge:
		return fmt.Sprintf("it is %d bytes and the limit is %d", r.SizeBytes, r.LimitBytes)
	case r.TooManyRows:
		return fmt.Sprintf("it carries more than the %d rows one run covers", r.RowLimit)
	case r.Unreadable:
		return r.UnreadableReason
	}
	return "no reason was recorded, which is itself a defect"
}

// serve runs the HTTP API and the browser interface until the context is
// cancelled.
func serve(ctx context.Context, db *store.SQLite, addr string) error {
	web, err := webHandler()
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewServer(db, api.WithLogger(slog.Default()), api.WithWebUI(web)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	}
}

// checkSQLiteVersion refuses to run against a library whose SQL this app's files
// are not valid against. It is checked at start rather than assumed, because the
// failure it prevents would otherwise arrive as an unreadable parse error in the
// middle of a seed file.
func checkSQLiteVersion(version string) error {
	got, err := parseSQLiteVersion(version)
	if err != nil {
		return err
	}
	for i := range got {
		if got[i] > minSQLiteVersion[i] {
			return nil
		}
		if got[i] < minSQLiteVersion[i] {
			return fmt.Errorf("this build carries SQLite %s, and the SQL in db/ needs %d.%d.%d or newer",
				version, minSQLiteVersion[0], minSQLiteVersion[1], minSQLiteVersion[2])
		}
	}
	return nil
}

func parseSQLiteVersion(version string) ([3]int, error) {
	var out [3]int
	parts := strings.SplitN(strings.TrimSpace(version), ".", 3)
	if len(parts) != 3 {
		return out, fmt.Errorf("cannot read the SQLite version %q", version)
	}
	for i, p := range parts {
		var n int
		if _, err := fmt.Sscanf(p, "%d", &n); err != nil {
			return out, fmt.Errorf("cannot read the SQLite version %q: %w", version, err)
		}
		out[i] = n
	}
	return out, nil
}

// defaultDBPath is where the database lives when nobody says otherwise: a
// directory named after this program under the user's own config directory,
// which is ~/Library/Application Support on macOS and $XDG_CONFIG_HOME (or
// ~/.config) on Linux.
//
// The name comes from the main module's path rather than from a string typed in
// here, so a copy of this template carries its own name without anyone having to
// remember to change it.
func defaultDBPath() string {
	name := moduleName()
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		// No config directory to speak of: fall back to the working directory
		// rather than inventing an absolute path somewhere the user cannot see.
		return name + ".db"
	}
	return filepath.Join(dir, name, name+".db")
}

// moduleName is the last element of the main module's path, or "crossread" if
// the binary carries no build information.
func moduleName() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Path == "" {
		return "crossread"
	}
	parts := strings.Split(info.Main.Path, "/")
	last := parts[len(parts)-1]
	if last == "" {
		return "crossread"
	}
	return last
}

// webHandler serves the embedded browser interface. A path that names no file
// falls back to index.html, so a deep link into the interface loads it rather
// than returning a 404.
func webHandler() (http.Handler, error) {
	assets, err := fs.Sub(webAssets, webAssetsDir)
	if err != nil {
		return nil, fmt.Errorf("read the embedded web build: %w", err)
	}
	files := http.FileServerFS(assets)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		if _, err := fs.Stat(assets, name); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	}), nil
}
