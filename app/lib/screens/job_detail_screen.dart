import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../domain/money.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';

/// One saved job, line by line.
///
/// The rate on each line is the rate the job was priced at, kept with the line.
/// It is deliberately not looked up on the rate card again: that would let an
/// edit made months later rewrite a price a customer was already given.
class JobDetailScreen extends StatefulWidget {
  const JobDetailScreen({
    required this.client,
    required this.jobId,
    required this.reference,
    super.key,
  });

  final ApiClient client;
  final int jobId;
  final String reference;

  @override
  State<JobDetailScreen> createState() => _JobDetailScreenState();
}

class _JobDetailScreenState extends State<JobDetailScreen> {
  Job? _job;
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
      final job = await widget.client.getJob(widget.jobId);
      if (!mounted) {
        return;
      }
      setState(() {
        _job = job;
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

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(widget.reference)),
      body: _body(palette),
    );
  }

  Widget _body(AppPalette palette) {
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_loadError != null) {
      return ErrorPanel(message: _loadError!, onRetry: _load);
    }
    final job = _job;
    if (job == null) {
      return const SizedBox.shrink();
    }

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      children: <Widget>[
        if (job.isSample)
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Text(
              'This is sample data. The job, the customer and the figures are '
              'made up.',
              style: TextStyle(
                color: palette.sampleBannerText,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        Text(job.title, style: Theme.of(context).textTheme.headlineSmall),
        const SizedBox(height: 4),
        Text(
          '${job.jobDate}'
          '${job.customer.isEmpty ? '' : ' · ${job.customer}'}',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 16),
        for (final line in job.lines) _lineRow(line, palette),
        const Divider(height: 24),
        _totalRow('Lines', '₹${formatInr(job.subtotalPaise)}', palette),
        if (job.minimumApplied)
          Padding(
            padding: const EdgeInsets.only(top: 4, bottom: 4),
            child: Text(
              'The lines came to less than the shop minimum of '
              '₹${formatInr(job.minimumChargePaise)} in force when this job '
              'was priced, so the minimum is what was charged.',
              style: TextStyle(color: palette.adjustedText, fontSize: 12),
            ),
          ),
        _totalRow('Total', '₹${formatInr(job.totalPaise)}', palette),
        const SizedBox(height: 8),
        Text(
          'Quoted on ${job.jobDate}, valid until ${job.validUntil}',
          style: TextStyle(color: palette.mutedText, fontSize: 12),
        ),
        if (job.notes.isNotEmpty) ...<Widget>[
          const SizedBox(height: 16),
          Text('Notes', style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 4),
          Text(job.notes),
        ],
      ],
    );
  }

  Widget _lineRow(JobLine line, AppPalette palette) {
    final note = _adjustmentNote(line);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  '${line.lineNo}. ${line.rateCode}'
                  '${line.description.isEmpty ? '' : ' — ${line.description}'}',
                ),
              ),
              Text(
                '₹${formatInr(line.amountPaise)}',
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
            Text(note,
                style: TextStyle(color: palette.adjustedText, fontSize: 12)),
        ],
      ),
    );
  }

  /// The same wording the pricing screen uses, for the same reason: a billed
  /// quantity that is not the quantity asked for has to say which rule changed
  /// it.
  String? _adjustmentNote(JobLine line) {
    final asked = formatQuantity(line.quantityMilli);
    final billed = formatQuantity(line.billedQuantityMilli);
    if (line.clampedAtMaximum) {
      return 'Asked for $asked ${line.unit}; billed at the rate\'s maximum of '
          '$billed.';
    }
    if (line.minimumApplied) {
      return 'Asked for $asked ${line.unit}; billed at the rate\'s minimum of '
          '$billed.';
    }
    if (line.roundedUpToStep) {
      return 'Asked for $asked ${line.unit}; billed in steps, so $billed was '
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
}
