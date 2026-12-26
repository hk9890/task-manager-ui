package core

import (
	"reflect"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

const statusLineRequest = ` End your reply with exactly one line of JSON: {"status":"done"|"failed"|"question","summary":"<one sentence>"}.`

func TestTheFirstPromptCarriesTheContext(t *testing.T) {
	t.Parallel()
	chips := AgentContext{Issue: selectedIssue("tm-1", "open"), SelectedText: "a claim"}.Chips()

	got := ConversationPrompt(chips, "is this true?", false, true, false)
	want := "You are asked from taskmgr-ui, a UI of the taskmgr tracker of this project." +
		" The selected issue is taskmgr issue tm-1. Read an issue with taskmgr show <id>." +
		` The operator selected this text on screen: "a claim".` +
		" Answer only: change no issue, no file and no code. Request: is this true?" + statusLineRequest
	if got != want {
		t.Errorf("first prompt = %q, want %q", got, want)
	}
}

func TestALaterPromptLeavesOutWhatTheAgentHas(t *testing.T) {
	t.Parallel()
	chips := AgentContext{Issue: selectedIssue("tm-1", "open"), SelectedText: "a claim"}.Chips()
	chips[0].Sent, chips[1].Sent = true, true

	got := ConversationPrompt(chips, "fix it", true, false, false)
	want := "You may change the taskmgr issues and the code to do this. Request: fix it" + statusLineRequest
	if got != want {
		t.Errorf("later prompt = %q, want %q", got, want)
	}
}

// A chat can open on a conversation about another issue: its first prompt names
// the issue its page shows.
func TestALaterPromptNamesAnIssueTheAgentDoesNotKnow(t *testing.T) {
	t.Parallel()
	chips := AgentContext{Issue: selectedIssue("tm-2", "open")}.Chips()
	got := ConversationPrompt(chips, "why?", false, false, true)
	want := "The selected issue is taskmgr issue tm-2. Read an issue with taskmgr show <id>." +
		" Answer only: change no issue, no file and no code. Request: why?" + statusLineRequest
	if got != want {
		t.Errorf("prompt = %q, want %q", got, want)
	}
}

// The query result and the issue under the cursor overlap: the prompt and
// the kept conversation name each issue once.
func TestTheContextNamesEachIssueOnce(t *testing.T) {
	t.Parallel()
	chips := []ContextChip{
		{Label: "query store · 2 open issues", IssueIDs: []string{"tm-1", "tm-2"}},
		{Label: "issue tm-1", IssueIDs: []string{"tm-1"}},
	}
	if got := ChipIssueIDs(chips); !reflect.DeepEqual(got, []string{"tm-1", "tm-2"}) {
		t.Errorf("ChipIssueIDs = %v, want [tm-1 tm-2]", got)
	}
	if prompt := ConversationPrompt(chips, "dupes?", false, true, false); strings.Count(prompt, "tm-1") != 1 {
		t.Errorf("prompt names tm-1 more than once: %q", prompt)
	}
}

// The prompt names the selected issue apart from the other issues of the
// context; with no filter on the Board it says where the rest is.
func TestThePromptNamesTheSelectedIssueApart(t *testing.T) {
	t.Parallel()
	selected := AgentContext{Issue: selectedIssue("tm-1", "open")}
	filtered := selected
	filtered.Query, filtered.QueryIssues, filtered.QueryTotal = "store", issues(2), 2
	prompt := ConversationPrompt(filtered.Chips(), "dupes?", false, true, false)
	for _, want := range []string{"The selected issue is taskmgr issue tm-1.", "The other issues of the context are tm-2."} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q: %q", want, prompt)
		}
	}
	if strings.Contains(prompt, "every open issue") {
		t.Errorf("a filtered board is called the whole board: %q", prompt)
	}
	whole := ConversationPrompt(selected.Chips(), "dupes?", false, true, true)
	if !strings.Contains(whole, "The board shows every open issue of the store") || strings.Contains(whole, "other issues") {
		t.Errorf("the unfiltered board prompt = %q, want the hint and no other issues", whole)
	}
}

func TestIntentPromptFillsTheIntentOrSaysWhyNot(t *testing.T) {
	t.Parallel()
	services := Services{Config: config.Model{Agent: config.Agent{Intents: []config.Intent{{Name: "fix", Prompt: "Fix {{issue.id}}."}}}}}
	cases := []struct {
		line            string
		issue           *domain.IssueDetail
		prompt, refusal string
	}{
		{line: "/fix", issue: selectedIssue("tm-1", "open"), prompt: "Fix tm-1."},
		{line: "/fix  the tests ", issue: selectedIssue("tm-1", "open"), prompt: "Fix tm-1. the tests"},
		{line: "/fix", prompt: "Fix {{issue.id}}."},
		{line: "/fix", issue: selectedIssue("tm-1", domain.StatusClosed), refusal: "/fix is off: tm-1 is closed. Ask a question instead."},
		{line: "/nope", refusal: "No command /nope."},
	}
	for _, tc := range cases {
		if prompt, refusal := services.IntentPrompt(tc.line, tc.issue); prompt != tc.prompt || refusal != tc.refusal {
			t.Errorf("IntentPrompt(%q) = %q, %q; want %q, %q", tc.line, prompt, refusal, tc.prompt, tc.refusal)
		}
	}
}

func TestParseStatusReportReadsTheLastStatusLine(t *testing.T) {
	t.Parallel()
	cases := []struct {
		reply string
		want  StatusReport
		ok    bool
	}{
		{reply: `{"status":"done","summary":"ok"}`, want: StatusReport{Status: ReportDone, Summary: "ok"}, ok: true},
		{reply: "`{\"status\":\"failed\",\"summary\":\"no\"}`", want: StatusReport{Status: ReportFailed, Summary: "no"}, ok: true},
		{reply: `{"status":"done","summary":"first"}` + "\n" + `{"status":"question","summary":"last"}` + "\nbye", want: StatusReport{Status: ReportQuestion, Summary: "last"}, ok: true},
		{reply: `{"status":"maybe","summary":"x"}`},
		{reply: "no status at all"},
		{reply: ""},
	}
	for _, tc := range cases {
		got, ok := ParseStatusReport(tc.reply)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseStatusReport(%q) = %+v, %v; want %+v, %v", tc.reply, got, ok, tc.want, tc.ok)
		}
	}
}

func TestWithoutStatusLineLeavesTheAnswer(t *testing.T) {
	t.Parallel()
	for reply, want := range map[string]string{
		"Partly.\n" + `{"status":"done","summary":"ok"}` + "\n": "Partly.",
		`Done. {"status": maybe}`:                               `Done. {"status": maybe}`,
	} {
		if got := WithoutStatusLine(reply); got != want {
			t.Errorf("WithoutStatusLine(%q) = %q, want %q", reply, got, want)
		}
	}
}
