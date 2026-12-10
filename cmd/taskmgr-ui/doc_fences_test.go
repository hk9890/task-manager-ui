package main

import (
	"strings"
	"testing"
)

// fencedLines marks the lines that sit inside a ``` or ~~~ fence, opening and
// closing markers included. A shell comment in a code block is not a heading,
// and a sample link in one is not a link the reader can follow. As in
// CommonMark, only a bare run of the opening character, at least as long as
// the opening run, closes the block: a ```` fence holds a ``` block whole.
func fencedLines(lines []string) map[int]bool {
	fenced := make(map[int]bool)
	var openChar byte
	openLen := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		char, length := fenceRun(trimmed)
		switch {
		case openLen == 0 && length > 0:
			openChar, openLen = char, length
			fenced[i] = true
		case openLen > 0:
			fenced[i] = true
			if char == openChar && length >= openLen && length == len(trimmed) {
				openLen = 0
			}
		}
	}
	return fenced
}

// fenceRun returns the character and the length of the run of three or more
// backticks or tildes that starts trimmed, or a zero length when there is none.
func fenceRun(trimmed string) (byte, int) {
	if trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0
	}
	length := len(trimmed) - len(strings.TrimLeft(trimmed, trimmed[:1]))
	if length < 3 {
		return 0, 0
	}
	return trimmed[0], length
}

func TestFencedLinesHoldsAShorterInnerFence(t *testing.T) {
	t.Parallel()
	lines := []string{
		"# Sample",
		"````markdown",
		"```bash",
		"mise run ci",
		"```",
		"[x](docs/missing.md#nope)",
		"````",
		"[live](docs/OVERVIEW.md)",
	}

	fenced := fencedLines(lines)

	for i, line := range lines {
		want := i >= 1 && i <= 6
		if fenced[i] != want {
			t.Errorf("line %d %q: fenced = %v, want %v", i, line, fenced[i], want)
		}
	}
}
