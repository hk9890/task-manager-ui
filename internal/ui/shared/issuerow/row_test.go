package issuerow

import (
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/theme"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/renderhelpers"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// plainLines strips the escapes from each line of a rendered row.
func plainLines(lines []string) []string {
	plain := make([]string, len(lines))
	for i, line := range lines {
		plain[i] = testui.AnsiEscapePattern.ReplaceAllString(line, "")
	}
	return plain
}

func TestRenderCompactSelectionAndMetadata(t *testing.T) {
	lines := RenderCompact(RenderConfig{
		Issue: domain.IssueSummary{
			ID:       "task-manager-ui-u5s",
			Title:    "Row renderer metadata",
			Type:     "task",
			Status:   "open",
			Priority: 1,
		},
		Selected: true,
		Width:    72,
	})

	if len(lines) != Height {
		t.Fatalf("expected %d lines, got %d: %q", Height, len(lines), lines)
	}
	if lines[0] != "▌ T Row renderer metadata" {
		t.Fatalf("expected the selection bar, the type and the title on the first line, got: %q", lines[0])
	}
	if lines[1] != "▌   P1 OPN task-manager-ui-u5s" {
		t.Fatalf("expected the selection bar and the metadata under the title, got: %q", lines[1])
	}
}

func TestRenderCompactKeepsMetadataWhenVeryNarrow(t *testing.T) {
	issue := domain.IssueSummary{
		ID:       "task-manager-ui-very-long-id",
		Title:    "Long title that should not fit",
		Type:     "feature",
		Status:   "in_progress",
		Priority: 0,
	}

	tests := []struct {
		width int
		want  []string
	}{
		// The ID keeps what is left of the second line.
		{width: 15, want: []string{"  F Long title…", "    P0 IP …g-id"}},
		// No cell is left for the ID: the row drops it and keeps the tokens.
		{width: 10, want: []string{"  F Long …", "    P0 IP"}},
	}

	for _, tc := range tests {
		lines := RenderCompact(RenderConfig{Issue: issue, Width: tc.width})

		if len(lines) != len(tc.want) || lines[0] != tc.want[0] || lines[1] != tc.want[1] {
			t.Errorf("width %d: got %q, want %q", tc.width, lines, tc.want)
		}
		for i, line := range lines {
			if lipgloss.Width(line) > tc.width {
				t.Errorf("width %d: line %d is %d cells wide: %q", tc.width, i, lipgloss.Width(line), line)
			}
		}
	}
}

func TestRenderCompactStyledIncludesANSI(t *testing.T) {
	testui.ForceTrueColor(t)

	lines := RenderCompact(RenderConfig{
		Issue: domain.IssueSummary{
			ID:       "task-manager-ui-u5s",
			Title:    "Styled row",
			Type:     "bug",
			Status:   "blocked",
			Priority: 0,
		},
		Selected: true,
		Width:    64,
		Styled:   true,
	})

	for i, line := range lines {
		if !strings.Contains(line, "\x1b[") {
			t.Fatalf("expected ANSI styling on line %d when Styled is true, got: %q", i, line)
		}
	}
	plain := plainLines(lines)
	if !strings.HasPrefix(plain[0], "▌ B Styled row") || !strings.HasPrefix(plain[1], "▌   P0 BLK task-manager-ui-u5s") {
		t.Fatalf("expected styled metadata to preserve token text, got: %q", plain)
	}
}

// TestRenderCompactStyledSelectedRowFillsItsWidth: the band and the selection
// bar are what join the two lines into one row, so a styled selected row is
// Width cells on both lines and carries the bar on both — under every glyph
// set, because an icon that measured two cells would push one line past the
// other.
func TestRenderCompactStyledSelectedRowFillsItsWidth(t *testing.T) {
	// Apply writes package variables, so this test is not parallel.
	t.Cleanup(func() {
		if err := styles.Apply("catppuccin-mocha", "unicode", colorprofile.TrueColor); err != nil {
			t.Fatalf("restore the initial styles: %v", err)
		}
	})
	testui.ForceTrueColor(t)

	issues := []domain.IssueSummary{
		{ID: "task-manager-ui-very-long-id", Title: strings.Repeat("A long title ", 12), Type: "feature", Status: "in_progress", Priority: 0},
		{ID: "TM-1", Title: "Short", Type: "not-a-type", Status: "not-a-status", Priority: 3},
	}

	for _, set := range theme.GlyphSets() {
		if err := styles.Apply("catppuccin-mocha", set, colorprofile.TrueColor); err != nil {
			t.Fatalf("Apply(%q): %v", set, err)
		}
		cursor := styles.Glyphs.Cursor + " "

		for _, issue := range issues {
			for width := 2; width <= 100; width++ {
				for _, status := range []agent.Status{"", agent.Running} {
					lines := RenderCompact(RenderConfig{Issue: issue, Selected: true, Styled: true, Width: width, Agent: status})
					if len(lines) != Height {
						t.Fatalf("%s, width %d: expected %d lines, got %d", set, width, Height, len(lines))
					}
					for i, line := range plainLines(lines) {
						if got := lipgloss.Width(line); got != width {
							t.Errorf("%s, %s, agent %q, width %d: line %d is %d cells wide: %q", set, issue.ID, status, width, i, got, line)
						}
						if !strings.HasPrefix(line, cursor) {
							t.Errorf("%s, %s, agent %q, width %d: line %d does not carry the selection bar: %q", set, issue.ID, status, width, i, line)
						}
					}
				}
			}
		}
	}
}

func TestCompactIDWidthUsesSharedBoundedRule(t *testing.T) {
	tests := []struct {
		width int
		want  int
	}{
		{width: 10, want: 7},
		{width: 45, want: 9},
		{width: 60, want: 12},
		{width: 200, want: 12},
	}

	for _, tc := range tests {
		if got := CompactIDWidth(tc.width); got != tc.want {
			t.Fatalf("CompactIDWidth(%d) = %d, want %d", tc.width, got, tc.want)
		}
	}
}

func TestRenderReferenceCompactNarrowWidthsRemainReadable(t *testing.T) {
	tests := []struct {
		name  string
		width int
	}{
		{name: "width 22", width: 22},
		{name: "width 24", width: 24},
		{name: "width 28", width: 28},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			line := RenderReferenceCompact(ReferenceRenderConfig{
				Issue: domain.IssueReference{
					ID:       "task-manager-ui-syf.3",
					Title:    "Add narrow related issue row renderer for left rail",
					Type:     "task",
					Priority: 3,
					Status:   "in_progress",
				},
				Selected: true,
				Width:    tc.width,
			})

			if strings.Contains(line, "\n") {
				t.Fatalf("expected one-line row at width %d, got %q", tc.width, line)
			}
			if lipgloss.Width(line) > tc.width {
				t.Fatalf("expected row width <= %d, got %d: %q", tc.width, lipgloss.Width(line), line)
			}
			if !strings.Contains(line, "T P3 I") {
				t.Fatalf("expected type/priority/status compact tokens at width %d, got %q", tc.width, line)
			}
			if !strings.Contains(line, "syf.3") {
				t.Fatalf("expected compact issue id token at width %d, got %q", tc.width, line)
			}
		})
	}
}

