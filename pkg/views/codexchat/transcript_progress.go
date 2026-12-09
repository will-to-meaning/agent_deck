package codexchat

import (
	"fmt"
	"github.com/kira-peter/agent_deck/pkg/core"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	transcriptLetterInterval = 20 * time.Millisecond
	messageRevealDuration    = 160 * time.Millisecond
)

type messageReveal struct {
	from, end int
	at        time.Time
}

type codexPlayback struct {
	visible, ready, scanned int
	spans                   []messageReveal
	next                    time.Time
	sealed                  bool
}

func (c *chat) bufferCodexText(id, old, text string, complete bool, now time.Time) bool {
	if id == "" || text == "" {
		return false
	}
	p := c.codexPlayback[id]
	if p == nil {
		if text == old {
			return true
		}
		start := 0
		if strings.HasPrefix(text, old) {
			start = len(old)
		}
		p = &codexPlayback{visible: start, ready: start, scanned: start}
		if c.codexPlayback == nil {
			c.codexPlayback = make(map[string]*codexPlayback)
		}
		c.codexPlayback[id] = p
	} else if !strings.HasPrefix(text, old) {
		// A final server snapshot can replace a streamed prefix.
		start := 0
		if p.visible <= len(old) && strings.HasPrefix(text, old[:p.visible]) {
			start = p.visible
		}
		*p = codexPlayback{visible: start, ready: start, scanned: start}
	}
	p.feed(text, complete, now)
	return p.ready > 0
}

func (p *codexPlayback) feed(text string, complete bool, now time.Time) {
	end := p.ready
	for p.scanned < len(text) && !complete {
		r, cells := utf8.DecodeRuneInString(text[p.scanned:])
		after := p.scanned + cells
		// Wait for the next character before deciding whether a period is
		// punctuation or part of a filename, decimal, or similar token.
		if r == '.' && after == len(text) {
			break
		}
		switch r {
		case '。', '！', '？', '!', '?', '\n':
			end = after
		case '.':
			next, _ := utf8.DecodeRuneInString(text[after:])
			if unicode.IsSpace(next) || strings.ContainsRune("\"'”’)]", next) {
				end = after
			}
		}
		p.scanned = after
	}
	if complete {
		end = len(text)
		p.scanned = end
	}
	if p.next.Before(now) {
		p.next = now
	}
	for p.ready < end {
		r, size := utf8.DecodeRuneInString(text[p.ready:end])
		p.spans = append(p.spans, messageReveal{p.ready, p.ready + size, p.next})
		p.ready += size
		if r != '\r' && r != '\n' {
			p.next = p.next.Add(transcriptLetterInterval)
		}
	}
	p.sealed = complete
}

func (c *chat) finishCodexPlayback(now time.Time) {
	for id, p := range c.codexPlayback {
		if index, ok := c.itemIndex[id]; ok {
			p.feed(c.items[index].Text, true, now)
		}
	}
}

func (c *chat) advanceCodexPlayback(now time.Time) bool {
	active := false
	for id, p := range c.codexPlayback {
		first := 0
		for _, span := range p.spans {
			if span.at.After(now) {
				break
			}
			p.visible = span.end
			if now.Sub(span.at) >= messageRevealDuration {
				first++
			}
		}
		p.spans = p.spans[first:]
		if len(p.spans) != 0 {
			active = true
		} else if p.sealed {
			delete(c.codexPlayback, id)
		}
	}
	return active
}

func (p *codexPlayback) displayText(text string) string {
	visible := min(p.visible, len(text))
	if visible < len(text) && strings.ContainsAny(text, "[\uE200") {
		for _, match := range visualizationMarkup.FindAllStringIndex(text, -1) {
			if match[0] < visible && visible < match[1] {
				visible = match[0]
				break
			}
		}
	}
	return text[:visible]
}

func (c *chat) showThinking() bool {
	return c.reservesThinkingLine() && c.working && !c.codexResponding && len(c.prompts) == 0
}

func (c *chat) reservesThinkingLine() bool {
	return !c.showToolCalls
}

func (c *chat) thinkingRows() int {
	if c.chatAppearance()["usage"] == "hide" {
		return 1
	}
	return 2
}

type usageField struct {
	text, final   string
	x, y          int
	receiptOffset int
}

