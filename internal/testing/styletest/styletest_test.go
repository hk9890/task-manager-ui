package styletest

import (
	"image/color"
	"reflect"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// RestoreInitial names the start values itself, so they can drift from the ones
// internal/ui/styles starts on. The hover role differs by the colour profile.
// Not parallel: it changes the styles.
func TestRestoreInitialGivesBackWhatTheStylesStartOn(t *testing.T) {
	type applied struct {
		theme  string
		glyphs styles.GlyphSet
		hover  color.Color
	}
	read := func() applied { return applied{styles.Theme(), styles.Glyphs, styles.RowHoverBgColor} }
	start := read()

	t.Run("a test that changes the styles", func(t *testing.T) {
		RestoreInitial(t)
		if err := styles.Apply("catppuccin-latte", "ascii", colorprofile.ANSI256); err != nil {
			t.Fatal(err)
		}
	})

	if got := read(); !reflect.DeepEqual(got, start) {
		t.Errorf("after the restore the styles are %+v, want the start %+v", got, start)
	}
}
