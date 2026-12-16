package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/hk9890/task-manager/sdk/tasks"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/logging"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/repofixture"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// --- resolveAndValidateCWD tests ---

func TestResolveAndValidateCWDAcceptsReadableDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	got, err := resolveAndValidateCWD(dir, "")
	if err != nil {
		t.Fatalf("expected no error for readable dir, got: %v", err)
	}
	if got != dir {
		t.Fatalf("expected %q, got %q", dir, got)
	}
}

func TestResolveAndValidateCWDRejectsNonExistentPath(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "does-not-exist")
	_, err := resolveAndValidateCWD(dir, "")
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected 'does not exist' error, got: %v", err)
	}
}

func TestResolveAndValidateCWDRejectsFile(t *testing.T) {
	t.Parallel()

	f := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err := resolveAndValidateCWD(f, "")
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("expected 'not a directory' error, got: %v", err)
	}
}

func TestResolveAndValidateCWDRejectsInaccessibleDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		// TODO: Windows ACLs do not honour Unix permission
		// bits set via os.Chmod(0o000), so locked dirs remain accessible.
		t.Skip("Unix permission bits have no effect on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root bypasses permission checks")
	}
	t.Parallel()

	parent := t.TempDir()
	locked := filepath.Join(parent, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	_, err := resolveAndValidateCWD(locked, "")
	if err == nil {
		t.Fatal("expected error for inaccessible directory, got nil")
	}
	if !strings.Contains(err.Error(), "not accessible") {
		t.Fatalf("expected 'not accessible' in error message, got: %v", err)
	}
}

// TestRunCWDInaccessibleExitsWithCode1 verifies the full run() path returns exit
// code 1 with a clear message when --cwd points to an unreadable directory.
func TestRunCWDInaccessibleExitsWithCode1(t *testing.T) {
	if runtime.GOOS == "windows" {
		// TODO: Windows ACLs do not honour Unix permission
		// bits set via os.Chmod(0o000), so locked dirs remain accessible.
		t.Skip("Unix permission bits have no effect on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root bypasses permission checks")
	}
	t.Parallel()

	parent := t.TempDir()
	locked := filepath.Join(parent, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	var stderr bytes.Buffer
	code := run(
		[]string{"--cwd", locked},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) { panic("should not reach load") },
		func(config.Model, startupOptions) error { panic("should not reach start") },
	)

	if code != 1 {
		t.Fatalf("expected exit code 1, got %d", code)
	}
	msg := stderr.String()
	if !strings.Contains(msg, "failed to resolve --cwd") {
		t.Fatalf("expected 'failed to resolve --cwd' in stderr, got: %q", msg)
	}
}

// TestRunDebugWithHelpExitsZeroNoDebugLines asserts that --debug is silently
// dropped in the non-interactive --help path: exit code is 0 and no
// [taskmgr-ui-debug] lines appear on stderr.  This encodes the decided contract:
// the debug flag is not honoured before the logger is initialised, so
// non-interactive flag paths (--help, --version) never emit debug output.
func TestRunDebugWithHelpExitsZeroNoDebugLines(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	code := run(
		[]string{"--debug", "--help"},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) { panic("should not reach load") },
		func(config.Model, startupOptions) error { panic("should not reach start") },
	)

	if code != 0 {
		t.Fatalf("expected exit code 0 for --debug --help, got %d (stderr: %q)", code, stderr.String())
	}
	for _, line := range strings.Split(stderr.String(), "\n") {
		if strings.Contains(line, "[taskmgr-ui-debug]") {
			t.Fatalf("unexpected [taskmgr-ui-debug] line on stderr for --debug --help: %q", line)
		}
	}
}

// TestResolveAndValidateCWDRejectsExecuteOnlyDir covers the EACCES path
// triggered by os.Open when the directory has execute permission but no read
// permission (mode 0o111).  This is distinct from the 0o000 case: os.Stat
// succeeds (directory exists and is a dir), but the Open probe returns EACCES.
// On Windows, Unix permission bits have no effect so this scenario cannot be
// reproduced with os.Chmod.
func TestResolveAndValidateCWDRejectsExecuteOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		// TODO: find a Windows-native way to test inaccessible-directory rejection.
		t.Skip("Unix execute-only permission bits have no effect on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root bypasses permission checks")
	}
	t.Parallel()

	parent := t.TempDir()
	execOnly := filepath.Join(parent, "exec-only")
	if err := os.Mkdir(execOnly, 0o111); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(execOnly, 0o755) })

	_, err := resolveAndValidateCWD(execOnly, "")
	if err == nil {
		t.Fatal("expected error for execute-only directory (EACCES on open), got nil")
	}
	if !strings.Contains(err.Error(), "not accessible") {
		t.Fatalf("expected 'not accessible' in error message, got: %v", err)
	}
}

