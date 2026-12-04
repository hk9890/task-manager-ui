package detail

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

type metadataField struct {
	label string
	value string
	// session is the agent a row of the Agents group stands for; "" on
	// every other row.
	session string
}

type metadataGroup struct {
	title  string
	fields []metadataField
	labels []string
	// valueFirst draws each field as its value, padded, then its label,
	// so the pane width cuts a long label and not the value.
	valueFirst bool
}

func renderMetadataRail(detail domain.IssueDetail, width int) []string {
	lines, _ := renderMetadataGroups(metadataGroups(detail), width)
	return lines
}

// renderMetadataGroups draws each group under a list divider and its fields
// as one table: the label muted and padded to the widest label of the pane,
// two spaces, then the value. It reports for each line the session of the
// agent it stands for, "" for a line that stands for none.
func renderMetadataGroups(groups []metadataGroup, width int) (lines, sessions []string) {
	if len(groups) == 0 || width < 1 {
		return nil, nil
	}

	labelWidth := 0
	for _, group := range groups {
		if group.valueFirst {
			continue
		}
		for _, field := range group.fields {
			labelWidth = max(labelWidth, lipgloss.Width(displaytext.OneLine(field.label)))
		}
	}
	muted := lipgloss.NewStyle().Foreground(styles.TextMutedColor)
	primary := lipgloss.NewStyle().Foreground(styles.TextPrimaryColor)
	gutter, _ := styles.SelectionPrefix(false, false)

	out := make([]string, 0, 24)
	sessions = make([]string, 0, 24)
	add := func(line, session string) {
		out = append(out, line)
		sessions = append(sessions, session)
	}
	for _, group := range groups {
		if group.title != "" {
			add(styles.ListDivider(width, group.title), "")
		}

		if group.valueFirst {
			valueWidth := 0
			for _, field := range group.fields {
				valueWidth = max(valueWidth, lipgloss.Width(field.value))
			}
			for _, field := range group.fields {
				add(renderMetadataPrefixedLine(textutil.PadToWidth(field.value, valueWidth)+"  "+field.label, width), field.session)
			}
		} else {
			for _, field := range group.fields {
				label := textutil.PadToWidth(displaytext.OneLine(field.label), labelWidth)
				line := gutter + muted.Render(label) + "  " + primary.Render(displaytext.OneLine(field.value))
				add(textutil.TruncateString(line, width), field.session)
			}
		}

		for _, label := range group.labels {
			add(renderMetadataPrefixedLine("• "+label, width), "")
		}
	}

	return out, sessions
}

func renderMetadataPrefixedLine(content string, width int) string {
	gutter, _ := styles.SelectionPrefix(false, false)
	return textutil.TruncateString(gutter+displaytext.OneLine(content), width)
}

func metadataFields(detail domain.IssueDetail) []metadataField {
	groups := metadataGroups(detail)
	fields := make([]metadataField, 0, 16)
	for _, group := range groups {
		fields = append(fields, group.fields...)
	}
	return fields
}

func metadataGroups(detail domain.IssueDetail) []metadataGroup {
	summary := detail.Summary
	groups := make([]metadataGroup, 0, 6)

	core := metadataGroup{title: "Core"}
	core.fields = append(core.fields,
		metadataField{label: "Type", value: emptyFallback(summary.Type, "(unknown)")},
		metadataField{label: "Status", value: emptyFallback(summary.Status, "(unknown)")},
		metadataField{label: "Priority", value: formatPriority(summary.Priority)},
	)
	groups = append(groups, core)

	ownership := metadataGroup{title: "Ownership"}
	if assignee := strings.TrimSpace(summary.Assignee); assignee != "" {
		ownership.fields = append(ownership.fields, metadataField{label: "Assignee", value: assignee})
	}
	if creator := strings.TrimSpace(detail.Creator); creator != "" {
		ownership.fields = append(ownership.fields, metadataField{label: "Owner", value: creator})
	}
	if len(ownership.fields) > 0 {
		groups = append(groups, ownership)
	}

	timeGroup := metadataGroup{title: "Time"}
	if !summary.CreatedAt.IsZero() {
		timeGroup.fields = append(timeGroup.fields, metadataField{label: "Created", value: FormatTime(summary.CreatedAt)})
	}
	if !summary.UpdatedAt.IsZero() {
		timeGroup.fields = append(timeGroup.fields, metadataField{label: "Updated", value: FormatTime(summary.UpdatedAt)})
	}
	if !summary.CreatedAt.IsZero() && !detail.ClosedAt.IsZero() {
		timeGroup.fields = append(timeGroup.fields, metadataField{label: "Duration", value: formatDuration(summary.CreatedAt, detail.ClosedAt)})
	}
	if len(timeGroup.fields) > 0 {
		groups = append(groups, timeGroup)
	}

	closeGroup := metadataGroup{title: "Close"}
	if !detail.ClosedAt.IsZero() {
		closeGroup.fields = append(closeGroup.fields, metadataField{label: "Closed", value: FormatTime(detail.ClosedAt)})
	}
	if reason := strings.TrimSpace(detail.CloseReason); reason != "" {
		closeGroup.fields = append(closeGroup.fields, metadataField{label: "Reason", value: reason})
	}
	if len(closeGroup.fields) > 0 {
		groups = append(groups, closeGroup)
	}

	// The link labels are hidden: the Agents group shows what they link.
	if labels := renderLabelLines(agent.VisibleLabels(summary.Labels)); len(labels) > 0 {
		groups = append(groups, metadataGroup{title: "Labels", labels: labels})
	}

	return groups
}

// agentsGroup is the agents linked to the issue, one field each, and false
// when there is none. A field is the agent's status and then its name, so a
// long name is cut and the status stays; what it does is on the Agents tab.
// The agent host writes every name, so each is cleaned before it is drawn.
func agentsGroup(agents []agent.Agent) (metadataGroup, bool) {
	if len(agents) == 0 {
		return metadataGroup{}, false
	}
	group := metadataGroup{title: "Agents", valueFirst: true}
	for _, a := range agents {
		group.fields = append(group.fields, metadataField{
			label:   displaytext.OneLine(a.Title()),
			value:   agent.StatusWord(a.Status),
			session: a.Session,
		})
	}
	return group, true
}

func renderLabelLines(labels []string) []string {
	if len(labels) == 0 {
		return nil
	}

	trimmed := make([]string, 0, len(labels))
	for _, label := range labels {
		if text := strings.TrimSpace(label); text != "" {
			trimmed = append(trimmed, text)
		}
	}
	if len(trimmed) == 0 {
		return nil
	}

	sort.Strings(trimmed)
	return trimmed
}

func formatDuration(start, end time.Time) string {
	delta := end.Sub(start)
	if delta < 0 {
		delta = -delta
	}

	totalMinutes := int(delta / time.Minute)
	days := totalMinutes / (24 * 60)
	hours := (totalMinutes % (24 * 60)) / 60
	minutes := totalMinutes % 60

	parts := make([]string, 0, 3)
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%dm", minutes))
	}
	if len(parts) == 0 {
		return "0m"
	}

	return strings.Join(parts, " ")
}

func orderedReferences(refs []domain.IssueReference) []domain.IssueReference {
	ordered := append([]domain.IssueReference(nil), refs...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].ID < ordered[j].ID
	})
	return ordered
}
