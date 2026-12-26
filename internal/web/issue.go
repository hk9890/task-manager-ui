package web

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

const timeLayout = "2006-01-02 15:04"

type issueView struct {
	ID          string
	Title       string
	Type        string
	Priority    int
	Status      string
	Description template.HTML
	Notes       template.HTML
	// Comments are the newest first.
	Comments  []commentView
	Fields    []fieldView
	Labels    []string
	Agents    []linkedAgentView
	Relations []relationView
	// EditURL is the form on the issue, and Closed says that nothing but the
	// form and the comments can change it.
	EditURL    string
	Closed     bool
	Launchers  []launcherView
	NewComment commentFormView
}

type commentView struct {
	Anchor string
	By     string
	Body   template.HTML
	// Text is the source of Body. app.js finds a comment that it sent by it.
	Text string
	// URL is the dialog to edit the comment.
	URL string
}

type fieldView struct {
	Label string
	Text  string
}

type relationView struct {
	Label  string
	Issues []referenceView
}

type referenceView struct {
	// Anchor names the relation too: one issue can stand in two of them.
	Anchor   string
	URL      string
	ID       string
	Title    string
	Type     string
	Priority int
	Status   string
}

// issueURL is the address of the page of the issue id.
func issueURL(id string) string { return "/issues/" + url.PathEscape(id) }

func (s *Server) serveIssue(w http.ResponseWriter, r *http.Request) {
	detail, ok := s.readIssue(w, r)
	if !ok {
		return
	}
	view := newIssueView(detail)
	store := storeOf(r.Context())
	view.Launchers = newLauncherViews(store.services, detail.Summary.ID)
	view.Agents = s.newIssueAgents(store, detail)
	s.writePage(w, r, http.StatusOK, issueTemplate, view.ID+" "+view.Title, "", view)
}

// readIssue reads the issue that the path names. It answers itself when there
// is none, and reports whether the handler goes on.
func (s *Server) readIssue(w http.ResponseWriter, r *http.Request) (domain.IssueDetail, bool) {
	if s.writeNoStore(w, r) {
		return domain.IssueDetail{}, false
	}
	store := storeOf(r.Context())
	id := r.PathValue("id")
	ctx, done := readContext(r)
	defer done()
	detail, err := store.services.Repo.Issue(ctx, id)
	if errors.Is(err, repository.ErrIssueNotFound) {
		name := "This store"
		if store.services.StoreName != "" {
			name = "The store " + displaytext.OneLine(store.services.StoreName)
		}
		s.writeProblem(w, r, http.StatusNotFound, "No such issue", name+" has no issue "+displaytext.OneLine(id)+".")
		return domain.IssueDetail{}, false
	}
	if s.writeReadError(w, r, err, "an issue was not read", "The issue could not be read") {
		return domain.IssueDetail{}, false
	}
	return detail, true
}

func newIssueView(detail domain.IssueDetail) issueView {
	summary := detail.Summary
	view := issueView{
		ID:          displaytext.OneLine(summary.ID),
		Title:       issueTitle(summary.Title),
		Type:        displaytext.OneLine(summary.Type),
		Priority:    summary.Priority,
		Status:      statusWords(summary.Status),
		Description: renderMarkdown(detail.Description),
		Notes:       renderMarkdown(detail.Notes),
		Fields:      issueFields(detail),
		EditURL:     issueURL(summary.ID) + "/edit",
		Closed:      summary.Status == domain.StatusClosed,
		NewComment:  commentFormView{Action: commentsURL(summary.ID)},
	}
	for _, label := range agent.VisibleLabels(summary.Labels) {
		view.Labels = append(view.Labels, displaytext.OneLine(label))
	}
	for _, comment := range core.OrderedComments(detail.Comments) {
		view.Comments = append(view.Comments, commentView{
			Anchor: "comment-" + displaytext.OneLine(comment.ID),
			By:     commentBy(comment),
			Body:   renderMarkdown(comment.Body),
			Text:   strings.TrimSpace(core.LineFeeds(comment.Body)),
			URL:    commentURL(summary.ID, comment.ID),
		})
	}
	for _, group := range core.RelationGroups(detail) {
		if len(group.Refs) == 0 {
			continue
		}
		relation := relationView{Label: group.Label}
		for _, ref := range group.Refs {
			relation.Issues = append(relation.Issues, referenceView{
				Anchor:   strings.ReplaceAll(strings.ToLower(group.Label), " ", "-") + "-" + displaytext.OneLine(ref.ID),
				URL:      issueURL(ref.ID),
				ID:       displaytext.OneLine(ref.ID),
				Title:    issueTitle(ref.Title),
				Type:     displaytext.OneLine(ref.Type),
				Priority: ref.Priority,
				Status:   statusWords(ref.Status),
			})
		}
		view.Relations = append(view.Relations, relation)
	}
	return view
}

// commentBy is the author of comment and its time.
func commentBy(comment domain.IssueComment) string {
	by := strings.TrimSpace(displaytext.OneLine(comment.Author))
	if by == "" {
		by = "unknown"
	}
	if at := timeText(comment.CreatedAt); at != "" {
		by += " · " + at
	}
	return by
}

// issueFields is the fields that have a value and are not in the head of the
// page.
func issueFields(detail domain.IssueDetail) []fieldView {
	var fields []fieldView
	for _, field := range []fieldView{
		{"Assignee", detail.Summary.Assignee},
		{"Owner", detail.Creator},
		{"Created", timeText(detail.Summary.CreatedAt)},
		{"Updated", timeText(detail.Summary.UpdatedAt)},
		{"Duration", core.OpenDuration(detail)},
		{"Closed", timeText(detail.ClosedAt)},
		{"Close reason", detail.CloseReason},
	} {
		if field.Text = strings.TrimSpace(displaytext.Lines(field.Text)); field.Text != "" {
			fields = append(fields, field)
		}
	}
	return fields
}

func timeText(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Format(timeLayout)
}