// TestRunCWDExecuteOnlyExitsWithCode1 verifies the full run() path returns exit
// code 1 with a clear message when --cwd points to an execute-only directory
// (mode 0o111).  This exercises the EACCES path through the os.Open probe in
// resolveAndValidateCWD where os.Stat succeeds but Open fails.
// On Windows, Unix permission bits (os.Chmod) have no effect, so execute-only
// directories are fully accessible and this scenario cannot be reproduced.
func TestRunCWDExecuteOnlyExitsWithCode1(t *testing.T) {
	if runtime.GOOS == "windows" {
		// TODO: find a Windows-native way to test inaccessible-directory rejection.
		t.Skip("Unix execute-only permission bits have no effect on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root bypasses permission checks")
	}
	t.Parallel()

	parent := t.TempDir()
	execOnly := filepath.Join(parent, "exec-only")
	if err := os.Mkdir(execOnly, 0o111); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(execOnly, 0o755) })

	var stderr bytes.Buffer
	code := run(
		[]string{"--cwd", execOnly},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) { panic("should not reach load") },
		func(config.Model, startupOptions) error { panic("should not reach start") },
	)

	if code != 1 {
		t.Fatalf("expected exit code 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "failed to resolve --cwd") {
		t.Fatalf("expected 'failed to resolve --cwd' in stderr, got: %q", stderr.String())
	}
}

// --- runWithLogger plumbing (no-op newLogger stub) ---

func noopLogger(logging.Options) *logging.Manager { return nil }

// restoreStyles is for a test whose run gets past config validation: run then
// applies the configured theme and glyph set, which are package variables of
// internal/ui/styles. Such a test is not parallel, and puts back what that
// package starts on.
func restoreStyles(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		if err := styles.Apply("catppuccin-mocha", "unicode", colorprofile.TrueColor); err != nil {
			t.Fatalf("restore the initial styles: %v", err)
		}
	})
}

// --- stderr suppression around interactive runtime ---

// TestStartInteractiveSuppressesStderrDuringRun verifies that startInteractive
// calls SetStderrSuppressed(true) before starting the interactive program and
// SetStderrSuppressed(false) after it returns. This is the integration-level
// guard for the alt-screen corruption bug (alt-screen suppression root cause 2).
//
// The test uses a probe-logger seam: a *logging.Manager constructed against a
// bytes.Buffer stderr, and a stubbed "start" function that fires a slog.Warn
// via the manager's logger and records whether stderr was clear at that point.
func TestStartInteractiveSuppressesStderrDuringRun(t *testing.T) {
	restoreStyles(t)

	stateDir := t.TempDir()
	var stderr bytes.Buffer

	logMgr := logging.New(logging.Options{
		StateDir:     stateDir,
		Stderr:       &stderr,
		SessionID:    "integ-supp-test",
		ProjectRoot:  t.TempDir(),
		BuildVersion: "dev",
	})
	t.Cleanup(func() { _ = logMgr.Close() })

	var stderrDuringRun string
	var stderrAfterRun string

	stubStart := func(cfg config.Model, opts startupOptions) error {
		// This simulates the interactive window: fire a warn and capture stderr.
		stderr.Reset()
		opts.logManager.Logger().Warn("runtime-warn-during-interactive")
		stderrDuringRun = stderr.String()
		return nil
	}

	// Wire runWithLogger with a newLogger that returns our probe manager.
	var stderr2 bytes.Buffer
	code := runWithLogger(
		[]string{"--cwd", t.TempDir()},
		&bytes.Buffer{},
		&stderr2,
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: config.Default(), Path: "(none)"}, nil
		},
		stubStart,
		func(logging.Options) *logging.Manager { return logMgr },
	)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr2: %q)", code, stderr2.String())
	}

	// During interactive run, warn must NOT appear on stderr.
	if strings.Contains(stderrDuringRun, "runtime-warn-during-interactive") {
		t.Fatalf("regression: warn reached stderr during interactive window — alt-screen would be corrupted; stderr during run: %q", stderrDuringRun)
	}

	// After run, suppression must be lifted — a new warn must reach stderr.
	stderr.Reset()
	logMgr.Logger().Warn("post-run-warn")
	stderrAfterRun = stderr.String()
	if !strings.Contains(stderrAfterRun, "warn: post-run-warn") {
		t.Fatalf("expected warn to reach stderr after interactive run exits, got %q", stderrAfterRun)
	}
}

