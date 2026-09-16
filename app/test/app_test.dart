import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/main.dart';
import 'package:crossread_app/screens/consumers_screen.dart';
import 'package:crossread_app/screens/read_screen.dart';
import 'package:crossread_app/screens/runs_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/harness.dart';

void main() {
  testWidgets('the three screens are reachable from the navigation bar',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(CrossreadApp(client: DemoApiClient()));
    await tester.pumpAndSettle();

    expect(find.byType(ReadScreen), findsOneWidget);
    expect(find.text('Read a file'), findsWidgets);

    await tester.tap(find.text('The corpus'));
    await tester.pumpAndSettle();
    expect(find.byType(ConsumersScreen), findsOneWidget);

    await tester.tap(find.text('Kept runs'));
    await tester.pumpAndSettle();
    expect(find.byType(RunsScreen), findsOneWidget);
  });

  testWidgets('a half-pasted file survives switching screens', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(CrossreadApp(client: DemoApiClient()));
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('source')), 'id\n1\n2\n');
    await tester.tap(find.text('The corpus'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Read a file'));
    await tester.pumpAndSettle();

    final field = tester.widget<TextField>(find.byKey(const Key('source')));
    expect(field.controller!.text, 'id\n1\n2\n');
  });

  testWidgets('the demonstration is the same interface as the real build',
      (tester) async {
    // Both clients go through the same screens; nothing above the client knows
    // which one it has. If the demonstration had a screen of its own this would
    // be the place it showed up.
    useTallSurface(tester);
    await tester.pumpWidget(CrossreadApp(client: DemoApiClient()));
    await tester.pumpAndSettle();
    expect(find.byType(ReadScreen), findsOneWidget);
    expect(isDemoBuild, isFalse,
        reason: 'a test run is not the demonstration build');
  });
}
