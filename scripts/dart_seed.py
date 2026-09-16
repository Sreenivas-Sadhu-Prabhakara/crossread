"""Write app/lib/data/reference_seed.dart from db/seed/reference.sql.

The browser demonstration has no service behind it, so it ships its own copy of
the corpus. A copy that has drifted from the SQL is a page saying something
about a file that the product does not say, so the copy is generated rather
than typed, and app/test/data/seed_parity_test.dart reads the SQL again at test
time and holds the generated file to it.

Usage: python3 scripts/dart_seed.py
"""

import re
import sys

SQL = "db/seed/reference.sql"
OUT = "app/lib/data/reference_seed.dart"


def strip_comments(sql):
    """Removes `--` comments that are not inside a string."""
    out, i, n = [], 0, len(sql)
    while i < n:
        c = sql[i]
        if c == "'":
            j = i + 1
            while j < n:
                if sql[j] == "'":
                    if j + 1 < n and sql[j + 1] == "'":
                        j += 2
                        continue
                    break
                j += 1
            out.append(sql[i:j + 1])
            i = j + 1
        elif c == "-" and i + 1 < n and sql[i + 1] == "-":
            j = sql.find("\n", i)
            i = n if j == -1 else j
        else:
            out.append(c)
            i += 1
    return "".join(out)


def statements(sql):
    out, buf, i, n = [], [], 0, len(sql)
    while i < n:
        if sql[i] == "'":
            j = i + 1
            while j < n:
                if sql[j] == "'":
                    if j + 1 < n and sql[j + 1] == "'":
                        j += 2
                        continue
                    break
                j += 1
            buf.append(sql[i:j + 1])
            i = j + 1
            continue
        if sql[i] == ";":
            out.append("".join(buf))
            buf = []
            i += 1
            continue
        buf.append(sql[i])
        i += 1
    return [s for s in out if s.strip()]


def strings_of(statement):
    out, i, n = [], 0, len(statement)
    while i < n:
        if statement[i] == "'":
            j, buf = i + 1, []
            while j < n:
                if statement[j] == "'":
                    if j + 1 < n and statement[j + 1] == "'":
                        buf.append("'")
                        j += 2
                        continue
                    break
                buf.append(statement[j])
                j += 1
            out.append("".join(buf))
            i = j + 1
            continue
        i += 1
    return out


def dart(s):
    return "'" + (s.replace("\\", "\\\\").replace("'", "\\'")
                  .replace("$", "\\$")) + "'"


def main():
    sql = strip_comments(open(SQL, encoding="utf-8").read())
    consumers, rules, settings = [], [], []
    for statement in statements(sql):
        values = strings_of(statement)
        if "INSERT INTO consumer" in statement:
            consumers.append(values[:8])
        elif "INSERT INTO divergence_rule" in statement:
            tier = re.search(r"',\s*(\d+),", statement)
            rules.append((values[0], values[1], int(tier.group(1)),
                          values[2], values[3]))
        elif "INSERT INTO read_setting" in statement:
            value = re.search(r"',\s*(\d+),\s*'seed'", statement)
            settings.append((values[0], values[1], values[2],
                             int(value.group(1))))

    if not consumers or not rules or not settings:
        sys.stderr.write("dart_seed.py: nothing was read out of %s\n" % SQL)
        return 1

    out = ["""import '../domain/models.dart';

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
const List<Consumer> referenceConsumers = ["""]
    for c in consumers:
        out.append("  Consumer(")
        out.append("    code: %s," % dart(c[0]))
        out.append("    label: %s," % dart(c[1]))
        out.append("    valueRegime: %s," % dart(c[2]))
        out.append("    identityRegime: %s," % dart(c[3]))
        out.append("    orderRegime: %s," % dart(c[4]))
        out.append("    fixtureId: %s," % dart(c[5]))
        out.append("    capturedBy: %s," % dart(c[6]))
        out.append("    basis: %s," % dart(c[7]))
        out.append("  ),")
    out.append("];")
    out.append("")
    out.append("/// The divergence corpus: one row per thing this app is willing to say.")
    out.append("const List<Rule> referenceRules = [")
    for r in rules:
        out.append("  Rule(")
        out.append("    code: %s," % dart(r[0]))
        out.append("    title: %s," % dart(r[1]))
        out.append("    tier: Tier(%d)," % r[2])
        out.append("    meaning: %s," % dart(r[3]))
        out.append("    leavesOpen: %s," % dart(r[4]))
        out.append("  ),")
    out.append("];")
    out.append("")
    out.append("/// The operational settings: six round numbers, drawn from nothing.")
    out.append("const List<Setting> referenceSettings = [")
    for s in settings:
        out.append("  Setting(key: %s, label: %s, unit: %s, valueInt: %d),"
                   % (dart(s[0]), dart(s[1]), dart(s[2]), s[3]))
    out.append("];")

    with open(OUT, "w", encoding="utf-8") as fh:
        fh.write("\n".join(out) + "\n")
    sys.stdout.write("    %s: %d consumers, %d rules, %d settings\n"
                     % (OUT, len(consumers), len(rules), len(settings)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
