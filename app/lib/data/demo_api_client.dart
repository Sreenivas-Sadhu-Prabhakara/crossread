import '../domain/date.dart';
import '../domain/models.dart';
import '../domain/pricing.dart';
import '../domain/validate.dart';
import 'api_client.dart';

/// An in-memory stand-in for the Go service, for the browser demo.
///
/// It is seeded with exactly the values in db/seed/reference.sql and
/// db/seed/demo.sql, and it prices jobs with the Dart port of the Go
/// calculation, so the demo shows the same figures the real binary would. It
/// keeps nothing: a refresh puts every value back to what was shipped, and no
/// request leaves the page.
///
/// It also keeps the provenance rule, because the demo must not look more
/// trustworthy than the product: a seeded row starts at [Source.seed], any edit
/// through here flips it to [Source.user], and nothing sets it back.
class DemoApiClient implements ApiClient {
  DemoApiClient({bool withSampleJobs = true}) {
    _rates.addAll(_referenceRates());
    _settings.addAll(_referenceSettings());
    if (withSampleJobs) {
      _jobs.addAll(_sampleJobs());
      _nextJobId = _jobs.length + 1;
    }
  }

  final List<Rate> _rates = <Rate>[];
  final List<Setting> _settings = <Setting>[];
  final List<Job> _jobs = <Job>[];
  int _nextJobId = 1;

  /// db/seed/reference.sql, rate_card. Every figure is a round placeholder, not
  /// a researched rate — which is why each row ships as [Source.seed] and the
  /// screens label it an editable default.
  static List<Rate> _referenceRates() => const <Rate>[
        Rate(
          code: 'delivery_local',
          label: 'Local delivery, per trip',
          unit: 'trip',
          ratePaise: 30000,
          minQtyMilli: 1000,
          stepQtyMilli: 1000,
          maxQtyMilli: 10000,
          active: true,
          source: Source.seed,
        ),
        Rate(
          code: 'edge_finish_ft',
          label: 'Edge finishing, per running foot',
          unit: 'running ft',
          ratePaise: 4000,
          minQtyMilli: 1000,
          stepQtyMilli: 1000,
          maxQtyMilli: 500000,
          active: true,
          source: Source.seed,
        ),
        Rate(
          code: 'job_setup',
          label: 'Job setup',
          unit: 'job',
          ratePaise: 50000,
          minQtyMilli: 1000,
          stepQtyMilli: 1000,
          maxQtyMilli: 1000,
          active: true,
          source: Source.seed,
        ),
        Rate(
          code: 'labour_hour',
          label: 'Labour, per hour',
          unit: 'hour',
          ratePaise: 25000,
          minQtyMilli: 1000,
          stepQtyMilli: 500,
          maxQtyMilli: 12000,
          active: true,
          source: Source.seed,
        ),
        Rate(
          code: 'material_sheet',
          label: 'Sheet material',
          unit: 'sheet',
          ratePaise: 120000,
          minQtyMilli: 1000,
          stepQtyMilli: 1000,
          maxQtyMilli: 100000,
          active: true,
          source: Source.seed,
        ),
      ];

  /// db/seed/reference.sql, pricing_setting.
  static List<Setting> _referenceSettings() => const <Setting>[
        Setting(
          key: settingMinimumJobChargePaise,
          label: 'Minimum charge for any job',
          unit: 'paise',
          valueInt: 50000,
          source: Source.seed,
        ),
        Setting(
          key: settingQuoteValidityDays,
          label: 'Days a quoted price stays valid',
          unit: 'days',
          valueInt: 30,
          source: Source.seed,
        ),
      ];

