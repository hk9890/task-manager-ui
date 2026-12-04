// Package scroll provides shared viewport-scroll helpers.
package scroll

import "fmt"

// Earlier and More are the indicators a clipped pane draws on its first and
// its last row: one wording for every pane that scrolls text.
func Earlier(count int) string { return fmt.Sprintf("… (%d earlier)", count) }
func More(count int) string    { return fmt.Sprintf("… (%d more)", count) }

// Slice is the height lines of lines from offset on, padded with blank lines
// to height, with offset clamped to the lines there are, and the count of
// lines above and below the window.
func Slice(lines []string, offset, height int) (window []string, earlier, more int) {
	if height <= 0 {
		return nil, 0, 0
	}
	offset = max(0, min(offset, len(lines)-height))
	end := min(len(lines), offset+height)
	window = append([]string(nil), lines[offset:end]...)
	for len(window) < height {
		window = append(window, "")
	}
	return window, offset, len(lines) - end
}

// EnsureVisible returns the scroll offset that keeps sel inside the visible
// window of size window. It slides the window as little as possible:
//
//   - If sel is above the current offset, the window slides up to sel.
//   - If sel is below the current window bottom, the window slides down so
//     sel is the last visible item.
//   - Otherwise the offset is unchanged.
//
// A window <= 0 is treated as 1. Negative sel or offset is clamped to 0.
func EnsureVisible(offset, sel, window int) int {
	if window <= 0 {
		window = 1
	}
	if sel < 0 {
		sel = 0
	}
	if offset < 0 {
		offset = 0
	}
	if sel < offset {
		return sel
	}
	if sel >= offset+window {
		return sel - window + 1
	}
	return offset
}
