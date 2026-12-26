package core

import (
	"time"

	"github.com/hk9890/task-manager-ui/internal/domain"
)

// AgeThreshold is one age marker: a divider drawn before the first issue
// whose last change is older than Age. The rows must already be ordered by
// UpdatedAt descending, so every issue below the divider is at least that old.
type AgeThreshold struct {
	Age   time.Duration
	Label string
	Short string
}

var ageThresholds = [...]AgeThreshold{
	{Age: 24 * time.Hour, Label: "older than 1 day", Short: "> 1 day"},
	{Age: 7 * 24 * time.Hour, Label: "older than 1 week", Short: "> 1 week"},
}

// AgeMarker is a divider to draw before the issue at index Before. Count is
// the number of issues at or after Before that carry a change date.
type AgeMarker struct {
	Threshold AgeThreshold
	Before    int
	Count     int
}

// AgeMarkers returns the dividers for rows at now, in the order they are drawn.
// Two markers may share the same Before index; they then stack. An issue with
// no change date is never counted as old: an unknown date is not evidence of
// age, so it neither places a divider nor counts below one.
func AgeMarkers(rows []domain.IssueSummary, now time.Time) []AgeMarker {
	markers := make([]AgeMarker, 0, len(ageThresholds))
	for _, threshold := range ageThresholds {
		for idx, issue := range rows {
			if !issue.UpdatedAt.IsZero() && now.Sub(issue.UpdatedAt) > threshold.Age {
				markers = append(markers, AgeMarker{Threshold: threshold, Before: idx, Count: datedFrom(rows, idx)})
				break
			}
		}
	}
	return markers
}

func datedFrom(rows []domain.IssueSummary, idx int) int {
	count := 0
	for _, issue := range rows[idx:] {
		if !issue.UpdatedAt.IsZero() {
			count++
		}
	}
	return count
}
