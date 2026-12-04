package styles

import "testing"

// TestExtentNoteDropsEarlierThenShortensMoreThenGivesUp pins the bottom-border
// note at each room it can have: both sides, then the more alone, then "+N",
// then nothing; an issue count of zero on a side leaves that side out.
func TestExtentNoteDropsEarlierThenShortensMoreThenGivesUp(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		above, below int
		room         int
		want         string
	}{
		{name: "both sides", above: 3, below: 18, room: 19, want: "3 earlier · 18 more"},
		{name: "both sides, too narrow: more only", above: 3, below: 18, room: 18, want: "18 more"},
		{name: "both sides, narrower: plus", above: 3, below: 18, room: 6, want: "+18"},
		{name: "both sides, no room", above: 3, below: 18, room: 2, want: ""},
		{name: "more only", below: 18, room: 7, want: "18 more"},
		{name: "more only, narrow", below: 18, room: 6, want: "+18"},
		{name: "earlier only", above: 3, room: 9, want: "3 earlier"},
		{name: "earlier only, too narrow", above: 3, room: 8, want: ""},
		{name: "nothing outside the window", room: 40, want: ""},
	}
	for _, tc := range cases {
		if got := ExtentNote(tc.above, tc.below, tc.room); got != tc.want {
			t.Errorf("%s: note %q, want %q", tc.name, got, tc.want)
		}
	}
}
