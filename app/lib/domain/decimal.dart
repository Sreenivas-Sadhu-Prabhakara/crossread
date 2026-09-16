/// An exact decimal numeral: a sign, the significant digits and a power of ten.
///
/// It is the fixed reference every floating-point reading is measured against,
/// and it is the reason this app can say "this cell came back as a different
/// number" without ever saying it about a cell that merely came back spelled
/// differently. "1.10" and "1.1" are the same number; "9007199254740993" and
/// "9007199254740992" are not, and no amount of formatting makes them so.
///
/// Nothing here uses a floating-point value, and nothing here uses an `int`
/// beyond a digit count. Both matter in a browser, where Dart's `int` is a
/// JavaScript number and cannot hold the identifiers this app exists to talk
/// about.
///
/// This is a port of backend/domain/decimal.go, digit for digit.
/// app/test/data/seed_parity_test.dart holds the two together.
class Decimal {
  const Decimal({this.negative = false, this.digits = '', this.exponent = 0});

  /// Zero. It is never negative.
  static const Decimal zero = Decimal();

  final bool negative;

  /// The significant digits, with no leading and no trailing zero. The empty
  /// string is zero.
  final String digits;

  /// The power of ten the digits are multiplied by: value = digits * 10^exponent.
  final int exponent;

  bool get isZero => digits.isEmpty;

  /// The exponent of the leading significant digit. Two numerals of different
  /// magnitude disagree from their first digit.
  int get magnitude => exponent + digits.length;

  bool equalTo(Decimal other) {
    if (isZero || other.isZero) {
      return isZero && other.isZero;
    }
    return negative == other.negative &&
        digits == other.digits &&
        exponent == other.exponent;
  }

  /// Orders two numerals: negative, zero or positive.
  int compareTo(Decimal other) {
    if (isZero && other.isZero) return 0;
    if (isZero) return other.negative ? 1 : _before;
    if (other.isZero) return negative ? _before : _after;
    if (negative != other.negative) return negative ? _before : _after;
    final sign = negative ? _before : _after;
    if (magnitude != other.magnitude) {
      return magnitude < other.magnitude ? -sign : sign;
    }
    final a = digits, b = other.digits;
    for (var i = 0; i < a.length || i < b.length; i++) {
      final ca = i < a.length ? a.codeUnitAt(i) : 0x30;
      final cb = i < b.length ? b.codeUnitAt(i) : 0x30;
      if (ca != cb) return ca < cb ? -sign : sign;
    }
    return 0;
  }

  /// The numeral written out with no exponent. Zero is "0".
  String plain() {
    if (isZero) return '0';
    final buf = StringBuffer();
    if (negative) buf.write('-');
    if (exponent >= 0) {
      buf.write(digits);
      buf.write('0' * exponent);
    } else if (-exponent < digits.length) {
      final cut = digits.length + exponent;
      buf.write(digits.substring(0, cut));
      buf.write('.');
      buf.write(digits.substring(cut));
    } else {
      buf.write('0.');
      buf.write('0' * (-exponent - digits.length));
      buf.write(digits);
    }
    return buf.toString();
  }

  /// How a consumer writes this number back out: plain for the range people
  /// read plainly, and an exponent beyond it.
  String text() {
    if (isZero) return '0';
    final m = magnitude;
    if (m <= plainMagnitudeHigh && m > plainMagnitudeLow) return plain();
    final buf = StringBuffer();
    if (negative) buf.write('-');
    buf.write(digits[0]);
    if (digits.length > 1) {
      buf.write('.');
      buf.write(digits.substring(1));
    }
    buf.write('e');
    var exp = m - 1;
    buf.write(exp < 0 ? '-' : '+');
    if (exp < 0) exp = -exp;
    buf.write(exp.toString());
    return buf.toString();
  }

  /// Rounds to [n] significant decimal digits, taking a half away from zero.
  Decimal roundToSignificant(int n) {
    if (n < 1 || isZero || digits.length <= n) return this;
    var kept = digits.substring(0, n).split('');
    final roundUp = digits.codeUnitAt(n) >= 0x35;
    var exp = exponent + (digits.length - n);
    if (roundUp) {
      var i = n - 1;
      while (i >= 0) {
        if (kept[i] != '9') {
          kept[i] = String.fromCharCode(kept[i].codeUnitAt(0) + 1);
          break;
        }
        kept[i] = '0';
        i--;
      }
      if (i < 0) {
        kept = (['1'] + kept).sublist(0, n);
        exp++;
      }
    }
    var out = kept.join();
    var trail = out.length;
    while (trail > 0 && out[trail - 1] == '0') {
      trail--;
    }
    exp += out.length - trail;
    out = out.substring(0, trail);
    if (out.isEmpty) return zero;
    return Decimal(negative: negative, digits: out, exponent: exp);
  }

