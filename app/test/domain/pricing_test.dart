import 'package:crossread_app/domain/date.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:crossread_app/domain/pricing.dart';
import 'package:flutter_test/flutter_test.dart';

/// The parity suite.
///
/// Every case below is copied from backend/domain/pricing_test.go: the same
/// inputs, the same expected outputs, to the paise. The demo build prices jobs
/// with this Dart code and the real binary prices them with the Go code, so if
/// the two ever disagree the demo would show a figure the product would not,
/// and these tests are what stops that shipping.

Rate _labourHour() => const Rate(
      code: 'labour_hour',
      label: 'Labour, per hour',
      unit: 'hour',
      ratePaise: 25000,
      minQtyMilli: 1000,
      stepQtyMilli: 500,
      maxQtyMilli: 12000,
      active: true,
      source: Source.seed,
    );

Rate _rate(String code, int ratePaise, int min, int step, int max) => Rate(
      code: code,
      label: code,
      unit: 'unit',
      ratePaise: ratePaise,
      minQtyMilli: min,
      stepQtyMilli: step,
      maxQtyMilli: max,
      active: true,
      source: Source.seed,
    );

const PricingSettings _demoSettings =
    PricingSettings(minimumJobChargePaise: 50000, quoteValidityDays: 30);

void main() {
  group('billQuantity covers every branch that can reach a boundary', () {
    final wide = _labourHour().copyWith(minQtyMilli: 0, maxQtyMilli: 1000000);
    final stepPastMax = _labourHour().copyWith(maxQtyMilli: 11800);
    final minAboveMax =
        _labourHour().copyWith(minQtyMilli: 8000, maxQtyMilli: 4000);
    final zeroMax = _labourHour().copyWith(minQtyMilli: 0, maxQtyMilli: 0);
    final noStep = _labourHour().copyWith(stepQtyMilli: 0);

    final cases = <String, List<Object>>{
      // name: [rate, requested, billed, notBillable, clamped, minimum, step]
      'exact multiple inside the bounds is billed as asked': <Object>[
        _labourHour(), 4500, 4500, false, false, false, false,
      ],
      'part of a step rounds up to the next step': <Object>[
        _labourHour(), 2200, 2500, false, false, false, true,
      ],
      'below the minimum is raised to the minimum, and the step flag does not '
          'also claim it': <Object>[
        _labourHour(), 200, 1000, false, false, true, false,
      ],
      'exactly the minimum is not reported as adjusted': <Object>[
        _labourHour(), 1000, 1000, false, false, false, false,
      ],
      'above the maximum is clamped at the maximum': <Object>[
        _labourHour(), 20000, 12000, false, true, false, false,
      ],
      'exactly the maximum is not reported as clamped': <Object>[
        _labourHour(), 12000, 12000, false, false, false, false,
      ],
      'step rounding that crosses the maximum reports the clamp, not the step':
          <Object>[stepPastMax, 11700, 11800, false, true, false, false],
      'a maximum below the minimum reports the clamp, not the minimum':
          <Object>[minAboveMax, 1000, 4000, false, true, false, false],
      'zero is not billable': <Object>[
        _labourHour(), 0, 0, true, false, false, false,
      ],
      'a negative quantity is not billable and no minimum is invented for it':
          <Object>[_labourHour(), -500, 0, true, false, false, false],
      'a rate whose maximum is zero bills nothing rather than zero units at a '
          'price': <Object>[zeroMax, 3000, 0, true, false, false, false],
      'a rate with no billing step falls back to thousandths rather than '
          'dividing by zero': <Object>[
        noStep, 2201, 2201, false, false, false, false,
      ],
      'a rate with no minimum bills the exact quantity': <Object>[
        wide, 500, 500, false, false, false, false,
      ],
    };

    cases.forEach((name, spec) {
      test(name, () {
        final got = billQuantity(spec[0] as Rate, spec[1] as int);
        expect(got.billedMilli, spec[2], reason: 'billed');
        expect(got.notBillable, spec[3], reason: 'notBillable');
        expect(got.clampedAtMaximum, spec[4], reason: 'clampedAtMaximum');
        expect(got.minimumApplied, spec[5], reason: 'minimumApplied');
        expect(got.roundedUpToStep, spec[6], reason: 'roundedUpToStep');

        final flags = <bool>[
          got.notBillable,
          got.clampedAtMaximum,
          got.minimumApplied,
          got.roundedUpToStep,
        ].where((f) => f).length;
        expect(flags, lessThanOrEqualTo(1),
            reason: 'only the rule that decided the number may be flagged');
        if (got.notBillable) {
          expect(got.billedMilli, 0);
        }
      });
    });
  });

  group('lineAmountPaise matches the Go fixtures', () {
    final cases = <String, List<int>>{
      'three sheets at 1200.00': <int>[3000, 120000, 360000],
      'four and a half hours at 250.00': <int>[4500, 25000, 112500],
      'eighteen feet at 40.00': <int>[18000, 4000, 72000],
      'one whole unit': <int>[1000, 12345, 12345],
      'a fraction of a paisa is dropped, never rounded up': <int>[1, 1, 0],
      'a third of a unit truncates downwards': <int>[333, 100, 33],
      'zero quantity is zero money': <int>[0, 25000, 0],
      'a free rate is zero money': <int>[4500, 0, 0],
    };
    cases.forEach((name, spec) {
      test(name, () {
        expect(lineAmountPaise(spec[0], spec[1]), spec[2]);
      });
    });
  });

  group('priceJob reproduces the figures stored in db/seed/demo.sql', () {
    final sheet = _rate('material_sheet', 120000, 1000, 1000, 100000);
    final labour = _labourHour();
    final edge = _rate('edge_finish_ft', 4000, 1000, 1000, 500000);
    final delivery = _rate('delivery_local', 30000, 1000, 1000, 10000);

    test('DEMO-0001 three lines, comfortably over the minimum', () {
      final q = priceJob(QuoteInput(
        jobDate: JobDate.tryParse('2026-01-06')!,
        settings: _demoSettings,
        lines: <QuoteLineInput>[
          QuoteLineInput(rate: sheet, quantityMilli: 3000),
          QuoteLineInput(rate: labour, quantityMilli: 4500),
          QuoteLineInput(rate: edge, quantityMilli: 18000),
        ],
      ));
      expect(q.ok, isTrue, reason: q.note);
      expect(q.subtotalPaise, 544500);
      expect(q.totalPaise, 544500);
      expect(q.minimumApplied, isFalse);
      expect(q.validUntil.toString(), '2026-02-05');
      expect(q.billableLines, 3);
    });

    test('DEMO-0002 one small line, raised to the minimum charge', () {
      final q = priceJob(QuoteInput(
        jobDate: JobDate.tryParse('2026-01-09')!,
        settings: _demoSettings,
        lines: <QuoteLineInput>[
          QuoteLineInput(rate: labour, quantityMilli: 1000),
        ],
      ));
      expect(q.ok, isTrue, reason: q.note);
      expect(q.subtotalPaise, 25000);
      expect(q.totalPaise, 50000);
      expect(q.minimumApplied, isTrue);
      expect(q.validUntil.toString(), '2026-02-08');
    });

    test('DEMO-0003 a quantity rounded up to the billing step', () {
      final q = priceJob(QuoteInput(
        jobDate: JobDate.tryParse('2026-01-13')!,
        settings: _demoSettings,
        lines: <QuoteLineInput>[
          QuoteLineInput(rate: labour, quantityMilli: 2200),
          QuoteLineInput(rate: delivery, quantityMilli: 1000),
        ],
      ));
      expect(q.ok, isTrue, reason: q.note);
      expect(q.subtotalPaise, 92500);
      expect(q.totalPaise, 92500);
      expect(q.minimumApplied, isFalse);
      expect(q.validUntil.toString(), '2026-02-12');
      expect(q.lines.first.roundedUpToStep, isTrue);
      expect(q.lines.first.billedQuantityMilli, 2500);
    });
  });

  group('degenerate inputs render a neutral state, never a price', () {
    final jobDate = JobDate.tryParse('2026-01-06')!;

    final cases = <String, List<QuoteLineInput>>{
      'an empty line list': <QuoteLineInput>[],
    };

    cases.forEach((name, lines) {
      test(name, () {
        final q = priceJob(QuoteInput(
            jobDate: jobDate, settings: _demoSettings, lines: lines));
        expect(q.ok, isFalse);
        expect(q.note, noteNoLines);
        expect(q.totalPaise, 0);
        expect(q.minimumApplied, isFalse);
        expect(q.billableLines, 0);
      });
    });

    test('every line has a zero quantity', () {
      final q = priceJob(QuoteInput(
        jobDate: jobDate,
        settings: _demoSettings,
        lines: <QuoteLineInput>[
          QuoteLineInput(rate: _labourHour(), quantityMilli: 0),
          QuoteLineInput(rate: _labourHour(), quantityMilli: -3),
        ],
      ));
      expect(q.ok, isFalse);
      expect(q.note, noteNothingToBill);
      expect(q.totalPaise, 0);
      expect(q.minimumApplied, isFalse,
          reason: 'the minimum charge must not be applied to a job with '
              'nothing billable on it');
    });

    test('the only line is on a rate whose maximum is zero', () {
      final q = priceJob(QuoteInput(
        jobDate: jobDate,
        settings: _demoSettings,
        lines: <QuoteLineInput>[
          QuoteLineInput(
              rate: _rate('dead', 25000, 0, 1000, 0), quantityMilli: 5000),
        ],
      ));
      expect(q.ok, isFalse);
      expect(q.note, noteNothingToBill);
      expect(q.totalPaise, 0);
    });
  });

  test('an unbillable line is kept on the quote and flagged', () {
    final q = priceJob(QuoteInput(
      jobDate: JobDate.tryParse('2026-01-06')!,
      settings: _demoSettings,
      lines: <QuoteLineInput>[
        QuoteLineInput(rate: _labourHour(), quantityMilli: 4500),
        QuoteLineInput(
            rate: _rate('dead', 25000, 0, 1000, 0), quantityMilli: 5000),
      ],
    ));
    expect(q.ok, isTrue, reason: q.note);
    expect(q.lines.length, 2);
    expect(q.lines[1].notBillable, isTrue);
    expect(q.lines[1].amountPaise, 0);
    expect(q.billableLines, 1);
    expect(q.subtotalPaise, 112500);
  });

  test('a shop with no minimum charge is not given one', () {
    final q = priceJob(QuoteInput(
      jobDate: JobDate.tryParse('2026-01-06')!,
      settings: const PricingSettings(),
      lines: <QuoteLineInput>[
        QuoteLineInput(rate: _labourHour(), quantityMilli: 1000),
      ],
    ));
    expect(q.ok, isTrue);
    expect(q.minimumApplied, isFalse);
    expect(q.totalPaise, 25000);
    expect(q.validUntil.toString(), '2026-01-06',
        reason: 'with no validity setting a quote must not outlive its own '
            'date');
  });

  test('a subtotal exactly at the minimum is not reported as raised', () {
    final q = priceJob(QuoteInput(
      jobDate: JobDate.tryParse('2026-01-06')!,
      settings: const PricingSettings(minimumJobChargePaise: 25000),
      lines: <QuoteLineInput>[
        QuoteLineInput(rate: _labourHour(), quantityMilli: 1000),
      ],
    ));
    expect(q.minimumApplied, isFalse);
    expect(q.totalPaise, 25000);
  });

  group('PricingSettings.from resolves the stored rows', () {
    test('nothing seeded yet', () {
      final s = PricingSettings.from(const <Setting>[]);
      expect(s.minimumJobChargePaise, 0);
      expect(s.quoteValidityDays, 0);
    });

    test('both settings present', () {
      final s = PricingSettings.from(const <Setting>[
        Setting(
            key: settingMinimumJobChargePaise,
            label: '',
            unit: 'paise',
            valueInt: 50000,
            source: Source.seed),
        Setting(
            key: settingQuoteValidityDays,
            label: '',
            unit: 'days',
            valueInt: 30,
            source: Source.seed),
      ]);
      expect(s.minimumJobChargePaise, 50000);
      expect(s.quoteValidityDays, 30);
    });

    test('an unknown key is ignored rather than guessed at', () {
      final s = PricingSettings.from(const <Setting>[
        Setting(
            key: 'something_else',
            label: '',
            unit: '',
            valueInt: 99,
            source: Source.seed),
      ]);
      expect(s.minimumJobChargePaise, 0);
      expect(s.quoteValidityDays, 0);
    });
  });
}
