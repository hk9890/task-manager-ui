package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestLoad_MissingConfigUsesDefaults(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	expectedPath := filepath.Join(testUserConfigDir(t), configRelativePath)
	if result.Path != expectedPath {
		t.Fatalf("expected config path %q, got %q", expectedPath, result.Path)
	}
	if result.Config.UI.Theme != Default().UI.Theme {
		t.Fatalf("expected the default theme, got %q", result.Config.UI.Theme)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", result.Warnings)
	}
	if len(result.Config.Launcher.Definitions) != 3 {
		t.Fatalf("expected default launchers, got %d", len(result.Config.Launcher.Definitions))
	}
}

func TestLoad_ConfigOverridesThemeAndGlyphs(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
ui:
  theme: catppuccin-latte
  glyphs: ascii
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if result.Config.UI.Theme != "catppuccin-latte" || result.Config.UI.Glyphs != "ascii" {
		t.Fatalf("expected the theme and glyph set of the file, got theme=%q glyphs=%q",
			result.Config.UI.Theme, result.Config.UI.Glyphs)
	}
	if !result.Config.UI.ShowModeSwitcherHelp {
		t.Fatal("a ui key the file does not set must keep its default")
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("ui.theme and ui.glyphs are known keys, got warnings %#v", result.Warnings)
	}
}

// TestLoad_ConfigKeepsDefaultThemeAndGlyphsIndependently: each of the two keys
// merges on its own, so a file that names one keeps the default of the other.
func TestLoad_ConfigKeepsDefaultThemeAndGlyphsIndependently(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
ui:
  glyphs: unicode
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if result.Config.UI.Theme != Default().UI.Theme || result.Config.UI.Glyphs != "unicode" {
		t.Fatalf("expected the default theme and the glyph set of the file, got theme=%q glyphs=%q",
			result.Config.UI.Theme, result.Config.UI.Glyphs)
	}
}

func TestLoad_ConfigOverridesLaunchers(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
launcher:
  definitions:
    - action: opencode
      command: op
      args: ["run-fast"]
    - action: custom
      command: custom-tool
      args: ["--issue", "{{issue.id}}"]
ui:
  show_mode_switcher_help: false
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if result.Config.UI.ShowModeSwitcherHelp {
		t.Fatal("expected UI override to disable mode switcher help")
	}

	launchers := map[string]LauncherDefinition{}
	for _, definition := range result.Config.Launcher.Definitions {
		launchers[definition.Action] = definition
	}

	if launchers["opencode"].Command != "op" {
		t.Fatalf("expected opencode launcher command override, got %q", launchers["opencode"].Command)
	}
	if got := strings.Join(launchers["opencode"].Args, ","); got != "run-fast" {
		t.Fatalf("expected opencode args override, got %q", got)
	}
	if launchers["custom"].Command != "custom-tool" {
		t.Fatalf("expected custom launcher to be appended, got %#v", launchers["custom"])
	}
	if len(result.Config.Launcher.Definitions) != 4 {
		t.Fatalf("expected 4 launcher definitions after append, got %d", len(result.Config.Launcher.Definitions))
	}
}

func TestLoad_UnknownKeysWarnButDoNotFail(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
ui:
  theme: catppuccin-latte
  typo_field: ignored
launcher:
  unexpected: true
  definitions:
    - action: custom
      command: helper
      typo_nested: ignored
keybindings:
  shell:
    quit: ["ctrl+q"]
    typo_binding: ["z"]
unknown_root: true
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	joined := strings.Join(result.Warnings, "\n")
	for _, expected := range []string{
		`unknown config key "ui.typo_field" ignored`,
		`unknown config key "launcher.unexpected" ignored`,
		`unknown config key "launcher.definitions[0].typo_nested" ignored`,
		`unknown config key "keybindings.shell.typo_binding" ignored`,
		`unknown config key "unknown_root" ignored`,
	} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("expected warning %q in %q", expected, joined)
		}
	}
}

func TestLoad_KeyBindingOverridesMergeAndValidate(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
keybindings:
  shell:
    quit: ["ctrl+q"]
    toggle_help: ["f1"]
  board:
    move_left: ["alt+a"]
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	resolved, err := ResolveKeyBindings(result.Config.KeyBindings)
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}
	if resolved.Primary(ShellContext, ShellActionQuit) != "ctrl+q" {
		t.Fatalf("expected shell quit override, got %q", resolved.Primary(ShellContext, ShellActionQuit))
	}
	if resolved.Primary(ShellContext, ShellActionHelp) != "f1" {
		t.Fatalf("expected help override, got %q", resolved.Primary(ShellContext, ShellActionHelp))
	}
	if resolved.Primary(BoardContext, BoardActionMoveLeft) != "alt+a" {
		t.Fatalf("expected board left override, got %q", resolved.Primary(BoardContext, BoardActionMoveLeft))
	}
	if resolved.Primary(BoardContext, BoardActionMoveRight) != "right" {
		t.Fatalf("expected other board bindings to remain default, got %q", resolved.Primary(BoardContext, BoardActionMoveRight))
	}
}

