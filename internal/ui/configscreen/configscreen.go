// Package configscreen renders the configuration screen: the settings the
// operator changes from inside the app, each written to the config file as it
// changes.
//
// Like the store picker it renders instead of the shell rather than inside
// it, in the chrome the help screen has (styles.Screen).
package configscreen

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

const (
	title = "Configuration"

	// labelWidth is the column the values start at, after the selection
	// gutter.
	labelWidth = 14

	sectionTitle    = "Appearance"
	webSectionTitle = "Web interface"
)

// Row is one setting: its name and the value it has now.
type Row struct {
	Label string
	Value string
}

// State is the full configuration-screen renderer input.
type State struct {
	// Path is the config file a change is written to. Empty says there is
	// none, and the screen then says that a change cannot be kept.
	Path string
	// Rows are the settings of the Appearance section, in the order drawn.
	Rows        []Row
	SelectedRow int
	// WebURL is the current address of the web interface that runs beside this
	// one, read-only. Empty draws no line for it.
	WebURL  string
	Version string
	// Help is the key legend on the last line, in place of the shell footer.
	// It arrives styled, from styles.KeyLegend at styles.ScreenTextWidth.
	Help   string
	Width  int
	Height int
}

// Render draws the configuration screen.
func Render(state State) string {
	// The subtitle names the file a change is written to. A path too long for
	// the line loses its front: the file name says more than the directories
	// above it.
	const before, after = "written to ", " as it changes"
	target := before + textutil.TruncateStringFront(state.Path, max(styles.ScreenTextWidth(state.Width)-lipgloss.Width(before+after), 1)) + after
	if state.Path == "" {
		target = "no config file: a change is not kept"
	}

	body := []string{"", " " + styles.SectionHeading(sectionTitle, state.Width-2)}
	for idx, row := range state.Rows {
		body = append(body, renderRow(row, idx == state.SelectedRow, state.Width))
	}

	var web []string
	if state.WebURL != "" {
		web = []string{"", " " + styles.SectionHeading(webSectionTitle, state.Width-2), renderWebURL(state.WebURL, state.Width)}
	}

	if rows := styles.ScreenBodyRows(state.Height); rows > 0 {
		// A screen too short for both sections drops the blank line and the
		// heading of the second one first, and keeps the address.
		if missing := len(body) + len(web) - rows; missing > 0 && len(web) > 0 {
			web = web[min(missing, len(web)-1):]
		}
		// The rows of the settings then lose their first lines, as far as it
		// takes to draw the selected row.
		selectedLine := len(body) - len(state.Rows) + state.SelectedRow
		settings := max(rows-len(web), 1)
		body = body[max(selectedLine-settings+1, 0):]
		body = body[:min(settings, len(body))]
	}
	body = append(body, web...)

	return styles.Screen(styles.ScreenConfig{
		Title:    title,
		Version:  state.Version,
		Subtitle: target,
		Body:     body,
		Legend:   state.Help,
		Width:    state.Width,
		Height:   state.Height,
	})
}

// renderWebURL draws the address under the labels of the rows. Part of it opens
// nothing, so a screen too narrow for it says how wide the window must be.
func renderWebURL(url string, width int) string {
	line := "   " + url
	if needed := lipgloss.Width(line); needed > width {
		line = fmt.Sprintf("   widen the window to %d columns for the address", needed)
	}
	return textutil.TruncateString(line, width)
}

// renderRow draws one setting one cell in, as the section heading: the
// selection gutter, the label padded to the value column, and the stepped
// value. The band ends where the heading's rule ends.
func renderRow(row Row, selected bool, width int) string {
	_, prefix := styles.SelectionPrefix(selected, true)
	label := lipgloss.NewStyle().Foreground(styles.SettingLabelColor)

	line := prefix +
		label.Render(textutil.PadToWidth(row.Label, labelWidth)) +
		styles.SteppedValue(row.Value, selected)
	return " " + styles.RowHighlight(textutil.TruncateString(line, width-2), width-2, selected, false)
}
