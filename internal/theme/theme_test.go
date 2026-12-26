package theme

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestValidateRejectsUnknownNamesAndListsTheValidOnes(t *testing.T) {
	t.Parallel()

	if err := Validate("catppuccin-mocha", "unicode"); err != nil {
		t.Fatalf("Validate rejected the initial names: %v", err)
	}

	cases := []struct {
		name, theme, glyphs string
		want                []string
	}{
		{name: "unknown theme", theme: "solarized", glyphs: "nerd", want: append([]string{`unknown theme "solarized"`}, Names()...)},
		{name: "empty theme", theme: "", glyphs: "nerd", want: []string{`unknown theme ""`}},
		{name: "unknown glyph set", theme: "catppuccin-mocha", glyphs: "emoji", want: append([]string{`unknown glyph set "emoji"`}, GlyphSets()...)},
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

// Every theme gives every colour a value, so no interface draws with an empty
// one, and latte is the one theme on a light background.
func TestEveryThemeHasEveryColour(t *testing.T) {
	t.Parallel()

	for _, name := range Names() {
		palette := Colours(name)
		if got, want := palette.Dark, name != "catppuccin-latte"; got != want {
			t.Errorf("%s: Dark = %v, want %v", name, got, want)
		}
		value := reflect.ValueOf(palette)
		for i := range value.NumField() {
			field := value.Type().Field(i)
			if hex, isColour := value.Field(i).Interface().(string); isColour && !regexp.MustCompile("^#[0-9a-f]{6}$").MatchString(hex) {
				t.Errorf("%s: %s = %q, want #rrggbb", name, field.Name, hex)
			}
		}
	}
}
