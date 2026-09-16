import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/main.dart';
import 'package:crossread_app/screens/jobs_screen.dart';
import 'package:crossread_app/screens/quote_screen.dart';
import 'package:crossread_app/screens/rate_card_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/harness.dart';

/// The whole app, end to end against the in-memory adapter: the three screens
/// exist, switching between them keeps a half-filled form, and a rate-card edit
/// reaches the pricing screen rather than leaving a stale rate behind it.
void main() {
  testWidgets('the app opens on the pricing screen', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(JobPricingApp(client: DemoApiClient()));
    await tester.pumpAndSettle();

    expect(find.byType(QuoteScreen), findsOneWidget);
    expect(find.text('Price a job'), findsWidgets);
  });

  testWidgets('each destination reaches its screen', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(JobPricingApp(client: DemoApiClient()));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Rate card'));
    await tester.pumpAndSettle();
    expect(find.byType(RateCardScreen), findsOneWidget);

    await tester.tap(find.text('Saved jobs'));
    await tester.pumpAndSettle();
    expect(find.byType(JobsScreen), findsOneWidget);
  });

  testWidgets('a half-filled form survives a trip to the rate card',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(JobPricingApp(client: DemoApiClient()));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.widgetWithText(TextField, 'Reference'), 'JOB-7');

    await tester.tap(find.text('Rate card'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Price a job').last);
    await tester.pumpAndSettle();

    expect(find.text('JOB-7'), findsOneWidget);
  });

  testWidgets('editing a rate updates the figure the pricing screen quotes',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(JobPricingApp(client: DemoApiClient()));
    await tester.pumpAndSettle();
    expect(find.text('₹300.00 per trip'), findsOneWidget);

    await tester.tap(find.text('Rate card'));
    await tester.pumpAndSettle();

    final card = find.byKey(const ValueKey<String>('rate-delivery_local'));
    await tester.tap(find.descendant(of: card, matching: find.text('Edit')));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.widgetWithText(TextField, 'Rate in rupees per unit'),
      '450.00',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Price a job').last);
    await tester.pumpAndSettle();
    expect(find.text('₹450.00 per trip'), findsOneWidget);
    expect(find.text('₹300.00 per trip'), findsNothing);
  });
}
