"""Read the collation cases with the sqlite3 command-line shell.

SQLite is the engine behind the two text consumers: NOCASE is an ASCII-only
case-insensitive collation, and BINARY is byte-exact comparison. Both are what a
real database does, not what this app imagines it does, and the ASCII-only limit
is the interesting part -- it is why the shipped consumer's own words say ASCII
and nothing more.

It shells out to the sqlite3 binary on PATH rather than to python's built-in
module, so the version it reports is the one a reader can run themselves.
"""

import json
import os
import subprocess
import sys
import tempfile

CASES = "backend/domain/testdata/cases.json"


def sqlite(sql):
    with tempfile.TemporaryDirectory() as tmp:
        path = os.path.join(tmp, "capture.sql")
        with open(path, "w", encoding="utf-8") as fh:
            fh.write(sql)
        out = subprocess.run(
            ["sqlite3", "-batch", "-noheader", ":memory:"],
            stdin=open(path, encoding="utf-8"),
            capture_output=True, text=True, check=True)
        return out.stdout


def quote(s):
    return "'" + s.replace("'", "''") + "'"


def main():
    cases = json.load(open(CASES, encoding="utf-8"))
    out = {"identity": {}, "order": {}}

    for collation, name in (("NOCASE", "ascii_fold"), ("BINARY", "exact")):
        sql = "\n".join(
            "SELECT CASE WHEN %s = %s COLLATE %s THEN 1 ELSE 0 END;"
            % (quote(a), quote(b), collation)
            for a, b in cases["equality"])
        answers = sqlite(sql).splitlines()
        rows = []
        for (a, b), same in zip(cases["equality"], answers):
            rows.append({"a": a, "b": b, "same": same.strip() == "1"})
        out["identity"][name] = rows

    values = ", ".join("(%s)" % quote(k) for k in cases["order"])
    for collation, name in (("NOCASE", "ascii_fold"), ("BINARY", "bytes")):
        # The second sort key is the raw bytes, so the order is total and the
        # answer does not depend on which row the database happened to hold
        # first.
        sql = ("WITH k(v) AS (VALUES %s) SELECT v FROM k ORDER BY v COLLATE %s, v COLLATE BINARY;"
               % (values, collation))
        out["order"][name] = [line for line in sqlite(sql).splitlines()]

    json.dump(out, sys.stdout, indent=2, ensure_ascii=False)
    sys.stdout.write("\n")


if __name__ == "__main__":
    main()
