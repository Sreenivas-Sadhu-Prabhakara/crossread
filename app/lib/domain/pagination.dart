import 'models.dart';
import 'regime.dart';

/// How much work one walk may do, in keys examined.
///
/// A split-rule walk is not guaranteed to make progress -- the cursor
/// comparison can send it back over ground it has already covered -- so it is
/// given a fixed amount of work and, if it runs out, says so as its own
/// outcome. Reporting a walk that was cut short as a walk that found nothing
/// would be the worst available answer: it is exactly the configuration most
/// likely to be broken.
const int pageWalkComparisons = 5000000;

/// How many pages one walk may serve, bounded separately so a pathological
/// configuration is reported as not finishing rather than as running out of
/// comparisons.
const int pageWalkMaxPages = 20000;

/// What a keyset walk did. It is counted in KEYS, not in rows.
class PageWalk {
  PageWalk({
    required this.served,
    this.ran = false,
    this.notRunReason = '',
    this.pages = 0,
    this.skipped = const [],
    this.duplicated = const [],
    this.stopped = false,
    this.stoppedReason = '',
  });

  final bool ran;
  final String notRunReason;
  final int pages;
  final List<int> served;
  final List<int> skipped;
  final List<int> duplicated;

  /// True when the walk hit its budget without finishing, which is its own
  /// outcome and is never reported as "nothing found".
  final bool stopped;
  final String stoppedReason;
}

/// Simulates a keyset page walk over a set of distinct keys.
///
/// This is a port of backend/domain/pagination.go.
PageWalk walkPages(
  PageConfig cfg,
  String sortRule,
  String cursorRule,
  List<Reading> keys,
  List<Reading> cursorKeys,
  int budget,
) {
  final served = List<int>.filled(keys.length, 0);
  if (cfg.mode == PageMode.off || !PageMode.isKnown(cfg.mode)) {
    return PageWalk(served: served, notRunReason: 'no page walk was asked for');
  }
  if (cfg.size < 1) {
    return PageWalk(
        served: served, notRunReason: 'a page has to hold at least one key');
  }
  if (keys.length < 2) {
    return PageWalk(
        served: served,
        notRunReason: 'there are fewer than two distinct keys, so no page '
            'boundary exists');
  }
  if (!OrderRegime.isComputable(sortRule) ||
      !OrderRegime.isComputable(cursorRule)) {
    return PageWalk(
        served: served,
        notRunReason: 'one of the two ordering rules has no engine in this build');
  }

  final aOrder = orderIndices(sortRule, keys);
  final aRank = ranksFrom(aOrder);
  final bRank = ranksFrom(orderIndices(cursorRule, cursorKeys));

  var sameOrder = true;
  for (var i = 0; i < aRank.length; i++) {
    if (aRank[i] != bRank[i]) {
      sameOrder = false;
      break;
    }
  }
  if (sameOrder) {
    return PageWalk(
        served: served,
        notRunReason: 'the two rules put these keys in the same order, so '
            'nothing can diverge');
  }

  var work = budget < 1 ? pageWalkComparisons : budget;
  var page = aOrder.sublist(0, cfg.size > aOrder.length ? aOrder.length : cfg.size);
  var pages = 0;
  var stopped = false;
  var stoppedReason = '';

  while (true) {
    pages++;
    for (final idx in page) {
      served[idx] = served[idx] + 1;
    }

    var cursor = page[0];
    if (cfg.mode == PageMode.single) {
      // The reader picks what IT thinks is the last row of the page.
      for (final idx in page) {
        if (bRank[idx] > bRank[cursor]) cursor = idx;
      }
    } else {
      cursor = page[page.length - 1];
    }

    final next = <int>[];
    var exhausted = false;
    for (final idx in aOrder) {
      work--;
      if (work <= 0) {
        stopped = true;
        stoppedReason = 'the walk ran out of the comparisons one run is allowed';
        exhausted = true;
        break;
      }
      final after = cfg.mode == PageMode.single
          ? aRank[idx] > aRank[cursor]
          : bRank[idx] > bRank[cursor];
      if (after) {
        next.add(idx);
        if (next.length == cfg.size) break;
      }
    }
    if (exhausted || next.isEmpty) break;
    if (_same(next, page)) {
      stopped = true;
      stoppedReason = 'the walk asked for the same page twice running, so it '
          'never ends';
      break;
    }
    page = next;
    if (pages >= pageWalkMaxPages) {
      stopped = true;
      stoppedReason = 'the walk served more pages than one run is allowed';
      break;
    }
  }

  final skipped = <int>[];
  final duplicated = <int>[];
  for (final idx in aOrder) {
    if (served[idx] == 0) {
      skipped.add(idx);
    } else if (served[idx] > 1) {
      duplicated.add(idx);
    }
  }
  return PageWalk(
    ran: true, served: served, pages: pages, skipped: skipped,
    duplicated: duplicated, stopped: stopped, stoppedReason: stoppedReason,
  );
}

bool _same(List<int> a, List<int> b) {
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i] != b[i]) return false;
  }
  return true;
}

/// The indices of readings in the order the rule puts them.
List<int> orderIndices(String rule, List<Reading> readings) {
  final idx = [for (var i = 0; i < readings.length; i++) i];
  idx.sort((a, b) {
    final c = compareKeys(rule, readings[a], readings[b]);
    return c != 0 ? c : a.compareTo(b);
  });
  return idx;
}

/// Turns an ordering into a rank per index, so the walk compares numbers
/// instead of strings.
List<int> ranksFrom(List<int> order) {
  final rank = List<int>.filled(order.length, 0);
  for (var position = 0; position < order.length; position++) {
    rank[order[position]] = position;
  }
  return rank;
}

/// How many of the pairs of distinct keys two ordering rules put in a different
/// relative order, and how many pairs there are.
///
/// It is the exact number, not a sample: the pairs are counted by counting the
/// inversions of one ordering read in the other's sequence, which a merge sort
/// does in n log n.
(int, int) countDiscordantPairs(List<int> rankA, List<int> rankB) {
  final n = rankA.length;
  if (n < 2) return (0, 0);
  final total = n * (n - 1) ~/ 2;
  final seq = List<int>.filled(n, 0);
  for (var idx = 0; idx < n; idx++) {
    seq[rankA[idx]] = rankB[idx];
  }
  return (_countInversions(seq, List<int>.filled(n, 0), 0, n), total);
}

int _countInversions(List<int> seq, List<int> buf, int lo, int hi) {
  if (hi - lo < 2) return 0;
  final mid = lo + (hi - lo) ~/ 2;
  var count = _countInversions(seq, buf, lo, mid) +
      _countInversions(seq, buf, mid, hi);

  var left = lo, right = mid, out = lo;
  while (left < mid && right < hi) {
    if (seq[left] <= seq[right]) {
      buf[out] = seq[left];
      left++;
    } else {
      // Every remaining element of the left half is greater than this one.
      count += mid - left;
      buf[out] = seq[right];
      right++;
    }
    out++;
  }
  while (left < mid) {
    buf[out] = seq[left];
    left++;
    out++;
  }
  while (right < hi) {
    buf[out] = seq[right];
    right++;
    out++;
  }
  for (var i = lo; i < hi; i++) {
    seq[i] = buf[i];
  }
  return count;
}
