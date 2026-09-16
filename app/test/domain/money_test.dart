import 'package:crossread_app/domain/money.dart';
import 'package:flutter_test/flutter_test.dart';

/// Parity fixtures. Every case here is copied from
/// backend/domain/money_test.go, so the Dart the demo renders and the Go the
/// service renders cannot print the same figure differently.
void main() {
  group('formatInr matches the Go fixtures', () {
    const cases = <int, String>{
      0: '0.00',
      5: '0.05',
      50: '0.50',
      100: '1.00',
      25000: '250.00',
      50000: '500.00',
      92500: '925.00',
      544500: '5,445.00',
      123456789: '12,34,567.89',
      100000000: '10,00,000.00',
      1000000000: '1,00,00,000.00',
      -544500: '-5,445.00',
    };

    cases.forEach((paise, want) {
      test('$paise renders as $want', () {
        expect(formatInr(paise), want);
      });
    });
  });

  group('formatQuantity matches the Go fixtures', () {
    const cases = <int, String>{
      0: '0.000',
      1: '0.001',
      10: '0.010',
      100: '0.100',
      1000: '1.000',
      2500: '2.500',
      18000: '18.000',
      -2500: '-2.500',
    };

    cases.forEach((milli, want) {
      test('$milli renders as $want', () {
        expect(formatQuantity(milli), want);
      });
    });
  });

  group('typed money is read as integers', () {
    test('a plain rupee amount', () {
      expect(parseRupeesToPaise('250'), 25000);
    });

    test('two decimal places are paise', () {
      expect(parseRupeesToPaise('250.07'), 25007);
    });

    test('one decimal place is tens of paise, not one paisa', () {
      expect(parseRupeesToPaise('250.7'), 25070);
    });

    test('the separators the app prints are accepted back', () {
      expect(parseRupeesToPaise('12,34,567.89'), 123456789);
    });

    test('three decimal places on money are refused, not truncated', () {
      expect(parseRupeesToPaise('250.075'), isNull);
    });

    test('a word is refused', () {
      expect(parseRupeesToPaise('two fifty'), isNull);
    });

    test('an empty box is refused rather than read as zero', () {
      expect(parseRupeesToPaise('   '), isNull);
    });

    test('a quantity keeps three places', () {
      expect(parseQuantityToMilli('4.5'), 4500);
      expect(parseQuantityToMilli('0.001'), 1);
      expect(parseQuantityToMilli('18'), 18000);
    });

    test('a fourth decimal place on a quantity is refused', () {
      expect(parseQuantityToMilli('1.0005'), isNull);
    });
  });
}
