package app

// The footer legend's fit rule, asserted at the widths that decide it. The
// app-level goldens render at 80, 120 and 180 only, so the widths where a hint
// is dropped were never exercised.
//
// Direct assertions rather than goldens: the property is which hints survive,
// and more snapshots would churn on every unrelated header or footer edit.

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	uidetail "github.com/hk9890/task-manager-ui/internal/ui/detail"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// footerSeparator stands between two hints of the legend, and footerCut ends
// a legend that dropped hints.
const (
	footerSeparator = " · "
	footerCut       = " …"
)

// TestFooterLegendDropsTrailingHintsRatherThanOverflow pins the legend's fit
// rule for every mode that has its own footer: a legend that does not fit loses
// hints from its end, whole, marks the drop, and never reaches past the
// terminal.
//
// One column too many is a footer the terminal wraps onto a second line, which
// the workspace height did not leave room for.
func TestFooterLegendDropsTrailingHintsRatherThanOverflow(t *testing.T) {
	t.Parallel()

	keys, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}

	for _, active := range []mode.ID{mode.Board, mode.Docs, mode.Agents, mode.Search, mode.Detail} {
		hints := footerHints(active, keys, footerState{})
		full := testui.Downsample(styles.KeyLegend(hints, 0))
		fullWidth := lipgloss.Width(full)
		if got := strings.Count(full, footerSeparator); got != len(hints)-1 {
			t.Fatalf("%s: the unbounded legend joins %d hints with %d separators: %q", active, len(hints), got, full)
		}

		// One column either side of the full legend decides whether its last
		// hint is drawn. The widths are derived from the rendered legend, not
		// from the hints, so the test measures what the operator sees.
		if got := testui.Downsample(styles.KeyLegend(hints, fullWidth)); got != full {
			t.Errorf("%s at width %d, exactly the legend's: got %q, want all of %q", active, fullWidth, got, full)
		}
		oneShort := testui.Downsample(styles.KeyLegend(hints, fullWidth-1))
		if got := strings.Count(oneShort, footerSeparator); got != len(hints)-2 {
			t.Errorf("%s at width %d, one short: %d separators, want the last hint and only it dropped: %q",
				active, fullWidth-1, got, oneShort)
		}

		previous := 0
		for width := 1; width <= fullWidth+5; width++ {
			legend := testui.Downsample(styles.KeyLegend(hints, width))
			if strings.Contains(legend, "\n") {
				t.Fatalf("%s at width %d: the legend takes more than one line: %q", active, width, legend)
			}
			cells := lipgloss.Width(legend)
			if cells > width {
				t.Fatalf("%s at width %d: the legend is %d cells wide: %q", active, width, cells, legend)
			}
			// Dropped from the end, whole: what is left is the start of the
			// full legend, and it ends on a hint or on the mark of the drop,
			// not on a separator. Only the first hint is cut, where not even
			// it fits.
			kept := strings.TrimSuffix(legend, footerCut)
			if first, _, _ := strings.Cut(full, footerSeparator); width < lipgloss.Width(first) {
				if !strings.HasSuffix(legend, "…") {
					t.Fatalf("%s at width %d: the first hint is not cut to fit: %q", active, width, legend)
				}
			} else if !strings.HasPrefix(full, kept) {
				t.Fatalf("%s at width %d: %q is not the start of %q", active, width, legend, full)
			} else if kept == legend && kept != full && lipgloss.Width(kept)+lipgloss.Width(footerCut) <= width {
				t.Fatalf("%s at width %d: the legend dropped hints and has room for the mark, but draws none: %q", active, width, legend)
			}
			if strings.HasSuffix(kept, strings.TrimRight(footerSeparator, " ")) {
				t.Fatalf("%s at width %d: the legend ends on a separator: %q", active, width, legend)
			}
			if cells < previous {
				t.Fatalf("%s: the legend shrank from %d to %d cells as the terminal grew to %d", active, previous, cells, width)
			}
			previous = cells
		}
		if previous != fullWidth {
			t.Errorf("%s: the widest legend drawn is %d cells, want the full %d", active, previous, fullWidth)
		}
	}
}

