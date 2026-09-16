import 'decimal.dart';
import 'delimited.dart';
import 'models.dart';
import 'pagination.dart';
import 'regime.dart';

/// One file, read one way.
class ReadRequest {
  const ReadRequest({
    required this.source,
    this.filename = '',
    this.keyColumn = '',
    this.delimiter = '',
    this.page = const PageConfig(),
  });

  final String source;
  final String filename;
  final String keyColumn;
  final String delimiter;
  final PageConfig page;
}

/// Reads one file under every consumer in the corpus and reports where two of
/// them disagree.
///
/// This is a port of backend/domain/evaluate.go. It exists because the browser
/// demonstration has no Go binary behind it, and a demonstration that said
/// something about a file which the product does not say would be the one thing
/// a demonstration must never do. app/test/data/seed_parity_test.dart holds the
/// two together against the sample files that ship.
///
/// Everything it produces is an aggregate over the whole file. There is
/// deliberately nothing here that inspects one value on its own.
Report evaluate(
  ReadRequest request,
  List<Consumer> consumers,
  Map<String, Rule> rules,
  ReadSettings settings,
) {
  final active = [
    for (final c in consumers)
      if (c.active) c,
  ]..sort((a, b) => a.code.compareTo(b.code));
  final verified = active.where((c) => c.verified).length;
  final rulesActive = rules.values.where((r) => r.active).length;
  final filename =
      request.filename.trim().isEmpty ? '(unnamed)' : request.filename.trim();

  final findings = <Finding>[];
  void add(String code, bool inRollup, Finding f) {
    final rule = rules[code];
    if (rule == null || !rule.active) return;
    findings.add(Finding(
      findingNo: 0,
      ruleCode: code,
      consumerCode: f.consumerCode,
      otherConsumer: f.otherConsumer,
      row: f.row,
      line: f.line,
      column: f.column,
      affectedRows: f.affectedRows,
      detail: f.detail,
      evidence: f.evidence,
      tier: rule.tier,
      ruleTitle: rule.title,
      leavesOpen: rule.leavesOpen,
      inRollup: inRollup,
    ));
  }

  Report finish(Report r) => r;

  if (settings.maxFileBytes > 0 && request.source.length > settings.maxFileBytes) {
    return finish(Report(
      filename: filename, delimiter: '', keyColumn: request.keyColumn,
      keyColumnUsed: '', findings: const [], tooLarge: true,
      sizeBytes: request.source.length, limitBytes: settings.maxFileBytes,
      rowLimit: settings.maxRows, consumersConsidered: active.length,
      consumersVerified: verified, rulesConsidered: rulesActive,
      page: request.page,
    ));
  }

  final table = parseTable(
      request.source, Delimiter.byName(request.delimiter), settings.maxRows);
  final base = {
    'lineCount': table.lineCount,
    'delimiter': table.delimiter.name,
  };
  if (table.error.isNotEmpty) {
    return finish(Report(
      filename: filename, delimiter: base['delimiter'] as String,
      keyColumn: request.keyColumn, keyColumnUsed: '', findings: const [],
      lineCount: base['lineCount'] as int, unreadable: true,
      unreadableReason: table.error, sizeBytes: request.source.length,
      limitBytes: settings.maxFileBytes, rowLimit: settings.maxRows,
      consumersConsidered: active.length, consumersVerified: verified,
      rulesConsidered: rulesActive, page: request.page,
    ));
  }
  if (table.tooManyRows) {
    return finish(Report(
      filename: filename, delimiter: table.delimiter.name,
      keyColumn: request.keyColumn, keyColumnUsed: '', findings: const [],
      lineCount: table.lineCount, tooManyRows: true,
      sizeBytes: request.source.length, limitBytes: settings.maxFileBytes,
      rowLimit: settings.maxRows, consumersConsidered: active.length,
      consumersVerified: verified, rulesConsidered: rulesActive,
      page: request.page,
    ));
  }

  var keyIndexCol = 0;
  if (request.keyColumn.trim().isNotEmpty) {
    final found = table.columnIndex(request.keyColumn);
    if (found == null) {
      return finish(Report(
        filename: filename, delimiter: table.delimiter.name,
        keyColumn: request.keyColumn, keyColumnUsed: '', findings: const [],
        lineCount: table.lineCount, rowCount: table.rows.length,
        columnCount: table.columns.length, unreadable: true,
        unreadableReason: 'there is no column called ${quoted(request.keyColumn)}; '
            'this file has ${quotedList(table.columns)}',
        sizeBytes: request.source.length, limitBytes: settings.maxFileBytes,
        rowLimit: settings.maxRows, consumersConsidered: active.length,
        consumersVerified: verified, rulesConsidered: rulesActive,
        page: request.page,
      ));
    }
    keyIndexCol = found;
  }
  if (table.columns.isEmpty) {
    return finish(Report(
      filename: filename, delimiter: table.delimiter.name,
      keyColumn: request.keyColumn, keyColumnUsed: '', findings: const [],
      lineCount: table.lineCount, unreadable: true,
      unreadableReason: 'the header row carries no column names',
      consumersConsidered: active.length, consumersVerified: verified,
      rulesConsidered: rulesActive, page: request.page,
    ));
  }
  final keyColumnUsed = table.columns[keyIndexCol];

  Report assemble(List<Finding> list, {
    required bool notComparable,
    required String keyColumnNote,
    required String pageNote,
    required int distinctKeys,
    required PageConfig page,
  }) {
    list.sort((a, b) {
      if (a.tier.value != b.tier.value) {
        return a.tier.value.compareTo(b.tier.value);
      }
      if (a.affectedRows != b.affectedRows) {
        return b.affectedRows.compareTo(a.affectedRows);
      }
      if (a.ruleCode != b.ruleCode) return a.ruleCode.compareTo(b.ruleCode);
      if (a.consumerCode != b.consumerCode) {
        return a.consumerCode.compareTo(b.consumerCode);
      }
      if (a.otherConsumer != b.otherConsumer) {
        return a.otherConsumer.compareTo(b.otherConsumer);
      }
      if (a.column != b.column) return a.column.compareTo(b.column);
      return a.row.compareTo(b.row);
    });
    var truncated = false;
    var truncatedAt = 0;
    var kept = list;
    if (settings.maxFindings > 0 && list.length > settings.maxFindings) {
      truncated = true;
      truncatedAt = settings.maxFindings;
      kept = list.sublist(0, settings.maxFindings);
    }
    final numbered = <Finding>[];
    for (var i = 0; i < kept.length; i++) {
      final f = kept[i];
      numbered.add(Finding(
        findingNo: i + 1, ruleCode: f.ruleCode, consumerCode: f.consumerCode,
        otherConsumer: f.otherConsumer, row: f.row, line: f.line,
        column: f.column, affectedRows: f.affectedRows, detail: f.detail,
        evidence: f.evidence, tier: f.tier, ruleTitle: f.ruleTitle,
        leavesOpen: f.leavesOpen, inRollup: f.inRollup,
      ));
    }
    final consequences = <Consequence>[
      for (final f in numbered)
        if (f.inRollup && f.tier.value <= Tier.values.value)
          Consequence(
              ruleCode: f.ruleCode,
              sentence: f.detail,
              affectedRows: f.affectedRows),
    ];
    return Report(
      filename: filename,
      delimiter: table.delimiter.name,
      keyColumn: request.keyColumn,
      keyColumnUsed: keyColumnUsed,
      keyColumnNote: keyColumnNote,
      lineCount: table.lineCount,
      rowCount: table.rows.length,
      columnCount: table.columns.length,
      distinctKeys: distinctKeys,
      consumersConsidered: active.length,
      consumersVerified: verified,
      rulesConsidered: rulesActive,
      findings: numbered,
      consequences: consequences,
      excludedFromRollup: numbered.where((f) => !f.inRollup).length,
      truncated: truncated,
      truncatedAt: truncatedAt,
      sizeBytes: request.source.length,
      limitBytes: settings.maxFileBytes,
      rowLimit: settings.maxRows,
      notComparable: notComparable,
      page: page,
      pageNote: pageNote,
    );
  }

  if (table.rows.length < 2) {
    // The neutral state. Every figure this app produces is an aggregate over a
    // corpus of rows, and one row is not a corpus.
    add(RuleCodes.corpusTooSmall, true, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.file,
      detail: 'this file has ${plural(table.rows.length, 'row', 'rows')} under '
          'the header, and every figure this app produces compares rows against '
          'each other, so there is nothing to compare',
    ));
    return finish(assemble(findings,
        notComparable: true, keyColumnNote: '', pageNote: '',
        distinctKeys: 0, page: request.page));
  }

  final keys = _KeyIndex.of(table, keyIndexCol);

  // --- what is true of the file itself, before any consumer reads it --------
  if (table.bom) {
    add(RuleCodes.bomPresent, true, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.file,
      row: 0, line: 1, column: table.columns[0], affectedRows: table.rows.length,
      detail: 'a byte-order mark sits in front of the first column name, so one '
          'reader calls that column ${quoted(table.columns[0])} and another '
          'calls it the same name with three invisible bytes on the front',
      evidence: 'every row of the file is read under whichever of the two names '
          'the reader arrived at',
    ));
  }
  if (table.lenient) {
    add(RuleCodes.quoteLenient, true, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.file,
      row: 0, line: table.lenientFrom, affectedRows: table.rows.length,
      detail: 'the strict reader stopped at line ${table.lenientFrom}, so the '
          'file was read again by the lenient one, which takes a stray quote as '
          'an ordinary character',
      evidence: 'a reader that refuses the file and a reader that accepts it are '
          'not reading the same table',
    ));
  }
  if (table.ragged.isNotEmpty) {
    final rows = table.ragged.length;
    add(RuleCodes.rowRagged, true, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.file,
      row: table.ragged[0].row, line: table.ragged[0].line, affectedRows: rows,
      detail: '${plural(rows, 'row', 'rows')} of the ${table.rows.length} '
          '${verb(rows, 'carries', 'carry')} a different number of fields from '
          'the header\'s ${table.columns.length}',
      evidence: _raggedEvidence(table.ragged, settings.exampleKeys, table.columns.length),
    ));
  }
  final repeated = keys.repeated();
  if (repeated.isNotEmpty) {
    var rows = 0;
    for (final i in repeated) {
      rows += keys.counts[i];
    }
    add(RuleCodes.keyDuplicateExact, true, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.file,
      row: keys.rows[repeated[0]], line: keys.lines[repeated[0]],
      column: keyColumnUsed, affectedRows: rows,
      detail: '${plural(repeated.length, 'key', 'keys')} in ${quoted(keyColumnUsed)} '
          'already ${verb(repeated.length, 'repeats', 'repeat')} before any '
          'consumer reads it, over ${plural(rows, 'row', 'rows')}',
      evidence: keys.evidenceFor(repeated, settings.exampleKeys,
          (i) => 'appears in ${plural(keys.counts[i], 'row', 'rows')}'),
    ));
  }

  // --- what each consumer makes of it --------------------------------------
  final numericColumns = <int>[
    for (var j = 0; j < table.columns.length; j++)
      if (_numericEnough(table, j)) j,
  ];
  final keyIsNumeric = _numericEnough(table, keyIndexCol);
  final keyColumnNote = keyIsNumeric
      ? 'the key column is numerals, so the consumers that read numbers were applied to it'
      : 'fewer than half the key cells are numerals, so the consumers that read '
          'numbers were not applied to the key column: that a number reader cannot '
          'read a column of names is true of every such column and says nothing '
          'about this file';

  final readings = <String, List<Reading>>{};
  for (final c in active) {
    if (!c.computable) {
      add(RuleCodes.consumerNoEngine, false, Finding(
        findingNo: 0, ruleCode: '', tier: Tier.file, consumerCode: c.code,
        detail: '${quoted(c.code)} names a reading rule this build has no engine '
            'for, so nothing at all was computed for it',
        evidence: 'value ${quoted(c.valueRegime)}, identity '
            '${quoted(c.identityRegime)}, order ${quoted(c.orderRegime)}',
      ));
      continue;
    }
    final inRollup = c.verified;
    if (!inRollup) {
      add(RuleCodes.consumerUnverified, false, Finding(
        findingNo: 0, ruleCode: '', tier: Tier.file, consumerCode: c.code,
        detail: '${quoted(c.code)} carries no captured fixture, so everything '
            'below it is kept out of the headline',
        evidence: 'a reading rule nobody has run anything through is a guess, and '
            'a guess is not counted beside a capture',
      ));
    }
    if (c.valueRegime == ValueRegime.text || keyIsNumeric) {
      final keyReadings = keys.readUnder(c.valueRegime);
      readings[c.code] = keyReadings;
      _evaluateKeys(c, keys, keyReadings, keyColumnUsed, keys.texts.length,
          settings, inRollup, add);
    }
    _evaluateCells(c, table, keyIndexCol, numericColumns, settings, inRollup, add);
  }

  _evaluateTotals(active, table, numericColumns, keyIndexCol, add);
  _evaluateOrder(active, keys, readings, settings, add);
  final pageNote = _evaluatePaging(
      request.page, consumers, keys, readings, settings, add);

  var page = request.page;
  if (page.walks && page.size < 1) {
    page = PageConfig(
        mode: page.mode, size: settings.pageSize,
        sortConsumer: page.sortConsumer, cursorConsumer: page.cursorConsumer);
  }
  return finish(assemble(findings,
      notComparable: false, keyColumnNote: keyColumnNote, pageNote: pageNote,
      distinctKeys: keys.texts.length, page: page));
}

