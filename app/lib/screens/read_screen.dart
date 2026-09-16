import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/finding_card.dart';

/// Read a file, and see where two ways of reading it disagree.
///
/// The box takes a whole delimited FILE, header and all. It is not a box for a
/// value: every figure this app produces is an aggregate over rows measured
/// against each other, and a file with fewer than two rows under its header is
/// answered with "there is nothing to compare" rather than with a verdict.
class ReadScreen extends StatefulWidget {
  const ReadScreen({
    required this.client,
    required this.corpusRevision,
    required this.onRunSaved,
    super.key,
  });

  final ApiClient client;

  /// Bumped whenever the corpus changes. A report on screen was produced under
  /// the old corpus, so it is cleared rather than left standing under rules
  /// that have since changed.
  final int corpusRevision;

  final VoidCallback onRunSaved;

  @override
  State<ReadScreen> createState() => _ReadScreenState();
}

class _ReadScreenState extends State<ReadScreen> {
  final TextEditingController _source = TextEditingController();
  final TextEditingController _filename =
      TextEditingController(text: 'orders.csv');
  final TextEditingController _keyColumn = TextEditingController();
  final TextEditingController _reference = TextEditingController();
  final TextEditingController _title = TextEditingController();

  String _delimiter = '';
  String _pageMode = PageMode.off;
  String _sortConsumer = '';
  String _cursorConsumer = '';
  int _pageSize = 0;

