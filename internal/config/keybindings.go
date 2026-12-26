package config

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

const (
	ShellContext  = "shell"
	BoardContext  = "board"
	DetailContext = "detail"
	ModalContext  = "modal"
)

const (
	ShellActionQuit           = "quit"
	ShellActionHelp           = "toggle_help"
	ShellActionModeCycleNext  = "mode_cycle_next"
	ShellActionModeCyclePrev  = "mode_cycle_prev"
	ShellActionEscape         = "escape"
	ShellActionReloadDetail   = "reload_detail"
	ShellActionCreateIssue    = "create_issue"
	ShellActionUpdateIssue    = "update_issue"
	ShellActionCloseIssue     = "close_issue"
	ShellActionCommentIssue   = "comment_issue"
	ShellActionCopyIssueID    = "copy_issue_id"
	ShellActionSaveEdit       = "save_edit"
	ShellActionLaunchNvim     = "launch_nvim"
	ShellActionLaunchOpencode = "launch_opencode"
	ShellActionLaunchShell    = "launch_shell_command"
	ShellActionLaunchAgent    = "launch_agent"
	ShellActionStorePicker    = "open_store_picker"
	ShellActionOpenSearch     = "open_search"
	ShellActionOpenConfig     = "open_config"

	BoardActionMoveLeft   = "move_left"
	BoardActionMoveRight  = "move_right"
	BoardActionMoveUp     = "move_up"
	BoardActionMoveDown   = "move_down"
	BoardActionMoveHome   = "move_home"
	BoardActionMoveEnd    = "move_end"
	BoardActionPageUp     = "page_up"
	BoardActionPageDown   = "page_down"
	BoardActionOpenDetail = "open_detail"
	BoardActionReload     = "reload"
	// BoardActionCloseAgent and BoardActionOpenIssue act on the selected
	// row of the Agents tab: they close its agent and open the issue it is
	// linked to.
	BoardActionCloseAgent = "close_agent"
	BoardActionOpenIssue  = "open_issue"

	DetailActionScrollUp   = "scroll_up"
	DetailActionScrollDown = "scroll_down"
	DetailActionPageUp     = "page_up"
	DetailActionPageDown   = "page_down"
	DetailActionHome       = "home"
	DetailActionEnd        = "end"
	// DetailActionDeleteComment deletes the selected comment. It acts only
	// while the comments have the focus.
	DetailActionDeleteComment = "delete_comment"

	ModalActionNext   = "next"
	ModalActionPrev   = "prev"
	ModalActionLeft   = "left"
	ModalActionRight  = "right"
	ModalActionEnter  = "enter"
	ModalActionEscape = "escape"
)

type KeyBindings struct {
	Shell  map[string][]string
	Board  map[string][]string
	Detail map[string][]string
	Modal  map[string][]string
}

type KeyBindingOverride struct {
	Shell  map[string][]string `yaml:"shell"`
	Board  map[string][]string `yaml:"board"`
	Detail map[string][]string `yaml:"detail"`
	Modal  map[string][]string `yaml:"modal"`
}

type ResolvedKeyBindings struct {
	contexts map[string]ContextBindings
}

type ContextBindings struct {
	actions map[string]ActionBinding
	index   map[string]string
}

type ActionBinding struct {
	Action string
	Keys   []string
	Set    map[string]struct{}
}

