package styles

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// restoreInitialStyles puts back the theme and the glyph set the package starts
// on. The roles are package variables, so a test that calls Apply takes this
// and stays off t.Parallel.
func restoreInitialStyles(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		if err := Apply(initialTheme, initialGlyphs, initialProfile); err != nil {
			t.Fatalf("restore the initial styles: %v", err)
		}
	})
}

func TestApplyAssignsEveryRoleInEveryTheme(t *testing.T) {
	restoreInitialStyles(t)

	if len(Themes()) != 4 {
		t.Fatalf("Themes() = %v, want the four Catppuccin flavours", Themes())
	}

	for _, theme := range Themes() {
		if err := Apply(theme, initialGlyphs, initialProfile); err != nil {
			t.Fatalf("Apply(%q): %v", theme, err)
		}
		if got, want := Dark(), theme != "catppuccin-latte"; got != want {
			t.Errorf("%s: Dark() = %v, want %v", theme, got, want)
		}

		roles := map[string]color.Color{
			"TextPrimaryColor":            TextPrimaryColor,
			"TextMutedColor":              TextMutedColor,
			"TextSecondaryColor":          TextSecondaryColor,
			"ShellTabActiveTextColor":     ShellTabActiveTextColor,
			"ShellTabActiveBgColor":       ShellTabActiveBgColor,
			"ShellTabInactiveColor":       ShellTabInactiveColor,
			"ShellTabHoverColor":          ShellTabHoverColor,
			"ShellHoverBgColor":           ShellHoverBgColor,
			"ShellFooterHelpColor":        ShellFooterHelpColor,
			"ShellRuleColor":              ShellRuleColor,
			"ShellActionColor":            ShellActionColor,
			"QueryAccentColor":            QueryAccentColor,
			"MatchTextColor":              MatchTextColor,
			"ScreenSubtitleColor":         ScreenSubtitleColor,
			"SectionHeadingColor":         SectionHeadingColor,
			"SettingLabelColor":           SettingLabelColor,
			"RowSelectedBgColor":          RowSelectedBgColor,
			"RowHoverBgColor":             RowHoverBgColor,
			"BorderDefaultColor":          BorderDefaultColor,
			"OverlayTitleColor":           OverlayTitleColor,
			"OverlayBorderColor":          OverlayBorderColor,
			"BorderHighlightFocusColor":   BorderHighlightFocusColor,
			"ButtonTextColor":             ButtonTextColor,
			"ButtonPrimaryBgColor":        ButtonPrimaryBgColor,
			"ButtonPrimaryFocusBgColor":   ButtonPrimaryFocusBgColor,
			"ButtonSecondaryBgColor":      ButtonSecondaryBgColor,
			"ButtonSecondaryFocusBgColor": ButtonSecondaryFocusBgColor,
			"ButtonDangerBgColor":         ButtonDangerBgColor,
			"ButtonDangerFocusBgColor":    ButtonDangerFocusBgColor,
			"ToastBorderSuccessColor":     ToastBorderSuccessColor,
			"ToastBorderErrorColor":       ToastBorderErrorColor,
			"ToastBorderInfoColor":        ToastBorderInfoColor,
			"ToastBorderWarnColor":        ToastBorderWarnColor,
			"StoreActiveColor":            StoreActiveColor,
			"StoreDanglingColor":          StoreDanglingColor,
			"StoreBrokenColor":            StoreBrokenColor,
			"IssueTypeBugColor":           IssueTypeBugColor,
			"IssueTypeTaskColor":          IssueTypeTaskColor,
			"IssueTypeFeatureColor":       IssueTypeFeatureColor,
			"IssueTypeEpicColor":          IssueTypeEpicColor,
			"IssueTypeChoreColor":         IssueTypeChoreColor,
			"IssueTypeDocColor":           IssueTypeDocColor,
			"IssuePriorityP0Color":        IssuePriorityP0Color,
			"IssuePriorityP1Color":        IssuePriorityP1Color,
			"IssuePriorityP2Color":        IssuePriorityP2Color,
			"IssuePriorityP3Color":        IssuePriorityP3Color,
			"IssueStatusOpenColor":        IssueStatusOpenColor,
			"IssueStatusReadyColor":       IssueStatusReadyColor,
			"IssueStatusInProgressColor":  IssueStatusInProgressColor,
			"IssueStatusBlockedColor":     IssueStatusBlockedColor,
			"IssueStatusClosedColor":      IssueStatusClosedColor,
			"IssueStatusDeferredColor":    IssueStatusDeferredColor,
		}
		for name, role := range roles {
			if _, ok := role.(color.RGBA); !ok {
				t.Errorf("%s: role %s = %v, want a true colour", theme, name, role)
			}
		}

		if len(SkeletonShades) != 3 {
			t.Fatalf("%s: SkeletonShades has %d shades, want 3", theme, len(SkeletonShades))
		}
		for i, shade := range SkeletonShades {
			if _, ok := shade.(color.RGBA); !ok {
				t.Errorf("%s: SkeletonShades[%d] = %v, want a true colour", theme, i, shade)
			}
		}
	}
}

