package mode

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/core"
)

// Query is the always-live filter text of a list surface, and the keys that
// edit it. No key enters it: every printable key the surface receives is typed
// into it, which is why no action outside a modal is bound to one.
//
// It has no cursor. The text is edited at its end only, so the arrow keys stay
// with the list.
type Query struct {
	core.Query
}

// IsQueryKey reports whether msg edits a query: a key that types text, space
// included, without alt, and backspace, ctrl+w and ctrl+u. A kitty-protocol
// terminal reports the shift of shift+backspace, which others hide, so that
// is backspace too. A browse surface answers Browse.TakesKey with it, so a key
// the query took runs no shell action.
func IsQueryKey(msg tea.KeyPressMsg) bool {
	if msg.Mod.Contains(tea.ModAlt) {
		return false
	}
	if msg.Text != "" {
		return true
	}
	switch msg.Keystroke() {
	case "backspace", "shift+backspace", "ctrl+w", "ctrl+u":
		return true
	}
	return false
}

// HandleKey applies msg when it is a query key. consumed reports that the key
// was the query's, changed that the text is different afterwards.
func (q *Query) HandleKey(msg tea.KeyPressMsg) (consumed, changed bool) {
	if !IsQueryKey(msg) {
		return false, false
	}

	switch msg.Keystroke() {
	case "backspace", "shift+backspace":
		if runes := []rune(q.Text()); len(runes) > 0 {
			changed = q.Set(string(runes[:len(runes)-1]))
		}
	case "ctrl+w":
		word := strings.TrimRight(q.Text(), " ")
		changed = q.Set(word[:strings.LastIndex(word, " ")+1])
	case "ctrl+u":
		changed = q.Set("")
	default:
		changed = q.Set(q.Text() + msg.Text)
	}
	return true, changed
}

// Paste types pasted text at the end of the query, and reports whether the
// text is different afterwards.
func (q *Query) Paste(text string) (changed bool) {
	return q.Set(q.Text() + text)
}

// PlainKey reports whether msg is the key code with no modifier but alt, as a
// surface that matches a key itself rather than through a binding means it.
// It compares the names a binding matches, so the keypad's Enter and arrows
// count, and so does a key pressed while Caps Lock or Num Lock is on.
func PlainKey(msg tea.KeyPressMsg, code rune) bool {
	key := msg.Key()
	key.Mod &^= tea.ModAlt
	return key.Keystroke() == tea.Key{Code: code}.Keystroke()
}

// Clear empties the query and reports whether it held text.
func (q *Query) Clear() bool {
	return q.Set("")
}