// TestStartInteractiveNoLogManagerDoesNotPanic verifies that startInteractive
// works correctly when logManager is nil (no logger configured), which is a
// supported path via the noopLogger stub.
func TestStartInteractiveNoLogManagerDoesNotPanic(t *testing.T) {
	restoreStyles(t)

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("startInteractive panicked with nil logManager: %v", r)
		}
	}()

	stubStart := func(cfg config.Model, opts startupOptions) error {
		// logManager is nil — SetStderrSuppressed must not be called on nil.
		if opts.logManager != nil {
			t.Fatal("expected nil logManager in this test path")
		}
		return nil
	}

	code := runWithLogger(
		[]string{"--cwd", t.TempDir()},
		&bytes.Buffer{},
		&bytes.Buffer{},
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: config.Default(), Path: "(none)"}, nil
		},
		stubStart,
		noopLogger,
	)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
}

// --- --repo / --repo-file flag tests ---

// TestParseCLIRepoFlags exercises flag parsing and validation for --repo and
// --repo-file. parseCLI is the correct test seam: it takes []string and returns
// (cliOptions, exitCode, ok), so table-driven tests can be written directly
// without spawning a subprocess or wiring a full run().
func TestParseCLIRepoFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		args           []string
		wantOK         bool
		wantCode       int
		wantRepo       string
		wantFile       string
		wantStoreName  string
		wantLink       string
		stderrContains []string
	}{
		{
			name:     "defaults: repo=taskmgr, repoFile empty",
			args:     []string{},
			wantOK:   true,
			wantRepo: "taskmgr",
			wantFile: "",
		},
		{
			name:          "--store-name is accepted in taskmgr mode",
			args:          []string{"--store-name", "acme"},
			wantOK:        true,
			wantRepo:      "taskmgr",
			wantStoreName: "acme",
		},
		{
			name:          "--store-name is trimmed",
			args:          []string{"--store-name", "  acme  "},
			wantOK:        true,
			wantRepo:      "taskmgr",
			wantStoreName: "acme",
		},
		{
			name:           "--store-name with --repo memory errors exit 2",
			args:           []string{"--repo", "memory", "--repo-file", "x.jsonl", "--store-name", "acme"},
			wantOK:         false,
			wantCode:       2,
			stderrContains: []string{"--store-name", "memory"},
		},
		{
			name:     "--repo memory with --repo-file is valid",
			args:     []string{"--repo", "memory", "--repo-file", "x.jsonl"},
			wantOK:   true,
			wantRepo: "memory",
			wantFile: "x.jsonl",
		},
		{
			name:           "--repo memory without --repo-file errors exit 2",
			args:           []string{"--repo", "memory"},
			wantOK:         false,
			wantCode:       2,
			stderrContains: []string{"memory", "--repo-file"},
		},
		{
			name:           "--repo bogus errors exit 2",
			args:           []string{"--repo", "bogus"},
			wantOK:         false,
			wantCode:       2,
			stderrContains: []string{"taskmgr or memory", "bogus"},
		},
		{
			name:     "--repo-file alone (taskmgr mode default) is accepted",
			args:     []string{"--repo-file", "data.jsonl"},
			wantOK:   true,
			wantRepo: "taskmgr",
			wantFile: "data.jsonl",
		},
		{
			name:           "unknown flag errors exit 2",
			args:           []string{"--nope"},
			wantOK:         false,
			wantCode:       2,
			stderrContains: []string{"nope"},
		},
		{
			name:     "one positional argument is the link",
			args:     []string{"taskmgr://acme/issue/acme-4x2kd4"},
			wantOK:   true,
			wantRepo: "taskmgr",
			wantLink: "taskmgr://acme/issue/acme-4x2kd4",
		},
		{
			name:           "a second positional argument errors exit 2",
			args:           []string{"taskmgr://acme/issue/acme-4x2kd4", "extra-arg"},
			wantOK:         false,
			wantCode:       2,
			stderrContains: []string{"unexpected arguments", "extra-arg"},
		},
		{
			name:     "a flag after the link is parsed",
			args:     []string{"taskmgr://acme/issue/acme-4x2kd4", "--store-name", "", "--repo", "taskmgr"},
			wantOK:   true,
			wantRepo: "taskmgr",
			wantLink: "taskmgr://acme/issue/acme-4x2kd4",
		},
		{
			name:           "a link with --store-name errors exit 2",
			args:           []string{"taskmgr://acme/issue/acme-4x2kd4", "--store-name", "acme"},
			wantOK:         false,
			wantCode:       2,
			stderrContains: []string{"a link names its store"},
		},
		{
			name:           "a link with --repo=memory errors exit 2",
			args:           []string{"--repo", "memory", "--repo-file", "x.jsonl", "taskmgr://acme/issue/acme-4x2kd4"},
			wantOK:         false,
			wantCode:       2,
			stderrContains: []string{"a link names its store"},
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stderr bytes.Buffer
			opts, code, ok := parseCLI(tc.args, &stderr)

			if ok != tc.wantOK {
				t.Fatalf("ok: got %v, want %v (stderr=%q)", ok, tc.wantOK, stderr.String())
			}
			if !tc.wantOK {
				if code != tc.wantCode {
					t.Fatalf("exit code: got %d, want %d", code, tc.wantCode)
				}
				for _, want := range tc.stderrContains {
					if !strings.Contains(stderr.String(), want) {
						t.Errorf("stderr: want %q in %q", want, stderr.String())
					}
				}
				return
			}

			if opts.repo != tc.wantRepo {
				t.Errorf("opts.repo: got %q, want %q", opts.repo, tc.wantRepo)
			}
			if opts.repoFile != tc.wantFile {
				t.Errorf("opts.repoFile: got %q, want %q", opts.repoFile, tc.wantFile)
			}
			if opts.storeName != tc.wantStoreName {
				t.Errorf("opts.storeName: got %q, want %q", opts.storeName, tc.wantStoreName)
			}
			if opts.link != tc.wantLink {
				t.Errorf("opts.link: got %q, want %q", opts.link, tc.wantLink)
			}
		})
	}
}

