"""Read every case in backend/domain/testdata/cases.json the way python3 does.

This is the independent engine behind the four numeric consumers. Each rule
below is implemented from the words in db/seed/reference.sql, not from the Go
code, because a second implementation that read the first one would prove
nothing.

It prints JSON and decides nothing; scripts/capture_merge.py does the
comparing.
"""

import json
import math
import re
import sys
from decimal import Decimal, InvalidOperation, ROUND_HALF_UP, localcontext

CASES = "backend/domain/testdata/cases.json"

INT_RE = re.compile(r"^[+-]?[0-9]+$")
# A decimal numeral and nothing else: no hexadecimal float, no "Inf", no "NaN".
DEC_RE = re.compile(r"^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$")

INT64_MIN = -(2 ** 63)
INT64_MAX = 2 ** 63 - 1


def read_int64(text):
    s = text.strip()
    if s == "":
        return None, "the cell is empty"
    if not INT_RE.match(s):
        return None, "not a whole number"
    n = int(s)
    if n < INT64_MIN or n > INT64_MAX:
        return None, "outside the range of a 64-bit whole number"
    return str(n), None


def read_float(text):
    s = text.strip()
    if s == "":
        return None, "the cell is empty"
    if not DEC_RE.match(s):
        return None, "not a decimal numeral"
    value = float(s)
    if math.isinf(value) or math.isnan(value):
        return None, "outside the range of a 64-bit floating-point number"
    return value, None


def read_ieee754(text):
    value, why = read_float(text)
    if why is not None:
        return None, why
    # repr is the shortest string that reads back as the same binary64 value.
    # It is written out as a plain numeral so that the comparison is about the
    # number rather than about which exponent shape each language prefers.
    return plain(Decimal(repr(value))), None


def read_sig15(text):
    """Fifteen significant digits, rounded from the shortest round-tripping
    form, with a half going away from zero.

    The rule is stated in digits rather than as "%.15g" on purpose: a rule
    written as a formatting verb means whatever each language's formatter means
    by it, and this app is implemented twice, in two languages. Both
    implementations round the same digits the same way.
    """
    value, why = read_float(text)
    if why is not None:
        return None, why
    with localcontext() as ctx:
        ctx.prec = 60
        shortest = Decimal(repr(value))
        digits = len(shortest.as_tuple().digits)
        if digits <= 15:
            return plain(shortest), None
        quantum = Decimal(1).scaleb(shortest.adjusted() - 14)
        return plain(shortest.quantize(quantum, rounding=ROUND_HALF_UP)), None


def plain(d):
    """A Decimal as a plain numeral with no exponent and no trailing zeros."""
    d = d.normalize()
    sign, digits, exponent = d.as_tuple()
    if not any(digits):
        return "0"
    text = "".join(str(x) for x in digits)
    if exponent >= 0:
        out = text + "0" * exponent
    elif -exponent < len(text):
        out = text[:exponent] + "." + text[exponent:]
    else:
        out = "0." + "0" * (-exponent - len(text)) + text
    return ("-" if sign else "") + out


def read_fixed2(text):
    s = text.strip()
    if s == "":
        return None, "the cell is empty"
    if not DEC_RE.match(s):
        return None, "not a decimal numeral"
    with localcontext() as ctx:
        ctx.prec = 200
        try:
            d = Decimal(s)
        except InvalidOperation:
            return None, "not a decimal numeral"
        if abs(d) >= Decimal(10) ** 16:
            return None, "more than 16 digits to the left of the point"
        # Ties go away from zero, which is what a fixed-point column does and
        # what a binary floating-point sum does not.
        return str(d.quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)), None


READERS = {
    "int64": read_int64,
    "ieee754": read_ieee754,
    "sig15": read_sig15,
    "fixed_2dp": read_fixed2,
}


def main():
    cases = json.load(open(CASES, encoding="utf-8"))
    out = {"value": {}}
    for regime, inputs in cases["value"].items():
        reader = READERS[regime]
        rows = []
        for text in inputs:
            value, why = reader(text)
            rows.append({"in": text, "out": value or "", "ok": why is None,
                         "reason": why or ""})
        out["value"][regime] = rows
    json.dump(out, sys.stdout, indent=2, ensure_ascii=False)
    sys.stdout.write("\n")


if __name__ == "__main__":
    main()
