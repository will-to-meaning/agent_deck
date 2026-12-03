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

type tokenDotMeter struct {
	unit                  int64
	lastInput, lastOutput int64
	input, output         tokenDotSide
	flight                tokenDotAnimation
}

type tokenDotSide struct {
	settled, target int
	pulse           bool
}

type tokenDotAnimation struct {
	started   time.Time
	direction int
	addsDot   bool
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
		c.draw(2, y, inX-3, heading, chartDim.Bold(true))
	} else {
		c.draw(max(2, inX-1-size), y, spaceLeft, totalLabel, baseStyle.Foreground(totalColor))
	}
}

// Both directions use the same scale, rounded up to a 1/2/5 step that
// fits even the larger total in the available dots on one side.
func tokenDotUnit(largest int64, capacity int) int64 {
	minimum := max(1, (largest-1)/int64(capacity)+1)
	power := int64(math.Pow10(int(math.Log10(float64(minimum)))))
	for _, multiplier := range []int64{1, 2, 5, 10} {
		if power >= (minimum-1)/multiplier+1 {
			if power > math.MaxInt64/multiplier {
				return minimum
			}
			return power * multiplier
		}
	}
	return minimum
}

func tokenDotCount(tokens, unit int64) int {
	if tokens == 0 {
		return 0
	}
	return int((tokens-1)/unit + 1)
}

func (s *tokenDotSide) setTarget(tokens, last, unit, previousUnit int64) {
	if unit != previousUnit {
		visible := last
		if s.settled < s.target {
			visible = int64(s.settled) * previousUnit
		}
		s.settled = tokenDotCount(visible, unit)
	}
	s.target = tokenDotCount(tokens, unit)
	s.settled = min(s.settled, s.target)
	s.pulse = s.settled == s.target && (s.pulse || tokens > last)
}

func (s tokenDotSide) pending() bool { return s.settled < s.target || s.pulse }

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
		side := m.side(f.direction)
		if f.addsDot && side.settled < side.target {
			side.settled++
		}
		f.started = time.Time{}
	}
	// Alternate when both sides are waiting so neither can block the other.
	direction := -1
	if m.output.pending() && (f.direction < 0 || !m.input.pending()) {
		direction = 1
	}
	side := m.side(direction)
	if side.pending() {
		*f = tokenDotAnimation{started: now, direction: direction, addsDot: side.settled < side.target}
		side.pulse = false
	}
}

func (c *chat) drawTokenDots(y, width int, sample core.CodexTokenSample) {
	center := width / 2
	columns := min(center-2, width-center-3)
	if columns < 1 {
		return
	}
	unit := tokenDotUnit(max(sample.Input, sample.Output), columns*8)
	pane, _ := c.screen.(*paneScreen)
	var now time.Time
	if pane != nil {
		now = pane.transcriptFrameAt
	}
	m := &c.tokenDots
	if now.IsZero() || m.unit == 0 {
		input, output := tokenDotCount(sample.Input, unit), tokenDotCount(sample.Output, unit)
		m.input = tokenDotSide{settled: input, target: input}
		m.output = tokenDotSide{settled: output, target: output}
		m.flight = tokenDotAnimation{}
	} else {
		if unit != m.unit {
			m.flight.started = time.Time{}
		}
		m.input.setTarget(sample.Input, m.lastInput, unit, m.unit)
		m.output.setTarget(sample.Output, m.lastOutput, unit, m.unit)
		m.advance(now)
	}
	m.unit = unit
	m.lastInput, m.lastOutput = sample.Input, sample.Output
	f := m.flight
	flying := !f.started.IsZero()
	if pane != nil {
		pane.tokenDotsAnimating = flying
	}

	c.screen.SetContent(center, y, '│', nil, chartDim)
	c.drawTokenDotSide(m.input.settled, center, y, -1, inputColor)
	c.drawTokenDotSide(m.output.settled, center, y, 1, outputColor)
	if flying {
		index := m.side(f.direction).settled
		if !f.addsDot {
			index = max(0, index-1)
		}
		color := inputColor
		if f.direction > 0 {
			color = outputColor
		}
		c.drawIncomingTokenDot(index, center, y, width, f.direction, color, now.Sub(f.started))
	}
}

func (c *chat) drawTokenDotSide(settled, center, y, direction int, color tcell.Color) {
	style := baseStyle.Foreground(color)
	for i := 0; i*8 < settled; i++ {
		c.screen.SetContent(center+direction*(i+1), y, brailleDots(settled-i*8, direction < 0), nil, style)
	}
}

func (c *chat) drawIncomingTokenDot(i, center, y, width, direction int, color tcell.Color, elapsed time.Duration) {
	progress := min(1, float64(elapsed)/float64(tokenDotFlight))
	edge := 1
	if direction > 0 {
		edge = width - 2
	}
	point := transcriptParticle{
		origin: transcriptPoint{edge, y},
		target: transcriptPoint{center + direction*(i/8+1), y},
	}.position(progress)
	if glyph, _, _, _ := c.screen.GetContent(point.x, point.y); glyph == ' ' || glyph == 0 {
		fade := visual.Mix(ink.Background, visual.RGB(color.Hex()), min(1, .55+progress*2))
		c.screen.SetContent(point.x, point.y, '⠂', nil, baseStyle.Foreground(inkColor(fade)))
	}
}
