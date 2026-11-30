package visual

import (
	"testing"
	"time"
)

func TestPaneFanFollowsScreenPosition(t *testing.T) {
	screen := FanRect{Width: 120, Height: 32}
	widths := []int{10, 10, 10, 10, 10, 10, 10, 10}
	for _, test := range []struct {
		name      string
		pane      FanRect
		start     FanPoint
		direction FanDirection
		corner    rune
	}{
		{"top right", FanRect{60, 0, 60, 15}, FanPoint{66, 14}, FanRight, '╭'},
		{"top left", FanRect{0, 0, 59, 15}, FanPoint{52, 14}, FanLeft, '╮'},
		{"bottom right", FanRect{60, 16, 60, 16}, FanPoint{66, 16}, FanRight, '╰'},
		{"bottom left", FanRect{0, 16, 59, 16}, FanPoint{52, 16}, FanLeft, '╯'},
		{"bottom row", FanRect{0, 16, 120, 16}, FanPoint{60, 16}, FanDown, 0},
		{"top row", FanRect{0, 0, 120, 16}, FanPoint{60, 15}, FanUp, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			layout := PaneFan(screen, test.pane, widths, len(widths)/2)
			if layout.Direction != test.direction || len(layout.Connector) == 0 || layout.Connector[0].FanPoint != test.start {
				t.Fatalf("wrong direction or origin: %+v", layout)
			}
			corner := false
			for i, cell := range layout.Connector {
				if i == 0 {
					if cell.Glyph != '┬' && cell.Glyph != '┴' {
						t.Fatal("expected a junction at the pane border")
					}
					continue
				}
				p := test.pane
				if cell.X <= p.X || cell.X >= p.X+p.Width-1 || cell.Y <= p.Y || cell.Y >= p.Y+p.Height-1 {
					t.Fatalf("connector should stay inside the pane border: %+v", cell)
				}
				corner = corner || cell.Glyph == test.corner
				if test.corner != 0 && cell.Glyph == '│' && cell.X != test.start.X {
					t.Fatalf("vertical stem should stay along the inside edge: %+v", cell)
				}
				if test.corner == 0 && (cell.X != test.start.X || cell.Glyph != '│') {
					t.Fatalf("full-width row should have a straight connector: %+v", cell)
				}
			}
			if test.corner != 0 && !corner {
				t.Fatalf("missing corner %q", test.corner)
			}
			if test.corner != 0 {
				first, last := layout.Connector[0], layout.Connector[len(layout.Connector)-1]
				edge := test.pane.X
				if test.direction == FanLeft {
					edge += test.pane.Width - 1
				}
				if absFan(first.X-edge) != absFan(last.X-first.X) {
					t.Fatal("the inner margin must equal the length after the corner")
				}
			}
			if test.corner == 0 {
				var left, right int
				for _, option := range layout.Options {
					if option.X+option.Width <= test.start.X {
						left++
					}
					if option.X > test.start.X {
						right++
					}
				}
				if left == 0 || right == 0 || len(layout.Options) != len(widths) {
					t.Fatalf("expected options on both sides, got %+v", layout.Options)
				}
			}
		})
	}
}

func TestFanDirectionMapsSelectionAndLevels(t *testing.T) {
	for _, test := range []struct{ direction, previous, next, back FanDirection }{
		{FanRight, FanUp, FanDown, FanLeft},
		{FanLeft, FanUp, FanDown, FanRight},
		{FanDown, FanLeft, FanRight, FanUp},
		{FanUp, FanLeft, FanRight, FanDown},
	} {
		d := test.direction
		if d.Action(test.previous) != FanPrevious || d.Action(test.next) != FanNext ||
			d.Action(test.back) != FanBack || d.Action(d) != FanEnter {
			t.Fatalf("invalid arrow mapping for direction %v", d)
		}
	}
}

func TestFanEndsKeepListOrderWhileWrapAnimates(t *testing.T) {
	screen := FanRect{Width: 80, Height: 30}
	widths := []int{6, 6, 6, 6, 6}
	for _, selected := range []int{0, len(widths) - 1} {
		layout := PaneFan(screen, screen, widths, selected)
		for _, option := range layout.Options {
			if option.Distance != option.Index-selected {
				t.Fatalf("option %d should stay on its original side of %d", option.Index, selected)
			}
		}
	}
	now := time.Now()
	wrap := FanWrap{From: 4, To: 0, Started: now}
	if !wrap.Active(now) || wrap.Selection(now) != 4 || wrap.Selection(now.Add(FanWrapDuration/2)) != 2 ||
		wrap.Active(now.Add(FanWrapDuration)) || wrap.Selection(now.Add(FanWrapDuration)) != 0 {
		t.Fatal("the wrap should travel from the end back through the list to the first option")
	}
}

