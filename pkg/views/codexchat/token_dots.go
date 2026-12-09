package codexchat

import (
	"math"

	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const tokenDotFlight = 230 * time.Millisecond
const tokenDotRadix = 100

type tokenDotMeter struct {
	initialized   bool
	input, output tokenDotSide
	flight        tokenDotAnimation
}

type tokenDotSide struct{ settled, target int64 }

type tokenDotAnimation struct {
	started   time.Time
	direction int
	unit      int64
}

func (c *chat) drawTokenTotals(y, width int, heading string, sample core.CodexTokenSample) {
	center := width / 2
	in := compactTokens(sample.Input) + " " + local("IN", "输入")
	out := local("OUT", "输出") + " " + compactTokens(sample.Output)
	inX := center - 1 - textwidth.StringWidth(in)
	outX := center + 2
	outEnd := outX + textwidth.StringWidth(out)
	c.draw(inX, y, center-inX, in, baseStyle.Foreground(inputColor))
	c.screen.SetContent(center, y, '│', nil, chartDim)
	c.draw(outX, y, width-outX-2, out, baseStyle.Foreground(outputColor))

	total := compactTokens(sample.Input + sample.Output)
	totalLabel := local("◆ Total ", "◆ 累计 ") + total
	spaceRight := width - 3 - outEnd
	spaceLeft := inX - 3
	if heading != "" {
		c.screen.SetContent(2, y, []rune(heading)[0], nil, chartDim.Bold(true))
		spaceLeft -= 2
	}
	if textwidth.StringWidth(totalLabel) > spaceRight {
		totalLabel = total
	}
	if size := textwidth.StringWidth(totalLabel); size <= spaceRight {
		c.draw(width-2-size, y, size, totalLabel, baseStyle.Foreground(totalColor))
		if heading != "" && textwidth.StringWidth(heading) > inX-3 {
			heading = string([]rune(heading)[0]) + " " + fastLabel(c.fastSetting())
		}
		c.draw(2, y, inX-3, heading, chartDim.Bold(true))
	} else {
		c.draw(max(2, inX-1-size), y, spaceLeft, totalLabel, baseStyle.Foreground(totalColor))
	}
}

// An int64 has at most ten base-100 digits, including the units digit.
type tokenDigits [10]int

func splitTokenDigits(tokens int64) (digits tokenDigits) {
	for level := 0; tokens > 0; level++ {
		digits[level] = int(tokens % tokenDotRadix)
		tokens /= tokenDotRadix
	}
	return digits
}

// Both palettes run from the highest displayed denomination down.
var inputDotPalette = [...]int32{0x508CFF, 0x41AEFF, 0x49D1F2, 0x8CE9E5, 0xD8FFFF}
var outputDotPalette = [...]int32{0xFF5058, 0xFF753F, 0xFFA139, 0xFFD453, 0xFFF0AD}

func tokenLevelColor(rank, direction int) tcell.Color {
	if direction > 0 {
		return tcell.NewHexColor(outputDotPalette[rank])
	}
	return tcell.NewHexColor(inputDotPalette[rank])
}

func (m *tokenDotMeter) side(direction int) *tokenDotSide {
	if direction > 0 {
		return &m.output
	}
	return &m.input
}

func (m *tokenDotMeter) advance(now time.Time) {
	f := &m.flight
	if !f.started.IsZero() {
		if now.Sub(f.started) < tokenDotFlight {
			return
		}
		m.side(f.direction).settled += f.unit
		f.started = time.Time{}
	}
	direction := -1
	if m.output.target > m.output.settled && (f.direction < 0 || m.input.target == m.input.settled) {
		direction = 1
	}
	side := m.side(direction)
	delta := side.target - side.settled
	if delta <= 0 {
		return
	}
	// Large reports can arrive as a single dot of a higher denomination.
	unit := int64(1)
	for unit <= delta/tokenDotRadix {
		unit *= tokenDotRadix
	}
	*f = tokenDotAnimation{started: now, direction: direction, unit: unit}
}

func (c *chat) drawTokenDots(y, width int, sample core.CodexTokenSample) {
	center := width / 2
	c.screen.SetContent(center, y, '│', nil, chartDim)
	c.drawTokenMeter(y, 1, width-2, center, center, sample, &c.tokenDots)
}

func (c *chat) drawTokenMeter(y, left, right, leftRail, rightRail int, sample core.CodexTokenSample, m *tokenDotMeter) {
	columns := min(leftRail-left-1, right-rightRail-1)
	if columns < 1 {
		return
	}
	pane, _ := c.screen.(*paneScreen)
	var now time.Time
	if pane != nil {
		now = pane.transcriptFrameAt
	}
	if now.IsZero() || !m.initialized || sample.Input < m.input.target || sample.Output < m.output.target {
		*m = tokenDotMeter{initialized: true, input: tokenDotSide{sample.Input, sample.Input}, output: tokenDotSide{sample.Output, sample.Output}}
	}
	m.input.target, m.output.target = sample.Input, sample.Output
	m.advance(now)
	if pane != nil {
		if m == &c.tokenDots {
			pane.tokenDotsAnimating = !m.flight.started.IsZero()
		} else if !m.flight.started.IsZero() {
			pane.tokenDotsAnimating = true
		}
	}
	for _, direction := range []int{-1, 1} {
		rail := leftRail
		if direction > 0 {
			rail = rightRail
		}
		side := m.side(direction)
		digits := splitTokenDigits(side.settled)
		highest := len(digits) - 1
		for highest > 0 && digits[highest] == 0 {
			highest--
		}
		landing := -1
		progress := 0.0
		if f := m.flight; direction == f.direction && !f.started.IsZero() {
			progress = min(1, float64(now.Sub(f.started))/float64(tokenDotFlight))
			landing = 0
			for unit := f.unit; unit > 1; unit /= tokenDotRadix {
				landing++
			}
			// Shrink each full lower band toward the higher dot it promotes.
			for digits[landing] == tokenDotRadix-1 {
				digits[landing] = int(math.Round(float64(digits[landing]) * (1 - visual.EaseInOutCubic(progress))))
				landing++
			}
		}
		highest = max(highest, landing)
		lowest := max(0, highest-len(inputDotPalette)+1)
		offset, landingColumn := 0, 0
		for level := highest; level >= lowest; level-- {
			if level == landing {
				landingColumn = offset + digits[level]/8
			}
			for count := digits[level]; count > 0; count -= 8 {
				if offset < columns {
					c.screen.SetContent(rail+direction*(offset+1), y, brailleDots(count, direction < 0), nil, baseStyle.Foreground(tokenLevelColor(highest-level, direction)))
				}
				offset++
			}
		}
		hidden := false
		for _, count := range digits[:lowest] {
			hidden = hidden || count != 0
		}
		if landing >= 0 && landing < lowest {
			landingColumn = offset
		}
		if offset > columns || hidden {
			c.screen.SetContent(rail+direction*min(columns, offset+1), y, '…', nil, chartDim)
		}
		if landing >= 0 {
			edge := left
			if direction > 0 {
				edge = right
			}
			point := transcriptParticle{origin: transcriptPoint{edge, y}, target: transcriptPoint{rail + direction*(1+min(landingColumn, columns-1)), y}}.position(progress)
			glyph, _, _, _ := c.screen.GetContent(point.x, y)
			if glyph == ' ' || glyph == 0 {
				glyph = '⠂'
			}
			fade := visual.Mix(ink.Background, visual.RGB(tokenLevelColor(min(highest-landing, len(inputDotPalette)-1), direction).Hex()), min(1, .55+progress*2))
			c.screen.SetContent(point.x, y, glyph, nil, baseStyle.Foreground(inkColor(fade)).Bold(true))
		}
	}
}