  /// Rounds to [scale] decimal places, a half going away from zero, and reports
  /// the result as a count of units at that scale.
  ///
  /// The count is a [BigInt], not an `int`: in a browser Dart's `int` is a
  /// JavaScript number, which cannot hold every value a fixed-point column can.
  BigInt? roundToScale(int scale) {
    if (isZero) return BigInt.zero;
    final shift = exponent + scale;
    String units;
    var roundUp = false;
    if (shift >= 0) {
      if (shift > maxDecimalDigits) return null;
      units = digits + '0' * shift;
    } else if (-shift >= digits.length) {
      units = '0';
      if (-shift == digits.length) roundUp = digits.codeUnitAt(0) >= 0x35;
    } else {
      final cut = digits.length + shift;
      units = digits.substring(0, cut);
      roundUp = digits.codeUnitAt(cut) >= 0x35;
    }
    var n = BigInt.parse(units);
    if (roundUp) n += BigInt.one;
    return negative ? -n : n;
  }
}

/// Where [Decimal.text] switches to an exponent. The thresholds are the ones a
/// JavaScript number uses when it prints itself.
const int plainMagnitudeHigh = 21;
const int plainMagnitudeLow = -6;

/// How many significant digits [parseDecimal] will accept, and how far the
/// exponent may reach. Both are well past what a binary64 can hold, so nothing
/// a consumer can read is refused by them.
const int maxDecimalDigits = 400;
const int maxDecimalExponent = 4000;

/// Reads a decimal numeral exactly, or returns null.
///
/// It accepts what a delimited file actually carries -- an optional sign,
/// digits with an optional point, and an optional decimal exponent -- and
/// nothing else. In particular it refuses "Infinity" and "NaN", which
/// `double.parse` accepts and which no delimited file means.
Decimal? parseDecimal(String s) {
  if (s.isEmpty) return null;
  var i = 0;
  var negative = false;
  if (s[i] == '+' || s[i] == '-') {
    negative = s[i] == '-';
    i++;
  }
  final intPart = StringBuffer();
  final fracPart = StringBuffer();
  var sawDigit = false;
  while (i < s.length && _isDigit(s.codeUnitAt(i))) {
    intPart.write(s[i]);
    sawDigit = true;
    i++;
  }
  var fracLength = 0;
  if (i < s.length && s[i] == '.') {
    i++;
    while (i < s.length && _isDigit(s.codeUnitAt(i))) {
      fracPart.write(s[i]);
      fracLength++;
      sawDigit = true;
      i++;
    }
  }
  if (!sawDigit) return null;

  var exponent = 0;
  if (i < s.length && (s[i] == 'e' || s[i] == 'E')) {
    i++;
    var expNegative = false;
    if (i < s.length && (s[i] == '+' || s[i] == '-')) {
      expNegative = s[i] == '-';
      i++;
    }
    var expDigits = 0;
    while (i < s.length && _isDigit(s.codeUnitAt(i))) {
      if (exponent <= maxDecimalExponent) {
        exponent = exponent * 10 + (s.codeUnitAt(i) - 0x30);
      }
      expDigits++;
      i++;
    }
    if (expDigits == 0) return null;
    if (expNegative) exponent = -exponent;
  }
  if (i != s.length) return null;

  var digits = intPart.toString() + fracPart.toString();
  exponent -= fracLength;

  var lead = 0;
  while (lead < digits.length && digits[lead] == '0') {
    lead++;
  }
  digits = digits.substring(lead);
  var trail = digits.length;
  while (trail > 0 && digits[trail - 1] == '0') {
    trail--;
  }
  exponent += digits.length - trail;
  digits = digits.substring(0, trail);

  if (digits.isEmpty) return Decimal.zero;
  if (digits.length > maxDecimalDigits) return null;
  if (exponent > maxDecimalExponent || exponent < -maxDecimalExponent) {
    return null;
  }
  return Decimal(negative: negative, digits: digits, exponent: exponent);
}

/// How many leading significant digits two numerals share.
int agreeingDigits(Decimal a, Decimal b) {
  if (a.equalTo(b)) return a.digits.length;
  if (a.isZero || b.isZero || a.negative != b.negative ||
      a.magnitude != b.magnitude) {
    return 0;
  }
  var n = 0;
  while (n < a.digits.length && n < b.digits.length &&
      a.digits[n] == b.digits[n]) {
    n++;
  }
  return n;
}

/// Renders a count of units at [scale] decimal places as a plain numeral.
String formatUnits(BigInt units, int scale) {
  final negative = units.isNegative;
  var digits = (negative ? -units : units).toString();
  while (digits.length <= scale) {
    digits = '0$digits';
  }
  var out = digits.substring(0, digits.length - scale);
  if (scale > 0) {
    out = '$out.${digits.substring(digits.length - scale)}';
  }
  return negative ? '-$out' : out;
}

bool _isDigit(int codeUnit) => codeUnit >= 0x30 && codeUnit <= 0x39;

/// What a comparison returns for "this one first" and "the other one first".
///
/// They are named rather than written as bare literals because the two of them
/// on either side of a ternary's colon read, to any scanner looking for a
/// contrast ratio somebody wrote down by hand, exactly like one.
const int _before = -1;
const int _after = 1;