func DefaultKeyBindings() KeyBindings {
	return KeyBindings{
		Shell: map[string][]string{
			ShellActionQuit:           {"ctrl+c"},
			ShellActionHelp:           {"alt+h"},
			ShellActionModeCycleNext:  {"tab", "ctrl+pgdown"},
			ShellActionModeCyclePrev:  {"shift+tab", "ctrl+pgup"},
			ShellActionEscape:         {"esc"},
			ShellActionReloadDetail:   {"alt+r"},
			ShellActionCreateIssue:    {"alt+n"},
			ShellActionUpdateIssue:    {"alt+u"},
			ShellActionCloseIssue:     {"delete"},
			ShellActionCommentIssue:   {"alt+a"},
			ShellActionCopyIssueID:    {"alt+y"},
			ShellActionSaveEdit:       {"ctrl+s"},
			ShellActionLaunchNvim:     {"alt+v"},
			ShellActionLaunchOpencode: {"alt+p"},
			ShellActionLaunchShell:    {"alt+l"},
			ShellActionLaunchAgent:    {"alt+i"},
			ShellActionStorePicker:    {"alt+s"},
			ShellActionOpenSearch:     {"alt+f"},
			ShellActionOpenConfig:     {"alt+c"},
		},
		Board: map[string][]string{
			BoardActionMoveLeft:   {"left"},
			BoardActionMoveRight:  {"right"},
			BoardActionMoveUp:     {"up"},
			BoardActionMoveDown:   {"down"},
			BoardActionMoveHome:   {"home"},
			BoardActionMoveEnd:    {"end"},
			BoardActionPageUp:     {"pgup"},
			BoardActionPageDown:   {"pgdown"},
			BoardActionOpenDetail: {"enter"},
			BoardActionReload:     {"alt+r"},
			BoardActionCloseAgent: {"alt+x"},
			BoardActionOpenIssue:  {"alt+o"},
		},
		Detail: map[string][]string{
			DetailActionScrollUp:   {"up"},
			DetailActionScrollDown: {"down"},
			DetailActionPageUp:     {"pgup"},
			DetailActionPageDown:   {"pgdown"},
			DetailActionHome:       {"home"},
			DetailActionEnd:        {"end"},

			DetailActionDeleteComment: {"alt+d"},
		},
		Modal: map[string][]string{
			ModalActionNext:   {"tab", "down"},
			ModalActionPrev:   {"shift+tab", "up"},
			ModalActionLeft:   {"left"},
			ModalActionRight:  {"right"},
			ModalActionEnter:  {"enter"},
			ModalActionEscape: {"esc"},
		},
	}
}

func (k KeyBindings) Clone() KeyBindings {
	return KeyBindings{
		Shell:  cloneBindingMap(k.Shell),
		Board:  cloneBindingMap(k.Board),
		Detail: cloneBindingMap(k.Detail),
		Modal:  cloneBindingMap(k.Modal),
	}
}

func MergeKeyBindings(base KeyBindings, override *KeyBindingOverride) KeyBindings {
	merged := base.Clone()
	if override == nil {
		return merged
	}
	merged.Shell = mergeContextBindingsInPlace(merged.Shell, override.Shell)
	merged.Board = mergeContextBindingsInPlace(merged.Board, override.Board)
	merged.Detail = mergeContextBindingsInPlace(merged.Detail, override.Detail)
	merged.Modal = mergeContextBindingsInPlace(merged.Modal, override.Modal)
	return merged
}

// mergeContextBindingsInPlace merges override entries into base in place and returns base.
// Callers must ensure base is a freshly cloned map (not a shared default), as this
// function mutates its first argument.
func mergeContextBindingsInPlace(base, override map[string][]string) map[string][]string {
	if override == nil {
		return base
	}

	for action, keys := range override {
		base[action] = cloneStringSlice(keys)
	}

	return base
}

func ResolveKeyBindings(k KeyBindings) (ResolvedKeyBindings, error) {
	contexts := map[string]map[string][]string{
		ShellContext:  k.Shell,
		BoardContext:  k.Board,
		DetailContext: k.Detail,
		ModalContext:  k.Modal,
	}

	resolved := ResolvedKeyBindings{
		contexts: make(map[string]ContextBindings, len(contexts)),
	}

	for _, context := range []string{ShellContext, BoardContext, DetailContext, ModalContext} {
		bindings, err := buildContextBindings(context, contexts[context], allowedActionsForContext(context))
		if err != nil {
			return ResolvedKeyBindings{}, err
		}
		resolved.contexts[context] = bindings
	}

	return resolved, nil
}