func TestRenderReferenceCompactSelectionDistinct(t *testing.T) {
	issue := domain.IssueReference{
		ID:       "task-manager-ui-9uk",
		Title:    "Selection contrast check",
		Type:     "bug",
		Priority: 1,
		Status:   "blocked",
	}

	selected := RenderReferenceCompact(ReferenceRenderConfig{Issue: issue, Selected: true, Styled: true, Width: 28})
	idle := RenderReferenceCompact(ReferenceRenderConfig{Issue: issue, Selected: false, Styled: true, Width: 28})

	if selected == idle {
		t.Fatalf("expected selected and unselected rows to differ, got selected=%q idle=%q", selected, idle)
	}

	selectedPlain := testui.AnsiEscapePattern.ReplaceAllString(selected, "")
	idlePlain := testui.AnsiEscapePattern.ReplaceAllString(idle, "")

	if !strings.HasPrefix(selectedPlain, "▌ ") {
		t.Fatalf("expected selected row indicator prefix, got %q", selectedPlain)
	}
	if !strings.HasPrefix(idlePlain, "  ") {
		t.Fatalf("expected unselected row idle prefix, got %q", idlePlain)
	}
}

// TestRenderCompactSkeletonWidth verifies that the skeleton is Height lines,
// each opts.Width cells wide, down to the widths where it degrades to bars.
func TestRenderCompactSkeletonWidth(t *testing.T) {
	testui.ForceTrueColor(t)

	for _, w := range []int{1, 4, 5, 11, 12, 30, 50, 80, 120, 200} {
		for seed := 0; seed < 6; seed++ {
			lines := RenderCompactSkeleton(SkeletonOpts{Width: w, Seed: seed, Styled: true})
			if len(lines) != Height {
				t.Fatalf("RenderCompactSkeleton(width=%d): %d lines, want %d", w, len(lines), Height)
			}
			for i, line := range lines {
				if got := lipgloss.Width(line); got != w {
					t.Errorf("RenderCompactSkeleton(width=%d, seed=%d): line %d lipgloss.Width=%d, want %d (line=%q)", w, seed, i, got, w, line)
				}
			}
		}
	}

	// No width draws nothing, and still takes the row's height.
	if lines := RenderCompactSkeleton(SkeletonOpts{Width: 0, Styled: true}); len(lines) != Height || strings.Join(lines, "") != "" {
		t.Errorf("RenderCompactSkeleton(width=0) = %q, want %d empty lines", lines, Height)
	}
}

