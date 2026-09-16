import 'decimal.dart';
import 'models.dart';

/// How many significant decimal digits the fifteen-digit consumer keeps.
const int sig15Digits = 15;

/// How many decimal places the fixed-point consumer keeps, and how many digits
/// it allows to the left of the point.
const int scaleFixed2 = 2;
const int maxFixed2IntegerDigits = 16;

/// The largest and smallest a signed 64-bit whole number can be.
///
/// They are [BigInt]s because in a browser Dart's `int` is a JavaScript number,
/// which cannot hold either of them. An app about identifiers too long for a
/// double cannot itself lose them.
final BigInt int64Max = BigInt.parse('9223372036854775807');
final BigInt int64Min = BigInt.parse('-9223372036854775808');

final RegExp _wholeNumber = RegExp(r'^[+-]?[0-9]+$');

/// Reads one cell under one value regime.
///
/// This is a port of backend/domain/regime.go. Every rule is stated in digits
/// rather than in a formatting verb, which is what lets the two
/// implementations agree; app/test/data/seed_parity_test.dart holds them
/// together against the sample files that ship.
Reading readCell(String regime, String text) {
  final trimmed = text.trim();
  final exact = parseDecimal(trimmed);

  switch (regime) {
    case ValueRegime.text:
      return Reading(text: text, canonical: text, ok: true, exact: exact);

    case ValueRegime.int64:
      if (trimmed.isEmpty) {
        return Reading(
            text: text,
            reason: 'the cell is empty, and a whole-number column has nothing '
                'to put in it',
            exact: exact);
      }
      if (!_wholeNumber.hasMatch(trimmed)) {
        return Reading(text: text, reason: 'not a whole number', exact: exact);
      }
      final value = BigInt.parse(trimmed);
      if (value > int64Max || value < int64Min) {
        return Reading(
            text: text,
            reason: 'outside the range of a 64-bit whole number',
            exact: exact);
      }
      final canonical = value.toString();
      return Reading(
        text: text,
        canonical: canonical,
        ok: true,
        numeric: true,
        exact: exact,
        canon: parseDecimal(canonical),
      );

    case ValueRegime.ieee754:
    case ValueRegime.sig15:
      if (trimmed.isEmpty) {
        return Reading(
            text: text,
            reason: 'the cell is empty, and a number column has nothing to put in it',
            exact: exact);
      }
      if (exact == null) {
        // Refused here rather than handed to the standard parser, which also
        // accepts "Infinity" and "NaN" -- two spellings no delimited file
        // means, and each one would otherwise join a column total.
        return Reading(text: text, reason: 'not a decimal numeral');
      }
      final value = double.tryParse(trimmed);
      if (value == null || value.isInfinite || value.isNaN) {
        return Reading(
            text: text,
            reason: 'outside the range of a 64-bit floating-point number',
            exact: exact);
      }
      var shortest = parseDecimal(shortestForm(value));
      if (shortest == null) {
        return Reading(
            text: text,
            reason: 'the value could not be written back out as a numeral',
            exact: exact);
      }
      if (regime == ValueRegime.sig15) {
        shortest = shortest.roundToSignificant(sig15Digits);
      }
      return Reading(
        text: text,
        canonical: shortest.text(),
        ok: true,
        numeric: true,
        exact: exact,
        canon: shortest,
      );

    case ValueRegime.fixed2:
      if (trimmed.isEmpty) {
        return Reading(
            text: text,
            reason: 'the cell is empty, and a fixed-point column has nothing to put in it',
            exact: exact);
      }
      if (exact == null) {
        return Reading(text: text, reason: 'not a decimal numeral');
      }
      if (exact.magnitude > maxFixed2IntegerDigits) {
        return Reading(
            text: text,
            reason: 'more than 16 digits to the left of the point, which does not fit',
            exact: exact);
      }
      final units = exact.roundToScale(scaleFixed2);
      if (units == null) {
        return Reading(
            text: text,
            reason: 'too large for a fixed-point column of this width',
            exact: exact);
      }
      final canonical = formatUnits(units, scaleFixed2);
      return Reading(
        text: text,
        canonical: canonical,
        ok: true,
        numeric: true,
        exact: exact,
        canon: parseDecimal(canonical),
      );

    case ValueRegime.none:
      return Reading(
          text: text,
          reason: 'this build carries no engine for that reading rule',
          exact: exact);
  }
  return Reading(text: text, reason: 'unknown reading rule "$regime"', exact: exact);
}

/// The fewest digits that read back as the same binary64 value.
///
/// Dart's own `toString` already produces that shortest form, and the shape it
/// prints it in -- "42.0", "1e+18" -- is Dart's, not this app's. The digits are
/// what matter and they are the same digits every binary64 implementation
/// produces; the shape is normalised away by reading the result back as a
/// numeral.
String shortestForm(double value) => value.toString();

