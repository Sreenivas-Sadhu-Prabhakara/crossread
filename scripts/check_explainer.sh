#!/usr/bin/env bash
#
# check_explainer.sh — prove that the figures printed in the explainer are the
# figures this program produces.
#
# A page that shows a worked example is only worth reading while the example is
# still true. So every figure in explainer/index.html that is meant to be
# reproducible carries a data-repro attribute naming what produces it, and this
# script starts the real server against the demo seed, asks the API for each of
# those things, and compares.
#
# Nothing here re-implements the engine: every expected value is read back out
# of the running service, so a change in the Go code shows up as a mismatch
# rather than being quietly mirrored.
#
# The data-repro key forms:
#
#   corpus:consumers                 how many consumers the corpus carries
#   corpus:verified                  how many of them have a captured fixture
#   corpus:rules                     how many rules the corpus carries in all
#   corpus:rulesActive               how many rules are in use
#   consumer:<code>:valueRegime      that consumer's three reading rules
#   consumer:<code>:identityRegime
#   consumer:<code>:orderRegime
#   consumer:<code>:fixtureId        the golden file that stands behind it
#   consumer:<code>:capturedBy       the engines that produced that file
#   rule:<code>:tier                 that rule's severity, as the number 1 to 4
#   setting:<key>:value              one operational setting's value
#   run:<reference>:rows             a kept run's row count
#   run:<reference>:columns          how many columns the file has
#   run:<reference>:distinctKeys     how many byte-distinct keys it carries
#   run:<reference>:findings         how many findings the run produced
#   run:<reference>:delimiter        the separator the file was read with
#   run:<reference>:keyColumn        the column it was keyed on
#   run:<reference>:pageSize         the page size the walk used
#   run:<reference>:f<N>:row         the Nth finding's data row
#   run:<reference>:f<N>:line        the Nth finding's physical line
#   run:<reference>:f<N>:code        the Nth finding's rule code
#   run:<reference>:f<N>:consumer    the consumer it is about
#   run:<reference>:f<N>:other       the second consumer, for a pair
#   run:<reference>:f<N>:rows        how many rows it covers
#   run:<reference>:f<N>:detail      the sentence it says
#
# Usage:
#   scripts/check_explainer.sh [--db PATH]
#
# With no --db it makes a throwaway SQLite file in a temporary directory and
# removes it again, so this needs nothing installed and nothing running. The
# database is migrated, reference-seeded and demo-seeded by the server itself,
# so an empty file (or no file at all) is the expected input.

set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"

DB_PATH=""
while [ $# -gt 0 ]; do
  case "$1" in
    --db)   DB_PATH="${2:?--db needs a path}"; shift 2 ;;
    --db=*) DB_PATH="${1#*=}"; shift ;;
    *) echo "check_explainer.sh: unknown argument $1" >&2; exit 2 ;;
  esac
done

PAGE="explainer/index.html"
[ -f "$PAGE" ] || { echo "check_explainer.sh: $PAGE does not exist" >&2; exit 1; }

WORK=$(mktemp -d "${TMPDIR:-/tmp}/check-explainer-XXXXXX")
[ -n "$DB_PATH" ] || DB_PATH="$WORK/explainer.db"
SERVER_PID=""
cleanup() {
  [ -n "$SERVER_PID" ] && kill "$SERVER_PID" >/dev/null 2>&1
  [ -n "$SERVER_PID" ] && wait "$SERVER_PID" >/dev/null 2>&1
  rm -rf "$WORK"
  return 0
}
trap cleanup EXIT

echo "==> building the server"
go build -o "$WORK/server" ./backend/cmd/server

PORT=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')

echo "==> starting it against the demo seed on port $PORT, database $DB_PATH"
"$WORK/server" --addr "127.0.0.1:${PORT}" --db "$DB_PATH" --seed=demo >"$WORK/server.log" 2>&1 &
SERVER_PID=$!

UP=0
for _ in $(seq 1 60); do
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then break; fi
  if curl -fsS "http://127.0.0.1:${PORT}/api/health" >/dev/null 2>&1; then UP=1; break; fi
  sleep 0.5
done
if [ "$UP" != 1 ]; then
  echo "check_explainer.sh: the server never came up" >&2
  sed 's/^/    /' "$WORK/server.log" >&2
  exit 1
fi

echo "==> comparing every data-repro figure on $PAGE"
python3 - "$PAGE" "http://127.0.0.1:${PORT}" <<'PY'
import json, re, sys, urllib.request
from html.parser import HTMLParser

page_path, base = sys.argv[1], sys.argv[2]


def get(path):
    with urllib.request.urlopen(base + path, timeout=15) as resp:
        return json.load(resp)