func (r ResolvedKeyBindings) Match(context, action string, msg tea.KeyPressMsg) bool {
	ctx, ok := r.contexts[context]
	if !ok {
		return false
	}
	binding, ok := ctx.actions[action]
	if !ok {
		return false
	}
	_, exists := binding.Set[canonicalKeyName(keyName(msg))]
	return exists
}

// keyName is the name a binding writes for a pressed key. A terminal that
// reports the shift of an alt chord names alt+shift+x what others name alt+X;
// both match an alt+x binding, also while Caps Lock or Num Lock is on.
func keyName(msg tea.KeyPressMsg) string {
	mod := msg.Mod &^ (tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock)
	if mod == tea.ModAlt|tea.ModShift && unicode.IsLetter(msg.Code) {
		return "alt+" + string(unicode.ToLower(msg.Code))
	}
	return msg.String()
}

func (r ResolvedKeyBindings) Keys(context, action string) []string {
	ctx, ok := r.contexts[context]
	if !ok {
		return nil
	}
	binding, ok := ctx.actions[action]
	if !ok {
		return nil
	}
	return cloneStringSlice(binding.Keys)
}

func (r ResolvedKeyBindings) Primary(context, action string) string {
	keys := r.Keys(context, action)
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func (r ResolvedKeyBindings) DisplayPrimary(context, action string) string {
	return DisplayKeyName(r.Primary(context, action))
}

func (r ResolvedKeyBindings) DisplayLabel(context, action string) string {
	keys := r.Keys(context, action)
	if len(keys) == 0 {
		return ""
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, DisplayKeyName(key))
	}
	return strings.Join(parts, "/")
}

func (r ResolvedKeyBindings) IsZero() bool {
	return len(r.contexts) == 0
}

func cloneBindingMap(input map[string][]string) map[string][]string {
	if input == nil {
		return nil
	}
	out := make(map[string][]string, len(input))
	for key, values := range input {
		out[key] = cloneStringSlice(values)
	}
	return out
}

func buildContextBindings(context string, input map[string][]string, allowed map[string]struct{}) (ContextBindings, error) {
	ctx := ContextBindings{actions: make(map[string]ActionBinding, len(input)), index: make(map[string]string)}
	actions := make([]string, 0, len(input))
	for action := range input {
		actions = append(actions, action)
	}
	sort.Strings(actions)

	for _, action := range actions {
		if _, ok := allowed[action]; !ok {
			return ContextBindings{}, fmt.Errorf("unknown keybinding action %q in %s context", action, context)
		}
		keys := input[action]
		if len(keys) == 0 {
			return ContextBindings{}, fmt.Errorf("keybinding action %q in %s context must define at least one key", action, context)
		}
		binding := ActionBinding{Action: action, Keys: make([]string, 0, len(keys)), Set: make(map[string]struct{}, len(keys))}
		for _, raw := range keys {
			key := canonicalKeyName(raw)
			if !isValidKeyName(key) {
				return ContextBindings{}, fmt.Errorf("invalid key %q for action %q in %s context", raw, action, context)
			}
			if context != ModalContext && isPrintableKey(key) {
				return ContextBindings{}, fmt.Errorf("key %q for action %q in %s context is a printable key, which types into the filter; bind it with alt+ or ctrl+", key, action, context)
			}
			if use, reserved := reservedKeys[key]; reserved && (context == ShellContext || context == BoardContext) {
				return ContextBindings{}, fmt.Errorf("key %q for action %q in %s context %s, which takes it before any binding; bind another key", key, action, context, use)
			}
			if existing, exists := ctx.index[key]; exists {
				return ContextBindings{}, fmt.Errorf("key %q conflicts between actions %q and %q in %s context", key, existing, action, context)
			}
			ctx.index[key] = action
			binding.Keys = append(binding.Keys, key)
			binding.Set[key] = struct{}{}
		}
		ctx.actions[action] = binding
	}

	for action := range allowed {
		if _, ok := ctx.actions[action]; !ok {
			return ContextBindings{}, fmt.Errorf("missing keybinding action %q in %s context", action, context)
		}
	}

	return ctx, nil
}

