import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/date.dart';
import '../domain/models.dart';
import '../domain/money.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/provenance_chip.dart';

/// Price a job: pick rates off the rate card, say how much of each, and see
/// what the job comes to.
///
/// Each line shows the provenance of the rate it is priced at, because a total
/// built out of shipped placeholders is a different kind of number from one
/// built out of the shop's own rates, and the person quoting it should be able
/// to see which they have.
class QuoteScreen extends StatefulWidget {
  const QuoteScreen({
    required this.client,
    required this.ratesRevision,
    required this.onJobSaved,
    super.key,
  });

  final ApiClient client;

  /// Changes when the rate card is written to. The form reloads its rates, so
  /// a price can never be quoted from a rate that has since been edited.
  final int ratesRevision;

  final VoidCallback onJobSaved;

  @override
  State<QuoteScreen> createState() => _QuoteScreenState();
}

class _QuoteScreenState extends State<QuoteScreen> {
  final TextEditingController _reference = TextEditingController();
  final TextEditingController _title = TextEditingController();
  final TextEditingController _customer = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  late final TextEditingController _jobDate = TextEditingController(
    text: JobDate.fromDateTime(DateTime.now()).toString(),
  );

  final List<_LineEntry> _lines = <_LineEntry>[];

  List<Rate> _rates = <Rate>[];
  PricingSettings _settings = const PricingSettings();
  List<Setting> _settingRows = <Setting>[];

