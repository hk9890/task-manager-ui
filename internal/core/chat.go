package core

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// Chat is one conversation on screen, with the context of its next prompt. An
// interface holds one for each place that shows a conversation. Two chats can
// show one Conversation, and each keeps its own context.
type Chat struct {
	// Conv is the conversation, nil while none is open.
	Conv *Conversation
	// Chips is the context the next prompt carries. A delivery marks the ones
	// the agent took.
	Chips []ContextChip
	// MayChange is the switch of the operator: the prompts may change the
	// issues.
	MayChange bool

	// issue is the selected issue of the context, nil for none, and wholeBoard
	// says that the context is the Board with no filter.
	issue      *domain.IssueDetail
	wholeBoard bool
	// keys counts the chips that got a key.
	keys int
}

// add puts chips in the context, each under a key of its own. An issue that a
// prompt the agent took named already is marked sent: the agent knows it.
func (c *Chat) add(chips []ContextChip) {
	for _, chip := range chips {
		c.keys++
		chip.Key = strconv.Itoa(c.keys)
		if len(chip.IssueIDs) > 0 {
			chip.Sent = containsAll(c.Conv.Kept.NamedIssues, chip.IssueIDs)
		}
		c.Chips = append(c.Chips, chip)
	}
}

func containsAll(ids, wanted []string) bool {
	return !slices.ContainsFunc(wanted, func(id string) bool { return !slices.Contains(ids, id) })
}

// Only is the chat with the chips of keys alone and under the switch mayChange:
// what the page that shows it sends. It returns false for a key the chat does
// not have.
func (c *Chat) Only(keys []string, mayChange bool) (Chat, bool) {
	only := *c
	only.MayChange = mayChange
	only.Chips = nil
	for _, key := range keys {
		at := slices.IndexFunc(c.Chips, func(chip ContextChip) bool { return chip.Key == key })
		if at < 0 {
			return Chat{}, false
		}
		only.Chips = append(only.Chips, c.Chips[at])
	}
	return only, true
}

// Without is the chat without the chips of keys, which the operator removed from
// the page that shows it.
func (c *Chat) Without(keys []string) Chat {
	shown := *c
	shown.Chips = slices.DeleteFunc(slices.Clone(c.Chips), func(chip ContextChip) bool { return slices.Contains(keys, chip.Key) })
	return shown
}

// WholeBoard reports whether the context is the Board with no filter.
func (c *Chat) WholeBoard() bool { return c.wholeBoard }

// IssueID is the one issue the chat is about, "" for none or several: the one
// of its context, and with no issue there, the one of the first prompt.
func (c *Chat) IssueID() string {
	ids := ChipIssueIDs(c.Chips)
	if len(ids) == 0 {
		ids = c.Conv.Kept.IssueIDs
	}
	if len(ids) != 1 {
		return ""
	}
	return ids[0]
}

// Open puts the conversation of the context x on the chat (Conversations.For).
// CatchUp and Join then fill in what it missed.
func (c *Chat) Open(conversations *Conversations, x AgentContext) {
	conv := conversations.For(x)
	*c = Chat{Conv: conv, MayChange: conv.Kept.MayChange, issue: x.Issue, wholeBoard: x.WholeBoard}
	c.add(x.Chips())
}

// Shows reports whether the chat is open on the context x.
func (c *Chat) Shows(x AgentContext) bool {
	return c.Conv != nil && c.Carries(x)
}

// Carries reports whether the chips of the chat are those of the context x.
func (c *Chat) Carries(x AgentContext) bool {
	return slices.EqualFunc(c.Chips, x.Chips(), func(a, b ContextChip) bool {
		return a.Label == b.Label && a.Agent == b.Agent && slices.Equal(a.IssueIDs, b.IssueIDs)
	})
}

// AddText adds a selected text to the context.
func (c *Chat) AddText(text string) {
	c.add(AgentContext{SelectedText: text}.Chips())
}

// ShowKept puts the conversation conv on the chat with the context it was kept
// with: a conversation on one issue has that issue as its selected one, so an
// intent fills its placeholders. TakeIssues then brings the issues as the store
// holds them now.
func (c *Chat) ShowKept(conv *Conversation) {
	*c = Chat{Conv: conv, MayChange: conv.Kept.MayChange}
	for _, id := range conv.Kept.IssueIDs {
		c.add([]ContextChip{{Label: "saved · issue " + displaytext.OneLine(id), IssueIDs: []string{id}, Issue: len(conv.Kept.IssueIDs) == 1}})
	}
	if len(conv.Kept.IssueIDs) == 1 {
		c.issue = &domain.IssueDetail{Summary: domain.IssueSummary{ID: conv.Kept.IssueIDs[0]}}
	}
}

