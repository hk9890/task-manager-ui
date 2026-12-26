package hygiene

import (
	"slices"
	"strings"
	"testing"
)

// fencedLines marks the lines that sit inside a ``` or ~~~ fence, opening and
// closing markers included. A shell comment in a code block is not a heading,
// and a sample link in one is not a link the reader can follow. As in
// CommonMark, only a bare run of the opening character, at least as long as
// the opening run and indented at most 3 columns past it, closes the block:
// a ```` fence holds a ``` block whole.
func fencedLines(lines []string) map[int]bool {
	fenced := make(map[int]bool)
	var openChar byte
	openLen, openIndent := 0, 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		char, length := fenceRun(trimmed)
		switch {
		case openLen == 0 && length > 0:
			openChar, openLen, openIndent = char, length, indent
			fenced[i] = true
		case openLen > 0:
			fenced[i] = true
			if char == openChar && length >= openLen && length == len(trimmed) && indent <= openIndent+3 {
				openLen = 0
			}
		}
	}
	return fenced
}

// fenceRun returns the character and the length of the run of three or more
// backticks or tildes that starts trimmed, or a zero length when there is none.
// A backtick run followed by a backtick is inline code, not a fence.
func fenceRun(trimmed string) (byte, int) {
	if trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0
	}
	length := len(trimmed) - len(strings.TrimLeft(trimmed, trimmed[:1]))
	if length < 3 || (trimmed[0] == '`' && strings.Contains(trimmed[length:], "`")) {
		return 0, 0
	}
	return trimmed[0], length
}

func TestFencedLines(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		lines  []string
		fenced []int
	}{
		{
			name: "a longer fence holds a shorter inner fence",
			lines: []string{
				"# Sample",
				"````markdown",
				"```bash",
				"mise run ci",
				"```",
				"[x](docs/missing.md#nope)",
				"````",
				"[live](docs/OVERVIEW.md)",
			},
			fenced: []int{1, 2, 3, 4, 5, 6},
		},
		{
			name:   "a tilde line does not close a backtick fence",
			lines:  []string{"```", "~~~", "[x](a.md#b)", "```", "after"},
			fenced: []int{0, 1, 2, 3},
		},
		{
			name:   "a line with an info string does not close a fence",
			lines:  []string{"```", "```bash", "[x](a.md#b)", "```", "after"},
			fenced: []int{0, 1, 2, 3},
		},
		{
			name:   "a longer bare run closes a fence",
			lines:  []string{"```", "[x](a.md#b)", "````", "after"},
			fenced: []int{0, 1, 2},
		},
		{
			name: "a run indented 4 columns past the opener does not close it",
			lines: []string{
				"```markdown",
				"1. Step",
				"",
				"    ```bash",
				"    mise run ci",
				"    ```",
				"```",
				"[live](docs/OVERVIEW.md)",
				"## Heading",
			},
			fenced: []int{0, 1, 2, 3, 4, 5, 6},
		},
		{
			name:   "a backtick run followed by a backtick is not a fence",
			lines:  []string{"```x``` is code", "[x](a.md#b)"},
			fenced: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fenced := fencedLines(tc.lines)
			for i, line := range tc.lines {
				if want := slices.Contains(tc.fenced, i); fenced[i] != want {
					t.Errorf("line %d %q: fenced = %v, want %v", i, line, fenced[i], want)
				}
			}
		})
	}
}
