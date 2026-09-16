import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../domain/money.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/provenance_chip.dart';

/// The rate card: every unit rate the price of a job is built from, and the two
/// whole-job settings.
///
/// Every row says where its figure came from. A row the app shipped carries the
/// "Shipped default" chip and the sentence that it is an uncited placeholder; a
/// row the shopkeeper has written carries "Your figure". Editing a row moves it
/// from the first to the second and it never moves back — which is exactly what
/// the reference seed does on the server, shown where somebody can see it.
class RateCardScreen extends StatefulWidget {
  const RateCardScreen({
    required this.client,
    required this.onChanged,
    super.key,
  });

  final ApiClient client;

  /// Called after any write, so screens that price against these figures
  /// reload rather than quote from a stale rate.
  final VoidCallback onChanged;

  @override
  State<RateCardScreen> createState() => _RateCardScreenState();
}

class _RateCardScreenState extends State<RateCardScreen> {
  List<Rate> _rates = <Rate>[];
  List<Setting> _settings = <Setting>[];
  bool _loading = true;
  String? _loadError;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final rates = await widget.client.listRates(includeRetired: true);
      final settings = await widget.client.listSettings();
      if (!mounted) {
        return;
      }
      setState(() {
        _rates = rates;
        _settings = settings;
        _loading = false;
      });
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() {
        _loading = false;
        _loadError = e.toString();
      });
    }
  }

  Future<void> _editRate(Rate rate) async {
    final update = await showDialog<RateUpdate>(
      context: context,
      builder: (context) => _RateEditDialog(rate: rate),
    );
    if (update == null || !mounted) {
      return;
    }
    final messenger = ScaffoldMessenger.of(context);
    try {
      final saved = await widget.client.updateRate(rate.code, update);
      if (!mounted) {
        return;
      }
      setState(() {
        final index = _rates.indexWhere((r) => r.code == saved.code);
        if (index >= 0) {
          _rates[index] = saved;
        }
      });
      widget.onChanged();
      messenger.showSnackBar(
        SnackBar(content: Text('${saved.label} is now your own figure.')),
      );
    } on ApiException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.toString())));
    }
  }

  Future<void> _toggleActive(Rate rate) async {
    final messenger = ScaffoldMessenger.of(context);
    try {
      final saved =
          await widget.client.setRateActive(rate.code, active: !rate.active);
      if (!mounted) {
        return;
      }
      setState(() {
        final index = _rates.indexWhere((r) => r.code == saved.code);
        if (index >= 0) {
          _rates[index] = saved;
        }
      });
      widget.onChanged();
    } on ApiException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.toString())));
    }
  }

  Future<void> _editSetting(Setting setting) async {
    final value = await showDialog<int>(
      context: context,
      builder: (context) => _SettingEditDialog(setting: setting),
    );
    if (value == null || !mounted) {
      return;
    }
    final messenger = ScaffoldMessenger.of(context);
    try {
      final saved = await widget.client.updateSetting(setting.key, value);
      if (!mounted) {
        return;
      }
      setState(() {
        final index = _settings.indexWhere((s) => s.key == saved.key);
        if (index >= 0) {
          _settings[index] = saved;
        }
      });
      widget.onChanged();
    } on ApiException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.toString())));
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);

    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_loadError != null) {
      return ErrorPanel(message: _loadError!, onRetry: _load);
    }

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      children: <Widget>[
        Text('Rate card', style: Theme.of(context).textTheme.headlineSmall),
        const SizedBox(height: 4),
        Text(
          'Every rate here starts as a placeholder this app shipped with. '
          'Nothing is researched and nothing is a recommendation. Change each '
          'one to your own rate; the chip tells you which you are looking at.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 16),
        for (final rate in _rates) _rateCard(rate, palette),
        const SizedBox(height: 24),
        Text('Whole-job settings',
            style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 8),
        for (final setting in _settings) _settingCard(setting, palette),
      ],
    );
  }

  Widget _rateCard(Rate rate, AppPalette palette) {
    final rules = 'Billed in steps of ${formatQuantity(rate.stepQtyMilli)} '
        '${rate.unit} · never under ${formatQuantity(rate.minQtyMilli)} · '
        'never over ${formatQuantity(rate.maxQtyMilli)} on one line';

    return Card(
      key: ValueKey<String>('rate-${rate.code}'),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    rate.label,
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                ),
                const SizedBox(width: 8),
                ProvenanceChip(source: rate.source),
              ],
            ),
            const SizedBox(height: 6),
            Text(
              '₹${formatInr(rate.ratePaise)} per ${rate.unit}',
              style: figureStyle.copyWith(
                fontSize: 18,
                color: palette.onSurface,
              ),
            ),
            const SizedBox(height: 4),
            Text(rules, style: TextStyle(color: palette.mutedText, fontSize: 12)),
            if (rate.isDefault) ...<Widget>[
              const SizedBox(height: 6),
              Text(
                ProvenanceChip.defaultExplanation,
                style: TextStyle(color: palette.mutedText, fontSize: 12),
              ),
            ],
            if (!rate.active) ...<Widget>[
              const SizedBox(height: 6),
              Text(
                'Retired — it cannot be put on a new job.',
                style: TextStyle(color: palette.adjustedText, fontSize: 12),
              ),
            ],
            const SizedBox(height: 4),
            Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: <Widget>[
                TextButton(
                  onPressed: () => _toggleActive(rate),
                  child: Text(rate.active ? 'Retire' : 'Put back'),
                ),
                const SizedBox(width: 4),
                FilledButton(
                  onPressed: () => _editRate(rate),
                  child: const Text('Edit'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _settingCard(Setting setting, AppPalette palette) {
    final isMoney = setting.unit == 'paise';
    final value = isMoney
        ? '₹${formatInr(setting.valueInt)}'
        : '${setting.valueInt} ${setting.unit}';

    return Card(
      key: ValueKey<String>('setting-${setting.key}'),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    setting.label,
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                ),
                const SizedBox(width: 8),
                ProvenanceChip(source: setting.source),
              ],
            ),
            const SizedBox(height: 6),
            Text(
              value,
              style: figureStyle.copyWith(
                fontSize: 18,
                color: palette.onSurface,
              ),
            ),
            if (setting.isDefault) ...<Widget>[
              const SizedBox(height: 6),
              Text(
                ProvenanceChip.defaultExplanation,
                style: TextStyle(color: palette.mutedText, fontSize: 12),
              ),
            ],
            Align(
              alignment: Alignment.centerRight,
              child: FilledButton(
                onPressed: () => _editSetting(setting),
                child: const Text('Edit'),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// The edit form for one rate. Money is typed in rupees and carried as paise;
/// quantities are typed in units and carried as thousandths. Neither goes
/// through a `double`.
class _RateEditDialog extends StatefulWidget {
  const _RateEditDialog({required this.rate});

  final Rate rate;

  @override
  State<_RateEditDialog> createState() => _RateEditDialogState();
}

class _RateEditDialogState extends State<_RateEditDialog> {
  /// Said before the save, not after it. Saving is a one-way door — there is no
  /// way back to the shipped default anywhere in this app — so a shopkeeper
  /// about to walk through it is told what it costs.
  static const String _takeoverNotice =
      'This is still the figure the app shipped with. Saving makes it yours, '
      'and later corrections to the shipped figure will not change it.';

  late final TextEditingController _label =
      TextEditingController(text: widget.rate.label);
  late final TextEditingController _unit =
      TextEditingController(text: widget.rate.unit);
  late final TextEditingController _rate =
      TextEditingController(text: formatInr(widget.rate.ratePaise));
  late final TextEditingController _min =
      TextEditingController(text: formatQuantity(widget.rate.minQtyMilli));
  late final TextEditingController _step =
      TextEditingController(text: formatQuantity(widget.rate.stepQtyMilli));
  late final TextEditingController _max =
      TextEditingController(text: formatQuantity(widget.rate.maxQtyMilli));

  String? _error;

  @override
  void dispose() {
    _label.dispose();
    _unit.dispose();
    _rate.dispose();
    _min.dispose();
    _step.dispose();
    _max.dispose();
    super.dispose();
  }

  void _submit() {
    final ratePaise = parseRupeesToPaise(_rate.text);
    final min = parseQuantityToMilli(_min.text);
    final step = parseQuantityToMilli(_step.text);
    final max = parseQuantityToMilli(_max.text);

    if (ratePaise == null) {
      setState(() => _error = 'The rate must be a number, e.g. 250.00.');
      return;
    }
    if (min == null || step == null || max == null) {
      setState(() => _error =
          'The quantity rules must be numbers, e.g. 0.500 for a half-unit '
          'step.');
      return;
    }
    final update = RateUpdate(
      label: _label.text.trim(),
      unit: _unit.text.trim(),
      ratePaise: ratePaise,
      minQtyMilli: min,
      stepQtyMilli: step,
      maxQtyMilli: max,
    );

    // Saving is not free: any write flips the row to the shopkeeper's own
    // figure, permanently, and nothing in this app puts it back. Somebody who
    // opened this dialog to read the quantity rules and tapped Save instead of
    // Cancel would otherwise opt that row out of every future correction to the
    // shipped default without ever having changed a number.
    if (!_differsFrom(widget.rate, update)) {
      setState(() => _error =
          'Nothing has changed, so there is nothing to save. Close this with '
          'Cancel to leave the rate as it is.');
      return;
    }

    Navigator.of(context).pop(update);
  }

  static bool _differsFrom(Rate rate, RateUpdate update) =>
      rate.label != update.label ||
      rate.unit != update.unit ||
      rate.ratePaise != update.ratePaise ||
      rate.minQtyMilli != update.minQtyMilli ||
      rate.stepQtyMilli != update.stepQtyMilli ||
      rate.maxQtyMilli != update.maxQtyMilli;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return AlertDialog(
      title: Text('Edit ${widget.rate.label}'),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            _field(_label, 'Name'),
            _field(_unit, 'Unit (hour, sheet, running ft)'),
            _field(_rate, 'Rate in rupees per unit'),
            _field(_min, 'Smallest quantity billed'),
            _field(_step, 'Billed in steps of'),
            _field(_max, 'Most on one line'),
            if (widget.rate.isDefault) ...<Widget>[
              const SizedBox(height: 12),
              Text(
                _takeoverNotice,
                style: TextStyle(color: palette.mutedText, fontSize: 13),
              ),
            ],
            if (_error != null) ...<Widget>[
              const SizedBox(height: 8),
              Text(_error!, style: TextStyle(color: palette.errorText)),
            ],
          ],
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Cancel'),
        ),
        FilledButton(onPressed: _submit, child: const Text('Save')),
      ],
    );
  }

  Widget _field(TextEditingController controller, String label) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: TextField(
          controller: controller,
          decoration: InputDecoration(labelText: label),
        ),
      );
}

