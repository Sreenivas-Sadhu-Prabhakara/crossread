import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/finding_card.dart';
import '../widgets/provenance_chip.dart';

/// The runs that were kept.
///
/// A kept run is a snapshot: the file it was read from, and the words the rules
/// had on the day. Editing a rule afterwards changes what the next run says and
/// never what an old one said, which is why the findings are stored beside the
/// run rather than recomputed when it is opened.
class RunsScreen extends StatefulWidget {
  const RunsScreen({
    required this.client,
    required this.runsRevision,
    super.key,
  });

  final ApiClient client;
  final int runsRevision;

  @override
  State<RunsScreen> createState() => _RunsScreenState();
}

class _RunsScreenState extends State<RunsScreen> {
  List<Run> _runs = const [];
  Run? _open;
  String? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(covariant RunsScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.runsRevision != widget.runsRevision) _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final runs = await widget.client.listRuns();
      if (!mounted) return;
      setState(() {
        _runs = runs;
        _error = null;
        _loading = false;
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _error = error.toString();
        _loading = false;
      });
    }
  }

  Future<void> _openRun(Run summary) async {
    try {
      final full = await widget.client.getRun(summary.id);
      if (!mounted) return;
      setState(() => _open = full);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.toString());
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    if (_error != null) {
      return ErrorPanel(message: _error!, onRetry: _load);
    }
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }

    final open = _open;
    if (open != null) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 40),
        children: <Widget>[
          if (open.isSample) const SampleDataBanner(),
          TextButton.icon(
            key: const Key('back-to-runs'),
            onPressed: () => setState(() => _open = null),
            icon: const Icon(Icons.arrow_back),
            label: const Text('All kept runs'),
          ),
          Text(open.title, style: Theme.of(context).textTheme.headlineSmall),
          const SizedBox(height: 4),
          Text(
            '${open.reference} · ${open.filename} · read on ${open.runDate} · '
            'keyed on "${open.keyColumn}" · separated by ${open.delimiter}',
            style: TextStyle(color: palette.mutedText, fontSize: 12.5),
          ),
          if (open.page.walks) ...<Widget>[
            const SizedBox(height: 4),
            Text(
              'Paged ${open.page.size} at a time, ordering by '
              '"${open.page.sortConsumer}" and comparing the cursor under '
              '"${open.page.cursorConsumer}".',
              style: TextStyle(color: palette.mutedText, fontSize: 12.5),
            ),
          ],
          const SizedBox(height: 10),
          Text(
            '${open.rowCount} rows, ${open.findingCount} findings',
            style: figureStyle.copyWith(color: palette.onSurface),
          ),
          const SizedBox(height: 12),
          if (open.findings.isEmpty)
            Card(
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Text(
                  'Every consumer in use read this file the same way. That is '
                  'true of those consumers and those rules, and of nothing else.',
                  style: TextStyle(color: palette.onSurface),
                ),
              ),
            ),
          for (final f in open.findings) FindingCard(finding: f),
          const SizedBox(height: 16),
          Text('The file, as it was kept',
              style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 6),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: palette.fileSurface,
              border: Border.all(color: palette.border),
              borderRadius: BorderRadius.circular(8),
            ),
            child: Text(open.sourceText,
                style: quotedLineStyle.copyWith(color: palette.fileText)),
          ),
        ],
      );
    }

    final anySample = _runs.any((r) => r.isSample);
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 40),
      children: <Widget>[
        if (anySample) const SampleDataBanner(),
        const SizedBox(height: 8),
        Text('Kept runs', style: Theme.of(context).textTheme.headlineSmall),
        const SizedBox(height: 4),
        Text(
          'Each one keeps the file it was read from and the words the rules had '
          'on the day.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 12),
        if (_runs.isEmpty)
          Text('Nothing kept yet.', style: TextStyle(color: palette.mutedText)),
        for (final run in _runs)
          Card(
            child: ListTile(
              key: Key('run-${run.reference}'),
              onTap: () => _openRun(run),
              title: Text(run.title),
              subtitle: Text(
                '${run.reference} · ${run.filename} · ${run.runDate} · '
                '${run.rowCount} rows',
                style: TextStyle(color: palette.mutedText, fontSize: 12.5),
              ),
              trailing: Text(
                run.findingCount == 0 ? 'nothing' : '${run.findingCount}',
                style: figureStyle.copyWith(color: palette.onSurface),
              ),
            ),
          ),
      ],
    );
  }
}
