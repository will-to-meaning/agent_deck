package codexchat

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type draftLine struct{ start, end int }

func (c *chat) draftLines() ([]draftLine, int) {
	var lines []draftLine
	start, row := 0, 0
	for i, r := range c.draft {
		if r != '\n' {
			continue
		}
		lines = append(lines, draftLine{start, i})
		start = i + 1
		if start <= c.cursor {
			row++
		}
	}
	return append(lines, draftLine{start, len(c.draft)}), row
}

func (c *chat) insertDraft(text ...rune) {
	c.draft = slices.Insert(c.draft, c.cursor, text...)
	c.cursor += len(text)
}

func (c *chat) moveDraftCursor(key tcell.Key, mod tcell.ModMask) {
	lines, row := c.draftLines()
	line := lines[row]
	switch key {
	case tcell.KeyHome:
		c.cursor = line.start
		if mod&tcell.ModCtrl != 0 {
			c.cursor = 0
		}
	case tcell.KeyEnd:
		c.cursor = line.end
		if mod&tcell.ModCtrl != 0 {
			c.cursor = len(c.draft)
		}
	case tcell.KeyUp, tcell.KeyDown:
		destination := row - 1
		if key == tcell.KeyDown {
			destination = row + 1
		}
		if destination < 0 || destination >= len(lines) {
			return
		}
		column := textwidth.StringWidth(displayDraft(c.draft[line.start:c.cursor]))
		line = lines[destination]
		c.cursor = line.start
		for c.cursor < line.end {
			width := textwidth.StringWidth(displayDraft(c.draft[c.cursor : c.cursor+1]))
			if width > column {
				break
			}
			column -= width
			c.cursor++
		}
	}
}

func displayDraft(text []rune) string {
	return cleanLine(strings.ReplaceAll(string(text), "\t", "    "))
}

type draftPaste struct {
	target *chat
	formID string
	text   []rune
}

func (p *draftPaste) handleKey(event *tcell.EventKey) {
	if p.target == nil {
		return
	}
	switch event.Key() {
	case tcell.KeyEnter:
		if event.Modifiers()&tcell.ModCtrl == 0 {
			p.text = append(p.text, '\r')
		}
	case tcell.KeyCtrlJ:
		p.text = append(p.text, '\n')
	case tcell.KeyTab:
		p.text = append(p.text, '\t')
	case tcell.KeyRune:
		p.text = append(p.text, event.Rune())
	}
}

func (v *workspaceView) handleDraftPaste(event *tcell.EventPaste) {
	if event.Start() {
		v.flushBufferedDraft()
		v.rawCRAt = time.Time{}
		v.paste = v.pasteDestination()
		return
	}
	p := v.paste
	v.paste = nil
	if p != nil {
		p.insert(string(p.text))
	}
}

func (v *workspaceView) pasteDestination() *draftPaste {
	p := &draftPaste{}
	w := v.workspace
	if v.closingAll || w.overview || v.menu.kind != menuNone || len(w.tabs) == 0 {
		return p
	}
	target := w.tabs[w.active]
	target.mu.Lock()
	defer target.mu.Unlock()
	if len(target.prompts) == 0 {
		p.target = target
	} else if form := target.prompts[0]; form.editing {
		p.target, p.formID = target, form.id
	}
	return p
}

