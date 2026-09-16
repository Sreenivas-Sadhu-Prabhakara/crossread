import 'package:flutter/material.dart';

import '../domain/models.dart';
import '../theme.dart';

/// The marker that says whether a row is still exactly as this app shipped it.
///
/// Every screen that shows or edits a corpus row renders one, so a reader can
/// tell a regime they chose from one that arrived in the box at a glance. The
/// outline carries the distinction as well as the fill, for a reader who cannot
/// separate the two fills.
class ProvenanceChip extends StatelessWidget {
  const ProvenanceChip({required this.source, super.key});

  final Source source;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final isDefault = source.isDefault;
    return _Chip(
      label: isDefault ? 'shipped default' : 'yours',
      background:
          isDefault ? palette.defaultChipBackground : palette.ownChipBackground,
      foreground: isDefault ? palette.defaultChipText : palette.ownChipText,
    );
  }
}

/// The marker that says whether a golden fixture stands behind a consumer.
///
/// An unverified consumer is still run and its findings are still shown; they
/// are kept out of the headline. Saying so on the row is the whole point: a
/// reading rule nobody has run anything through is a guess, and a guess that
/// looks like a capture is the defect this marker exists to prevent.
class VerifiedChip extends StatelessWidget {
  const VerifiedChip({required this.consumer, super.key});

  final Consumer consumer;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    if (!consumer.verified) {
      return _Chip(
        label: 'UNVERIFIED',
        background: palette.unverifiedChipBackground,
        foreground: palette.unverifiedChipText,
      );
    }
    return _Chip(
      label: 'captured',
      background: palette.defaultChipBackground,
      foreground: palette.defaultChipText,
    );
  }
}

class _Chip extends StatelessWidget {
  const _Chip({
    required this.label,
    required this.background,
    required this.foreground,
  });

  final String label;
  final Color background;
  final Color foreground;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      decoration: BoxDecoration(
        color: background,
        border: Border.all(color: foreground),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: foreground,
          fontSize: 11,
          fontWeight: FontWeight.w700,
          letterSpacing: 0.4,
        ),
      ),
    );
  }
}

/// The banner that stays up while made-up runs are on screen.
///
/// It goes away when the sample rows do, and not before: a demonstration that
/// looks like somebody's own files is a false claim, whatever the copy
/// underneath says. It says where the rows came from and stops there, because
/// this app has no delete and an instruction it does not implement would be a
/// false claim in shipped copy.
class SampleDataBanner extends StatelessWidget {
  const SampleDataBanner({super.key});

  static const String message =
      'SAMPLE DATA — the runs marked $sampleReferencePrefix are made up, and so '
      'are the files behind them. They are here because this copy was started '
      'with --seed=demo.';

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
      color: palette.sampleBannerBackground,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(Icons.info_outline, size: 18, color: palette.sampleBannerText),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              style: TextStyle(
                color: palette.sampleBannerText,
                fontSize: 13,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
