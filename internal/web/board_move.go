package web

import (
	"context"
	"net/http"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// closeFormView is the dialog that asks for the reason of a move to Done.
type closeFormView struct {
	ID     string
	Title  string
	Action string
	From   string
	To     string
	Reason string
	// Refusal is why the last close was refused.
	Refusal string
}

// serveMove moves a card to another column, for a drop and for "Move to" in
// the menu of the card. A move to Done answers with the close dialog first, and
// the form of the dialog sends the same move again with a reason.
func (s *Server) serveMove(w http.ResponseWriter, r *http.Request) {
	if !parsePost(w, r) {
		return
	}
	issue, ok := s.readIssue(w, r)
	if !ok {
		return
	}
	id := issue.Summary.ID
	view := closeFormView{
		ID:     displaytext.OneLine(id),
		Title:  issueTitle(issue.Summary.Title),
		Action: issueURL(id) + "/move",
		From:   r.PostForm.Get("from"),
		To:     r.PostForm.Get("to"),
		Reason: core.LineFeeds(r.PostForm.Get("reason")),
	}
	fromDialog := r.PostForm.Has("reason")
	refuse := func(reason string) {
		if !fromDialog {
			s.refuse(w, r, displaytext.Lines(reason))
			return
		}
		view.Refusal = displaytext.Lines(reason)
		s.write(w, http.StatusUnprocessableEntity, boardTemplate, "close-form", view, true)
	}

	status, refusal := core.DropStatus(issue, view.From, view.To)
	switch {
	case refusal != "":
		refuse(refusal)
		return
	case status == "":
		w.WriteHeader(http.StatusNoContent)
		return
	case status == domain.StatusClosed && !fromDialog:
		s.write(w, http.StatusOK, boardTemplate, "close-dialog", view, true)
		return
	}

	repo := storeOf(r.Context()).services.Repo
	before := core.IssueValues{Status: issue.Summary.Status}
	after := core.IssueValues{Status: status, Reason: view.Reason}
	err := s.runWrite("issue move", func(ctx context.Context) error {
		_, err := core.SaveIssue(ctx, repo, id, before, after)
		return err
	})
	if err != nil {
		core.LogWriteFailure(s.log, id, err)
		refuse(id + " was not moved: " + err.Error())
		return
	}
	outcome := "Moved " + id + " to " + view.To
	if issue.CloseReason != "" {
		// The store deleted it with the reopen.
		outcome += ". It was closed with the reason: " + issue.CloseReason
	}
	s.publishWrite(storeOf(r.Context()))
	s.notify(displaytext.Lines(outcome), true)
	w.WriteHeader(http.StatusNoContent)
}