/// The key this reading counts as under one identity rule, or null when the
/// consumer could not read the cell at all.
///
/// A row whose key cannot be read does not arrive at that consumer and is
/// counted as refused, not as a key of its own: putting it in the key set would
/// make the distinct count look right while the rows were being dropped.
String? identityOf(String rule, Reading reading) {
  switch (rule) {
    case IdentityRegime.exact:
      return reading.text;
    case IdentityRegime.asciiFold:
      return asciiFold(reading.text);
    case IdentityRegime.value:
      return reading.ok ? reading.canonical : null;
  }
  return null;
}

/// Orders two readings under one ordering rule.
///
/// Every rule here is TOTAL: where the rule itself would call two keys equal,
/// the raw bytes break the tie. A page walk over an order with ties is a page
/// walk whose answer depends on which row the database happened to return
/// first.
int compareKeys(String rule, Reading a, Reading b) {
  switch (rule) {
    case OrderRegime.bytes:
      return compareBytes(a.text, b.text);
    case OrderRegime.asciiFold:
      final folded = compareBytes(asciiFold(a.text), asciiFold(b.text));
      if (folded != 0) return folded;
      return compareBytes(a.text, b.text);
    case OrderRegime.value:
      // A cell the consumer could not read sorts after every cell it could. It
      // is not smallest and it is not largest: it is not in the ordering at
      // all, and the end is the one placement that does not pretend otherwise.
      if (a.ok != b.ok) return a.ok ? _before : _after;
      final ac = a.canon, bc = b.canon;
      if (ac != null && bc != null) {
        final byValue = ac.compareTo(bc);
        if (byValue != 0) return byValue;
      } else {
        final byText = compareBytes(a.canonical, b.canonical);
        if (byText != 0) return byText;
      }
      return compareBytes(a.text, b.text);
  }
  return compareBytes(a.text, b.text);
}

/// Compares two strings by their UTF-8 bytes, which is what a byte-exact
/// collation does.
///
/// Dart's own `compareTo` compares UTF-16 code units, and the two orders differ
/// above the basic plane: a character written as a surrogate pair sorts before
/// one at U+E000 in UTF-16 and after it in UTF-8. The database this app talks
/// to stores UTF-8, so UTF-8 is the order that is true of the file.
int compareBytes(String a, String b) {
  final x = _utf8(a);
  final y = _utf8(b);
  final n = x.length < y.length ? x.length : y.length;
  for (var i = 0; i < n; i++) {
    if (x[i] != y[i]) return x[i] < y[i] ? _before : _after;
  }
  if (x.length == y.length) return 0;
  return x.length < y.length ? _before : _after;
}

/// What a comparison returns for "this one first" and "the other one first",
/// named rather than written as bare literals for the reason given in
/// decimal.dart.
const int _before = -1;
const int _after = 1;

List<int> _utf8(String s) {
  final out = <int>[];
  for (final rune in s.runes) {
    if (rune < 0x80) {
      out.add(rune);
    } else if (rune < 0x800) {
      out.add(0xC0 | (rune >> 6));
      out.add(0x80 | (rune & 0x3F));
    } else if (rune < 0x10000) {
      out.add(0xE0 | (rune >> 12));
      out.add(0x80 | ((rune >> 6) & 0x3F));
      out.add(0x80 | (rune & 0x3F));
    } else {
      out.add(0xF0 | (rune >> 18));
      out.add(0x80 | ((rune >> 12) & 0x3F));
      out.add(0x80 | ((rune >> 6) & 0x3F));
      out.add(0x80 | (rune & 0x3F));
    }
  }
  return out;
}

/// Folds A-Z to a-z and leaves every other byte exactly as it is.
///
/// ASCII and nothing more, on purpose. It is what SQLite's NOCASE collation
/// does, and the limit is the interesting part: under this rule "STRASSE" and
/// "strasse" are one key while "ÄPFEL" and "äpfel" are two.
String asciiFold(String s) {
  var hasUpper = false;
  for (var i = 0; i < s.length; i++) {
    final c = s.codeUnitAt(i);
    if (c >= 0x41 && c <= 0x5A) {
      hasUpper = true;
      break;
    }
  }
  if (!hasUpper) return s;
  final out = StringBuffer();
  for (var i = 0; i < s.length; i++) {
    final c = s.codeUnitAt(i);
    out.writeCharCode(c >= 0x41 && c <= 0x5A ? c + 0x20 : c);
  }
  return out.toString();
}

/// Puts plain key texts in the order one rule gives them.
List<String> sortKeysUnder(String rule, List<String> keys) {
  final readings = [for (final k in keys) readCell(ValueRegime.text, k)];
  final index = [for (var i = 0; i < keys.length; i++) i];
  index.sort((a, b) {
    final c = compareKeys(rule, readings[a], readings[b]);
    return c != 0 ? c : a.compareTo(b);
  });
  return [for (final i in index) keys[i]];
}
