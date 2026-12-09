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
	return draftLines(c.draft, c.cursor)
}

func draftLines(draft []rune, cursor int) ([]draftLine, int) {
	var lines []draftLine
	start, row := 0, 0
	for i, r := range draft {
		if r != '\n' {
			continue
		}
		lines = append(lines, draftLine{start, i})
		start = i + 1
		if start <= cursor {
			row++
		}
	}
	return append(lines, draftLine{start, len(draft)}), row
}

func (c *chat) insertDraft(text ...rune) {
	if len(text) > 0 {
		c.draftTransfer = nil
	}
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

type draftEdit struct {
	draftLine
	original string
}

func (e *draftEdit) replace(c *chat, text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || len(c.prompts) != 0 || string(c.draft) != e.original {
		return
	}
	insert := []rune(text)
	c.draft = slices.Replace(c.draft, e.start, e.end, insert...)
	c.cursor = e.start + len(insert)
	c.draftTransfer = nil
}

type draftPaste struct {
	target *chat
	formID string
	text   []rune
	edit   *draftEdit
}

func (v *workspaceView) runDraftMenuAction(action transcriptAction) {
	s := v.selection
	paste := v.pasteDestination()
	if s.draftEdit == nil || paste.target != s.pane || paste.formID != "" {
		return
	}
	if action == transcriptCut && !v.copyTranscriptSelection() {
		return
	}
	v.clearMouseSelection()
	if action == transcriptPaste {
		paste.edit = s.pasteEdit
		v.pasteFromClipboard(paste)
	} else {
		s.draftEdit.replace(s.pane, "")
	}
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
		if v.selection.draft {
			v.clearMouseSelection()
		}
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

func (v *workspaceView) pasteFromClipboard(p *draftPaste) {
	if hasNativeClipboard {
		p.insert(nativeClipboardText())
		return
	}
	v.clipboardPaste = p
	v.clipboardDeadline = time.Now().Add(time.Second)
	v.screen.GetClipboard()
}

func (v *workspaceView) handleDraftClipboard(event *tcell.EventClipboard) {
	p := v.clipboardPaste
	v.clipboardPaste = nil
	if p == nil || event.When().After(v.clipboardDeadline) || v.tokenDetails || v.restoring != nil {
		return
	}
	if current := v.pasteDestination(); current.target == p.target && current.formID == p.formID {
		p.insert(string(event.Data()))
	}
}

func (p *draftPaste) insert(text string) {
	if p.target == nil || text == "" {
		return
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if p.edit != nil {
		p.edit.replace(p.target, text)
		return
	}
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
	// In Enter-to-send mode a lone Enter is a command. Keep newlines in
	// unmarked paste bursts and let bracketed paste follow its own path.
	if event.Key() == tcell.KeyEnter && v.workspace.chatAppearance["compose"] == "enter" &&
		(v.bufferedDraft == nil || len(v.bufferedDraft.text) < 2) {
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
	return layoutDraft(c.draft, c.cursor, width, height)
}

func layoutDraft(draft []rune, cursor, width, height int) draftLayout {
	limit := max(1, height/2)
	lines, cursorRow := draftLines(draft, cursor)
	if cursor == len(draft) {
		available := max(1, width-7)
		projected := len(lines)
		for _, line := range lines {
			if projected > limit {
				break
			}
			if (line.end-line.start)*4 > available {
				cells := textwidth.StringWidth(displayDraft(draft[line.start:line.end]))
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
	draft, _, transfer, now := c.renderingDraft()
	firstEnd := min(len(draft), 2*width)
	if newline := slices.Index(draft[:firstEnd], '\n'); newline >= 0 {
		firstEnd = newline
	}
	tailStart := len(draft)
	for tailStart > max(0, len(draft)-2*width) && draft[tailStart-1] != '\n' {
		tailStart--
	}
	c.renderInput(width, y, 3, []draftLine{{0, firstEnd}, {firstEnd, firstEnd}, {tailStart, len(draft)}}, 2)
	summary := fmt.Sprintf(local("… %d characters · ← Edit", "… 共 %d 字符 · ← 编辑"), len(draft))
	style := chartDim
	if transfer != nil {
		style = fadeTextStyle(style, 1-transfer.progress(0, now))
	}
	c.draw(5, y+1, width-7, summary, style)
}

func (c *chat) renderInput(width, y, rows int, lines []draftLine, cursorRow int) {
	draft, cursor, transfer, now := c.renderingDraft()
	available := width - 7
	first := min(max(cursorRow-rows+1, 0), len(lines)-rows)
	bg := ink.Surface
	pane, _ := c.screen.(*paneScreen)
	if pane != nil {
		pane.draftBounds = paneBounds{x: pane.x + 1, y: pane.y + y, width: width - 2, height: rows}
		if pane.focused {
			bg = ink.Raised
		}
	} else {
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
			start = cursor
			// In a compact draft the displayed tail starts after earlier lines.
			start = min(start, line.end)
			for start > line.start {
				cells := textwidth.StringWidth(displayDraft(draft[start-1 : start]))
				if cursorX+cells >= available {
					break
				}
				cursorX += cells
				start--
			}
			if c.ready && transfer == nil {
				c.screen.ShowCursor(5+cursorX, y+i)
			}
		}
		text := draft[start:min(line.end, start+2*available)]
		if transfer == nil {
			displayed := displayDraft(text)
			shown := textwidth.Truncate(displayed, available)
			textwidth.Draw(c.screen, 5, y+i, shown, style)
			if pane != nil && pane.focused {
				cells := textwidth.StringWidth(shown)
				if shown != displayed {
					cells -= len("...")
				}
				pane.draftRows = append(pane.draftRows, newDraftHitRow(pane.x+5, pane.y+y+i, start, cells, text))
			}
		} else {
			offset := len(string(draft[:start]))
			c.drawDraftTransfer(5, y+i, available, string(text), offset, style, transfer, now, true)
		}
	}
}