// TestApplyRebuildsTheStylesWithTheRoles: a style built once from the roles
// would keep the first theme's colour after a second Apply.
func TestApplyRebuildsTheStylesWithTheRoles(t *testing.T) {
	restoreInitialStyles(t)

	if err := Apply("catppuccin-latte", initialGlyphs, initialProfile); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := IssueTypeBugStyle.GetForeground(); got != IssueTypeBugColor {
		t.Fatalf("IssueTypeBugStyle foreground = %v, want the applied role %v", got, IssueTypeBugColor)
	}
}

func TestValidateRejectsUnknownNamesAndListsTheValidOnes(t *testing.T) {
	t.Parallel()

	if err := Validate(initialTheme, initialGlyphs); err != nil {
		t.Fatalf("Validate rejected the initial names: %v", err)
	}

	cases := []struct {
		name, theme, glyphs string
		want                []string
	}{
		{name: "unknown theme", theme: "solarized", glyphs: "nerd", want: append([]string{`unknown theme "solarized"`}, Themes()...)},
		{name: "empty theme", theme: "", glyphs: "nerd", want: []string{`unknown theme ""`}},
		{name: "unknown glyph set", theme: initialTheme, glyphs: "emoji", want: append([]string{`unknown glyph set "emoji"`}, GlyphSets()...)},
	}
	for _, tc := range cases {
		err := Validate(tc.theme, tc.glyphs)
		if err == nil {
			t.Errorf("%s: Validate(%q, %q) = nil, want an error", tc.name, tc.theme, tc.glyphs)
			continue
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q does not name %q", tc.name, err, want)
			}
		}
	}
}

// TestApplyLeavesTheStateAloneOnAnUnknownName: a rejected name must not leave
// the theme applied and the glyph set not.
func TestApplyLeavesTheStateAloneOnAnUnknownName(t *testing.T) {
	restoreInitialStyles(t)

	before, cursor := TextPrimaryColor, Glyphs.Cursor
	if err := Apply("catppuccin-latte", "emoji", initialProfile); err == nil {
		t.Fatal("Apply accepted an unknown glyph set")
	}
	if TextPrimaryColor != before || Glyphs.Cursor != cursor || !Dark() {
		t.Fatalf("a rejected Apply changed the state: text %v, cursor %q, dark %v", TextPrimaryColor, Glyphs.Cursor, Dark())
	}
}

// drawn is a colour as the terminal of profile draws it. A role with no colour
// leaves the terminal's background, which the user of a theme sets to its base.
func drawn(c color.Color, profile colorprofile.Profile, base color.Color) [3]uint32 {
	if c == (lipgloss.NoColor{}) {
		c = base
	}
	r, g, b, _ := profile.Convert(c).RGBA()
	return [3]uint32{r >> 8, g >> 8, b >> 8}
}

