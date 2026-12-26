// Package displaytext makes a string the app did not write safe to draw: a
// directory name, a path, or an error text that embeds one. It imports only
// the standard library, so the packages that read such a string and the ones
// that draw it can both use it.
package displaytext

import (
	"fmt"
	"strings"
	"unicode"
)

// The tag characters, which spell the region of a flag. Each one is the ASCII
// character at tagBase below it.
const (
	tagBase  rune = 0xe0000
	firstTag rune = 0xe0020
	lastTag  rune = 0xe007f
)

// showTags keeps the flags that Unicode lists as emoji and replaces each tag
// character outside one by its code point as text. A terminal and a browser
// draw nothing for it, and an agent reads it as ASCII. No other region is
// kept: any word of its length would then hide behind a flag. The braces mean
// nothing in HTML, in Markdown and in a JSON string.
var showTags = strings.NewReplacer(tagReplacements()...)

func tagReplacements() []string {
	var pairs []string
	for _, region := range []string{"gbeng", "gbsct", "gbwls"} {
		flag := []rune{0x1f3f4}
		for _, letter := range region {
			flag = append(flag, tagBase+letter)
		}
		flag = append(flag, lastTag)
		pairs = append(pairs, string(flag), string(flag))
	}
	for tag := firstTag; tag <= lastTag; tag++ {
		pairs = append(pairs, string(tag), fmt.Sprintf("{%U}", tag))
	}
	return pairs
}

// shapes reports whether r is a format character OneLine keeps: a joiner,
// which shapes an emoji sequence or a script, or a tag character of a flag,
// the only ones showTags leaves.
func shapes(r rune) bool {
	return unicode.Is(unicode.Join_Control, r) || (r >= firstTag && r <= lastTag)
}

// OneLine returns s as one drawable line: each control character and each
// line or paragraph separator becomes a space, because a newline adds a line
// to the frame and an escape sequence runs in the terminal. Each format
// character that shapes nothing is dropped: a bidirectional control changes
// the order in which a terminal draws the cells beside it, and a soft hyphen
// or a number mark is measured as no cell and drawn by many terminals as one.
// A tag character outside a flag shows as text, such as {U+E0061}.
func OneLine(s string) string {
	// Printable ASCII stays as it is, and a long text is mostly that.
	if !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' }) {
		return s
	}
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp):
			return ' '
		case unicode.Is(unicode.Cf, r) && !shapes(r):
			return -1
		}
		return r
	}, showTags.Replace(s))
}

// Lines is OneLine for a text whose line feeds the app wrote itself: each line
// is cleaned, and the line feeds stay.
func Lines(s string) string {
	lines := strings.Split(s, "\n")
	for idx, line := range lines {
		lines[idx] = OneLine(line)
	}
	return strings.Join(lines, "\n")
}

// Visible reports whether s draws at least one cell that is not blank. White
// space and a format character draw none of their own, nor does a combining
// mark or a variation selector with no character before it, and a filler
// draws a blank one.
func Visible(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsSpace(r) &&
			!unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me, unicode.Other_Default_Ignorable_Code_Point)
	})
}