// ReadIssues reads the issues ids for TakeIssues. One that is not read is left
// out.
func ReadIssues(ctx context.Context, repo repository.Repository, ids []string) map[string]domain.IssueDetail {
	issues := make(map[string]domain.IssueDetail, len(ids))
	for _, id := range ids {
		if issue, err := repo.Issue(ctx, id); err == nil {
			issues[id] = issue
		}
	}
	return issues
}

// TakeIssues marks the closed issues of the context, which take no link and no
// intent, and takes the selected one whole, so an intent fills every
// placeholder.
func (c *Chat) TakeIssues(issues map[string]domain.IssueDetail) {
	for i, chip := range c.Chips {
		if len(chip.IssueIDs) != 1 {
			continue
		}
		if issue, ok := issues[chip.IssueIDs[0]]; ok {
			c.Chips[i].Closed = issue.Summary.Status == domain.StatusClosed
		}
	}
	if c.issue == nil {
		return
	}
	if issue, ok := issues[c.issue.Summary.ID]; ok {
		c.issue = &issue
	}
}

// ShowSession puts the session of entry on the chat: its kept conversation, or
// the agent the interface did not drive, with its issue.
func (c *Chat) ShowSession(conversations *Conversations, entry SessionEntry) {
	if entry.Conv != nil {
		c.ShowKept(entry.Conv)
		if entry.Agent.Ref != "" {
			entry.Conv.Agent = entry.Agent
		}
		return
	}
	*c = Chat{Conv: conversations.OfAgent(entry.Agent)}
	if entry.Issue != nil {
		c.issue = &domain.IssueDetail{Summary: *entry.Issue}
		c.Conv.Kept.IssueIDs = []string{entry.Issue.ID}
		c.add(AgentContext{Issue: c.issue}.Chips())
	}
}

// New starts a new conversation on the same context, answers only.
func (c *Chat) New() {
	c.Conv, c.Chips, c.MayChange = &Conversation{}, slices.Clone(c.Chips), false
}

// selectedIssue is the selected issue while its chip is still in the context.
func (c *Chat) selectedIssue() *domain.IssueDetail {
	for _, chip := range c.Chips {
		if chip.Issue && c.issue != nil && chip.IssueIDs[0] == c.issue.Summary.ID {
			return c.issue
		}
	}
	return nil
}

// Prompt is the request for the text the operator typed: a prompt, or the
// intent a line that starts with a slash names. It returns false for no text,
// and with a note in the transcript for an intent that may not go.
func (c *Chat) Prompt(s Services, text string) (PromptRequest, bool) {
	text = oneLine(text)
	if text == "" {
		return PromptRequest{}, false
	}
	request := c.request(text, text)
	if !strings.HasPrefix(text, "/") {
		return request, true
	}
	prompt, refusal := s.IntentPrompt(text, c.selectedIssue())
	if refusal != "" {
		c.Conv.Note(refusal)
		return PromptRequest{}, false
	}
	request.Text, request.MayChange = prompt, true
	return request, true
}

// request is a prompt with the context and under the switch of the chat.
func (c *Chat) request(shown, text string) PromptRequest {
	return PromptRequest{Shown: shown, Text: text, Chips: c.Chips, MayChange: c.MayChange, KeptMayChange: c.MayChange, WholeBoard: c.wholeBoard}
}

// oneLine joins the lines of text with spaces: an agent prompt is one line.
func oneLine(text string) string {
	var lines []string
	for line := range strings.SplitSeq(LineFeeds(text), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, " ")
}

// ChatStepKind is what an interface does next for a control of a chat.
type ChatStepKind int

const (
	// ChatStays does nothing. A note in the transcript says why.
	ChatStays ChatStepKind = iota
	// ChatPrompts sends Prompt.
	ChatPrompts
	// ChatFocuses brings Agent, which is live, to the front.
	ChatFocuses
	// ChatResumes reopens the session of Agent, which is gone, and brings it to
	// the front.
	ChatResumes
	// ChatCloses closes Agent, which is live (AgentState.CloseStep).
	ChatCloses
	// ChatUnlinks unlinks Agent, which is gone.
	ChatUnlinks
	// ChatDrops forgets the conversation, which has no agent yet.
	ChatDrops
)

// ChatStep is what a control of a chat leads to.
type ChatStep struct {
	Kind   ChatStepKind
	Agent  agent.Agent
	Prompt PromptRequest
}

