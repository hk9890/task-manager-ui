package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// The page to create and to edit an issue. The form carries the values it
// opened with, and core.SaveIssue writes the difference to them.

type issueFormPage struct {
	Heading string
	Form    issueFormView
}

type issueFormView struct {
	core.IssueForm
	// Action is where the form is sent, and Cancel the page to go back to: none
	// for a new issue, which goes back to the list.
	Action string
	Cancel string
	// Closing puts the focus on the reason.
	Closing         bool
	ReasonReadOnly  bool
	StatusChoices   []choiceView
	TypeChoices     []choiceView
	PriorityChoices []choiceView
	// Refusal is why the last save was refused. The form then holds text that
	// is in no store.
	Refusal string
}

type choiceView struct {
	Value    string
	Label    string
	Selected bool
}

func newChoiceViews(values []string, chosen string) []choiceView {
	var views []choiceView
	for _, value := range values {
		views = append(views, choiceView{Value: value, Label: statusWords(value), Selected: value == chosen})
	}
	return views
}

func newIssueFormView(form core.IssueForm, issueID string) issueFormView {
	view := issueFormView{IssueForm: form, Action: "/issues", TypeChoices: newChoiceViews(form.Types, form.Values.Type)}
	if issueID != "" {
		view.Action, view.Cancel = issueURL(issueID), issueURL(issueID)
		view.StatusChoices = newChoiceViews(form.Statuses, form.Values.Status)
		_, view.ReasonReadOnly = form.Before.ReasonField(form.Values.Status)
	}
	for priority := range core.LastPriority + 1 {
		number := strconv.Itoa(priority)
		view.PriorityChoices = append(view.PriorityChoices, choiceView{Value: number, Label: "P" + number, Selected: priority == form.Values.Priority})
	}
	return view
}

func (s *Server) serveNewIssue(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	ctx, done := readContext(r)
	defer done()
	catalogs, err := storeOf(r.Context()).services.Repo.Catalogs(ctx)
	if s.writeReadError(w, r, err, "the choices of a form were not read", "The form could not be opened") {
		return
	}
	view := issueFormPage{Heading: "New issue", Form: newIssueFormView(core.CreateIssueForm(catalogs), "")}
	s.writePage(w, r, http.StatusOK, issueFormTemplate, view.Heading, "", view)
}

func (s *Server) serveEditIssue(w http.ResponseWriter, r *http.Request) {
	issue, ok := s.readIssue(w, r)
	if !ok {
		return
	}
	ctx, done := readContext(r)
	defer done()
	catalogs, err := storeOf(r.Context()).services.Repo.Catalogs(ctx)
	if s.writeReadError(w, r, err, "the choices of a form were not read", "The form could not be opened") {
		return
	}
	id := displaytext.OneLine(issue.Summary.ID)
	closing := r.URL.Query().Has("close")
	form, err := core.EditIssueForm(issue, catalogs, closing)
	if err != nil {
		s.writeProblem(w, r, http.StatusUnprocessableEntity, "Issue "+id+" is closed", "Edit can reopen it with another status.")
		return
	}
	view := issueFormPage{Heading: "Edit " + id, Form: newIssueFormView(form, issue.Summary.ID)}
	if closing {
		view.Heading, view.Form.Closing = "Close "+id, true
	}
	s.writePage(w, r, http.StatusOK, issueFormTemplate, view.Heading, "", view)
}

func (s *Server) serveCreateIssue(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	values, ok := postedValues(w, r, "")
	if !ok {
		return
	}
	repo := storeOf(r.Context()).services.Repo
	var id string
	err := s.runWrite("issue create", func(ctx context.Context) (err error) {
		id, err = core.CreateIssue(ctx, repo, values)
		return err
	})
	if err != nil {
		core.LogWriteFailure(s.log, "", err)
		s.writeFormRefusal(w, r, "", core.IssueValues{Priority: core.DefaultPriority}, values, err.Error())
		return
	}
	if s.reportWrite(w, r, "Created issue "+displaytext.OneLine(id)) {
		leadTo(w, issueURL(id))
	}
}

