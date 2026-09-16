import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/provenance_chip.dart';

/// The corpus: the consumers, the rules and the settings, all editable.
///
/// This screen is the product. The engine can compare any two readings, but it
/// only reads a file the ways this list names and only says what the rule list
/// carries, so switching a row off here stops the findings it explained on the
/// very next read, with no new version of the program.
class ConsumersScreen extends StatefulWidget {
  const ConsumersScreen({
    required this.client,
    required this.onChanged,
    super.key,
  });

  final ApiClient client;
  final VoidCallback onChanged;

  @override
  State<ConsumersScreen> createState() => _ConsumersScreenState();
}

class _ConsumersScreenState extends State<ConsumersScreen> {
  List<Consumer> _consumers = const [];
  List<Rule> _rules = const [];
  List<Setting> _settings = const [];
  String? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final consumers = await widget.client.listConsumers(includeRetired: true);
      final rules = await widget.client.listRules(includeRetired: true);
      final settings = await widget.client.listSettings();
      if (!mounted) return;
      setState(() {
        _consumers = consumers;
        _rules = rules;
        _settings = settings;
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

  Future<void> _setConsumerActive(Consumer c, bool active) async {
    try {
      await widget.client.setConsumerActive(c.code, active: active);
      widget.onChanged();
      await _load();
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.toString());
    }
  }

  Future<void> _setRuleActive(Rule r, bool active) async {
    try {
      await widget.client.setRuleActive(r.code, active: active);
      widget.onChanged();
      await _load();
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.toString());
    }
  }

  Future<void> _setSetting(Setting s, int value) async {
    try {
      await widget.client.updateSetting(s.key, value);
      widget.onChanged();
      await _load();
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
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 40),
      children: <Widget>[
        Text('The corpus', style: Theme.of(context).textTheme.headlineSmall),
        const SizedBox(height: 4),
        Text(
          'These rows are the product. Switch one off and the findings it '
          'explained stop on the next read; change one and it is yours for good, '
          'and no later version of this program will overwrite it.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 18),
        Text('Consumers', style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 2),
        Text(
          'Each one names three separate rules: how a cell becomes a value, when '
          'two keys count as the same, and how two keys are ordered.',
          style: TextStyle(color: palette.mutedText, fontSize: 12.5),
        ),
        for (final c in _consumers)
          _ConsumerCard(
            consumer: c,
            onActive: (active) => _setConsumerActive(c, active),
          ),
        const SizedBox(height: 22),
        Text('What this app is willing to say',
            style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 2),
        Text(
          'One row per finding. Each carries what it means and, beside it, what '
          'it does not settle. Nothing here is cited: these are this app\'s own '
          'words, and the interface says so.',
          style: TextStyle(color: palette.mutedText, fontSize: 12.5),
        ),
        for (final r in _rules)
          _RuleCard(rule: r, onActive: (active) => _setRuleActive(r, active)),
        const SizedBox(height: 22),
        Text('Settings', style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 2),
        Text(
          'Six round numbers that keep a report readable and a run bounded. They '
          'are drawn from nothing and are editable defaults with no source.',
          style: TextStyle(color: palette.mutedText, fontSize: 12.5),
        ),
        for (final s in _settings)
          _SettingRow(setting: s, onChanged: (value) => _setSetting(s, value)),
      ],
    );
  }
}

class _ConsumerCard extends StatelessWidget {
  const _ConsumerCard({required this.consumer, required this.onActive});

