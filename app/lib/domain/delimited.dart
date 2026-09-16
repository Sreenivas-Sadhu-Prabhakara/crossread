/// One field separator this app knows how to look for.
class Delimiter {
  const Delimiter(this.name, this.rune);

  final String name;
  final String rune;

  static const Delimiter comma = Delimiter('comma', ',');
  static const Delimiter semicolon = Delimiter('semicolon', ';');
  static const Delimiter tab = Delimiter('tab', '\t');
  static const Delimiter pipe = Delimiter('pipe', '|');

  /// The separators auto-detection considers, in the order it prefers them.
  ///
  /// The semicolon is on the list for a reason worth stating: a spreadsheet run
  /// under a locale whose decimal mark is the comma exports its "CSV" with
  /// semicolons, and a reader that assumes the comma reads the whole file as
  /// one column and reports nothing wrong with it.
  static const List<Delimiter> all = [comma, semicolon, tab, pipe];

  static Delimiter? byName(String name) {
    for (final d in all) {
      if (d.name == name) return d;
    }
    return null;
  }

  static List<String> get names => [for (final d in all) d.name];
}

/// One field of one row, with the place in the file it came from.
class Cell {
  const Cell(this.text, this.line, this.column);

  final String text;
  final int line;
  final int column;
}

/// One data row, numbered from 1, with the physical line it starts on.
class Row {
  const Row(this.number, this.line, this.cells);

  final int number;
  final int line;
  final List<Cell> cells;

  Cell cell(int i) =>
      i >= 0 && i < cells.length ? cells[i] : Cell('', line, 1);
}

/// One row whose field count is not the header's.
class Ragged {
  const Ragged(this.row, this.line, this.fields);

  final int row;
  final int line;
  final int fields;
}

/// A delimited file as this app read it.
class Table {
  Table({
    this.columns = const [],
    this.rows = const [],
    this.delimiter = Delimiter.comma,
    this.lineCount = 0,
    this.bom = false,
    this.ragged = const [],
    this.lenient = false,
    this.lenientFrom = 0,
    this.tooManyRows = false,
    this.rowLimit = 0,
    this.error = '',
  });

  final List<String> columns;
  final List<Row> rows;
  final Delimiter delimiter;
  final int lineCount;
  final bool bom;
  final List<Ragged> ragged;
  final bool lenient;
  final int lenientFrom;

  /// True when the file carries more data rows than the run was allowed to
  /// read. Nothing is computed from a table in that state: an aggregate over
  /// part of a file, presented as an aggregate over the file, is a wrong answer
  /// rather than a partial one.
  final bool tooManyRows;
  final int rowLimit;

  /// Why the file could not be read as a table at all.
  final String error;

  /// Finds a column by name, matching byte for byte first and, failing that,
  /// ignoring case and surrounding space.
  int? columnIndex(String name) {
    for (var i = 0; i < columns.length; i++) {
      if (columns[i] == name) return i;
    }
    final want = name.trim().toLowerCase();
    for (var i = 0; i < columns.length; i++) {
      if (columns[i].trim().toLowerCase() == want) return i;
    }
    return null;
  }
}

/// The byte-order mark as it appears at the head of a UTF-8 file.
const String utf8Bom = '﻿';

/// Reads a delimited file.
///
/// This is a port of backend/domain/delimited.go, which uses Go's encoding/csv.
/// The rules it follows are the ones that package documents: a field may be
/// quoted, a doubled quote inside a quoted field is one quote, a quoted field
/// may carry line breaks, and a CRLF inside a quoted field is read as a single
/// newline.
///
/// It is used twice: strictly first, and only if that fails, leniently, with
/// the line the strict reader gave up on recorded. A file that needs the
/// lenient reader is a file two readers can disagree about, and this app says
/// so rather than quietly picking one.
Table parseTable(String source, Delimiter? delimiter, int rowLimit) {
  var text = source;
  final lineCount = countLines(text);
  var bom = false;
  if (text.startsWith(utf8Bom)) {
    bom = true;
    text = text.substring(utf8Bom.length);
  }
  if (text.trim().isEmpty) {
    return Table(
        lineCount: lineCount, bom: bom, rowLimit: rowLimit,
        error: 'the file carries no header row');
  }

  final sep = delimiter ?? detectDelimiter(text);
  var parsed = _readAll(text, sep, false, rowLimit);
  var lenient = false;
  var lenientFrom = 0;
  if (parsed.error.isNotEmpty) {
    lenientFrom = parsed.errorLine;
    parsed = _readAll(text, sep, true, rowLimit);
    if (parsed.error.isNotEmpty) {
      return Table(
          lineCount: lineCount, bom: bom, delimiter: sep, rowLimit: rowLimit,
          error: parsed.error);
    }
    lenient = true;
  }
  if (parsed.records.isEmpty) {
    return Table(
        lineCount: lineCount, bom: bom, delimiter: sep, rowLimit: rowLimit,
        error: 'the file carries no header row');
  }
  if (rowLimit > 0 && parsed.records.length - 1 > rowLimit) {
    return Table(
        lineCount: lineCount, bom: bom, delimiter: sep, rowLimit: rowLimit,
        tooManyRows: true);
  }

  final columns = [for (final c in parsed.records[0]) c.text];
  final width = columns.length;
  final rows = <Row>[];
  final ragged = <Ragged>[];
  for (var i = 1; i < parsed.records.length; i++) {
    final cells = parsed.records[i];
    final row = Row(i, cells.isEmpty ? 0 : cells[0].line, cells);
    if (cells.length != width) {
      ragged.add(Ragged(row.number, row.line, cells.length));
    }
    rows.add(row);
  }
  return Table(
    columns: columns,
    rows: rows,
    delimiter: sep,
    lineCount: lineCount,
    bom: bom,
    ragged: ragged,
    lenient: lenient,
    lenientFrom: lenientFrom,
    rowLimit: rowLimit,
  );
}

