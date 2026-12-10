package codexchat

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type selectionRow struct {
	pane           *chat
	bounds         paneBounds
	x, y           int
	hitX, hitWidth int
	text           string
	message        *transcriptMessage
	border         bool
	continuation   bool
}

type transcriptPoint struct{ x, y int }

func (p transcriptPoint) before(q transcriptPoint) bool {
	return p.y < q.y || p.y == q.y && p.x < q.x
}

type transcriptAction uint8

const (
	transcriptNoAction transcriptAction = iota
	transcriptCopy
	transcriptFollowUp
	transcriptPaste
	transcriptCut
	transcriptClear
	transcriptCopyToDraft
)

type transcriptSelection struct {
	pane          *chat
	bounds        paneBounds
	start, end    transcriptPoint
	menuAt        transcriptPoint
	held, dragged bool
	text          string
	message       *transcriptMessage
	glyphs        []transcriptGlyph
	pressed       transcriptAction
	draft         bool
	draftEdit     *draftEdit
	pasteEdit     *draftEdit
}

func (s transcriptSelection) limits() (transcriptPoint, transcriptPoint) {
	if s.end.before(s.start) {
		return s.end, s.start
	}
	return s.start, s.end
}

type transcriptMenuItem struct {
	action  transcriptAction
	label   string
	x       int
	y       int
	enabled bool
}

type transcriptMenu struct {
	bounds paneBounds
	items  []transcriptMenuItem
}

func (s transcriptSelection) menu() transcriptMenu {
	p := s.bounds
	hasReference := s.message != nil && s.message.id != ""
	hasText := s.text != ""
	if s.held || s.draft && s.draftEdit == nil || !s.draft && !hasText && !hasReference {
		return transcriptMenu{}
	}
	items := []transcriptMenuItem{
		{action: transcriptCopy, label: local("Copy", "复制"), enabled: hasText},
		{action: transcriptFollowUp, label: local("Follow up", "追问"), enabled: hasReference},
		{action: transcriptCopyToDraft, label: local("Copy and paste into input", "复制并粘贴到发送框"), enabled: hasText},
	}
	if s.message != nil && s.message.approval {
		items = items[:1]
	}
	if s.draft {
		items = []transcriptMenuItem{
			{action: transcriptCopy, label: local("Copy", "拷贝"), enabled: hasText},
			{action: transcriptPaste, label: local("Paste", "粘贴"), enabled: true},
			{action: transcriptCut, label: local("Cut", "剪切"), enabled: hasText},
			{action: transcriptClear, label: local("Clear", "清空"), enabled: hasText},
		}
	}
	stride := 2
	height := 2*len(items) + 1
	if p.height < height {
		stride, height = 1, len(items)+2
	}
	width := 0
	for _, item := range items {
		width = max(width, 4+textwidth.StringWidth(item.label))
	}
	if p.width < width || p.height < height {
		return transcriptMenu{}
	}
	x := min(max(s.menuAt.x, p.x), p.x+p.width-width)
	y := s.menuAt.y + 1
	if y+height > p.y+p.height {
		y = s.menuAt.y - height
	}
	y = min(max(y, p.y), p.y+p.height-height)
	for i := range items {
		items[i].x, items[i].y = x+2, y+1+stride*i
	}
	return transcriptMenu{bounds: paneBounds{x: x, y: y, width: width, height: height}, items: items}
}

func (m transcriptMenu) contains(x, y int) bool {
	b := m.bounds
	return x >= b.x && x < b.x+b.width && y >= b.y && y < b.y+b.height
}

func (m transcriptMenu) actionAt(x, y int) transcriptAction {
	if m.contains(x, y) && x > m.bounds.x && x < m.bounds.x+m.bounds.width-1 {
		for _, item := range m.items {
			if y == item.y && item.enabled {
				return item.action
			}
		}
	}
	return transcriptNoAction
}

func (m transcriptMenu) borderRows() []string {
	line := strings.Repeat("─", m.bounds.width-2)
	sides := "│" + strings.Repeat(" ", m.bounds.width-2) + "│"
	rows := make([]string, m.bounds.height)
	rows[0], rows[len(rows)-1] = "┌"+line+"┐", "└"+line+"┘"
	for i := 1; i < len(rows)-1; i++ {
		rows[i] = "├" + line + "┤"
	}
	for _, item := range m.items {
		rows[item.y-m.bounds.y] = sides
	}
	return rows
}

func (v *workspaceView) renderTranscriptMenu(now time.Time) {
	menu := v.selection.menu()
	b := menu.bounds
	if b.width != 0 {
		v.drawMenuRobot(b, now)
	}
	if b.width == 0 || v.transcriptFlight.assembling && v.transcriptFlight.menuBounds == b &&
		!v.workspace.motionOff && v.transcriptFlight.active(now) {
		return
	}
	clearTranscriptMenuBackground(v.screen, b)
	style := baseStyle.Foreground(inkColor(readyBlue))
	for i, row := range menu.borderRows() {
		textwidth.Draw(v.screen, b.x, b.y+i, row, style)
	}
	for _, item := range menu.items {
		labelStyle := baseStyle.Bold(true)
		if !item.enabled {
			labelStyle = labelStyle.Foreground(inkColor(ink.Muted))
		} else if v.selection.pressed == item.action {
			labelStyle = labelStyle.Foreground(inkColor(ink.Highlight))
		}
		textwidth.Draw(v.screen, item.x, item.y, item.label, labelStyle)
	}
}