// skeletonRuns counts the runs of glyph on each line of a skeleton row.
func skeletonRuns(lines []string, glyph string) []int {
	re := regexp.MustCompile(glyph + "+")
	runs := make([]int, len(lines))
	for i, line := range plainLines(lines) {
		runs[i] = len(re.FindAllString(line, -1))
	}
	return runs
}

// TestRenderCompactSkeletonSegmentStructure verifies that the skeleton row has
// the shape of a real one, every slot a bar: the type and the title on the
// first line, then the priority, the status and the ID on the second, and the
// status left out where the list implies it.
func TestRenderCompactSkeletonSegmentStructure(t *testing.T) {
	testui.ForceTrueColor(t)

	for _, styled := range []bool{false, true} {
		for _, tc := range []struct {
			implied bool
			want    []int
		}{
			{implied: false, want: []int{2, 3}},
			{implied: true, want: []int{2, 2}},
		} {
			lines := RenderCompactSkeleton(SkeletonOpts{Width: 80, Seed: 0, Styled: styled, ImpliedStatus: tc.implied})
			if got := skeletonRuns(lines, SkeletonGlyph); !slices.Equal(got, tc.want) {
				t.Errorf("styled %v, implied status %v: want %s runs %v, got %v in %q",
					styled, tc.implied, SkeletonGlyph, tc.want, got, plainLines(lines))
			}
			for _, line := range plainLines(lines) {
				if strings.Trim(line, " "+SkeletonGlyph) != "" {
					t.Errorf("a skeleton row draws %s bars alone, got %q", SkeletonGlyph, line)
				}
			}
		}
	}
}