class _Parsed {
  _Parsed(this.records, this.error, this.errorLine);

  final List<List<Cell>> records;
  final String error;
  final int errorLine;
}

_Parsed _readAll(String source, Delimiter sep, bool lenient, int rowLimit) {
  final records = <List<Cell>>[];
  final comma = sep.rune;
  var i = 0;
  var line = 1;
  var column = 1;

  while (i < source.length) {
    final cells = <Cell>[];
    var done = false;
    while (!done) {
      final fieldLine = line;
      final fieldColumn = column;
      final buf = StringBuffer();

      if (i < source.length && source[i] == '"') {
        i++;
        column++;
        var closed = false;
        while (i < source.length) {
          final c = source[i];
          if (c == '"') {
            if (i + 1 < source.length && source[i + 1] == '"') {
              buf.write('"');
              i += 2;
              column += 2;
              continue;
            }
            i++;
            column++;
            closed = true;
            break;
          }
          if (c == '\n') {
            buf.write('\n');
            i++;
            line++;
            column = 1;
            continue;
          }
          if (c == '\r') {
            // A CRLF inside a quoted field is one newline, which is what Go's
            // encoding/csv does.
            if (i + 1 < source.length && source[i + 1] == '\n') {
              buf.write('\n');
              i += 2;
              line++;
              column = 1;
              continue;
            }
            buf.write('\r');
            i++;
            column++;
            continue;
          }
          buf.write(c);
          i++;
          column++;
        }
        if (!closed && !lenient) {
          return _Parsed(const [], 'extraneous or missing " in quoted-field', fieldLine);
        }
        // After a closing quote only a separator or the end of the line is
        // allowed.
        if (i < source.length && source[i] != comma && source[i] != '\n' &&
            source[i] != '\r') {
          if (!lenient) {
            return _Parsed(const [], 'extraneous or missing " in quoted-field', line);
          }
          while (i < source.length && source[i] != comma && source[i] != '\n') {
            buf.write(source[i]);
            i++;
            column++;
          }
        }
      } else {
        while (i < source.length && source[i] != comma && source[i] != '\n') {
          if (source[i] == '\r' && i + 1 < source.length && source[i + 1] == '\n') {
            break;
          }
          if (source[i] == '"' && !lenient) {
            return _Parsed(const [], 'bare " in non-quoted-field', line);
          }
          buf.write(source[i]);
          i++;
          column++;
        }
      }

      cells.add(Cell(buf.toString(), fieldLine, fieldColumn));

      if (i < source.length && source[i] == comma) {
        i++;
        column++;
        continue;
      }
      if (i < source.length && source[i] == '\r' && i + 1 < source.length &&
          source[i + 1] == '\n') {
        i += 2;
        line++;
        column = 1;
      } else if (i < source.length && source[i] == '\n') {
        i++;
        line++;
        column = 1;
      } else if (i < source.length && source[i] == '\r') {
        i++;
        column++;
        continue;
      }
      done = true;
    }

    // A line with nothing on it at all is skipped, as Go's reader skips it.
    if (cells.length == 1 && cells[0].text.isEmpty) {
      continue;
    }
    records.add(cells);
    if (rowLimit > 0 && records.length > rowLimit + 1) break;
  }
  return _Parsed(records, '', 0);
}

/// Picks the separator that reads the head of the file as the widest consistent
/// table.
Delimiter detectDelimiter(String source) {
  const sampleRecords = 10;
  var best = Delimiter.all.first;
  var bestScore = -1;
  var bestWidth = 0;
  for (final d in Delimiter.all) {
    final parsed = _readAll(source, d, true, sampleRecords);
    if (parsed.error.isNotEmpty || parsed.records.isEmpty) continue;
    final width = parsed.records[0].length;
    if (width < 2) continue;
    var same = 0;
    for (final r in parsed.records) {
      if (r.length == width) same++;
    }
    final score = same * 1000;
    if (score > bestScore || (score == bestScore && width > bestWidth)) {
      best = d;
      bestScore = score;
      bestWidth = width;
    }
  }
  return best;
}

/// Counts physical lines the way an editor does: the number of line
/// terminators, plus one more if the last line has no terminator.
int countLines(String s) {
  if (s.isEmpty) return 0;
  var n = 0;
  for (var i = 0; i < s.length; i++) {
    if (s[i] == '\n') n++;
  }
  if (!s.endsWith('\n')) n++;
  return n;
}