// TestFooterIsOneLineNoWiderThanTheTerminal renders the footer the shell
// draws, on every surface with a legend of its own, across the widths a
// terminal is resized through.
func TestFooterIsOneLineNoWiderThanTheTerminal(t *testing.T) {
	t.Parallel()

	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "Ready", "task", 1)
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices returned error: %v", err)
	}
	m := mustNewModel(t, services)

	for _, active := range []mode.ID{mode.Board, mode.Docs, mode.Agents, mode.Search, mode.Detail} {
		m.active = active
		for _, missing := range []bool{false, true} {
			m.projectRootMissing = missing
			for width := 1; width <= 200; width++ {
				m.width = width
				footer := testui.Downsample(m.renderFooter())
				if got := lipgloss.Height(footer); got != 1 {
					t.Fatalf("%s at width %d: the footer is %d lines: %q", active, width, got, footer)
				}
				if got := lipgloss.Width(footer); got > width {
					t.Fatalf("%s at width %d: the footer is %d cells wide: %q", active, width, got, footer)
				}
			}
		}
	}
}

// TestFooterKeepsTheLaunchersOffNoticeAtANarrowWidth pins where the notice
// stands: first, so the hints behind it are what a narrow terminal drops. At
// the end of the legend it was the first thing to go, on the one surface where
// the launch keys are pressed.
func TestFooterKeepsTheLaunchersOffNoticeAtANarrowWidth(t *testing.T) {
	t.Parallel()

	const notice = "launchers off: project path missing"

	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "Ready", "task", 1)
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices returned error: %v", err)
	}
	m := mustNewModel(t, services)
	m.active = mode.Detail
	m.projectRootMissing = true

	m.width = 200
	wide := testui.Downsample(m.renderFooter())
	if !strings.HasPrefix(wide, " "+notice+footerSeparator) {
		t.Fatalf("the notice does not lead the legend: %q", wide)
	}
	hints := footerHints(mode.Detail, m.keys, footerState{})
	if got := strings.Count(wide, footerSeparator); got != len(hints) {
		t.Fatalf("at width 200 the legend holds %d hints behind the notice, want all %d: %q", got, len(hints), wide)
	}

	// Room for the notice and one hint behind it, and no more.
	m.width = lipgloss.Width(notice) + 16
	narrow := testui.Downsample(m.renderFooter())
	if !strings.HasPrefix(narrow, " "+notice) {
		t.Fatalf("at width %d the notice is gone: %q", m.width, narrow)
	}
	if strings.Count(narrow, footerSeparator) >= strings.Count(wide, footerSeparator) {
		t.Fatalf("at width %d no hint was dropped: %q", m.width, narrow)
	}
	if !strings.HasPrefix(wide, strings.TrimSuffix(narrow, footerCut)) {
		t.Fatalf("at width %d the legend %q is not the start of %q", m.width, narrow, wide)
	}

	// The legend starts one cell in, so the notice needs that cell too.
	m.width = lipgloss.Width(notice) + 1
	if got := testui.Downsample(m.renderFooter()); got != " "+notice {
		t.Fatalf("at width %d, exactly the notice's: got %q, want %q", m.width, got, " "+notice)
	}

	// The notice belongs to Detail: no other surface launches anything.
	m.active = mode.Board
	m.width = 200
	if got := testui.Downsample(m.renderFooter()); strings.Contains(got, notice) {
		t.Fatalf("the board's legend carries the notice: %q", got)
	}
}

// TestTheSearchLegendFollowsTheQueryAndTheTabKeysComeLast: Escape is named for
// what it does now, clear with a query and back without one; the scope key is
// named scope, because the column title names the scope; and the tab keys come
// last, because the tab strip names the tabs.
func TestTheSearchLegendFollowsTheQueryAndTheTabKeysComeLast(t *testing.T) {
	t.Parallel()

	keys, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}

	for _, tc := range []struct {
		query bool
		want  string
	}{
		{query: true, want: "esc clear"},
		{query: false, want: "esc back"},
	} {
		legend := testui.Downsample(styles.KeyLegend(footerHints(mode.Search, keys, footerState{searchQuery: tc.query}), 0))
		if !strings.Contains(legend, tc.want) || !strings.Contains(legend, "ctrl+t scope") {
			t.Errorf("query %v: legend = %q, want %q and %q", tc.query, legend, tc.want, "ctrl+t scope")
		}
	}

	for _, active := range []mode.ID{mode.Docs, mode.Agents, mode.Search} {
		hints := footerHints(active, keys, footerState{})
		if last := hints[len(hints)-1]; last.Desc != "tabs" {
			t.Errorf("%s: the legend ends on %q, want the tab keys", active, last.Desc)
		}
	}

	docs := testui.Downsample(styles.KeyLegend(footerHints(mode.Docs, keys, footerState{}), styles.ScreenTextWidth(80)))
	if !strings.Contains(docs, "help") {
		t.Errorf("at 80 columns the Docs legend drops help: %q", docs)
	}
}

