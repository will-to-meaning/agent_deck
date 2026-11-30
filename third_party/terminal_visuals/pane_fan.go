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
	shade FanRect
}

type FanLayout struct {
	Direction FanDirection
	Options   []FanOption
	Connector []FanCell
	Anchor    FanRect // Selected label, used to attach the next level.
}

const fanHorizontalReach = 6

// PaneFan opens from the pane edge nearest the center of the screen.
func PaneFan(screen, pane FanRect, widths []int, selected int) FanLayout {
	left, right := pane.X, pane.X+pane.Width-1
	top, bottom := pane.Y, pane.Y+pane.Height-1
	x, y := left+pane.Width/2, top+pane.Height/2
	cx, cy := screen.X+screen.Width/2, screen.Y+screen.Height/2
	const rowInset = 2
	if pane.Width >= screen.Width-1 && pane.Height < screen.Height-1 && pane.Height >= 5 {
		if y > cy {
			return attachFan(layoutFan(pane, FanDown, FanPoint{x, top}, FanPoint{x, top + rowInset}, widths, selected), '┬')
		}
		return attachFan(layoutFan(pane, FanUp, FanPoint{x, bottom}, FanPoint{x, bottom - rowInset}, widths, selected), '┴')
	}
	middleColumn := left < cx && cx < right
	middleRow := top < cy && cy < bottom
	inset := min(fanHorizontalReach, max(1, (pane.Width-3)/2))
	direction, edge := FanRight, left+inset
	if right <= cx || middleColumn && !middleRow && y > cy {
		direction, edge = FanLeft, right-inset
	}

	start := FanPoint{edge, y}
	if middleColumn && !middleRow && pane.Height >= 5 {
		start.Y = min(max(cy, top+rowInset), bottom-rowInset)
	}
	turn := start
	var junction rune
	if !middleRow && !middleColumn && pane.Height >= 5 {
		if y < cy {
			start.Y, junction = bottom, '┴'
		} else {
			start.Y, junction = top, '┬'
		}
	} else if pane != screen {
		start.X, junction = left, '├'
		if direction == FanLeft {
			start.X, junction = right, '┤'
		}
	}
	return attachFan(layoutFan(pane, direction, start, turn, widths, selected), junction)
}

func attachFan(layout FanLayout, junction rune) FanLayout {
	if junction != 0 && len(layout.Connector) > 0 {
		layout.Connector[0].Glyph = junction
	}
	return layout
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
	if direction == FanRight {
		reach := fanHorizontalReach
		if start.Y != turn.Y {
			reach = turn.X - pane.X
		}
		end.X = min(turn.X+reach, pane.X+pane.Width-3)
	} else if direction == FanLeft {
		reach := fanHorizontalReach
		if start.Y != turn.Y {
			reach = pane.X + pane.Width - 1 - turn.X
		}
		end.X = max(turn.X-reach, pane.X+2)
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
	longest := 0
	for _, width := range widths {
		longest = max(longest, width)
	}
	for i, width := range widths {
		if width <= 0 {
			continue
		}
		d := i - selected
		distance := absFan(d)
		x, y := end.X, end.Y
		labelInset := min(3, max(1, (pane.Width-5)/2))
		minX, maxX := pane.X+labelInset, pane.X+pane.Width-labelInset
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
				maxX = min(maxX, end.X-gap+1)
			} else {
				minX = max(minX, end.X+gap)
			}
		}
		if y < pane.Y || y >= pane.Y+pane.Height || maxX <= minX {
			continue
		}
		width = min(width, maxX-minX)
		shadeWidth := min(longest, maxX-minX)
		x, shadeX := minX, minX
		if direction == FanLeft || (direction >= FanDown && d < 0) {
			x, shadeX = maxX-width, maxX-shadeWidth
		} else if direction >= FanDown && d == 0 {
			x = min(max(end.X-width/2, minX), maxX-width)
			shadeX = min(max(end.X-shadeWidth/2, minX), maxX-shadeWidth)
		}
		result.Options = append(result.Options, FanOption{
			FanPosition: FanPosition{i, x, y, d}, Width: width,
			shade: FanRect{X: shadeX, Y: y, Width: shadeWidth, Height: 1},
		})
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
const FanFeather = 2

func (l FanLayout) ShadeRegions() []FanRect {
	regions := make([]FanRect, 0, len(l.Options)+len(l.Connector))
	for _, option := range l.Options {
		shade := option.shade
		if shade.Width == 0 {
			shade = FanRect{X: option.X, Y: option.Y, Width: option.Width, Height: 1}
		}
		regions = append(regions, FanRect{X: shade.X - 1, Y: shade.Y - 1, Width: shade.Width + 2, Height: 3})
	}
	for _, cell := range l.Connector {
		regions = append(regions, FanRect{X: cell.X, Y: cell.Y, Width: 1, Height: 1})
	}
	return regions
}

// FanShade adds one translucent row or column outside the opaque regions.
func FanShade(x, y int, pane FanRect, regions []FanRect) float64 {
	left, right := pane.X+1, pane.X+pane.Width-2
	if x < left || x > right || y <= pane.Y || y >= pane.Y+pane.Height-1 {
		return 0
	}
	strength := 0.0
	for _, region := range regions {
		end := region.X + region.Width - 1
		dx := float64(max(region.X-x, x-end, 0)) / FanFeather
		dy := float64(max(region.Y-y, y-(region.Y+region.Height-1), 0)) / FanFeather
		strength = max(strength, 1-math.Hypot(dx, dy))
	}
	return strength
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
