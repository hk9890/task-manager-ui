package styles

import (
	"image/color"
	"strconv"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/theme"
)

// bandOf is the background sequence RowHighlight opens a band with, as the
// test's terminal draws it.
func bandOf(band color.Color) string {
	on, _, _ := strings.Cut(testui.Downsample(lipgloss.NewStyle().Background(band).Render("x")), "x")
	return on
}

// TestRowHighlightBandsTheWholeRow pins the band: it spans the row's width,
// survives the reset that ends every styled run inside the row, and is the
// selection's on a row that is both selected and under the pointer.
func TestRowHighlightBandsTheWholeRow(t *testing.T) {
	testui.ForceTrueColor(t)

	row := lipgloss.NewStyle().Foreground(TextMutedColor).Render("ab") + " " +
		lipgloss.NewStyle().Bold(true).Render("cd")

	selected, hover := bandOf(RowSelectedBgColor), bandOf(RowHoverBgColor)
	if selected == "" || hover == "" || selected == hover {
		t.Fatalf("the two bands must be two colours, got %q and %q", selected, hover)
	}

	cases := []struct {
		name              string
		selected, hovered bool
		want              string
	}{
		{name: "selected", selected: true, want: selected},
		{name: "hovered", hovered: true, want: hover},
		{name: "selected and hovered", selected: true, hovered: true, want: selected},
	}
	for _, tc := range cases {
		got := RowHighlight(row, 12, tc.selected, tc.hovered)
		if lipgloss.Width(got) != 12 {
			t.Errorf("%s: band is %d cells wide, want the row width 12", tc.name, lipgloss.Width(got))
		}
		if !strings.HasPrefix(got, tc.want) || !strings.HasSuffix(got, sgrReset) {
			t.Errorf("%s: band must open with %q and close with a reset, got %q", tc.name, tc.want, got)
		}
		// Every run inside the row ends in a reset; the band is back on after
		// each one, so no cell of the row is left bare.
		inner := strings.TrimSuffix(got, sgrReset)
		if strings.Count(inner, sgrReset) != strings.Count(inner, sgrReset+tc.want) {
			t.Errorf("%s: a reset inside the row is not followed by the band: %q", tc.name, got)
		}
	}

	if got := RowHighlight(row, 12, false, false); got != row {
		t.Errorf("a plain row changed: %q", got)
	}
	if got := RowHighlight(row, 3, true, false); lipgloss.Width(got) != lipgloss.Width(row) {
		t.Errorf("a row wider than the width was cut or padded: %q", got)
	}
}

// terminalProfiles are the colour profiles a band can be drawn on.
var terminalProfiles = map[string]colorprofile.Profile{
	"true colour": colorprofile.TrueColor, "256 colours": colorprofile.ANSI256, "16 colours": colorprofile.ANSI,
}

// applyOnEveryTerminal applies every theme on every colour profile in turn and
// calls check after each. The hover roles are chosen by the profile the theme
// is applied on, and check renders on the same profile.
func applyOnEveryTerminal(t *testing.T, check func(name, themeName string, profile colorprofile.Profile)) {
	t.Helper()
	restoreInitialStyles(t)

	for name, profile := range terminalProfiles {
		testui.UseColorProfile(t, profile)
		for _, themeName := range theme.Names() {
			if err := Apply(themeName, initialGlyphs, profile); err != nil {
				t.Fatalf("Apply(%q): %v", themeName, err)
			}
			check(name, themeName, profile)
		}
	}
}