// The link reaches the start: run hands it to startInteractive, which opens
// the store it names rather than the working directory's.
func TestRunPassesTheLinkToTheStart(t *testing.T) {
	restoreStyles(t)

	var seen startupOptions
	code := runWithLogger(
		[]string{"--cwd", t.TempDir(), "taskmgr://acme/issue/acme-4x2kd4"},
		&bytes.Buffer{},
		&bytes.Buffer{},
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: config.Default(), Path: "(none)"}, nil
		},
		func(_ config.Model, opts startupOptions) error {
			seen = opts
			return nil
		},
		noopLogger,
	)
	if code != 0 {
		t.Fatalf("exit code: got %d, want 0", code)
	}
	if seen.link != "taskmgr://acme/issue/acme-4x2kd4" {
		t.Errorf("startupOptions.link: got %q, want the link", seen.link)
	}
}

// TestRunRepoMemoryLoadsFromFile exercises the full run() path with --repo=memory
// and a valid fixture file produced by repofixture.Save, using a stub start that
// asserts the startupOptions have the correct repoFlag and repoFile set.
func TestRunRepoMemoryLoadsFromFile(t *testing.T) {
	restoreStyles(t)

	// Build a tiny in-memory repo and save it to a temp file.
	r := memory.New()
	r.Seed(memory.Issue{
		ID:     "fixture-1",
		Title:  "Fixture issue",
		Status: "open",
		Type:   "task",
	})

	dir := t.TempDir()
	repoFile := filepath.Join(dir, "repo.jsonl")
	if err := repofixture.Save(r, repoFile); err != nil {
		t.Fatalf("repofixture.Save: %v", err)
	}

	var seenOpts startupOptions
	started := false

	var stderr bytes.Buffer
	code := runWithLogger(
		[]string{"--repo", "memory", "--repo-file", repoFile, "--cwd", t.TempDir()},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: config.Default(), Path: "(none)"}, nil
		},
		func(cfg config.Model, opts startupOptions) error {
			started = true
			seenOpts = opts
			return nil
		},
		noopLogger,
	)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", code, stderr.String())
	}
	if !started {
		t.Fatal("expected start to be called")
	}
	if seenOpts.repoFlag != "memory" {
		t.Errorf("repoFlag: got %q, want %q", seenOpts.repoFlag, "memory")
	}
	if seenOpts.repoFile != repoFile {
		t.Errorf("repoFile: got %q, want %q", seenOpts.repoFile, repoFile)
	}
}

// TestRunPassesStoreNameToStartup pins the wiring between the --store-name flag
// and the startup options buildRepository resolves from.
func TestRunPassesStoreNameToStartup(t *testing.T) {
	restoreStyles(t)

	var seenOpts startupOptions
	var stderr bytes.Buffer
	code := runWithLogger(
		[]string{"--store-name", "acme", "--cwd", t.TempDir()},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: config.Default(), Path: "(none)"}, nil
		},
		func(cfg config.Model, opts startupOptions) error {
			seenOpts = opts
			return nil
		},
		noopLogger,
	)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", code, stderr.String())
	}
	if seenOpts.storeName != "acme" {
		t.Errorf("storeName: got %q, want %q", seenOpts.storeName, "acme")
	}
}