func (p *draftPaste) insert(text string) {
	if p.target == nil || text == "" {
		return
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	p.target.mu.Lock()
	defer p.target.mu.Unlock()
	if p.target.closed {
		return
	}
	if p.formID == "" {
		p.target.insertDraft([]rune(text)...)
	} else if len(p.target.prompts) > 0 {
		form := &p.target.prompts[0]
		if form.id == p.formID && form.editing {
			form.input = append(form.input, []rune(strings.ReplaceAll(text, "\n", " "))...)
		}
	}
}

// Raw Windows console pastes may arrive as unmarked key bursts. Collect them for
// one short frame so the draft is inserted and drawn in chunks.
func (v *workspaceView) bufferDraftKey(event *tcell.EventKey) bool {
	if v.screen == nil {
		return false
	}
	switch event.Key() {
	case tcell.KeyRune, tcell.KeyEnter:
		if event.Modifiers()&^tcell.ModShift != 0 {
			return false
		}
	case tcell.KeyTab:
		if v.bufferedDraft == nil || len(v.bufferedDraft.text) < 2 {
			return false // A standalone Tab jumps to a waiting form.
		}
	case tcell.KeyCtrlJ:
	default:
		return false
	}
	if v.bufferedDraft == nil {
		p := v.pasteDestination()
		if p.target == nil || p.formID != "" {
			return false
		}
		v.bufferedDraft = p
		const frame = 14 * time.Millisecond
		v.draftDeadline = time.Now().Add(frame)
		v.draftTimer = time.AfterFunc(frame, v.workspace.wake)
	}
	// The CR and LF of a Windows paste can straddle two redraw batches.
	cr := v.rawCRAt
	v.rawCRAt = time.Time{}
	if event.Key() == tcell.KeyEnter {
		v.rawCRAt = event.When()
	} else if event.Key() == tcell.KeyCtrlJ && !cr.IsZero() && event.When().Sub(cr) < 35*time.Millisecond {
		return true
	}
	v.bufferedDraft.handleKey(event)
	return true
}

func (v *workspaceView) flushBufferedDraft() {
	if v.bufferedDraft == nil {
		return
	}
	v.draftTimer.Stop()
	v.bufferedDraft.insert(string(v.bufferedDraft.text))
	v.bufferedDraft = nil
}

type draftLayout struct {
	lines     []draftLine
	cursorRow int
	rows      int
	compact   bool
}

func (c *chat) layoutDraft(width, height int) draftLayout {
	limit := max(1, height/2)
	lines, cursorRow := c.draftLines()
	if c.cursor == len(c.draft) {
		available := max(1, width-7)
		projected := len(lines)
		for _, line := range lines {
			if projected > limit {
				break
			}
			if (line.end-line.start)*4 > available {
				cells := textwidth.StringWidth(displayDraft(c.draft[line.start:line.end]))
				projected += max(0, (cells-1)/available)
			}
		}
		if projected > limit {
			return draftLayout{rows: 3, compact: true}
		}
	}
	return draftLayout{lines: lines, cursorRow: cursorRow, rows: min(len(lines), limit)}
}

func (c *chat) renderCompactDraft(width, y int) {
	firstEnd := min(len(c.draft), 2*width)
	if newline := slices.Index(c.draft[:firstEnd], '\n'); newline >= 0 {
		firstEnd = newline
	}
	tailStart := len(c.draft)
	for tailStart > max(0, len(c.draft)-2*width) && c.draft[tailStart-1] != '\n' {
		tailStart--
	}
	c.renderInput(width, y, 3, []draftLine{{0, firstEnd}, {}, {tailStart, len(c.draft)}}, 2)
	summary := fmt.Sprintf(local("… %d characters · ← Edit", "… 共 %d 字符 · ← 编辑"), len(c.draft))
	c.draw(5, y+1, width-7, summary, chartDim)
}

func (c *chat) renderInput(width, y, rows int, lines []draftLine, cursorRow int) {
	available := width - 7
	first := min(max(cursorRow-rows+1, 0), len(lines)-rows)
	bg := ink.Surface
	if pane, ok := c.screen.(*paneScreen); !ok || pane.focused {
		bg = ink.Raised
	}
	style := baseStyle.Background(inkColor(bg))
	markerStyle := style.Foreground(inkColor(ink.Accent)).Bold(true)
	for i, line := range lines[first : first+rows] {
		paintRow(c.screen, 1, y+i, width-2, style)
		index := first + i
		if index == 0 {
			c.draw(2, y+i, 2, "›", markerStyle)
		}
		start := line.start
		if index == cursorRow {
			cursorX := 0
			start = c.cursor
			for start > line.start {
				cells := textwidth.StringWidth(displayDraft(c.draft[start-1 : start]))
				if cursorX+cells >= available {
					break
				}
				cursorX += cells
				start--
			}
			if c.ready {
				c.screen.ShowCursor(5+cursorX, y+i)
			}
		}
		c.draw(5, y+i, available, displayDraft(c.draft[start:min(line.end, start+2*available)]), style)
	}
}