// Terminal continues the conversation in the tab of its agent. Before the first
// prompt there is no agent: it starts one on the context and on text, the line
// typed.
func (c *Chat) Terminal(s Services, agents *AgentState, text string) ChatStep {
	conv := c.Conv
	if live, ok := agents.AgentOf(conv); ok {
		return ChatStep{Kind: ChatFocuses, Agent: live}
	}
	// The agent is not live: a session is resumed; a start whose harness
	// named no session has nothing to resume.
	if conv.Started() {
		return c.terminalOf(agents, agent.Agent{Label: conv.Agent.Label, Name: conv.Agent.Name}, conv.Kept.Session)
	}
	if conv.Busy {
		conv.Note("The agent is starting. Wait for it.")
		return ChatStep{}
	}
	request := c.request("Continue in the terminal.",
		"Read the context, then wait for the operator's instructions in this terminal.")
	if oneLine(text) != "" {
		typed, ok := c.Prompt(s, text)
		if !ok {
			return ChatStep{}
		}
		request = typed
	}
	request.Focus = true
	return ChatStep{Kind: ChatPrompts, Prompt: request}
}

// SessionTerminal continues the session of entry in the tab of its agent.
func (c *Chat) SessionTerminal(agents *AgentState, entry SessionEntry) ChatStep {
	if entry.Conv != nil && entry.Agent.Ref == "" {
		if live, ok := agents.AgentOf(entry.Conv); ok {
			return ChatStep{Kind: ChatFocuses, Agent: live}
		}
	}
	return c.terminalOf(agents, entry.Agent, entry.Session())
}

// terminalOf brings a live agent to the front, and resumes a gone session
// first.
func (c *Chat) terminalOf(agents *AgentState, a agent.Agent, session string) ChatStep {
	switch {
	case a.Ref != "" && a.Status != agent.Gone:
		return ChatStep{Kind: ChatFocuses, Agent: a}
	case session == "":
		c.Conv.Note("This conversation has no agent yet.")
		return ChatStep{}
	case !agents.Known():
		// Until a poll answered, a session not seen may still be open: a
		// resume would open a second tab on it.
		c.Conv.Note("Not opened: the agents of the project are not known yet. Try again in a few seconds.")
		return ChatStep{}
	}
	gone := agent.GoneAgent(session)
	if a.Title() != "" {
		gone.Label, gone.Name = a.Label, a.Name
	}
	return ChatStep{Kind: ChatResumes, Agent: gone}
}

// Close closes the agent of the conversation, or unlinks a gone one. Before the
// first prompt there is no agent: the new conversation is dropped.
func (c *Chat) Close(agents *AgentState) ChatStep {
	if live, ok := agents.AgentOf(c.Conv); ok {
		return ChatStep{Kind: ChatCloses, Agent: live}
	}
	if c.Conv.Kept.Session != "" {
		return c.unlink(agents, c.Conv.Kept.Session)
	}
	if c.Conv.Busy {
		c.Conv.Note("The agent is starting. Wait for it.")
		return ChatStep{}
	}
	*c = Chat{}
	return ChatStep{Kind: ChatDrops}
}

// CloseSession closes the live agent of entry, or unlinks a gone one.
func (c *Chat) CloseSession(agents *AgentState, entry SessionEntry) ChatStep {
	if entry.Agent.Ref != "" {
		return ChatStep{Kind: ChatCloses, Agent: entry.Agent}
	}
	if entry.Conv != nil {
		if live, ok := agents.AgentOf(entry.Conv); ok {
			return ChatStep{Kind: ChatCloses, Agent: live}
		}
	}
	return c.unlink(agents, entry.Session())
}

// unlink unlinks the gone agent of session. Until a poll answered, an agent not
// seen may still run: an unlink would take the labels of a live agent.
func (c *Chat) unlink(agents *AgentState, session string) ChatStep {
	switch {
	case session == "":
		c.Conv.Note("This conversation has no agent to close or unlink.")
		return ChatStep{}
	case agents.Resuming(session):
		// The resume opens a tab on the session: an unlink now would leave
		// that agent running and linked to no issue.
		c.Conv.Note("Not closed: the agent is being resumed. Try again once it is up.")
		return ChatStep{}
	case !agents.Known():
		c.Conv.Note("Not unlinked: the agents of the project are not known yet. Try again in a few seconds.")
		return ChatStep{}
	}
	return ChatStep{Kind: ChatUnlinks, Agent: agent.GoneAgent(session)}
}

// delivered marks the issues and the selected texts that d carried to the agent
// of the conversation on the chat.
func (c *Chat) delivered(d PromptDelivery) {
	if c.Conv != d.Conv {
		return
	}
	for i := range c.Chips {
		chip := &c.Chips[i]
		if slices.Contains(d.texts, chip.Text) || len(chip.IssueIDs) > 0 && containsAll(d.issueIDs, chip.IssueIDs) {
			chip.Sent = true
		}
	}
}

// Quote is text as a Markdown quote at the start of a comment, with the cursor
// to go after it.
func Quote(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight("> "+line, " ")
	}
	return strings.Join(lines, "\n") + "\n\n"
}
