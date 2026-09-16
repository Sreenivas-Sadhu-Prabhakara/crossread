import 'dart:io';

import 'package:crossread_app/data/demo_api_client.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:flutter_test/flutter_test.dart';

/// The demo adapter is seeded by hand with the values in db/seed/reference.sql.
/// Hand-copied values drift. This test reads the SQL and asserts the adapter
/// carries exactly what the seed carries, so a rate changed in one place and
/// not the other fails here rather than shipping a demo that prices jobs
/// differently from the product.
void main() {
  final seedFile = File('../db/seed/reference.sql');

  test('the reference seed is where the contract says it is', () {
    expect(seedFile.existsSync(), isTrue,
        reason: 'expected ${seedFile.absolute.path} to exist');
  });

  test('every seeded rate reaches the demo adapter unchanged', () async {
    final sql = seedFile.readAsStringSync();
    final seeded = _rowsFor(sql, 'rate_card');
    expect(seeded, isNotEmpty, reason: 'no rate_card rows found in the seed');

    final rates = <String, Rate>{
      for (final r in await DemoApiClient().listRates(includeRetired: true))
        r.code: r,
    };
    expect(rates.length, seeded.length,
        reason: 'the adapter carries a different number of rates than the '
            'seed does');

    for (final row in seeded) {
      // profile_id, code, label, unit, rate_paise, min, step, max, source
      final code = row[1];
      final rate = rates[code];
      expect(rate, isNotNull, reason: 'the adapter has no rate $code');
      expect(rate!.label, row[2]);
      expect(rate.unit, row[3]);
      expect(rate.ratePaise, int.parse(row[4]));
      expect(rate.minQtyMilli, int.parse(row[5]));
      expect(rate.stepQtyMilli, int.parse(row[6]));
      expect(rate.maxQtyMilli, int.parse(row[7]));
      expect(row[8], 'seed',
          reason: 'a reference row must be inserted as seed provenance');
      expect(rate.source, Source.seed,
          reason: 'an untouched seeded rate must read as a shipped default');
    }
  });

  test('every seeded setting reaches the demo adapter unchanged', () async {
    final sql = seedFile.readAsStringSync();
    final seeded = _rowsFor(sql, 'pricing_setting');
    expect(seeded, isNotEmpty);

    final settings = <String, Setting>{
      for (final s in await DemoApiClient().listSettings()) s.key: s,
    };
    expect(settings.length, seeded.length);

    for (final row in seeded) {
      // profile_id, setting_key, label, unit, value_int, source
      final key = row[1];
      final setting = settings[key];
      expect(setting, isNotNull, reason: 'the adapter has no setting $key');
      expect(setting!.label, row[2]);
      expect(setting.unit, row[3]);
      expect(setting.valueInt, int.parse(row[4]));
      expect(row[5], 'seed');
      expect(setting.source, Source.seed);
    }
  });

  test('every statement in the reference seed is a guarded upsert', () {
    // Not "every INSERT": every STATEMENT. Filtering the file down to the
    // statements this test knows how to read means a blanket
    // `UPDATE rate_card SET rate_paise = 30000 WHERE code = 'labour_hour';`
    // appended to the seed is never seen at all — and that statement resets a
    // shopkeeper's own rate on every single start while this test stays green.
    final sql = _withoutComments(seedFile.readAsStringSync());
    final statements = sql
        .split(';')
        .map((s) => s.trim())
        .where((s) => s.isNotEmpty)
        .toList();
    expect(statements, isNotEmpty);

    for (final statement in statements) {
      expect(statement.toUpperCase().startsWith('INSERT INTO'), isTrue,
          reason: 'the reference seed may only contain guarded upserts, and '
              'this is not one: ${statement.substring(0, statement.length.clamp(0, 90))}');
    }

    for (final statement in statements) {
      final table = RegExp(r'INSERT\s+INTO\s+(\w+)').firstMatch(statement)![1]!;
      expect(statement, contains('ON CONFLICT'),
          reason: 'an insert into $table with no ON CONFLICT clause would '
              'fail on the second start');
      expect(statement, contains('DO UPDATE'),
          reason: 'DO NOTHING would freeze every user on the first shipped '
              'default');
      expect(statement, contains('WHERE $table.source = \'seed\''),
          reason: 'without the guard on the target table\'s own source, '
              're-applying the seed would overwrite a figure the shopkeeper '
              'chose');
      // Only the SET list, not the guard that follows it: the guard is
      // required to name source and would otherwise be read as an assignment.
      final setList = statement.substring(
        statement.indexOf('DO UPDATE'),
        statement.lastIndexOf('WHERE'),
      );
      expect(RegExp(r'\bsource\s*=').hasMatch(setList), isFalse,
          reason: 'the DO UPDATE SET list must never assign source');
    }
  });
}

