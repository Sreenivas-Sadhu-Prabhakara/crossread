/// A calendar date with no time and no zone, ported from
/// backend/domain/date.go.
///
/// A job date is a day, not an instant, so a timestamp would invite a timezone
/// bug with nothing to gain.
class JobDate {
  const JobDate(this.year, this.month, this.day);

  final int year;
  final int month;
  final int day;

  /// The zero date: a date nobody set.
  static const JobDate zero = JobDate(0, 0, 0);

  /// Parses a strict YYYY-MM-DD string, range-checking every component, and
  /// returns null for anything else. The Go side rejects the same inputs with a
  /// named field, so a value this rejects never reaches the API.
  static JobDate? tryParse(String s) {
    if (s.length != 10 || s[4] != '-' || s[7] != '-') {
      return null;
    }
    for (var i = 0; i < s.length; i++) {
      if (i == 4 || i == 7) {
        continue;
      }
      final c = s.codeUnitAt(i);
      if (c < 0x30 || c > 0x39) {
        return null;
      }
    }
    final year = int.parse(s.substring(0, 4));
    final month = int.parse(s.substring(5, 7));
    final day = int.parse(s.substring(8, 10));

    if (year < 1900 || year > 2999) {
      return null;
    }
    if (month < 1 || month > 12) {
      return null;
    }
    if (day < 1 || day > daysInMonth(year, month)) {
      return null;
    }
    return JobDate(year, month, day);
  }

  /// The calendar date of [t] in t's own location.
  factory JobDate.fromDateTime(DateTime t) => JobDate(t.year, t.month, t.day);

  bool get isZero => year == 0 && month == 0 && day == 0;

  /// The date [n] days later, normalising month and year ends. A zero date
  /// stays zero: adding to a date nobody set would invent one.
  JobDate addDays(int n) {
    if (isZero) {
      return zero;
    }
    final t = DateTime.utc(year, month, day).add(Duration(days: n));
    return JobDate(t.year, t.month, t.day);
  }

  /// Renders YYYY-MM-DD. A zero date renders as the empty string.
  @override
  String toString() {
    if (isZero) {
      return '';
    }
    return '${year.toString().padLeft(4, '0')}'
        '-${month.toString().padLeft(2, '0')}'
        '-${day.toString().padLeft(2, '0')}';
  }

  @override
  bool operator ==(Object other) =>
      other is JobDate &&
      other.year == year &&
      other.month == month &&
      other.day == day;

  @override
  int get hashCode => Object.hash(year, month, day);
}

/// The number of days in a month, or 0 for a month outside 1..12.
int daysInMonth(int year, int month) {
  switch (month) {
    case 1:
    case 3:
    case 5:
    case 7:
    case 8:
    case 10:
    case 12:
      return 31;
    case 4:
    case 6:
    case 9:
    case 11:
      return 30;
    case 2:
      return isLeapYear(year) ? 29 : 28;
  }
  return 0;
}

/// Whether [year] is a leap year in the proleptic Gregorian calendar.
bool isLeapYear(int year) =>
    year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
