package styles

import (
	"fmt"

	"charm.land/lipgloss/v2"
)

// ExtentNote is the bottom border's note of the issues outside the window:
// "3 earlier · 18 more", then the more alone, then "+18", in room cells, or
// "" when there are none or nothing fits.
func ExtentNote(above, below int, room int) string {
	var forms []string
	switch {
	case above > 0 && below > 0:
		forms = []string{fmt.Sprintf("%d earlier · %d more", above, below), fmt.Sprintf("%d more", below), fmt.Sprintf("+%d", below)}
	case below > 0:
		forms = []string{fmt.Sprintf("%d more", below), fmt.Sprintf("+%d", below)}
	case above > 0:
		forms = []string{fmt.Sprintf("%d earlier", above)}
	}
	for _, form := range forms {
		if lipgloss.Width(form) <= room {
			return form
		}
	}
	return ""
}
