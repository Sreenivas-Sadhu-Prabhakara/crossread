package domain

import (
	"fmt"
	"strings"
)

// TextOptions controls how Report.Text renders.
type TextOptions struct {
	// Verbose adds the evidence lines and the sentence saying what the finding
	// does not settle, under each finding.
	Verbose bool
	// NoColour is accepted and ignored: this renderer emits no escape codes at
	// all, so piping it into a file produces the same bytes as reading it.
	NoColour bool
}

// Text renders a report the way the command line prints it.
//
// It returns a string and opens nothing: the domain does no I/O, so the caller
// decides where the text goes. Keeping the rendering here rather than in the
// command means the exact output a person reads in a terminal is covered by the
// tests in this package.
//
// The first line of every finding is deliberately in the shape editors and
// scripts already understand:
//
//	sales.csv:14: rows   CR-KEY-MERGE  4 distinct keys become 2 under "ieee754"
//
// so that a line can be clicked, grepped or cut on a colon without this app
// inventing a format of its own. A finding about the whole file rather than one
// place in it prints line 0, which is the convention for "the file itself".
func (r Report) Text(opts TextOptions) string {
	var b strings.Builder
	name := r.Filename
	if name == "" {
		name = "(unnamed)"
	}

	switch {
	case r.TooLarge:
		fmt.Fprintf(&b, "%s: not read: %d bytes, and the limit is %d\n", name, r.SizeBytes, r.LimitBytes)
		b.WriteString("nothing was read, so nothing here says the file agrees with itself\n")
		return b.String()
	case r.TooManyRows:
		fmt.Fprintf(&b, "%s: not read: it carries more than the %d rows one run covers\n", name, r.RowLimit)
		b.WriteString("nothing was read, so nothing here says the file agrees with itself\n")
		return b.String()
	case r.Unreadable:
		fmt.Fprintf(&b, "%s: not read: %s\n", name, r.UnreadableReason)
		b.WriteString("nothing was read, so nothing here says the file agrees with itself\n")
		return b.String()
	}

	for _, f := range r.Findings {
		fmt.Fprintf(&b, "%s:%d: %s %s  %s\n", name, f.Line, pad(f.Tier.Short(), 6), f.RuleCode, f.Detail)
		if !opts.Verbose {
			continue
		}
		if f.Column != "" {
			fmt.Fprintf(&b, "        column:    %s\n", f.Column)
		}
		if f.Evidence != "" {
			for _, line := range strings.Split(f.Evidence, "\n") {
				fmt.Fprintf(&b, "        | %s\n", line)
			}
		}
		if f.LeavesOpen != "" {
			fmt.Fprintf(&b, "        leaves open: %s\n", f.LeavesOpen)
		}
		if !f.InRollup {
			fmt.Fprintf(&b, "        not counted: %s carries no captured fixture\n", f.ConsumerCode)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "%s: %s over %s of %s, keyed on %q, separated by %s\n",
		name,
		plural(r.Count(), "finding", "findings"),
		plural(r.RowCount, "row", "rows"),
		plural(r.ColumnCount, "column", "columns"),
		r.KeyColumnUsed,
		r.DelimiterName)
	fmt.Fprintf(&b, "  %s, %d of them with a captured fixture; %s in use\n",
		plural(r.ConsumersConsidered, "consumer", "consumers"),
		r.ConsumersVerified,
		plural(r.RulesConsidered, "rule", "rules"))
	if r.NotComparable {
		b.WriteString("  nothing was compared: a file needs at least two rows under the header\n")
		return b.String()
	}
	if r.Count() > 0 {
		b.WriteString("  " + r.TierSummary() + "\n")
	}
	if r.KeyColumnNote != "" {
		b.WriteString("  key column: " + r.KeyColumnNote + "\n")
	}
	if r.PageNote != "" {
		b.WriteString("  page walk: " + r.PageNote + "\n")
	}
	if n := r.ExcludedFromRollup(); n > 0 {
		fmt.Fprintf(&b, "  %s kept out of the headline: no captured fixture stands behind them\n",
			plural(n, "finding", "findings"))
	}
	if cons := r.Consequences(); len(cons) > 0 {
		b.WriteString("  what this means for the rows:\n")
		for _, c := range cons {
			fmt.Fprintf(&b, "    - %s\n", c.Sentence)
		}
	}
	if r.Truncated {
		fmt.Fprintf(&b, "  the list stops at %d findings, which is where the setting is; there are more\n", r.TruncatedAt)
	}
	return b.String()
}

// TierSummary names how many findings landed in each tier that has any.
func (r Report) TierSummary() string {
	parts := []string{}
	for t := TierLowest; t <= TierHighest; t++ {
		if n := r.TierCounts[t]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s that %s",
				plural(n, "finding", "findings"), Tier(t).Phrase(n)))
		}
	}
	if n := r.TierCounts[0]; n > 0 {
		parts = append(parts, fmt.Sprintf("%s that %s",
			plural(n, "finding", "findings"), Tier(0).Phrase(n)))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, "; ")
}

func pad(s string, width int) string {
	for len(s) < width {
		s += " "
	}
	return s
}
