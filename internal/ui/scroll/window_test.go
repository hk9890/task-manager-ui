package scroll

import (
	"slices"
	"testing"
)

func TestEnsureVisible(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		offset int
		sel    int
		window int
		want   int
	}{
		// sel is already visible — offset unchanged
		{name: "sel inside window stays", offset: 5, sel: 7, window: 5, want: 5},
		{name: "sel at window top stays", offset: 5, sel: 5, window: 5, want: 5},
		{name: "sel at window bottom stays", offset: 5, sel: 9, window: 5, want: 5},

		// sel above current offset — slide window up to sel
		{name: "sel above window slides up", offset: 10, sel: 3, window: 5, want: 3},
		{name: "sel at 0 above offset slides to 0", offset: 5, sel: 0, window: 5, want: 0},

		// sel below window bottom — slide window down so sel is last visible
		{name: "sel below window slides down", offset: 5, sel: 12, window: 5, want: 8},
		{name: "sel exactly at window bottom plus 1", offset: 0, sel: 5, window: 5, want: 1},

		// edge: window = 1
		{name: "window 1 sel matches offset", offset: 3, sel: 3, window: 1, want: 3},
		{name: "window 1 sel above slides up", offset: 3, sel: 1, window: 1, want: 1},
		{name: "window 1 sel below slides down", offset: 3, sel: 5, window: 1, want: 5},

		// edge: window <= 0 treated as 1
		{name: "window 0 treated as 1", offset: 0, sel: 3, window: 0, want: 3},
		{name: "window negative treated as 1", offset: 0, sel: 2, window: -5, want: 2},

		// edge: sel = 0
		{name: "sel 0 offset 0 window 5", offset: 0, sel: 0, window: 5, want: 0},
		{name: "sel 0 above offset 3", offset: 3, sel: 0, window: 5, want: 0},

		// edge: large list, sel at end
		{name: "sel at end of large list", offset: 0, sel: 99, window: 10, want: 90},

		// edge: negative inputs clamped
		{name: "negative offset clamped to 0", offset: -5, sel: 2, window: 5, want: 0},
		{name: "negative sel clamped to 0", offset: 5, sel: -1, window: 5, want: 0},

		// window >= list size scenarios (offset stays 0)
		{name: "window >= total items", offset: 0, sel: 4, window: 100, want: 0},

		// sel exactly at offset+window
		{name: "sel exactly at offset+window boundary", offset: 5, sel: 10, window: 5, want: 6},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := EnsureVisible(tc.offset, tc.sel, tc.window)
			if got != tc.want {
				t.Errorf("EnsureVisible(%d, %d, %d) = %d, want %d",
					tc.offset, tc.sel, tc.window, got, tc.want)
			}
		})
	}
}

func TestSlice(t *testing.T) {
	t.Parallel()

	lines := []string{"a", "b", "c", "d", "e"}
	cases := []struct {
		name           string
		lines          []string
		offset, height int
		want           []string
		earlier, more  int
	}{
		{"the top of a long list counts the rest as more", lines, 0, 2, []string{"a", "b"}, 0, 3},
		{"a middle window counts both sides", lines, 2, 2, []string{"c", "d"}, 2, 1},
		{"the end counts only earlier", lines, 3, 2, []string{"d", "e"}, 3, 0},
		{"an offset past the end is clamped to the last window", lines, 9, 2, []string{"d", "e"}, 3, 0},
		{"a negative offset is clamped to the top", lines, -4, 2, []string{"a", "b"}, 0, 3},
		{"a list that fits is padded and counts nothing", lines[:2], 1, 4, []string{"a", "b", "", ""}, 0, 0},
		{"no lines is a blank window", nil, 0, 2, []string{"", ""}, 0, 0},
		{"no height is no window", lines, 0, 0, nil, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			window, earlier, more := Slice(tc.lines, tc.offset, tc.height)
			if !slices.Equal(window, tc.want) || earlier != tc.earlier || more != tc.more {
				t.Fatalf("Slice(%q, %d, %d) = %q, %d, %d; want %q, %d, %d",
					tc.lines, tc.offset, tc.height, window, earlier, more, tc.want, tc.earlier, tc.more)
			}
		})
	}
}