// TestRunPassesTheResolvedConfigPathToStartup pins the wiring between the
// config file the loader resolved and the file the configuration screen
// writes a change to.
func TestRunPassesTheResolvedConfigPathToStartup(t *testing.T) {
	restoreStyles(t)

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	var seenOpts startupOptions
	var stderr bytes.Buffer
	code := runWithLogger(
		[]string{"--cwd", t.TempDir()},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: config.Default(), Path: configPath}, nil
		},
		func(cfg config.Model, opts startupOptions) error {
			seenOpts = opts
			return nil
		},
		noopLogger,
	)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", code, stderr.String())
	}
	if seenOpts.configPath != configPath {
		t.Errorf("configPath: got %q, want %q", seenOpts.configPath, configPath)
	}
}

// TestRunPassesTheTerminalColourProfileToStartup pins the wiring between the
// read of the terminal's colour profile and the profile the configuration
// screen applies a theme on. The environment makes the test's output a
// 256-colour terminal. Not parallel: it sets the environment.
func TestRunPassesTheTerminalColourProfileToStartup(t *testing.T) {
	restoreStyles(t)
	t.Setenv("TTY_FORCE", "1")
	t.Setenv("TERM", "xterm-256color")
	for _, name := range []string{"COLORTERM", "NO_COLOR", "CLICOLOR_FORCE", "TMUX", "WT_SESSION", "GOOGLE_CLOUD_SHELL"} {
		t.Setenv(name, "")
	}

	var seenOpts startupOptions
	var stderr bytes.Buffer
	code := runWithLogger(
		[]string{"--cwd", t.TempDir()},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: config.Default(), Path: "(none)"}, nil
		},
		func(cfg config.Model, opts startupOptions) error {
			seenOpts = opts
			return nil
		},
		noopLogger,
	)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", code, stderr.String())
	}
	if seenOpts.colorProfile != colorprofile.ANSI256 {
		t.Errorf("colorProfile: got %v, want %v", seenOpts.colorProfile, colorprofile.ANSI256)
	}
}

// TestRunRepoMemoryWithoutFileExitsCode2 verifies that --repo=memory without
// --repo-file exits with code 2 and a clear message.
func TestRunRepoMemoryWithoutFileExitsCode2(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	code := run(
		[]string{"--repo", "memory"},
		&bytes.Buffer{},
		&stderr,
		func(config.LoadOptions) (config.Result, error) { panic("should not reach load") },
		func(config.Model, startupOptions) error { panic("should not reach start") },
	)

	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	msg := stderr.String()
	if !strings.Contains(msg, "memory") || !strings.Contains(msg, "--repo-file") {
		t.Fatalf("expected error message referencing 'memory' and '--repo-file', got: %q", msg)
	}
}

// TestResolveAuthor covers the author-attribution precedence that stamps the
// creator on every issue created through the taskmgr backend: $USER wins, then
// $USERNAME, with whitespace trimmed and a stable fallback when both are empty.
func TestResolveAuthor(t *testing.T) {
	tests := []struct {
		name     string
		user     string
		username string
		want     string
	}{
		{"USER set wins", "ada", "winhost", "ada"},
		{"USER empty falls to USERNAME", "", "winhost", "winhost"},
		{"USER whitespace falls to USERNAME", "   ", "winhost", "winhost"},
		{"USER trimmed", "  ada  ", "", "ada"},
		{"both empty -> default", "", "", "taskmgr-ui"},
		{"both whitespace -> default", "  ", "  ", "taskmgr-ui"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("USER", tc.user)
			t.Setenv("USERNAME", tc.username)
			if got := resolveAuthor(); got != tc.want {
				t.Errorf("resolveAuthor() = %q, want %q", got, tc.want)
			}
		})
	}
}

// --- store resolution tests ---
//
// These cover buildRepository's taskmgr path, which must reach a store the way
// the taskmgr CLI does: a local .tasks by walk-up first, then the central
// registry. They also pin the project root it hands to the launcher service —
// the store's project path, not the working directory.

// isolateCentralHome points central-store resolution at a scratch home so a test
// never reads or writes the developer's real ~/.taskmgr registry. It also clears
// TASKMGR_DIR, which tasks.Resolve refuses to run under and which a developer
// shell may have exported.
func isolateCentralHome(t *testing.T) {
	t.Helper()
	t.Setenv("TASKMGR_HOME", filepath.Join(t.TempDir(), "taskmgr-home"))
	t.Setenv("TASKMGR_DIR", "")
}

