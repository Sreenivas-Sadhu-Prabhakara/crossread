import 'package:flutter/material.dart';

import '../domain/models.dart';
import '../theme.dart';

/// One finding, as the interface shows it.
///
/// Every finding here is an aggregate over the file, so the card leads with the
/// sentence and the number of rows it covers, then the examples, each anchored
/// to the row it came from, and then — always, never behind a disclosure — what
/// the finding does NOT settle.
class FindingCard extends StatelessWidget {
  const FindingCard({required this.finding, super.key});

  final Finding finding;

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
                _TierBadge(tier: finding.tier),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    finding.ruleCode,
                    style: TextStyle(
                      color: palette.mutedText,
                      fontWeight: FontWeight.w700,
                      fontSize: 12,
                      letterSpacing: 0.4,
                    ),
                  ),
                ),
                Text(
                  finding.affectedRows == 1
                      ? '1 row'
                      : '${finding.affectedRows} rows',
                  style: figureStyle.copyWith(
                      color: palette.mutedText, fontSize: 12),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(finding.detail,
                style: TextStyle(color: palette.onSurface, height: 1.4)),
            if (finding.column.isNotEmpty) ...<Widget>[
              const SizedBox(height: 6),
              Text('column "${finding.column}"',
                  style: TextStyle(color: palette.mutedText, fontSize: 12)),
            ],
            if (finding.evidenceLines.isNotEmpty) ...<Widget>[
              const SizedBox(height: 10),
              Container(
                width: double.infinity,
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: palette.readingSurface,
                  border: Border.all(color: palette.border),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    for (final line in finding.evidenceLines)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 2),
                        child: Text(line,
                            style: quotedLineStyle.copyWith(
                                color: palette.readingText)),
                      ),
                  ],
                ),
              ),
            ],
            if (finding.leavesOpen.isNotEmpty) ...<Widget>[
              const SizedBox(height: 10),
              Text('What this does not settle',
                  style: TextStyle(
                      color: palette.mutedText,
                      fontSize: 11,
                      fontWeight: FontWeight.w700,
                      letterSpacing: 0.5)),
              const SizedBox(height: 2),
              Text(finding.leavesOpen,
                  style: TextStyle(
                      color: palette.mutedText, fontSize: 12.5, height: 1.4)),
            ],
            if (!finding.inRollup) ...<Widget>[
              const SizedBox(height: 10),
              Text(
                'Not counted in the headline: ${finding.consumerCode} carries '
                'no captured fixture.',
                style: TextStyle(
                    color: palette.noticeText,
                    fontSize: 12.5,
                    fontWeight: FontWeight.w600),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _TierBadge extends StatelessWidget {
  const _TierBadge({required this.tier});

  final Tier tier;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final Color background;
    final Color foreground;
    switch (tier.value) {
      case 1:
        background = palette.unverifiedChipBackground;
        foreground = palette.unverifiedChipText;
      case 2:
        background = palette.ownChipBackground;
        foreground = palette.ownChipText;
      default:
        background = palette.defaultChipBackground;
        foreground = palette.defaultChipText;
    }
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      decoration: BoxDecoration(
        color: background,
        border: Border.all(color: foreground),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Text(
        tier.short,
        style: TextStyle(
            color: foreground, fontSize: 11, fontWeight: FontWeight.w700),
      ),
    );
  }
}