func TestMiddlePanesOpenSideways(t *testing.T) {
	screen := FanRect{Width: 120, Height: 48}
	for _, test := range []struct {
		pane      FanRect
		direction FanDirection
	}{
		{FanRect{0, 16, 59, 15}, FanLeft},
		{FanRect{60, 16, 60, 15}, FanRight},
		{FanRect{40, 0, 39, 23}, FanRight},
		{FanRect{40, 24, 39, 24}, FanLeft},
	} {
		layout := PaneFan(screen, test.pane, []int{8, 8, 8}, 1)
		if layout.Direction != test.direction || len(layout.Connector) < 2 {
			t.Fatalf("middle pane should open sideways: %+v", layout)
		}
		start := layout.Connector[0]
		want := test.pane.X
		if test.direction == FanLeft {
			want = test.pane.X + test.pane.Width - 1
		}
		if start.X != want {
			t.Fatalf("expected inset origin at %d, got %d", want, start.X)
		}
		for _, cell := range layout.Connector {
			if cell.Y != start.Y {
				t.Fatalf("middle pane connector should be straight: %+v", cell)
			}
		}
	}
}

func TestFanShadeHasOneClearAndOneFadedRow(t *testing.T) {
	pane := FanRect{Width: 40, Height: 20}
	layout := FanLayout{Options: []FanOption{{FanPosition: FanPosition{X: 6, Y: 9}, Width: 20}}}
	regions := layout.ShadeRegions()
	for _, test := range []struct {
		x, y int
		want float64
	}{
		{12, 8, 1}, {12, 7, .5}, {12, 6, 0},
		{12, 10, 1}, {12, 11, .5}, {12, 12, 0},
		{5, 9, 1}, {4, 9, .5}, {3, 9, 0},
		{26, 9, 1}, {27, 9, .5}, {28, 9, 0},
	} {
		if got := FanShade(test.x, test.y, pane, regions); got != test.want {
			t.Fatalf("shade at (%d, %d) = %v, want %v", test.x, test.y, got, test.want)
		}
	}
}

func TestFanShadeBalancesEndsWhenSelectionMoves(t *testing.T) {
	pane := FanRect{Width: 60, Height: 24}
	widths := []int{7, 18, 8, 15, 12}
	for selected := range widths {
		layout := PaneFan(pane, pane, widths, selected)
		top, bottom := layout.Options[0].Y, layout.Options[len(layout.Options)-1].Y
		regions := layout.ShadeRegions()
		for offset, want := range []float64{1, .5, 0} {
			for x := range widths[1] {
				topX := layout.Options[0].shade.X + x
				bottomX := layout.Options[len(layout.Options)-1].shade.X + x
				above := FanShade(topX, top-offset-1, pane, regions)
				below := FanShade(bottomX, bottom+offset+1, pane, regions)
				if above != want || below != want {
					t.Fatalf("selection %d, column %d, offset %d: got %v above and %v below, want %v", selected, x, offset+1, above, below, want)
				}
			}
		}
	}
}

func TestFanShadeFollowsCurveAndIncludesHiddenLongestOption(t *testing.T) {
	pane := FanRect{X: 10, Y: 10, Width: 60, Height: 14}
	layout := PaneFan(pane, pane, []int{6, 8, 7, 6, 8, 6, 8, 7, 30}, 0)
	first := layout.Options[0]
	last := layout.Options[len(layout.Options)-1]
	if last.Index >= 8 || first.shade.Width != 30 || last.shade.Width != 30 {
		t.Fatal("all visible rows must reserve the width of the hidden longest option")
	}
	if first.shade.X == last.shade.X {
		t.Fatal("the shadow should curve with the option positions")
	}
	regions := layout.ShadeRegions()
	if regions[0].X != first.X-1 || regions[len(layout.Options)-1].X != last.X-1 {
		t.Fatal("each shadow region should follow its option's horizontal offset")
	}
	for _, point := range []FanPoint{{10, 12}, {12, 10}, {12, 9}, {9, 12}, {70, 12}} {
		if FanShade(point.X, point.Y, pane, regions) != 0 {
			t.Fatalf("unexpected spill at %+v", point)
		}
	}
}
