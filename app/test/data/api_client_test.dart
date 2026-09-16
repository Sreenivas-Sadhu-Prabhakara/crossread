import 'dart:convert';

import 'package:crossread_app/data/api_client.dart';
import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/data/http_api_client.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

/// The two clients behind the one interface.
///
/// The demonstration's client is exercised as a service in its own right,
/// because it is one; the HTTP client is exercised against a stub so that the
/// shape of every request and the handling of every failure is pinned without a
/// server.

void main() {
  group('the demonstration client', () {
    test('ships the corpus the SQL ships', () async {
      final client = DemoApiClient();
      expect((await client.listConsumers()).length, 6);
      expect((await client.listRules()).length, RuleCodes.all.length);
      expect((await client.listSettings()).length, 6);
    });

    test('carries the sample runs, all of them marked as made up', () async {
      final client = DemoApiClient();
      final runs = await client.listRuns();
      expect(runs.length, 3);
      for (final r in runs) {
        expect(r.isSample, isTrue, reason: r.reference);
      }
      // The list is a list: the file and the findings are on the one call that
      // returns a single run.
      expect(runs.first.sourceText, isEmpty);
      expect(runs.first.findings, isEmpty);
      final full = await client.getRun(runs.first.id);
      expect(full.sourceText, isNotEmpty);
    });

    test('retiring a consumer changes what the next read says', () async {
      final client = DemoApiClient();
      const source = 'id\n9007199254740993\n9007199254740992\n';
      final before = await client.read(filename: 'f.csv', source: source, keyColumn: 'id');
      expect(before.findingCount, greaterThan(0));

      await client.setConsumerActive('ieee754', active: false);
      await client.setConsumerActive('sig15', active: false);
      final after = await client.read(filename: 'f.csv', source: source, keyColumn: 'id');
      expect(after.findingCount, lessThan(before.findingCount));
      expect(after.consumersConsidered, 4);
    });

    test('an edit marks the row as the reader\'s own, permanently', () async {
      final client = DemoApiClient();
      final updated = await client.updateConsumer(
        'int64',
        const ConsumerUpdate(
          label: 'My own name',
          valueRegime: ValueRegime.int64,
          identityRegime: IdentityRegime.value,
          orderRegime: OrderRegime.value,
          basis: 'my own words',
          fixtureId: 'fixture_int64.json',
        ),
      );
      expect(updated.source, Source.user);
      expect(updated.source.isDefault, isFalse);
    });

    test('an edit naming a rule with no engine is refused', () async {
      final client = DemoApiClient();
      await expectLater(
        client.updateConsumer(
          'int64',
          const ConsumerUpdate(
            label: 'x', valueRegime: 'float128',
            identityRegime: IdentityRegime.value,
            orderRegime: OrderRegime.value, basis: 'x',
          ),
        ),
        throwsA(isA<ApiException>()),
      );
    });

    test('a duplicate reference is refused', () async {
      final client = DemoApiClient();
      const draft = RunDraft(
        reference: 'RUN-0001', title: 'One', filename: 'a.csv',
        runDate: '2026-03-02', source: 'id\n1\n2\n', keyColumn: 'id',
      );
      await client.createRun(draft);
      await expectLater(client.createRun(draft), throwsA(isA<ApiException>()));
    });
  });

  group('the HTTP client', () {
    test('asks for what it says it asks for', () async {
      late http.Request seen;
      final client = HttpApiClient(
        client: MockClient((request) async {
          seen = request;
          return http.Response(
              jsonEncode({
                'report': _reportJson,
              }),
              200,
              headers: {'content-type': 'application/json'});
        }),
      );
      final report = await client.read(
        filename: 'orders.csv',
        source: 'id\n1\n2\n',
        keyColumn: 'id',
        page: const PageConfig(
            mode: PageMode.split, size: 2,
            sortConsumer: 'ascii_ci', cursorConsumer: 'bytes_exact'),
      );
      expect(seen.method, 'POST');
      expect(seen.url.path, '/api/reads');
      final sent = jsonDecode(seen.body) as Map<String, dynamic>;
      expect(sent['keyColumn'], 'id');
      expect(sent['pageMode'], 'split');
      expect(sent['sortConsumer'], 'ascii_ci');
      expect(report.rowCount, 2);
    });

    test('a refusal comes back with the field the service named', () async {
      final client = HttpApiClient(
        client: MockClient((request) async => http.Response(
            jsonEncode({
              'errors': {'reference': 'a reference is needed'}
            }),
            400,
            headers: {'content-type': 'application/json'})),
      );
      try {
        await client.createRun(const RunDraft(
          reference: '', title: 'x', filename: 'a.csv',
          runDate: '2026-03-02', source: 'id\n1\n',
        ));
        fail('it was accepted');
      } on ApiException catch (error) {
        expect(error.statusCode, 400);
        expect(error.forField('reference'), 'a reference is needed');
        expect(error.isUnreachable, isFalse);
      }
    });

    test('a service that cannot be reached says so, and names no field',
        () async {
      final client = HttpApiClient(
        client: MockClient((request) async => throw Exception('connection refused')),
      );
      try {
        await client.listConsumers();
        fail('it answered');
      } on ApiException catch (error) {
        expect(error.isUnreachable, isTrue);
        expect(error.forField('request'), contains('could not be reached'));
      }
    });
  });
}

const Map<String, dynamic> _reportJson = {
  'filename': 'orders.csv',
  'delimiter': 'comma',
  'keyColumn': 'id',
  'keyColumnUsed': 'id',
  'keyColumnNote': '',
  'lineCount': 3,
  'rowCount': 2,
  'columnCount': 1,
  'distinctKeys': 2,
  'consumersConsidered': 6,
  'consumersVerified': 6,
  'rulesConsidered': 17,
  'findings': <dynamic>[],
  'consequences': <dynamic>[],
  'excludedFromRollup': 0,
  'tierCounts': <String, dynamic>{},
  'findingCount': 0,
  'clean': true,
  'truncated': false,
  'truncatedAt': 0,
  'tooLarge': false,
  'sizeBytes': 10,
  'limitBytes': 2000000,
  'tooManyRows': false,
  'rowLimit': 200000,
  'unreadable': false,
  'unreadableReason': '',
  'notComparable': false,
  'pageMode': 'off',
  'pageSize': 100,
  'sortConsumer': '',
  'cursorConsumer': '',
  'pageNote': '',
  'text': '',
};