  bool _loading = true;
  String? _loadError;
  bool _busy = false;
  Quote? _quote;
  Map<String, String> _fieldErrors = <String, String>{};

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(QuoteScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.ratesRevision != widget.ratesRevision) {
      _load();
    }
  }

  @override
  void dispose() {
    _reference.dispose();
    _title.dispose();
    _customer.dispose();
    _notes.dispose();
    _jobDate.dispose();
    for (final line in _lines) {
      line.dispose();
    }
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final rates = await widget.client.listRates();
      final settings = await widget.client.listSettings();
      if (!mounted) {
        return;
      }
      setState(() {
        _rates = rates;
        _settingRows = settings;
        _settings = PricingSettings.from(settings);
        _loading = false;
        // A line whose rate has been retired since it was added would be
        // priced at nothing; drop the selection and make the person choose
        // again rather than quietly leaving it out of the total.
        for (final line in _lines) {
          if (!_rates.any((r) => r.code == line.rateCode)) {
            line.rateCode = null;
          }
        }
        if (_lines.isEmpty && _rates.isNotEmpty) {
          _lines.add(_LineEntry(rateCode: _rates.first.code));
        }
        // The rates behind the last price may have changed under it.
        _quote = null;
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

  List<LineDraft>? _drafts() {
    final drafts = <LineDraft>[];
    for (final line in _lines) {
      final code = line.rateCode;
      if (code == null) {
        continue;
      }
      final quantity = parseQuantityToMilli(line.quantity.text);
      if (quantity == null) {
        return null;
      }
      drafts.add(LineDraft(
        rateCode: code,
        description: line.description.text.trim(),
        quantityMilli: quantity,
      ));
    }
    return drafts;
  }

  Future<void> _price() async {
    final drafts = _drafts();
    if (drafts == null) {
      setState(() {
        _fieldErrors = <String, String>{
          'lines': 'Every quantity must be a number, e.g. 4.500.',
        };
        _quote = null;
      });
      return;
    }
    setState(() {
      _busy = true;
      _fieldErrors = <String, String>{};
    });
    try {
      final quote = await widget.client.estimate(
        jobDate: _jobDate.text.trim(),
        lines: drafts,
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _quote = quote;
        _busy = false;
      });
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() {
        _busy = false;
        _quote = null;
        _fieldErrors = e.fieldErrors;
      });
    }
  }

  Future<void> _save() async {
    final drafts = _drafts();
    if (drafts == null) {
      return;
    }
    final date = JobDate.tryParse(_jobDate.text.trim());
    if (date == null) {
      setState(() => _fieldErrors = <String, String>{
            'jobDate': 'Job date must be YYYY-MM-DD.',
          });
      return;
    }

    final messenger = ScaffoldMessenger.of(context);
    setState(() {
      _busy = true;
      _fieldErrors = <String, String>{};
    });
    try {
      final job = await widget.client.createJob(JobDraft(
        reference: _reference.text.trim(),
        title: _title.text.trim(),
        customer: _customer.text.trim(),
        jobDate: date,
        notes: _notes.text.trim(),
        lines: drafts,
      ));
      if (!mounted) {
        return;
      }
      setState(() => _busy = false);
      widget.onJobSaved();
      messenger.showSnackBar(
        SnackBar(content: Text('Saved ${job.reference} at '
            '₹${formatInr(job.totalPaise)}.')),
      );
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() {
        _busy = false;
        _fieldErrors = e.fieldErrors;
      });
    }
  }

  Rate? _rateFor(String? code) {
    if (code == null) {
      return null;
    }
    for (final rate in _rates) {
      if (rate.code == code) {
        return rate;
      }
    }
    return null;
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

    final requestError = _fieldErrors['request'] ?? _fieldErrors['lines'];

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      children: <Widget>[
        Text('Price a job', style: Theme.of(context).textTheme.headlineSmall),
        const SizedBox(height: 4),
        Text(
          'Quantities are billed by each rate\'s own rules — its smallest '
          'billable quantity, the step it is billed in, and the most one line '
          'can carry. Where a rule changes a quantity, the line says so.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 16),
        _textField(_reference, 'Reference', error: _fieldErrors['reference']),
        _textField(_title, 'What the job is', error: _fieldErrors['title']),
        _textField(_customer, 'Customer (optional)',
            error: _fieldErrors['customer']),
        _textField(_jobDate, 'Job date (YYYY-MM-DD)',
            error: _fieldErrors['jobDate']),
        const SizedBox(height: 16),
        Text('Lines', style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 4),
        for (var i = 0; i < _lines.length; i++) _lineCard(i, palette),
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton.icon(
            onPressed: _rates.isEmpty
                ? null
                : () => setState(
                      () => _lines.add(_LineEntry(rateCode: _rates.first.code)),
                    ),
            icon: const Icon(Icons.add),
            label: const Text('Add a line'),
          ),
        ),
        const SizedBox(height: 8),
        _textField(_notes, 'Notes (optional)', maxLines: 3,
            error: _fieldErrors['notes']),
        const SizedBox(height: 16),
        if (requestError != null) ...<Widget>[
          Text(requestError, style: TextStyle(color: palette.errorText)),
          const SizedBox(height: 8),
        ],
        Row(
          children: <Widget>[
            Expanded(
              child: FilledButton.icon(
                onPressed: _busy ? null : _price,
                icon: const Icon(Icons.calculate),
                label: const Text('Price this job'),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: (_busy || _quote == null || !_quote!.ok)
                    ? null
                    : _save,
                icon: const Icon(Icons.save_outlined),
                label: const Text('Save this job'),
              ),
            ),
          ],
        ),
        const SizedBox(height: 20),
        if (_quote != null) _quoteCard(_quote!, palette),
        const SizedBox(height: 16),
        _minimumChargeNote(palette),
      ],
    );
  }

  Widget _textField(
    TextEditingController controller,
    String label, {
    int maxLines = 1,
    String? error,
  }) =>
      Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: TextField(
          controller: controller,
          maxLines: maxLines,
          decoration: InputDecoration(labelText: label, errorText: error),
        ),
      );

  Widget _lineCard(int index, AppPalette palette) {
    final line = _lines[index];
    final rate = _rateFor(line.rateCode);

    return Card(
      key: ValueKey<int>(line.id),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            DropdownButtonFormField<String>(
              initialValue: line.rateCode,
              decoration: const InputDecoration(labelText: 'Rate'),
              items: <DropdownMenuItem<String>>[
                for (final r in _rates)
                  DropdownMenuItem<String>(
                    value: r.code,
                    child: Text(r.label, overflow: TextOverflow.ellipsis),
                  ),
              ],
              onChanged: (value) => setState(() => line.rateCode = value),
            ),
            const SizedBox(height: 8),
            Row(
              children: <Widget>[
                Expanded(
                  child: TextField(
                    controller: line.quantity,
                    keyboardType:
                        const TextInputType.numberWithOptions(decimal: true),
                    decoration: InputDecoration(
                      labelText: 'Quantity${rate == null ? '' : ' (${rate.unit})'}',
                      errorText: _fieldErrors['lines[$index].quantityMilli'],
                    ),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: TextField(
                    controller: line.description,
                    decoration: const InputDecoration(
                      labelText: 'Description (optional)',
                    ),
                  ),
                ),
                IconButton(
                  tooltip: 'Remove this line',
                  onPressed: _lines.length == 1
                      ? null
                      : () => setState(() => _lines.removeAt(index).dispose()),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
            if (rate != null) ...<Widget>[
              const SizedBox(height: 8),
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      '₹${formatInr(rate.ratePaise)} per ${rate.unit}',
                      style: figureStyle.copyWith(color: palette.onSurface),
                    ),
                  ),
                  ProvenanceChip(source: rate.source),
                ],
              ),
              if (rate.isDefault)
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Text(
                    ProvenanceChip.defaultExplanation,
                    style: TextStyle(color: palette.mutedText, fontSize: 12),
                  ),
                ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _quoteCard(Quote quote, AppPalette palette) {
    if (!quote.ok) {
      return Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Text(
            quote.note,
            style: TextStyle(color: palette.mutedText, fontSize: 16),
          ),
        ),
      );
    }

    return Card(
      key: const ValueKey<String>('quote-result'),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text('This job comes to',
                style: Theme.of(context).textTheme.titleMedium),
            const SizedBox(height: 4),
            Text(
              '₹${formatInr(quote.totalPaise)}',
              style: figureStyle.copyWith(
                fontSize: 32,
                color: palette.onSurface,
              ),
            ),
            const SizedBox(height: 12),
            for (final line in quote.lines) _quoteLine(line, palette),
            const Divider(height: 24),
            _totalRow('Lines', '₹${formatInr(quote.subtotalPaise)}', palette),
            if (quote.minimumApplied)
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text(
                  'The lines came to less than the shop minimum of '
                  '₹${formatInr(quote.minimumChargePaise)}, so the minimum is '
                  'what is charged.',
                  style: TextStyle(color: palette.adjustedText, fontSize: 12),
                ),
              ),
            _totalRow('Total', '₹${formatInr(quote.totalPaise)}', palette),
            const SizedBox(height: 8),
            Text(
              'Valid until ${quote.validUntil}',
              style: TextStyle(color: palette.mutedText, fontSize: 12),
            ),
          ],
        ),
      ),
    );
  }

  Widget _quoteLine(QuoteLine line, AppPalette palette) {
    final note = _adjustmentNote(line);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  '${line.lineNo}. ${line.label}'
                  '${line.description.isEmpty ? '' : ' — ${line.description}'}',
                ),
              ),
              Text(
                line.notBillable ? '—' : '₹${formatInr(line.amountPaise)}',
                style: figureStyle.copyWith(color: palette.onSurface),
              ),
            ],
          ),
          Text(
            '${formatQuantity(line.billedQuantityMilli)} ${line.unit} '
            'at ₹${formatInr(line.unitRatePaise)}',
            style: TextStyle(color: palette.mutedText, fontSize: 12),
          ),
          if (note != null)
            Text(
              note,
              style: TextStyle(color: palette.adjustedText, fontSize: 12),
            ),
        ],
      ),
    );
  }

  /// The sentence under a line whose billed quantity is not the quantity that
  /// was asked for. A quantity that hit a boundary is a different figure, and
  /// showing it as an ordinary number would be showing a wrong number as fact.
  String? _adjustmentNote(QuoteLine line) {
    final asked = formatQuantity(line.quantityMilli);
    final billed = formatQuantity(line.billedQuantityMilli);
    if (line.notBillable) {
      return 'Nothing to bill for $asked ${line.unit} at this rate — it is '
          'not on the total.';
    }
    if (line.clampedAtMaximum) {
      return 'Asked for $asked ${line.unit}; this rate carries at most '
          '$billed on one line, so only $billed is billed.';
    }
    if (line.minimumApplied) {
      return 'Asked for $asked ${line.unit}; this rate is never billed under '
          '$billed.';
    }
    if (line.roundedUpToStep) {
      return 'Asked for $asked ${line.unit}; billed in steps, so $billed is '
          'charged.';
    }
    return null;
  }

  Widget _totalRow(String label, String value, AppPalette palette) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 2),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: <Widget>[
            Text(label),
            Text(value, style: figureStyle.copyWith(color: palette.onSurface)),
          ],
        ),
      );

  /// The minimum charge, with the provenance of the setting it came from. A
  /// figure that can raise a customer's price should not be the one number on
  /// the screen whose origin is unstated.
  Widget _minimumChargeNote(AppPalette palette) {
    Setting? minimum;
    for (final s in _settingRows) {
      if (s.key == settingMinimumJobChargePaise) {
        minimum = s;
      }
    }
    if (minimum == null) {
      return Text(
        'No minimum charge is set, so a small job is billed at what its lines '
        'come to.',
        style: TextStyle(color: palette.mutedText, fontSize: 12),
      );
    }
    return Row(
      children: <Widget>[
        Expanded(
          child: Text(
            _settings.minimumJobChargePaise > 0
                ? 'Shop minimum: ₹${formatInr(_settings.minimumJobChargePaise)} '
                    'for any job.'
                : 'No minimum charge is set.',
            style: TextStyle(color: palette.mutedText, fontSize: 12),
          ),
        ),
        ProvenanceChip(source: minimum.source),
      ],
    );
  }
}

/// One line of the form. It owns its own controllers, so removing a line
/// disposes exactly the controllers that line was using.
class _LineEntry {
  _LineEntry({this.rateCode}) : id = _nextId++;

  static int _nextId = 1;

  final int id;
  String? rateCode;
  final TextEditingController quantity = TextEditingController(text: '1.000');
  final TextEditingController description = TextEditingController();

  void dispose() {
    quantity.dispose();
    description.dispose();
  }
}
