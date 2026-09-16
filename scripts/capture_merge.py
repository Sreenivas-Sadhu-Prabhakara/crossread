"""Compare what the engines made of each case and write the golden files.

A fixture is a record of AGREEMENT. Where two engines disagree about what a cell
reads as, this script stops and prints both answers rather than writing a file
that would prove nothing.

What "agree" means is stated per field, because the two are not the same claim:

  * ok      the two engines must agree exactly on whether the cell can be read
            at all.
  * value   the two engines must agree on the NUMBER. They are allowed to spell
            it differently -- python writes 9007199254740992.0 where Go writes
            9.007199254740992e+15 -- so the comparison is on the exact decimal
            value of each numeral, never on the text.
  * out     is this build's own spelling. The fixture pins it so it cannot drift
            silently, and `cross` beside it is the other engine's own spelling
            of the same number, which is the part that is independent.
"""

import json
import os
import re
import sys
from decimal import Decimal, InvalidOperation

OUT = sys.argv[1]
DEC_RE = re.compile(r"^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$")


def same_number(a, b):
    if a == b:
        return True
    if not DEC_RE.match(a or "") or not DEC_RE.match(b or ""):
        return False
    try:
        return Decimal(a) == Decimal(b)
    except InvalidOperation:
        return False


def die(message):
    sys.stderr.write("capture_merge.py: " + message + "\n")
    sys.exit(1)


mine = json.load(open(os.path.join(OUT, ".mine.json"), encoding="utf-8"))
py = json.load(open(os.path.join(OUT, ".python.json"), encoding="utf-8"))
lite = json.load(open(os.path.join(OUT, ".sqlite.json"), encoding="utf-8"))

go_version = os.environ["GO_VERSION"]
py_version = os.environ["PY_VERSION"]
sqlite_version = os.environ["SQLITE_VERSION"]

RULES = {
    "int64": "read the cell as a signed 64-bit whole number, and read nothing at all from a cell that is not one or does not fit",
    "ieee754": "read the cell as an IEEE-754 binary64 number and write it back with the fewest digits that read back as the same value",
    "sig15": "read the cell as an IEEE-754 binary64 number, take the fewest digits that read back as the same value, and round those to fifteen significant decimal digits with a half going away from zero",
    "fixed_2dp": "read the cell as an exact decimal, round it to two places with ties going away from zero, and read nothing at all from a value needing more than sixteen digits to the left of the point",
}
CONSUMER = {"int64": "int64", "ieee754": "ieee754", "sig15": "sig15", "fixed_2dp": "numeric2"}

written = []

for regime, rows in sorted(mine["value"].items()):
    other = {r["in"]: r for r in py["value"][regime]}
    cases = []
    for r in rows:
        o = other.get(r["in"])
        if o is None:
            die("python3 did not read the case %r under %s" % (r["in"], regime))
        if o["ok"] != r["ok"]:
            die("the two engines disagree about whether %r can be read under %s: "
                "this build says %s, python3 says %s (%s / %s)"
                % (r["in"], regime, r["ok"], o["ok"], r.get("reason", ""), o["reason"]))
        if r["ok"] and not same_number(r["out"], o["out"]):
            die("the two engines disagree about %r under %s: this build reads %r, "
                "python3 reads %r" % (r["in"], regime, r["out"], o["out"]))
        cases.append({"in": r["in"], "out": r["out"], "ok": r["ok"],
                      "cross": o["out"], "reason": r.get("reason", "")})

    name = os.path.join(OUT, "fixture_%s.json" % CONSUMER[regime])
    with open(name, "w", encoding="utf-8") as fh:
        json.dump({
            "consumer": CONSUMER[regime],
            "valueRegime": regime,
            "rule": RULES[regime],
            "capturedBy": [go_version + " (this build)", py_version],
            "capturedHow": ("scripts/capture_fixtures.sh ran both engines over "
                            "backend/domain/testdata/cases.json and wrote down only what they agreed on; "
                            "`out` is this build's spelling and `cross` is python3's spelling of the same number"),
            "notCapturedFrom": ("no spreadsheet, hosted warehouse or database server was run: "
                                "none is on the machine this was captured on, and a reading nobody "
                                "ran is not recorded here under anybody's name"),
            "cases": cases,
        }, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    written.append((name, len(cases)))

for consumer, identity, order in (("ascii_ci", "ascii_fold", "ascii_fold"),
                                  ("bytes_exact", "exact", "bytes")):
    mine_eq = {(r["a"], r["b"]): r["same"] for r in mine["identity"][identity]}
    equalities = []
    for r in lite["identity"][identity]:
        key = (r["a"], r["b"])
        if key not in mine_eq:
            die("this build did not compare the pair %r under %s" % (key, identity))
        if mine_eq[key] != r["same"]:
            die("this build and sqlite3 disagree about whether %r and %r are one key "
                "under %s: %s against %s" % (r["a"], r["b"], identity, mine_eq[key], r["same"]))
        equalities.append({"a": r["a"], "b": r["b"], "same": r["same"]})

    if mine["order"][order] != lite["order"][order]:
        die("this build and sqlite3 order the keys differently under %s:\n  %r\n  %r"
            % (order, mine["order"][order], lite["order"][order]))

    name = os.path.join(OUT, "fixture_%s.json" % consumer)
    with open(name, "w", encoding="utf-8") as fh:
        json.dump({
            "consumer": consumer,
            "identityRegime": identity,
            "orderRegime": order,
            "rule": ("two cells are one key when SQLite's NOCASE collation calls them equal, "
                     "which folds A-Z to a-z and leaves every other byte alone"
                     if identity == "ascii_fold" else
                     "two cells are one key when their bytes are identical, and the order is the order of those bytes"),
            "capturedBy": [go_version + " (this build)", sqlite_version],
            "capturedHow": ("scripts/capture_fixtures.sh asked sqlite3 to compare every pair and to "
                            "ORDER BY the key list under the collation, and wrote down only what it "
                            "and this build agreed on"),
            "notCapturedFrom": ("no spreadsheet, hosted warehouse or ICU collation was run: none is on "
                                "the machine this was captured on"),
            "equalities": equalities,
            "order": lite["order"][order],
        }, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    written.append((name, len(equalities) + len(lite["order"][order])))

for name, n in written:
    sys.stdout.write("    %-52s %d case(s) both engines agreed on\n" % (name, n))
