import 'package:crossread_app/data/api_client.dart';
import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/domain/date.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:flutter_test/flutter_test.dart';

/// The demo adapter stands in for the Go service in the browser build, so it
/// has to keep the service's rules — above all the provenance rule, because a
/// demo that shows a shipped placeholder as though it were the shop's own
/// figure is the false claim the whole provenance mechanism exists to prevent.
void main() {
  test('the rate card comes back ordered by code, retired rows excluded',
      () async {
    final client = DemoApiClient();
    final rates = await client.listRates();
    final codes = rates.map((r) => r.code).toList();
    expect(codes, List<String>.from(codes)..sort());

    await client.setRateActive('job_setup', active: false);
    expect(
      (await client.listRates()).map((r) => r.code),
      isNot(contains('job_setup')),
    );
    expect(
      (await client.listRates(includeRetired: true)).map((r) => r.code),
      contains('job_setup'),
    );
  });

  test('every seeded rate starts as a shipped default', () async {
    final rates = await DemoApiClient().listRates();
    expect(rates, isNotEmpty);
    for (final rate in rates) {
      expect(rate.source, Source.seed);
      expect(rate.isDefault, isTrue);
    }
  });

  test('an edit flips one rate to the shopkeeper\'s own and leaves the rest',
      () async {
    final client = DemoApiClient();
    final before = await client.listRates();
    final target = before.firstWhere((r) => r.code == 'labour_hour');

    final saved = await client.updateRate(
      target.code,
      RateUpdate(
        label: target.label,
        unit: target.unit,
        ratePaise: 30000,
        minQtyMilli: target.minQtyMilli,
        stepQtyMilli: target.stepQtyMilli,
        maxQtyMilli: target.maxQtyMilli,
      ),
    );
    expect(saved.ratePaise, 30000);
    expect(saved.source, Source.user);
    expect(saved.isDefault, isFalse);

    final after = await client.listRates();
    for (final rate in after) {
      if (rate.code == 'labour_hour') {
        expect(rate.source, Source.user);
      } else {
        expect(rate.source, Source.seed,
            reason: 'editing one rate must not touch the provenance of '
                'another');
      }
    }
  });

  test('a setting edit flips only that setting', () async {
    final client = DemoApiClient();
    final saved = await client.updateSetting(settingMinimumJobChargePaise, 0);
    expect(saved.valueInt, 0);
    expect(saved.source, Source.user);

    final validity = (await client.listSettings())
        .firstWhere((s) => s.key == settingQuoteValidityDays);
    expect(validity.source, Source.seed);
  });

  test('provenance never goes back to a shipped default', () async {
    final client = DemoApiClient();
    final rate = (await client.listRates()).first;
    final update = RateUpdate(
      label: rate.label,
      unit: rate.unit,
      ratePaise: rate.ratePaise,
      minQtyMilli: rate.minQtyMilli,
      stepQtyMilli: rate.stepQtyMilli,
      maxQtyMilli: rate.maxQtyMilli,
    );
    // Writing the shipped value back is still a write. There is no path that
    // sets a row back to 'seed'.
    final first = await client.updateRate(rate.code, update);
    expect(first.source, Source.user);
    final second = await client.updateRate(rate.code, update);
    expect(second.source, Source.user);
    final retired = await client.setRateActive(rate.code, active: false);
    expect(retired.source, Source.user);
  });

  test('a rejected edit is reported against the field that was wrong',
      () async {
    final client = DemoApiClient();
    try {
      await client.updateRate(
        'labour_hour',
        const RateUpdate(
          label: '',
          unit: 'hour',
          ratePaise: -1,
          minQtyMilli: 1000,
          stepQtyMilli: 0,
          maxQtyMilli: 12000,
        ),
      );
      fail('an invalid edit was accepted');
    } on ApiException catch (e) {
      expect(e.statusCode, 400);
      expect(e.forField('label'), isNotNull);
      expect(e.forField('ratePaise'), isNotNull);
      expect(e.forField('stepQtyMilli'), isNotNull);
    }

    // The refused edit changed nothing, including provenance.
    final rate =
        (await client.listRates()).firstWhere((r) => r.code == 'labour_hour');
    expect(rate.source, Source.seed);
    expect(rate.ratePaise, 25000);
  });

  test('the sample jobs are the ones db/seed/demo.sql inserts', () async {
    final jobs = await DemoApiClient().listJobs();
    expect(jobs.map((j) => j.reference),
        containsAll(<String>['DEMO-0001', 'DEMO-0002', 'DEMO-0003']));
    for (final job in jobs) {
      expect(job.isSample, isTrue,
          reason: 'a sample row that does not announce itself is a false '
              'claim');
    }
    // Newest first, as the service orders them.
    expect(jobs.first.reference, 'DEMO-0003');
    // Lines belong to getJob.
    expect(jobs.first.lines, isEmpty);
    expect((await DemoApiClient().getJob(3)).lines, isNotEmpty);
  });

  test('a demo build with no sample data shows none', () async {
    final client = DemoApiClient(withSampleJobs: false);
    expect(await client.listJobs(), isEmpty);
  });

  test('an estimate prices against the seeded rate card', () async {
    final quote = await DemoApiClient().estimate(
      jobDate: '2026-01-06',
      lines: const <LineDraft>[
        LineDraft(
            rateCode: 'material_sheet', description: '', quantityMilli: 3000),
        LineDraft(
            rateCode: 'labour_hour', description: '', quantityMilli: 4500),
        LineDraft(
            rateCode: 'edge_finish_ft', description: '', quantityMilli: 18000),
      ],
    );
    expect(quote.ok, isTrue);
    expect(quote.totalPaise, 544500);
    expect(quote.validUntil.toString(), '2026-02-05');
  });

  test('an estimate with nothing billable gets the neutral note, not a price',
      () async {
    final quote = await DemoApiClient().estimate(
      jobDate: '2026-01-06',
      lines: const <LineDraft>[
        LineDraft(rateCode: 'labour_hour', description: '', quantityMilli: 0),
      ],
    );
    expect(quote.ok, isFalse);
    expect(quote.totalPaise, 0);
    expect(quote.note, isNotEmpty);
  });

  test('a saved job keeps the price it was quoted at', () async {
    final client = DemoApiClient();
    final saved = await client.createJob(JobDraft(
      reference: 'JOB-1',
      title: 'A gate',
      customer: 'A customer',
      jobDate: JobDate.tryParse('2026-01-06')!,
      notes: '',
      lines: const <LineDraft>[
        LineDraft(
            rateCode: 'labour_hour', description: '', quantityMilli: 4500),
      ],
    ));
    expect(saved.totalPaise, 112500);

    // Edit the rate afterwards: the saved job must not move.
    await client.updateRate(
      'labour_hour',
      const RateUpdate(
        label: 'Labour, per hour',
        unit: 'hour',
        ratePaise: 99900,
        minQtyMilli: 1000,
        stepQtyMilli: 500,
        maxQtyMilli: 12000,
      ),
    );
    final reread = await client.getJob(saved.id);
    expect(reread.totalPaise, 112500);
    expect(reread.lines.single.unitRatePaise, 25000);
  });

  test('a duplicate reference is refused against the reference field',
      () async {
    final client = DemoApiClient();
    final draft = JobDraft(
      reference: 'DEMO-0001',
      title: 'A clash',
      customer: '',
      jobDate: JobDate.tryParse('2026-01-06')!,
      notes: '',
      lines: const <LineDraft>[
        LineDraft(
            rateCode: 'labour_hour', description: '', quantityMilli: 1000),
      ],
    );
    try {
      await client.createJob(draft);
      fail('a duplicate reference was accepted');
    } on ApiException catch (e) {
      expect(e.forField('reference'), isNotNull);
    }
  });

  test('a job naming a rate the shop does not have is refused', () async {
    final client = DemoApiClient();
    try {
      await client.createJob(JobDraft(
        reference: 'JOB-2',
        title: 'A job',
        customer: '',
        jobDate: JobDate.tryParse('2026-01-06')!,
        notes: '',
        lines: const <LineDraft>[
          LineDraft(
              rateCode: 'no_such_rate', description: '', quantityMilli: 1000),
        ],
      ));
      fail('a job on an unknown rate was accepted');
    } on ApiException catch (e) {
      expect(e.forField('lines[0].rateCode'), isNotNull);
    }
  });
}
