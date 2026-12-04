package markdown

import (
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

func clearMarkdownCaches() {
	markdownCacheMu.Lock()
	defer markdownCacheMu.Unlock()
	markdownCache = map[markdownCacheKey]string{}
	termRenderers = map[markdownCacheKey]*lockedRenderer{}
}

// TestRenderReadOnlyMemoizesRenderedMarkdown proves the memo is actually
// consulted: a poisoned cache entry must come back instead of a fresh render.
//
// Without it a fresh glamour renderer was built and the whole document
// re-rendered on every call — measured at 7.7ms / 2.9MB / 66k allocs for a
// ~20-section document — and detail mode called it twice per frame, once for
// the visible pane and once for MaxScrollOffsets counting lines.
func TestRenderReadOnlyMemoizesRenderedMarkdown(t *testing.T) {
	const content = "# Cached\n\n- one\n- two"
	const width = 40

	clearMarkdownCaches()
	t.Cleanup(clearMarkdownCaches)

	r := NewRenderer()
	first := r.RenderReadOnly(content, width)
	if strings.TrimSpace(first) == "" {
		t.Fatal("expected rendered markdown")
	}

	theme := styles.Theme()
	markdownCacheMu.Lock()
	cached, ok := markdownCache[markdownCacheKey{content: content, width: width, theme: theme}]
	markdownCacheMu.Unlock()
	if !ok {
		t.Fatal("the rendered document was not memoized")
	}
	if strings.TrimRight(cached, "\n") != first {
		t.Fatal("the memoized entry does not match what was returned")
	}

	// Poison the entry: a second call that re-renders would not return it.
	markdownCacheMu.Lock()
	markdownCache[markdownCacheKey{content: content, width: width, theme: theme}] = "SENTINEL"
	markdownCacheMu.Unlock()

	if got := r.RenderReadOnly(content, width); got != "SENTINEL" {
		t.Errorf("second render did not use the memo: got %q", got)
	}

	// A different width is a different entry, so it renders for real.
	if got := r.RenderReadOnly(content, width+10); got == "SENTINEL" {
		t.Error("the memo is not keyed by width")
	}
}

// TestAThemeSwitchRendersAgain: the style is built from the roles of the
// applied theme, and two dark themes have other roles, so a body rendered
// under one theme is not the body of the next.
func TestAThemeSwitchRendersAgain(t *testing.T) {
	const content = "# Title\n\nbody"

	clearMarkdownCaches()
	t.Cleanup(clearMarkdownCaches)
	t.Cleanup(func() {
		if err := styles.Apply("catppuccin-mocha", "unicode", colorprofile.TrueColor); err != nil {
			t.Fatalf("restore the start theme: %v", err)
		}
	})

	render := func(theme string) string {
		t.Helper()
		if err := styles.Apply(theme, "unicode", colorprofile.TrueColor); err != nil {
			t.Fatalf("Apply(%q): %v", theme, err)
		}
		return NewRenderer().RenderReadOnly(content, 40)
	}
	if mocha, frappe := render("catppuccin-mocha"), render("catppuccin-frappe"); mocha == frappe {
		t.Errorf("mocha and frappe render the same body: %q", mocha)
	}
}

// TestTheRendererIsBuiltOncePerWidthAndTheme: building one costs 7.7ms for a
// ~20-section document, so it is memoized, and a theme has its own.
func TestTheRendererIsBuiltOncePerWidthAndTheme(t *testing.T) {
	clearMarkdownCaches()
	t.Cleanup(clearMarkdownCaches)

	latte, err := termRendererFor(40, "catppuccin-latte")
	if err != nil {
		t.Fatalf("termRendererFor(latte): %v", err)
	}
	mocha, err := termRendererFor(40, "catppuccin-mocha")
	if err != nil {
		t.Fatalf("termRendererFor(mocha): %v", err)
	}
	if latte == mocha {
		t.Error("two themes share one renderer")
	}

	again, err := termRendererFor(40, "catppuccin-mocha")
	if err != nil {
		t.Fatalf("termRendererFor(mocha, again): %v", err)
	}
	if again != mocha {
		t.Error("the renderer was rebuilt for a width and theme already seen")
	}
}

// TestWrapLineWrapsOnCellsNotRunes pins the plain-text fallback's width math.
// A CJK ideograph covers two cells, so counting runes produced lines twice the
// requested width, which the width-correct pass downstream truncated — losing
// text rather than wrapping it.
func TestWrapLineWrapsOnCellsNotRunes(t *testing.T) {
	t.Parallel()

	const line = "日本語のテキストはここにあります"
	const width = 6

	got := wrapLine(line, width)

	joined := strings.Join(got, "")
	if joined != line {
		t.Errorf("wrapping dropped content: got %q, want %q", joined, line)
	}
	for i, chunk := range got {
		if w := ansi.StringWidth(chunk); w > width {
			t.Errorf("line %d is %d cells wide, want at most %d: %q", i, w, width, chunk)
		}
	}

	// A line with spaces breaks at them, not inside a word.
	if got := wrapLine("alpha beta gamma delta", 6); strings.Join(got, "\n") != "alpha\nbeta\ngamma\ndelta" {
		t.Errorf("a line with spaces did not break at them: %q", got)
	}
}