// TestRenderCompactSkeletonSixDistinctTitleFills verifies that six successive
// Seed values produce six visibly different title bar widths.
func TestRenderCompactSkeletonSixDistinctTitleFills(t *testing.T) {
	re := regexp.MustCompile(SkeletonGlyph + "+")
	seen := make(map[int]bool)
	for seed := 0; seed < 6; seed++ {
		lines := RenderCompactSkeleton(SkeletonOpts{Width: 80, Seed: seed, Styled: false})
		// The first line holds the one-cell type bar, then the title bar.
		runs := re.FindAllString(lines[0], -1)
		if len(runs) != 2 || runs[0] != SkeletonGlyph {
			t.Fatalf("seed %d: expected a one-cell %s type bar and a title bar in %q", seed, SkeletonGlyph, lines[0])
		}
		seen[len([]rune(runs[1]))] = true
	}
	if len(seen) != 6 {
		t.Errorf("expected 6 distinct title bar widths across seeds 0-5, got %d: %v", len(seen), seen)
	}
}

// TestSkeletonGlyphConstants verifies the exported placeholder glyph constants.
func TestSkeletonGlyphConstants(t *testing.T) {
	if SkeletonGlyph != "░" {
		t.Errorf("SkeletonGlyph = %q; want %q (U+2591 LIGHT SHADE)", SkeletonGlyph, "░")
	}
}

// TestRenderCompactSkeletonPhaseCyclesColor verifies that:
//   - Phase 0 and Phase 1 produce different styled output (different ANSI sequences)
//   - All three phases (0, 1, 2) produce three distinct styled outputs
//   - Plain text (ANSI-stripped) is identical across phases for the same Width/Seed
func TestRenderCompactSkeletonPhaseCyclesColor(t *testing.T) {
	testui.ForceTrueColor(t)

	const width = 80
	const seed = 0

	outputs := make([]string, 3)
	plains := make([]string, 3)
	for phase := 0; phase < 3; phase++ {
		row := strings.Join(RenderCompactSkeleton(SkeletonOpts{Width: width, Seed: seed, Phase: phase, Styled: true}), "\n")
		outputs[phase] = row
		plains[phase] = testui.AnsiEscapePattern.ReplaceAllString(row, "")
	}

	// Plain text must be identical across all three phases.
	if plains[0] != plains[1] || plains[1] != plains[2] {
		t.Fatalf("plain text differs across phases: phase0=%q phase1=%q phase2=%q", plains[0], plains[1], plains[2])
	}

	// Styled output must differ between phase 0 and phase 1.
	if outputs[0] == outputs[1] {
		t.Fatalf("Phase 0 and Phase 1 styled output are identical — color cycling not working\noutput: %q", outputs[0])
	}

	// All three phases must produce three distinct styled outputs.
	seen := make(map[string]bool)
	for i, out := range outputs {
		if seen[out] {
			t.Fatalf("Phase %d styled output is not distinct from a previous phase\noutput: %q", i, out)
		}
		seen[out] = true
	}
	if len(seen) != 3 {
		t.Fatalf("expected 3 distinct styled outputs across Phase 0-2, got %d", len(seen))
	}
}

// TestRenderCompactGivesTheTitleEveryCellAfterTheType pins the title slot at
// its own boundary. This primitive serves both the board columns and the
// search results, so a one-off in the slot cuts a title that fits — or lets a
// row run past its width — on both surfaces at once.
//
// The title has the first line to itself after the gutter, the type and a
// space, so the slot is the same whether the row is styled or not.
func TestRenderCompactGivesTheTitleEveryCellAfterTheType(t *testing.T) {
	testui.ForceTrueColor(t)

	// Uppercase ID and lowercase title, so a lowercase rune is the title.
	issue := domain.IssueSummary{ID: "TM-1", Type: "task", Priority: 1, Status: "open"}
	const chrome = len("  T ")

	for _, styled := range []bool{false, true} {
		titleLine := func(width int, title string) string {
			row := issue
			row.Title = title
			return plainLines(RenderCompact(RenderConfig{Issue: row, Width: width, Styled: styled}))[0]
		}

		for width := chrome + 1; width <= 60; width++ {
			slot := width - chrome

			// A title of exactly the slot renders whole, and one rune longer
			// is truncated. A slot that is off by one fails one of the two.
			whole := strings.Repeat("z", slot)
			if got := titleLine(width, whole); got != "  T "+whole {
				t.Errorf("styled %v, width %d: a %d-rune title was not rendered whole: %q", styled, width, slot, got)
			}
			got := titleLine(width, whole+"z")
			if strings.Contains(got, whole+"z") || lipgloss.Width(got) != width || !strings.HasSuffix(got, "…") {
				t.Errorf("styled %v, width %d: a %d-rune title must be cut to the row width with an ellipsis: %q",
					styled, width, slot+1, got)
			}
		}

		// With no cell left for a title, the line is the type and nothing of
		// the title, and it stays inside the width.
		if got := titleLine(chrome, "zzzz"); strings.Contains(got, "z") || lipgloss.Width(got) > chrome {
			t.Errorf("styled %v, width %d: expected no title and no overflow, got %q", styled, chrome, got)
		}
	}
}