// canonicalPath mirrors the symlink resolution the SDK applies to a registry
// project path before reporting it, so expectations hold where the temp
// directory is itself a symlink (macOS /var -> /private/var). It applies to the
// central paths only: a local walk-up reports the path it was handed, unresolved.
func canonicalPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path
	}
	return resolved
}

// seedIssue creates one issue in the store so a test can prove the repository
// reads through to the store that was actually resolved.
func seedIssue(t *testing.T, store *tasks.Store, title string) string {
	t.Helper()
	res, err := store.Create(tasks.CreateInput{Title: title, Type: "task"})
	if err != nil {
		t.Fatalf("store.Create: %v", err)
	}
	return res.Issue.ID
}

// assertReadsIssue asserts the repository serves the seeded issue, which no
// other store in the test can supply.
func assertReadsIssue(t *testing.T, repo repository.Repository, id, wantTitle string) {
	t.Helper()
	detail, err := repo.Issue(context.Background(), id)
	if err != nil {
		t.Fatalf("repo.Issue(%q): %v", id, err)
	}
	if detail.Summary.Title != wantTitle {
		t.Errorf("issue title: got %q, want %q", detail.Summary.Title, wantTitle)
	}
}

func TestBuildRepositoryResolvesLocalStoreFromSubdirectory(t *testing.T) {
	isolateCentralHome(t)

	project := t.TempDir()
	store, err := tasks.Init(project, "loc")
	if err != nil {
		t.Fatalf("tasks.Init: %v", err)
	}
	id := seedIssue(t, store, "local store issue")

	sub := filepath.Join(project, "internal", "app")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	selected, err := buildRepository(startupOptions{repoFlag: "taskmgr", projectRoot: sub})
	if err != nil {
		t.Fatalf("buildRepository: %v", err)
	}
	assertReadsIssue(t, selected.repo, id, "local store issue")

	// The walk-up root, not the directory the app was started from: launcher
	// templates interpolate this as {{project.root}}. Compared unresolved — a
	// local walk-up reports the path it walked, so on macOS this stays under
	// /var rather than becoming /private/var.
	if selected.projectRoot != project {
		t.Errorf("projectRoot: got %q, want %q", selected.projectRoot, project)
	}
}

func TestBuildRepositoryResolvesCentralStore(t *testing.T) {
	isolateCentralHome(t)

	project := t.TempDir()
	store, err := tasks.InitCentral(project, "central-fixture", "cen")
	if err != nil {
		t.Fatalf("tasks.InitCentral: %v", err)
	}
	id := seedIssue(t, store, "central store issue")

	// The regression this guards: the project has no .tasks directory at all,
	// which is exactly the state `taskmgr store move --central` leaves behind.
	if _, err := os.Stat(filepath.Join(project, ".tasks")); !os.IsNotExist(err) {
		t.Fatalf("central fixture unexpectedly has a local .tasks (stat err=%v)", err)
	}

	selected, err := buildRepository(startupOptions{repoFlag: "taskmgr", projectRoot: project})
	if err != nil {
		t.Fatalf("buildRepository: %v", err)
	}
	assertReadsIssue(t, selected.repo, id, "central store issue")

	if want := canonicalPath(t, project); selected.projectRoot != want {
		t.Errorf("projectRoot: got %q, want %q", selected.projectRoot, want)
	}

	// Writes must land in the central store too, and must not materialize a
	// second, local store beside the project.
	created, err := selected.repo.CreateIssue(context.Background(), domain.CreateIssueInput{
		Title: "written to the central store",
		Type:  "task",
	})
	if err != nil {
		t.Fatalf("repo.CreateIssue: %v", err)
	}
	if _, err := store.Detail(created.IssueID); err != nil {
		t.Errorf("issue %q not readable from the central store: %v", created.IssueID, err)
	}
	if _, err := os.Stat(filepath.Join(project, ".tasks")); !os.IsNotExist(err) {
		t.Errorf("a write created a local .tasks beside the project (stat err=%v)", err)
	}
}

func TestBuildRepositoryStoreNameOpensRegisteredStoreFromUnrelatedDirectory(t *testing.T) {
	isolateCentralHome(t)

	project := t.TempDir()
	store, err := tasks.InitCentral(project, "named-fixture", "nam")
	if err != nil {
		t.Fatalf("tasks.InitCentral: %v", err)
	}
	id := seedIssue(t, store, "named store issue")

	selected, err := buildRepository(startupOptions{
		repoFlag:    "taskmgr",
		projectRoot: t.TempDir(), // unrelated to the registered project
		storeName:   "named-fixture",
	})
	if err != nil {
		t.Fatalf("buildRepository: %v", err)
	}
	assertReadsIssue(t, selected.repo, id, "named store issue")

	// The override wins over the working directory, and the project root follows
	// the store rather than the directory the app was started from.
	if want := canonicalPath(t, project); selected.projectRoot != want {
		t.Errorf("projectRoot: got %q, want %q", selected.projectRoot, want)
	}
}

