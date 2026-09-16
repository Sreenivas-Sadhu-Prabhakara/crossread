import 'dart:io';

import 'package:crossread_app/data/demo_seed.dart';
import 'package:crossread_app/data/reference_seed.dart';
import 'package:crossread_app/domain/evaluate.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:flutter_test/flutter_test.dart';

/// The parity gate.
///
/// The browser demonstration carries its own copy of the corpus and its own
/// engine, because it has no Go binary behind it. A copy that has drifted from
/// db/seed/ is a page that says something about a file which the product does
/// not say, which is the one thing a demonstration must never do. So this test
/// reads the SQL that ships and holds the Dart to it, field by field, and then
/// runs the Dart engine over the sample files and holds what it produces
/// against the findings the Go engine stored for the same bytes.

/// db/seed, relative to app/, which is where `flutter test` runs.
File seedFile(String name) => File('../db/seed/$name');

({String value, int next}) readSqlString(String sql, int start) {
  final buf = StringBuffer();
  var i = start + 1;
  while (i < sql.length) {
    if (sql[i] == "'") {
      if (i + 1 < sql.length && sql[i + 1] == "'") {
        buf.write("'");
        i += 2;
        continue;
      }
      return (value: buf.toString(), next: i + 1);
    }
    buf.write(sql[i]);
    i++;
  }
  return (value: buf.toString(), next: i);
}

List<String> sqlStrings(String statement) {
  final out = <String>[];
  var i = 0;
  while (i < statement.length) {
    if (statement[i] == "'") {
      final read = readSqlString(statement, i);
      out.add(read.value);
      i = read.next;
      continue;
    }
    i++;
  }
  return out;
}

