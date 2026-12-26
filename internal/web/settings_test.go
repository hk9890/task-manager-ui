package web

import (
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func setting(key, value string) url.Values { return url.Values{"key": {key}, "value": {value}} }

func (h *harness) writeConfig(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(h.opts.Services.ConfigPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) assertConfig(t *testing.T, want string) {
	t.Helper()
	got, err := os.ReadFile(h.opts.Services.ConfigPath)
	if err != nil || string(got) != want {
		t.Errorf("the config file is %q, %v, want %q", got, err, want)
	}
}

func TestAThemeReachesEveryPageAndTheFile(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		h.writeConfig(t, "# mine\nui:\n  theme: catppuccin-mocha # dark\n")
		other := h.open(h.load(t), nil)
		if w := h.post("/settings", setting("theme", "catppuccin-latte")); w.Code != http.StatusNoContent {
			t.Fatalf("got %d, want 204", w.Code)
		}
		other.want(t, "in another tab", "theme catppuccin-latte", "notices")
		h.assertConfig(t, "# mine\nui:\n  theme: catppuccin-latte # dark\n")
		assertHas(t, h.get("/board").Body.String(), `data-theme="catppuccin-latte"`)
		assertHas(t, h.get("/settings").Body.String(), `value="catppuccin-latte" aria-pressed="true"`, `value="catppuccin-mocha" aria-pressed="false"`)
		other.leave()
	})
}

// Reload names a topic that the settings follow, and the read after it is of
// the file.
func TestReloadShowsAThemeThatAnotherProgramWrote(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		h.writeConfig(t, "ui:\n  theme: catppuccin-mocha\n")
		page := h.open(h.load(t), nil)
		region := h.region("/settings").Body.String()
		assertHas(t, region, `value="catppuccin-mocha" aria-pressed="true"`)
		h.writeConfig(t, "ui:\n  theme: catppuccin-latte\n")
		if w := h.do(h.request(http.MethodPost, "/reload")); w.Code != http.StatusNoContent {
			t.Fatalf("reload: %d, want 204", w.Code)
		}

		waited := regexp.MustCompile(`data-topics="([^"]+)"`).FindStringSubmatch(region)
		sent := page.topics()
		if waited == nil || !slices.ContainsFunc(strings.Fields(waited[1]), func(topic string) bool { return slices.Contains(sent, topic) }) {
			t.Errorf("a reload sent %q, and the settings wait for %q", sent, waited)
		}
		assertHas(t, h.region("/settings").Body.String(), `value="catppuccin-latte" aria-pressed="true"`, `value="catppuccin-mocha" aria-pressed="false"`)
		page.leave()
	})
}

// Another process, or the terminal interface, changed the file meanwhile. The
// page shows that value, and the old one is written over it.
func TestTheOldGlyphSetIsWrittenOverOneSetBehindTheInterface(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	inUse := h.opts.Services.Config.UI.Glyphs
	h.writeConfig(t, "ui:\n  glyphs: ascii\n")
	assertHas(t, h.get("/settings").Body.String(), `value="ascii" aria-pressed="true"`, "after its next start", h.opts.Services.ConfigPath)
	if w := h.post("/settings", setting("glyphs", inUse)); w.Code != http.StatusNoContent {
		t.Fatalf("got %d, want 204", w.Code)
	}
	h.assertConfig(t, "ui:\n  glyphs: "+inUse+"\n")
}

func TestARefusedSettingSaysWhy(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.writeConfig(t, "ui:\n  glyphs: ascii\n")
	for _, fields := range []url.Values{setting("theme", "solarized"), setting("glyphs", "emoji"), nil} {
		if w := h.post("/settings", fields); w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d, want 422", fields, w.Code)
		}
	}
	h.assertConfig(t, "ui:\n  glyphs: ascii\n")
	if texts := h.noticeTexts(); len(texts) != 3 || !strings.Contains(texts[0], `unknown theme "solarized"`) {
		t.Errorf("the notices are %q", texts)
	}

	h.writeConfig(t, "ui: [")
	w := h.get("/settings")
	if w.Code != http.StatusInternalServerError {
		t.Errorf("a broken file: %d, want 500", w.Code)
	}
	assertHas(t, w.Body.String(), "The config file could not be read")
}
