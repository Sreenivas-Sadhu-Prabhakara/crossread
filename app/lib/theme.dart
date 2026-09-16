import 'dart:math' as math;

import 'package:flutter/material.dart';

/// The one theme file. Light and dark are built from the same palette class, so
/// a colour that exists in one exists in the other and neither can quietly fall
/// behind.
///
/// No contrast ratio is written down anywhere in this app. The pairings below
/// are the input to [contrastRatio], and test/theme_contrast_test.dart computes
/// each one and asserts it against its threshold — a hand-authored ratio is a
/// claim, a computed one is a fact.
class AppPalette {
  const AppPalette({
    required this.brightness,
    required this.background,
    required this.surface,
    required this.onSurface,
    required this.mutedText,
    required this.primary,
    required this.onPrimary,
    required this.defaultChipBackground,
    required this.defaultChipText,
    required this.ownChipBackground,
    required this.ownChipText,
    required this.sampleBannerBackground,
    required this.sampleBannerText,
    required this.adjustedText,
    required this.errorText,
    required this.border,
  });

  final Brightness brightness;
  final Color background;
  final Color surface;

  /// Body text on [surface] and on [background].
  final Color onSurface;

  /// Secondary text: units, captions, the basis of a figure.
  final Color mutedText;
  final Color primary;
  final Color onPrimary;

  /// The chip on a value that is still a shipped default.
  final Color defaultChipBackground;
  final Color defaultChipText;

  /// The chip on a value the shopkeeper has written.
  final Color ownChipBackground;
  final Color ownChipText;

  /// The banner that stays up while sample data is on screen.
  final Color sampleBannerBackground;
  final Color sampleBannerText;

  /// The note on a line whose billed quantity is not the quantity asked for.
  final Color adjustedText;
  final Color errorText;

  /// Input outlines and dividers: a UI boundary, not text.
  final Color border;
}

/// The light palette.
const AppPalette lightPalette = AppPalette(
  brightness: Brightness.light,
  background: Color(0xFFF7F6F3),
  surface: Color(0xFFFFFFFF),
  onSurface: Color(0xFF16191D),
  mutedText: Color(0xFF55606B),
  primary: Color(0xFF14496F),
  onPrimary: Color(0xFFFFFFFF),
  defaultChipBackground: Color(0xFFFBEED0),
  defaultChipText: Color(0xFF6B4A00),
  ownChipBackground: Color(0xFFDFEFE4),
  ownChipText: Color(0xFF18542C),
  sampleBannerBackground: Color(0xFFFBE7D2),
  sampleBannerText: Color(0xFF6E3A05),
  adjustedText: Color(0xFF7A4600),
  errorText: Color(0xFF9B1C1C),
  border: Color(0xFF7E868F),
);

/// The dark palette. Same names, same roles, independently checked.
const AppPalette darkPalette = AppPalette(
  brightness: Brightness.dark,
  background: Color(0xFF13171B),
  surface: Color(0xFF1C2228),
  onSurface: Color(0xFFEDF0F3),
  mutedText: Color(0xFFAFB9C3),
  primary: Color(0xFF8FBEE8),
  onPrimary: Color(0xFF0D1319),
  defaultChipBackground: Color(0xFF3C3116),
  defaultChipText: Color(0xFFF3D398),
  ownChipBackground: Color(0xFF16311F),
  ownChipText: Color(0xFFA2DCB4),
  sampleBannerBackground: Color(0xFF3B2A17),
  sampleBannerText: Color(0xFFF5C795),
  adjustedText: Color(0xFFF0BE85),
  errorText: Color(0xFFF2A0A0),
  border: Color(0xFF6B757F),
);

/// One foreground/background pairing the theme actually renders, with the WCAG
/// threshold it has to clear. The contrast test walks this list for both
/// palettes; adding a colour to the theme without adding it here is the one way
/// to escape the check, so every new pairing goes in.
class ContrastPairing {
  const ContrastPairing(
    this.name,
    this.foreground,
    this.background,
    this.minimumRatio,
  );

  final String name;
  final Color foreground;
  final Color background;

  /// 4.5 for body text, 3.0 for large text and for UI boundaries.
  final double minimumRatio;
}

/// Threshold for ordinary text.
const double wcagAaBodyText = 4.5;

/// Threshold for large text and for non-text UI boundaries.
const double wcagAaLargeTextOrUi = 3.0;

