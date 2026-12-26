package web

import (
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

func TestACommentIsAddedEditedAndDeleted(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	if w := h.post("/issues/demo-1/comments", url.Values{"text": {"> quoted\r\n\r\nseen\r\n"}}); w.Code != http.StatusNoContent {
		t.Fatalf("add: status %d", w.Code)
	}
	comment := h.stored(t, "demo-1").Comments[0]
	if comment.Body != "> quoted\n\nseen" {
		t.Errorf("the store holds the comment %q", comment.Body)
	}

	address := commentURL("demo-1", comment.ID)
	assertHas(t, h.get("/issues/demo-1").Body.String(), "data-text=\"&gt; quoted\n\nseen\">", `hx-get="`+address+`"`, `hx-get="`+address+`/delete"`)
	dialog := h.region(address).Body.String()
	assertHas(t, dialog, "<dialog", `hx-post="`+address+`"`)
	fields := formFields(t, dialog)
	if w := h.post(address, fields); w.Code != http.StatusNoContent || h.repo.HasCall(fakes.MethodEditComment) {
		t.Errorf("an unchanged comment: status %d, and the store got %v", w.Code, h.writes())
	}
	fields.Set("text", "edited")
	if w := h.post(address, fields); w.Code != http.StatusNoContent {
		t.Errorf("edit: status %d", w.Code)
	}
	comment = h.stored(t, "demo-1").Comments[0]
	if comment.Body != "edited" {
		t.Errorf("the store holds the comment %q", comment.Body)
	}

	address = commentURL("demo-1", comment.ID) + "/delete"
	assertHas(t, h.region(address).Body.String(), `hx-post="`+address+`"`, "autofocus>Cancel</button>")
	if got := len(h.stored(t, "demo-1").Comments); got != 1 {
		t.Fatalf("the question deleted the comment: %d left", got)
	}
	if w := h.post(address, nil); w.Code != http.StatusNoContent {
		t.Errorf("delete: status %d", w.Code)
	}
	if got := len(h.stored(t, "demo-1").Comments); got != 0 {
		t.Errorf("%d comments after the delete", got)
	}
	for _, want := range []string{"Added comment to demo-1", "No changes saved for issue demo-1", "Edited comment on demo-1", "Deleted comment on demo-1"} {
		if !slices.Contains(h.noticeTexts(), want) {
			t.Errorf("no notice %q in %q", want, h.noticeTexts())
		}
	}
}

func TestARefusedCommentKeepsItsText(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	h.repo.Memory.SeedComments("demo-1", memoryrepo.Comment{ID: "c1", Author: "ann", Body: "Seen"})
	for method, address := range map[fakes.Method]string{
		fakes.MethodAddComment: "/issues/demo-1/comments", fakes.MethodEditComment: "/issues/demo-1/comments/c1",
		fakes.MethodDeleteComment: "/issues/demo-1/comments/c1/delete",
	} {
		h.repo.SetError(method, errors.New("the store is busy"))
		w := h.post(address, url.Values{"was-text": {"Seen"}, "text": {"typed <b>"}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422", method, w.Code)
		}
		assertHas(t, w.Body.String(), "the store is busy", `hx-post="`+address+`"`)
		if method != fakes.MethodDeleteComment {
			assertHas(t, w.Body.String(), "typed &lt;b&gt;</textarea>")
		}
	}
	if w := h.region("/issues/demo-1/comments/gone"); w.Code != http.StatusNotFound || w.Body.Len() != 0 {
		t.Errorf("a comment that is gone: %d with %q, want 404 with no text", w.Code, w.Body.String())
	}
}

func TestOnlyAConfiguredLauncherStartsAndOnTheIssueOfTheStore(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) {
		// opencode has no definition, and no button starts "deploy".
		o.Services.Config.Launcher.Definitions = []config.LauncherDefinition{
			{Action: core.LaunchActionNvim, Command: "nvim"}, {Action: core.LaunchActionShellCommand, Command: "sh"}, {Action: "deploy", Command: "sh"},
		}
	})
	h.seedForm()
	forged := url.Values{"title": {"$(reboot)"}, "id": {"demo-9"}}
	for action, want := range map[string]int{
		core.LaunchActionNvim: 204, core.LaunchActionShellCommand: 204, core.LaunchActionOpencode: 422, "deploy": 404, "unknown": 404,
	} {
		if w := h.post("/issues/demo-1/launch/"+action, forged); w.Code != want {
			t.Errorf("%s: status %d, want %d", action, w.Code, want)
		}
	}
	if w := h.post("/issues/demo-9/launch/nvim", forged); w.Code != http.StatusNotFound {
		t.Errorf("an unknown issue: status %d, want 404", w.Code)
	}
	var started []string
	for _, call := range h.launcher.Calls() {
		started = append(started, call.Action)
		if call.Issue.Summary.ID != "demo-1" || call.Issue.Summary.Title != "Fix the parser" {
			t.Errorf("%s got the issue %+v", call.Action, call.Issue.Summary)
		}
	}
	if slices.Sort(started); !slices.Equal(started, []string{"nvim", "shell-command"}) {
		t.Errorf("the launcher got %q", started)
	}
	notices := strings.Join(h.noticeTexts(), "\n")
	assertHas(t, notices, `Launched "nvim" for demo-1 in the background`, `Launcher "opencode" is off: it is not configured`)

	h.launcher.Err = errors.New("nvim is not installed")
	if w := h.post("/issues/demo-1/launch/nvim", nil); w.Code != http.StatusUnprocessableEntity || w.Body.Len() != 0 {
		t.Errorf("a launch that fails: %d with %q", w.Code, w.Body.String())
	}
	assertHas(t, strings.Join(h.noticeTexts(), "\n"), `Launcher "nvim" failed: nvim is not installed`)
}

func TestALauncherIsOffWithoutItsProject(t *testing.T) {
	t.Parallel()

	gone := filepath.Join(t.TempDir(), "gone")
	h := newHarness(t, t.TempDir(), func(o *Options) { o.Services.ProjectRoot = gone })
	h.seedForm()
	body := h.get("/issues/demo-1").Body.String()
	for _, action := range core.LaunchableActions {
		assertHas(t, body, `hx-post="/issues/demo-1/launch/`+action+`" hx-swap="none" hx-disable="this" disabled>`+action+`</button> <span class="off">project path not accessible: `+gone)
		if w := h.post("/issues/demo-1/launch/"+action, nil); w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422", action, w.Code)
		}
	}
	if calls := h.launcher.Calls(); len(calls) != 0 {
		t.Errorf("the launcher got %v", calls)
	}
}