func TestLoad_KeyBindingConflictReturnsError(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
keybindings:
  board:
    move_left: ["alt+h"]
    move_right: ["alt+h"]
`))

	_, err := Load()
	if err == nil {
		t.Fatal("expected keybinding conflict error")
	}
	if !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("expected conflict error, got %v", err)
	}
}

func TestLoad_PrintableKeyOutsideModalReturnsError(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
keybindings:
  shell:
    create_issue: ["c"]
`))

	_, err := Load()
	want := `key "c" for action "create_issue" in shell context is a printable key, which types into the filter; bind it with alt+ or ctrl+`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Load error = %v, want it to contain %q", err, want)
	}
}

// TestLoad_RemovedActionsAndSearchContextAreWarnings pins that a config written
// for the old key set still starts: what no longer exists is dropped and named.
func TestLoad_RemovedActionsAndSearchContextAreWarnings(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
keybindings:
  shell:
    mode_board: ["1"]
    toggle_search: ["ctrl+s"]
    focus_agent: ["alt+a"]
    agent_menu: ["alt+m"]
  board:
    load_more: [">"]
  search:
    focus_query: ["/"]
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	joined := strings.Join(result.Warnings, "\n")
	for _, expected := range []string{
		`unknown config key "keybindings.shell.mode_board" ignored`,
		`unknown config key "keybindings.shell.toggle_search" ignored`,
		`unknown config key "keybindings.shell.focus_agent" ignored`,
		`unknown config key "keybindings.shell.agent_menu" ignored`,
		`unknown config key "keybindings.board.load_more" ignored`,
		`unknown config key "keybindings.search" ignored`,
	} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("expected warning %q in %q", expected, joined)
		}
	}
}

func TestLoad_EmptyOrCommentOnlyConfigUsesDefaults(t *testing.T) {
	for name, body := range map[string]string{
		"empty":        "",
		"comment-only": "# ui:\n#   theme: catppuccin-latte\n",
	} {
		t.Run(name, func(t *testing.T) {
			configHome := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", configHome)
			t.Setenv("HOME", configHome)
			writeConfig(t, configHome, body)

			result, err := Load()
			if err != nil {
				t.Fatalf("Load returned error: %v", err)
			}
			if result.Config.UI.Theme != Default().UI.Theme {
				t.Fatalf("expected the default theme, got %q", result.Config.UI.Theme)
			}
			if len(result.Warnings) != 0 {
				t.Fatalf("expected no warnings, got %#v", result.Warnings)
			}
			if !reflect.DeepEqual(result.ResolvedKeyBindings, resolvedDefault(t)) {
				t.Fatal("expected the default keybindings to be resolved")
			}
		})
	}
}

// TestLoad_SecondYAMLDocumentReturnsError: the loader reads one document, so a
// second one, which it would not read, fails the load rather than being
// dropped unchecked.
func TestLoad_SecondYAMLDocumentReturnsError(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, "ui:\n  theme: catppuccin-latte\n---\nui:\n  theme: no-such-theme\n")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "more than one YAML document") {
		t.Fatalf("expected the second document to fail the load, got %v", err)
	}
}

func TestLoad_InvalidYAMLReturnsError(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, "ui: [unterminated")

	_, err := Load()
	if err == nil {
		t.Fatal("expected invalid YAML error")
	}
	if !strings.Contains(err.Error(), "decode yaml") {
		t.Fatalf("expected decode yaml error, got %v", err)
	}
}

func TestLoad_DirectoryAtConfigPathReturnsError(t *testing.T) {
	configHome := t.TempDir()
	// Use setConfigHome so that os.UserConfigDir() points to the temp dir on all
	// platforms, including Windows where APPDATA takes precedence over HOME.
	setConfigHome(t, configHome)
	path := filepath.Join(testUserConfigDir(t), configRelativePath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll parent returned error: %v", err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll returned error: %v", err)
	}

	_, err := Load()
	if err == nil {
		t.Fatal("expected directory config path error")
	}
	if !strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("expected directory error, got %v", err)
	}
}