  /// db/seed/demo.sql. Every one of these is made up, and the reference says so
  /// in its own text; the interface keeps a SAMPLE banner up while any of them
  /// is present.
  static List<Job> _sampleJobs() => const <Job>[
        Job(
          id: 1,
          reference: 'DEMO-0001',
          title: 'Sample job: three-line quote',
          customer: 'Demo Customer A (sample data)',
          jobDate: JobDate(2026, 1, 6),
          validUntil: JobDate(2026, 2, 5),
          notes: 'Sample data, not a real job.',
          subtotalPaise: 544500,
          minimumChargePaise: 50000,
          minimumApplied: false,
          totalPaise: 544500,
          lines: <JobLine>[
            JobLine(
              lineNo: 1,
              rateCode: 'material_sheet',
              description: 'Sample line',
              unit: 'sheet',
              quantityMilli: 3000,
              billedQuantityMilli: 3000,
              unitRatePaise: 120000,
              amountPaise: 360000,
              minimumApplied: false,
              roundedUpToStep: false,
              clampedAtMaximum: false,
            ),
            JobLine(
              lineNo: 2,
              rateCode: 'labour_hour',
              description: 'Sample line',
              unit: 'hour',
              quantityMilli: 4500,
              billedQuantityMilli: 4500,
              unitRatePaise: 25000,
              amountPaise: 112500,
              minimumApplied: false,
              roundedUpToStep: false,
              clampedAtMaximum: false,
            ),
            JobLine(
              lineNo: 3,
              rateCode: 'edge_finish_ft',
              description: 'Sample line',
              unit: 'running ft',
              quantityMilli: 18000,
              billedQuantityMilli: 18000,
              unitRatePaise: 4000,
              amountPaise: 72000,
              minimumApplied: false,
              roundedUpToStep: false,
              clampedAtMaximum: false,
            ),
          ],
        ),
        Job(
          id: 2,
          reference: 'DEMO-0002',
          title: 'Sample job: under the minimum charge',
          customer: 'Demo Customer B (sample data)',
          jobDate: JobDate(2026, 1, 9),
          validUntil: JobDate(2026, 2, 8),
          notes: 'Sample data, not a real job.',
          subtotalPaise: 25000,
          minimumChargePaise: 50000,
          minimumApplied: true,
          totalPaise: 50000,
          lines: <JobLine>[
            JobLine(
              lineNo: 1,
              rateCode: 'labour_hour',
              description: 'Sample line',
              unit: 'hour',
              quantityMilli: 1000,
              billedQuantityMilli: 1000,
              unitRatePaise: 25000,
              amountPaise: 25000,
              minimumApplied: false,
              roundedUpToStep: false,
              clampedAtMaximum: false,
            ),
          ],
        ),
        Job(
          id: 3,
          reference: 'DEMO-0003',
          title: 'Sample job: quantity rounded up to the billing step',
          customer: 'Demo Customer C (sample data)',
          jobDate: JobDate(2026, 1, 13),
          validUntil: JobDate(2026, 2, 12),
          notes: 'Sample data, not a real job.',
          subtotalPaise: 92500,
          minimumChargePaise: 50000,
          minimumApplied: false,
          totalPaise: 92500,
          lines: <JobLine>[
            JobLine(
              lineNo: 1,
              rateCode: 'labour_hour',
              description: 'Sample line',
              unit: 'hour',
              quantityMilli: 2200,
              billedQuantityMilli: 2500,
              unitRatePaise: 25000,
              amountPaise: 62500,
              minimumApplied: false,
              roundedUpToStep: true,
              clampedAtMaximum: false,
            ),
            JobLine(
              lineNo: 2,
              rateCode: 'delivery_local',
              description: 'Sample line',
              unit: 'trip',
              quantityMilli: 1000,
              billedQuantityMilli: 1000,
              unitRatePaise: 30000,
              amountPaise: 30000,
              minimumApplied: false,
              roundedUpToStep: false,
              clampedAtMaximum: false,
            ),
          ],
        ),
      ];

  @override
  Future<List<Rate>> listRates({bool includeRetired = false}) async {
    final rates = _rates.where((r) => includeRetired || r.active).toList()
      ..sort((a, b) => a.code.compareTo(b.code));
    return rates;
  }

  @override
  Future<Rate> updateRate(String code, RateUpdate update) async {
    final index = _rates.indexWhere((r) => r.code == code);
    if (index < 0) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    final errs = validateRateUpdate(update);
    if (errs.isNotEmpty) {
      throw ApiException(400, errs);
    }
    // Any write is the shopkeeper's, permanently. Nothing here ever sets a row
    // back to Source.seed.
    final updated = _rates[index].copyWith(
      label: update.label,
      unit: update.unit,
      ratePaise: update.ratePaise,
      minQtyMilli: update.minQtyMilli,
      stepQtyMilli: update.stepQtyMilli,
      maxQtyMilli: update.maxQtyMilli,
      source: Source.user,
    );
    _rates[index] = updated;
    return updated;
  }

  @override
  Future<Rate> setRateActive(String code, {required bool active}) async {
    final index = _rates.indexWhere((r) => r.code == code);
    if (index < 0) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    final updated = _rates[index].copyWith(active: active, source: Source.user);
    _rates[index] = updated;
    return updated;
  }

  @override
  Future<List<Setting>> listSettings() async {
    final settings = List<Setting>.from(_settings)
      ..sort((a, b) => a.key.compareTo(b.key));
    return settings;
  }

  @override
  Future<Setting> updateSetting(String key, int valueInt) async {
    final index = _settings.indexWhere((s) => s.key == key);
    if (index < 0) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    if (valueInt < 0) {
      throw ApiException(400, <String, String>{
        'valueInt': 'This value cannot be negative.',
      });
    }
    final updated =
        _settings[index].copyWith(valueInt: valueInt, source: Source.user);
    _settings[index] = updated;
    return updated;
  }

