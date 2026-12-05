package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

const defaultWidth = 80
const defaultHeight = 24

// NewTestModel creates a Bubble Tea test program with deterministic terminal size.
func NewTestModel(tb testing.TB, model tea.Model) *teatest.TestModel {
	tb.Helper()

	return NewTestModelWithSize(tb, model, defaultWidth, defaultHeight)
}

// NewTestModelWithSize creates a Bubble Tea test program at an explicit size.
func NewTestModelWithSize(tb testing.TB, model tea.Model, width, height int) *teatest.TestModel {
	tb.Helper()

	if width <= 0 {
		width = defaultWidth
	}
	if height <= 0 {
		height = defaultHeight
	}

	// No environment, so the program detects no colour whoever runs the suite.
	return teatest.NewTestModel(tb, model,
		teatest.WithInitialTermSize(width, height),
		teatest.WithProgramOptions(tea.WithEnvironment([]string{})))
}

// ReadGolden returns testdata golden bytes for the given package-local test.
func ReadGolden(tb testing.TB, name string) []byte {
	tb.Helper()

	path := filepath.Join("testdata", name)
	bts, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("failed to read golden file %q: %v", path, err)
	}

	return bts
}

// downsampleToTestProfile returns rendered output as the active test colour
// profile shows it (Downsample).
func downsampleToTestProfile(output []byte) []byte {
	return []byte(Downsample(string(output)))
}

// View returns what m draws, as a terminal of the test's colour profile shows
// it.
func View(m tea.Model) string {
	return Downsample(m.View().Content)
}

// updateGolden writes got to testdata/name when TASKMGR_UI_UPDATE_GOLDEN=1.
//
// Every assertion below regenerates through this with exactly the bytes it
// then compares — that equality is the point. Three packages once carried
// their own regeneration wrappers writing three different byte streams
// (normalized, ANSI-stripped, raw), so which directory you happened to be in
// decided what got committed.
func updateGolden(tb testing.TB, got []byte, name string) {
	tb.Helper()

	if os.Getenv("TASKMGR_UI_UPDATE_GOLDEN") != "1" {
		return
	}
	path := filepath.Join("testdata", name)
	if err := os.WriteFile(path, got, 0o600); err != nil {
		tb.Fatalf("write golden %s: %v", path, err)
	}
}

// AssertMatchesGolden compares output against a package-local golden file
// byte-for-byte, colour codes included. It strips \r from the golden file
// before comparison to handle Windows CRLF line endings that may be present in
// existing checkouts. Set TASKMGR_UI_UPDATE_GOLDEN=1 to regenerate.
//
// Prefer AssertMatchesGoldenNormalized for rendered layout: trailing spaces are
// invisible in a diff and this helper fails on them.
func AssertMatchesGolden(tb testing.TB, output []byte, name string) {
	tb.Helper()

	output = downsampleToTestProfile(output)
	updateGolden(tb, output, name)

	want := ReadGolden(tb, name)
	normalizedWant := bytes.TrimSuffix(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), []byte("\n"))
	normalizedOut := bytes.TrimSuffix(output, []byte("\n"))
	if !bytes.Equal(normalizedOut, normalizedWant) {
		tb.Fatalf("output mismatch for %s\n--- want ---\n%s\n--- got ---\n%s", name, want, output)
	}
}

// NormalizeOutput strips \r (Windows CRLF), the newline that ends the output,
// and the trailing spaces of each rendered line. Every row stays, a blank one
// at the end too, so a golden pins the row count.
func NormalizeOutput(output []byte) []byte {
	normalized := bytes.ReplaceAll(output, []byte("\r\n"), []byte("\n"))
	normalized = bytes.ReplaceAll(normalized, []byte("\r"), []byte("\n"))
	return trimLines(bytes.TrimSuffix(normalized, []byte("\n")))
}

// normalizeGolden is NormalizeOutput for a golden, which is written without
// the newline that ends an output: a newline at its end is a blank last row,
// and stays.
func normalizeGolden(golden []byte) []byte {
	normalized := bytes.ReplaceAll(golden, []byte("\r\n"), []byte("\n"))
	normalized = bytes.ReplaceAll(normalized, []byte("\r"), []byte("\n"))
	return trimLines(normalized)
}

