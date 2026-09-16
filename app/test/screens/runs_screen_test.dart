import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/screens/runs_screen.dart';
import 'package:crossread_app/widgets/provenance_chip.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

void main() {
  testWidgets('the sample banner is up while made-up runs are on screen',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(
        harness(RunsScreen(client: DemoApiClient(), runsRevision: 0)));
    await tester.pumpAndSettle();

    expect(find.byType(SampleDataBanner), findsOneWidget);
    expect(find.textContaining('are made up'), findsOneWidget);
  });

  testWidgets('opening a kept run shows its findings and the file it kept',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 16000));
    await tester.pumpWidget(
        harness(RunsScreen(client: DemoApiClient(), runsRevision: 0)));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('run-DEMO-0001')));
    await tester.pumpAndSettle();

    expect(find.textContaining('CR-KEY-MERGE'), findsWidgets);
    expect(find.text('The file, as it was kept'), findsOneWidget);
    expect(find.textContaining('9007199254740993'), findsWidgets);
  });

  testWidgets('a kept run with nothing to say says so', (tester) async {
    useTallSurface(tester, size: const Size(1200, 8000));
    await tester.pumpWidget(
        harness(RunsScreen(client: DemoApiClient(), runsRevision: 0)));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('run-DEMO-0002')));
    await tester.pumpAndSettle();

    expect(find.textContaining('read this file the same way'), findsOneWidget);
  });
}