// TestTheDetailLegendFollowsTheFocusedPane: the legend says what the keys do
// in the focused pane. The edit and agent keys stand on their buttons on the
// ID line, so the legend leaves them out.
func TestTheDetailLegendFollowsTheFocusedPane(t *testing.T) {
	t.Parallel()

	keys, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}

	for _, tc := range []struct {
		focus     uidetail.FocusPane
		relations bool
		want      string
	}{
		{focus: uidetail.FocusPaneContent, want: "←→ panes · ↑↓ scroll · pgup/pgdown page · esc back · alt+a comment · alt+h help · ctrl+c quit · alt+y copy ID"},
		{focus: uidetail.FocusPaneDependencies, relations: true, want: "←→ panes · ↑↓ issues · enter open · esc back · alt+a comment · alt+h help · ctrl+c quit · alt+y copy ID"},
		// Without a relation the move keys and Enter do nothing in the pane.
		{focus: uidetail.FocusPaneDependencies, want: "←→ panes · esc back · alt+a comment · alt+h help · ctrl+c quit · alt+y copy ID"},
		{focus: uidetail.FocusPaneComments, want: "←→ panes · ↑↓ comments · enter edit · alt+d delete · esc back · alt+a comment · alt+h help · ctrl+c quit · alt+y copy ID"},
	} {
		state := footerState{detailFocus: tc.focus, detailRelations: tc.relations}
		if legend := testui.Downsample(styles.KeyLegend(footerHints(mode.Detail, keys, state), 0)); legend != tc.want {
			t.Errorf("focus %d, relations %v: legend = %q, want %q", tc.focus, tc.relations, legend, tc.want)
		}
	}
}

// TestTheDetailFooterReadsTheRelationsOfTheIssue: the shell tells the legend
// whether the Dependencies pane holds a relation.
func TestTheDetailFooterReadsTheRelationsOfTheIssue(t *testing.T) {
	t.Parallel()

	services, err := core.NewServices(fakes.NewTracked(), config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices returned error: %v", err)
	}
	m := mustNewModel(t, services)
	m.active = mode.Detail
	m.width = 200
	m.detail.FocusPane = uidetail.FocusPaneDependencies
	m.detail.Detail = domain.IssueDetail{Summary: domain.IssueSummary{ID: "tm-1", Title: "Main issue"}}
	if footer := testui.Downsample(m.renderFooter()); strings.Contains(footer, "↑↓ issues") || strings.Contains(footer, "enter open") {
		t.Errorf("an issue with no relation names the keys of a relation: %q", footer)
	}

	m.detail.BrowserItems = []domain.IssueReference{{ID: "tm-child", Title: "Child issue"}}
	if footer := testui.Downsample(m.renderFooter()); !strings.Contains(footer, "↑↓ issues") || !strings.Contains(footer, "enter open") {
		t.Errorf("an issue with a relation does not name the keys of a relation: %q", footer)
	}
}

// TestTheSearchFooterReadsTheQueryOfTheSearch: the shell tells the legend
// whether the store search holds a query.
func TestTheSearchFooterReadsTheQueryOfTheSearch(t *testing.T) {
	t.Parallel()

	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "Ready", "task", 1)
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices returned error: %v", err)
	}
	m := mustNewModel(t, services)
	m.active = mode.Search
	m.width = 200

	if got := testui.Downsample(m.renderFooter()); !strings.Contains(got, "esc back") {
		t.Errorf("without a query the legend is %q, want esc back", got)
	}
	m.search.SetQuery("login")
	if got := testui.Downsample(m.renderFooter()); !strings.Contains(got, "esc clear") {
		t.Errorf("with a query the legend is %q, want esc clear", got)
	}
}