List<String> sqlStatements(String sql) {
  final out = <String>[];
  final buf = StringBuffer();
  var i = 0;
  while (i < sql.length) {
    if (sql[i] == "'") {
      final read = readSqlString(sql, i);
      buf.write("'${read.value.replaceAll("'", "''")}'");
      i = read.next;
      continue;
    }
    if (sql[i] == ';') {
      out.add(buf.toString());
      buf.clear();
      i++;
      continue;
    }
    buf.write(sql[i]);
    i++;
  }
  if (buf.toString().trim().isNotEmpty) out.add(buf.toString());
  return out.where((s) => s.trim().isNotEmpty).toList(growable: false);
}

String stripComments(String sql) {
  final buf = StringBuffer();
  var i = 0;
  while (i < sql.length) {
    if (sql[i] == "'") {
      final read = readSqlString(sql, i);
      buf.write("'${read.value.replaceAll("'", "''")}'");
      i = read.next;
      continue;
    }
    if (sql[i] == '-' && i + 1 < sql.length && sql[i + 1] == '-') {
      final nl = sql.indexOf('\n', i);
      i = nl < 0 ? sql.length : nl;
      continue;
    }
    buf.write(sql[i]);
    i++;
  }
  return buf.toString();
}

void main() {
  test('db/seed/reference.sql and the Dart corpus carry the same consumers', () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, Consumer>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO consumer')) continue;
      final strings = sqlStrings(statement);
      expect(strings.length, greaterThanOrEqualTo(8), reason: statement);
      fromSql[strings[0]] = Consumer(
        code: strings[0],
        label: strings[1],
        valueRegime: strings[2],
        identityRegime: strings[3],
        orderRegime: strings[4],
        fixtureId: strings[5],
        capturedBy: strings[6],
        basis: strings[7],
      );
    }
    expect(fromSql, isNotEmpty,
        reason: 'no INSERT INTO consumer was read out of reference.sql');
    expect(referenceConsumers.length, fromSql.length);
    for (final c in referenceConsumers) {
      final other = fromSql[c.code];
      expect(other, isNotNull, reason: '${c.code} is not in reference.sql');
      expect(c.label, other!.label, reason: '${c.code} label');
      expect(c.valueRegime, other.valueRegime, reason: '${c.code} value regime');
      expect(c.identityRegime, other.identityRegime,
          reason: '${c.code} identity regime');
      expect(c.orderRegime, other.orderRegime, reason: '${c.code} order regime');
      expect(c.fixtureId, other.fixtureId, reason: '${c.code} fixture');
      expect(c.capturedBy, other.capturedBy, reason: '${c.code} captured by');
      expect(c.basis, other.basis, reason: '${c.code} basis');
    }
  });

  test('db/seed/reference.sql and the Dart corpus carry the same rules', () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, Rule>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO divergence_rule')) continue;
      final strings = sqlStrings(statement);
      final tier = RegExp(r"',\s*(\d+),").firstMatch(statement);
      expect(tier, isNotNull, reason: 'no tier in $statement');
      fromSql[strings[0]] = Rule(
        code: strings[0],
        title: strings[1],
        tier: Tier(int.parse(tier!.group(1)!)),
        meaning: strings[2],
        leavesOpen: strings[3],
      );
    }
    expect(fromSql, isNotEmpty);
    expect(referenceRules.length, fromSql.length);
    for (final r in referenceRules) {
      final other = fromSql[r.code];
      expect(other, isNotNull, reason: '${r.code} is not in reference.sql');
      expect(r.title, other!.title, reason: '${r.code} title');
      expect(r.tier.value, other.tier.value, reason: '${r.code} tier');
      expect(r.meaning, other.meaning, reason: '${r.code} meaning');
      expect(r.leavesOpen, other.leavesOpen, reason: '${r.code} leaves open');
    }
  });

  test('db/seed/reference.sql and the Dart settings carry the same values', () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, int>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO read_setting')) continue;
      final strings = sqlStrings(statement);
      final value = RegExp(r"',\s*(\d+),\s*'seed'").firstMatch(statement);
      expect(value, isNotNull, reason: 'no value in $statement');
      fromSql[strings[0]] = int.parse(value!.group(1)!);
    }
    expect(fromSql, isNotEmpty);
    expect(referenceSettings.length, fromSql.length);
    for (final s in referenceSettings) {
      expect(s.valueInt, fromSql[s.key], reason: s.key);
    }
  });

  test('the corpus and the engine know the same rule codes', () {
    final corpus = referenceRules.map((r) => r.code).toSet();
    final engine = RuleCodes.all.toSet();
    expect(corpus.difference(engine), isEmpty,
        reason: 'the corpus carries rules nothing produces');
    expect(engine.difference(corpus), isEmpty,
        reason: 'the engine produces codes the corpus cannot explain');
  });

  test('every shipped consumer is verified and computable', () {
    expect(referenceConsumers.length, 6,
        reason: 'the cap on the menu is six consumers');
    for (final c in referenceConsumers) {
      expect(c.verified, isTrue, reason: '${c.code} ships without a fixture');
      expect(c.computable, isTrue,
          reason: '${c.code} names a regime this build has no engine for');
      expect(c.capturedBy.trim(), isNotEmpty, reason: c.code);
      expect(c.basis.trim(), isNotEmpty, reason: c.code);
    }
  });

  test(
      'the Dart engine produces, for the sample files, the findings '
      'db/seed/demo.sql stored', () {
    final sql = stripComments(seedFile('demo.sql').readAsStringSync());

    // One entry per stored finding: its number, its rule, its consumer, the row
    // and line it is anchored at, how many rows it covers and the sentence it
    // says. Nothing here is a summary of the stored data; it is the stored data.
    final stored = <String, List<String>>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO read_finding')) continue;
      final head = RegExp(
              r"SELECT 1, r\.id, (\d+), '([^']+)', (NULL|'[^']*'), '([^']*)', (\d+), (\d+), '([^']*)', (\d+), (\d+),")
          .firstMatch(statement);
      expect(head, isNotNull, reason: 'cannot read the finding in $statement');
      final ref = RegExp(r"r\.reference = '([^']+)'").firstMatch(statement);
      expect(ref, isNotNull, reason: 'cannot read the run in $statement');
      final strings = sqlStrings(statement);
      // The last two quoted strings in the statement are the run's reference
      // and the rule's code; the detail and the evidence sit before them.
      final detail = strings[strings.length - 4];
      stored.putIfAbsent(ref!.group(1)!, () => <String>[]).add([
        head!.group(1), // finding number
        head.group(2), // rule code
        head.group(3)!.replaceAll("'", ''), // consumer
        head.group(4), // other consumer
        head.group(5), // row
        head.group(6), // line
        head.group(7), // column
        head.group(9), // affected rows
        detail,
      ].join(' | '));
    }
    expect(stored, isNotEmpty,
        reason: 'no INSERT INTO read_finding was read out of demo.sql');

    final rules = <String, Rule>{for (final r in referenceRules) r.code: r};
    final settings = ReadSettings.from(referenceSettings);
    var sawFindings = false;
    var sawAClean = false;

    for (final sample in demoSamples) {
      final report = evaluate(
        ReadRequest(
          source: sample.source,
          filename: sample.filename,
          keyColumn: sample.keyColumn,
          page: sample.page,
        ),
        referenceConsumers,
        rules,
        settings,
      );
      final got = <String>[
        for (final f in report.findings)
          [
            '${f.findingNo}',
            f.ruleCode,
            f.consumerCode.isEmpty ? 'NULL' : f.consumerCode,
            f.otherConsumer,
            '${f.row}',
            '${f.line}',
            f.column,
            '${f.affectedRows}',
            f.detail,
          ].join(' | '),
      ];
      expect(got, stored[sample.reference] ?? <String>[],
          reason: '${sample.reference} (${sample.filename})');
      if (got.isEmpty) {
        sawAClean = true;
      } else {
        sawFindings = true;
      }
    }

    // Both halves have to have been exercised, or an empty stored list and an
    // empty produced list would agree for no reason.
    expect(sawFindings, isTrue);
    expect(sawAClean, isTrue);
  });

  test('every sample carries the marker that says it is made up', () {
    expect(demoSamples, isNotEmpty);
    for (final sample in demoSamples) {
      expect(sample.reference, startsWith(sampleReferencePrefix),
          reason: sample.reference);
    }
    // And the marker is the same string the SQL uses. A marker that matches the
    // constant but not the rows is a marker that means nothing.
    final sql = seedFile('demo.sql').readAsStringSync();
    expect(sql, contains("'${sampleReferencePrefix}0001'"));
  });

  test('a real run cannot be saved under the sample marker', () {
    final errors = RunDraft(
      reference: '${sampleReferencePrefix}9999',
      title: 'mine',
      filename: 'mine.csv',
      runDate: '2026-03-01',
      source: 'id\n1\n2\n',
    ).validate();
    expect(errors['reference'], isNotNull);
  });

  // The other parity gate on the corpus, and the one that decides whether a
  // consumer counts as captured at all.
  //
  // The browser demonstration evaluates in Dart, so it needs its own copy of
  // "which golden file was captured against which reading rule". A copy that
  // has drifted would have the demo calling a consumer verified where the
  // product does not, or the other way round. This reads the Go table out of
  // backend/domain/consumer.go, resolves the regime constants against their own
  // declarations in the same file, and holds the Dart map to the result.
  test('backend/domain and the Dart corpus agree on what each fixture captured',
      () {
    final src = File('../backend/domain/consumer.go').readAsStringSync();

    // The regime constants, read from their declarations rather than assumed.
    final constants = <String, String>{};
    for (final m in RegExp(
            r'^\s*(Value[A-Za-z0-9]+|Identity[A-Za-z0-9]+|Order[A-Za-z0-9]+)\s+'
            r'(?:ValueRegime|IdentityRegime|OrderRegime)\s*=\s*"([^"]+)"',
            multiLine: true)
        .allMatches(src)) {
      constants[m.group(1)!] = m.group(2)!;
    }
    expect(constants, isNotEmpty,
        reason: 'no regime constant could be read out of consumer.go');

    final block = RegExp(r'var shippedFixtures = map\[string\]FixtureRegimes\{(.*?)\n\}',
            dotAll: true)
        .firstMatch(src);
    expect(block, isNotNull,
        reason: 'no shippedFixtures table could be read out of consumer.go');

    final fromGo = <String, FixtureRegimes>{};
    for (final m in RegExp(r'"([^"]+)":\s*\{\s*([A-Za-z0-9]+),\s*([A-Za-z0-9]+),\s*([A-Za-z0-9]+)\s*\}')
        .allMatches(block!.group(1)!)) {
      for (var g = 2; g <= 4; g++) {
        expect(constants[m.group(g)!], isNotNull,
            reason: '${m.group(g)} is not a regime constant in consumer.go');
      }
      fromGo[m.group(1)!] = FixtureRegimes(constants[m.group(2)!]!,
          constants[m.group(3)!]!, constants[m.group(4)!]!);
    }
    expect(fromGo, isNotEmpty,
        reason: 'no fixture could be read out of the shippedFixtures table');

    expect(shippedFixtures.keys.toList()..sort(), fromGo.keys.toList()..sort());
    for (final entry in fromGo.entries) {
      final mine = shippedFixtures[entry.key]!;
      expect(mine.value, entry.value.value, reason: '${entry.key} value regime');
      expect(mine.identity, entry.value.identity,
          reason: '${entry.key} identity regime');
      expect(mine.order, entry.value.order, reason: '${entry.key} order regime');
    }

    // And the corpus the demonstration actually ships is verified against it,
    // so the demo does not start with every consumer out of the headline.
    for (final c in referenceConsumers) {
      expect(c.verified, isTrue,
          reason: '${c.code} ships unverified in the browser demonstration');
      expect(c.fixtureMismatch, isFalse, reason: '${c.code} fixture mismatch');
    }
  });

  // The reviewer's edit, in the demonstration: a user rewrites all three
  // reading rules and keeps the fixture name and capture note the shipped row
  // came with. The row used to go on reporting itself verified, so the
  // consumers screen went on printing "Captured with <engines>, replayed on
  // every test run from <file>" over a rule nobody ever ran.
  test('a consumer whose reading rule was rewritten loses its capture', () {
    final shipped =
        referenceConsumers.firstWhere((Consumer c) => c.code == 'bytes_exact');
    expect(shipped.verified, isTrue);

    final edited = shipped.copyWith(
      valueRegime: ValueRegime.ieee754,
      identityRegime: IdentityRegime.value,
      orderRegime: OrderRegime.value,
      basis: 'totally different rule now',
    );
    expect(edited.fixtureId, shipped.fixtureId,
        reason: 'the edit is meant to keep the fixture name, as the user sent it');
    expect(edited.verified, isFalse,
        reason: 'a rewritten reading rule still claims a capture stands behind it');
    expect(edited.fixtureMismatch, isTrue);

    // A fixture name this build does not ship is not a capture either.
    expect(shipped.copyWith(fixtureId: 'fixture_bytes_exact_v2.json').verified,
        isFalse);
    // An empty name is the plain unverified case, not a mismatch.
    expect(shipped.copyWith(fixtureId: '').fixtureMismatch, isFalse);
    // And the edit that is allowed leaves the capture standing.
    expect(shipped.copyWith(label: 'my name for it').verified, isTrue);
  });
}
