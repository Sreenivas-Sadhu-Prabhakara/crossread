import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/screens/read_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

void main() {
  Widget screen({VoidCallback? onSaved, int revision = 0}) => harness(
        ReadScreen(
          client: DemoApiClient(),
          corpusRevision: revision,
          onRunSaved: onSaved ?? () {},
        ),
      );

  testWidgets('reading a file shows the aggregates, not a per-value inspector',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('source')),
        'id,amount\n9007199254740993,1\n9007199254740992,2\n7,3\n');
    await tester.enterText(find.byKey(const Key('keyColumn')), 'id');
    await tester.tap(find.byKey(const Key('read')));
    await tester.pumpAndSettle();

    expect(find.textContaining('3 rows'), findsWidgets);
    expect(find.textContaining('distinct keys'), findsWidgets);
    expect(find.textContaining('CR-KEY-MERGE'), findsWidgets);
    // Every finding says what it does not settle, and never behind a
    // disclosure.
    expect(find.text('What this does not settle'), findsWidgets);
  });

  testWidgets('a file with one row gets the neutral state, not a verdict',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('source')), 'id,amount\n1,2\n');
    await tester.tap(find.byKey(const Key('read')));
    await tester.pumpAndSettle();

    expect(
        find.textContaining(
            'Nothing was compared: a file needs at least two rows'),
        findsOneWidget);
    expect(find.textContaining('read this file the same way'), findsNothing);
  });

  testWidgets('a file every consumer agrees about says exactly that',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('source')), 'id,amount\n1,10\n2,20\n3,30\n');
    await tester.tap(find.byKey(const Key('read')));
    await tester.pumpAndSettle();

    expect(find.textContaining('read this file the same way'), findsOneWidget);
    expect(find.textContaining('CR-'), findsNothing);
  });

  testWidgets('a missing key column is reported, not guessed at',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('source')), 'id,amount\n1,10\n2,20\n');
    await tester.enterText(find.byKey(const Key('keyColumn')), 'nope');
    await tester.tap(find.byKey(const Key('read')));
    await tester.pumpAndSettle();

    expect(find.text('This file was not read'), findsOneWidget);
    expect(find.textContaining('there is no column called'), findsOneWidget);
  });

  testWidgets('the sample marker is refused on a run of somebody\'s own',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('source')), 'id,amount\n1,10\n2,20\n');
    await tester.tap(find.byKey(const Key('read')));
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('reference')), 'DEMO-0009');
    await tester.enterText(find.byKey(const Key('title')), 'mine');
    await tester.tap(find.byKey(const Key('save')));
    await tester.pumpAndSettle();

    expect(find.textContaining('reserved for the sample runs'), findsOneWidget);
  });

  testWidgets('keeping a run tells the rest of the app', (tester) async {
    useTallSurface(tester);
    var told = 0;
    await tester.pumpWidget(screen(onSaved: () => told++));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('source')), 'id,amount\n1,10\n2,20\n');
    await tester.tap(find.byKey(const Key('read')));
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('reference')), 'RUN-0001');
    await tester.enterText(find.byKey(const Key('title')), 'Monday');
    await tester.tap(find.byKey(const Key('save')));
    await tester.pumpAndSettle();

    expect(find.textContaining('Kept as RUN-0001'), findsOneWidget);
    expect(told, 1);
  });
}