/// The key column collapsed to its distinct cells, each with how many rows
/// carry it and where the first of them is.
class _KeyIndex {
  _KeyIndex(this.texts, this.counts, this.rows, this.lines);

  final List<String> texts;
  final List<int> counts;
  final List<int> rows;
  final List<int> lines;

  static _KeyIndex of(Table table, int column) {
    final texts = <String>[];
    final counts = <int>[];
    final rows = <int>[];
    final lines = <int>[];
    final at = <String, int>{};
    for (final row in table.rows) {
      final cell = row.cell(column);
      var i = at[cell.text];
      if (i == null) {
        i = texts.length;
        at[cell.text] = i;
        texts.add(cell.text);
        counts.add(0);
        rows.add(row.number);
        lines.add(cell.line);
      }
      counts[i] = counts[i] + 1;
    }
    return _KeyIndex(texts, counts, rows, lines);
  }

  List<int> repeated() =>
      [for (var i = 0; i < counts.length; i++) if (counts[i] > 1) i];

  List<Reading> readUnder(String regime) =>
      [for (final t in texts) readCell(regime, t)];

  int rowsFor(List<int> indices) {
    var n = 0;
    for (final i in indices) {
      n += counts[i];
    }
    return n;
  }

  String evidenceFor(List<int> indices, int limit, String Function(int) note) {
    final max = limit < 1 ? 1 : limit;
    final out = <String>[];
    for (var n = 0; n < indices.length; n++) {
      if (n >= max) {
        out.add('and ${plural(indices.length - max, 'key', 'keys')} more');
        break;
      }
      final i = indices[n];
      out.add('row ${rows[i]} (line ${lines[i]}): ${quoted(texts[i])} — ${note(i)}');
    }
    return out.join('\n');
  }
}