// TestHoverIsOneSurfaceBelowTheSelectionWhereTheTerminalCanDrawIt: in true
// colour the row or the button under the pointer is lit a step below the
// selected row, and both stand apart from the terminal's background: lighter
// on a dark flavour, darker on latte. A
// 256-colour terminal draws those two surfaces as one entry, so the hover is a
// grey of the ramp there, and the 16 colours have no entry for it.
func TestHoverIsOneSurfaceBelowTheSelectionWhereTheTerminalCanDrawIt(t *testing.T) {
	applyOnEveryTerminal(t, func(name, themeName string, profile colorprofile.Profile) {
		palette := theme.Colours(themeName)
		if RowHoverBgColor != ShellHoverBgColor {
			t.Errorf("%s, %s: the hover is %v on a row and %v on the header", name, themeName, RowHoverBgColor, ShellHoverBgColor)
		}
		switch profile {
		case colorprofile.TrueColor:
			if surface0 := lipgloss.Color(palette.Surface0); RowHoverBgColor != surface0 {
				t.Errorf("%s, %s: the hover is %v, want surface0 %v", name, themeName, RowHoverBgColor, surface0)
			}
		case colorprofile.ANSI256:
			entry, ok := RowHoverBgColor.(ansi.IndexedColor)
			if !ok || entry < 232 {
				t.Errorf("%s, %s: the hover is %v, want an entry of the grey ramp", name, themeName, RowHoverBgColor)
				break
			}
			// The ramp entry n is the grey 8+10*(n-232); the nearest one is
			// at most 5 from Surface0's lightness.
			r, g, b := channels(palette.Surface0)
			light := (int(r) + int(g) + int(b)) / 3
			if grey := 8 + 10*(int(entry)-232); grey < light-5 || grey > light+5 {
				t.Errorf("%s, %s: the hover is the grey %d (entry %d), want the one nearest to surface0's %d", name, themeName, grey, entry, light)
			}
		case colorprofile.ANSI:
			if RowHoverBgColor != (lipgloss.NoColor{}) {
				t.Errorf("%s, %s: the hover is %v, want no band", name, themeName, RowHoverBgColor)
			}
		}
		// The 16 colours draw the selection in the grey next to the
		// terminal's background.
		selection := lipgloss.Color(palette.Surface1)
		if profile == colorprofile.ANSI {
			selection = ansi.BrightBlack
			if !palette.Dark {
				selection = ansi.White
			}
		}
		if RowSelectedBgColor != selection {
			t.Errorf("%s, %s: the selection is %v, want %v", name, themeName, RowSelectedBgColor, selection)
		}
	})
}

// TestHoverRolesStayDistinctOnEveryTerminal: a hover role says something only
// while it differs from the role next to it. Surface0 and Surface1 of the dark
// themes are one 256-colour palette entry, the mantle is the entry of the
// background, and the hovered tab's light value was the inactive tab's, so on
// those terminals the pointer marked nothing.
func TestHoverRolesStayDistinctOnEveryTerminal(t *testing.T) {
	applyOnEveryTerminal(t, func(name, themeName string, profile colorprofile.Profile) {
		hover := bandOf(RowHoverBgColor)
		if bandOf(RowSelectedBgColor) == hover {
			t.Errorf("%s, %s: the hover band is the selection band %q", name, themeName, hover)
		}
		// The app paints no background, so a row at rest stands on the
		// terminal's, which the user of a theme sets to its base. The 16
		// colours draw no hover band to compare.
		if profile != colorprofile.ANSI && (hover == "" || hover == bandOf(lipgloss.Color(theme.Colours(themeName).Base))) {
			t.Errorf("%s, %s: the hover band %q is the background of a row at rest", name, themeName, hover)
		}

		hoveredTab := lipgloss.NewStyle().Foreground(ShellTabHoverColor).Background(ShellHoverBgColor)
		if sameStyle(hoveredTab, lipgloss.NewStyle().Foreground(ShellTabInactiveColor)) {
			t.Errorf("%s, %s: a hovered tab is drawn as an inactive one", name, themeName)
		}
		if sameStyle(hoveredTab, lipgloss.NewStyle().Foreground(ShellTabActiveTextColor).Background(ShellTabActiveBgColor)) {
			t.Errorf("%s, %s: a hovered tab is drawn as the active one", name, themeName)
		}
		if sameStyle(lipgloss.NewStyle().Foreground(ShellTabHoverColor), lipgloss.NewStyle().Foreground(ShellTabInactiveColor)) {
			t.Errorf("%s, %s: a hovered tab has the text colour of an inactive one", name, themeName)
		}

		// A hovered label is also bold, which is all the 16 colours show.
		button := lipgloss.NewStyle().Foreground(ShellActionColor)
		if sameStyle(button.Background(ShellHoverBgColor).Bold(true), button) {
			t.Errorf("%s, %s: a hovered button is drawn as one at rest", name, themeName)
		}
		if profile != colorprofile.ANSI && sameStyle(button.Background(ShellHoverBgColor), button) {
			t.Errorf("%s, %s: a hovered button has the background of one at rest", name, themeName)
		}
	})
}

