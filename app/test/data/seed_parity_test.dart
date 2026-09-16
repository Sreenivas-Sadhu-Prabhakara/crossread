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
}