void _evaluateKeys(
  Consumer c,
  _KeyIndex keys,
  List<Reading> readings,
  String keyColumn,
  int distinctExact,
  ReadSettings settings,
  bool inRollup,
  void Function(String, bool, Finding) add,
) {
  final rejected = <int>[];
  final groups = <String, List<int>>{};
  final groupOrder = <String>[];
  for (var i = 0; i < readings.length; i++) {
    final id = identityOf(c.identityRegime, readings[i]);
    if (id == null) {
      rejected.add(i);
      continue;
    }
    if (!groups.containsKey(id)) groupOrder.add(id);
    groups.putIfAbsent(id, () => <int>[]).add(i);
  }

  if (rejected.isNotEmpty) {
    final rows = keys.rowsFor(rejected);
    var detail = '${quoted(c.code)} reads no value at all from '
        '${plural(rejected.length, 'distinct key', 'distinct keys')} in '
        '${quoted(keyColumn)}: the ${plural(rows, 'row', 'rows')} carrying '
        '${verb(rejected.length, 'it', 'them')} never '
        '${verb(rows, 'arrives', 'arrive')}';
    if (rejected.length == readings.length) {
      detail = '${quoted(c.code)} reads no value at all from ANY key in '
          '${quoted(keyColumn)}: every one of the ${plural(rows, 'row', 'rows')} '
          'in the file would be refused, so this column does not go into it at all';
    }
    add(RuleCodes.keyRejected, inRollup, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.rows, consumerCode: c.code,
      column: keyColumn, row: keys.rows[rejected[0]], line: keys.lines[rejected[0]],
      affectedRows: rows, detail: detail,
      evidence: keys.evidenceFor(
          rejected, settings.exampleKeys, (i) => readings[i].reason),
    ));
    if (rejected.length == readings.length) return;
  }

  final merged = <List<int>>[
    for (final id in groupOrder)
      if (groups[id]!.length > 1) groups[id]!,
  ];
  merged.sort((a, b) => keys.rowsFor(b).compareTo(keys.rowsFor(a)));

  if (merged.isNotEmpty) {
    var lost = 0;
    var rows = 0;
    for (final g in merged) {
      lost += g.length - 1;
      rows += keys.rowsFor(g);
    }
    add(RuleCodes.keyMerge, inRollup, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.rows, consumerCode: c.code,
      column: keyColumn, row: keys.rows[merged[0][0]],
      line: keys.lines[merged[0][0]], affectedRows: rows,
      detail: 'under ${quoted(c.code)}, '
          '${plural(lost + merged.length, 'distinct key', 'distinct keys')} '
          'collapse into ${plural(merged.length, 'key', 'keys')}, so '
          '${plural(rows, 'row', 'rows')} ${verb(rows, 'ends up', 'end up')} '
          'sharing a key with a row that had a different one in the file',
      evidence: _mergeEvidence(keys, merged, settings.exampleKeys),
    ));
  }

  final distinctUnder = groupOrder.length;
  final drop = distinctExact - distinctUnder;
  if (drop > 0) {
    var lostToMerge = 0;
    for (final g in merged) {
      lostToMerge += g.length - 1;
    }
    final covered = <int>[...rejected];
    for (final g in merged) {
      covered.addAll(g);
    }
    add(RuleCodes.keyDistinctDrop, inRollup, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.rows, consumerCode: c.code,
      column: keyColumn, affectedRows: keys.rowsFor(covered),
      detail: 'counting distinct ${quoted(keyColumn)} gives $distinctExact byte '
          'for byte and $distinctUnder under ${quoted(c.code)} — $drop fewer: '
          '${plural(lostToMerge, 'key', 'keys')} merged into another, and '
          '${plural(rejected.length, 'key', 'keys')} it cannot read',
      evidence: 'the same query run twice against two readers returns two counts; '
          'neither of them is wrong about its own reader',
    ));
  }
}

