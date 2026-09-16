import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:crossread_app/screens/rate_card_screen.dart';
import 'package:crossread_app/theme.dart';
import 'package:crossread_app/widgets/provenance_chip.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

/// The provenance requirement, asserted on the screen a shopkeeper actually
/// looks at: a figure that is still a shipped default must be distinguishable
/// from one they chose, without reading the code.
void main() {
  testWidgets('every untouched rate is marked as a shipped default',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      RateCardScreen(client: DemoApiClient(), onChanged: () {}),
    ));
    await tester.pumpAndSettle();

    expect(find.text(ProvenanceChip.defaultLabel), findsWidgets);
    expect(find.text(ProvenanceChip.ownLabel), findsNothing);
    expect(find.text(ProvenanceChip.defaultExplanation), findsWidgets);
    expect(find.text('Labour, per hour'), findsOneWidget);
    expect(find.text('₹250.00 per hour'), findsOneWidget);
  });

  testWidgets('editing a rate changes its marker to the shopkeeper\'s own',
      (tester) async {
    var changed = 0;
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      RateCardScreen(client: DemoApiClient(), onChanged: () => changed++),
    ));
    await tester.pumpAndSettle();

    final card = find.byKey(const ValueKey<String>('rate-labour_hour'));
    expect(card, findsOneWidget);
    expect(
      find.descendant(of: card, matching: find.text(ProvenanceChip.ownLabel)),
      findsNothing,
    );

    await tester.tap(find.descendant(of: card, matching: find.text('Edit')));
    await tester.pumpAndSettle();

    await tester.enterText(
      find.widgetWithText(TextField, 'Rate in rupees per unit'),
      '300.00',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await tester.pumpAndSettle();

    expect(changed, 1, reason: 'a write must tell the pricing screen to '
        'reload');
    expect(
      find.descendant(of: card, matching: find.text(ProvenanceChip.ownLabel)),
      findsOneWidget,
    );
    expect(
      find.descendant(
          of: card, matching: find.text(ProvenanceChip.defaultLabel)),
      findsNothing,
    );
    expect(
      find.descendant(of: card, matching: find.text('₹300.00 per hour')),
      findsOneWidget,
    );
    expect(
      find.descendant(
          of: card, matching: find.text(ProvenanceChip.defaultExplanation)),
      findsNothing,
      reason: 'a figure the shopkeeper chose is not an uncited default',
    );
  });

  testWidgets('the two markers are told apart by colour as well as by words',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      const Column(
        children: <Widget>[
          ProvenanceChip(source: Source.seed),
          ProvenanceChip(source: Source.user),
        ],
      ),
    ));
    await tester.pumpAndSettle();

    Color backgroundOf(String label) {
      final container = tester.widget<Container>(
        find.ancestor(
          of: find.text(label),
          matching: find.byType(Container),
        ).first,
      );
      return ((container.decoration! as BoxDecoration).color)!;
    }

    expect(backgroundOf(ProvenanceChip.defaultLabel),
        lightPalette.defaultChipBackground);
    expect(backgroundOf(ProvenanceChip.ownLabel), lightPalette.ownChipBackground);
    expect(backgroundOf(ProvenanceChip.defaultLabel),
        isNot(backgroundOf(ProvenanceChip.ownLabel)));
  });

  testWidgets('a retired rate says so and can be put back', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      RateCardScreen(client: DemoApiClient(), onChanged: () {}),
    ));
    await tester.pumpAndSettle();

    final card = find.byKey(const ValueKey<String>('rate-job_setup'));
    await tester.tap(find.descendant(of: card, matching: find.text('Retire')));
    await tester.pumpAndSettle();

    expect(
      find.descendant(
          of: card,
          matching: find.text('Retired — it cannot be put on a new job.')),
      findsOneWidget,
    );
    expect(find.descendant(of: card, matching: find.text('Put back')),
        findsOneWidget);
  });

  testWidgets('saving with nothing changed leaves the rate a shipped default',
      (tester) async {
    // Opening a rate to read its quantity rules and tapping Save instead of
    // Cancel must not opt that row out of every future correction to the
    // shipped figure. There is no way back to 'seed' anywhere in this app, so
    // the write has to not happen in the first place.
    var changed = 0;
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      RateCardScreen(client: DemoApiClient(), onChanged: () => changed++),
    ));
    await tester.pumpAndSettle();

    final card = find.byKey(const ValueKey<String>('rate-labour_hour'));
    await tester.tap(find.descendant(of: card, matching: find.text('Edit')));
    await tester.pumpAndSettle();

    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await tester.pumpAndSettle();

    expect(find.textContaining('Nothing has changed'), findsOneWidget,
        reason: 'the dialog must say why Save did nothing, not close silently');

    await tester.tap(find.widgetWithText(TextButton, 'Cancel'));
    await tester.pumpAndSettle();

    expect(changed, 0, reason: 'nothing was written, so nothing to reload');
    expect(
      find.descendant(of: card, matching: find.text(ProvenanceChip.ownLabel)),
      findsNothing,
    );
    expect(
      find.descendant(
          of: card, matching: find.text(ProvenanceChip.defaultLabel)),
      findsOneWidget,
    );
  });

  testWidgets('a shipped default says what saving costs before it is saved',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      RateCardScreen(client: DemoApiClient(), onChanged: () {}),
    ));
    await tester.pumpAndSettle();

    final card = find.byKey(const ValueKey<String>('rate-labour_hour'));
    await tester.tap(find.descendant(of: card, matching: find.text('Edit')));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('later corrections to the shipped figure will not'),
      findsOneWidget,
    );
  });

  testWidgets('the whole-job settings carry provenance too', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      RateCardScreen(client: DemoApiClient(), onChanged: () {}),
    ));
    await tester.pumpAndSettle();

    final card =
        find.byKey(const ValueKey<String>('setting-minimum_job_charge_paise'));
    expect(
      find.descendant(
          of: card, matching: find.text(ProvenanceChip.defaultLabel)),
      findsOneWidget,
    );
    expect(find.descendant(of: card, matching: find.text('₹500.00')),
        findsOneWidget);
  });
}
