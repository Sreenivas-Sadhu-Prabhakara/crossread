package domain

import (
	"go/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This app cites two sentences, and only two.
//
// Everything else it ships -- every rule row, every tier, every setting -- is an
// editable default with no source, and the interface and the published page
// both say so. That is deliberate: a citation this app cannot hold up is worse
// than no citation, and the two below are the only claims it can hold up from
// the machine it was built on.
//
// Both are doc comments in the Go standard library, which is the reader this
// app actually uses. They are quoted here, and this test finds each one in the
// file it comes from, whitespace-normalised because a doc comment is wrapped
// across lines. A quote that has moved or changed wording fails the build
// rather than staying on the page as a sentence nobody can find.
type citation struct {
	// What the citation is for.
	subject string
	// The file it is in, relative to the root of the Go source tree.
	file string
	// The sentence, exactly as the source carries it apart from line breaks.
	quote string
}

func citations() []citation {
	return []citation{
		{
			subject: "how the line and column numbers on every finding are arrived at",
			file:    "src/encoding/csv/reader.go",
			quote: "Numbering of lines and columns starts at 1; " +
				"columns are counted in bytes, not runes.",
		},
		{
			subject: "what the shortest round-tripping form of a binary64 number is",
			file:    "src/strconv/number.go",
			quote: "The special precision -1 uses the smallest number of digits " +
				"necessary such that ParseFloat will return f exactly.",
		},
	}
}

// CitedQuotes is the two sentences, for the page that prints them.
//
// The explainer quotes them and names where they are; this is where the strings
// live, so the page and the test cannot drift apart.
func CitedQuotes() []string {
	out := []string{}
	for _, c := range citations() {
		out = append(out, c.quote)
	}
	return out
}

// CitedSources is where each of those sentences is, in the same order.
func CitedSources() []string {
	out := []string{}
	for _, c := range citations() {
		out = append(out, "the Go standard library, "+c.file)
	}
	return out
}

func normaliseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// TestEveryCitedSentenceIsInTheFileItNamesVerbatim.
func TestEveryCitedSentenceIsInTheFileItNamesVerbatim(t *testing.T) {
	root := build.Default.GOROOT
	if root == "" {
		t.Fatal("no Go source tree to check the citations against, so neither of them can be stood behind")
	}
	for _, c := range citations() {
		path := filepath.Join(root, filepath.FromSlash(c.file))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v — a citation that cannot be opened is not a citation", c.file, err)
			continue
		}
		// The quote is a doc comment, so it arrives wrapped across lines with a
		// "//" on each one. Both sides are normalised before they are compared:
		// the wrapping is the source's formatting and not part of the sentence.
		haystack := normaliseSpace(strings.ReplaceAll(string(raw), "//", " "))
		if !strings.Contains(haystack, normaliseSpace(c.quote)) {
			t.Errorf("%s does not carry the sentence this app quotes for %s:\n  %q",
				c.file, c.subject, c.quote)
		}
	}
}

// TestTheSelfTestFindsAMissingQuote: a test that looked for a sentence with a
// method that could never fail would certify anything.
func TestTheSelfTestFindsAMissingQuote(t *testing.T) {
	root := build.Default.GOROOT
	if root == "" {
		t.Fatal("no Go source tree")
	}
	raw, err := os.ReadFile(filepath.Join(root, "src", "strconv", "number.go"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	haystack := normaliseSpace(strings.ReplaceAll(string(raw), "//", " "))
	invented := "The special precision -2 uses the largest number of digits available."
	if strings.Contains(haystack, normaliseSpace(invented)) {
		t.Fatal("a sentence nobody wrote was found in the source, so the check proves nothing")
	}
}

// TestTheCitedQuotesAreTheOnesTheExplainerPrints holds the page and this file
// together. The explainer is checked separately by scripts/check_explainer.sh;
// this is the half that lives in Go.
func TestTheCitedQuotesAreTheOnesTheExplainerPrints(t *testing.T) {
	page, err := os.ReadFile("../../explainer/index.html")
	if err != nil {
		t.Skipf("the explainer is not written yet: %v", err)
	}
	text := normaliseSpace(string(page))
	for i, quote := range CitedQuotes() {
		if !strings.Contains(text, normaliseSpace(quote)) {
			t.Errorf("the explainer does not print the sentence it cites from %s", CitedSources()[i])
		}
	}
}