/// [sql] with every `--` comment removed, honouring single-quoted strings.
///
/// The seed's header comment spells the required statement shape out in SQL,
/// semicolon and all, so splitting the raw file on `;` produces fragments that
/// are pure comment — and a filter that drops what does not look like a
/// statement drops the first real statement along with them.
String _withoutComments(String sql) {
  final out = StringBuffer();
  var inString = false;
  for (var i = 0; i < sql.length; i++) {
    final c = sql[i];
    if (inString) {
      out.write(c);
      if (c == "'") {
        inString = false;
      }
      continue;
    }
    if (c == "'") {
      inString = true;
      out.write(c);
    } else if (c == '-' && i + 1 < sql.length && sql[i + 1] == '-') {
      final nl = sql.indexOf('\n', i);
      if (nl < 0) {
        break;
      }
      i = nl - 1;
    } else {
      out.write(c);
    }
  }
  return out.toString();
}

/// Every VALUES tuple inserted into [table], as a list of raw column values
/// with the quotes stripped.
///
/// The split is quote-aware: a seeded label such as
/// `Edge finishing, per running foot` carries a comma, and splitting on commas
/// naively would read it as two columns.
List<List<String>> _rowsFor(String sql, String table) {
  final rows = <List<String>>[];
  final insert = RegExp('INSERT\\s+INTO\\s+$table\\s*\\(');
  for (final match in insert.allMatches(sql)) {
    final valuesIndex = sql.indexOf('VALUES', match.end);
    if (valuesIndex < 0) {
      continue;
    }
    final open = sql.indexOf('(', valuesIndex);
    if (open < 0) {
      continue;
    }
    rows.add(_splitTuple(_readBalanced(sql, open)));
  }
  return rows;
}

/// The text between the parenthesis at [open] and its match, honouring SQL
/// single-quoted strings.
String _readBalanced(String sql, int open) {
  var depth = 0;
  var inString = false;
  for (var i = open; i < sql.length; i++) {
    final c = sql[i];
    if (inString) {
      if (c == "'") {
        inString = false;
      }
      continue;
    }
    if (c == "'") {
      inString = true;
    } else if (c == '(') {
      depth++;
    } else if (c == ')') {
      depth--;
      if (depth == 0) {
        return sql.substring(open + 1, i);
      }
    }
  }
  return '';
}

/// Splits one VALUES tuple on its top-level commas and strips the quotes.
List<String> _splitTuple(String tuple) {
  final out = <String>[];
  final buffer = StringBuffer();
  var inString = false;
  var depth = 0;
  for (var i = 0; i < tuple.length; i++) {
    final c = tuple[i];
    if (inString) {
      if (c == "'") {
        inString = false;
      } else {
        buffer.write(c);
      }
      continue;
    }
    if (c == "'") {
      inString = true;
    } else if (c == '(') {
      depth++;
      buffer.write(c);
    } else if (c == ')') {
      depth--;
      buffer.write(c);
    } else if (c == ',' && depth == 0) {
      out.add(buffer.toString().trim());
      buffer.clear();
    } else {
      buffer.write(c);
    }
  }
  out.add(buffer.toString().trim());
  return out;
}