  @override
  Future<Quote> estimate({
    required String jobDate,
    required List<LineDraft> lines,
  }) async {
    final date = JobDate.tryParse(jobDate);
    final errs = <String, String>{};
    if (date == null) {
      errs['jobDate'] = 'Job date must be YYYY-MM-DD.';
    }
    if (lines.isEmpty) {
      errs['lines'] = 'A job needs at least one line item.';
    }
    if (errs.isNotEmpty) {
      throw ApiException(400, errs);
    }
    return priceJob(_quoteInput(date!, lines));
  }

  @override
  Future<List<Job>> listJobs({int limit = 0}) async {
    final jobs = List<Job>.from(_jobs)
      ..sort((a, b) {
        final byDate = b.jobDate.toString().compareTo(a.jobDate.toString());
        return byDate != 0 ? byDate : b.id.compareTo(a.id);
      });
    // Lines belong to getJob; listJobs returns the heads only, as the service
    // does, so a screen cannot come to depend on lines it will not be given.
    final heads = jobs.map(_withoutLines).toList();
    if (limit > 0 && heads.length > limit) {
      return heads.sublist(0, limit);
    }
    return heads;
  }

  @override
  Future<Job> getJob(int id) async {
    final index = _jobs.indexWhere((j) => j.id == id);
    if (index < 0) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    return _jobs[index];
  }

  @override
  Future<Job> createJob(JobDraft draft) async {
    final errs = validateJobDraft(draft);
    if (_jobs.any((j) => j.reference == draft.reference)) {
      errs.putIfAbsent(
        'reference',
        () => 'A job with this reference already exists.',
      );
    }
    for (var i = 0; i < draft.lines.length; i++) {
      if (!_rates.any(
        (r) => r.code == draft.lines[i].rateCode && r.active,
      )) {
        errs.putIfAbsent(
          'lines[$i].rateCode',
          () => 'There is no rate with this code on the rate card.',
        );
      }
    }
    if (errs.isNotEmpty) {
      throw ApiException(400, errs);
    }

    final quote = priceJob(_quoteInput(draft.jobDate, draft.lines));
    if (!quote.ok) {
      throw ApiException(400, <String, String>{'lines': quote.note});
    }
    for (var i = 0; i < quote.lines.length; i++) {
      if (quote.lines[i].notBillable) {
        throw ApiException(400, <String, String>{
          'lines[$i].quantityMilli':
              'This rate cannot be billed at any quantity; check its maximum '
                  'on the rate card.',
        });
      }
    }

    final job = Job(
      id: _nextJobId++,
      reference: draft.reference,
      title: draft.title,
      customer: draft.customer,
      jobDate: draft.jobDate,
      validUntil: quote.validUntil,
      notes: draft.notes,
      subtotalPaise: quote.subtotalPaise,
      minimumChargePaise: quote.minimumChargePaise,
      minimumApplied: quote.minimumApplied,
      totalPaise: quote.totalPaise,
      lines: quote.lines
          .map((l) => JobLine(
                lineNo: l.lineNo,
                rateCode: l.rateCode,
                description: l.description,
                unit: l.unit,
                quantityMilli: l.quantityMilli,
                billedQuantityMilli: l.billedQuantityMilli,
                unitRatePaise: l.unitRatePaise,
                amountPaise: l.amountPaise,
                minimumApplied: l.minimumApplied,
                roundedUpToStep: l.roundedUpToStep,
                clampedAtMaximum: l.clampedAtMaximum,
              ))
          .toList(),
    );
    _jobs.add(job);
    return job;
  }

  /// Resolves requested lines against the rate card, exactly as the Go handler
  /// does: a line naming a rate the shop does not have, or a retired one, is
  /// dropped rather than priced at a guess.
  QuoteInput _quoteInput(JobDate date, List<LineDraft> lines) {
    final byCode = <String, Rate>{
      for (final r in _rates.where((r) => r.active)) r.code: r,
    };
    final inputs = <QuoteLineInput>[];
    for (final line in lines) {
      final rate = byCode[line.rateCode];
      if (rate == null) {
        continue;
      }
      inputs.add(QuoteLineInput(
        rate: rate,
        description: line.description,
        quantityMilli: line.quantityMilli,
      ));
    }
    return QuoteInput(
      jobDate: date,
      settings: PricingSettings.from(_settings),
      lines: inputs,
    );
  }

  Job _withoutLines(Job j) => Job(
        id: j.id,
        reference: j.reference,
        title: j.title,
        customer: j.customer,
        jobDate: j.jobDate,
        validUntil: j.validUntil,
        notes: j.notes,
        subtotalPaise: j.subtotalPaise,
        minimumChargePaise: j.minimumChargePaise,
        minimumApplied: j.minimumApplied,
        totalPaise: j.totalPaise,
        lines: const <JobLine>[],
      );
}
