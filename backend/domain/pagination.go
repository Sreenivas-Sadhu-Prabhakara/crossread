package domain

import "sort"

// PageMode is which of the two keyset-pagination configurations to walk.
//
// The distinction is the whole reason this part of the app exists, and it is
// not a refinement: the two configurations have DIFFERENT CONSEQUENCES, and a
// tool that reported one consequence for both would be making a claim it cannot
// back.
type PageMode string

const (
	// PageOff walks nothing.
	PageOff PageMode = "off"

	// PageSingle is one mismatch: the server both ORDERs and compares its
	// cursor under the same rule, and the client that consumes the pages
	// believes a different rule and therefore picks the wrong row of the page
	// as "the last one".
	//
	// This configuration can serve a row twice. It CANNOT skip one, and that is
	// provable rather than lucky: the cursor is always a row of the page just
	// served, so its place in the server's own order is at or before the end of
	// that page, and the next page therefore starts at or before the true
	// boundary. TestSingleModeNeverSkips holds it.
	PageSingle PageMode = "single"

	// PageSplit is two rules in one query: the ORDER BY uses one, and the
	// `where key > cursor` comparison uses another. This is the configuration
	// that skips rows outright, because a comparison under the second rule can
	// exclude a key that the first rule places later.
	PageSplit PageMode = "split"
)

// Known reports whether m is one of the three modes.
func (m PageMode) Known() bool {
	return m == PageOff || m == PageSingle || m == PageSplit
}

// PageModeNames lists the modes a caller may ask for.
func PageModeNames() []string {
	return []string{string(PageOff), string(PageSingle), string(PageSplit)}
}

// PageConfig is the keyset walk a run was asked for.
type PageConfig struct {
	Mode PageMode
	Size int
	// SortConsumer names the consumer whose ordering rule the ORDER BY uses.
	SortConsumer string
	// CursorConsumer names the consumer whose ordering rule the cursor
	// comparison uses under PageSplit, and the one the client believes under
	// PageSingle.
	CursorConsumer string
}

// PageWalk is what a keyset walk did.
//
// It is counted in KEYS, not in rows, and the report says so. Keyset pagination
// over a key that repeats is broken before any of this starts, and that is
// reported separately; walking distinct keys is the only way to say something
// true about the configuration itself rather than about the repeats.
type PageWalk struct {
	// Ran is false when the walk was not attempted at all.
	Ran bool
	// NotRunReason says why, when Ran is false.
	NotRunReason string
	// Pages is how many pages were served.
	Pages int
	// Served counts how many times each key index was served.
	Served []int
	// Skipped and Duplicated are key indices, in the walk's own sort order.
	//
	// Skipped is populated ONLY by a walk that finished. A key no page had
	// served when the walk was cut short has not been shown to be a skip: the
	// walk stopped, so nothing was established about the pages it never got to.
	// Those keys go to Unreached instead, and a walk that stopped therefore
	// reports no skips at all. Calling them skips is how the single-mismatch
	// mode came to print "N keys are never served at all" in the same report as
	// its own proof that it cannot skip one.
	Skipped    []int
	Duplicated []int
	// Unreached is the keys no page had served at the moment the walk was
	// stopped. It is only ever non-empty when Stopped is true, and it is
	// reported under the no-progress finding, which already says its counts are
	// a floor. A duplicate is not treated this way: a key served on two pages
	// was observed being served twice, and stopping early cannot un-observe it.
	Unreached []int
	// Stopped is true when the walk hit its budget without finishing, which is
	// its own outcome and is never reported as "nothing found".
	Stopped bool
	// StoppedReason says which budget ran out.
	StoppedReason string
}

// SkippedCount, DuplicatedCount and UnreachedCount are how many distinct keys
// landed in each state.
func (w PageWalk) SkippedCount() int    { return len(w.Skipped) }
func (w PageWalk) DuplicatedCount() int { return len(w.Duplicated) }
func (w PageWalk) UnreachedCount() int  { return len(w.Unreached) }

// PageWalkComparisons bounds the total work one walk may do.
//
// A split-rule walk is not guaranteed to make progress -- the cursor comparison
// can send it back over ground it has already covered -- so it is given a fixed
// amount of work and, if it runs out, says so as its own outcome. Reporting a
// walk that was cut short as a walk that found nothing would be the worst
// available answer: it is exactly the configuration most likely to be broken.
const PageWalkComparisons = 5000000

// pageWalkMaxPages bounds the page count separately, so a pathological
// configuration is reported as not finishing rather than as running out of
// comparisons.
const pageWalkMaxPages = 20000

