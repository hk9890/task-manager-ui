package app

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/ui/helpscreen"
)

// cursor stands for a key that runs no action of core.Actions: it moves a
// cursor, scrolls, moves the focus or edits a field.
const cursor = "cursor"

// bindingActions is what each key binding does, by context and action: IDs of
// core.Actions, or cursor.
var bindingActions = map[string]string{
	"shell/quit":                 "app.quit",
	"shell/toggle_help":          "nav.open-help",
	"shell/mode_cycle_next":      "nav.tab-board nav.tab-docs nav.tab-agents",
	"shell/mode_cycle_prev":      "nav.tab-board nav.tab-docs nav.tab-agents",
	"shell/escape":               "nav.back editor.cancel selection.close-menu",
	"shell/reload_detail":        "view.reload",
	"shell/create_issue":         "issue.create",
	"shell/update_issue":         "issue.edit issue.reopen board.move-card",
	"shell/close_issue":          "issue.close",
	"shell/comment_issue":        "comment.add",
	"shell/copy_issue_id":        "issue.copy-id",
	"shell/save_edit":            "editor.save",
	"shell/launch_nvim":          "launch.nvim",
	"shell/launch_opencode":      "launch.opencode",
	"shell/launch_shell_command": "launch.shell-command",
	"shell/launch_agent":         "conversation.open conversation.open-unread",
	"shell/open_store_picker":    "nav.open-stores",
	"shell/open_search":          "nav.open-search",
	"shell/open_config":          "nav.open-settings",

	"board/move_left":   cursor,
	"board/move_right":  cursor,
	"board/move_up":     "docs.preview agents.select",
	"board/move_down":   "docs.preview agents.select board.load-more-done",
	"board/move_home":   cursor,
	"board/move_end":    cursor,
	"board/page_up":     cursor,
	"board/page_down":   cursor,
	"board/open_detail": "issue.view board.open-issue docs.open-issue search.open-issue store.open store.create-local store.create-central agent.focus agent.resume",
	"board/reload":      "view.reload agent.reload store.reload-list",
	"board/close_agent": "agent.close agent.unlink conversation.close-agent",
	"board/open_issue":  "agent.open-issue",

	"detail/scroll_up":      cursor,
	"detail/scroll_down":    cursor,
	"detail/page_up":        cursor,
	"detail/page_down":      cursor,
	"detail/home":           cursor,
	"detail/end":            cursor,
	"detail/delete_comment": "comment.delete",

	"modal/next":   cursor,
	"modal/prev":   cursor,
	"modal/left":   cursor,
	"modal/right":  cursor,
	"modal/enter":  "store.create-local store.create-central comment.delete",
	"modal/escape": cursor,
}

// fixedKeys is what each key does that no binding names, by the section and the
// key of the help screen. A key with several entries in one section has one
// value for each, in their order.
var fixedKeys = map[string][]string{
	"Filter and search/type":      {"board.filter docs.filter agents.filter search.query"},
	"Filter and search/backspace": {cursor},
	"Filter and search/ctrl+w":    {cursor},
	"Filter and search/ctrl+u":    {cursor},
	"Filter and search/ctrl+t":    {"search.scope"},

	"Issue editor/tab / shift+tab": {cursor},
	"Issue editor/up / down":       {cursor},
	"Issue editor/left / right":    {cursor},
	"Issue editor/enter":           {"editor.save editor.cancel"},
	"Issue editor/pgup / pgdown":   {cursor},

	"Detail and launchers/left / right": {cursor},
	"Detail and launchers/enter":        {"issue.open-related", "comment.edit"},

	"Agent window/enter":         {"conversation.send conversation.intent", "conversation.open-session"},
	"Agent window//":             {"conversation.intent"},
	"Agent window/tab":           {cursor},
	"Agent window/alt+n":         {"conversation.new"},
	"Agent window/alt+s":         {"conversation.sessions"},
	"Agent window/alt+t":         {"conversation.terminal", "conversation.terminal"},
	"Agent window/up / down":     {"conversation.recall-prompt"},
	"Agent window/pgup / pgdown": {cursor},
	"Agent window/alt+e":         {"conversation.may-change"},
	"Agent window/alt+d":         {"conversation.drop-chip"},
	"Agent window/backspace":     {cursor},
	"Agent window/ctrl+w":        {cursor},
	"Agent window/ctrl+u":        {cursor},
	"Agent window/esc":           {"conversation.hide", cursor},

	"Dialogs/y": {"comment.delete agent.close"},
	"Dialogs/n": {cursor},

	"Configuration screen/left / right": {"settings.theme settings.glyphs"},
	"Configuration screen/enter":        {"settings.theme settings.glyphs"},

	"Mouse/click": {
		"nav.tab-board nav.tab-docs nav.tab-agents docs.preview agents.select",
		"nav.open-stores nav.open-search view.reload nav.open-settings nav.open-help app.quit conversation.open issue.edit comment.add comment.edit comment.delete editor.save editor.cancel",
		"issue.show-agent",
	},
	"Mouse/second click": {"board.open-issue docs.open-issue search.open-issue agent.focus"},
	"Mouse/wheel":        {cursor},
	"Mouse/drag":         {"selection.copy"},
	"Mouse/shift+drag":   {cursor},

	"Selection menu/up / down":     {cursor},
	"Selection menu/enter":         {"selection.ask-agent selection.search selection.quote selection.close-menu"},
	"Selection menu/click":         {"selection.ask-agent selection.search selection.quote selection.close-menu"},
	"Selection menu/click outside": {"selection.close-menu"},
}

