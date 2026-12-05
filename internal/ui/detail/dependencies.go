package detail

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// relationshipGroup is shared relation rendering input used by multiple rails.
type relationshipGroup struct {
	Label string
	Refs  []domain.IssueReference
}

// refMarks names the reference rows that are marked: the cursor row the keys
// move, which takes the selection gutter and band, and the row under the
// pointer, which takes the hover band.
type refMarks struct {
	cursor string
	hover  string
}

// marks is the marked rows state asks for. The cursor is drawn only while
// the pane has the focus; the model keeps it, so it comes back with the focus.
func (state State) marks() refMarks {
	var marks refMarks
	if state.FocusPane == FocusPaneDependencies {
		marks.cursor = state.BrowserSelectedIssueID
	}
	if state.Hover != nil && state.Hover.Pane == FocusPaneDependencies {
		marks.hover = state.Hover.RefID
	}
	return marks
}

// noDependencies is what the pane draws when the issue has no relation.
const noDependencies = "No dependencies"

func renderDependenciesPaneLines(detail domain.IssueDetail, browserItems []domain.IssueReference, cursorIssueID string, width int, skeleton bool, skeletonPhase int) []string {
	return renderRelationshipGroups(dependencyGroups(detail, browserItems), refMarks{cursor: cursorIssueID}, width, skeleton, skeletonPhase)
}