// WalkPages simulates a keyset page walk over a set of distinct keys.
//
// keys are the distinct key cells, each already read by the SORT consumer.
// cursorKeys are the same cells in the same order, read by the CURSOR consumer;
// under PageSingle that is the rule the client believes, and under PageSplit it
// is the rule the comparison in the query uses.
// budget is how much work the walk may do, in keys examined. Evaluate passes
// PageWalkComparisons; a test passes a small number so the out-of-budget
// outcome can be reached without building a file big enough to reach it by
// accident.
func WalkPages(cfg PageConfig, sortRule, cursorRule OrderRegime,
	keys, cursorKeys []Reading, budget int) PageWalk {

	w := PageWalk{Served: make([]int, len(keys))}
	if cfg.Mode == PageOff || !cfg.Mode.Known() {
		w.NotRunReason = "no page walk was asked for"
		return w
	}
	if cfg.Size < 1 {
		w.NotRunReason = "a page has to hold at least one key"
		return w
	}
	if len(keys) < 2 {
		w.NotRunReason = "there are fewer than two distinct keys, so no page boundary exists"
		return w
	}
	if !sortRule.Computable() || !cursorRule.Computable() {
		w.NotRunReason = "one of the two ordering rules has no engine in this build"
		return w
	}

	aOrder := orderIndices(sortRule, keys)
	aRank := ranksFrom(aOrder)
	bOrder := orderIndices(cursorRule, cursorKeys)
	bRank := ranksFrom(bOrder)

	if sameRanks(aRank, bRank) {
		w.NotRunReason = "the two rules put these keys in the same order, so nothing can diverge"
		return w
	}

	w.Ran = true
	work := budget
	if work < 1 {
		work = PageWalkComparisons
	}
	page := takeFirst(aOrder, cfg.Size)

	for {
		w.Pages++
		for _, idx := range page {
			w.Served[idx]++
		}

		var cursor int
		if cfg.Mode == PageSingle {
			// The client picks what IT thinks is the last row of the page.
			cursor = page[0]
			for _, idx := range page[1:] {
				if bRank[idx] > bRank[cursor] {
					cursor = idx
				}
			}
		} else {
			// The server's own last row of the page.
			cursor = page[len(page)-1]
		}

		next := make([]int, 0, cfg.Size)
		exhausted := false
		for _, idx := range aOrder {
			work--
			if work <= 0 {
				w.Stopped = true
				w.StoppedReason = "the walk ran out of the comparisons one run is allowed"
				exhausted = true
				break
			}
			after := false
			if cfg.Mode == PageSingle {
				after = aRank[idx] > aRank[cursor]
			} else {
				after = bRank[idx] > bRank[cursor]
			}
			if after {
				next = append(next, idx)
				if len(next) == cfg.Size {
					break
				}
			}
		}
		if exhausted || len(next) == 0 {
			break
		}
		if sameIndices(next, page) {
			w.Stopped = true
			w.StoppedReason = "the walk asked for the same page twice running, so it never ends"
			break
		}
		page = next
		if w.Pages >= pageWalkMaxPages {
			w.Stopped = true
			w.StoppedReason = "the walk served more pages than one run is allowed"
			break
		}
	}

	// A key nobody served is a SKIP only if the walk got to the end. If the walk
	// was stopped, the same key is UNREACHED: the walk would have carried on,
	// and what it would have served is not known.
	for _, idx := range aOrder {
		switch {
		case w.Served[idx] == 0 && w.Stopped:
			w.Unreached = append(w.Unreached, idx)
		case w.Served[idx] == 0:
			w.Skipped = append(w.Skipped, idx)
		case w.Served[idx] > 1:
			w.Duplicated = append(w.Duplicated, idx)
		}
	}
	return w
}

// orderIndices returns the indices of readings in the order the rule puts them.
func orderIndices(rule OrderRegime, readings []Reading) []int {
	idx := make([]int, len(readings))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		c := CompareKeys(rule, readings[idx[a]], readings[idx[b]])
		if c != 0 {
			return c < 0
		}
		return idx[a] < idx[b]
	})
	return idx
}

// ranksFrom turns an ordering into a rank per index, so the walk compares
// integers instead of strings.
func ranksFrom(order []int) []int {
	rank := make([]int, len(order))
	for position, idx := range order {
		rank[idx] = position
	}
	return rank
}

func sameRanks(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameIndices(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func takeFirst(order []int, n int) []int {
	if n > len(order) {
		n = len(order)
	}
	out := make([]int, n)
	copy(out, order[:n])
	return out
}

// CountDiscordantPairs is how many of the pairs of distinct keys two ordering
// rules put in a different relative order.
//
// It is the exact number, not a sample: the pairs are counted by counting the
// inversions of one ordering read in the other's sequence, which a merge sort
// does in n log n. A tool that sampled here would be reporting a guess at
// exactly the figure a reader would quote.
//
// The second return is the total number of pairs, so a reader can see one
// against the other.
func CountDiscordantPairs(rankA, rankB []int) (int64, int64) {
	n := int64(len(rankA))
	total := n * (n - 1) / 2
	if n < 2 {
		return 0, 0
	}
	// Read the keys in A's order and write down B's rank for each; every
	// inversion in that sequence is a pair the two rules disagree about.
	seq := make([]int, len(rankA))
	for idx, ra := range rankA {
		seq[ra] = rankB[idx]
	}
	buf := make([]int, len(seq))
	return countInversions(seq, buf), total
}

// countInversions counts the inversions of a permutation with a merge sort. It
// rewrites seq into sorted order as it goes, which the caller does not mind.
func countInversions(seq, buf []int) int64 {
	if len(seq) < 2 {
		return 0
	}
	mid := len(seq) / 2
	count := countInversions(seq[:mid], buf[:mid]) + countInversions(seq[mid:], buf[mid:])

	left, right, out := 0, mid, 0
	for left < mid && right < len(seq) {
		if seq[left] <= seq[right] {
			buf[out] = seq[left]
			left++
		} else {
			// Every remaining element of the left half is greater than this
			// one, so each of them is an inversion with it.
			count += int64(mid - left)
			buf[out] = seq[right]
			right++
		}
		out++
	}
	for left < mid {
		buf[out] = seq[left]
		left++
		out++
	}
	for right < len(seq) {
		buf[out] = seq[right]
		right++
		out++
	}
	copy(seq, buf[:len(seq)])
	return count
}
