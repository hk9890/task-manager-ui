package styles

import "charm.land/lipgloss/v2"

// PaneButtonSeparator stands between two buttons on one line of a pane, as
// between two buttons of the menu bar.
const PaneButtonSeparator = " · "

// PaneButton draws a button inside a pane as the menu bar draws one: the label
// with a space on each side, then the key that does the same. lit is the
// button under the pointer.
func PaneButton(label, key string, lit bool) string {
	labelStyle := lipgloss.NewStyle().Foreground(ShellActionColor)
	keyStyle := lipgloss.NewStyle().Foreground(ShellFooterHelpColor)
	if lit {
		labelStyle = labelStyle.Background(ShellHoverBgColor).Bold(true)
		keyStyle = keyStyle.Background(ShellHoverBgColor)
	}
	return labelStyle.Render(" "+label+" ") + keyStyle.Render(key+" ")
}