// A row whose issue a live agent works on draws the agent mark after the
// status, in the colour of the agent's status; the ID gives up the cells. A
// status the agent host does not map draws as idle.
func TestRenderCompactDrawsTheAgentMarkInTheColourOfItsStatus(t *testing.T) {
	testui.ForceTrueColor(t)

	issue := domain.IssueSummary{ID: "TM-1", Title: "Agent row", Type: "task", Status: "in_progress", Priority: 1}
	marks := map[agent.Status]string{}
	for _, status := range []agent.Status{agent.Running, agent.Idle, agent.NeedsYou, "starting"} {
		lines := RenderCompact(RenderConfig{Issue: issue, Width: 40, Styled: true, Agent: status})

		if got, want := strings.TrimRight(plainLines(lines)[1], " "), "    P1 IP ● TM-1"; got != want {
			t.Errorf("%s: second line = %q, want %q", status, got, want)
		}
		mark := styles.AgentStatusStyle(status).Render(styles.Glyphs.Agent)
		if !strings.Contains(lines[1], mark) {
			t.Errorf("%s: second line %q does not carry the mark %q", status, lines[1], mark)
		}
		marks[status] = mark
	}

	if marks[agent.Running] == marks[agent.Idle] ||
		marks[agent.Running] == marks[agent.NeedsYou] ||
		marks[agent.Idle] == marks[agent.NeedsYou] {
		t.Errorf("two statuses share a colour: %q", marks)
	}
	if marks["starting"] != marks[agent.Idle] {
		t.Errorf("an undocumented status draws %q, want the idle mark %q", marks["starting"], marks[agent.Idle])
	}

	if got := RenderCompact(RenderConfig{Issue: issue, Width: 40})[1]; strings.Contains(got, styles.Glyphs.Agent) {
		t.Errorf("a row with no agent draws the mark: %q", got)
	}
}

// A list whose every row has one status says it itself, so a row with that
// status leaves its status token out and the agent mark follows the priority.
// A row with another status, such as a blocked one in Not Ready, keeps it.
func TestRenderCompactLeavesOutTheStatusTheListImplies(t *testing.T) {
	testui.ForceTrueColor(t)

	tests := []struct {
		status, implied string
		agent           agent.Status
		want            string
	}{
		{status: "in_progress", implied: "in_progress", want: "    P1 TM-2"},
		{status: "in_progress", implied: "in_progress", agent: agent.Running, want: "    P1 ● TM-2"},
		{status: "closed", implied: "closed", want: "    P1 TM-2"},
		{status: "open", implied: "open", want: "    P1 TM-2"},
		{status: "blocked", implied: "open", want: "    P1 BLK TM-2"},
		{status: "in_progress", implied: "closed", want: "    P1 IP TM-2"},
		{status: "open", implied: "", want: "    P1 OPN TM-2"},
	}
	for _, tc := range tests {
		for _, styled := range []bool{false, true} {
			issue := domain.IssueSummary{ID: "TM-2", Title: "Implied", Type: "task", Status: tc.status, Priority: 1}
			lines := RenderCompact(RenderConfig{Issue: issue, Width: 40, Styled: styled, Agent: tc.agent, ImpliedStatus: tc.implied})
			if got := strings.TrimRight(plainLines(lines)[1], " "); got != tc.want {
				t.Errorf("styled %v, %s in a %q list, agent %q: second line = %q, want %q",
					styled, tc.status, tc.implied, tc.agent, got, tc.want)
			}
		}
	}
}

