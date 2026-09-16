#!/usr/bin/env bash
#
# capture_fixtures.sh — produce the golden files that stand behind the shipped
# consumers.
#
# A consumer in db/seed/reference.sql names a reading rule. Naming a rule is
# cheap; this script is what makes the name mean something. For every consumer
# it runs the rule through a SECOND, independent engine that is already on this
# machine, compares the two answers, and writes a file recording what they
# agreed on. backend/domain/fixtures_test.go replays every one of those files on
# every test run.
#
# The engines, and what each one stands in for:
#
#   python3      binary64 floating point, exact decimal arithmetic, and the
#                fifteen-significant-digit rule. Its float is the same IEEE-754
#                binary64, its repr is the shortest round-tripping form and its
#                %.15g is the fifteen-digit form, all implemented by different
#                code from Go's.
#   sqlite3      the ASCII-only case-insensitive collation (NOCASE) and the
#                byte-exact one (BINARY), as a real database actually applies
#                them, not as this app imagines them.
#
# What it does NOT do, and what the app therefore never claims: it does not run
# anything through a spreadsheet, a hosted warehouse or a Postgres server. None
# of those is on this machine, and a fixture nobody captured is a guess with a
# product's name on it. A consumer with no file here is UNVERIFIED in the
# interface and is left out of the headline rollup.
#
# Usage: scripts/capture_fixtures.sh
#
# It rewrites backend/domain/testdata/*.json and prints what each engine said.
# A disagreement between two engines aborts the run rather than being written
# down: the file is a record of agreement, and a file recording a disagreement
# would be a fixture proving nothing.

set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
OUT="backend/domain/testdata"
mkdir -p "$OUT"

command -v python3 >/dev/null || { echo "capture_fixtures.sh: python3 is needed" >&2; exit 2; }
command -v sqlite3 >/dev/null || { echo "capture_fixtures.sh: sqlite3 is needed" >&2; exit 2; }

GO_VERSION=$(go version | awk '{print $3}')
PY_VERSION=$(python3 -c 'import sys; print("python3 %d.%d.%d" % sys.version_info[:3])')
SQLITE_VERSION="sqlite3 $(sqlite3 -version | awk '{print $1}')"

echo "==> engines: $GO_VERSION, $PY_VERSION, $SQLITE_VERSION"

echo "==> reading every case with this build's own engine"
go run ./backend/cmd/capture > "$OUT/.mine.json"

echo "==> reading the same cases with python3"
python3 scripts/capture_python.py > "$OUT/.python.json"

echo "==> reading the collation cases with sqlite3"
python3 scripts/capture_sqlite.py > "$OUT/.sqlite.json"

echo "==> comparing, and writing the golden files"
GO_VERSION="$GO_VERSION" PY_VERSION="$PY_VERSION" SQLITE_VERSION="$SQLITE_VERSION" \
  python3 scripts/capture_merge.py "$OUT"

rm -f "$OUT/.mine.json" "$OUT/.python.json" "$OUT/.sqlite.json"
ls -1 "$OUT"