String _mergeEvidence(_KeyIndex keys, List<List<int>> merged, int limit) {
  final max = limit < 1 ? 1 : limit;
  final out = <String>[];
  for (var n = 0; n < merged.length; n++) {
    if (n >= max) {
      out.add('and ${plural(merged.length - max, 'group', 'groups')} more');
      break;
    }
    final g = merged[n];
    final members = [
      for (final i in g) '${quoted(keys.texts[i])} ×${keys.counts[i]}',
    ];
    out.add('row ${keys.rows[g[0]]} (line ${keys.lines[g[0]]}): '
        '${members.join(' + ')} become one key over '
        '${plural(keys.rowsFor(g), 'row', 'rows')}');
  }
  return out.join('\n');
}

String _raggedEvidence(List<Ragged> ragged, int limit, int width) {
  final max = limit < 1 ? 1 : limit;
  final out = <String>[];
  for (var n = 0; n < ragged.length; n++) {
    if (n >= max) {
      out.add('and ${plural(ragged.length - max, 'row', 'rows')} more');
      break;
    }
    final r = ragged[n];
    out.add('row ${r.row} (line ${r.line}): ${r.fields} fields, not $width');
  }
  return out.join('\n');
}

/// Whether a column is one the number-reading consumers are applied to at all:
/// at least half its non-empty cells are decimal numerals.
bool _numericEnough(Table table, int column) {
  var nonEmpty = 0;
  var numerals = 0;
  for (final row in table.rows) {
    final text = row.cell(column).text.trim();
    if (text.isEmpty) continue;
    nonEmpty++;
    if (parseDecimal(text) != null) numerals++;
  }
  return nonEmpty > 0 && numerals * 2 >= nonEmpty;
}