// startArguments is the actions of the link the app is started with.
const startArguments = "issue.start-link search.start-link"

// keyGaps names what keeps the key lists and actions apart: a binding or a
// fixed key with no ID, an ID that is no action, and an action no key runs.
func keyGaps(bindings config.KeyBindings, sections []helpscreen.Section, actions []string) []string {
	var gaps []string
	reached := strings.Fields(startArguments)
	take := func(key, ids string) {
		if ids == "" {
			gaps = append(gaps, "the key "+key+" maps to no action")
		}
		for id := range strings.FieldsSeq(ids) {
			if id != cursor && !slices.Contains(actions, id) {
				gaps = append(gaps, "the key "+key+" maps to "+id+", which is no action")
			}
			reached = append(reached, id)
		}
	}

	bound := map[string]bool{}
	for context, byAction := range map[string]map[string][]string{
		config.ShellContext: bindings.Shell, config.BoardContext: bindings.Board,
		config.DetailContext: bindings.Detail, config.ModalContext: bindings.Modal,
	} {
		for action, keys := range byAction {
			take(context+"/"+action, bindingActions[context+"/"+action])
			names := make([]string, len(keys))
			for i, key := range keys {
				names[i] = config.DisplayKeyName(key)
			}
			bound[context+" "+strings.Join(names, ", ")] = true
		}
	}

	seen := map[string]int{}
	for _, section := range sections {
		for _, entry := range section.Entries {
			key := section.Title + "/" + entry.Key
			ids, fixed := fixedKeys[key]
			if !fixed && namesBindings(entry.Key, bound) {
				continue
			}
			if seen[key] < len(ids) {
				take(key, ids[seen[key]])
			} else {
				take(key, "")
			}
			seen[key]++
		}
	}

	for _, id := range actions {
		if !slices.Contains(reached, id) {
			gaps = append(gaps, "no key runs the action "+id)
		}
	}
	return gaps
}

// namesBindings reports whether a key of the help screen is that of a binding,
// or of a pair of them.
func namesBindings(key string, bound map[string]bool) bool {
	for part := range strings.SplitSeq(key, " / ") {
		if !slices.ContainsFunc([]string{config.ShellContext, config.BoardContext, config.DetailContext, config.ModalContext}, func(context string) bool {
			return bound[context+" "+part]
		}) {
			return false
		}
	}
	return true
}

func defaultHelpSections(t *testing.T, bindings config.KeyBindings) []helpscreen.Section {
	t.Helper()
	keys, err := config.ResolveKeyBindings(bindings)
	if err != nil {
		t.Fatalf("ResolveKeyBindings: %v", err)
	}
	return helpSections(keys, false)
}

// Every key of the terminal interface runs an action of core.Actions or moves
// a cursor, and every action has a key.
func TestEveryKeyMapsToAnActionAndEveryActionHasAKey(t *testing.T) {
	t.Parallel()

	bindings := config.DefaultKeyBindings()
	for _, gap := range keyGaps(bindings, defaultHelpSections(t, bindings), core.Actions) {
		t.Error(gap)
	}
}

func TestKeyGapsFindsANewBindingAndANewAction(t *testing.T) {
	t.Parallel()

	bindings := config.DefaultKeyBindings()
	sections := defaultHelpSections(t, bindings)

	added := bindings.Clone()
	added.Shell["archive_issue"] = []string{"alt+z"}
	if gaps := keyGaps(added, sections, core.Actions); !slices.Contains(gaps, "the key shell/archive_issue maps to no action") {
		t.Errorf("a new binding with no action was not found: %q", gaps)
	}

	withKey := slices.Clone(sections)
	withKey = append(withKey, helpscreen.Section{Title: "Archive", Entries: []helpscreen.Entry{{Key: "f9", Desc: "archive"}}})
	if gaps := keyGaps(bindings, withKey, core.Actions); !slices.Contains(gaps, "the key Archive/f9 maps to no action") {
		t.Errorf("a new fixed key with no action was not found: %q", gaps)
	}

	if gaps := keyGaps(bindings, sections, append(slices.Clone(core.Actions), "issue.archive")); !slices.Contains(gaps, "no key runs the action issue.archive") {
		t.Errorf("a new action with no key was not found: %q", gaps)
	}
}

// A list of keys names only keys that exist.
func TestTheKeyListsHoldNoOldKey(t *testing.T) {
	t.Parallel()

	bindings := config.DefaultKeyBindings()
	known := map[string]bool{}
	for context, byAction := range map[string]map[string][]string{
		config.ShellContext: bindings.Shell, config.BoardContext: bindings.Board,
		config.DetailContext: bindings.Detail, config.ModalContext: bindings.Modal,
	} {
		for action := range byAction {
			known[context+"/"+action] = true
		}
	}
	for key := range maps.Keys(bindingActions) {
		if !known[key] {
			t.Errorf("bindingActions names %s, which is no binding", key)
		}
	}

	entries := map[string]int{}
	for _, section := range defaultHelpSections(t, bindings) {
		for _, entry := range section.Entries {
			entries[section.Title+"/"+entry.Key]++
		}
	}
	for key, ids := range fixedKeys {
		if entries[key] != len(ids) {
			t.Errorf("fixedKeys has %d values for %s, and the help screen %d entries", len(ids), key, entries[key])
		}
	}
}
