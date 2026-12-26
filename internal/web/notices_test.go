package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func (h *harness) noticeTexts() []string {
	var texts []string
	for _, n := range h.currentNotices() {
		texts = append(texts, n.Text)
	}
	return texts
}

func TestTheOldestSuccessGoesFirst(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.notify("error 0", false)
	h.notify("success 1", true)
	h.notify("success 2", true)
	for i := 3; i < maxNotices; i++ {
		h.notify("error "+strconv.Itoa(i), false)
	}
	for _, step := range []struct{ added, gone string }{
		{"error 20", "success 1"}, {"error 21", "success 2"}, {"error 22", "error 0"}, {"success 23", "error 3"},
	} {
		before := h.noticeTexts()
		h.notify(step.added, strings.HasPrefix(step.added, "success"))
		want := append(slices.DeleteFunc(before, func(text string) bool { return text == step.gone }), step.added)
		if got := h.noticeTexts(); len(got) != maxNotices || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %s gone", step.added, got, step.gone)
		}
	}
}

func TestASuccessEndsAfterAPageShowedIt(t *testing.T) {
	t.Parallel()

	inBubble(t, func(t *testing.T, h *harness) {
		h.notify("Saved", true)
		h.notify("Not saved", false)
		time.Sleep(time.Hour)
		if got := h.noticeTexts(); len(got) != 2 {
			t.Errorf("no page showed them, and %q are left", got)
		}

		page := h.open(h.load(t), nil)
		time.Sleep(successTime - time.Second)
		page.want(t, "before the end")
		time.Sleep(2 * time.Second)
		page.want(t, "after the end", "notices")
		if got := h.noticeTexts(); !slices.Equal(got, []string{"Not saved"}) {
			t.Errorf("left are %q, want the error alone", got)
		}

		h.notify("Saved again", true)
		time.Sleep(successTime + time.Second)
		page.want(t, "a success while the page is open", "notices", "notices", "notices")
	})
}

func TestANoticeIsDismissed(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.notify("<b>Not saved</b>", false)
	body := h.get("/board").Body.String()
	assertHas(t, body, "&lt;b&gt;Not saved&lt;/b&gt;", `hx-post="/notices/1/dismiss"`)
	for range 2 {
		if w := h.do(h.request(http.MethodPost, "/notices/1/dismiss")); w.Code != http.StatusNoContent {
			t.Errorf("dismiss: %d, want 204", w.Code)
		}
	}
	if body := h.get("/notices").Body.String(); strings.Contains(body, "Not saved") || !strings.HasPrefix(body, `<div id="notices"`) {
		t.Errorf("after the dismissal:\n%s", body)
	}
	if w := h.do(h.request(http.MethodPost, "/notices/x/dismiss")); w.Code != http.StatusNotFound {
		t.Errorf("a notice with no number: %d, want 404", w.Code)
	}
}

func TestTheEndOfOneStartKeepsTheNoticeOfTheOther(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	const text = "Starting an agent…"
	first, second := h.notifyProgress(text), h.notifyProgress(text)
	second()
	if got := h.noticeTexts(); !slices.Equal(got, []string{text}) {
		t.Errorf("one start still runs, and the notices are %q", got)
	}
	first()
	if got := h.noticeTexts(); len(got) != 0 {
		t.Errorf("both starts are over, and the notices are %q", got)
	}
}

// A refresh that fails each minute is one notice.
func TestTheSameOutcomeIsOneNotice(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	for range 3 {
		h.notify("The board could not be read", false)
	}
	if got := h.noticeTexts(); len(got) != 1 {
		t.Errorf("got %q, want one", got)
	}
}