class _CellExample {
  _CellExample(this.row, this.line, this.left, this.right, this.agree);

  final int row;
  final int line;
  final String left;
  final String right;
  final int agree;
}

void _evaluateCells(
  Consumer c,
  Table table,
  int keyIndexCol,
  List<int> numeric,
  ReadSettings settings,
  bool inRollup,
  void Function(String, bool, Finding) add,
) {
  if (!ValueRegime.isComputable(c.valueRegime) ||
      c.valueRegime == ValueRegime.text) {
    return;
  }
  for (final j in numeric) {
    final rounded = <_CellExample>[];
    final refused = <_CellExample>[];
    var numCells = 0;
    for (final row in table.rows) {
      final cell = row.cell(j);
      if (cell.text.trim().isEmpty) continue;
      numCells++;
      final r = readCell(c.valueRegime, cell.text);
      if (!r.ok) {
        refused.add(_CellExample(row.number, cell.line, cell.text, r.reason, 0));
        continue;
      }
      final (changed, agree) = r.rewritten;
      if (changed) {
        rounded.add(_CellExample(
            row.number, cell.line, r.exact!.plain(), r.canonical, agree));
      }
    }

    if (rounded.isNotEmpty) {
      rounded.sort((a, b) => a.agree.compareTo(b.agree));
      add(RuleCodes.cellRounded, inRollup, Finding(
        findingNo: 0, ruleCode: '', tier: Tier.values, consumerCode: c.code,
        column: table.columns[j], row: rounded[0].row, line: rounded[0].line,
        affectedRows: rounded.length,
        detail: '${plural(rounded.length, 'cell', 'cells')} of the $numCells '
            'numbers in ${quoted(table.columns[j])} '
            '${verb(rounded.length, 'comes', 'come')} back from '
            '${quoted(c.code)} as a different number from the one the file spells',
        evidence: _roundedEvidence(rounded, settings.exampleKeys),
      ));
    }
    if (refused.isNotEmpty && j != keyIndexCol) {
      add(RuleCodes.cellRejected, inRollup, Finding(
        findingNo: 0, ruleCode: '', tier: Tier.values, consumerCode: c.code,
        column: table.columns[j], row: refused[0].row, line: refused[0].line,
        affectedRows: refused.length,
        detail: '${quoted(c.code)} reads no value at all from '
            '${plural(refused.length, 'cell', 'cells')} of the $numCells numbers '
            'in ${quoted(table.columns[j])}',
        evidence: _refusedEvidence(refused, settings.exampleKeys),
      ));
    }
  }
}