/// Every pairing [palette] renders.
List<ContrastPairing> contrastPairings(AppPalette palette) => <ContrastPairing>[
      ContrastPairing(
          'body on surface', palette.onSurface, palette.surface, wcagAaBodyText),
      ContrastPairing('body on background', palette.onSurface,
          palette.background, wcagAaBodyText),
      ContrastPairing('muted on surface', palette.mutedText, palette.surface,
          wcagAaBodyText),
      ContrastPairing('muted on background', palette.mutedText,
          palette.background, wcagAaBodyText),
      ContrastPairing('primary on surface', palette.primary, palette.surface,
          wcagAaBodyText),
      ContrastPairing('primary on background', palette.primary,
          palette.background, wcagAaBodyText),
      ContrastPairing('on-primary on primary', palette.onPrimary,
          palette.primary, wcagAaBodyText),
      ContrastPairing('default chip text', palette.defaultChipText,
          palette.defaultChipBackground, wcagAaBodyText),
      ContrastPairing('own chip text', palette.ownChipText,
          palette.ownChipBackground, wcagAaBodyText),
      ContrastPairing('sample banner text', palette.sampleBannerText,
          palette.sampleBannerBackground, wcagAaBodyText),
      ContrastPairing('adjusted note on surface', palette.adjustedText,
          palette.surface, wcagAaBodyText),
      ContrastPairing('error text on surface', palette.errorText,
          palette.surface, wcagAaBodyText),
      ContrastPairing(
          'border on surface', palette.border, palette.surface, wcagAaLargeTextOrUi),
      ContrastPairing('border on background', palette.border,
          palette.background, wcagAaLargeTextOrUi),
      // The chip's outline is what tells the two markers apart for a reader
      // who cannot separate the two fills, so it is the boundary that has to
      // clear the UI threshold, not the fill behind the words.
      ContrastPairing('default chip outline on surface', palette.defaultChipText,
          palette.surface, wcagAaLargeTextOrUi),
      ContrastPairing('own chip outline on surface', palette.ownChipText,
          palette.surface, wcagAaLargeTextOrUi),
    ];

/// The WCAG 2.x contrast ratio between two opaque colours, from 1.0 to 21.0.
double contrastRatio(Color foreground, Color background) {
  final lighter =
      math.max(_relativeLuminance(foreground), _relativeLuminance(background));
  final darker =
      math.min(_relativeLuminance(foreground), _relativeLuminance(background));
  return (lighter + 0.05) / (darker + 0.05);
}

/// WCAG relative luminance of an opaque colour.
double _relativeLuminance(Color c) {
  final r = _channel(c.r);
  final g = _channel(c.g);
  final b = _channel(c.b);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/// One sRGB channel, already normalised to 0..1, linearised.
double _channel(double value) =>
    value <= 0.03928 ? value / 12.92 : math.pow((value + 0.055) / 1.055, 2.4).toDouble();

/// The text style for any money or quantity column.
///
/// Tabular figures, so a column of rupee amounts lines up on the decimal point
/// and a figure cannot be misread because its digits are different widths.
const TextStyle figureStyle = TextStyle(
  fontFeatures: <FontFeature>[FontFeature.tabularFigures()],
  fontWeight: FontWeight.w600,
);

/// Builds the Material theme from a palette.
ThemeData buildTheme(AppPalette palette) {
  final scheme = ColorScheme(
    brightness: palette.brightness,
    primary: palette.primary,
    onPrimary: palette.onPrimary,
    secondary: palette.primary,
    onSecondary: palette.onPrimary,
    error: palette.errorText,
    onError: palette.surface,
    surface: palette.surface,
    onSurface: palette.onSurface,
  );

  return ThemeData(
    useMaterial3: true,
    brightness: palette.brightness,
    colorScheme: scheme,
    scaffoldBackgroundColor: palette.background,
    dividerColor: palette.border,
    cardTheme: CardThemeData(
      color: palette.surface,
      elevation: 0,
      margin: const EdgeInsets.symmetric(vertical: 6),
      shape: RoundedRectangleBorder(
        side: BorderSide(color: palette.border),
        borderRadius: BorderRadius.circular(10),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      border: OutlineInputBorder(
        borderSide: BorderSide(color: palette.border),
      ),
      enabledBorder: OutlineInputBorder(
        borderSide: BorderSide(color: palette.border),
      ),
      labelStyle: TextStyle(color: palette.mutedText),
      helperStyle: TextStyle(color: palette.mutedText),
    ),
    appBarTheme: AppBarTheme(
      backgroundColor: palette.surface,
      foregroundColor: palette.onSurface,
      elevation: 0,
    ),
  );
}

/// Makes the palette reachable from any widget without passing it down by hand.
class AppTheme extends InheritedWidget {
  const AppTheme({required this.palette, required super.child, super.key});

  final AppPalette palette;

  static AppPalette of(BuildContext context) {
    final inherited = context.dependOnInheritedWidgetOfExactType<AppTheme>();
    if (inherited != null) {
      return inherited.palette;
    }
    return Theme.of(context).brightness == Brightness.dark
        ? darkPalette
        : lightPalette;
  }

  @override
  bool updateShouldNotify(AppTheme oldWidget) => oldWidget.palette != palette;
}