// TestEveryPairTheChromeDrawsStaysTwoColoursOnEveryTerminal: a terminal of
// fewer colours draws a palette entry for each colour, and two roles drawn one
// on the other can fall into one entry. Latte on 16 colours put Mauve and
// Surface1 in one, so the active tab, the search button and the selection bar
// were drawn in the colour of their own background.
func TestEveryPairTheChromeDrawsStaysTwoColoursOnEveryTerminal(t *testing.T) {
	applyOnEveryTerminal(t, func(name, theme string, profile colorprofile.Profile) {
		onSelection := []struct {
			role string
			fg   color.Color
		}{
			{"the selection bar", BorderHighlightFocusColor},
			{"the text", TextPrimaryColor},
			{"the secondary text", TextSecondaryColor},
			{"a matched word", MatchTextColor},
			{"the bug type", IssueTypeBugColor},
			{"the task type", IssueTypeTaskColor},
			{"the feature type", IssueTypeFeatureColor},
			{"the epic type", IssueTypeEpicColor},
			{"the chore type", IssueTypeChoreColor},
			{"the doc type", IssueTypeDocColor},
			{"P0", IssuePriorityP0Color},
			{"P1", IssuePriorityP1Color},
			{"the ready status", IssueStatusReadyColor},
			{"the in-progress status", IssueStatusInProgressColor},
			{"the blocked status", IssueStatusBlockedColor},
			{"the closed status", IssueStatusClosedColor},
			{"the deferred status", IssueStatusDeferredColor},
		}
		pairs := []struct {
			what   string
			fg, bg color.Color
		}{
			{"the active tab", ShellTabActiveTextColor, ShellTabActiveBgColor},
			{"the key of the search button while the search is up", ShellFooterHelpColor, ShellTabActiveBgColor},
			{"a hovered tab", ShellTabHoverColor, ShellHoverBgColor},
			{"the label of a hovered button", ShellActionColor, ShellHoverBgColor},
			{"the key of a hovered button", ShellFooterHelpColor, ShellHoverBgColor},
			{"a primary button", TextPrimaryColor, ButtonPrimaryBgColor},
			{"a secondary button", TextSecondaryColor, ButtonSecondaryBgColor},
			{"a danger button", ErrorTextColor, ButtonDangerBgColor},
			{"a focused primary button", ButtonTextColor, ButtonPrimaryFocusBgColor},
			{"a focused secondary button", ButtonTextColor, ButtonSecondaryFocusBgColor},
			{"a focused danger button", ButtonTextColor, ButtonDangerFocusBgColor},
		}
		for _, row := range onSelection {
			pairs = append(pairs, struct {
				what   string
				fg, bg color.Color
			}{row.role + " on the selection band", row.fg, RowSelectedBgColor})
		}

		base := lipgloss.Color(flavors[theme].Base().Hex)
		for _, pair := range pairs {
			if fg := drawn(pair.fg, profile, base); fg == drawn(pair.bg, profile, base) {
				t.Errorf("%s, %s: %s is drawn in its background's colour %v", name, theme, pair.what, fg)
			}
		}
	})
}

// TestTheRedRolesStayRedOnEveryTerminal: Latte's Red is nearest to a grey of
// the 256 colours and to bright black of the 16, so P0, the bug type, a
// blocked issue and every error were grey, P0 quieter than P1.
func TestTheRedRolesStayRedOnEveryTerminal(t *testing.T) {
	applyOnEveryTerminal(t, func(name, theme string, profile colorprofile.Profile) {
		for _, role := range []struct {
			name string
			c    color.Color
		}{
			{"IssueTypeBugColor", IssueTypeBugColor},
			{"IssuePriorityP0Color", IssuePriorityP0Color},
			{"IssueStatusBlockedColor", IssueStatusBlockedColor},
			{"ErrorTextColor", ErrorTextColor},
			{"ButtonDangerFocusBgColor", ButtonDangerFocusBgColor},
			{"ToastBorderErrorColor", ToastBorderErrorColor},
			{"StoreBrokenColor", StoreBrokenColor},
		} {
			rgb := drawn(role.c, profile, nil)
			if red, rest := int(rgb[0]), max(int(rgb[1]), int(rgb[2])); red-rest < 64 {
				t.Errorf("%s, %s: %s is drawn as %v, want a red", name, theme, role.name, rgb)
			}
		}
	})
}
