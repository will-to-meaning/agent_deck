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
		{"top right", FanRect{60, 0, 60, 15}, FanPoint{61, 13}, FanRight, '╭'},
		{"top left", FanRect{0, 0, 59, 15}, FanPoint{57, 13}, FanLeft, '╮'},
		{"bottom right", FanRect{60, 16, 60, 16}, FanPoint{61, 17}, FanRight, '╰'},
		{"bottom left", FanRect{0, 16, 59, 16}, FanPoint{57, 17}, FanLeft, '╯'},
		{"bottom row", FanRect{0, 16, 120, 16}, FanPoint{60, 17}, FanDown, 0},
		{"top row", FanRect{0, 0, 120, 16}, FanPoint{60, 14}, FanUp, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			layout := PaneFan(screen, test.pane, widths, len(widths)/2)
			if layout.Direction != test.direction || len(layout.Connector) == 0 || layout.Connector[0].FanPoint != test.start {
				t.Fatalf("wrong direction or origin: %+v", layout)
			}
			corner := false
			for _, cell := range layout.Connector {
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