  List<Consumer> _consumers = const [];
  Report? _report;
  Map<String, String> _errors = const {};
  String? _loadError;
  bool _busy = false;
  bool _saving = false;
  String _saved = '';

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(covariant ReadScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.corpusRevision != widget.corpusRevision) {
      setState(() {
        _report = null;
        _saved = '';
      });
      _load();
    }
  }

  @override
  void dispose() {
    _source.dispose();
    _filename.dispose();
    _keyColumn.dispose();
    _reference.dispose();
    _title.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final consumers = await widget.client.listConsumers();
      if (!mounted) return;
      setState(() {
        _consumers = consumers;
        _loadError = null;
        if (_sortConsumer.isEmpty && consumers.length > 1) {
          _sortConsumer = consumers.first.code;
          _cursorConsumer = consumers[1].code;
        }
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _loadError = error.toString());
    }
  }

  PageConfig get _page => PageConfig(
        mode: _pageMode,
        size: _pageSize,
        sortConsumer: _sortConsumer,
        cursorConsumer: _cursorConsumer,
      );

  Future<void> _read() async {
    setState(() {
      _busy = true;
      _errors = const {};
      _saved = '';
    });
    try {
      final report = await widget.client.read(
        filename: _filename.text,
        source: _source.text,
        keyColumn: _keyColumn.text,
        delimiter: _delimiter,
        page: _page,
      );
      if (!mounted) return;
      setState(() {
        _report = report;
        _busy = false;
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _errors = error.fieldErrors;
        _busy = false;
      });
    }
  }

  Future<void> _save() async {
    setState(() {
      _saving = true;
      _errors = const {};
      _saved = '';
    });
    final now = DateTime.now().toUtc();
    final date = '${now.year.toString().padLeft(4, '0')}-'
        '${now.month.toString().padLeft(2, '0')}-'
        '${now.day.toString().padLeft(2, '0')}';
    try {
      final run = await widget.client.createRun(RunDraft(
        reference: _reference.text,
        title: _title.text,
        filename: _filename.text,
        runDate: date,
        source: _source.text,
        keyColumn: _keyColumn.text,
        delimiter: _delimiter,
        page: _page,
      ));
      if (!mounted) return;
      setState(() {
        _saving = false;
        _saved = 'Kept as ${run.reference}.';
      });
      widget.onRunSaved();
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _errors = error.fieldErrors;
        _saving = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    if (_loadError != null) {
      return ErrorPanel(message: _loadError!, onRetry: _load);
    }
    final report = _report;
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 40),
      children: <Widget>[
        Text('Read a file',
            style: Theme.of(context).textTheme.headlineSmall),
        const SizedBox(height: 4),
        Text(
          'Paste a whole delimited file, header row and all. Every figure below '
          'is a count over the rows, never a report about one value.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 16),
        TextField(
          key: const Key('source'),
          controller: _source,
          minLines: 6,
          maxLines: 14,
          style: quotedLineStyle.copyWith(color: palette.fileText),
          decoration: InputDecoration(
            labelText: 'The file',
            helperText: 'Nothing is uploaded anywhere.',
            errorText: _errors['source'],
            filled: true,
            fillColor: palette.fileSurface,
            alignLabelWithHint: true,
          ),
        ),
        const SizedBox(height: 12),
        Row(
          children: <Widget>[
            Expanded(
              child: TextField(
                key: const Key('filename'),
                controller: _filename,
                decoration: InputDecoration(
                  labelText: 'What to call it',
                  errorText: _errors['filename'],
                ),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: TextField(
                key: const Key('keyColumn'),
                controller: _keyColumn,
                decoration: InputDecoration(
                  labelText: 'The key column',
                  helperText: 'The first column if you leave it blank.',
                  errorText: _errors['keyColumn'],
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 12),
        _DelimiterPicker(
          value: _delimiter,
          onChanged: (value) => setState(() => _delimiter = value),
        ),
        const SizedBox(height: 16),
        _PageWalkPicker(
          consumers: _consumers,
          mode: _pageMode,
          size: _pageSize,
          sortConsumer: _sortConsumer,
          cursorConsumer: _cursorConsumer,
          errors: _errors,
          onChanged: (mode, size, sortBy, cursorBy) => setState(() {
            _pageMode = mode;
            _pageSize = size;
            _sortConsumer = sortBy;
            _cursorConsumer = cursorBy;
          }),
        ),
        const SizedBox(height: 16),
        FilledButton(
          key: const Key('read'),
          onPressed: _busy ? null : _read,
          child: Text(_busy ? 'Reading…' : 'Read it'),
        ),
        if (_errors['request'] != null) ...<Widget>[
          const SizedBox(height: 12),
          Text(_errors['request']!, style: TextStyle(color: palette.errorText)),
        ],
        if (report != null) ...<Widget>[
          const SizedBox(height: 24),
          _ReportView(report: report),
          const SizedBox(height: 24),
          _SaveBox(
            reference: _reference,
            title: _title,
            errors: _errors,
            saving: _saving,
            saved: _saved,
            enabled: report.read,
            onSave: _save,
          ),
        ],
      ],
    );
  }
}

class _DelimiterPicker extends StatelessWidget {
  const _DelimiterPicker({required this.value, required this.onChanged});

  final String value;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: <Widget>[
        Text('Separator', style: TextStyle(color: palette.mutedText)),
        const SizedBox(width: 12),
        DropdownButton<String>(
          key: const Key('delimiter'),
          value: value,
          onChanged: (v) => onChanged(v ?? ''),
          items: const <DropdownMenuItem<String>>[
            DropdownMenuItem(value: '', child: Text('work it out')),
            DropdownMenuItem(value: 'comma', child: Text('comma')),
            DropdownMenuItem(value: 'semicolon', child: Text('semicolon')),
            DropdownMenuItem(value: 'tab', child: Text('tab')),
            DropdownMenuItem(value: 'pipe', child: Text('pipe')),
          ],
        ),
      ],
    );
  }
}

/// The two rules a paginated reader uses, named separately.
///
/// They are two controls rather than one because they are two different
/// questions, and the difference decides what can go wrong: with one rule for
/// both, a key can be served twice and cannot be skipped; with a different rule
/// for each, a key can be skipped outright.
class _PageWalkPicker extends StatelessWidget {
  const _PageWalkPicker({
    required this.consumers,
    required this.mode,
    required this.size,
    required this.sortConsumer,
    required this.cursorConsumer,
    required this.errors,
    required this.onChanged,
  });

  final List<Consumer> consumers;
  final String mode;
  final int size;
  final String sortConsumer;
  final String cursorConsumer;
  final Map<String, String> errors;
  final void Function(String mode, int size, String sortBy, String cursorBy)
      onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final codes = [for (final c in consumers) c.code];
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text('Walk it as a paginated reader would',
                style: TextStyle(
                    color: palette.onSurface, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Text(
              'The ORDER BY and the cursor comparison are two separate rules. '
              'Under one rule for both, a key can be served twice and cannot be '
              'skipped. Under a different rule for each, a key can be skipped '
              'outright.',
              style: TextStyle(color: palette.mutedText, fontSize: 12.5),
            ),
            const SizedBox(height: 10),
            DropdownButton<String>(
              key: const Key('pageMode'),
              value: mode,
              onChanged: (v) =>
                  onChanged(v ?? PageMode.off, size, sortConsumer, cursorConsumer),
              items: const <DropdownMenuItem<String>>[
                DropdownMenuItem(value: PageMode.off, child: Text('do not walk it')),
                DropdownMenuItem(
                    value: PageMode.single,
                    child: Text('the reader believes a different order')),
                DropdownMenuItem(
                    value: PageMode.split,
                    child: Text('the query orders by one rule and compares under another')),
              ],
            ),
            if (mode != PageMode.off && codes.length > 1) ...<Widget>[
              const SizedBox(height: 10),
              Row(
                children: <Widget>[
                  Expanded(
                    child: _ConsumerPicker(
                      label: 'ORDER BY',
                      value: codes.contains(sortConsumer) ? sortConsumer : codes.first,
                      codes: codes,
                      onChanged: (v) => onChanged(mode, size, v, cursorConsumer),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: _ConsumerPicker(
                      label: 'the cursor comparison',
                      value: codes.contains(cursorConsumer)
                          ? cursorConsumer
                          : codes.last,
                      codes: codes,
                      onChanged: (v) => onChanged(mode, size, sortConsumer, v),
                    ),
                  ),
                ],
              ),
              if (errors['sortConsumer'] != null ||
                  errors['cursorConsumer'] != null)
                Text(
                  errors['sortConsumer'] ?? errors['cursorConsumer']!,
                  style: TextStyle(color: palette.errorText, fontSize: 12),
                ),
            ],
          ],
        ),
      ),
    );
  }
}

