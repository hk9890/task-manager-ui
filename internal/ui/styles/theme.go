package styles

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/hk9890/task-manager-ui/internal/theme"
)

// The palette and the glyph set are two choices, because a terminal program
// cannot ask which font is loaded. The package starts on these two, with the
// hover roles of a true-colour terminal, which is what a test draws with; a run
// draws with what the configuration names (config.Default) on the profile of
// its terminal, and Apply makes it so.
const (
	initialTheme   = "catppuccin-mocha"
	initialGlyphs  = "unicode"
	initialProfile = colorprofile.TrueColor
)

var (
	appliedTheme string
	darkTheme    = true
)

func init() {
	if err := Apply(initialTheme, initialGlyphs, initialProfile); err != nil {
		panic("styles: defaults do not resolve: " + err.Error())
	}
}

// Apply makes a theme and a glyph set the ones every surface draws with. It
// runs at startup, before the first render, and again when the operator
// changes either on the configuration screen. The hover roles depend on
// profile, the colour profile of the terminal they are drawn on, so the caller
// passes the profile it renders with. The roles are package variables
// and nothing guards them, so a call under a running program comes from the
// Bubble Tea event loop, which is also the only reader, never from a tea.Cmd.
func Apply(name, glyphs string, profile colorprofile.Profile) error {
	if err := theme.Validate(name, glyphs); err != nil {
		return err
	}
	palette := theme.Colours(name)
	applyPalette(palette, profile)
	appliedTheme = name
	darkTheme = palette.Dark
	Glyphs = glyphSets[glyphs]
	return nil
}

// Theme is the name of the applied theme.
func Theme() string { return appliedTheme }

// Dark reports whether the applied theme draws on a dark background. Markdown
// picks the glamour style it starts from by it.
func Dark() bool { return darkTheme }

// Hex is a colour role as the "#rrggbb" string glamour takes.
func Hex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// applyPalette maps the colours of a theme onto the roles for a terminal of the
// given colour profile. It is the only place a colour is chosen.
func applyPalette(p theme.Palette, profile colorprofile.Profile) {
	c := func(hex string) color.Color { return lipgloss.Color(hex) }

	// The hover is one surface below the selection, so it stands between the
	// terminal's background and the selection: lighter than the background on
	// a dark flavour, darker on latte. A 256-colour terminal draws
	// the two surfaces of a dark flavour as one palette entry, and the mantle
	// under them as the entry of the background. The hover is a grey of the
	// ramp there, which no other role is drawn in. The 16 colours have no
	// entry between the background and the selection, so the hover draws no
	// band on them.
	hover := c(p.Surface0)
	// A terminal of fewer colours draws every other colour in the palette
	// entry nearest to it. That entry is a grey for latte's Red, so Red is
	// the nearest entry of the colour cube on 256 colours and the red of the
	// 16. On 16 colours latte's Surface1 is the bright blue of its Mauve and
	// Blue, so the selection surface is the grey next to the background; on
	// latte that is the light grey the muted text converts to, so the muted
	// text is the dark grey.
	red, surface1, overlay0 := c(p.Red), c(p.Surface1), c(p.Overlay0)
	switch profile {
	case colorprofile.ANSI256:
		hover = greyRamp(p.Surface0)
		red = colourCube(p.Red)
	case colorprofile.ANSI:
		hover = lipgloss.NoColor{}
		red, surface1 = ansi.BrightRed, ansi.BrightBlack
		if !p.Dark {
			red, surface1, overlay0 = ansi.Red, ansi.White, ansi.BrightBlack
		}
	}

	SkeletonShades = []color.Color{surface1, c(p.Surface2), overlay0}

	TextPrimaryColor = c(p.Text)
	TextMutedColor = overlay0
	TextSecondaryColor = c(p.Subtext0)

	ShellTabActiveTextColor = c(p.Mauve)
	ShellTabActiveBgColor = surface1
	ShellTabInactiveColor = c(p.Overlay1)
	ShellTabHoverColor = c(p.Text)
	ShellHoverBgColor = hover
	ShellFooterHelpColor = overlay0
	ShellRuleColor = surface1
	ShellActionColor = c(p.Subtext0)

	QueryAccentColor = c(p.Mauve)
	MatchTextColor = c(p.Yellow)

	ScreenSubtitleColor = c(p.Subtext0)
	SectionHeadingColor = c(p.Subtext0)
	SettingLabelColor = c(p.Subtext0)
	ErrorTextColor = red

	RowSelectedBgColor = surface1
	RowHoverBgColor = hover

	BorderDefaultColor = c(p.Surface2)
	OverlayTitleColor = c(p.Text)
	OverlayBorderColor = c(p.Overlay1)
	BorderHighlightFocusColor = c(p.Mauve)

	ButtonTextColor = c(p.Base)
	ButtonPrimaryBgColor = surface1
	ButtonPrimaryFocusBgColor = c(p.Mauve)
	ButtonSecondaryBgColor = surface1
	ButtonSecondaryFocusBgColor = c(p.Mauve)
	ButtonDangerBgColor = surface1
	ButtonDangerFocusBgColor = red

	ToastBorderSuccessColor = c(p.Green)
	ToastBorderErrorColor = red
	ToastBorderInfoColor = c(p.Blue)
	ToastBorderWarnColor = c(p.Yellow)

	StoreActiveColor = c(p.Green)
	StoreDanglingColor = c(p.Peach)
	StoreBrokenColor = red

	IssueTypeBugColor = red
	IssueTypeTaskColor = c(p.Blue)
	IssueTypeFeatureColor = c(p.Green)
	IssueTypeEpicColor = c(p.Mauve)
	IssueTypeChoreColor = c(p.Overlay1)
	IssueTypeDocColor = c(p.Teal)

	IssuePriorityP0Color = red
	IssuePriorityP1Color = c(p.Peach)
	IssuePriorityP2Color = c(p.Overlay1)
	IssuePriorityP3Color = c(p.Overlay1)

	IssueStatusOpenColor = c(p.Subtext0)
	IssueStatusReadyColor = c(p.Teal)
	IssueStatusInProgressColor = c(p.Blue)
	IssueStatusBlockedColor = red
	IssueStatusClosedColor = c(p.Overlay1)
	IssueStatusDeferredColor = c(p.Lavender)

	AgentRunningColor = c(p.Green)
	AgentIdleColor = c(p.Overlay1)
	AgentAttentionColor = c(p.Peach)

	buildStyles()
}

// greyRamp is the entry of the 256-colour grey ramp nearest to how light hex
// is. The ramp is the entries 232 to 255: 24 greys from 8, 10 apart.
func greyRamp(hex string) color.Color {
	r, g, b := channels(hex)
	light := (int(r) + int(g) + int(b)) / 3
	return ansi.IndexedColor(232 + (light-3)/10)
}

// colourCube is the entry of the 256-colour cube nearest to hex, channel by
// channel. The cube is the entries 16 to 231: six levels of each channel, 0
// and then 95 to 255, 40 apart.
func colourCube(hex string) color.Color {
	level := func(v uint8) int {
		if v < 48 {
			return 0
		}
		return min(max((int(v)-35)/40, 1), 5)
	}
	r, g, b := channels(hex)
	return ansi.IndexedColor(16 + 36*level(r) + 6*level(g) + level(b))
}

func channels(hex string) (r, g, b uint8) {
	red, green, blue, _ := lipgloss.Color(hex).RGBA()
	return uint8(red >> 8), uint8(green >> 8), uint8(blue >> 8)
}
