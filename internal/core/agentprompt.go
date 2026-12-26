package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/launcher"
)

// ConversationPrompt is the one line the agent gets: the context on the first
// prompt, and after that the issues and the selected texts no prompt carried
// yet; what it may do, the request, and the status line to end with. The context names the selected issue apart
// from the other issues of the context; wholeBoard says the Board shows every
// open issue, with no filter to list them by.
func ConversationPrompt(chips []ContextChip, request string, mayChange, first, wholeBoard bool) string {
	var b strings.Builder
	unknown := chips
	if first {
		b.WriteString("You are asked from taskmgr-ui, a UI of the taskmgr tracker of this project.")
	} else {
		unknown = slices.DeleteFunc(slices.Clone(chips), func(chip ContextChip) bool { return chip.Sent })
	}
	selected, others := contextIssues(unknown)
	if len(selected) > 0 {
		fmt.Fprintf(&b, " The selected issue is taskmgr issue %s.", strings.Join(selected, ", "))
	}
	if len(others) > 0 {
		fmt.Fprintf(&b, " The other issues of the context are %s.", strings.Join(others, ", "))
	}
	wholeBoard = wholeBoard && first
	if wholeBoard {
		b.WriteString(" The board shows every open issue of the store: taskmgr ready and taskmgr list list them.")
	}
	if len(selected)+len(others) > 0 || wholeBoard {
		b.WriteString(" Read an issue with taskmgr show <id>.")
	}
	for _, chip := range chips {
		if chip.Text != "" && !chip.Sent {
			fmt.Fprintf(&b, " The operator selected this text on screen: %q.", chip.Text)
		}
	}
	if mayChange {
		b.WriteString(" You may change the taskmgr issues and the code to do this.")
	} else {
		b.WriteString(" Answer only: change no issue, no file and no code.")
	}
	fmt.Fprintf(&b, " Request: %s", request)
	b.WriteString(` End your reply with exactly one line of JSON: {"status":"done"|"failed"|"question","summary":"<one sentence>"}.`)
	return strings.TrimSpace(b.String())
}

// contextIssues is the issues of the chips: the selected ones, and the others,
// each once, in chip order.
func contextIssues(chips []ContextChip) (selected, others []string) {
	for _, chip := range chips {
		if chip.Issue {
			selected = append(selected, chip.IssueIDs...)
		}
	}
	for _, id := range ChipIssueIDs(chips) {
		if !slices.Contains(selected, id) {
			others = append(others, id)
		}
	}
	return selected, others
}

// IntentPrompt is the prompt of the intent the command line names, its
// placeholders filled from issue, the selected one or nil, and the rest of the
// line added. An intent may change the issues. refusal says why there is no
// prompt, for a name no intent has and on a closed issue; "" when there is
// one.
func (s Services) IntentPrompt(line string, issue *domain.IssueDetail) (prompt, refusal string) {
	name, rest, _ := strings.Cut(strings.TrimPrefix(line, "/"), " ")
	for _, intent := range s.Config.Agent.Intents {
		if intent.Name != name {
			continue
		}
		if issue != nil && issue.Summary.Status == domain.StatusClosed {
			return "", "/" + name + " is off: " + displaytext.OneLine(issue.Summary.ID) + " is closed. Ask a question instead."
		}
		prompt = intent.Prompt
		if issue != nil {
			prompt = launcher.Interpolate(prompt, *issue, s.ProjectRoot)
		}
		if rest = strings.TrimSpace(rest); rest != "" {
			prompt += " " + rest
		}
		return prompt, ""
	}
	return "", "No command /" + name + "."
}

// The statuses an agent reports on the last line of its answer.
const (
	ReportDone     = "done"
	ReportFailed   = "failed"
	ReportQuestion = "question"
)

// StatusReport is the JSON line an agent ends its answer with.
type StatusReport struct {
	Status  string `json:"status"`
	Summary string `json:"summary"`
}

// ParseStatusReport reads the status line of an answer: the last line that
// is a JSON object with a known status. A fence or backticks around it are
// allowed.
func ParseStatusReport(reply string) (StatusReport, bool) {
	lines := strings.Split(reply, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.Trim(strings.TrimSpace(lines[i]), "`")
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var report StatusReport
		if json.Unmarshal([]byte(line), &report) != nil {
			continue
		}
		switch report.Status {
		case ReportDone, ReportFailed, ReportQuestion:
			return report, true
		}
	}
	return StatusReport{}, false
}

// WithoutStatusLine is reply without the JSON status line it ends with, as
// the operator reads it.
func WithoutStatusLine(reply string) string {
	lines := strings.Split(strings.TrimRight(displaytext.Lines(reply), "\n "), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if _, ok := ParseStatusReport(lines[i]); ok {
			lines = append(lines[:i], lines[i+1:]...)
			break
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