class _ConsumerPicker extends StatelessWidget {
  const _ConsumerPicker({
    required this.label,
    required this.value,
    required this.codes,
    required this.onChanged,
  });

  final String label;
  final String value;
  final List<String> codes;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(label, style: TextStyle(color: palette.mutedText, fontSize: 12)),
        DropdownButton<String>(
          isExpanded: true,
          value: value,
          onChanged: (v) => onChanged(v ?? value),
          items: <DropdownMenuItem<String>>[
            for (final code in codes)
              DropdownMenuItem(value: code, child: Text(code)),
          ],
        ),
      ],
    );
  }
}

/// A report, as the interface shows it.
class _ReportView extends StatelessWidget {
  const _ReportView({required this.report});

  final Report report;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    if (!report.read) {
      return Card(
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text('This file was not read',
                  style: TextStyle(
                      color: palette.noticeText, fontWeight: FontWeight.w700)),
              const SizedBox(height: 6),
              Text(
                report.tooLarge
                    ? 'It is ${report.sizeBytes} bytes and the limit is '
                        '${report.limitBytes}.'
                    : report.tooManyRows
                        ? 'It carries more than the ${report.rowLimit} rows one '
                            'run covers.'
                        : report.unreadableReason,
                style: TextStyle(color: palette.onSurface),
              ),
              const SizedBox(height: 6),
              Text('Nothing was read, so nothing here says the file agrees with '
                  'itself.',
                  style: TextStyle(color: palette.mutedText, fontSize: 12.5)),
            ],
          ),
        ),
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Card(
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  '${report.rowCount} rows, ${report.columnCount} columns, '
                  '${report.distinctKeys} distinct keys',
                  style: figureStyle.copyWith(color: palette.onSurface),
                ),
                const SizedBox(height: 4),
                Text(
                  'keyed on "${report.keyColumnUsed}", separated by '
                  '${report.delimiter}; ${report.consumersConsidered} consumers, '
                  '${report.consumersVerified} of them with a captured fixture',
                  style: TextStyle(color: palette.mutedText, fontSize: 12.5),
                ),
                if (report.keyColumnNote.isNotEmpty) ...<Widget>[
                  const SizedBox(height: 6),
                  Text(report.keyColumnNote,
                      style:
                          TextStyle(color: palette.mutedText, fontSize: 12.5)),
                ],
                if (report.pageNote.isNotEmpty) ...<Widget>[
                  const SizedBox(height: 6),
                  Text('Page walk: ${report.pageNote}',
                      style:
                          TextStyle(color: palette.mutedText, fontSize: 12.5)),
                ],
                if (report.notComparable) ...<Widget>[
                  const SizedBox(height: 8),
                  Text(
                    'Nothing was compared: a file needs at least two rows under '
                    'the header.',
                    style: TextStyle(
                        color: palette.noticeText, fontWeight: FontWeight.w600),
                  ),
                ],
                if (report.clean) ...<Widget>[
                  const SizedBox(height: 8),
                  Text(
                    'Every consumer in use read this file the same way. That is '
                    'true of these consumers and these rules, and of nothing '
                    'else.',
                    style: TextStyle(
                        color: palette.onSurface, fontWeight: FontWeight.w600),
                  ),
                ],
                if (report.truncated) ...<Widget>[
                  const SizedBox(height: 8),
                  Text(
                    'The list stops at ${report.truncatedAt} findings, which is '
                    'where the setting is. There are more.',
                    style: TextStyle(color: palette.noticeText),
                  ),
                ],
              ],
            ),
          ),
        ),
        if (report.consequences.isNotEmpty) ...<Widget>[
          const SizedBox(height: 8),
          Text('What this means for the rows',
              style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 4),
          for (final c in report.consequences)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Text('• ${c.sentence}',
                  style: TextStyle(color: palette.onSurface, height: 1.4)),
            ),
          if (report.excludedFromRollup > 0) ...<Widget>[
            const SizedBox(height: 6),
            Text(
              '${report.excludedFromRollup} findings are kept out of this list: '
              'no captured fixture stands behind them.',
              style: TextStyle(color: palette.noticeText, fontSize: 12.5),
            ),
          ],
        ],
        const SizedBox(height: 12),
        for (final finding in report.findings) FindingCard(finding: finding),
      ],
    );
  }
}