  final Consumer consumer;
  final ValueChanged<bool> onActive;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Expanded(
                  child: Text(consumer.code,
                      style: figureStyle.copyWith(color: palette.onSurface)),
                ),
                VerifiedChip(consumer: consumer),
                const SizedBox(width: 6),
                ProvenanceChip(source: consumer.source),
              ],
            ),
            const SizedBox(height: 4),
            Text(consumer.label, style: TextStyle(color: palette.onSurface)),
            const SizedBox(height: 8),
            Wrap(
              spacing: 16,
              runSpacing: 4,
              children: <Widget>[
                _Regime(label: 'value', value: consumer.valueRegime),
                _Regime(label: 'identity', value: consumer.identityRegime),
                _Regime(label: 'order', value: consumer.orderRegime),
              ],
            ),
            const SizedBox(height: 8),
            Text(consumer.basis,
                style: TextStyle(
                    color: palette.mutedText, fontSize: 12.5, height: 1.4)),
            const SizedBox(height: 6),
            Text(
              consumer.verified
                  ? 'Captured with ${consumer.capturedBy}, replayed on every '
                      'test run from ${consumer.fixtureId}.'
                  : consumer.fixtureMismatch
                      // A row naming a real golden file that no longer fits its
                      // rule cannot be told "nobody has run anything through
                      // this": the reader is looking at a fixture name and
                      // needs to know why it does not count.
                      ? 'This names ${consumer.fixtureId}, and that file was '
                          'captured against a different reading rule from the '
                          'one set here, so nothing stands behind this rule as '
                          'it is now written and its findings are kept out of '
                          'the headline.'
                      : 'Nobody has run anything through this rule, so its '
                          'findings are kept out of the headline.',
              style: TextStyle(
                  color: consumer.verified
                      ? palette.mutedText
                      : palette.noticeText,
                  fontSize: 12),
            ),
            if (!consumer.computable) ...<Widget>[
              const SizedBox(height: 6),
              Text(
                'This build has no engine for one of its rules, so nothing is '
                'computed for it.',
                style: TextStyle(color: palette.noticeText, fontSize: 12),
              ),
            ],
            const SizedBox(height: 4),
            Row(
              children: <Widget>[
                Switch(
                  key: Key('consumer-active-${consumer.code}'),
                  value: consumer.active,
                  onChanged: onActive,
                ),
                Text(consumer.active ? 'in use' : 'retired',
                    style: TextStyle(color: palette.mutedText)),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _Regime extends StatelessWidget {
  const _Regime({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return RichText(
      text: TextSpan(
        children: <TextSpan>[
          TextSpan(
            text: '$label ',
            style: TextStyle(color: palette.mutedText, fontSize: 12),
          ),
          TextSpan(
            text: value,
            style: quotedLineStyle.copyWith(color: palette.readingText),
          ),
        ],
      ),
    );
  }
}

class _RuleCard extends StatelessWidget {
  const _RuleCard({required this.rule, required this.onActive});

  final Rule rule;
  final ValueChanged<bool> onActive;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(rule.code,
                      style: figureStyle.copyWith(color: palette.onSurface)),
                ),
                ProvenanceChip(source: rule.source),
              ],
            ),
            const SizedBox(height: 4),
            Text(rule.title, style: TextStyle(color: palette.onSurface)),
            const SizedBox(height: 4),
            Text('Severity ${rule.tier.value}: ${rule.tier.label}',
                style: TextStyle(color: palette.mutedText, fontSize: 12)),
            const SizedBox(height: 8),
            Text(rule.meaning,
                style: TextStyle(
                    color: palette.mutedText, fontSize: 12.5, height: 1.4)),
            const SizedBox(height: 8),
            Text('What it does not settle',
                style: TextStyle(
                    color: palette.mutedText,
                    fontSize: 11,
                    fontWeight: FontWeight.w700,
                    letterSpacing: 0.5)),
            Text(rule.leavesOpen,
                style: TextStyle(
                    color: palette.mutedText, fontSize: 12.5, height: 1.4)),
            Row(
              children: <Widget>[
                Switch(
                  key: Key('rule-active-${rule.code}'),
                  value: rule.active,
                  onChanged: onActive,
                ),
                Text(rule.active ? 'in use' : 'retired',
                    style: TextStyle(color: palette.mutedText)),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _SettingRow extends StatefulWidget {
  const _SettingRow({required this.setting, required this.onChanged});

  final Setting setting;
  final ValueChanged<int> onChanged;

  @override
  State<_SettingRow> createState() => _SettingRowState();
}

class _SettingRowState extends State<_SettingRow> {
  late final TextEditingController _controller =
      TextEditingController(text: '${widget.setting.valueInt}');

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: <Widget>[
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(widget.setting.label,
                      style: TextStyle(color: palette.onSurface)),
                  Text('${widget.setting.key} · ${widget.setting.unit}',
                      style:
                          TextStyle(color: palette.mutedText, fontSize: 11.5)),
                ],
              ),
            ),
            const SizedBox(width: 12),
            ProvenanceChip(source: widget.setting.source),
            const SizedBox(width: 12),
            SizedBox(
              width: 120,
              child: TextField(
                key: Key('setting-${widget.setting.key}'),
                controller: _controller,
                textAlign: TextAlign.right,
                style: figureStyle.copyWith(color: palette.onSurface),
                onSubmitted: (value) {
                  final parsed = int.tryParse(value.trim());
                  if (parsed != null) widget.onChanged(parsed);
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}
