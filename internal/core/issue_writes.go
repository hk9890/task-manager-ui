package core

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// The writes of an issue and of its comments. They leave the checks to the
// store: an empty title, an empty comment, a bad label and a hook refusal come
// back from it. The one check here is checkNotClosedSince.
//
// Call each with context.Background(). It writes what the operator typed, and
// SaveIssue can write twice: a context that ends with a view or a request
// would leave the write half done.

// DefaultPriority is the priority a new issue starts on.
const DefaultPriority = 2

// IssueValues is what the fields of an issue form hold.
type IssueValues struct {
	Title    string
	Status   string
	Type     string
	Priority int
	Assignee string
	// Labels is the labels as typed, comma separated.
	Labels string
	Reason string
	// Text is the description, or the text of a comment.
	Text string
}

// ValuesOf is what a form on issue starts with. It leaves the link labels
// out.
func ValuesOf(issue domain.IssueDetail) IssueValues {
	summary := issue.Summary
	return IssueValues{
		Title:    summary.Title,
		Status:   summary.Status,
		Type:     summary.Type,
		Priority: summary.Priority,
		Assignee: summary.Assignee,
		Labels:   strings.Join(agent.VisibleLabels(summary.Labels), ", "),
		Reason:   issue.CloseReason,
		Text:     issue.Description,
	}
}

// CreateIssue creates an issue from values and returns its ID. The store
// decides the status, so the status and the reason are not read.
func CreateIssue(ctx context.Context, repo repository.Repository, values IssueValues) (string, error) {
	result, err := repo.CreateIssue(ctx, domain.CreateIssueInput{
		Title:       strings.TrimSpace(values.Title),
		Description: values.Text,
		Type:        values.Type,
		Priority:    &values.Priority,
		Assignee:    strings.TrimSpace(values.Assignee),
		Labels:      parseCommaList(values.Labels),
	})
	return result.IssueID, err
}

// IssueSave is what SaveIssue did.
type IssueSave struct {
	// Wrote says the store changed. It can be true beside an error: the close
	// was refused, and the other changes are saved.
	Wrote bool
	// Closed says the issue was closed.
	Closed bool
}

// SaveIssue writes the difference between what a form opened with and what it
// holds. With no difference it writes nothing. It writes nothing either when it
// refuses the status (checkNotClosedSince).
func SaveIssue(ctx context.Context, repo repository.Repository, issueID string, before, after IssueValues) (IssueSave, error) {
	if err := checkNotClosedSince(ctx, repo, issueID, before, after); err != nil {
		return IssueSave{}, err
	}
	input, changed, closing := issueUpdate(before, after)
	if changed {
		if err := repo.UpdateIssue(ctx, issueID, input); err != nil {
			return IssueSave{}, err
		}
	}
	if closing {
		// The store takes a reason on a close only, and refuses every other
		// change to a closed issue: the other fields are written first.
		if err := repo.CloseIssue(ctx, issueID, domain.CloseIssueInput{Reason: strings.TrimSpace(after.Reason)}); err != nil {
			return IssueSave{Wrote: changed}, err
		}
	}
	return IssueSave{Wrote: changed || closing, Closed: closing}, nil
}

// checkNotClosedSince refuses a change of the status when the issue was closed
// after before was read. Another status would reopen it and delete a reason
// that the operator has not seen, and the store ignores a second close and its
// reason without an error.
func checkNotClosedSince(ctx context.Context, repo repository.Repository, issueID string, before, after IssueValues) error {
	if before.Status == domain.StatusClosed || after.Status == before.Status {
		return nil
	}
	issue, err := repo.Issue(ctx, issueID)
	switch {
	case err != nil:
		return err
	case issue.Summary.Status != domain.StatusClosed:
		return nil
	case after.Status == domain.StatusClosed:
		return errors.New("the issue is closed already, so the reason is not saved")
	}
	return errors.New("the issue was closed in the meantime, so its status is not changed")
}

// LogWriteFailure records a write the store refused or could not take. An
// interface shows the refusal; the log also keeps its cause, which the text
// leaves out — for a busy store, the store and the wait. An error that is no
// repository error is not a write failure, and is not recorded.
func LogWriteFailure(log *slog.Logger, issueID string, err error) {
	var repoErr domain.RepositoryError
	if !errors.As(err, &repoErr) {
		return
	}
	attrs := []any{"error", err.Error()}
	if issueID != "" {
		attrs = append(attrs, "issue", issueID)
	}
	if repoErr.Cause != nil {
		attrs = append(attrs, "cause", repoErr.Cause.Error())
	}
	log.Warn("issue write failed", attrs...)
}

// AddComment adds a comment to an issue.
func AddComment(ctx context.Context, repo repository.Repository, issueID, text string) error {
	// A quote opens with an empty line under it for the cursor; a comment
	// saved without more text does not keep it.
	return repo.AddComment(ctx, issueID, domain.AddCommentInput{Body: strings.TrimRight(text, "\n")})
}

// EditComment replaces the text of a comment and reports whether it wrote. An
// unchanged text is not written.
func EditComment(ctx context.Context, repo repository.Repository, issueID, commentID, before, after string) (bool, error) {
	if after == before {
		return false, nil
	}
	err := repo.EditComment(ctx, issueID, commentID, domain.EditCommentInput{Body: after})
	return err == nil, err
}

// DeleteComment deletes a comment.
func DeleteComment(ctx context.Context, repo repository.Repository, issueID, commentID string) error {
	return repo.DeleteComment(ctx, issueID, commentID)
}

// issueUpdate is the difference between what a form opened with and what it
// holds, as one update. closing says the status was stepped to closed: the
// status is then left out, because the close is a write of its own.
func issueUpdate(before, after IssueValues) (input domain.UpdateIssueInput, changed, closing bool) {
	closing = after.Status == domain.StatusClosed && before.Status != domain.StatusClosed

	text := func(field **string, was, is string) {
		if is != was {
			*field = &is
			changed = true
		}
	}
	text(&input.Title, strings.TrimSpace(before.Title), strings.TrimSpace(after.Title))
	if !closing {
		text(&input.Status, before.Status, after.Status)
	}
	text(&input.Type, before.Type, after.Type)
	text(&input.Assignee, strings.TrimSpace(before.Assignee), strings.TrimSpace(after.Assignee))
	text(&input.Description, storedDescription(before.Text), storedDescription(after.Text))

	if after.Priority != before.Priority {
		input.Priority = &after.Priority
		changed = true
	}

	// The labels are written as what was added and what was removed, never as
	// a new set: a form does not show the link labels, and a set would
	// drop them, and drop a label written since the form opened.
	was, is := labelSet(parseCommaList(before.Labels)), labelSet(parseCommaList(after.Labels))
	for _, label := range is {
		if !slices.Contains(was, label) {
			input.AddLabels = append(input.AddLabels, label)
		}
	}
	for _, label := range was {
		if !slices.Contains(is, label) {
			input.RemoveLabels = append(input.RemoveLabels, label)
		}
	}
	if len(input.AddLabels) > 0 || len(input.RemoveLabels) > 0 {
		changed = true
	}
	return input, changed, closing
}

// storedDescription is text as the store keeps a description: without the blank
// lines at its start and its end. A change of these alone writes nothing.
func storedDescription(text string) string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// labelSet is labels in one order with each label once.
func labelSet(labels []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(labels)))
}

func parseCommaList(value string) []string {
	parts := strings.Split(value, ",")
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		label := strings.TrimSpace(part)
		if label == "" {
			continue
		}
		labels = append(labels, label)
	}
	return labels
}
