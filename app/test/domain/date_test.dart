import 'package:crossread_app/domain/date.dart';
import 'package:flutter_test/flutter_test.dart';

/// A shape check is not a semantic rule: `2026-13-01` has the right shape and
/// is not a date. These cases mirror backend/domain/date_test.go.
void main() {
  test('a well-formed date parses', () {
    final d = JobDate.tryParse('2026-01-06');
    expect(d, isNotNull);
    expect(d.toString(), '2026-01-06');
  });

  test('a month above twelve is refused', () {
    expect(JobDate.tryParse('2026-13-01'), isNull);
  });

  test('a day past the end of the month is refused', () {
    expect(JobDate.tryParse('2026-02-29'), isNull);
    expect(JobDate.tryParse('2024-02-29'), isNotNull);
    expect(JobDate.tryParse('2026-04-31'), isNull);
  });

  test('anything but YYYY-MM-DD is refused', () {
    for (final s in <String>[
      '2026-1-6',
      '06-01-2026',
      '2026/01/06',
      '2026-01-06T00:00:00Z',
      '',
      'not a date',
    ]) {
      expect(JobDate.tryParse(s), isNull, reason: 'accepted $s');
    }
  });

  test('adding days crosses a month end', () {
    expect(JobDate.tryParse('2026-01-06')!.addDays(30).toString(), '2026-02-05');
    expect(JobDate.tryParse('2026-01-09')!.addDays(30).toString(), '2026-02-08');
    expect(JobDate.tryParse('2026-01-13')!.addDays(30).toString(), '2026-02-12');
  });

  test('a date nobody set stays unset rather than becoming one', () {
    expect(JobDate.zero.addDays(30), JobDate.zero);
    expect(JobDate.zero.toString(), '');
  });
}