class _SaveBox extends StatelessWidget {
  const _SaveBox({
    required this.reference,
    required this.title,
    required this.errors,
    required this.saving,
    required this.saved,
    required this.enabled,
    required this.onSave,
  });

  final TextEditingController reference;
  final TextEditingController title;
  final Map<String, String> errors;
  final bool saving;
  final String saved;
  final bool enabled;
  final VoidCallback onSave;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text('Keep this run',
                style: TextStyle(
                    color: palette.onSurface, fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            Text(
              'A kept run stores the file and the words the rules had on the '
              'day, so editing a rule later changes what the next run says and '
              'never what this one said.',
              style: TextStyle(color: palette.mutedText, fontSize: 12.5),
            ),
            const SizedBox(height: 10),
            Row(
              children: <Widget>[
                Expanded(
                  child: TextField(
                    key: const Key('reference'),
                    controller: reference,
                    decoration: InputDecoration(
                      labelText: 'Reference',
                      errorText: errors['reference'],
                    ),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  flex: 2,
                  child: TextField(
                    key: const Key('title'),
                    controller: title,
                    decoration: InputDecoration(
                      labelText: 'Title',
                      errorText: errors['title'],
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            FilledButton(
              key: const Key('save'),
              onPressed: (saving || !enabled) ? null : onSave,
              child: Text(saving ? 'Keeping…' : 'Keep it'),
            ),
            if (saved.isNotEmpty) ...<Widget>[
              const SizedBox(height: 8),
              Text(saved, style: TextStyle(color: palette.primary)),
            ],
          ],
        ),
      ),
    );
  }
}
