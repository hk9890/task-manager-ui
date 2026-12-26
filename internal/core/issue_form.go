package core

import (
	"errors"
	"slices"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// LastPriority is the highest number of a priority. The first one is 0.
const LastPriority = 4

// ErrIssueClosed is why no form opens to close a closed issue.
var ErrIssueClosed = errors.New("the issue is closed")

// IssueForm is what a form on the fields of an issue opens with, in every
// interface.
type IssueForm struct {
	// Before is the values the form opens with. SaveIssue writes the
	// difference to them.
	Before IssueValues
	// Values is what the fields show. It is Before, but for a form that
	// closes: its status stands on closed, so a save sees a change.
	Values IssueValues
	// Statuses and Types are the choices. A value that the store does not
	// offer comes first.
	Statuses []string
	Types    []string
}

// CreateIssueForm is the form of a new issue.
func CreateIssueForm(catalogs repository.Catalogs) IssueForm {
	values := IssueValues{Priority: DefaultPriority}
	return NewIssueForm(values, values, catalogs)
}

// EditIssueForm is the form on issue, with the status on closed when closing.
// It is ErrIssueClosed for a close of a closed issue.
func EditIssueForm(issue domain.IssueDetail, catalogs repository.Catalogs, closing bool) (IssueForm, error) {
	before := ValuesOf(issue)
	values := before
	if closing {
		if before.Status == domain.StatusClosed {
			return IssueForm{}, ErrIssueClosed
		}
		values.Status = domain.StatusClosed
	}
	return NewIssueForm(before, values, catalogs), nil
}

// NewIssueForm is a form that opened with before and holds values.
func NewIssueForm(before, values IssueValues, catalogs repository.Catalogs) IssueForm {
	form := IssueForm{Before: before, Values: values}
	for _, status := range catalogs.Statuses {
		form.Statuses = append(form.Statuses, status.Name)
	}
	for _, issueType := range catalogs.Types {
		form.Types = append(form.Types, issueType.Name)
	}
	for _, v := range []*IssueValues{&form.Before, &form.Values} {
		form.Statuses, v.Status = choices(form.Statuses, v.Status)
		form.Types, v.Type = choices(form.Types, v.Type)
		v.Priority = min(max(v.Priority, 0), LastPriority)
		v.Text = LineFeeds(v.Text)
	}
	return form
}

// choices is catalog with value in it, and the value a field starts on: the
// first choice when value is empty.
func choices(catalog []string, value string) ([]string, string) {
	switch {
	case value == "" && len(catalog) > 0:
		return catalog, catalog[0]
	case value == "" || slices.Contains(catalog, value):
		return catalog, value
	}
	return append([]string{value}, catalog...), value
}

// ReasonField says how a form shows the close reason while its status field
// holds status. The store takes a reason only when it closes, so the reason of
// an issue closed before is read-only.
func (v IssueValues) ReasonField(status string) (shown, readOnly bool) {
	return status == domain.StatusClosed, v.Status == domain.StatusClosed
}

var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// LineFeeds is text with LF at the end of each line, as every form holds it: a
// browser sends CRLF, and an untouched text must be no change.
func LineFeeds(text string) string { return lineEnds.Replace(text) }
