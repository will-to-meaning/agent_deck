package visual

import (
	"math"
	"time"
)

// FanDirection describes the final segment of the connector.
type FanDirection int

const (
	FanRight FanDirection = iota
	FanLeft
	FanDown
	FanUp
)

type FanAction int

const (
	FanPrevious FanAction = iota
	FanNext
	FanEnter
	FanBack
)

// Action maps an arrow to selection or navigation relative to the connector.
func (d FanDirection) Action(arrow FanDirection) FanAction {
	if arrow == d {
		return FanEnter
	}
	if (d == FanRight && arrow == FanLeft) || (d == FanLeft && arrow == FanRight) ||
		(d == FanUp && arrow == FanDown) || (d == FanDown && arrow == FanUp) {
		return FanBack
	}
	if arrow == FanLeft || arrow == FanUp {
		return FanPrevious
	}
	return FanNext
}

type FanPoint struct{ X, Y int }

type FanCell struct {
	FanPoint
	Glyph rune
}

type FanOption struct {
	FanPosition
	Width int // Available display columns, including any truncation.
}

type FanLayout struct {
	Direction FanDirection
	Options   []FanOption
	Connector []FanCell
	Anchor    FanRect // Selected label, used to attach the next level.
}

// PaneFan starts just inside the edge of the pane nearest the center of the screen.
func PaneFan(screen, pane FanRect, widths []int, selected int) FanLayout {
	left, right := pane.X, pane.X+pane.Width-1
	top, bottom := pane.Y, pane.Y+pane.Height-1
	x, y := left+pane.Width/2, top+pane.Height/2
	cx, cy := screen.X+screen.Width/2, screen.Y+screen.Height/2
	if pane.Width >= screen.Width-1 && pane.Height < screen.Height-1 && pane.Height >= 5 {
		if y > cy {
			return layoutFan(pane, FanDown, FanPoint{x, top + 1}, FanPoint{x, top + 1}, widths, selected)
		}
		return layoutFan(pane, FanUp, FanPoint{x, bottom - 1}, FanPoint{x, bottom - 1}, widths, selected)
	}
	direction, edge := FanRight, left+1
	if right < cx || x < cx && right == cx {
		direction, edge = FanLeft, right-1
	}
	start := FanPoint{edge, y}
	turn := start
	fullHeight := pane.Height >= screen.Height-1
	central := left < cx && cx < right
	if !fullHeight && !central {
		if y < cy {
			start.Y = bottom - 1
		} else {
			start.Y = top + 1
		}
	} else if central && !fullHeight {
		start.Y = min(max(cy, top+2), bottom-2)
		turn = start
	}
	return layoutFan(pane, direction, start, turn, widths, selected)
}

// ChildFan attaches a new fan to the selected option. When a sideways fan
// would clip its labels, it opens above or below the option instead.
func ChildFan(pane FanRect, parent FanLayout, widths []int, selected int) FanLayout {
	anchor := parent.Anchor
	if anchor.Width == 0 {
		return PaneFan(pane, pane, widths, selected)
	}
	left, right := pane.X, pane.X+pane.Width-1
	y := anchor.Y
	x := anchor.X + anchor.Width/2
	before, after := anchor.X-left, right-(anchor.X+anchor.Width-1)
	longest := 0
	for _, width := range widths {
		longest = max(longest, width)
	}
	if parent.Direction == FanRight && after >= max(10, longest+7) {
		start := FanPoint{anchor.X + anchor.Width, y}
		return layoutFan(pane, FanRight, start, start, widths, selected)
	}
	if parent.Direction == FanLeft && before >= max(10, longest+7) {
		start := FanPoint{anchor.X - 1, y}
		return layoutFan(pane, FanLeft, start, start, widths, selected)
	}
	above, below := y-pane.Y, pane.Y+pane.Height-1-y
	if max(above, below) >= 4 && pane.Width >= 22 {
		dir, edge := FanDown, y+1
		if above > below {
			dir, edge = FanUp, y-1
		}
		// Keep enough room for labels on both sides of the vertical connector.
		center := min(max(x, left+min(12, pane.Width/3)), right-min(12, pane.Width/3))
		return layoutFan(pane, dir, FanPoint{x, edge}, FanPoint{center, edge}, widths, selected)
	}
	// On a very short pane, reuse its full width for the child level.
	dir, edge := FanRight, left
	if before > after {
		dir, edge = FanLeft, right
	}
	start := FanPoint{edge, y}
	return layoutFan(pane, dir, start, start, widths, selected)
}