func (s *Server) serveSaveIssue(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	before, ok := postedValues(w, r, "was-")
	if !ok {
		return
	}
	after, ok := postedValues(w, r, "")
	if !ok {
		return
	}
	id := r.PathValue("id")
	store := storeOf(r.Context())
	repo := store.services.Repo
	var saved core.IssueSave
	err := s.runWrite("issue save", func(ctx context.Context) error {
		err := core.CheckNotClosedSince(ctx, repo, id, before, after)
		if err == nil {
			saved, err = core.SaveIssue(ctx, repo, id, before, after)
		}
		return err
	})
	if saved.Wrote {
		s.withStore(store.number, s.publishWrite)
	}
	if err != nil {
		core.LogWriteFailure(s.log, id, err)
		refusal := err.Error()
		if saved.Wrote {
			// The close alone was refused. The other fields start anew from
			// what is in the store now.
			refusal += "\nThe other changes are saved."
			status, reason := before.Status, before.Reason
			before = after
			before.Status, before.Reason = status, reason
		}
		s.writeFormRefusal(w, r, id, before, after, refusal)
		return
	}
	outcome := "Updated issue "
	switch {
	case !saved.Wrote:
		outcome = "No changes saved for issue "
	case saved.Closed:
		outcome = "Closed issue "
	}
	s.notify(outcome+displaytext.OneLine(id), true)
	if s.finish(w, r, func() {}) {
		leadTo(w, issueURL(id))
	}
}

// writeFormRefusal answers with the form as it was sent and the reason. The
// form holds the typed text, so it comes back also when the choices of the
// store cannot be read: it then offers the values it has.
func (s *Server) writeFormRefusal(w http.ResponseWriter, r *http.Request, issueID string, before, after core.IssueValues, refusal string) {
	catalogs, err := storeOf(r.Context()).services.Repo.Catalogs(r.Context())
	if err != nil {
		catalogs = repository.Catalogs{}
	}
	view := newIssueFormView(core.NewIssueForm(before, after, catalogs), issueID)
	view.Refusal = displaytext.Lines(refusal)
	s.write(w, http.StatusUnprocessableEntity, issueFormTemplate, "issue-form", view, true)
}

// lineBreaks is what a browser drops from a field of one line.
var lineBreaks = strings.NewReplacer("\r", "", "\n", "")

// postedValues is the values of the fields whose names start with prefix. It
// answers itself for a request that no form of the server sent, and reports
// whether the handler goes on.
func postedValues(w http.ResponseWriter, r *http.Request, prefix string) (core.IssueValues, bool) {
	if !parsePost(w, r) {
		return core.IssueValues{}, false
	}
	field := func(name string) string { return lineBreaks.Replace(r.PostForm.Get(prefix + name)) }
	priority, err := strconv.Atoi(field("priority"))
	if err != nil {
		http.Error(w, "The form has no priority.", http.StatusBadRequest)
		return core.IssueValues{}, false
	}
	return core.IssueValues{
		Title:    field("title"),
		Status:   field("status"),
		Type:     field("type"),
		Priority: priority,
		Assignee: field("assignee"),
		Labels:   field("labels"),
		Reason:   core.LineFeeds(r.PostForm.Get(prefix + "reason")),
		Text:     core.LineFeeds(r.PostForm.Get(prefix + "text")),
	}, true
}

func parsePost(w http.ResponseWriter, r *http.Request) bool {
	err := r.ParseForm()
	if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
		http.Error(w, "The text is too long.", http.StatusRequestEntityTooLarge)
		return false
	}
	if err != nil {
		http.Error(w, "The form could not be read.", http.StatusBadRequest)
		return false
	}
	return true
}

// leadTo makes htmx open the page at address.
func leadTo(w http.ResponseWriter, address string) {
	w.Header().Set("HX-Redirect", address)
}

// runWrite runs a write to its end and gives its error. The browser can leave
// before that, and a stop waits for the write, so it has neither the context
// of the request nor the one of the server.
func (s *Server) runWrite(name string, write func(context.Context) error) error {
	result := make(chan error, 1)
	s.run(name, func() {
		err := fmt.Errorf("%s: taskmgr-ui failed, and its log has the cause", name)
		defer func() { result <- err }()
		err = write(context.Background())
	})
	return <-result
}

// reportWrite leaves outcome as a notice for a write that is in the store, and
// tells the pages of that store. When another store is open now, it answers
// with a 409, and the notice alone says that the write is saved. It reports
// whether the handler goes on.
func (s *Server) reportWrite(w http.ResponseWriter, r *http.Request, outcome string) bool {
	s.notify(outcome, true)
	return s.finish(w, r, s.publishWrite)
}

// publishWrite tells the pages about a write of this server. The watch of a
// store does it by itself. The caller holds s.mu.
func (s *Server) publishWrite() {
	if !s.watched {
		s.feed.publish(topicIssues, "")
	}
}
