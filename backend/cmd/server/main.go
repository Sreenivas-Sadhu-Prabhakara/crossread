// Command server runs the HTTP API and serves the browser interface built into
// the binary.
//
// On every start it applies any unapplied migrations, then applies the
// reference seed, and only then begins listening. A start that cannot migrate
// or seed exits non-zero rather than serving against a schema it is not sure
// of.
//
// The database is one SQLite file. There is nothing to install and nothing to
// start: point --db at a path, and if it does not exist yet it is created,
// migrated and seeded on the first run.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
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

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		addr     = flag.String("addr", "127.0.0.1:8080", "address to listen on; localhost by default")
		dbPath   = flag.String("db", defaultDBPath(), "path to the SQLite database file; it is created if it does not exist")
		seedMode = flag.String("seed", string(store.SeedNone), "which seeds to apply: none or demo")
	)
	flag.Parse()

	if strings.TrimSpace(*dbPath) == "" {
		return errors.New("no database: pass --db with a path to a SQLite file")
	}
	mode, err := store.ParseSeedMode(*seedMode)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	db, err := store.Open(startCtx, *dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	version, err := db.Version(startCtx)
	if err != nil {
		return err
	}
	slog.Info("database", "path", *dbPath, "engine", "sqlite", "version", version)
	if err := checkSQLiteVersion(version); err != nil {
		return err
	}

	applied, err := store.Migrate(startCtx, db.DB())
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if len(applied) > 0 {
		slog.Info("migrations applied", "versions", applied)
	}

	if err := store.Seed(startCtx, db.DB(), mode); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	if mode == store.SeedDemo {
		slog.Warn("sample data was applied; every job marked DEMO- is made up")
	}

	web, err := webHandler()
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.NewServer(db, api.WithLogger(slog.Default()), api.WithWebUI(web)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", *addr)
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

// checkSQLiteVersion refuses to run against a library whose SQL this app's
// files are not valid against. It is checked at start rather than assumed,
// because the failure it prevents would otherwise arrive as an unreadable parse
// error in the middle of a seed file.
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
// here, so a copy of this template carries its own name without anyone having
// to remember to change it.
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

// moduleName is the last element of the main module's path, or "server" if the
// binary carries no build information.
func moduleName() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Path == "" {
		return "server"
	}
	parts := strings.Split(info.Main.Path, "/")
	last := parts[len(parts)-1]
	if last == "" {
		return "server"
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