func (c *chat) drawThinking(x, y, width, rows int, pane *paneScreen, u *questionUsage, fade float64) []usageField {
	if width <= 0 {
		return nil
	}
	now := time.Now()
	if pane != nil && !pane.transcriptFrameAt.IsZero() {
		now = pane.transcriptFrameAt
	}
	label := local("Thinking", "思考中")
	if c.retrying && u != nil {
		label = fmt.Sprintf("%s %d", local("Retry", "重试"), u.Retries)
	} else if c.codexResponding || c.usageExit != nil && len(c.codexPlayback) > 0 {
		label = local("Writing", "输出中")
	}
	// Mirror the rails from the two edges, including panes with an even cell count.
	inset := max(0, (width-12)/2)
	l, r := x+inset, x+width-1-inset
	fields := []usageField{}
	middle := func(row int, text string) int {
		left := max(l+1, l+1+(r-l-1-textwidth.StringWidth(text))/2)
		c.draw(left, row, r-left, text, chartDim)
		return left
	}
	left := middle(y, label)
	if pane != nil && !pane.transcriptFrameAt.IsZero() {
		span := textwidth.StringWidth(label)
		head := float64(now.UnixMilli()%1500)/1500*float64(span+6) - 3
		col := left
		for _, glyph := range label {
			cells := textwidth.StringWidth(string(glyph))
			if col+cells > r {
				break
			}
			strength := max(0, 1-math.Abs(float64(col-left)+float64(cells-1)/2-head)/2.5)
			color := visual.Mix(ink.Muted, ink.Accent, strength)
			c.screen.SetContent(col, y, glyph, nil, baseStyle.Foreground(inkColor(color)))
			col += cells
		}
	}
	if rows == 2 && u != nil {
		end := now
		if !u.Ended.IsZero() {
			end = u.Ended
		}
		elapsed := max(time.Duration(0), end.Sub(u.Started)).Truncate(time.Second)
		seconds := int64(elapsed / time.Second)
		clock := fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
		cx := middle(y-1, clock)
		fields = append(fields, usageField{clock, elapsed.String(), cx, y - 1, 0})
		if min(l-x-1, x+width-2-r) > 0 && (u.Input > 0 || u.Output > 0) {
			for row := y - rows + 1; row <= y; row++ {
				c.draw(l, row, 1, "│", chartDim)
				c.draw(r, row, 1, "│", chartDim)
			}
		}
		c.drawTokenMeter(y, x, x+width-1, l, r, core.CodexTokenSample{Input: u.Input, Output: u.Output}, &c.thinkingDots)
		if u.Reported {
			in, out := compactTokens(u.Input), compactTokens(u.Output)
			ix := l - 1 - len(in)
			if ix >= x {
				c.draw(ix, y-1, l-ix, in, baseStyle.Foreground(inputColor))
				fields = append(fields, usageField{in, in, ix, y - 1, len(elapsed.String() + " · ")})
			}
			if r+2+len(out) <= x+width {
				c.draw(r+2, y-1, x+width-r-2, out, baseStyle.Foreground(outputColor))
				fields = append(fields, usageField{out, out, r + 2, y - 1, len(elapsed.String() + " · " + in + " · ")})
			}
		}
	}
	if fade > 0 {
		for row := y - rows + 1; row <= y; row++ {
			for col := x; col < x+width; {
				glyph, comb, style, w := c.screen.GetContent(col, row)
				if glyph != ' ' && glyph != 0 {
					c.screen.SetContent(col, row, glyph, comb, fadeTextStyle(style, 1-fade))
				}
				col += max(1, w)
			}
		}
	}
	return fields
}

func (c *chat) drawRevealingText(x, y, width int, row transcriptRow, spans []messageReveal, now time.Time) {
	limit := x + width
	for offset, r := range row.source {
		if unicode.IsControl(r) {
			r = ' '
		}
		cells := max(1, textwidth.StringWidth(string(r)))
		if x+cells > limit {
			break
		}
		pos := row.textOffset + offset
		for len(spans) > 0 && pos >= spans[0].end {
			spans = spans[1:]
		}
		style := row.style
		if len(spans) > 0 && pos >= spans[0].from {
			progress := min(1., max(0., float64(now.Sub(spans[0].at))/float64(messageRevealDuration)))
			style = fadeTextStyle(style, .08+.92*visual.EaseInOutCubic(progress))
		}
		c.screen.SetContent(x, y, r, nil, style)
		x += cells
	}
}