// foreground is the escape a run in c opens with.
func foreground(c color.Color) string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Foreground(c).Render("x"), "x")
	return on
}

// A closed row recedes: its title is drawn in the secondary text colour and
// its priority muted, whatever the priority. Selected, it is drawn as any
// other row, and an open row keeps its priority colour.
func TestRenderCompactClosedRowRecedesUnlessSelected(t *testing.T) {
	testui.ForceTrueColor(t)

	if styles.TextSecondaryColor == styles.IssuePriorityP1Color || styles.TextMutedColor == styles.IssuePriorityP1Color {
		t.Fatal("fixture: the receding roles share a colour with P1")
	}
	render := func(status string, selected bool) []string {
		issue := domain.IssueSummary{ID: "TM-3", Title: "Receding", Type: "task", Status: status, Priority: 1}
		return RenderCompact(RenderConfig{Issue: issue, Width: 40, Styled: true, Selected: selected})
	}
	recededTitle := foreground(styles.TextSecondaryColor) + "Receding"
	mutedPriority := foreground(styles.TextMutedColor) + "P1"
	p1 := foreground(styles.IssuePriorityP1Color) + "P1"

	closed := render("closed", false)
	if !strings.Contains(closed[0], recededTitle) {
		t.Errorf("closed row: title is not in the secondary text colour: %q", closed[0])
	}
	if !strings.Contains(closed[1], mutedPriority) {
		t.Errorf("closed row: priority is not muted: %q", closed[1])
	}

	for _, tc := range []struct {
		what  string
		lines []string
	}{
		{"open row", render("open", false)},
		{"selected closed row", render("closed", true)},
	} {
		if strings.Contains(tc.lines[0], recededTitle) {
			t.Errorf("%s: title recedes: %q", tc.what, tc.lines[0])
		}
		if !strings.Contains(tc.lines[1], p1) {
			t.Errorf("%s: priority is not in the P1 colour: %q", tc.what, tc.lines[1])
		}
	}
}

// On the selection band a priority that asks for no action takes the
// secondary text colour, and off it its own grey; a priority that asks for
// action keeps its colour on the band. The ID keeps the muted ID style on and
// off the band.
func TestRenderCompactSelectedRowLiftsTheQuietPriority(t *testing.T) {
	testui.ForceTrueColor(t)

	render := func(priority int, selected bool) string {
		issue := domain.IssueSummary{ID: "TM-4", Title: "Band", Type: "task", Status: "open", Priority: priority}
		return RenderCompact(RenderConfig{Issue: issue, Width: 40, Styled: true, Selected: selected})[1]
	}

	for _, priority := range []int{2, 3} {
		token := renderhelpers.CompactPriority(priority)
		if selected := render(priority, true); !strings.Contains(selected, foreground(styles.TextSecondaryColor)+token) {
			t.Errorf("P%d selected: the priority is not in the secondary text colour: %q", priority, selected)
		}
		unselected := render(priority, false)
		if !strings.Contains(unselected, styles.IssuePriorityStyle(priority).Render(token)) {
			t.Errorf("P%d unselected: the priority is not in its own colour: %q", priority, unselected)
		}
		for _, line := range []string{render(priority, true), unselected} {
			if !strings.Contains(line, styles.IssueIDMutedStyle.Render("TM-4")) {
				t.Errorf("P%d: the ID is not in the muted ID style: %q", priority, line)
			}
		}
	}

	if got := render(1, true); !strings.Contains(got, foreground(styles.IssuePriorityP1Color)+"P1") {
		t.Errorf("P1 selected: the priority lost its colour: %q", got)
	}
}
