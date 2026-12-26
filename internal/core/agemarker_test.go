package core

import (
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/domain"
)

const day = 24 * time.Hour

var markerNow = time.Date(2026, 9, 11, 12, 0, 0, 0, time.UTC)

// rowsOfAge is rows whose last change lies the given durations before
// markerNow, in the order given: the caller keeps them descending.
func rowsOfAge(ages ...time.Duration) []domain.IssueSummary {
	rows := make([]domain.IssueSummary, len(ages))
	for i, age := range ages {
		rows[i].UpdatedAt = markerNow.Add(-age)
	}
	return rows
}

func TestAgeMarkersPlaceOneDividerPerCrossedThreshold(t *testing.T) {
	t.Parallel()

	undated := rowsOfAge(time.Hour, 8*day)
	undated = append(undated, domain.IssueSummary{ID: "tm-undated"})

	cases := []struct {
		name string
		rows []domain.IssueSummary
		want []AgeMarker
	}{
		{name: "all fresh", rows: rowsOfAge(time.Hour, 23*time.Hour), want: nil},
		{name: "crosses a day only", rows: rowsOfAge(time.Hour, 2*day),
			want: []AgeMarker{{Threshold: ageThresholds[0], Before: 1, Count: 1}}},
		{name: "crosses both", rows: rowsOfAge(time.Hour, 2*day, 3*day, 8*day, 30*day),
			want: []AgeMarker{{Threshold: ageThresholds[0], Before: 1, Count: 4}, {Threshold: ageThresholds[1], Before: 3, Count: 2}}},
		{name: "all stale stacks both at the top", rows: rowsOfAge(8*day, 9*day),
			want: []AgeMarker{{Threshold: ageThresholds[0], Before: 0, Count: 2}, {Threshold: ageThresholds[1], Before: 0, Count: 2}}},
		{name: "no change date is not old", rows: []domain.IssueSummary{{ID: "tm-0"}}, want: nil},
		{name: "no change date is not counted below a divider", rows: undated,
			want: []AgeMarker{{Threshold: ageThresholds[0], Before: 1, Count: 1}, {Threshold: ageThresholds[1], Before: 1, Count: 1}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AgeMarkers(tc.rows, markerNow)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d markers %+v, want %d %+v", len(got), got, len(tc.want), tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("marker %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}