String _roundedEvidence(List<_CellExample> ex, int limit) {
  final max = limit < 1 ? 1 : limit;
  final out = <String>[];
  for (var n = 0; n < ex.length; n++) {
    if (n >= max) {
      out.add('and ${plural(ex.length - max, 'cell', 'cells')} more');
      break;
    }
    final e = ex[n];
    out.add('row ${e.row} (line ${e.line}): ${e.left} comes back as ${e.right} '
        '(they agree to the first '
        '${plural(e.agree, 'significant digit', 'significant digits')})');
  }
  return out.join('\n');
}

String _refusedEvidence(List<_CellExample> ex, int limit) {
  final max = limit < 1 ? 1 : limit;
  final out = <String>[];
  for (var n = 0; n < ex.length; n++) {
    if (n >= max) {
      out.add('and ${plural(ex.length - max, 'cell', 'cells')} more');
      break;
    }
    final e = ex[n];
    out.add('row ${e.row} (line ${e.line}): ${quoted(e.left)} — ${e.right}');
  }
  return out.join('\n');
}

void _evaluateTotals(
  List<Consumer> active,
  Table table,
  List<int> numeric,
  int keyColumn,
  void Function(String, bool, Finding) add,
) {
  for (final j in numeric) {
    if (j == keyColumn) continue;
    var cells = 0;
    for (final row in table.rows) {
      if (row.cell(j).text.trim().isNotEmpty) cells++;
    }
    final answers = <(Consumer, String, Decimal)>[];
    for (final c in active) {
      if (!ValueRegime.isComputable(c.valueRegime) ||
          c.valueRegime == ValueRegime.text) {
        continue;
      }
      final total = totalUnder(c.valueRegime, table, j);
      if (total == null) continue;
      answers.add((c, total, parseDecimal(total) ?? Decimal.zero));
    }
    if (answers.length < 2) continue;

    final distinct = <Decimal>[];
    for (final a in answers) {
      if (!distinct.any((d) => d.equalTo(a.$3))) distinct.add(a.$3);
    }
    if (distinct.length < 2) continue;

    var inRollup = true;
    final lines = <String>[];
    for (final a in answers) {
      if (!a.$1.verified) inRollup = false;
      lines.add('${a.$1.code}: ${a.$2}');
    }
    add(RuleCodes.totalDiverges, inRollup, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.values, column: table.columns[j],
      affectedRows: cells, consumerCode: answers[0].$1.code,
      row: table.rows[0].number, line: table.rows[0].cell(j).line,
      detail: 'adding up ${quoted(table.columns[j])} over '
          '${plural(cells, 'cell', 'cells')} gives '
          '${plural(distinct.length, 'answer', 'different answers')} across the '
          '${plural(answers.length, 'consumer', 'consumers')} that can add it up',
      evidence: lines.join('\n'),
    ));
  }
}

/// Adds one column up under one value regime, or returns null when the consumer
/// cannot read every cell in it.
///
/// A consumer that cannot read part of the column has no total, rather than a
/// total of the part it could read.
String? totalUnder(String regime, Table table, int column) {
  var units = BigInt.zero;
  var flt = 0.0;
  var anyOk = false;
  for (final row in table.rows) {
    final text = row.cell(column).text;
    if (text.trim().isEmpty) continue;
    final r = readCell(regime, text);
    if (!r.ok) return null;
    anyOk = true;
    if (regime == ValueRegime.int64 || regime == ValueRegime.fixed2) {
      final value = r.canon;
      if (value == null) return null;
      final scale = regime == ValueRegime.fixed2 ? scaleFixed2 : 0;
      final scaled = value.roundToScale(scale);
      if (scaled == null) return null;
      units += scaled;
    } else {
      final value = double.tryParse(r.text.trim());
      if (value == null) return null;
      flt += value;
    }
  }
  if (!anyOk) return null;
  switch (regime) {
    case ValueRegime.int64:
      if (units > int64Max || units < int64Min) return null;
      return units.toString();
    case ValueRegime.fixed2:
      return formatUnits(units, scaleFixed2);
    case ValueRegime.ieee754:
    case ValueRegime.sig15:
      var shortest = parseDecimal(shortestForm(flt));
      if (shortest == null) return null;
      if (regime == ValueRegime.sig15) {
        shortest = shortest.roundToSignificant(sig15Digits);
      }
      return shortest.text();
  }
  return null;
}

