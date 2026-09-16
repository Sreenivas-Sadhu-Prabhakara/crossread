import 'package:flutter/material.dart';
import 'package:crossread_app/theme.dart';
import 'package:flutter_test/flutter_test.dart';

/// Contrast is computed here, never written down.
///
/// A ratio typed into a comment is a claim; a ratio this test computes from the
/// two colours the app actually renders is a fact. Every pairing in the theme
/// is walked for both palettes, and the computed figure is printed so a reader
/// can see it rather than take it on trust.
void main() {
  for (final entry in <String, AppPalette>{
    'light': lightPalette,
    'dark': darkPalette,
  }.entries) {
    test('${entry.key}: every pairing clears its WCAG threshold', () {
      final pairings = contrastPairings(entry.value);
      expect(pairings, isNotEmpty);
      for (final pairing in pairings) {
        final ratio = contrastRatio(pairing.foreground, pairing.background);
        // ignore: avoid_print
        print('${entry.key.padRight(5)} ${pairing.name.padRight(42)} '
            '${ratio.toStringAsFixed(2)} (needs ${pairing.minimumRatio})');
        expect(ratio, greaterThanOrEqualTo(pairing.minimumRatio),
            reason: '${entry.key}: ${pairing.name}');
      }
    });
  }

  test('the ratio is computed the way WCAG defines it', () {
    // Black on white is 21:1 exactly, and a colour against itself is 1:1.
    // Without these the test above would pass on a function that returned a
    // large constant.
    expect(contrastRatio(const Color(0xFF000000), const Color(0xFFFFFFFF)),
        closeTo(21.0, 0.001));
    expect(contrastRatio(const Color(0xFF777777), const Color(0xFF777777)),
        closeTo(1.0, 0.001));
  });
}