// TestTheKeyOfAHoveredButtonIsReadableOnEveryTerminal: the key is the dim run
// of a button. On Surface0 a 256-colour terminal drew it in the palette entry
// next to its background.
func TestTheKeyOfAHoveredButtonIsReadableOnEveryTerminal(t *testing.T) {
	// entry is the palette entry or the colour of the one sequence a style
	// opens with, without the digits that say foreground or background. A
	// style that opens with no sequence has no entry.
	entry := func(style lipgloss.Style) string {
		on, _, _ := strings.Cut(testui.Downsample(style.Render("x")), "x")
		on = strings.TrimSuffix(strings.TrimPrefix(on, "\x1b["), "m")
		if rest, found := strings.CutPrefix(on, "38;"); found {
			return rest
		}
		if rest, found := strings.CutPrefix(on, "48;"); found {
			return rest
		}
		if on == "" {
			return ""
		}
		// The 16 colours: 30-37 and 90-97 in front, 40-47 and 100-107 behind.
		code, err := strconv.Atoi(on)
		if err != nil {
			t.Fatalf("no colour in %q", on)
		}
		if code >= 40 && code < 50 || code >= 100 {
			code -= 10
		}
		return strconv.Itoa(code)
	}

	applyOnEveryTerminal(t, func(name, themeName string, _ colorprofile.Profile) {
		key := entry(lipgloss.NewStyle().Foreground(ShellFooterHelpColor))
		under := entry(lipgloss.NewStyle().Background(ShellHoverBgColor))
		if key == "" || key == under {
			t.Errorf("%s, %s: the key of a hovered button is drawn in %q on %q", name, themeName, key, under)
		}
	})
}

// TestAFocusedButtonStandsApartOnEveryTerminal: a focused button was drawn as
// one at rest on 16 colours, but for an underline most fonts do not show, so
// the keys acted on a button the screen did not mark.
func TestAFocusedButtonStandsApartOnEveryTerminal(t *testing.T) {
	applyOnEveryTerminal(t, func(name, themeName string, _ colorprofile.Profile) {
		for _, pair := range []struct {
			button      string
			rest, focus lipgloss.Style
		}{
			{"primary", PrimaryButtonStyle, PrimaryButtonFocusedStyle},
			{"secondary", SecondaryButtonStyle, SecondaryButtonFocusedStyle},
			{"danger", DangerButtonStyle, DangerButtonFocusedStyle},
		} {
			if sameStyle(pair.rest.Underline(false), pair.focus.Underline(false)) {
				t.Errorf("%s, %s: the focused %s button is drawn as one at rest", name, themeName, pair.button)
			}
		}
	})
}

// TestAFocusedButtonIsDrawnOnTheFocusColour: a button at rest stands on the
// selection surface, and the focused one is the one solid block of the focus
// colour on the screen.
func TestAFocusedButtonIsDrawnOnTheFocusColour(t *testing.T) {
	testui.ForceTrueColor(t)

	background := func(c color.Color) string {
		return strings.TrimSuffix(strings.TrimPrefix(bandOf(c), "\x1b["), "m")
	}
	for _, button := range []struct {
		name  string
		style lipgloss.Style
		want  color.Color
	}{
		{"focused primary", PrimaryButtonFocusedStyle, BorderHighlightFocusColor},
		{"focused secondary", SecondaryButtonFocusedStyle, BorderHighlightFocusColor},
		{"primary at rest", PrimaryButtonStyle, RowSelectedBgColor},
	} {
		if got := button.style.Render("Save"); !strings.Contains(got, background(button.want)) {
			t.Errorf("the %s button is not drawn on %q: %q", button.name, background(button.want), got)
		}
	}
}

// TestApplyOnEveryTerminalLeavesTheRolesOfTheStartProfile: the helper ends on
// a palette profile two times in three, and a later test reads the hover roles
// without applying a theme.
func TestApplyOnEveryTerminalLeavesTheRolesOfTheStartProfile(t *testing.T) {
	restoreInitialStyles(t)
	if err := Apply(initialTheme, initialGlyphs, initialProfile); err != nil {
		t.Fatal(err)
	}
	before := RowHoverBgColor

	for range 6 {
		t.Run("", func(t *testing.T) {
			applyOnEveryTerminal(t, func(string, string, colorprofile.Profile) {})
		})
		if RowHoverBgColor != before || ShellHoverBgColor != before {
			t.Fatalf("the hover is %v on a row and %v on the header after the helper, want %v as before it", RowHoverBgColor, ShellHoverBgColor, before)
		}
	}
}

// TestRowHighlightIsNothingUnderThePointerOn16Colours: the 16 colours have no
// hover band, so a row the pointer is on and the keys are not is drawn as it
// is.
func TestRowHighlightIsNothingUnderThePointerOn16Colours(t *testing.T) {
	restoreInitialStyles(t)
	if err := Apply(initialTheme, initialGlyphs, colorprofile.ANSI); err != nil {
		t.Fatal(err)
	}

	if got := RowHighlight("row", 10, false, true); got != "row" {
		t.Fatalf("a hovered row on 16 colours changed: %q", got)
	}
}
