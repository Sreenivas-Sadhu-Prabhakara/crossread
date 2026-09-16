import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/screens/consumers_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

void main() {
  testWidgets('every consumer shows its three rules and its provenance',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 12000));
    await tester.pumpWidget(
        harness(ConsumersScreen(client: DemoApiClient(), onChanged: () {})));
    await tester.pumpAndSettle();

    expect(find.text('ieee754'), findsWidgets);
    expect(find.text('shipped default'), findsWidgets);
    expect(find.text('captured'), findsWidgets);
    // Each row states its reading rule in words, so the three regimes are not
    // three opaque tokens.
    expect(find.textContaining('Two cells are one key'), findsWidgets);
    expect(find.textContaining('Captured with'), findsWidgets);
  });

  testWidgets('retiring a consumer marks the row as the reader\'s own',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 12000));
    var told = 0;
    await tester.pumpWidget(harness(
        ConsumersScreen(client: DemoApiClient(), onChanged: () => told++)));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('consumer-active-ieee754')));
    await tester.pumpAndSettle();

    expect(told, 1);
    expect(find.text('retired'), findsWidgets);
    expect(find.text('yours'), findsWidgets);
  });

  testWidgets('the rules say what they do not settle, on the row',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 24000));
    await tester.pumpWidget(
        harness(ConsumersScreen(client: DemoApiClient(), onChanged: () {})));
    await tester.pumpAndSettle();

    expect(find.text('What it does not settle'), findsWidgets);
    expect(find.text('CR-KEY-MERGE'), findsOneWidget);
  });
}
