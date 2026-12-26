// Package theme names the colour themes and the glyph sets of the app, and
// holds the colours of each theme. It is data that never changes, so every
// interface reads it at any time and from any goroutine. How a terminal draws
// a colour is in internal/ui/styles.
package theme

import (
	"fmt"
	"slices"
	"strings"

	catppuccin "github.com/catppuccin/go"
)

// Palette is the colours of one theme, each as "#rrggbb".
type Palette struct {
	// Dark reports whether the theme draws on a dark background.
	Dark bool

	Base     string
	Mantle   string
	Surface0 string
	Surface1 string
	Surface2 string
	Overlay0 string
	Overlay1 string
	Subtext0 string
	Subtext1 string
	Text     string

	Blue     string
	Green    string
	Lavender string
	Mauve    string
	Peach    string
	Red      string
	Teal     string
	Yellow   string
}

var palettes = map[string]Palette{
	"catppuccin-mocha":     paletteOf(catppuccin.Mocha, true),
	"catppuccin-macchiato": paletteOf(catppuccin.Macchiato, true),
	"catppuccin-frappe":    paletteOf(catppuccin.Frappe, true),
	"catppuccin-latte":     paletteOf(catppuccin.Latte, false),
}

func paletteOf(f catppuccin.Flavor, dark bool) Palette {
	return Palette{
		Dark: dark,

		Base:     f.Base().Hex,
		Mantle:   f.Mantle().Hex,
		Surface0: f.Surface0().Hex,
		Surface1: f.Surface1().Hex,
		Surface2: f.Surface2().Hex,
		Overlay0: f.Overlay0().Hex,
		Overlay1: f.Overlay1().Hex,
		Subtext0: f.Subtext0().Hex,
		Subtext1: f.Subtext1().Hex,
		Text:     f.Text().Hex,

		Blue:     f.Blue().Hex,
		Green:    f.Green().Hex,
		Lavender: f.Lavender().Hex,
		Mauve:    f.Mauve().Hex,
		Peach:    f.Peach().Hex,
		Red:      f.Red().Hex,
		Teal:     f.Teal().Hex,
		Yellow:   f.Yellow().Hex,
	}
}

// Names and GlyphSets report the valid names, sorted: for an error message,
// and in the order the configuration screen steps through them.
func Names() []string {
	names := make([]string, 0, len(palettes))
	for name := range palettes {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// GlyphSets is in Names' order too. The glyphs of each set are in
// internal/ui/styles: they exist only for a terminal.
func GlyphSets() []string { return []string{"ascii", "nerd", "unicode"} }

// Colours is the palette of the theme name, the zero Palette for an unknown
// one.
func Colours(name string) Palette { return palettes[name] }

// Validate reports whether a theme and a glyph set name resolve. The error
// names what is valid, because a theme name is a guess until the operator sees
// the list.
func Validate(theme, glyphs string) error {
	if err := ValidateName(theme); err != nil {
		return err
	}
	return ValidateGlyphSet(glyphs)
}

// ValidateName is Validate for a theme alone.
func ValidateName(theme string) error {
	if _, ok := palettes[theme]; !ok {
		return fmt.Errorf("unknown theme %q; valid: %s", theme, strings.Join(Names(), ", "))
	}
	return nil
}

// ValidateGlyphSet is Validate for a glyph set alone.
func ValidateGlyphSet(glyphs string) error {
	if !slices.Contains(GlyphSets(), glyphs) {
		return fmt.Errorf("unknown glyph set %q; valid: %s", glyphs, strings.Join(GlyphSets(), ", "))
	}
	return nil
}
