package markdown

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

var ansiStripPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// A body is drawn flush, so the pane puts every line after its gutter and a
// markdown body starts in the column of a plain one.
func TestABodyStartsFlushWithNoBlankLineAbove(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	for _, tc := range []struct{ body, first string }{
		{"## Part\n\ntext", "## Part"},
		{"plain text", "plain text"},
		{"- one\n- two", "• one"},
		{"text with **bold**\n\n## Part", "text with bold"},
	} {
		first, _, _ := strings.Cut(ansiStripPattern.ReplaceAllString(r.RenderReadOnly(tc.body, 40), ""), "\n")
		if first != tc.first {
			t.Errorf("%q: first line %q, want %q", tc.body, first, tc.first)
		}
	}
}

// A heading is drawn as the text is, bold, with its # marks: glamour's H1 was
// yellow on an indigo block and the other levels a bright blue that no role
// of the theme names.
func TestAHeadingIsDrawnInTheTextRoleWithNoBackground(t *testing.T) {
	testui.ForceTrueColor(t)
	clearMarkdownCaches()
	t.Cleanup(clearMarkdownCaches)

	on, _, _ := strings.Cut(lipgloss.NewStyle().Foreground(styles.TextPrimaryColor).Render("x"), "x")
	text := strings.TrimSuffix(strings.TrimPrefix(on, "\x1b["), "m")

	got := testui.Downsample(NewRenderer().RenderReadOnly("# Title\n\n## Part\n\nbody", 60))
	if strings.Contains(got, "48;") {
		t.Errorf("the body holds a background: %q", got)
	}
	for _, heading := range []struct{ marks, word string }{{"# ", "Title"}, {"## ", "Part"}} {
		line := ""
		for _, candidate := range strings.Split(got, "\n") {
			if strings.Contains(ansiStripPattern.ReplaceAllString(candidate, ""), heading.marks+heading.word) {
				line = candidate
			}
		}
		before, _, found := strings.Cut(line, heading.word)
		if run := before[strings.LastIndex(before, "\x1b[")+1:]; !found || !strings.Contains(run, text) {
			t.Errorf("%q is not drawn in the text colour %q: %q", heading.marks+heading.word, text, line)
		}
	}
}

// Test strategy note:
// These tests avoid fragile full-screen ANSI goldens. We assert focused behavior:
// width-awareness, deterministic fallbacks, and readable output after ANSI strip.
func TestRenderReadOnlyReturnsEmptyFallbackForBlankInput(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	got := r.RenderReadOnly(" \n\t\n", 80)
	if got != DefaultEmptyFallback {
		t.Fatalf("expected empty fallback %q, got %q", DefaultEmptyFallback, got)
	}
}

func TestRenderReadOnlyRespectsCustomEmptyFallback(t *testing.T) {
	t.Parallel()

	r := Renderer{EmptyFallback: "(nothing here)"}
	got := r.RenderReadOnly("\n\n", 80)
	if got != "(nothing here)" {
		t.Fatalf("expected custom empty fallback, got %q", got)
	}
}

func TestRenderReadOnlyUsesPlainFallbackForEffectivelyPlainText(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	got := r.RenderReadOnly("alpha beta gamma delta", 5+rightMargin)
	if strings.Contains(got, "\x1b[") {
		t.Fatalf("expected plain fallback without ANSI, got %q", got)
	}
	if got != "alpha\nbeta\ngamma\ndelta" {
		t.Fatalf("expected deterministic plain wrapping, got %q", got)
	}
}

// RenderMarkdown renders what RenderReadOnly takes for plain text: bold and a
// code span lose their markers.
func TestRenderMarkdownRendersTextThatLooksPlain(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	if got := r.RenderReadOnly("I filed **the task** in `store.go`.", 60); !strings.Contains(got, "**the task**") {
		t.Fatalf("fixture: RenderReadOnly no longer guesses plain text: %q", got)
	}
	got := ansiStripPattern.ReplaceAllString(r.RenderMarkdown("I filed **the task** in `store.go`.", 60), "")
	if strings.Contains(got, "**") || strings.Contains(got, "`") || !strings.Contains(got, "the task") {
		t.Fatalf("expected the markers rendered away, got %q", got)
	}
}

func TestRenderReadOnlyFallsBackToPlainWhenRendererErrors(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	r.renderANSI = func(_ string, _ int) (string, error) {
		return "", errors.New("boom")
	}
	got := r.RenderReadOnly("# Header", 10)
	if got != "# Header" {
		t.Fatalf("expected plain fallback when renderer errors, got %q", got)
	}
}

func TestRenderReadOnlyUsesMarkdownRendererWhenMarkdownSyntaxPresent(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	got := r.RenderReadOnly("# Header\n\n- one\n- two", 40)
	plain := ansiStripPattern.ReplaceAllString(got, "")

	if !strings.Contains(plain, "Header") {
		t.Fatalf("expected header text in rendered markdown, got %q", plain)
	}
	if !strings.Contains(plain, "•") && !strings.Contains(plain, "-") {
		t.Fatalf("expected list marker in rendered markdown, got %q", plain)
	}
}

// TestRenderReadOnlyDrawsALinkAsItsTextAlone: glamour wraps a link in an OSC 8
// hyperlink, which the cell wrap and the escape strips of the panes do not
// know.
func TestRenderReadOnlyDrawsALinkAsItsTextAlone(t *testing.T) {
	t.Parallel()

	got := NewRenderer().RenderReadOnly("See [the docs](https://example.com/docs) or <https://example.org>.", 60)
	if strings.Contains(got, "\x1b]") {
		t.Fatalf("expected no OSC sequence, got %q", got)
	}
	plain := ansiStripPattern.ReplaceAllString(got, "")
	if !strings.Contains(plain, "the docs") || !strings.Contains(plain, "https://example.org") {
		t.Fatalf("expected the text of both links, got %q", plain)
	}
}

func TestRenderReadOnlyNormalizesInvalidWidthToDefault(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	content := strings.Repeat("a", defaultWidth+3)
	got := r.RenderReadOnly(content, 0)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected wrapped output to two lines at default width, got %d (%q)", len(lines), got)
	}
	if len(lines[0]) != defaultWidth-rightMargin {
		t.Fatalf("expected first line width %d, got %d", defaultWidth-rightMargin, len(lines[0]))
	}
}

func TestIsEffectivelyPlainText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "plain sentence", input: "just plain text", want: true},
		{name: "markdown heading", input: "# Heading", want: false},
		{name: "markdown list", input: "- item", want: false},
		{name: "markdown blockquote", input: "> quote", want: false},
		{name: "markdown fenced code", input: "```go", want: false},
		{name: "markdown link", input: "[x](https://example.com)", want: false},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isEffectivelyPlainText(tc.input); got != tc.want {
				t.Fatalf("isEffectivelyPlainText(%q) = %t, want %t", tc.input, got, tc.want)
			}
		})
	}
}