/// The edit form for one whole-job setting.
class _SettingEditDialog extends StatefulWidget {
  const _SettingEditDialog({required this.setting});

  final Setting setting;

  @override
  State<_SettingEditDialog> createState() => _SettingEditDialogState();
}

class _SettingEditDialogState extends State<_SettingEditDialog> {
  late final bool _isMoney = widget.setting.unit == 'paise';
  late final TextEditingController _value = TextEditingController(
    text: _isMoney
        ? formatInr(widget.setting.valueInt)
        : '${widget.setting.valueInt}',
  );
  String? _error;

  @override
  void dispose() {
    _value.dispose();
    super.dispose();
  }

  void _submit() {
    final parsed = _isMoney
        ? parseRupeesToPaise(_value.text)
        : int.tryParse(_value.text.trim());
    if (parsed == null || parsed < 0) {
      setState(() => _error = 'Enter a number that is not negative.');
      return;
    }
    Navigator.of(context).pop(parsed);
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return AlertDialog(
      title: Text('Edit ${widget.setting.label}'),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          TextField(
            controller: _value,
            decoration: InputDecoration(
              labelText: _isMoney ? 'Rupees' : widget.setting.unit,
            ),
          ),
          if (_error != null) ...<Widget>[
            const SizedBox(height: 8),
            Text(_error!, style: TextStyle(color: palette.errorText)),
          ],
        ],
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Cancel'),
        ),
        FilledButton(onPressed: _submit, child: const Text('Save')),
      ],
    );
  }
}
