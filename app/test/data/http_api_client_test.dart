import 'dart:convert';

import 'package:crossread_app/data/api_client.dart';
import 'package:crossread_app/data/http_api_client.dart';
import 'package:crossread_app/domain/date.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

/// The HTTP client against the service's actual routes and bodies.
///
/// The service decodes with DisallowUnknownFields, so a body carrying a field
/// it does not know is a 400 rather than an ignored key: what this client
/// sends has to be exactly what backend/api/dto.go declares. These tests hold
/// the two together without a database or a running binary.
void main() {
  late http.Request seen;

  http.Response ok(Object body) => http.Response(
        jsonEncode(body),
        200,
        headers: <String, String>{'content-type': 'application/json'},
      );

  HttpApiClient clientReturning(
    http.Response Function(http.Request request) handler,
  ) =>
      HttpApiClient(
        baseUrl: 'http://127.0.0.1:8080',
        client: MockClient((request) async {
          seen = request;
          return handler(request);
        }),
      );

  /// One rate exactly as backend/api/dto.go renders it.
  Map<String, dynamic> rateJson({String source = 'seed'}) => <String, dynamic>{
        'code': 'labour_hour',
        'label': 'Labour, per hour',
        'unit': 'hour',
        'ratePaise': 25000,
        'rateDisplay': '250.00',
        'minQtyMilli': 1000,
        'stepQtyMilli': 500,
        'maxQtyMilli': 12000,
        'active': true,
        'source': source,
        'isDefault': source == 'seed',
      };

  test('the rate card is read from GET /api/rates', () async {
    final client = clientReturning(
      (_) => ok(<String, dynamic>{
        'rates': <dynamic>[rateJson()],
      }),
    );
    final rates = await client.listRates();

    expect(seen.method, 'GET');
    expect(seen.url.path, '/api/rates');
    expect(seen.url.queryParameters, isEmpty);
    expect(seen.headers['X-Profile-Id'], '1');
    expect(rates.single.code, 'labour_hour');
    expect(rates.single.ratePaise, 25000);
    expect(rates.single.source, Source.seed,
        reason: 'the wire carries provenance so the screen can show it');
  });

  test('retired rows are asked for by the query the service reads', () async {
    final client =
        clientReturning((_) => ok(<String, dynamic>{'rates': <dynamic>[]}));
    await client.listRates(includeRetired: true);
    expect(seen.url.queryParameters, <String, String>{'includeRetired': 'true'});
  });

  test('an edit is a PUT of exactly the fields the service declares', () async {
    final client = clientReturning((_) => ok(rateJson(source: 'user')));
    final saved = await client.updateRate(
      'labour_hour',
      const RateUpdate(
        label: 'Labour, per hour',
        unit: 'hour',
        ratePaise: 30000,
        minQtyMilli: 1000,
        stepQtyMilli: 500,
        maxQtyMilli: 12000,
      ),
    );

    expect(seen.method, 'PUT');
    expect(seen.url.path, '/api/rates/labour_hour');
    expect(
      jsonDecode(seen.body) as Map<String, dynamic>,
      <String, dynamic>{
        'label': 'Labour, per hour',
        'unit': 'hour',
        'ratePaise': 30000,
        'minQtyMilli': 1000,
        'stepQtyMilli': 500,
        'maxQtyMilli': 12000,
      },
    );
    expect(saved.source, Source.user);
  });

  test('retiring a rate is a PUT to the /active route', () async {
    final client = clientReturning((_) => ok(rateJson(source: 'user')));
    await client.setRateActive('labour_hour', active: false);
    expect(seen.url.path, '/api/rates/labour_hour/active');
    expect(jsonDecode(seen.body), <String, dynamic>{'active': false});
  });

  test('a setting edit is a PUT of just the value', () async {
    final client = clientReturning((_) => ok(<String, dynamic>{
          'key': 'minimum_job_charge_paise',
          'label': 'Minimum charge for any job',
          'unit': 'paise',
          'valueInt': 60000,
          'source': 'user',
          'isDefault': false,
        }));
    final saved = await client.updateSetting('minimum_job_charge_paise', 60000);
    expect(seen.url.path, '/api/settings/minimum_job_charge_paise');
    expect(jsonDecode(seen.body), <String, dynamic>{'valueInt': 60000});
    expect(saved.valueInt, 60000);
    expect(saved.source, Source.user);
  });

  test('an estimate posts the job date and the lines, and reads the quote back',
      () async {
    final client = clientReturning((_) => ok(<String, dynamic>{
          'lines': <dynamic>[
            <String, dynamic>{
              'lineNo': 1,
              'rateCode': 'labour_hour',
              'label': 'Labour, per hour',
              'description': '',
              'unit': 'hour',
              'quantityMilli': 2200,
              'quantityDisplay': '2.200',
              'billedQuantityMilli': 2500,
              'billedDisplay': '2.500',
              'unitRatePaise': 25000,
              'unitRateDisplay': '250.00',
              'amountPaise': 62500,
              'amountDisplay': '625.00',
              'minimumApplied': false,
              'roundedUpToStep': true,
              'clampedAtMaximum': false,
              'notBillable': false,
            },
          ],
          'subtotalPaise': 62500,
          'subtotalDisplay': '625.00',
          'minimumChargePaise': 50000,
          'minimumChargeDisplay': '500.00',
          'minimumApplied': false,
          'totalPaise': 62500,
          'totalDisplay': '625.00',
          'billableLines': 1,
          'validUntil': '2026-02-12',
          'ok': true,
          'note': '',
        }));

    final quote = await client.estimate(
      jobDate: '2026-01-13',
      lines: const <LineDraft>[
        LineDraft(
            rateCode: 'labour_hour', description: '', quantityMilli: 2200),
      ],
    );

    expect(seen.method, 'POST');
    expect(seen.url.path, '/api/quotes/estimate');
    expect(jsonDecode(seen.body), <String, dynamic>{
      'jobDate': '2026-01-13',
      'lines': <dynamic>[
        <String, dynamic>{
          'rateCode': 'labour_hour',
          'description': '',
          'quantityMilli': 2200,
        },
      ],
    });
    expect(quote.ok, isTrue);
    expect(quote.totalPaise, 62500);
    expect(quote.lines.single.roundedUpToStep, isTrue);
    expect(quote.validUntil.toString(), '2026-02-12');
  });

  test('a saved job is posted whole and read back with its lines', () async {
    final client = clientReturning((_) => http.Response(
          jsonEncode(<String, dynamic>{
            'id': 7,
            'reference': 'JOB-7',
            'title': 'A gate',
            'customer': 'A customer',
            'jobDate': '2026-01-06',
            'validUntil': '2026-02-05',
            'notes': '',
            'subtotalPaise': 112500,
            'subtotalDisplay': '1,125.00',
            'minimumChargePaise': 50000,
            'minimumChargeDisplay': '500.00',
            'minimumApplied': false,
            'totalPaise': 112500,
            'totalDisplay': '1,125.00',
            'source': 'user',
            'lines': <dynamic>[
              <String, dynamic>{
                'lineNo': 1,
                'rateCode': 'labour_hour',
                'description': '',
                'unit': 'hour',
                'quantityMilli': 4500,
                'quantityDisplay': '4.500',
                'billedQuantityMilli': 4500,
                'billedDisplay': '4.500',
                'unitRatePaise': 25000,
                'unitRateDisplay': '250.00',
                'amountPaise': 112500,
                'amountDisplay': '1,125.00',
                'minimumApplied': false,
                'roundedUpToStep': false,
                'clampedAtMaximum': false,
              },
            ],
          }),
          201,
          headers: <String, String>{'content-type': 'application/json'},
        ));

    final job = await client.createJob(JobDraft(
      reference: 'JOB-7',
      title: 'A gate',
      customer: 'A customer',
      jobDate: JobDate.tryParse('2026-01-06')!,
      notes: '',
      lines: const <LineDraft>[
        LineDraft(
            rateCode: 'labour_hour', description: '', quantityMilli: 4500),
      ],
    ));

    expect(seen.url.path, '/api/jobs');
    expect((jsonDecode(seen.body) as Map<String, dynamic>).keys,
        <String>['reference', 'title', 'customer', 'jobDate', 'notes', 'lines']);
    expect(job.id, 7);
    expect(job.totalPaise, 112500);
    expect(job.lines.single.amountPaise, 112500);
    expect(job.isSample, isFalse);
  });

  test('a limit on the job list is sent as the query the service reads',
      () async {
    final client =
        clientReturning((_) => ok(<String, dynamic>{'jobs': <dynamic>[]}));
    await client.listJobs(limit: 20);
    expect(seen.url.path, '/api/jobs');
    expect(seen.url.queryParameters, <String, String>{'limit': '20'});
  });

  test('a refusal is reported against the fields the service named', () async {
    final client = clientReturning((_) => http.Response(
          jsonEncode(<String, dynamic>{
            'errors': <String, String>{
              'reference': 'reference must be between 1 and 40 characters',
              'lines[0].quantityMilli': 'quantity must be greater than zero',
            },
          }),
          400,
          headers: <String, String>{'content-type': 'application/json'},
        ));

    try {
      await client.listRates();
      fail('a 400 was not raised');
    } on ApiException catch (e) {
      expect(e.statusCode, 400);
      expect(e.isUnreachable, isFalse);
      expect(e.forField('reference'), isNotNull);
      expect(e.forField('lines[0].quantityMilli'), isNotNull);
      expect(e.forField('title'), isNull);
    }
  });

  test('a failure with no envelope still says something', () async {
    final client = clientReturning((_) => http.Response('', 500));
    try {
      await client.listRates();
      fail('a 500 was not raised');
    } on ApiException catch (e) {
      expect(e.statusCode, 500);
      expect(e.toString(), isNotEmpty);
    }
  });

  test('a service that is not running is reported as unreachable, not as a '
      'refusal', () async {
    final client = HttpApiClient(
      baseUrl: 'http://127.0.0.1:8080',
      client: MockClient((_) async => throw http.ClientException('refused')),
    );
    try {
      await client.listRates();
      fail('a transport failure was not raised');
    } on ApiException catch (e) {
      expect(e.isUnreachable, isTrue);
      expect(e.toString(), contains('did not answer'));
    }
  });
}