func clearTranscriptMenuBackground(screen tcell.Screen, bounds paneBounds) {
	for y := bounds.y; y < bounds.y+bounds.height; y++ {
		clearTranscriptWideOverlap(screen, bounds.x, y)
		paintRow(screen, bounds.x, y, bounds.width, baseStyle)
	}
}

func clearTranscriptWideOverlap(screen tcell.Screen, x, y int) {
	if x > 0 {
		if _, _, _, cells := screen.GetContent(x-1, y); cells > 1 {
			screen.SetContent(x-1, y, ' ', nil, baseStyle)
		}
	}
}

func (v *workspaceView) handleTranscriptMouse(event *tcell.EventMouse) transcriptAction {
	if !v.visualizationMouse || v.menu.kind != menuNone || v.closingAll || v.paste != nil {
		return transcriptNoAction
	}
	x, y := event.Position()
	point := transcriptPoint{x, y}
	s := &v.selection
	buttons := event.Buttons()
	menu := s.menu()
	if buttons&tcell.ButtonPrimary != 0 {
		if s.held {
			s.end = point
			s.dragged = s.dragged || s.start != point
			return transcriptNoAction
		}
		if s.pressed != transcriptNoAction || menu.contains(x, y) {
			if s.pressed == transcriptNoAction {
				s.pressed = menu.actionAt(x, y)
			}
			return transcriptNoAction
		}
		*s = transcriptSelection{}
		v.message = ""
		if v.clearReferenceAt(x, y) {
			return transcriptNoAction
		}
		if hit := v.draftHitAt(point); hit != nil && len(hit.draftRows) > 0 {
			*s = transcriptSelection{pane: hit.pane, bounds: hit.paneBounds, start: point, end: point, held: true, draft: true}
			return transcriptNoAction
		}
		if row := v.transcriptRowAt(point, false); row != nil {
			*s = transcriptSelection{pane: row.pane, bounds: row.bounds, start: point, end: point, held: true, message: row.message}
		}
		return transcriptNoAction
	}
	if buttons != tcell.ButtonNone {
		return transcriptNoAction
	}
	if s.pressed != transcriptNoAction {
		pressed := s.pressed
		s.pressed = transcriptNoAction
		if menu.actionAt(x, y) == pressed {
			return pressed
		}
		return transcriptNoAction
	}
	if !s.held {
		return transcriptNoAction
	}
	s.held, s.end = false, point
	s.dragged = s.dragged || s.start != point
	if !s.dragged {
		if msg := s.message; msg != nil && msg.approvalRow && s.pane != nil {
			c := s.pane
			c.mu.Lock()
			if c.approvalOpen == nil {
				c.approvalOpen = map[string]bool{}
			}
			c.approvalOpen[msg.key] = !c.approvalExpanded(msg.key)
			c.mu.Unlock()
			*s = transcriptSelection{}
			return transcriptNoAction
		}
		*s = transcriptSelection{}
		v.openVisualizationAt(x, y)
		return transcriptNoAction
	}
	s.menuAt = point
	s.text = v.visitTranscriptSelection(nil)
	if s.draft {
		if s.text == "" {
			*s = transcriptSelection{}
		}
		return transcriptNoAction
	}
	s.glyphs = v.transcriptCopyGlyphs()
	v.startTranscriptMenuAssembly()
	v.message = local("Ctrl+C Copy selected text · Esc Clear selection", "Ctrl+C 复制所选文字 · Esc 取消选择")
	return transcriptNoAction
}

func (v *workspaceView) transcriptRowAt(point transcriptPoint, bubble bool) *selectionRow {
	for i := range v.selectionRows {
		row := &v.selectionRows[i]
		if row.y != point.y {
			continue
		}
		x, width := row.x, textwidth.StringWidth(row.text)
		if bubble {
			x, width = row.hitX, row.hitWidth
		} else if row.border {
			continue
		}
		if point.x >= x && point.x < x+width {
			return row
		}
	}
	return nil
}

func (v *workspaceView) openTranscriptMenuAt(point transcriptPoint) {
	row := v.transcriptRowAt(point, true)
	s := &v.selection
	if row == nil || row.message == nil {
		*s = transcriptSelection{}
		v.message = ""
		return
	}
	start, end := s.limits()
	if s.draft || s.pane != row.pane || !s.dragged || s.text == "" || point.before(start) || end.before(point) {
		*s = transcriptSelection{pane: row.pane, bounds: row.bounds, text: row.message.text, message: row.message}
		s.glyphs = v.transcriptCopyGlyphs()
	} else {
		s.message = row.message
	}
	s.menuAt, s.pressed = point, transcriptNoAction
	v.startTranscriptMenuAssembly()
	v.message = ""
}