// dependencyLineRefs is the reference ID each line of the dependency pane
// holds, in the order renderRelationshipGroups draws them: "" for a divider
// and for the line that says there is no relation. It mirrors that function's
// structure so a line can be mapped to its reference without rendering.
func dependencyLineRefs(groups []relationshipGroup) []string {
	out := make([]string, 0, 32)
	for _, group := range keptGroups(groups) {
		out = append(out, "")
		for _, ref := range orderedReferences(group.Refs) {
			out = append(out, ref.ID)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// keptGroups is the groups that hold a relation, the ones the pane draws.
func keptGroups(groups []relationshipGroup) []relationshipGroup {
	return slices.DeleteFunc(slices.Clone(groups), func(group relationshipGroup) bool {
		return len(group.Refs) == 0
	})
}

func dependencyGroups(detail domain.IssueDetail, browserItems []domain.IssueReference) []relationshipGroup {
	// Group order: Blocked by, Blocks, Related, Children, Parent.
	// The Parent group reads the parent ref directly from detail; browserItems
	// is used only as a capacity hint for the dedup set below.
	groups := []relationshipGroup{
		{Label: "Blocked by", Refs: detail.BlockedBy},
		{Label: "Blocks", Refs: detail.Blocks},
		{Label: "Related", Refs: detail.Related},
		{Label: "Children", Refs: detail.Children},
	}
	if parent := detail.ParentGroupBrowser.Parent; strings.TrimSpace(parent.ID) != "" {
		groups = append(groups, relationshipGroup{Label: "Parent", Refs: []domain.IssueReference{parent}})
	}

	seen := make(map[string]struct{}, len(detail.BlockedBy)+len(detail.Blocks)+len(detail.Related)+len(detail.Children)+len(browserItems))
	out := make([]relationshipGroup, 0, len(groups))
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
		out = append(out, relationshipGroup{Label: group.Label, Refs: filtered})
	}

	return out
}

// renderRelationshipGroups draws each group that holds a relation under a
// list divider that names it and its count. The skeleton cannot know which
// group is empty, so it draws every group with one skeleton row.
func renderRelationshipGroups(groups []relationshipGroup, marks refMarks, width int, skeleton bool, skeletonPhase int) []string {
	out := make([]string, 0, 32)
	if skeleton {
		for _, group := range groups {
			out = append(out, styles.ListDivider(width, group.Label+" · "+issuerow.SkeletonGlyph, group.Label))
			out = append(out, issuerow.RenderCompactSkeleton(issuerow.SkeletonOpts{
				Width:  width,
				Seed:   len(out),
				Phase:  skeletonPhase,
				Styled: true,
			})[0])
		}
		return out
	}

	cursorIssueID := strings.TrimSpace(marks.cursor)
	cursorMatched := false
	for _, group := range keptGroups(groups) {
		ordered := orderedReferences(group.Refs)
		out = append(out, styles.ListDivider(width, fmt.Sprintf("%s · %d", group.Label, len(ordered)), group.Label))
		for _, ref := range ordered {
			isCursor := !cursorMatched && cursorIssueID != "" && ref.ID == cursorIssueID
			if isCursor {
				cursorMatched = true
			}
			out = append(out, renderReferenceRow(ref, width, isCursor, marks.hover != "" && ref.ID == marks.hover))
		}
	}
	if len(out) == 0 {
		gutter, _ := styles.SelectionPrefix(false, false)
		return []string{lipgloss.NewStyle().Foreground(styles.TextMutedColor).Render(textutil.TruncateString(gutter+noDependencies, width))}
	}
	return out
}

// relationCount is the relations among refs, the lines dependencyLineRefs
// gives: a line with an ID.
func relationCount(refs []string) int {
	count := 0
	for _, ref := range refs {
		if ref != "" {
			count++
		}
	}
	return count
}

// DependencyRefLineIndex returns the zero-based line index of the
// browserItems[refIndex] entry within the rendered dependency pane line list
// (as produced by renderDependenciesPaneLines). Returns -1 if refIndex is out
// of range or if browserItems is empty.
//
// The dependency pane renders each group that holds a relation under a
// divider line. This function mirrors that structure to compute the line
// position without allocating rendered strings.
func DependencyRefLineIndex(refIndex int, browserItems []domain.IssueReference, detail domain.IssueDetail) int {
	if refIndex < 0 || len(browserItems) == 0 || refIndex >= len(browserItems) {
		return -1
	}
	targetID := strings.TrimSpace(browserItems[refIndex].ID)
	if targetID == "" {
		return -1
	}

	for line, refID := range dependencyLineRefs(dependencyGroups(detail, browserItems)) {
		if refID != "" && strings.TrimSpace(refID) == targetID {
			return line
		}
	}
	return -1
}

// DependencyLineRelations is the index in browserItems of the relation the
// Dependencies pane draws on each line, -1 for a group divider and for a line
// that draws again a relation drawn above it. It is DependencyRefLineIndex
// for every relation at once, from one build of the groups.
func DependencyLineRelations(browserItems []domain.IssueReference, detail domain.IssueDetail) []int {
	firstIndex := make(map[string]int, len(browserItems))
	for idx, ref := range browserItems {
		id := strings.TrimSpace(ref.ID)
		if _, seen := firstIndex[id]; id != "" && !seen {
			firstIndex[id] = idx
		}
	}
	lines := dependencyLineRefs(dependencyGroups(detail, browserItems))
	owner := make([]int, len(lines))
	for line, refID := range lines {
		owner[line] = -1
		id := strings.TrimSpace(refID)
		if idx, ok := firstIndex[id]; ok {
			owner[line] = idx
			delete(firstIndex, id)
		}
	}
	return owner
}

// renderReferenceRow renders a single dependency reference row.
//
// isCursor marks the movable selection row (↑/↓ moves it; Enter commits the load).
// It is rendered with the app-wide selection gutter via issuerow Selected=true —
// byte-identical to the cursor on the board and in the search, so the one
// marker the user moves looks the same everywhere. The currently-viewed issue is never
// in this list (it is excluded when the browser panel is assembled), so it needs no
// marker here — it lives in the Content/Details panes.
func renderReferenceRow(ref domain.IssueReference, width int, isCursor, isHover bool) string {
	return issuerow.RenderReferenceCompact(issuerow.ReferenceRenderConfig{
		Issue:    ref,
		Selected: isCursor,
		Hovered:  isHover,
		Width:    width,
		Styled:   true,
	})
}
