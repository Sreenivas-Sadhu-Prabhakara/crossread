/// Money and quantity rendering, ported from backend/domain/money.go.
///
/// Money is an integer count of paise. There is no `double` on a money-named
/// value anywhere in this directory: a rupee figure that has been through a
/// float is a figure that cannot be reconciled against a customer's bill.
library;

/// The fixed-point scale for quantities: quantities are carried as thousandths
/// of a unit, so 1.250 hours is 1250.
const int quantityScale = 1000;

/// Renders paise as rupees with Indian digit grouping, e.g. 544500 ->
/// `5,445.00` and 123456789 -> `12,34,567.89`. No currency symbol is added;
/// the caller decides whether to show one.
///
/// Byte-for-byte the same output as `domain.FormatINR`; the parity test in
/// test/domain/money_test.dart holds the two together.
String formatInr(int paise) {
  final negative = paise < 0;
  final value = negative ? -paise : paise;
  final rupees = value ~/ 100;
  final fraction = value % 100;

  final out = '${_groupIndian(rupees.toString())}'
      '.${fraction.toString().padLeft(2, '0')}';
  return negative ? '-$out' : out;
}

/// Renders a quantity in thousandths as a plain decimal with three places,
/// e.g. 2500 -> `2.500`. Ported from `domain.FormatQuantity`.
String formatQuantity(int milli) {
  final negative = milli < 0;
  final value = negative ? -milli : milli;
  final whole = value ~/ quantityScale;
  final fraction = value % quantityScale;

  final out = '$whole.${fraction.toString().padLeft(3, '0')}';
  return negative ? '-$out' : out;
}

/// Inserts separators into a non-negative integer string: the last three
/// digits, then groups of two.
String _groupIndian(String s) {
  if (s.length <= 3) {
    return s;
  }
  var head = s.substring(0, s.length - 3);
  final tail = s.substring(s.length - 3);

  final parts = <String>[];
  while (head.length > 2) {
    parts.insert(0, head.substring(head.length - 2));
    head = head.substring(0, head.length - 2);
  }
  if (head.isNotEmpty) {
    parts.insert(0, head);
  }
  return '${parts.join(',')},$tail';
}

/// Parses a rupee amount typed by a person into paise, or returns null if it is
/// not a number.
///
/// The parse is integer-only: the rupee part and the paise part are read as
/// separate whole numbers and combined. Nothing here goes through a `double`,
/// so `0.07` cannot arrive as 6.999999 paise.
///
/// Accepts an optional leading sign, digits, an optional decimal point and at
/// most two decimal places. `2,50,000.50` is accepted too: separators the app
/// itself prints are not a reason to refuse the number back.
int? parseRupeesToPaise(String input) => _parseFixedPoint(input, 2);

/// Parses a quantity typed by a person into thousandths, or returns null if it
/// is not a number. Integer-only, like [parseRupeesToPaise], with at most three
/// decimal places.
int? parseQuantityToMilli(String input) => _parseFixedPoint(input, 3);

/// Reads a decimal string into an integer scaled by 10^[places].
int? _parseFixedPoint(String input, int places) {
  var s = input.trim().replaceAll(',', '').replaceAll(' ', '');
  if (s.isEmpty) {
    return null;
  }
  var negative = false;
  if (s.startsWith('-')) {
    negative = true;
    s = s.substring(1);
  } else if (s.startsWith('+')) {
    s = s.substring(1);
  }
  if (s.isEmpty) {
    return null;
  }

  final dot = s.indexOf('.');
  final wholePart = dot < 0 ? s : s.substring(0, dot);
  var fractionPart = dot < 0 ? '' : s.substring(dot + 1);
  if (fractionPart.contains('.')) {
    return null;
  }
  if (fractionPart.length > places) {
    return null;
  }
  if (wholePart.isEmpty && fractionPart.isEmpty) {
    return null;
  }

  final whole = wholePart.isEmpty ? 0 : int.tryParse(wholePart);
  if (whole == null || whole < 0) {
    return null;
  }
  fractionPart = fractionPart.padRight(places, '0');
  final fraction = fractionPart.isEmpty ? 0 : int.tryParse(fractionPart);
  if (fraction == null || fraction < 0) {
    return null;
  }

  var scale = 1;
  for (var i = 0; i < places; i++) {
    scale *= 10;
  }
  final value = whole * scale + fraction;
  return negative ? -value : value;
}