func layoutFan(pane FanRect, direction FanDirection, start, turn FanPoint, widths []int, selected int) FanLayout {
	result := FanLayout{Direction: direction}
	if pane.Width < 5 || pane.Height < 3 || len(widths) == 0 {
		return result
	}
	selected = min(max(selected, 0), len(widths)-1)
	end := turn
	const horizontalStem = 6
	if direction == FanRight {
		end.X = min(turn.X+horizontalStem, pane.X+pane.Width-3)
	} else if direction == FanLeft {
		end.X = max(turn.X-horizontalStem, pane.X+2)
	}
	step := 1
	if direction == FanUp {
		step = -1
	}
	if direction == FanDown || direction == FanUp {
		room := pane.Y + pane.Height - 1 - turn.Y
		if direction == FanUp {
			room = turn.Y - pane.Y
		}
		end.Y += step * min(max(2, len(widths)), max(0, room-1))
	}
	for i, width := range widths {
		if width <= 0 {
			continue
		}
		d := i - selected
		distance := absFan(d)
		x, y := end.X, end.Y
		minX, maxX := pane.X+1, pane.X+pane.Width-1
		if direction == FanRight || direction == FanLeft {
			if distance > max(1, (pane.Height-1)/2) {
				continue
			}
			y += d
			radius := float64(max(1, (pane.Height-1)/2) + 1)
			curve := min(4, int(math.Round(2*(radius-math.Sqrt(radius*radius-float64(d*d))))))
			if direction == FanRight {
				minX = max(minX, end.X+2-curve)
			} else {
				maxX = min(maxX, end.X-1+curve)
			}
		} else if distance > 0 {
			if distance >= absFan(end.Y-turn.Y) {
				continue
			}
			y -= step * distance
			gap := 2 + min(distance-1, 3)
			if d < 0 {
				maxX = end.X - gap + 1
			} else {
				minX = end.X + gap
			}
		}
		if y < pane.Y || y >= pane.Y+pane.Height || maxX <= minX {
			continue
		}
		width = min(width, maxX-minX)
		x = minX
		if direction == FanLeft || (direction >= FanDown && d < 0) {
			x = maxX - width
		} else if direction >= FanDown && d == 0 {
			x = min(max(end.X-width/2, minX), maxX-width)
		}
		result.Options = append(result.Options, FanOption{FanPosition{i, x, y, d}, width})
		if d == 0 {
			result.Anchor = FanRect{x, y, width, 1}
		}
	}
	result.Connector = fanConnector(start, turn, end)
	if direction >= FanDown && len(result.Connector) > 0 && end.Y != turn.Y {
		result.Connector = result.Connector[:len(result.Connector)-1]
	}
	return result
}

func absFan(value int) int { return max(value, -value) }

func fanConnector(start, turn, end FanPoint) []FanCell {
	var points []FanPoint
	add := func(from, to FanPoint) {
		for p := from; p != to; {
			points = append(points, p)
			p.X += min(max(to.X-p.X, -1), 1)
			p.Y += min(max(to.Y-p.Y, -1), 1)
		}
	}
	add(start, turn)
	add(turn, end)
	points = append(points, end)
	line := make([]FanCell, len(points))
	for i, p := range points {
		var links int
		for _, neighbor := range []int{i - 1, i + 1} {
			if neighbor < 0 || neighbor >= len(points) {
				continue
			}
			q := points[neighbor]
			switch {
			case q.X < p.X:
				links |= 1
			case q.X > p.X:
				links |= 2
			case q.Y < p.Y:
				links |= 4
			case q.Y > p.Y:
				links |= 8
			}
		}
		glyph := '─'
		switch links {
		case 4, 8, 12:
			glyph = '│'
		case 5:
			glyph = '╯'
		case 6:
			glyph = '╰'
		case 9:
			glyph = '╮'
		case 10:
			glyph = '╭'
		}
		line[i] = FanCell{p, glyph}
	}
	return line
}

// ConnectorCells returns how many cells to draw from the anchor to the options.
func (f FanFrame) ConnectorCells(layout FanLayout) int {
	return int(math.Ceil(f.Connector * float64(len(layout.Connector))))
}

// FanFeather is the edge falloff around a menu's label and connector margins.
const FanFeather = 5

func (l FanLayout) ShadeRegions() []FanRect {
	regions := make([]FanRect, 0, len(l.Options)+len(l.Connector))
	for _, pos := range l.Options {
		regions = append(regions, FanRect{X: pos.X - 3, Y: pos.Y - 1, Width: pos.Width + 6, Height: 3})
	}
	for _, cell := range l.Connector {
		regions = append(regions, FanRect{X: cell.X - 1, Y: cell.Y, Width: 3, Height: 1})
	}
	return regions
}

func (f FanFrame) LabelOpacity(distance int) float64 { return math.Sqrt(f.Ring(distance)) }

// LabelSweep returns the periodic highlight on the selected label after opening.
func (f FanFrame) LabelSweep(width int) Band {
	if f.closing {
		return Band{}
	}
	return (Sweep{Duration: 900 * time.Millisecond, Radius: 2.2}).Loop(f.elapsed-FanOpenDuration(f.rows), 750*time.Millisecond, width)
}

// FanWrap animates a wrapped selection through the original list order.
// The application can use the destination immediately for input and previews.
type FanWrap struct {
	From, To int
	Started  time.Time
}

const FanWrapDuration = 280 * time.Millisecond

func (w FanWrap) Active(now time.Time) bool {
	return !w.Started.IsZero() && now.Sub(w.Started) < FanWrapDuration
}

func (w FanWrap) Selection(now time.Time) int {
	progress := EaseInOutCubic(float64(now.Sub(w.Started)) / float64(FanWrapDuration))
	return w.From + int(math.Round(float64(w.To-w.From)*progress))
}