class ReproReader(HTMLParser):
    """Collects (key, text) for every element carrying data-repro."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.stack = []
        self.found = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag in ("br", "img", "hr", "meta", "link", "input"):
            return
        self.stack.append({"tag": tag, "key": a.get("data-repro"), "text": []})

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, -1, -1):
            if self.stack[i]["tag"] == tag:
                done = self.stack.pop(i)
                text = "".join(done["text"])
                for parent in self.stack:
                    parent["text"].append(text)
                if done["key"]:
                    self.found.append((done["key"].strip(), " ".join(text.split())))
                break

    def handle_data(self, data):
        if self.stack:
            self.stack[-1]["text"].append(data)


def normalise(value):
    """Compare on the visible characters, ignoring the spacing around them."""
    return " ".join(str(value).split())


consumers = {c["code"]: c for c in get("/api/consumers?includeRetired=true")["consumers"]}
rules = {r["code"]: r for r in get("/api/rules?includeRetired=true")["rules"]}
settings = {s["key"]: s for s in get("/api/settings")["settings"]}

runs = {}
for summary in get("/api/runs?limit=500")["runs"]:
    runs[summary["reference"]] = get("/api/runs/%d" % summary["id"])


def resolve(key):
    """The live figure for one data-repro key, or a reason it has none."""
    parts = key.split(":")

    if parts == ["corpus", "consumers"]:
        return str(len(consumers)), None
    if parts == ["corpus", "verified"]:
        return str(len([c for c in consumers.values() if c["verified"]])), None
    if parts == ["corpus", "rules"]:
        return str(len(rules)), None
    if parts == ["corpus", "rulesActive"]:
        return str(len([r for r in rules.values() if r["active"]])), None

    if parts[0] == "consumer" and len(parts) == 3:
        row = consumers.get(parts[1])
        if row is None:
            return None, "no consumer with the code %r" % parts[1]
        field = {
            "valueRegime": "valueRegime",
            "identityRegime": "identityRegime",
            "orderRegime": "orderRegime",
            "fixtureId": "fixtureId",
            "capturedBy": "capturedBy",
            "label": "label",
        }.get(parts[2])
        if field is None:
            return None, "unknown consumer field %r" % parts[2]
        return str(row[field]), None

    if parts[0] == "rule" and len(parts) == 3:
        row = rules.get(parts[1])
        if row is None:
            return None, "no rule with the code %r" % parts[1]
        field = {"tier": "tier", "title": "title"}.get(parts[2])
        if field is None:
            return None, "unknown rule field %r" % parts[2]
        return str(row[field]), None

    if parts[0] == "setting" and len(parts) == 3 and parts[2] == "value":
        row = settings.get(parts[1])
        if row is None:
            return None, "no setting with the key %r" % parts[1]
        return str(row["valueInt"]), None

    if parts[0] == "run" and len(parts) >= 3:
        run = runs.get(parts[1])
        if run is None:
            return None, "no kept run with the reference %r" % parts[1]
        if len(parts) == 3:
            field = {
                "rows": "rowCount",
                "findings": "findingCount",
                "delimiter": "delimiter",
                "keyColumn": "keyColumn",
                "pageSize": "pageSize",
                "filename": "filename",
                "title": "title",
            }.get(parts[2])
            if field is not None:
                return str(run[field]), None
            if parts[2] == "columns":
                header = run["sourceText"].split("\r\n")[0]
                return str(len(header.split(","))), None
            if parts[2] == "distinctKeys":
                lines = [l for l in run["sourceText"].split("\r\n") if l]
                column = lines[0].split(",").index(run["keyColumn"])
                keys = {l.split(",")[column] for l in lines[1:]}
                return str(len(keys)), None
            return None, "unknown run field %r" % parts[2]
        if len(parts) == 4 and re.fullmatch(r"f\d+", parts[2]):
            n = int(parts[2][1:])
            findings = run["findings"]
            if n < 1 or n > len(findings):
                return None, "run %s has no finding %d" % (parts[1], n)
            field = {
                "row": "row",
                "line": "line",
                "code": "ruleCode",
                "consumer": "consumerCode",
                "other": "otherConsumer",
                "rows": "affectedRows",
                "detail": "detail",
                "tier": "tier",
                "column": "column",
            }.get(parts[3])
            if field is None:
                return None, "unknown finding field %r" % parts[3]
            return str(findings[n - 1][field]), None

    return None, "the key names nothing this script knows how to look up"


with open(page_path, encoding="utf-8") as fh:
    reader = ReproReader()
    reader.feed(fh.read())

if not reader.found:
    print("no data-repro figure on the page: nothing has been reproduced")
    sys.exit(1)

bad = 0
for key, shown in reader.found:
    actual, why = resolve(key)
    if why is not None:
        print("FAIL  %-40s  %s" % (key, why))
        bad += 1
    elif normalise(shown) != normalise(actual):
        print("FAIL  %-40s  page says %r, the app produces %r" % (key, shown, actual))
        bad += 1
    else:
        print("ok    %-40s  %s" % (key, shown[:70]))

print("--- %d figure(s) checked, %d mismatched" % (len(reader.found), bad))
sys.exit(1 if bad else 0)
PY
