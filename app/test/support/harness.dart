import 'package:crossread_app/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

/// Wraps a screen in the app's own theme, so a widget test renders what the
/// app renders rather than Flutter's defaults.
Widget harness(Widget child, {AppPalette palette = lightPalette}) {
  return MaterialApp(
    theme: buildTheme(palette),
    home: AppTheme(
      palette: palette,
      child: Scaffold(body: child),
    ),
  );
}

/// Gives the test a window tall enough to lay a whole screen out at once.
///
/// These screens are long lists, and a list only builds what fits. Without
/// this a test that scrolled to find a widget would be testing the scroll
/// rather than the screen, and one that did not would pass or fail on the
/// default window height.
void useTallSurface(WidgetTester tester, {Size size = const Size(1200, 4000)}) {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}
