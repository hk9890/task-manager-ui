// The tests that press a key are outside the package: the UI harness imports
// the modes, which import config through internal/core.

package config_test

import (
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

func TestDefaultKeyBindingsResolveAndMatch(t *testing.T) {
	t.Parallel()

	resolved, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}

	if !resolved.Match(config.ShellContext, config.ShellActionQuit, testui.Press("ctrl+c")) {
		t.Fatal("expected shell quit to match ctrl+c")
	}
	if !resolved.Match(config.ShellContext, config.ShellActionHelp, testui.Press("alt+h")) {
		t.Fatal("expected shell help to match alt+h")
	}
	if resolved.Match(config.ShellContext, config.ShellActionHelp, testui.Press("h")) {
		t.Fatal("expected shell help not to match a bare h")
	}
	if !resolved.Match(config.ShellContext, config.ShellActionOpenSearch, testui.Press("alt+f")) {
		t.Fatal("expected shell open-search to match alt+f")
	}
	if !resolved.Match(config.ShellContext, config.ShellActionOpenConfig, testui.Press("alt+c")) {
		t.Fatal("expected shell open-config to match alt+c")
	}
	if !resolved.Match(config.ShellContext, config.ShellActionSaveEdit, testui.Press("ctrl+s")) {
		t.Fatal("expected shell save-edit to match ctrl+s")
	}
	if !resolved.Match(config.DetailContext, config.DetailActionDeleteComment, testui.Press("alt+d")) {
		t.Fatal("expected detail delete-comment to match alt+d")
	}
	if !resolved.Match(config.ShellContext, config.ShellActionCloseIssue, testui.Press("delete")) {
		t.Fatal("expected shell close-issue to match delete")
	}
	if !resolved.Match(config.BoardContext, config.BoardActionMoveLeft, testui.Press("left")) {
		t.Fatal("expected board move-left to match left arrow")
	}
}

// TestMatchTakesEveryNameAKeyArrivesUnder: ctrl+@ is the older name of
// ctrl+space, and a terminal that reports the shift of an alt chord sends
// alt+shift+x for the alt+X an alt+x binding matches.
func TestMatchTakesEveryNameAKeyArrivesUnder(t *testing.T) {
	t.Parallel()

	bindings := config.DefaultKeyBindings()
	bindings.Shell[config.ShellActionHelp] = []string{"ctrl+@"}
	resolved, err := config.ResolveKeyBindings(bindings)
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}
	if !resolved.Match(config.ShellContext, config.ShellActionHelp, testui.Press("ctrl+space")) {
		t.Error("a ctrl+@ binding does not match a ctrl+space press")
	}
	if !resolved.Match(config.ShellContext, config.ShellActionOpenSearch, testui.Press("alt+shift+f")) {
		t.Error("the alt+f binding does not match an alt+shift+f press")
	}
	if !resolved.Match(config.ShellContext, config.ShellActionOpenSearch, testui.Press("capslock+alt+shift+f")) {
		t.Error("the alt+f binding does not match an alt+shift+f press with caps lock on")
	}
	if resolved.Match(config.ShellContext, config.ShellActionOpenSearch, testui.Press("ctrl+shift+f")) {
		t.Error("the alt+f binding matches a ctrl+shift+f press")
	}
}