func (v *workspaceView) runTranscriptAction(action transcriptAction, x, y int) {
	switch action {
	case transcriptCopy:
		flight := v.newTranscriptCopyFlight(transcriptPoint{x, y})
		if v.copyTranscriptSelection() {
			v.transcriptFlight = flight
		}
	case transcriptFollowUp:
		v.quoteTranscriptSelection()
	case transcriptCopyToDraft:
		pane, text := v.selection.pane, v.selection.text
		if v.paneFocused(pane) && v.copyTranscriptSelection() {
			v.clearMouseSelection()
			(&draftPaste{target: pane}).insert(text)
			v.message = local("Copied into the input.", "已复制并粘贴到发送框。")
		}
	case transcriptCut, transcriptClear, transcriptPaste:
		v.runDraftMenuAction(action)
	}
}

func (v *workspaceView) openDraftMenuAt(point transcriptPoint, hit workspacePaneHit) {
	s := v.selection
	v.clearMouseSelection()
	hit.pane.mu.Lock()
	draft := hit.pane.draft
	edit := &draftEdit{draftLine: draftLine{0, len(draft)}, original: string(draft)}
	if s.draft && s.pane == hit.pane && s.dragged && s.text != "" && len(hit.draftRows) > 0 {
		selection := s.draftRange(hit.draftRows)
		if selection.start < selection.end && selection.end <= len(draft) && string(draft[selection.start:selection.end]) == s.text {
			edit.draftLine = selection
		} else {
			s.dragged = false
		}
	} else {
		s.dragged = false
	}
	pasteEdit := edit
	if !s.dragged {
		cursor := hit.pane.cursor
		pasteEdit = &draftEdit{draftLine: draftLine{cursor, cursor}, original: edit.original}
	}
	text := string(draft[edit.start:edit.end])
	hit.pane.mu.Unlock()
	if !s.dragged {
		s = transcriptSelection{pane: hit.pane, bounds: hit.paneBounds, draft: true}
	}
	s.text, s.draftEdit, s.pasteEdit = text, edit, pasteEdit
	s.menuAt, s.pressed = point, transcriptNoAction
	v.selection = s
	v.selection.glyphs = v.transcriptCopyGlyphs()
	v.startTranscriptMenuAssembly()
}

func (v *workspaceView) quoteTranscriptSelection() {
	s := v.selection
	w := v.workspace
	index := slices.Index(w.tabs, s.pane)
	if index < 0 || s.message == nil || s.message.id == "" {
		return
	}
	v.flushBufferedDraft()
	c := w.tabs[index]
	c.mu.Lock()
	c.referenceMessage(s.message)
	waiting := len(c.prompts) != 0
	c.mu.Unlock()
	w.active, w.overview = index, false
	v.focusSince = time.Now()
	v.selection = transcriptSelection{}
	v.message = local("Quote added to the draft.", "已将引用放入输入框。")
	if waiting {
		v.message = local("Quote added to the draft. Finish the form to edit it.", "引用已加入草稿，填写表单后可继续编辑。")
	}
}

// visitTranscriptSelection works on the transcript content instead of the
// screen's decorative borders and padding.
func (v *workspaceView) visitTranscriptSelection(highlight func(x, y int, glyph rune)) string {
	s := v.selection
	if !s.dragged {
		return ""
	}
	if s.draft {
		return v.visitDraftSelection(highlight)
	}
	start, end := s.limits()
	var selected strings.Builder
	firstLine := true
	for _, row := range v.selectionRows {
		if row.border || row.pane != s.pane || row.y < start.y || row.y > end.y {
			continue
		}
		x := row.x
		var line strings.Builder
		for _, r := range row.text {
			cells := max(1, textwidth.StringWidth(string(r)))
			afterStart := row.y > start.y || x+cells-1 >= start.x
			beforeEnd := row.y < end.y || x <= end.x
			if afterStart && beforeEnd {
				if highlight != nil {
					highlight(x, row.y, r)
				} else {
					line.WriteRune(r)
				}
			}
			x += cells
		}
		if line.Len() > 0 || highlight == nil && row.text == "" && row.y > start.y && row.y < end.y {
			if !firstLine && !row.continuation {
				selected.WriteByte('\n')
			}
			firstLine = false
			selected.WriteString(line.String())
		}
	}
	return selected.String()
}

func (v *workspaceView) copyTranscriptSelection() bool {
	text := v.selection.text
	if v.selection.held {
		text = v.visitTranscriptSelection(nil)
	}
	if text == "" {
		v.selection = transcriptSelection{}
		v.message = local("No text in the selection.", "选区内没有可复制的文字。")
		return false
	}
	if err := writeClipboard(v.screen, text); err != nil {
		v.message = fmt.Sprintf(local("Cannot copy selected text: %v", "无法复制选中的文字：%v"), err)
		return false
	}
	v.selection = transcriptSelection{}
	v.message = local("Copied selected text.", "已复制所选文字。")
	return true
}
