package core

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// OrderedComments is comments in the order an interface shows them: the
// newest first, and the one without a time last. The store keeps a time to
// the second, so comments of one second come in the reverse of the order the
// store wrote them, which is the order comments has.
func OrderedComments(comments []domain.IssueComment) []domain.IssueComment {
	ordered := slices.Clone(comments)
	slices.Reverse(ordered)
	sort.SliceStable(ordered, func(i, j int) bool {
		left := ordered[i].CreatedAt
		right := ordered[j].CreatedAt
		if left.IsZero() {
			return false
		}
		if right.IsZero() {
			return true
		}
		return left.After(right)
	})
	return ordered
}

// OpenDuration is how long the closed issue d was open, in days, hours and
// minutes, and "" for an issue that is open or has no creation time.
func OpenDuration(d domain.IssueDetail) string {
	if d.Summary.CreatedAt.IsZero() || d.ClosedAt.IsZero() {
		return ""
	}
	minutes := int(d.ClosedAt.Sub(d.Summary.CreatedAt).Abs() / time.Minute)
	var parts []string
	for _, part := range []struct {
		count int
		unit  string
	}{{minutes / (24 * 60), "d"}, {minutes / 60 % 24, "h"}, {minutes % 60, "m"}} {
		if part.count > 0 {
			parts = append(parts, fmt.Sprintf("%d%s", part.count, part.unit))
		}
	}
	if len(parts) == 0 {
		return "0m"
	}
	return strings.Join(parts, " ")
}

// LocalTime is at as an interface writes it for the operator: in the time zone
// of this machine, and "" for a zero time.
func LocalTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Local().Format("2006-01-02 15:04")
}

// RelationGroup is the relations of one kind that an issue has, by ID.
type RelationGroup struct {
	Label string
	Refs  []domain.IssueReference
}

// RelationGroups is the relations of the issue d in the order an interface
// shows them: Blocked by, Blocks, Related, Children, Parent. An issue with
// several relations to d is in the first of their groups only. A group with no
// relation is in the result with no Refs, except Parent, which is left out.
func RelationGroups(d domain.IssueDetail) []RelationGroup {
	groups := []RelationGroup{
		{Label: "Blocked by", Refs: d.BlockedBy},
		{Label: "Blocks", Refs: d.Blocks},
		{Label: "Related", Refs: d.Related},
		{Label: "Children", Refs: d.Children},
	}
	if parent := d.ParentGroupBrowser.Parent; strings.TrimSpace(parent.ID) != "" {
		groups = append(groups, RelationGroup{Label: "Parent", Refs: []domain.IssueReference{parent}})
	}

	seen := make(map[string]struct{}, len(d.BlockedBy)+len(d.Blocks)+len(d.Related)+len(d.Children)+1)
	out := make([]RelationGroup, 0, len(groups))
	for _, group := range groups {
		ordered := orderedReferences(group.Refs)
		filtered := make([]domain.IssueReference, 0, len(ordered))
		for _, ref := range ordered {
			refID := strings.TrimSpace(ref.ID)
			if refID == "" {
				continue
			}
			if _, exists := seen[refID]; exists {
				continue
			}
			filtered = append(filtered, ref)
			seen[refID] = struct{}{}
		}
		out = append(out, RelationGroup{Label: group.Label, Refs: filtered})
	}

	return out
}

func orderedReferences(refs []domain.IssueReference) []domain.IssueReference {
	ordered := append([]domain.IssueReference(nil), refs...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].ID < ordered[j].ID
	})
	return ordered
}

// LinkedAgents is the agents linked to the issue d, by its link labels and, on
// an In Progress issue, its comment sessions (agent.Linked). live is the live
// agents by session, nil while they are not known, and polledAt is when their
// poll began.
func LinkedAgents(live map[string]agent.Agent, polledAt time.Time, d domain.IssueDetail) []agent.Agent {
	issue := agent.IssueLinks{
		Labels:    d.Summary.Labels,
		Closed:    d.Summary.Status == domain.StatusClosed,
		UpdatedAt: d.Summary.UpdatedAt,
	}
	if d.Summary.Status == domain.StatusInProgress {
		for _, comment := range d.Comments {
			issue.CommentSessions = append(issue.CommentSessions, comment.Session)
		}
	}
	return agent.Linked(live, polledAt, issue)
}