void _evaluateOrder(
  List<Consumer> active,
  _KeyIndex keys,
  Map<String, List<Reading>> readings,
  ReadSettings settings,
  void Function(String, bool, Finding) add,
) {
  final usable = <Consumer>[];
  for (final c in active) {
    final r = readings[c.code];
    if (!c.computable || r == null || r.isEmpty) continue;
    if (r.any((x) => x.ok)) usable.add(c);
  }
  final ranks = <String, List<int>>{
    for (final c in usable)
      c.code: ranksFrom(orderIndices(c.orderRegime, readings[c.code]!)),
  };

  for (var i = 0; i < usable.length; i++) {
    for (var j = i + 1; j < usable.length; j++) {
      final a = usable[i], b = usable[j];
      final rankA = ranks[a.code]!, rankB = ranks[b.code]!;
      final (discordant, total) = countDiscordantPairs(rankA, rankB);
      if (discordant == 0) continue;
      final moved = <int>[
        for (var k = 0; k < rankA.length; k++) if (rankA[k] != rankB[k]) k,
      ]..sort((x, y) => rankA[x].compareTo(rankA[y]));
      add(RuleCodes.orderDiscordant, a.verified && b.verified, Finding(
        findingNo: 0, ruleCode: '', tier: Tier.order,
        consumerCode: a.code, otherConsumer: b.code,
        affectedRows: keys.rowsFor(moved),
        row: keys.rows[moved[0]], line: keys.lines[moved[0]],
        detail: '${quoted(a.code)} and ${quoted(b.code)} put the same '
            '${plural(keys.texts.length, 'key', 'keys')} in a different order: '
            '$discordant of the $total pairs of keys '
            '${verb(discordant, 'comes', 'come')} out the other way round',
        evidence: _inversionEvidence(keys, rankA, rankB, settings.exampleKeys),
      ));
    }
  }
}

String _inversionEvidence(
    _KeyIndex keys, List<int> rankA, List<int> rankB, int limit) {
  final max = limit < 1 ? 1 : limit;
  final order = List<int>.filled(rankA.length, 0);
  for (var idx = 0; idx < rankA.length; idx++) {
    order[rankA[idx]] = idx;
  }
  final out = <String>[];
  var shown = 0;
  var high = -1;
  var highIdx = -1;
  for (final idx in order) {
    if (rankB[idx] > high) {
      high = rankB[idx];
      highIdx = idx;
      continue;
    }
    if (shown >= max) {
      out.add('and more pairs like it');
      break;
    }
    out.add('row ${keys.rows[highIdx]}: ${quoted(keys.texts[highIdx])} comes '
        'before ${quoted(keys.texts[idx])} under one rule and after it under '
        'the other');
    shown++;
  }
  return out.join('\n');
}

