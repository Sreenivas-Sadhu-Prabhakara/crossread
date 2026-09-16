import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../domain/money.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/provenance_chip.dart';
import 'job_detail_screen.dart';

/// The jobs already priced, newest first.
///
/// Every figure here is the snapshot taken when the job was priced, not a fresh
/// calculation: a price a customer has been given must not move because the
/// rate card was edited afterwards.
class JobsScreen extends StatefulWidget {
  const JobsScreen({
    required this.client,
    required this.jobsRevision,
    super.key,
  });

  final ApiClient client;

  /// Changes when a job is saved, so the list reloads.
  final int jobsRevision;

  @override
  State<JobsScreen> createState() => _JobsScreenState();
}

class _JobsScreenState extends State<JobsScreen> {
  List<Job> _jobs = <Job>[];
  bool _loading = true;
  String? _loadError;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(JobsScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.jobsRevision != widget.jobsRevision) {
      _load();
    }
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final jobs = await widget.client.listJobs();
      if (!mounted) {
        return;
      }
      setState(() {
        _jobs = jobs;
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

  void _open(Job job) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (context) => JobDetailScreen(
          client: widget.client,
          jobId: job.id,
          reference: job.reference,
        ),
      ),
    );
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

    final hasSample = _jobs.any((j) => j.isSample);

    return Column(
      children: <Widget>[
        if (hasSample) const SampleDataBanner(),
        Expanded(
          child: _jobs.isEmpty
              ? Center(
                  child: Padding(
                    padding: const EdgeInsets.all(24),
                    child: Text(
                      'No jobs saved yet. Price one and save it, and it will '
                      'be here.',
                      textAlign: TextAlign.center,
                      style: TextStyle(color: palette.mutedText),
                    ),
                  ),
                )
              : ListView.builder(
                  padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
                  itemCount: _jobs.length,
                  itemBuilder: (context, i) => _jobCard(_jobs[i], palette),
                ),
        ),
      ],
    );
  }

  Widget _jobCard(Job job, AppPalette palette) => Card(
        key: ValueKey<String>('job-${job.reference}'),
        child: ListTile(
          onTap: () => _open(job),
          title: Row(
            children: <Widget>[
              Expanded(child: Text(job.title)),
              if (job.isSample)
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                  decoration: BoxDecoration(
                    color: palette.sampleBannerBackground,
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Text(
                    'SAMPLE',
                    style: TextStyle(
                      color: palette.sampleBannerText,
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
            ],
          ),
          subtitle: Text(
            '${job.reference} · ${job.jobDate}'
            '${job.customer.isEmpty ? '' : ' · ${job.customer}'}',
            style: TextStyle(color: palette.mutedText),
          ),
          trailing: Text(
            '₹${formatInr(job.totalPaise)}',
            style: figureStyle.copyWith(color: palette.onSurface),
          ),
        ),
      );
}
