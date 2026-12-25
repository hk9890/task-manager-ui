package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
)

// Another instance may have changed the value this one did not touch, so only
// the changed key is written.
func TestWriteUIConfigWritesOnlyTheChangedValue(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("ui:\n  glyphs: ascii\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	services := Services{Config: config.Default(), ConfigPath: path}
	if err := services.WriteUIConfig("catppuccin-latte", services.Config.UI.Glyphs); err != nil {
		t.Fatalf("WriteUIConfig: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if want := "ui:\n  glyphs: ascii\n  theme: catppuccin-latte\n"; string(got) != want {
		t.Errorf("config: got %q, want %q", got, want)
	}
}

func TestWriteUIConfigNeedsAConfigFile(t *testing.T) {
	t.Parallel()

	if err := (Services{}).WriteUIConfig("catppuccin-latte", "ascii"); err == nil {
		t.Error("a change with no config path was accepted")
	}
}
