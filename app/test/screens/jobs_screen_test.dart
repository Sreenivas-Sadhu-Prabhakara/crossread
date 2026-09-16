import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/screens/job_detail_screen.dart';
import 'package:crossread_app/screens/jobs_screen.dart';
import 'package:crossread_app/widgets/provenance_chip.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

/// Sample data must announce itself for as long as it is on screen, and a saved
/// job must show the figures it was saved with.
void main() {
  testWidgets('sample jobs carry a banner and a per-row marker',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      JobsScreen(client: DemoApiClient(), jobsRevision: 0),
    ));
    await tester.pumpAndSettle();

    expect(find.text(SampleDataBanner.message), findsOneWidget);
    expect(find.text('SAMPLE'), findsNWidgets(3));
    expect(find.text('DEMO-0003 · 2026-01-13 · Demo Customer C (sample data)'),
        findsOneWidget);
  });

  testWidgets('with no sample data there is no banner', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      JobsScreen(
        client: DemoApiClient(withSampleJobs: false),
        jobsRevision: 0,
      ),
    ));
    await tester.pumpAndSettle();

    expect(find.text(SampleDataBanner.message), findsNothing);
    expect(find.textContaining('No jobs saved yet'), findsOneWidget);
  });

  testWidgets('opening a job shows the lines it was priced from',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      JobsScreen(client: DemoApiClient(), jobsRevision: 0),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Sample job: three-line quote'));
    await tester.pumpAndSettle();

    expect(find.byType(JobDetailScreen), findsOneWidget);
    expect(find.text('1. material_sheet — Sample line'), findsOneWidget);
    expect(find.text('3.000 sheet at ₹1,200.00'), findsOneWidget);
    expect(find.text('₹5,445.00'), findsNWidgets(2),
        reason: 'the lines and the total are the same figure on this job, and '
            'both are shown');
    expect(find.text('Quoted on 2026-01-06, valid until 2026-02-05'),
        findsOneWidget);
  });

  testWidgets('a job raised to the shop minimum says so', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      JobsScreen(client: DemoApiClient(), jobsRevision: 0),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Sample job: under the minimum charge'));
    await tester.pumpAndSettle();

    expect(find.textContaining('came to less than the shop minimum'),
        findsOneWidget);
  });

  testWidgets('a line billed in steps says which rule moved the quantity',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      JobsScreen(client: DemoApiClient(), jobsRevision: 0),
    ));
    await tester.pumpAndSettle();

    await tester.tap(
      find.text('Sample job: quantity rounded up to the billing step'),
    );
    await tester.pumpAndSettle();

    expect(find.textContaining('billed in steps'), findsOneWidget);
    expect(find.textContaining('2.200 hour'), findsOneWidget);
  });
}
