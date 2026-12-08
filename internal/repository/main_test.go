package repository_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain pins the SDK's per-user config at a scratch home for the whole
// package, for the reason given on the same hook in
// internal/repository/taskmgr: the conformance suite opens real stores under
// t.TempDir(), and the SDK applies the developer's own ~/.taskmgr config to
// each one.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "taskmgr-home")
	if err != nil {
		panic("create scratch TASKMGR_HOME: " + err.Error())
	}

	if err := os.Setenv("TASKMGR_HOME", filepath.Join(home, "taskmgr-home")); err != nil {
		panic("set TASKMGR_HOME: " + err.Error())
	}
	if err := os.Setenv("TASKMGR_DIR", ""); err != nil {
		panic("clear TASKMGR_DIR: " + err.Error())
	}

	code := m.Run()
	if err := os.RemoveAll(home); err != nil {
		fmt.Fprintln(os.Stderr, "remove scratch TASKMGR_HOME:", err)
	}
	os.Exit(code)
}