func isValidKeyName(key string) bool {
	if key == "" {
		return false
	}
	if strings.Contains(key, " ") {
		return key == "space"
	}
	return true
}

// isPrintableKey reports whether a canonical key name is one a text field
// takes as text: a single printable rune, or space.
func isPrintableKey(key string) bool {
	if key == "space" {
		return true
	}
	runes := []rune(key)
	return len(runes) == 1 && unicode.IsPrint(runes[0])
}

// reservedKeys are the keys a browse surface takes before any binding, by
// canonical name, each with what it does there. The surfaces own the keys;
// this list repeats their names because mode imports config. They are refused
// in the shell and board contexts, which a browse surface reads; the detail
// has no query, so its context keeps them.
var reservedKeys = map[string]string{
	"backspace": "edits the filter",
	"ctrl+w":    "edits the filter",
	"ctrl+u":    "edits the filter",
	"ctrl+t":    "toggles the scope of the store search",
}

// ReservedKeys is the canonical name of every key no shell or board action
// may be bound to although it prints nothing, sorted.
func ReservedKeys() []string {
	names := make([]string, 0, len(reservedKeys))
	for name := range reservedKeys {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func canonicalKeyName(key string) string {
	trimmed := strings.TrimSpace(key)
	if key == " " {
		return "space"
	}
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	switch lower {
	case "space":
		return "space"
	case "ctrl+space", "ctrl+@":
		return "ctrl+space"
	}
	if len([]rune(trimmed)) == 1 {
		return trimmed
	}
	return lower
}

func DisplayKeyName(key string) string {
	return canonicalKeyName(key)
}

func allowedActionsForContext(context string) map[string]struct{} {
	allowed := make(map[string]struct{})
	switch context {
	case ShellContext:
		for _, action := range []string{
			ShellActionQuit,
			ShellActionHelp,
			ShellActionModeCycleNext,
			ShellActionModeCyclePrev,
			ShellActionEscape,
			ShellActionReloadDetail,
			ShellActionCreateIssue,
			ShellActionUpdateIssue,
			ShellActionCloseIssue,
			ShellActionCommentIssue,
			ShellActionCopyIssueID,
			ShellActionSaveEdit,
			ShellActionLaunchNvim,
			ShellActionLaunchOpencode,
			ShellActionLaunchShell,
			ShellActionLaunchAgent,
			ShellActionStorePicker,
			ShellActionOpenSearch,
			ShellActionOpenConfig,
		} {
			allowed[action] = struct{}{}
		}
	case BoardContext:
		for _, action := range []string{
			BoardActionMoveLeft,
			BoardActionMoveRight,
			BoardActionMoveUp,
			BoardActionMoveDown,
			BoardActionMoveHome,
			BoardActionMoveEnd,
			BoardActionPageUp,
			BoardActionPageDown,
			BoardActionOpenDetail,
			BoardActionReload,
			BoardActionCloseAgent,
			BoardActionOpenIssue,
		} {
			allowed[action] = struct{}{}
		}
	case DetailContext:
		for _, action := range []string{
			DetailActionScrollUp,
			DetailActionScrollDown,
			DetailActionPageUp,
			DetailActionPageDown,
			DetailActionHome,
			DetailActionEnd,
			DetailActionDeleteComment,
		} {
			allowed[action] = struct{}{}
		}
	case ModalContext:
		for _, action := range []string{
			ModalActionNext,
			ModalActionPrev,
			ModalActionLeft,
			ModalActionRight,
			ModalActionEnter,
			ModalActionEscape,
		} {
			allowed[action] = struct{}{}
		}
	}
	return allowed
}
