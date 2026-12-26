package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// What the issue page starts by itself: the comments and the launchers.

// commentFormView is the field for a new comment, or a dialog on one comment.
type commentFormView struct {
	// Action is where the form is sent.
	Action string
	// By is the author and the time of the comment of a dialog, or the issue of
	// a new one.
	By string
	// Before is the text the dialog opened with, and Text what it holds.
	Before string
	Text   string
	// Refusal is why the last write was refused.
	Refusal string
}

func commentsURL(issueID string) string { return issueURL(issueID) + "/comments" }

func commentURL(issueID, commentID string) string {
	return commentsURL(issueID) + "/" + url.PathEscape(commentID)
}

func (s *Server) serveAddComment(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) || !parsePost(w, r) {
		return
	}
	id := r.PathValue("id")
	text := core.LineFeeds(r.PostForm.Get("text"))
	repo := storeOf(r.Context()).services.Repo
	err := s.runWrite("comment add", func(ctx context.Context) error { return core.AddComment(ctx, repo, id, text) })
	if err != nil {
		core.LogWriteFailure(s.log, id, err)
		form := "comment-add"
		if r.PostForm.Has("dialog") {
			form = "comment-new-form"
		}
		s.writeCommentRefusal(w, form, commentFormView{Action: commentsURL(id), Text: text}, err)
		return
	}
	s.endInPlace(w, r, "Added comment to "+id)
}

// serveQuote puts a selected text in a new comment as a quote, and writes
// nothing: in the field of the issue page, after the draft that it posts, or
// else in a dialog.
func (s *Server) serveQuote(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) || !parsePost(w, r) {
		return
	}
	id := r.PathValue("id")
	selection := strings.Trim(core.LineFeeds(r.PostForm.Get("selection")), "\n")
	if strings.TrimSpace(selection) == "" {
		s.refuse(w, r, "No text is selected.")
		return
	}
	view := commentFormView{Action: commentsURL(id), By: "On " + displaytext.OneLine(id), Text: core.Quote(selection)}
	form := "comment-new"
	if r.PostForm.Has("draft") {
		form = "comment-add"
		if draft := strings.TrimRight(core.LineFeeds(r.PostForm.Get("draft")), "\n"); draft != "" {
			view.Text = draft + "\n\n" + view.Text
		}
	}
	s.write(w, http.StatusOK, commentTemplate, form, view, true)
}

// serveCommentDialog answers with the dialog to edit a comment, or to delete
// it.
func (s *Server) serveCommentDialog(name, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		issue, ok := s.readIssue(w, r)
		if !ok {
			return
		}
		at := slices.IndexFunc(issue.Comments, func(c domain.IssueComment) bool { return c.ID == r.PathValue("comment") })
		if at < 0 {
			s.writeProblem(w, r, http.StatusNotFound, "No such comment", "It was changed or deleted since the page was drawn.")
			return
		}
		comment := issue.Comments[at]
		text := core.LineFeeds(comment.Body)
		s.write(w, http.StatusOK, commentTemplate, name, commentFormView{
			Action: commentURL(issue.Summary.ID, comment.ID) + action,
			By:     commentBy(comment),
			Before: text,
			Text:   text,
		}, true)
	}
}

func (s *Server) serveEditComment(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) || !parsePost(w, r) {
		return
	}
	id, commentID := r.PathValue("id"), r.PathValue("comment")
	before, after := core.LineFeeds(r.PostForm.Get("was-text")), core.LineFeeds(r.PostForm.Get("text"))
	repo := storeOf(r.Context()).services.Repo
	wrote := false
	err := s.runWrite("comment edit", func(ctx context.Context) (err error) {
		wrote, err = core.EditComment(ctx, repo, id, commentID, before, after)
		return err
	})
	if err != nil {
		core.LogWriteFailure(s.log, id, err)
		s.writeCommentRefusal(w, "comment-edit-form", commentFormView{Action: commentURL(id, commentID), Before: before, Text: after}, err)
		return
	}
	if !wrote {
		s.notify("No changes saved for issue "+displaytext.OneLine(id), true)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.endInPlace(w, r, "Edited comment on "+id)
}

func (s *Server) serveDeleteComment(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	id, commentID := r.PathValue("id"), r.PathValue("comment")
	repo := storeOf(r.Context()).services.Repo
	err := s.runWrite("comment delete", func(ctx context.Context) error { return core.DeleteComment(ctx, repo, id, commentID) })
	if err != nil {
		core.LogWriteFailure(s.log, id, err)
		s.writeCommentRefusal(w, "comment-delete-form", commentFormView{Action: commentURL(id, commentID) + "/delete"}, err)
		return
	}
	s.endInPlace(w, r, "Deleted comment on "+id)
}

func (s *Server) writeCommentRefusal(w http.ResponseWriter, name string, view commentFormView, err error) {
	view.Refusal = displaytext.Lines(err.Error())
	s.write(w, http.StatusUnprocessableEntity, commentTemplate, name, view, true)
}

// endInPlace answers for a write that is in the store. The page stays, and
// reads its region again.
func (s *Server) endInPlace(w http.ResponseWriter, r *http.Request, outcome string) {
	s.publishWrite(storeOf(r.Context()))
	s.notify(displaytext.OneLine(outcome), true)
	w.WriteHeader(http.StatusNoContent)
}

// launcherView is the button of one launcher. Off is why it cannot start.
type launcherView struct {
	Action string
	URL    string
	Off    string
}

func newLauncherViews(services core.Services, issueID string) []launcherView {
	var views []launcherView
	for _, action := range core.LaunchableActions {
		view := launcherView{Action: action, URL: issueURL(issueID) + "/launch/" + action}
		if err := services.CheckLaunch(action); err != nil {
			view.Off = displaytext.OneLine(err.Error())
		}
		views = append(views, view)
	}
	return views
}

// serveLaunch starts a launcher on the issue as the store has it. It takes no
// text of the issue from the page.
func (s *Server) serveLaunch(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if !slices.Contains(core.LaunchableActions, action) {
		http.NotFound(w, r)
		return
	}
	services := storeOf(r.Context()).services
	if err := services.CheckLaunch(action); err != nil {
		s.refuseLaunch(w, fmt.Sprintf("Launcher %q is off: %v", action, err))
		return
	}
	issue, ok := s.readIssue(w, r)
	if !ok {
		return
	}
	if err := services.Launcher.Launch(context.Background(), action, issue); err != nil {
		s.refuseLaunch(w, fmt.Sprintf("Launcher %q failed: %v", action, err))
		return
	}
	s.notify(displaytext.OneLine(fmt.Sprintf("Launched %q for %s in the background", action, issue.Summary.ID)), true)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) refuseLaunch(w http.ResponseWriter, reason string) {
	s.notify(displaytext.Lines(reason), false)
	w.WriteHeader(http.StatusUnprocessableEntity)
}
