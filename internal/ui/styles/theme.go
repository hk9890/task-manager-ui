package styles

import (
	"fmt"
	"image/color"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	catppuccin "github.com/catppuccin/go"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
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

var flavors = map[string]catppuccin.Flavor{
	"catppuccin-mocha":     catppuccin.Mocha,
	"catppuccin-macchiato": catppuccin.Macchiato,
	"catppuccin-frappe":    catppuccin.Frappe,
	"catppuccin-latte":     catppuccin.Latte,
}

// lightThemes are the themes drawn on a light background.
var lightThemes = map[string]bool{"catppuccin-latte": true}

var (
	appliedTheme string
	darkTheme    = true
)

func init() {
	if err := Apply(initialTheme, initialGlyphs, initialProfile); err != nil {
		panic("styles: defaults do not resolve: " + err.Error())
	}
}

// Themes and GlyphSets report the valid names, sorted: for an error message,
// and in the order the configuration screen steps through them.
func Themes() []string    { return sortedKeys(flavors) }
func GlyphSets() []string { return sortedKeys(glyphSets) }

// Validate reports whether a theme and a glyph set name resolve. The error
// names what is valid, because a theme name is a guess until the operator sees
// the list.
func Validate(theme, glyphs string) error {
	if _, ok := flavors[theme]; !ok {
		return fmt.Errorf("unknown theme %q; valid: %s", theme, strings.Join(Themes(), ", "))
	}
	if _, ok := glyphSets[glyphs]; !ok {
		return fmt.Errorf("unknown glyph set %q; valid: %s", glyphs, strings.Join(GlyphSets(), ", "))
	}
	return nil
}

// Apply makes a theme and a glyph set the ones every surface draws with. It
// runs at startup, before the first render, and again when the operator
// changes either on the configuration screen. The hover roles depend on
// profile, the colour profile of the terminal they are drawn on, so the caller
// passes the profile it renders with. The roles are package variables
// and nothing guards them, so a call under a running program comes from the
// Bubble Tea event loop, which is also the only reader, never from a tea.Cmd.
func Apply(theme, glyphs string, profile colorprofile.Profile) error {
	if err := Validate(theme, glyphs); err != nil {
		return err
	}
	applyFlavor(flavors[theme], !lightThemes[theme], profile)
	appliedTheme = theme
	darkTheme = !lightThemes[theme]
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

// applyFlavor maps a Catppuccin flavour onto the roles for a terminal of the
// given colour profile. It is the only place a colour is chosen.
func applyFlavor(f catppuccin.Flavor, dark bool, profile colorprofile.Profile) {
	c := func(col catppuccin.Color) color.Color { return lipgloss.Color(col.Hex) }

	// The hover is one surface below the selection, so it stands between the
	// terminal's background and the selection: lighter than the background on
	// a dark flavour, darker on latte. A 256-colour terminal draws
	// the two surfaces of a dark flavour as one palette entry, and the mantle
	// under them as the entry of the background. The hover is a grey of the
	// ramp there, which no other role is drawn in. The 16 colours have no
	// entry between the background and the selection, so the hover draws no
	// band on them.
	hover := c(f.Surface0())
	// A terminal of fewer colours draws every other colour in the palette
	// entry nearest to it. That entry is a grey for latte's Red, so Red is
	// the nearest entry of the colour cube on 256 colours and the red of the
	// 16. On 16 colours latte's Surface1 is the bright blue of its Mauve and
	// Blue, so the selection surface is the grey next to the background; on
	// latte that is the light grey the muted text converts to, so the muted
	// text is the dark grey.
	red, surface1, overlay0 := c(f.Red()), c(f.Surface1()), c(f.Overlay0())
	switch profile {
	case colorprofile.ANSI256:
		hover = greyRamp(f.Surface0())
		red = colourCube(f.Red())
	case colorprofile.ANSI:
		hover = lipgloss.NoColor{}
		red, surface1 = ansi.BrightRed, ansi.BrightBlack
		if !dark {
			red, surface1, overlay0 = ansi.Red, ansi.White, ansi.BrightBlack
		}
	}

	SkeletonShades = []color.Color{surface1, c(f.Surface2()), overlay0}

	TextPrimaryColor = c(f.Text())
	TextMutedColor = overlay0
	TextSecondaryColor = c(f.Subtext0())

	ShellTabActiveTextColor = c(f.Mauve())
	ShellTabActiveBgColor = surface1
	ShellTabInactiveColor = c(f.Overlay1())
	ShellTabHoverColor = c(f.Text())
	ShellHoverBgColor = hover
	ShellFooterHelpColor = overlay0
	ShellRuleColor = surface1
	ShellActionColor = c(f.Subtext0())

	QueryAccentColor = c(f.Mauve())
	MatchTextColor = c(f.Yellow())

	ScreenSubtitleColor = c(f.Subtext0())
	SectionHeadingColor = c(f.Subtext0())
	SettingLabelColor = c(f.Subtext0())
	ErrorTextColor = red

	RowSelectedBgColor = surface1
	RowHoverBgColor = hover

	BorderDefaultColor = c(f.Surface2())
	OverlayTitleColor = c(f.Text())
	OverlayBorderColor = c(f.Overlay1())
	BorderHighlightFocusColor = c(f.Mauve())

	ButtonTextColor = c(f.Base())
	ButtonPrimaryBgColor = surface1
	ButtonPrimaryFocusBgColor = c(f.Mauve())
	ButtonSecondaryBgColor = surface1
	ButtonSecondaryFocusBgColor = c(f.Mauve())
	ButtonDangerBgColor = surface1
	ButtonDangerFocusBgColor = red

	ToastBorderSuccessColor = c(f.Green())
	ToastBorderErrorColor = red
	ToastBorderInfoColor = c(f.Blue())
	ToastBorderWarnColor = c(f.Yellow())

	StoreActiveColor = c(f.Green())
	StoreDanglingColor = c(f.Peach())
	StoreBrokenColor = red

	IssueTypeBugColor = red
	IssueTypeTaskColor = c(f.Blue())
	IssueTypeFeatureColor = c(f.Green())
	IssueTypeEpicColor = c(f.Mauve())
	IssueTypeChoreColor = c(f.Overlay1())
	IssueTypeDocColor = c(f.Teal())

	IssuePriorityP0Color = red
	IssuePriorityP1Color = c(f.Peach())
	IssuePriorityP2Color = c(f.Overlay1())
	IssuePriorityP3Color = c(f.Overlay1())

	IssueStatusOpenColor = c(f.Subtext0())
	IssueStatusReadyColor = c(f.Teal())
	IssueStatusInProgressColor = c(f.Blue())
	IssueStatusBlockedColor = red
	IssueStatusClosedColor = c(f.Overlay1())
	IssueStatusDeferredColor = c(f.Lavender())

	AgentRunningColor = c(f.Green())
	AgentIdleColor = c(f.Overlay1())
	AgentAttentionColor = c(f.Peach())

	buildStyles()
}

// greyRamp is the entry of the 256-colour grey ramp nearest to how light col
// is. The ramp is the entries 232 to 255: 24 greys from 8, 10 apart.
func greyRamp(col catppuccin.Color) color.Color {
	light := (int(col.RGB[0]) + int(col.RGB[1]) + int(col.RGB[2])) / 3
	return ansi.IndexedColor(232 + (light-3)/10)
}

// colourCube is the entry of the 256-colour cube nearest to col, channel by
// channel. The cube is the entries 16 to 231: six levels of each channel, 0
// and then 95 to 255, 40 apart.
func colourCube(col catppuccin.Color) color.Color {
	level := func(v uint8) int {
		if v < 48 {
			return 0
		}
		return min(max((int(v)-35)/40, 1), 5)
	}
	return ansi.IndexedColor(16 + 36*level(col.RGB[0]) + 6*level(col.RGB[1]) + level(col.RGB[2]))
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
