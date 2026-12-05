package robot

import (
	"fmt"
	"image"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

type Blink struct {
	next   time.Time
	closed bool
}

func (b *Blink) Advance(now time.Time, enabled bool) bool {
	if !enabled {
		*b = Blink{}
		return false
	}
	if b.next.IsZero() {
		b.next = now.Add(blinkPause())
	} else if !now.Before(b.next) {
		b.closed = !b.closed
		if b.closed {
			b.next = now.Add(150 * time.Millisecond)
		} else {
			b.next = now.Add(blinkPause())
		}
	}
	return b.closed
}

func (b Blink) Next() time.Time { return b.next }

func blinkPause() time.Duration { return time.Duration(2300+rand.IntN(3900)) * time.Millisecond }

type Cell struct {
	Glyph                  rune
	Foreground, Background tcell.Color
}

func (d Design) color(slot byte) tcell.Color {
	value := d.Palette[string(slot)]
	if len(value) != 7 {
		return tcell.ColorDefault
	}
	rgb, err := strconv.ParseUint(value[1:], 16, 24)
	if err != nil {
		return tcell.ColorDefault
	}
	return tcell.NewHexColor(int32(rgb))
}

// Cells pairs two vertical art pixels in each terminal cell.
func (d Design) Cells(cols, rows int, blink bool, background tcell.Color) []Cell {
	return d.cells(cols, rows, blink, background, false)
}

// UniformRows rounds the target height outward without stretching the art.
func UniformRows(cols int) int {
	return (cols*Height + 2*Width - 1) / (2 * Width)
}

func (d Design) cells(cols, rows int, blink bool, background tcell.Color, uniform bool) []Cell {
	if len(d.Open) != Height || cols <= 0 || rows <= 0 {
		return nil
	}
	frame := d.Open
	if blink && len(d.Closed) == Height {
		frame = d.Closed
	}
	var colors [256]tcell.Color
	for _, slot := range []byte{'.', 'R', 'A', 'E', 'M'} {
		colors[slot] = d.color(slot)
	}
	out := make([]Cell, cols*rows)
	sample := func(x, y int) byte {
		if !uniform {
			return frame[y*Height/(2*rows)][x*Width/cols]
		}
		// Use the same scale in both axes. Round the terminal rows outward and
		// place the fractional blank space above the art to keep its feet level.
		y2 := (2*y+1-4*rows)*Width + 2*Height*cols
		if y2 < 0 {
			return '.'
		}
		// Use mirrored column samples so ties on pixel boundaries do not
		// make a symmetric robot lopsided while it changes size.
		sx := (2*min(x, cols-1-x) + 1) * Width / (2 * cols)
		if x >= cols/2 {
			sx = Width - 1 - sx
		}
		return frame[y2/(2*cols)][sx]
	}
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			a, b := sample(x, 2*y), sample(x, 2*y+1)
			var cell Cell
			switch {
			case a == 'B' || b == 'B':
				slot := b
				if slot == '.' || slot == 'B' {
					slot = 'R'
				}
				cell = Cell{'─', colors['E'], colors[slot]}
			case a == '.' && b == '.':
			case a == b:
				cell = Cell{'█', colors[a], background}
			case a == '.':
				cell = Cell{'▄', colors[b], background}
			case b == '.':
				cell = Cell{'▀', colors[a], background}
			default:
				cell = Cell{'▀', colors[a], colors[b]}
			}
			out[y*cols+x] = cell
		}
	}
	return out
}

func Draw(screen tcell.Screen, at image.Rectangle, d Design, blink bool, bg tcell.Color) {
	w, h := screen.Size()
	DrawClipped(screen, at, image.Rect(0, 0, w, h), d, blink, bg)
}

func DrawClipped(screen tcell.Screen, at, clip image.Rectangle, d Design, blink bool, bg tcell.Color) {
	drawCells(screen, at, clip, d, blink, bg, false)
}

type CellWriter interface {
	SetContent(x, y int, primary rune, combining []rune, style tcell.Style)
}

func DrawUniform(screen CellWriter, at, clip image.Rectangle, d Design, blink bool, bg tcell.Color) {
	drawCells(screen, at, clip, d, blink, bg, true)
}

func drawCells(screen CellWriter, at, clip image.Rectangle, d Design, blink bool, bg tcell.Color, uniform bool) {
	if !at.Overlaps(clip) {
		return
	}
	for i, cell := range d.cells(at.Dx(), at.Dy(), blink, bg, uniform) {
		point := image.Pt(at.Min.X+i%at.Dx(), at.Min.Y+i/at.Dx())
		if cell.Glyph != 0 && point.In(clip) {
			screen.SetContent(point.X, point.Y, cell.Glyph, nil, tcell.StyleDefault.Foreground(cell.Foreground).Background(cell.Background))
		}
	}
}

func ANSIRows(d Design, cols, rows int, blink bool) []string {
	out := make([]string, rows)
	var line strings.Builder
	for i, c := range d.Cells(cols, rows, blink, tcell.ColorDefault) {
		if c.Glyph == 0 {
			line.WriteByte(' ')
		} else {
			writeColor(&line, 38, c.Foreground)
			writeColor(&line, 48, c.Background)
			line.WriteRune(c.Glyph)
			line.WriteString("\033[0m")
		}
		if i%cols == cols-1 {
			out[i/cols] = line.String()
			line.Reset()
		}
	}
	return out
}

func writeColor(line *strings.Builder, channel int, color tcell.Color) {
	if color == tcell.ColorDefault {
		return
	}
	r, g, b := color.RGB()
	fmt.Fprintf(line, "\033[%d;2;%d;%d;%dm", channel, r, g, b)
}

// Beside reserves room for the sprite without covering the menu.
func Beside(area, menu image.Rectangle) image.Rectangle {
	if menu.Empty() {
		return image.Rectangle{}
	}
	for _, size := range []image.Point{{Width, Height / 2}, {10, 4}, {8, 3}} {
		y := max(area.Min.Y, min(menu.Min.Y+(menu.Dy()-size.Y)/2, area.Max.Y-size.Y))
		x := max(area.Min.X, min(menu.Min.X+(menu.Dx()-size.X)/2, area.Max.X-size.X))
		for _, at := range []image.Point{{menu.Max.X + 1, y}, {menu.Min.X - size.X - 1, y}, {x, menu.Max.Y + 1}, {x, menu.Min.Y - size.Y - 1}} {
			bounds := image.Rectangle{Min: at, Max: at.Add(size)}
			if bounds.In(area) {
				return bounds
			}
		}
	}
	return image.Rectangle{}
}

// BoardPixel draws a single editable art pixel at terminal size.
func BoardPixel(d Design, slot byte, bg tcell.Color) (tcell.Style, rune) {
	if slot == 'B' {
		return tcell.StyleDefault.Foreground(d.color('E')).Background(d.color('R')), '▄'
	}
	if slot == '.' {
		return tcell.StyleDefault.Foreground(tcell.NewHexColor(0x49404b)).Background(bg), '·'
	}
	return tcell.StyleDefault.Background(d.color(slot)), ' '
}
