package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
)

func configFile(t *testing.T, text string) (Services, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return Services{Config: config.Default(), ConfigPath: path}, path
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if string(got) != want {
		t.Errorf("config: got %q, want %q", got, want)
	}
}

// Another instance may have changed the value this one did not touch, so only
// the changed key is written.
func TestWriteUIConfigWritesOnlyTheChangedValue(t *testing.T) {
	t.Parallel()

	services, path := configFile(t, "ui:\n  glyphs: ascii\n")
	if err := services.WriteUIConfig("theme", "catppuccin-latte"); err != nil {
		t.Fatalf("WriteUIConfig: %v", err)
	}
	assertFile(t, path, "ui:\n  glyphs: ascii\n  theme: catppuccin-latte\n")
}

// The file can hold another value than the one in use, so the one in use is
// written too.
func TestWriteUIConfigWritesTheValueInUse(t *testing.T) {
	t.Parallel()

	services, path := configFile(t, "ui:\n  glyphs: ascii # mine\n")
	if err := services.WriteUIConfig("glyphs", services.Config.UI.Glyphs); err != nil {
		t.Fatalf("WriteUIConfig: %v", err)
	}
	assertFile(t, path, "ui:\n  glyphs: unicode # mine\n")
	if ui, err := services.ReadUIConfig(); err != nil || ui.Glyphs != "unicode" {
		t.Errorf("read back %+v, %v", ui, err)
	}
}

func TestWriteUIConfigChecksTheNames(t *testing.T) {
	t.Parallel()

	const before = "ui:\n  glyphs: ascii\n"
	services, path := configFile(t, before)
	for _, change := range [][2]string{{"theme", "solarized"}, {"glyphs", "emoji"}, {"show_mode_switcher_help", "false"}} {
		if err := services.WriteUIConfig(change[0], change[1]); err == nil {
			t.Errorf("%s = %s was accepted", change[0], change[1])
		}
	}
	assertFile(t, path, before)
}

func TestWriteUIConfigNeedsAConfigFile(t *testing.T) {
	t.Parallel()

	if err := (Services{}).WriteUIConfig("theme", "catppuccin-latte"); err == nil {
		t.Error("a change with no config path was accepted")
	}
}
