import 'package:crossread_app/data/reference_seed.dart';
import 'package:crossread_app/domain/decimal.dart';
import 'package:crossread_app/domain/delimited.dart';
import 'package:crossread_app/domain/evaluate.dart';
import 'package:crossread_app/domain/models.dart';
import 'package:crossread_app/domain/pagination.dart';
import 'package:crossread_app/domain/regime.dart';
import 'package:flutter_test/flutter_test.dart';

/// The Dart engine on its own.
///
/// app/test/data/seed_parity_test.dart proves it agrees with the Go one over
/// the sample files; these are the cases that would be awkward to put in a
/// sample file and that the browser build has to get right anyway.

Map<String, Rule> get _rules => {for (final r in referenceRules) r.code: r};

Report read(String source, {String key = '', PageConfig page = const PageConfig()}) =>
    evaluate(
      ReadRequest(source: source, filename: 'f.csv', keyColumn: key, page: page),
      referenceConsumers,
      _rules,
      ReadSettings.from(referenceSettings),
    );

Set<String> codesOf(Report r) => {for (final f in r.findings) f.ruleCode};

void main() {
  group('the exact numeral', () {
    test('reads what a file carries and refuses what it does not', () {
      expect(parseDecimal('1.10')!.plain(), '1.1');
      expect(parseDecimal('007')!.plain(), '7');
      expect(parseDecimal('1e3')!.plain(), '1000');
      expect(parseDecimal('.5')!.plain(), '0.5');
      expect(parseDecimal('-0')!.plain(), '0');
      for (final bad in ['', 'abc', '1.2.3', '1e', 'Infinity', 'NaN', '0x1p3', '1,5']) {
        expect(parseDecimal(bad), isNull, reason: bad);
      }
    });

    test('compares numbers and not spellings', () {
      expect(parseDecimal('1.10')!.equalTo(parseDecimal('1.1')!), isTrue);
      expect(parseDecimal('1e3')!.equalTo(parseDecimal('1000')!), isTrue);
      expect(
          parseDecimal('9007199254740993')!
              .equalTo(parseDecimal('9007199254740992')!),
          isFalse);
      expect(parseDecimal('9')!.compareTo(parseDecimal('10')!), lessThan(0));
      expect(parseDecimal('-1')!.compareTo(parseDecimal('1')!), lessThan(0));
    });

    test('rounds a half away from zero at a scale and at a digit count', () {
      expect(formatUnits(parseDecimal('1.005')!.roundToScale(2)!, 2), '1.01');
      expect(formatUnits(parseDecimal('-1.005')!.roundToScale(2)!, 2), '-1.01');
      expect(formatUnits(parseDecimal('2.675')!.roundToScale(2)!, 2), '2.68');
      expect(parseDecimal('1234567890123456')!.roundToSignificant(15).plain(),
          '1234567890123460');
      expect(parseDecimal('999999999999999999')!.roundToSignificant(15).text(),
          '1000000000000000000');
      // Past the range a number is read plainly, the same numeral comes back
      // with an exponent, and the rule for where that happens is this app's,
      // not a language's.
      expect(parseDecimal('1e308')!.text(), '1e+308');
      expect(parseDecimal('1e20')!.text(), '100000000000000000000');
      expect(parseDecimal('1e21')!.text(), '1e+21');
    });
  });

  group('the reading rules', () {
    test('a whole-number reader keeps an id a double would lose', () {
      // The browser build must not lose this. Dart's own int is a JavaScript
      // number here, so the rule is implemented on exact digits instead.
      final r = readCell(ValueRegime.int64, '9007199254740993');
      expect(r.ok, isTrue);
      expect(r.canonical, '9007199254740993');
      final (changed, _) = r.rewritten;
      expect(changed, isFalse);
    });

    test('a binary64 reader loses it, and says the number changed', () {
      final r = readCell(ValueRegime.ieee754, '9007199254740993');
      expect(r.ok, isTrue);
      expect(r.canonical, '9007199254740992');
      final (changed, agree) = r.rewritten;
      expect(changed, isTrue);
      expect(agree, 15);
    });

    test('a change of spelling is not a change of number', () {
      final (changed, _) = readCell(ValueRegime.ieee754, '1.10').rewritten;
      expect(changed, isFalse);
    });

    test('the fold stops at ASCII, as the captured collation does', () {
      expect(asciiFold('STRASSE'), 'strasse');
      // The limit is the interesting part: this rule folds the ASCII letters
      // and nothing else, which is what SQLite's NOCASE does and what the
      // captured fixture records.
      expect(asciiFold('ÄPFEL') == asciiFold('äpfel'), isFalse);
      expect(asciiFold('ß') == asciiFold('ss'), isFalse);
    });

    test('a rule with no engine reads nothing and says why', () {
      for (final regime in [ValueRegime.none, 'float128', '']) {
        final r = readCell(regime, '42');
        expect(r.ok, isFalse, reason: regime);
        expect(r.reason, isNotEmpty, reason: regime);
      }
    });
  });

  group('the reader', () {
    test('anchors a cell at the line the reader gave it', () {
      final table = parseTable(
          'id,note\r\nA,one\r\nB,"two\r\nlines\r\nhere"\r\nC,three\r\n', null, 0);
      expect(table.rows.length, 3);
      expect(table.rows[2].cell(0).text, 'C');
      expect(table.rows[2].cell(0).line, 6);
      expect(table.lineCount, 6);
    });

    test('works out the separator, including the one a comma locale writes', () {
      expect(parseTable('id;amount\n1;2,50\n3;4,75\n', null, 0).delimiter.name,
          'semicolon');
      expect(parseTable('id\tamount\n1\t2\n', null, 0).delimiter.name, 'tab');
      expect(parseTable('id,amount\n1,2\n', null, 0).delimiter.name, 'comma');
    });

    test('counts ragged rows rather than stopping at the first', () {
      final table = parseTable('id,amount\n1,2\n3,4,5\n6\n7,8\n', null, 0);
      expect(table.rows.length, 4);
      expect(table.ragged.length, 2);
      expect(table.ragged.first.row, 2);
    });

    test('refuses a file over the row limit rather than truncating it', () {
      final table = parseTable('id\n1\n2\n3\n4\n', null, 2);
      expect(table.tooManyRows, isTrue);
      expect(table.rows, isEmpty);
    });
  });

  group('the engine', () {
    test('a file every consumer reads the same way says nothing at all', () {
      final report = read('id,amount\r\n1,10\r\n2,20\r\n3,30\r\n', key: 'id');
      expect(report.clean, isTrue, reason: report.findings.map((f) => f.detail).join('\n'));
      expect(report.consequences, isEmpty);
    });

    test('one row under the header gets the neutral state', () {
      final report = read('id\n1\n', key: 'id');
      expect(report.notComparable, isTrue);
      expect(report.clean, isFalse);
      expect(codesOf(report), {RuleCodes.corpusTooSmall});
    });

    test('two ids a binary64 reader cannot tell apart become one key', () {
      final report =
          read('id\n9007199254740993\n9007199254740992\n7\n', key: 'id');
      expect(codesOf(report), contains(RuleCodes.keyMerge));
      final merge =
          report.findings.firstWhere((f) => f.ruleCode == RuleCodes.keyMerge);
      expect(merge.affectedRows, 2);
      expect(merge.evidence, contains('9007199254740993'));
    });

    test('a key column of names is not reported as unreadable by a number '
        'reader', () {
      final report = read('id\nA\nB\nC\n', key: 'id');
      expect(codesOf(report), isNot(contains(RuleCodes.keyRejected)));
      expect(report.keyColumnNote, contains('fewer than half'));
    });
  });

  group('the page walk', () {
    List<Reading> textReadings(List<String> keys) =>
        [for (final k in keys) readCell(ValueRegime.text, k)];

    test('the split configuration skips a key and serves another twice', () {
      final keys = ['apple', 'Banana', 'Cherry', 'date', 'Elder'];
      final readings = textReadings(keys);
      final walk = walkPages(
          const PageConfig(mode: PageMode.split, size: 2),
          OrderRegime.asciiFold, OrderRegime.bytes,
          readings, readings, pageWalkComparisons);
      expect(walk.ran, isTrue);
      expect([for (final i in walk.skipped) keys[i]], ['Elder']);
      expect([for (final i in walk.duplicated) keys[i]], ['apple']);
    });

    test('the single configuration never skips one', () {
      // The claim the interface prints. It holds because the cursor is always a
      // key of the page just served.
      final alphabets = ['aAbBcC', 'zZyY', '0123456789', 'MmNnOoPp'];
      var walked = 0;
      var withDuplicates = 0;
      for (final alphabet in alphabets) {
        final letters = alphabet.split('');
        for (var n = 2; n <= letters.length; n++) {
          for (final size in [1, 2, 3]) {
            final keys = letters.sublist(0, n);
            final readings = textReadings(keys);
            final walk = walkPages(
                PageConfig(mode: PageMode.single, size: size),
                OrderRegime.asciiFold, OrderRegime.bytes,
                readings, readings, pageWalkComparisons);
            if (!walk.ran) continue;
            walked++;
            expect(walk.skipped, isEmpty,
                reason: 'keys $keys at page size $size');
            if (walk.duplicated.isNotEmpty) withDuplicates++;
          }
        }
      }
      expect(walked, greaterThan(20));
      expect(withDuplicates, greaterThan(0),
          reason: 'no walk served a key twice, so the test proves nothing');
    });

    test('a walk out of budget is its own outcome', () {
      final keys = ['apple', 'Banana', 'Cherry', 'date', 'Elder', 'fig'];
      final readings = textReadings(keys);
      final walk = walkPages(
          const PageConfig(mode: PageMode.split, size: 2),
          OrderRegime.asciiFold, OrderRegime.bytes, readings, readings, 3);
      expect(walk.ran, isTrue);
      expect(walk.stopped, isTrue);
      expect(walk.stoppedReason, isNotEmpty);
    });

    test('a walk that was cut short reports no skips', () {
      // A key no page had served when the walk stopped has not been shown to
      // be a skip: the walk stopped, so nothing was established about the pages
      // it never got to. Calling them skips is how the single-mismatch mode
      // came to print "N keys are never served at all" in the same report as
      // its own proof that it cannot skip one.
      final keys = ['apple', 'Banana', 'Cherry', 'date', 'Elder', 'fig', 'Grape'];
      final readings = textReadings(keys);
      for (final mode in [PageMode.single, PageMode.split]) {
        final walk = walkPages(PageConfig(mode: mode, size: 2),
            OrderRegime.asciiFold, OrderRegime.bytes, readings, readings, 3);
        expect(walk.ran, isTrue, reason: mode);
        expect(walk.stopped, isTrue, reason: mode);
        expect(walk.skipped, isEmpty, reason: mode);
        expect(walk.unreached, isNotEmpty, reason: mode);
        // Nothing was dropped on the floor between the two lists.
        final unserved = walk.served.where((int n) => n == 0).length;
        expect(walk.skipped.length + walk.unreached.length, unserved,
            reason: mode);
      }
    });

    test('the single configuration never reports a skip, at the size a real '
        'file reaches', () {
      // Five thousand keys whose byte order is the exact reverse of their
      // numeric order make the single-mismatch walk advance one key per page,
      // so it runs out of comparisons about two thirds of the way through.
      // Every key it had not reached used to come back as CR-PAGE-SKIP, in the
      // same report as the sentence "in this configuration a key can be served
      // twice and cannot be skipped".
      final rows = StringBuffer('k\n');
      for (var i = 0; i < 5000; i++) {
        rows.writeln('-${1000 + i}');
      }
      final report = read(rows.toString(),
          key: 'k',
          page: const PageConfig(
              mode: PageMode.single, size: 100,
              sortConsumer: 'int64', cursorConsumer: 'bytes_exact'));
      final codes = codesOf(report);
      expect(codes, isNot(contains(RuleCodes.pageSkip)));
      // The other half: this file really does reach the cut-off and really
      // does duplicate, so the expectation above is not passing on a walk that
      // did nothing.
      expect(codes, contains(RuleCodes.pageNoProgress));
      expect(codes, contains(RuleCodes.pageDuplicate));
      final stopped = report.findings
          .firstWhere((Finding f) => f.ruleCode == RuleCodes.pageNoProgress);
      expect(stopped.detail, contains('floor and not a total'));
      expect(stopped.detail, contains('not skips'));
      final dup = report.findings
          .firstWhere((Finding f) => f.ruleCode == RuleCodes.pageDuplicate);
      expect(dup.detail, contains('cannot be skipped'));
      for (final f in report.findings) {
        expect(f.detail, isNot(contains('never served at all')));
      }
    });

    test('the discordant pairs are counted exactly', () {
      final keys = ['apple', 'Banana', 'Cherry', 'date', 'Elder'];
      final readings = textReadings(keys);
      final rankA = ranksFrom(orderIndices(OrderRegime.asciiFold, readings));
      final rankB = ranksFrom(orderIndices(OrderRegime.bytes, readings));
      var brute = 0;
      for (var i = 0; i < keys.length; i++) {
        for (var j = i + 1; j < keys.length; j++) {
          if ((rankA[i] < rankA[j]) != (rankB[i] < rankB[j])) brute++;
        }
      }
      final (counted, total) = countDiscordantPairs(rankA, rankB);
      expect(counted, brute);
      expect(total, 10);
    });
  });
}