func TestBuildRepositoryWarnsWhenProjectPathIsGone(t *testing.T) {
	isolateCentralHome(t)

	project := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if _, err := tasks.InitCentral(project, "orphan-fixture", "orp"); err != nil {
		t.Fatalf("tasks.InitCentral: %v", err)
	}
	// Capture the registered form while the directory still exists: the registry
	// stores the symlink-resolved path, and once the directory is gone neither
	// the SDK nor this test can recover that form from the raw one.
	registered := canonicalPath(t, project)

	// The project moves or is deleted; the registry entry survives it.
	if err := os.RemoveAll(project); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}

	var stderr bytes.Buffer
	manager := logging.New(logging.Options{Stderr: &stderr, StateDir: t.TempDir()})
	t.Cleanup(func() { _ = manager.Close() })

	selected, err := buildRepository(startupOptions{
		repoFlag:    "taskmgr",
		projectRoot: t.TempDir(),
		storeName:   "orphan-fixture",
		logManager:  manager,
	})
	if err != nil {
		t.Fatalf("buildRepository: %v", err)
	}
	if selected.repo == nil {
		t.Fatal("expected the store to open despite the missing project path")
	}
	// No silent substitution: launchers are told the registered path, and the
	// warning is what explains the failure they will hit.
	if selected.projectRoot != registered {
		t.Errorf("projectRoot: got %q, want the registered project path %q", selected.projectRoot, registered)
	}
	if !strings.Contains(stderr.String(), "project path is not accessible") {
		t.Errorf("expected a startup warning naming the inaccessible project path, got: %q", stderr.String())
	}
}

func TestBuildRepositoryUnknownStoreNameFails(t *testing.T) {
	isolateCentralHome(t)

	_, err := buildRepository(startupOptions{
		repoFlag:    "taskmgr",
		projectRoot: t.TempDir(),
		storeName:   "not-registered",
	})
	if err == nil {
		t.Fatal("expected an error for an unregistered store name")
	}
	if !strings.Contains(err.Error(), "not-registered") {
		t.Errorf("error should name the store, got: %v", err)
	}
}

func TestBuildRepositoryNoStoreAnywhereFails(t *testing.T) {
	isolateCentralHome(t)

	dir := t.TempDir()
	_, err := buildRepository(startupOptions{repoFlag: "taskmgr", projectRoot: dir})
	if err == nil {
		t.Fatal("expected an error when neither a local nor a central store resolves")
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("error should name the working directory, got: %v", err)
	}
}

func TestBuildRepositoryMemoryKeepsWorkingDirectoryAsProjectRoot(t *testing.T) {
	t.Parallel()

	r := memory.New()
	r.Seed(memory.Issue{ID: "fixture-1", Title: "Fixture issue", Status: "open", Type: "task"})

	dir := t.TempDir()
	repoFile := filepath.Join(dir, "repo.jsonl")
	if err := repofixture.Save(r, repoFile); err != nil {
		t.Fatalf("repofixture.Save: %v", err)
	}

	selected, err := buildRepository(startupOptions{
		repoFlag:    "memory",
		repoFile:    repoFile,
		projectRoot: dir,
	})
	if err != nil {
		t.Fatalf("buildRepository: %v", err)
	}
	if selected.projectRoot != dir {
		t.Errorf("projectRoot: got %q, want %q", selected.projectRoot, dir)
	}
	// A JSONL fixture is not a registry store, so the picker marks no row.
	if selected.storePath != "" {
		t.Errorf("storePath: got %q, want empty for the memory backend", selected.storePath)
	}
}

// TestRun_CheckConfigRejectsUnsafeLauncherDefinition pins that --check-config
// runs the launcher validation an interactive start runs. It used to print
// "config OK" for a definition that interpolates an issue field into an
// argument that is re-parsed as a shell command line.
func TestRun_CheckConfigRejectsUnsafeLauncherDefinition(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.Launcher.Definitions = append(cfg.Launcher.Definitions, config.LauncherDefinition{
		Action:  "tmux-note",
		Command: "tmux",
		Args:    []string{"new-window", "issue {{issue.title}}"},
	})

	var stdout, stderr bytes.Buffer
	code := runWithLogger([]string{"--check-config"}, &stdout, &stderr,
		func(opts config.LoadOptions) (config.Result, error) {
			return config.Result{Config: cfg, Path: "/tmp/config.yaml"}, nil
		},
		func(cfg config.Model, opts startupOptions) error {
			t.Error("interactive start must not run for --check-config")
			return nil
		},
		func(opts logging.Options) *logging.Manager { return nil },
	)

	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "config OK") {
		t.Fatalf("--check-config reported success for an unsafe launcher definition: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "invalid launcher configuration") {
		t.Fatalf("stderr does not name the launcher failure: %q", stderr.String())
	}
}

