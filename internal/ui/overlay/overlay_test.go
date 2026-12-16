package overlay

import (
	"strings"
	"testing"
)

func TestPlace_MainRenderScenarios(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  Config
		fg   string
		bg   string
		want string
	}{
		{
			name: "plain text overlay on plain text background",
			cfg:  Config{Width: 10, Height: 3, Position: Center},
			fg:   "OK",
			bg:   "..........\n..........\n..........",
			want: "..........\n....OK....\n..........",
		},
		{
			name: "overlay wider than background handled gracefully",
			cfg:  Config{Width: 5, Height: 1, Position: Center},
			fg:   "LONGER",
			bg:   "abcde",
			want: "LONGER",
		},
		{
			name: "overlay taller than background handled gracefully",
			cfg:  Config{Width: 5, Height: 2, Position: Center},
			fg:   "12\n34\n56",
			bg:   "aaaaa",
			want: "a12aa\n 34  ",
		},
		{
			name: "empty overlay on empty background",
			cfg:  Config{Width: 0, Height: 0, Position: Center},
			fg:   "",
			bg:   "",
			want: "",
		},
		{
			name: "single-line overlay on multi-line background",
			cfg:  Config{Width: 8, Height: 4, Position: Bottom},
			fg:   "HI",
			bg:   "........\n........\n........\n........",
			want: "........\n........\n........\n...HI...",
		},
		{
			name: "multi-line overlay with varying line widths",
			cfg:  Config{Width: 8, Height: 4, Position: Center},
			fg:   "A\nBBBB\nCC",
			bg:   "........\n........\n........\n........",
			want: "..A.....\n..BBBB..\n..CC....\n........",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Place(tc.cfg, tc.fg, tc.bg)
			if got != tc.want {
				t.Fatalf("Place() mismatch\nwant:\n%q\ngot:\n%q", tc.want, got)
			}
		})
	}
}

func TestPlace_PositionVariantsAcrossBackgroundSizes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  Config
		bg   string
		want string
	}{
		{
			name: "center on 10x5",
			cfg:  Config{Width: 10, Height: 5, Position: Center},
			bg:   rect(10, 5, "."),
			want: "..........\n..........\n....XX....\n..........\n..........",
		},
		{
			name: "center on 7x3",
			cfg:  Config{Width: 7, Height: 3, Position: Center},
			bg:   rect(7, 3, "."),
			want: ".......\n..XX...\n.......",
		},
		{
			name: "bottom on 10x5",
			cfg:  Config{Width: 10, Height: 5, Position: Bottom},
			bg:   rect(10, 5, "."),
			want: "..........\n..........\n..........\n..........\n....XX....",
		},
		{
			name: "bottom on 7x3",
			cfg:  Config{Width: 7, Height: 3, Position: Bottom},
			bg:   rect(7, 3, "."),
			want: ".......\n.......\n..XX...",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Place(tc.cfg, "XX", tc.bg)
			if got != tc.want {
				t.Fatalf("Place() position mismatch\nwant:\n%q\ngot:\n%q", tc.want, got)
			}
		})
	}
}

func TestPlace_EdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  Config
		fg   string
		bg   string
		want string
	}{
		{
			name: "zero-width background",
			cfg:  Config{Width: 0, Height: 3, Position: Center},
			fg:   "X",
			bg:   "\n\n",
			want: "\nX\n",
		},
		{
			name: "zero-height background",
			cfg:  Config{Width: 5, Height: 0, Position: Center},
			fg:   "X",
			bg:   "",
			want: "  X",
		},
		{
			name: "overlay same size as background",
			cfg:  Config{Width: 4, Height: 2, Position: Center},
			fg:   "1111\n2222",
			bg:   "aaaa\nbbbb",
			want: "1111\n2222",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Place(tc.cfg, tc.fg, tc.bg)
			if got != tc.want {
				t.Fatalf("Place() edge-case mismatch\nwant:\n%q\ngot:\n%q", tc.want, got)
			}
		})
	}
}

func rect(width, height int, fill string) string {
	if height <= 0 {
		return ""
	}

	line := strings.Repeat(fill, width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = line
	}

	return strings.Join(lines, "\n")
}

// TestPlaceHaloBlanksARingAroundTheForeground: the cells one away from the
// foreground are blank, those beyond keep the background, and the ring stops
// at the edges of the screen. Without Halo nothing around it changes.
func TestPlaceHaloBlanksARingAroundTheForeground(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{
			name: "a ring of one cell, the rest kept",
			cfg:  Config{Width: 7, Height: 5, Position: At, X: 2, Y: 1, Halo: true},
			want: ".    ..\n. XX ..\n. XX ..\n.    ..\n.......",
		},
		{
			name: "clamped at the top left",
			cfg:  Config{Width: 7, Height: 5, Position: At, X: 0, Y: 0, Halo: true},
			want: "XX ....\nXX ....\n   ....\n.......\n.......",
		},
		{
			name: "clamped at the bottom right",
			cfg:  Config{Width: 7, Height: 5, Position: At, X: 5, Y: 3, Halo: true},
			want: ".......\n.......\n....   \n.... XX\n.... XX",
		},
		{
			name: "no halo",
			cfg:  Config{Width: 7, Height: 5, Position: At, X: 2, Y: 1},
			want: ".......\n..XX...\n..XX...\n.......\n.......",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := Place(tc.cfg, "XX\nXX", rect(7, 5, ".")); got != tc.want {
				t.Fatalf("Place() mismatch\nwant:\n%s\ngot:\n%s", tc.want, got)
			}
		})
	}
}

func TestOriginIsTheCellPlaceDrawsTheForegroundOn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  Config
		w, h int
		x, y int
	}{
		{name: "centred", cfg: Config{Width: 10, Height: 6, Position: Center}, w: 4, h: 2, x: 3, y: 2},
		{name: "centred rounds down", cfg: Config{Width: 11, Height: 7, Position: Center}, w: 4, h: 2, x: 3, y: 2},
		{name: "bottom", cfg: Config{Width: 10, Height: 6, Position: Bottom, PadY: 1}, w: 4, h: 2, x: 3, y: 3},
		{name: "at", cfg: Config{Width: 10, Height: 6, Position: At, X: 5, Y: 1}, w: 4, h: 2, x: 5, y: 1},
		{name: "wider than the screen", cfg: Config{Width: 3, Height: 1, Position: Center}, w: 6, h: 3, x: 0, y: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			x, y := Origin(tt.cfg, tt.w, tt.h)
			if x != tt.x || y != tt.y {
				t.Fatalf("Origin = %d, %d; want %d, %d", x, y, tt.x, tt.y)
			}
			fg := strings.TrimSuffix(strings.Repeat(strings.Repeat("#", tt.w)+"\n", tt.h), "\n")
			bg := strings.TrimSuffix(strings.Repeat(strings.Repeat(".", tt.cfg.Width)+"\n", tt.cfg.Height), "\n")
			lines := strings.Split(Place(tt.cfg, fg, bg), "\n")
			if got := strings.Index(lines[y], "#"); got != x {
				t.Fatalf("Place drew the foreground's first cell at column %d of row %d; Origin says %d", got, y, x)
			}
		})
	}
}