// trimLines right-trims the trailing spaces of each line.
func trimLines(text []byte) []byte {
	lines := strings.Split(string(text), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return []byte(strings.Join(lines, "\n"))
}

// AssertMatchesGoldenNormalized compares normalized output against normalized
// golden text, keeping colour codes. This is the default for rendered UI: the
// status/priority/type colour language has no other regression coverage, so a
// golden that drops it stops testing anything about colour.
// Set TASKMGR_UI_UPDATE_GOLDEN=1 to regenerate.
func AssertMatchesGoldenNormalized(tb testing.TB, output []byte, name string) {
	tb.Helper()

	got := NormalizeOutput(downsampleToTestProfile(output))
	updateGolden(tb, got, name)

	want := normalizeGolden(ReadGolden(tb, name))
	if !bytes.Equal(got, want) {
		tb.Fatalf("output mismatch for %s\n--- want ---\n%s\n--- got ---\n%s", name, string(want), string(got))
	}
}

// StripANSI removes SGR colour escapes and then normalizes, for goldens that
// pin layout and text but deliberately not colour.
func StripANSI(output []byte) []byte {
	return NormalizeOutput(AnsiEscapePattern.ReplaceAll(output, nil))
}

// AssertMatchesGoldenStripANSI compares output against a golden with colour
// escapes removed. Use it only where the golden exists to pin column geometry
// and a colour change would be pure noise; anything asserting the colour
// language itself must use AssertMatchesGoldenNormalized.
// Set TASKMGR_UI_UPDATE_GOLDEN=1 to regenerate.
func AssertMatchesGoldenStripANSI(tb testing.TB, output []byte, name string) {
	tb.Helper()

	got := StripANSI(downsampleToTestProfile(output))
	updateGolden(tb, got, name)

	want := normalizeGolden(AnsiEscapePattern.ReplaceAll(ReadGolden(tb, name), nil))
	if !bytes.Equal(got, want) {
		tb.Fatalf("output mismatch for %s\n--- want ---\n%s\n--- got ---\n%s", name, string(want), string(got))
	}
}

// AssertModelViewMatchesGolden compares a model View() output to golden text.
func AssertModelViewMatchesGolden(tb testing.TB, model tea.Model, name string) {
	tb.Helper()

	AssertMatchesGolden(tb, []byte(model.View().Content), name)
}

// WaitForOutputContainsAll waits until output includes all snippets and returns matched render.
func WaitForOutputContainsAll(tb testing.TB, output io.Reader, snippets ...string) string {
	tb.Helper()
	return WaitForOutputContainsAllWithTimeout(tb, output, 0, snippets...)
}

// WaitForConditionWithTimeout polls cond every 10ms until it returns true or
// timeout elapses. It is intended for synchronising test goroutines on
// non-output state (e.g. checking a call counter on a fake). If timeout is
// zero, the function returns without waiting.
func WaitForConditionWithTimeout(tb testing.TB, timeout time.Duration, cond func() bool) {
	tb.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !cond() {
		tb.Fatalf("WaitForConditionWithTimeout: condition not met after %s", timeout)
	}
}

// WaitForOutputContainsAllWithTimeout is the same as WaitForOutputContainsAll
// but allows callers to extend the WaitFor budget. Pass timeout == 0 to use the
// teatest default. Use this for tests that exercise real taskmgr subprocesses under
// parallel `go test ./...` load, where the default 1s budget is insufficient.
func WaitForOutputContainsAllWithTimeout(tb testing.TB, output io.Reader, timeout time.Duration, snippets ...string) string {
	tb.Helper()

	var matched string
	opts := []teatest.WaitForOption{}
	if timeout > 0 {
		opts = append(opts, teatest.WithDuration(timeout))
	}
	teatest.WaitFor(tb, output, func(bts []byte) bool {
		view := string(bts)
		for _, snippet := range snippets {
			if !strings.Contains(view, snippet) {
				return false
			}
		}

		matched = view
		return true
	}, opts...)

	return matched
}