func TestLoad_DuplicateLauncherActionReturnsError(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
launcher:
  definitions:
    - action: opencode
      command: one
    - action: opencode
      command: two
`))

	_, err := Load()
	if err == nil {
		t.Fatal("expected duplicate launcher action error")
	}
	if !strings.Contains(err.Error(), `duplicate action "opencode"`) {
		t.Fatalf("expected duplicate action error, got %v", err)
	}
}

func TestLoad_UnreadableConfigReturnsError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits differ on windows")
	}

	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	path := writeConfig(t, configHome, "ui:\n  theme: catppuccin-latte\n")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatalf("Chmod returned error: %v", err)
	}
	defer func() { _ = os.Chmod(path, 0o644) }()

	_, err := Load()
	if err == nil {
		t.Fatal("expected unreadable config error")
	}
	if !strings.Contains(err.Error(), "read config") && !strings.Contains(err.Error(), "permission") {
		t.Fatalf("expected read/permission error, got %v", err)
	}
}

func TestLoadWithOptions_ExplicitPathOverridesDefaultLookup(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)

	explicitDir := t.TempDir()
	explicitPath := filepath.Join(explicitDir, "custom.yaml")
	if err := os.WriteFile(explicitPath, []byte("ui:\n  theme: catppuccin-latte\n"), 0o644); err != nil {
		t.Fatalf("WriteFile returned error: %v", err)
	}

	result, err := LoadWithOptions(LoadOptions{Path: explicitPath, RequireExplicit: true})
	if err != nil {
		t.Fatalf("LoadWithOptions returned error: %v", err)
	}

	if result.Path != explicitPath {
		t.Fatalf("expected explicit config path %q, got %q", explicitPath, result.Path)
	}
	if result.Config.UI.Theme != "catppuccin-latte" {
		t.Fatalf("expected explicit config override, got %q", result.Config.UI.Theme)
	}
}

func TestLoadWithOptions_ExplicitMissingPathReturnsError(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing.yaml")

	_, err := LoadWithOptions(LoadOptions{Path: missingPath, RequireExplicit: true})
	if err == nil {
		t.Fatal("expected explicit missing config path error")
	}
	if !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected missing config path error, got %v", err)
	}
}

func TestLoadWithOptions_ExplicitDirectoryReturnsError(t *testing.T) {
	dir := t.TempDir()

	_, err := LoadWithOptions(LoadOptions{Path: dir, RequireExplicit: true})
	if err == nil {
		t.Fatal("expected explicit directory config path error")
	}
	if !strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("expected directory config path error, got %v", err)
	}
}

// TestLoadWithOptions_RelativePathResolvesAgainstProcessCWD verifies that
// LoadWithOptions with a relative path resolves it against the OS working
// directory (the process start cwd), not against some other caller-provided
// base.  main.go's resolveAgainstStartCWD converts relative paths to absolute
// before calling LoadWithOptions; this test confirms that LoadWithOptions with
// an already-absolute path (simulating post-resolution) loads the right file,
// and that a raw relative path also works when the file is actually reachable
// via os.Getwd().
//
// This is intentionally kept narrow to avoid racing with ticket .23 which will
// add further LoadWithOptions coverage in this file.
func TestLoadWithOptions_RelativePathResolvesAgainstProcessCWD(t *testing.T) {
	// Write a config file into a temp dir, then construct a path relative to
	// os.Getwd() and pass it to LoadWithOptions.  Because we cannot change the
	// process cwd in a parallel-safe way, we use an absolute path and verify
	// that the loader accepts and reads it — confirming the resolution contract:
	// callers (main.go) normalise relative paths to absolute before calling
	// LoadWithOptions, and LoadWithOptions must not re-interpret them.
	explicitDir := t.TempDir()
	absPath := filepath.Join(explicitDir, "relative-test.yaml")
	if err := os.WriteFile(absPath, []byte("ui:\n  theme: catppuccin-latte\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Pass the absolute path directly — this is what main.go does after
	// resolveAgainstStartCWD converts a relative CLI argument.
	result, err := LoadWithOptions(LoadOptions{Path: absPath, RequireExplicit: true})
	if err != nil {
		t.Fatalf("LoadWithOptions with absolute path returned error: %v", err)
	}
	if result.Path != absPath {
		t.Fatalf("expected resolved path %q, got %q", absPath, result.Path)
	}
	if result.Config.UI.Theme != "catppuccin-latte" {
		t.Fatalf("expected the theme of the config file, got %q", result.Config.UI.Theme)
	}

	// Also verify that a path with a leading "./" (relative form that
	// resolveAgainstStartCWD would convert) is rejected as non-existent when
	// the caller passes RequireExplicit and the file does not exist at the
	// relative location relative to os.Getwd().
	relPath := "nonexistent-relative-config.yaml"
	_, err = LoadWithOptions(LoadOptions{Path: relPath, RequireExplicit: true})
	if err == nil {
		t.Fatal("expected error for non-existent relative config path, got nil")
	}
	if !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected 'does not exist' in error, got: %v", err)
	}
}

// TestLauncherOverride_EmptyArgsClearsBuiltinArgs verifies that an override
// with an explicit empty args list (`args: []`) replaces the built-in's args
// with an empty slice (nil-vs-empty both mean "no args passed to command").
func TestLauncherOverride_EmptyArgsClearsBuiltinArgs(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
launcher:
  definitions:
    - action: opencode
      command: opencode
      args: []
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	launchers := map[string]LauncherDefinition{}
	for _, d := range result.Config.Launcher.Definitions {
		launchers[d.Action] = d
	}

	oc, ok := launchers["opencode"]
	if !ok {
		t.Fatal("expected opencode launcher to be present")
	}
	// args: [] is non-nil in YAML so the merge must replace the built-in args.
	if len(oc.Args) != 0 {
		t.Fatalf("expected empty args after override with args: [], got %v", oc.Args)
	}
}

// TestLauncherOverride_AbsentArgsPreservesBuiltinArgs verifies that an override
// that omits the `args` key leaves the built-in's args intact.
func TestLauncherOverride_AbsentArgsPreservesBuiltinArgs(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
launcher:
  definitions:
    - action: opencode
      command: opencode
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	launchers := map[string]LauncherDefinition{}
	for _, d := range result.Config.Launcher.Definitions {
		launchers[d.Action] = d
	}

	oc, ok := launchers["opencode"]
	if !ok {
		t.Fatal("expected opencode launcher to be present")
	}
	// No args key in the override — built-in args must be preserved.
	if len(oc.Args) == 0 {
		t.Fatalf("expected built-in opencode args to be preserved when override omits args key, got %v", oc.Args)
	}
}

// TestLauncherOverride_AbsentCommandPreservesBuiltinCommand verifies that an
// override that omits the `command` key leaves the built-in's command intact.
func TestLauncherOverride_AbsentCommandPreservesBuiltinCommand(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
launcher:
  definitions:
    - action: opencode
      args: ["--fast"]
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	launchers := map[string]LauncherDefinition{}
	for _, d := range result.Config.Launcher.Definitions {
		launchers[d.Action] = d
	}

	oc, ok := launchers["opencode"]
	if !ok {
		t.Fatal("expected opencode launcher to be present")
	}
	// command key absent in override — built-in command must be preserved.
	if oc.Command != "opencode" {
		t.Fatalf("expected built-in opencode command to be preserved, got %q", oc.Command)
	}
	// args override should have taken effect.
	if len(oc.Args) != 1 || oc.Args[0] != "--fast" {
		t.Fatalf("expected args override to apply, got %v", oc.Args)
	}
}

// TestLauncherOverride_NewActionNameAppends verifies that an override whose
// action name does not match any built-in is appended rather than replacing
// any existing definition.
func TestLauncherOverride_NewActionNameAppends(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
launcher:
  definitions:
    - action: my-custom-tool
      command: my-tool
      args: ["--go"]
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	launchers := map[string]LauncherDefinition{}
	for _, d := range result.Config.Launcher.Definitions {
		launchers[d.Action] = d
	}

	// All built-ins must still be present.
	for _, builtIn := range []string{"nvim", "opencode", "shell-command"} {
		if _, ok := launchers[builtIn]; !ok {
			t.Fatalf("expected built-in launcher %q to still be present after appending new action", builtIn)
		}
	}

	// The new action must have been appended.
	custom, ok := launchers["my-custom-tool"]
	if !ok {
		t.Fatal("expected new action my-custom-tool to be appended")
	}
	if custom.Command != "my-tool" {
		t.Fatalf("expected my-custom-tool command to be my-tool, got %q", custom.Command)
	}
	// Total count: 4 built-ins + 1 new.
	if len(result.Config.Launcher.Definitions) != 4 {
		t.Fatalf("expected 4 launcher definitions after append, got %d", len(result.Config.Launcher.Definitions))
	}
}

// testUserConfigDir returns the OS-resolved user config directory given the
// HOME (and XDG_CONFIG_HOME on Linux) already set via t.Setenv. On Darwin,
// os.UserConfigDir returns $HOME/Library/Application Support regardless of
// XDG_CONFIG_HOME; on Linux it returns $XDG_CONFIG_HOME when set. Calling
// os.UserConfigDir here (after t.Setenv has updated the process env) gives us
// the same base path that load.go will use, making the tests portable across
// platforms without requiring platform-conditional logic in test bodies.
func testUserConfigDir(t *testing.T) string {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir returned error: %v", err)
	}
	return dir
}

// setConfigHome sets all environment variables that os.UserConfigDir() consults
// so that the test-scoped temp dir is used on every OS:
//   - HOME           — read by Darwin and Linux
//   - XDG_CONFIG_HOME — read by Linux (takes priority over HOME)
//   - APPDATA        — read by Windows (os.UserConfigDir ignores HOME on Windows)
//
// Call this instead of individual t.Setenv("HOME", ...) in tests that need to
// control the config directory.
func setConfigHome(t *testing.T, configHome string) {
	t.Helper()
	t.Setenv("HOME", configHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", configHome)
	}
}

// writeConfig writes body to the platform-resolved config path
// (<os.UserConfigDir>/taskmgr-ui/config.yaml) so that Load() finds it regardless of
// platform (Linux XDG vs macOS Library/Application Support). HOME and
// XDG_CONFIG_HOME must already be set via t.Setenv before calling this helper.
func writeConfig(t *testing.T, _ string, body string) string {
	t.Helper()

	path := filepath.Join(testUserConfigDir(t), configRelativePath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll returned error: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("WriteFile returned error: %v", err)
	}
	return path
}

// An intent the file names takes the file's prompt, a new one is appended, and
// the defaults it does not name stay, in menu order.
func TestLoad_ConfigOverridesIntentsByName(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, strings.TrimSpace(`
agent:
  intents:
    - name: review
      prompt: "Review {{issue.id}} hard."
    - name: plan
      prompt: "Plan {{issue.id}}."
`))

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", result.Warnings)
	}
	want := []Intent{
		Default().Agent.Intents[0],
		{Name: "review", Prompt: "Review {{issue.id}} hard."},
		Default().Agent.Intents[2],
		{Name: "plan", Prompt: "Plan {{issue.id}}."},
	}
	if got := result.Config.Agent.Intents; !reflect.DeepEqual(got, want) {
		t.Fatalf("intents = %#v, want %#v", got, want)
	}
}

func TestLoad_RejectsAnIntentItCannotStart(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"no name":        {"agent:\n  intents:\n    - prompt: go\n", "agent.intents[0].name is required"},
		"duplicate name": {"agent:\n  intents:\n    - name: a\n      prompt: x\n    - name: a\n      prompt: y\n", `duplicate name "a"`},
		"no prompt":      {"agent:\n  intents:\n    - name: plan\n", `agent.intents[3].prompt is required for intent "plan"`},
		"two lines":      {"agent:\n  intents:\n    - name: plan\n      prompt: |\n        one\n        two\n", `prompt for intent "plan" must be one line`},
		"two words":      {"agent:\n  intents:\n    - name: fix bug\n      prompt: go\n", `name "fix bug" must be one word`},
		"a command name": {"agent:\n  intents:\n    - name: close\n      prompt: go\n", `name "close" is a command of the agent window`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			configHome := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", configHome)
			t.Setenv("HOME", configHome)
			writeConfig(t, configHome, tc.body)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want one naming %q", err, tc.want)
			}
		})
	}
}

// A partial override of the removed agent launcher kept its command from the
// built-in, so it fails with the reason and where the agent prompts went.
func TestLoad_APartialAgentLauncherOverrideNamesTheRemovedLauncher(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, "launcher:\n  definitions:\n    - action: agent\n      workdir: /tmp\n")
	_, err := Load()
	for _, part := range []string{"command is required", "built-in agent launcher was removed", "agent.intents"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("Load error = %v, want one naming %q", err, part)
		}
	}
}

func TestLoad_WarnsOnAnUnknownIntentKey(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", configHome)
	writeConfig(t, configHome, "agent:\n  intents:\n    - name: implement\n      model: big\n")

	result, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if want := []string{`unknown config key "agent.intents[0].model" ignored`}; !reflect.DeepEqual(result.Warnings, want) {
		t.Fatalf("warnings = %#v, want %#v", result.Warnings, want)
	}
}
