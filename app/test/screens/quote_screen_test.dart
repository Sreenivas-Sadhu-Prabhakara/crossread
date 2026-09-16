import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/screens/quote_screen.dart';
import 'package:crossread_app/widgets/provenance_chip.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

/// The pricing screen has to show two things the arithmetic alone does not: the
/// provenance of every rate a price was built from, and the rule that changed a
/// quantity when one did.
void main() {
  Future<void> pumpScreen(WidgetTester tester, {DemoApiClient? client}) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      QuoteScreen(
        client: client ?? DemoApiClient(),
        ratesRevision: 0,
        onJobSaved: () {},
      ),
    ));
    await tester.pumpAndSettle();
  }

  testWidgets('a line shows the provenance of the rate it is priced at',
      (tester) async {
    await pumpScreen(tester);
    expect(find.text(ProvenanceChip.defaultLabel), findsWidgets);
    expect(find.text('₹300.00 per trip'), findsOneWidget);
  });

  testWidgets('pricing a job shows the total and how it was reached',
      (tester) async {
    await pumpScreen(tester);

    await tester.enterText(
      find.widgetWithText(TextField, 'Quantity (trip)'),
      '2.000',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Job date (YYYY-MM-DD)'),
      '2026-01-06',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Price this job'));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey<String>('quote-result')), findsOneWidget);
    expect(find.text('₹600.00'), findsWidgets);
    expect(find.text('Valid until 2026-02-05'), findsOneWidget);
  });

  testWidgets('a quantity rounded up to the billing step says so',
      (tester) async {
    await pumpScreen(tester);

    await tester.enterText(
      find.widgetWithText(TextField, 'Quantity (trip)'),
      '0.200',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Job date (YYYY-MM-DD)'),
      '2026-01-06',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Price this job'));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('billed in steps'),
      findsOneWidget,
      reason: 'a billed quantity that is not the quantity asked for must say '
          'which rule changed it',
    );
    expect(find.textContaining('0.200 trip'), findsOneWidget);
  });

  testWidgets('a quantity below the rate\'s minimum says which rule moved it',
      (tester) async {
    await pumpScreen(tester);

    // Labour is never billed under an hour, and is billed in half hours, so a
    // twelve-minute job is the case where the minimum decides the number and
    // the step does not.
    await tester.tap(find.byType(DropdownButtonFormField<String>));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Labour, per hour').last);
    await tester.pumpAndSettle();

    await tester.enterText(
      find.widgetWithText(TextField, 'Quantity (hour)'),
      '0.200',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Job date (YYYY-MM-DD)'),
      '2026-01-06',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Price this job'));
    await tester.pumpAndSettle();

    expect(find.textContaining('never billed under 1.000'), findsOneWidget);
    expect(find.text('₹250.00'), findsWidgets,
        reason: 'the billed hour is what is charged, not the twelve minutes');
  });

  testWidgets('a job with nothing billable gets the neutral note, no figure',
      (tester) async {
    await pumpScreen(tester);

    await tester.enterText(
      find.widgetWithText(TextField, 'Quantity (trip)'),
      '0',
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Job date (YYYY-MM-DD)'),
      '2026-01-06',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Price this job'));
    await tester.pumpAndSettle();

    expect(find.textContaining('no price to show'), findsOneWidget);
    expect(find.byKey(const ValueKey<String>('quote-result')), findsNothing);
  });

  testWidgets('a job cannot be saved before it has been priced',
      (tester) async {
    await pumpScreen(tester);
    final save = tester.widget<OutlinedButton>(
      find.widgetWithText(OutlinedButton, 'Save this job'),
    );
    expect(save.onPressed, isNull);
  });

  testWidgets('a refused save is reported against the field that was wrong',
      (tester) async {
    await pumpScreen(tester);

    await tester.enterText(
      find.widgetWithText(TextField, 'Job date (YYYY-MM-DD)'),
      '2026-01-06',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Price this job'));
    await tester.pumpAndSettle();

    // The reference is still empty, so the save is refused and the message
    // belongs to the reference box.
    await tester.tap(find.widgetWithText(OutlinedButton, 'Save this job'));
    await tester.pumpAndSettle();

    expect(
      find.text('Reference must be between 1 and 40 characters.'),
      findsOneWidget,
    );
  });

  testWidgets('a saved job reports the price it was saved at', (tester) async {
    var saved = 0;
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      QuoteScreen(
        client: DemoApiClient(),
        ratesRevision: 0,
        onJobSaved: () => saved++,
      ),
    ));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.widgetWithText(TextField, 'Reference'), 'JOB-1');
    await tester.enterText(
        find.widgetWithText(TextField, 'What the job is'), 'A gate');
    await tester.enterText(
      find.widgetWithText(TextField, 'Job date (YYYY-MM-DD)'),
      '2026-01-06',
    );
    await tester.enterText(
        find.widgetWithText(TextField, 'Quantity (trip)'), '2.000');
    await tester.tap(find.widgetWithText(FilledButton, 'Price this job'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(OutlinedButton, 'Save this job'));
    await tester.pumpAndSettle();

    expect(saved, 1);
    expect(find.text('Saved JOB-1 at ₹600.00.'), findsOneWidget);
  });
}
