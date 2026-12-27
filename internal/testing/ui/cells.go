package ui

import (
	"image/color"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
)

// Plain returns s without its SGR sequences: the text a test asserts on when
// colour and weight do not matter.
func Plain(s string) string {
	return textutil.StripANSI(s)
}

// DrawnIn is text drawn in the foreground c, as Lip Gloss opens such a run.
func DrawnIn(c color.Color, text string) string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Foreground(c).Render("x"), "x")
	return on + text
}

var sgrPattern = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// SGRBefore is the parameters of the last SGR sequence before text on line, ""
// without one. A style that is written as several sequences, such as a band and
// the text colour on it, gives the last one alone.
func SGRBefore(tb testing.TB, line, text string) string {
	tb.Helper()

	before, _, found := strings.Cut(line, text)
	if !found {
		tb.Fatalf("%q is not on the line in one run: %q", text, line)
	}
	codes := sgrPattern.FindAllStringSubmatch(before, -1)
	if len(codes) == 0 {
		return ""
	}
	return codes[len(codes)-1][1]
}

// Foreground is the SGR parameter Lip Gloss writes for a foreground in c.
func Foreground(c color.Color) string {
	return sgrPattern.FindStringSubmatch(DrawnIn(c, ""))[1]
}

// LineOf is the line of view that text is drawn on. The text must appear
// exactly once.
func LineOf(tb testing.TB, view, text string) string {
	tb.Helper()

	_, y := FindCell(tb, view, text)
	return strings.Split(view, "\n")[y]
}

// FindCell returns the terminal cell where text starts in a rendered view,
// with (0, 0) the view's first cell. It is how a hit-test test asks "where was
// this drawn" of the renderer itself instead of repeating its arithmetic. The
// text must appear exactly once.
func FindCell(tb testing.TB, view, text string) (x, y int) {
	tb.Helper()

	found := false
	for row, line := range strings.Split(Plain(view), "\n") {
		idx := strings.Index(line, text)
		if idx < 0 {
			continue
		}
		if found || strings.Count(line, text) > 1 {
			tb.Fatalf("FindCell: %q appears more than once in view:\n%s", text, view)
		}
		found = true
		x, y = lipgloss.Width(line[:idx]), row
	}
	if !found {
		tb.Fatalf("FindCell: %q not found in view:\n%s", text, view)
	}
	return x, y
}

// activeProfile is the colour profile Downsample renders for. Unless a test
// asks for a profile, the suite renders as output that is not a terminal: no
// SGR sequence at all.
var activeProfile = colorprofile.NoTTY

// ForceTrueColor renders with full colour for the rest of the test. The suite
// otherwise renders without any, which hides what a background says. The
// profile is process-wide, so a test that calls this must not be parallel.
func ForceTrueColor(tb testing.TB) {
	tb.Helper()
	UseColorProfile(tb, colorprofile.TrueColor)
}

// UseColorProfile renders with profile for the rest of the test, and restores
// the profile the test had in its cleanup. A test of a 256- or a 16-colour
// terminal uses it. The profile is process-wide, so a test that calls this
// must not be parallel.
func UseColorProfile(tb testing.TB, profile colorprofile.Profile) {
	tb.Helper()
	previous := activeProfile
	activeProfile = profile
	tb.Cleanup(func() { activeProfile = previous })
}

// Downsample returns rendered output as a terminal of the test's colour
// profile shows it. Lip Gloss renders every colour in true colour and leaves
// the profile to the program's output, which a test that reads a View
// directly does not pass through. Output that is not a terminal shows no SGR
// sequence at all; a terminal without colour (ASCII) keeps bold, underline
// and reverse, as the program's colour writer does.
func Downsample(s string) string {
	switch {
	case activeProfile == colorprofile.TrueColor:
		return s
	case activeProfile <= colorprofile.NoTTY:
		return Plain(s)
	}
	var out strings.Builder
	w := colorprofile.Writer{Forward: &out, Profile: activeProfile}
	_, _ = w.WriteString(s)
	return out.String()
}

var (
	backgroundPattern = regexp.MustCompile(`\x1b\[[0-9;]*48;2;(\d+;\d+;\d+)`)
	resetPattern      = regexp.MustCompile(`\x1b\[0?m`)
)

// RowBand returns the background colour drawn immediately before text on its
// row, as "r;g;b", or "" when that cell has none. It is how a test tells the
// selected row's band from the hover's and from a plain row. It needs
// ForceTrueColor, and the text must appear exactly once.
func RowBand(tb testing.TB, view, text string) string {
	tb.Helper()

	_, y := FindCell(tb, view, text)
	line := strings.Split(view, "\n")[y]
	before, _, _ := strings.Cut(line, text)

	// The band is whatever background is still on where the text starts: the
	// last one set, unless a reset came after it.
	set := backgroundPattern.FindAllStringSubmatchIndex(before, -1)
	if len(set) == 0 {
		return ""
	}
	last := set[len(set)-1]
	if resetPattern.MatchString(before[last[1]:]) {
		return ""
	}
	return before[last[2]:last[3]]
}
