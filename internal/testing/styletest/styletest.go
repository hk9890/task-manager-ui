// Package styletest restores the theme and the glyph set for a test that changes them.
package styletest

import (
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// RestoreInitial puts back, at the end of the test, the theme, the glyph set
// and the profile that internal/ui/styles starts on. They are package
// variables, so a test that calls this must not be parallel.
func RestoreInitial(tb testing.TB) {
	tb.Helper()
	tb.Cleanup(func() {
		if err := styles.Apply("catppuccin-mocha", "unicode", colorprofile.TrueColor); err != nil {
			tb.Fatalf("restore the initial styles: %v", err)
		}
	})
}