// TestRun_RejectsUnknownThemeAndGlyphSet pins that a theme or a glyph set name
// that does not resolve exits 1 with the valid names, on every path that
// loads the config: --check-config must reach the verdict a start reaches.
func TestRun_RejectsUnknownThemeAndGlyphSet(t *testing.T) {
	restoreStyles(t)

	unknownTheme := config.Default()
	unknownTheme.UI.Theme = "solarized"
	unknownGlyphs := config.Default()
	unknownGlyphs.UI.Glyphs = "emoji"

	cases := []struct {
		name string
		cfg  config.Model
		want []string
	}{
		{name: "theme", cfg: unknownTheme, want: []string{`unknown theme "solarized"`, "catppuccin-latte", "catppuccin-mocha"}},
		{name: "glyph set", cfg: unknownGlyphs, want: []string{`unknown glyph set "emoji"`, "ascii", "nerd", "unicode"}},
	}
	for _, tc := range cases {
		for _, args := range [][]string{{"--check-config"}, {"--print-config"}, {"--cwd", t.TempDir()}} {
			var stdout, stderr bytes.Buffer
			code := runWithLogger(args, &stdout, &stderr,
				func(config.LoadOptions) (config.Result, error) {
					return config.Result{Config: tc.cfg, Path: "/tmp/config.yaml"}, nil
				},
				func(config.Model, startupOptions) error {
					t.Errorf("%s, %v: the interactive start ran despite the unknown name", tc.name, args)
					return nil
				},
				noopLogger,
			)

			if code != 1 {
				t.Errorf("%s, %v: exit code = %d, want 1 (stdout=%q stderr=%q)", tc.name, args, code, stdout.String(), stderr.String())
			}
			if stdout.Len() != 0 {
				t.Errorf("%s, %v: expected nothing on stdout, got %q", tc.name, args, stdout.String())
			}
			for _, want := range append([]string{"invalid ui configuration"}, tc.want...) {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("%s, %v: stderr does not name %q: %q", tc.name, args, want, stderr.String())
				}
			}
		}
	}
}

// TestRun_AppliesTheConfiguredThemeAndGlyphSet pins the wiring between the
// config and what every surface draws with.
func TestRun_AppliesTheConfiguredThemeAndGlyphSet(t *testing.T) {
	restoreStyles(t)

	cfg := config.Default()
	cfg.UI.Theme = "catppuccin-latte"
	cfg.UI.Glyphs = "ascii"

	var stderr bytes.Buffer
	code := runWithLogger([]string{"--cwd", t.TempDir()}, &bytes.Buffer{}, &stderr,
		func(config.LoadOptions) (config.Result, error) {
			return config.Result{Config: cfg, Path: "(none)"}, nil
		},
		func(config.Model, startupOptions) error {
			if styles.Dark() || styles.Glyphs.Cursor != ">" {
				t.Errorf("the start ran before the styles were applied: dark=%v cursor=%q", styles.Dark(), styles.Glyphs.Cursor)
			}
			return nil
		},
		noopLogger,
	)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
	}
}

// TestRun_CheckConfigWarnsAboutUnlaunchableAction covers a definition that is
// safe but that no keybinding can start.
func TestRun_CheckConfigWarnsAboutUnlaunchableAction(t *testing.T) {
	restoreStyles(t)

	cfg := config.Default()
	cfg.Launcher.Definitions = append(cfg.Launcher.Definitions, config.LauncherDefinition{
		Action:  "tmux-note",
		Command: "tmux",
		Args:    []string{"new-window", "-n", "issues"},
	})

	var stdout, stderr bytes.Buffer
	code := runWithLogger([]string{"--check-config"}, &stdout, &stderr,
		func(opts config.LoadOptions) (config.Result, error) {
			return config.Result{Config: cfg, Path: "/tmp/config.yaml"}, nil
		},
		func(cfg config.Model, opts startupOptions) error { return nil },
		func(opts logging.Options) *logging.Manager { return nil },
	)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "tmux-note") || !strings.Contains(stderr.String(), "cannot be launched") {
		t.Fatalf("stderr does not warn about the unlaunchable action: %q", stderr.String())
	}
}