String _evaluatePaging(
  PageConfig cfg,
  List<Consumer> consumers,
  _KeyIndex keys,
  Map<String, List<Reading>> readings,
  ReadSettings settings,
  void Function(String, bool, Finding) add,
) {
  if (cfg.mode.isEmpty || cfg.mode == PageMode.off) {
    return 'no page walk was asked for';
  }
  Consumer? find(String code) {
    for (final c in consumers) {
      if (c.code == code) return c;
    }
    return null;
  }

  final sortC = find(cfg.sortConsumer);
  final cursorC = find(cfg.cursorConsumer);
  if (sortC == null) {
    return 'there is no consumer called ${quoted(cfg.sortConsumer)} to ORDER BY';
  }
  if (cursorC == null) {
    return 'there is no consumer called ${quoted(cfg.cursorConsumer)} to compare '
        'the cursor under';
  }
  if (!sortC.active || !cursorC.active) {
    return 'one of the two consumers named has been retired, so the walk was not run';
  }
  if (!sortC.computable || !cursorC.computable) {
    return 'one of the two consumers named has a reading rule this build has no '
        'engine for';
  }
  if (sortC.code == cursorC.code) {
    return 'the ORDER BY and the cursor comparison name the same consumer, so '
        'nothing can diverge';
  }
  if (keys.texts.length > settings.pageWalkMaxKeys) {
    return 'this file has ${keys.texts.length} distinct keys and one walk covers '
        '${settings.pageWalkMaxKeys}, so the walk was not run';
  }

  final sortReadings = readings[sortC.code] ?? keys.readUnder(sortC.valueRegime);
  final cursorReadings =
      readings[cursorC.code] ?? keys.readUnder(cursorC.valueRegime);
  if (!sortReadings.any((r) => r.ok) || !cursorReadings.any((r) => r.ok)) {
    return 'one of the two consumers named reads no value at all from this '
        'column, so it has no order of its own here and the walk was not run';
  }

  final size = cfg.size < 1 ? settings.pageSize : cfg.size;
  final walk = walkPages(
      PageConfig(
          mode: cfg.mode, size: size,
          sortConsumer: cfg.sortConsumer, cursorConsumer: cfg.cursorConsumer),
      sortC.orderRegime, cursorC.orderRegime, sortReadings, cursorReadings,
      pageWalkComparisons);
  if (!walk.ran) return walk.notRunReason;

  final inRollup = sortC.verified && cursorC.verified;
  if (walk.skipped.isNotEmpty) {
    final rows = keys.rowsFor(walk.skipped);
    add(RuleCodes.pageSkip, inRollup, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.rows,
      consumerCode: sortC.code, otherConsumer: cursorC.code,
      row: keys.rows[walk.skipped[0]], line: keys.lines[walk.skipped[0]],
      affectedRows: rows,
      detail: 'paging $size at a time, ordering by ${quoted(sortC.code)} and '
          'comparing the cursor under ${quoted(cursorC.code)}, '
          '${plural(walk.skipped.length, 'key', 'keys')} '
          '${isAre(walk.skipped.length)} never served at all, covering '
          '${plural(rows, 'row', 'rows')}',
      evidence: keys.evidenceFor(walk.skipped, settings.exampleKeys,
          (_) => 'no page ever contains it'),
    ));
  }
  if (walk.duplicated.isNotEmpty) {
    final n = walk.duplicated.length;
    final rows = keys.rowsFor(walk.duplicated);
    var detail = 'paging $size at a time, ordering by ${quoted(sortC.code)} and '
        'comparing the cursor under ${quoted(cursorC.code)}, '
        '${plural(n, 'key', 'keys')} ${isAre(n)} served on more than one page, '
        'covering ${plural(rows, 'row', 'rows')}';
    if (cfg.mode == PageMode.single) {
      detail = 'paging $size at a time, with the server ordering by '
          '${quoted(sortC.code)} and the reader believing ${quoted(cursorC.code)}, '
          '${plural(n, 'key', 'keys')} ${isAre(n)} served on more than one page, '
          'covering ${plural(rows, 'row', 'rows')}; in this configuration a key '
          'can be served twice and cannot be skipped';
    }
    add(RuleCodes.pageDuplicate, inRollup, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.rows,
      consumerCode: sortC.code, otherConsumer: cursorC.code,
      row: keys.rows[walk.duplicated[0]], line: keys.lines[walk.duplicated[0]],
      affectedRows: rows, detail: detail,
      evidence: keys.evidenceFor(walk.duplicated, settings.exampleKeys,
          (i) => 'served on ${plural(walk.served[i], 'page', 'pages')}'),
    ));
  }
  if (walk.stopped) {
    var detail = 'the walk did not finish: ${walk.stoppedReason}. It served '
        '${plural(walk.pages, 'page', 'pages')} before it was stopped, so the '
        'counts beside it are a floor and not a total';
    if (walk.unreached.isNotEmpty) {
      detail += ', and '
          '${plural(walk.unreached.length, 'key had', 'keys had')} not yet been '
          'served when it stopped. Those are not skips: the walk stopped, so '
          'what a later page would have served is not known';
    }
    add(RuleCodes.pageNoProgress, inRollup, Finding(
      findingNo: 0, ruleCode: '', tier: Tier.rows,
      consumerCode: sortC.code, otherConsumer: cursorC.code,
      affectedRows: keys.rowsFor(walk.unreached),
      detail: detail,
      evidence: 'a walk that was cut short is reported as cut short; it is never '
          'reported as a walk that found nothing, and it is never reported as a '
          'walk that skipped something',
    ));
  }
  return '${plural(walk.pages, 'page', 'pages')} served over '
      '${plural(keys.texts.length, 'distinct key', 'distinct keys')}, ordering by '
      '${quoted(sortC.code)} and comparing the cursor under ${quoted(cursorC.code)}';
}

// --- small helpers ----------------------------------------------------------

/// A string as Go's strconv.Quote would render it, for the printable text a
/// delimited file carries.
String quoted(String s) {
  final buf = StringBuffer('"');
  for (final rune in s.runes) {
    switch (rune) {
      case 0x22:
        buf.write(r'\"');
      case 0x5C:
        buf.write(r'\\');
      case 0x09:
        buf.write(r'\t');
      case 0x0A:
        buf.write(r'\n');
      case 0x0D:
        buf.write(r'\r');
      default:
        if (rune < 0x20 || rune == 0x7F) {
          buf.write('\\x${rune.toRadixString(16).padLeft(2, '0')}');
        } else {
          buf.writeCharCode(rune);
        }
    }
  }
  buf.write('"');
  return buf.toString();
}

String quotedList(List<String> items) {
  if (items.isEmpty) return 'no columns at all';
  return [for (final s in items) quoted(s)].join(', ');
}

String plural(int n, String one, String many) => n == 1 ? '1 $one' : '$n $many';

/// Agrees a verb with the count that comes before it. A report that says
/// "1 cell come back" reads like a report nobody proof-read.
String verb(int n, String one, String many) => n == 1 ? one : many;

/// The commonest of those.
String isAre(int n) => verb(n, 'is', 'are');
