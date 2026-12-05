package codexchat

import (
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

type workspaceTabMenu struct {
	at            transcriptPoint
	pane          *chat
	pressed       int
	pressedRoot   bool
	pressedParent bool
	held          bool
	animated      menuKind
	flight        transcriptFlight
	shown         tabMenuLayout
	root          tabMenuLayout
	screen        transcriptPoint
}

type tabMenuLayout struct {
	bounds     paneBounds
	title      string
	rows       []menuRow
	start, end int
}

func (v *workspaceView) tabMenuLayout(width, height int) tabMenuLayout {
	title, rows := v.menuRows()
	if width < minPaneWidth || height < minPaneHeight+workspaceTop+1 || len(rows) == 0 {
		return tabMenuLayout{}
	}
	state := v.tabMenu
	if v.menu.kind == menuRoot {
		layout := fitTabMenuRoot(title, rows, v.menu.list.Selected, state.at, width, height)
		if pinned := state.root; pinned.bounds.width != 0 && state.screen == (transcriptPoint{width, height}) &&
			v.menu.list.Selected >= pinned.start && v.menu.list.Selected < pinned.end && len(rows) == len(pinned.rows) {
			pinned.rows = rows
			return pinned
		}
		return layout
	}
	parent, selected := v.tabMenuParent(width, height)
	return fitTabMenuChild(parent, selected, title, rows, v.menu.list.Selected, width, height)
}

func (v *workspaceView) tabMenuParent(width, height int) (tabMenuLayout, int) {
	root := v.tabMenuRoot(width, height)
	selected := v.fanTrail[0].menu.list.Selected
	if len(v.fanTrail) == 2 && v.fanTrail[1].menu.kind == menuChatAppearance {
		p := v.fanTrail[1]
		return fitTabMenuChild(root, selected, local("Chat appearance", "聊天界面"), p.rows, p.menu.list.Selected, width, height), p.menu.list.Selected
	}
	return root, selected
}

func fitTabMenuChild(parent tabMenuLayout, parentSelected int, title string, rows []menuRow, selected, width, height int) tabMenuLayout {
	b := parent.bounds
	left, right := b.x, width-(b.x+b.width)
	at := transcriptPoint{b.x + b.width, b.y + 3 + parentSelected - parent.start}
	available := right
	if left > right {
		available = left
	}
	layout := fitTabMenu(title, rows, selected, at, width, height, available)
	if left > right {
		layout.bounds.x = b.x - layout.bounds.width
	}
	return layout
}

func fitTabMenuRoot(title string, rows []menuRow, selected int, at transcriptPoint, width, height int) tabMenuLayout {
	const childMinWidth = 16
	layout := fitTabMenu(title, rows, selected, at, width, height, width-childMinWidth)
	b := &layout.bounds
	right := width - b.x - b.width
	if b.x < childMinWidth && right < childMinWidth {
		if right >= b.x {
			b.x = width - b.width - childMinWidth
		} else {
			b.x = childMinWidth
		}
	}
	return layout
}

func fitTabMenu(title string, rows []menuRow, selected int, at transcriptPoint, width, height, maxWidth int) tabMenuLayout {
	// The title, divider and two frame edges occupy four rows.
	visible := min(len(rows), height-workspaceTop-5)
	selected = min(selected, len(rows)-1)
	start := min(max(selected-visible/2, 0), len(rows)-visible)
	cols := max(textwidth.StringWidth(title)+4, 12)
	for _, row := range rows {
		cols = max(cols, textwidth.StringWidth(fanLabel(row))+6)
	}
	cols = min(cols, maxWidth)
	x := min(max(at.x, 0), width-cols)
	rowsHigh := visible + 4
	y := min(max(at.y, workspaceTop), height-1-rowsHigh)
	return tabMenuLayout{paneBounds{x: x, y: y, width: cols, height: rowsHigh}, title, rows, start, start + visible}
}

func (v *workspaceView) pinTabMenuRoot() {
	state := v.tabMenu
	width, height := v.screen.Size()
	state.root = state.shown
	if state.root.bounds.width == 0 || state.screen != (transcriptPoint{width, height}) ||
		v.menu.list.Selected < state.root.start || v.menu.list.Selected >= state.root.end {
		state.root = v.tabMenuLayout(width, height)
	}
	state.screen = transcriptPoint{width, height}
}

func (v *workspaceView) tabMenuRoot(width, height int) tabMenuLayout {
	state := v.tabMenu
	if state.root.bounds.width != 0 && state.screen == (transcriptPoint{width, height}) {
		return state.root
	}
	parent := v.fanTrail[0]
	state.root = fitTabMenuRoot(local("Workspace options", "工作区选项"), parent.rows, parent.menu.list.Selected,
		state.at, width, height)
	state.screen = transcriptPoint{width, height}
	return state.root
}

func (m tabMenuLayout) rowAt(x, y int) int {
	b := m.bounds
	offset := y - b.y - 3
	if x > b.x && x < b.x+b.width-1 && offset >= 0 && m.start+offset < m.end {
		return m.start + offset
	}
	return -1
}

func (v *workspaceView) handleTabMenuMouse(event *tcell.EventMouse) error {
	width, height := v.screen.Size()
	layout := v.tabMenuLayout(width, height)
	x, y := event.Position()
	row := layout.rowAt(x, y)
	m := v.tabMenu
	switch event.Buttons() {
	case tcell.Button1:
		if !m.held {
			m.held = true
			m.pressed = row
			if layout.contains(x, y) {
				break
			}
			if v.menu.kind != menuRoot {
				parent, _ := v.tabMenuParent(width, height)
				if len(v.fanTrail) == 2 && v.fanTrail[1].menu.kind == menuChatAppearance && parent.contains(x, y) {
					m.pressed, m.pressedParent = parent.rowAt(x, y), true
					break
				}
				root := v.tabMenuRoot(width, height)
				if root.contains(x, y) {
					m.pressed, m.pressedRoot = root.rowAt(x, y), true
					break
				}
			}
			v.closeMenu()
			v.handleSessionMouse(event)
		}
	case tcell.ButtonNone:
		pressed := m.pressed
		root := m.pressedRoot
		m.pressed = -1
		m.pressedRoot = false
		m.held = false
		if m.pressedParent {
			m.pressedParent = false
			parent, _ := v.tabMenuParent(width, height)
			row = parent.rowAt(x, y)
			if row >= 0 && row == pressed {
				v.popMenu()
			}
		}
		if root && v.menu.kind != menuRoot {
			row = v.tabMenuRoot(width, height).rowAt(x, y)
			if row >= 0 && row == pressed {
				v.finishMenuChoice()
			}
		}
		if row >= 0 && row == pressed {
			v.menu.list.Selected = row
			return v.handleMenu(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
		}
	case tcell.WheelUp:
		return v.handleMenu(tcell.NewEventKey(tcell.KeyUp, 0, 0))
	case tcell.WheelDown:
		return v.handleMenu(tcell.NewEventKey(tcell.KeyDown, 0, 0))
	}
	return nil
}

func (m tabMenuLayout) contains(x, y int) bool {
	b := m.bounds
	return x >= b.x && x < b.x+b.width && y >= b.y && y < b.y+b.height
}

func (v *workspaceView) drawTabMenu(width, height int, now time.Time) {
	menu := v.tabMenuLayout(width, height)
	b := menu.bounds
	if b.width == 0 {
		return
	}
	state := v.tabMenu
	bounds := b
	if v.menu.kind != menuRoot {
		root := v.tabMenuRoot(width, height)
		bounds = unionRobotMenuBounds(bounds, root.bounds)
		if len(v.fanTrail) == 2 && v.fanTrail[1].menu.kind == menuChatAppearance {
			parent, selected := v.tabMenuParent(width, height)
			bounds = unionRobotMenuBounds(bounds, parent.bounds)
			v.drawMenuRobot(bounds, now)
			v.paintTabMenu(root, v.fanTrail[0].menu.list.Selected)
			v.paintTabMenu(parent, selected)
		} else {
			v.drawMenuRobot(bounds, now)
			v.paintTabMenu(root, v.fanTrail[0].menu.list.Selected)
		}
	} else {
		if state.screen != (transcriptPoint{width, height}) ||
			(state.root.bounds.width != 0 && (v.menu.list.Selected < state.root.start || v.menu.list.Selected >= state.root.end)) {
			state.root = tabMenuLayout{}
		}
		state.shown = menu
		state.screen = transcriptPoint{width, height}
		v.drawMenuRobot(bounds, now)
	}
	if state.animated != v.menu.kind {
		state.animated = v.menu.kind
		state.flight = transcriptFlight{}
		if !v.workspace.motionOff && (v.menu.kind != menuRoot || state.root.bounds.width == 0) {
			state.flight = menu.assemble(width, height, v.menu.list.Selected, now)
		}
	}
	if !v.workspace.motionOff && state.flight.menuBounds == b && state.flight.active(now) {
		state.flight.draw(v.screen, now)
		return
	}
	state.flight = transcriptFlight{}
	v.paintTabMenu(menu, v.menu.list.Selected)
	v.screen.HideCursor()
	if v.menu.kind == menuModelText {
		x := b.x + 2 + textwidth.StringWidth(menu.label(0, v.menu.list.Selected))
		v.screen.ShowCursor(min(x, b.x+b.width-2), b.y+3)
	}
	if v.menu.notice != "" {
		v.renderWorkspaceFooter(width, height-1, v.menu.notice, now)
	}
}

func (v *workspaceView) paintTabMenu(menu tabMenuLayout, selected int) {
	clearTranscriptMenuBackground(v.screen, menu.bounds)
	menu.draw(v.screen, selected)
}

func (m tabMenuLayout) label(i, selected int) string {
	prefix := "  "
	if i == selected {
		prefix = "▸ "
	}
	return prefix + textwidth.Truncate(fanLabel(m.rows[i]), m.bounds.width-6)
}

func (m tabMenuLayout) rowColor(i, selected int) visual.RGB {
	if m.rows[i].disabled {
		return ink.Muted
	}
	if i == selected {
		return ink.Warning
	}
	return ink.Text
}

func (m tabMenuLayout) fragments(selected int) []transcriptParticle {
	b := m.bounds
	line := strings.Repeat("─", b.width-2)
	rail := make([]string, b.height-2)
	for i := range rail {
		rail[i] = "│"
	}
	rail[1] = ""
	parts := []transcriptParticle{
		{lines: []string{"┌" + line + "┐"}, target: transcriptPoint{b.x, b.y}, color: readyBlue, border: true},
		{lines: rail, target: transcriptPoint{b.x, b.y + 1}, color: readyBlue, border: true},
		{lines: rail, target: transcriptPoint{b.x + b.width - 1, b.y + 1}, color: readyBlue, border: true},
		{lines: []string{"└" + line + "┘"}, target: transcriptPoint{b.x, b.y + b.height - 1}, color: readyBlue, border: true},
		{lines: []string{"├" + line + "┤"}, target: transcriptPoint{b.x, b.y + 2}, color: readyBlue, border: true},
		{lines: []string{textwidth.Truncate(m.title, b.width-4)}, target: transcriptPoint{b.x + 2, b.y + 1}, color: ink.Text},
	}
	for i := m.start; i < m.end; i++ {
		parts = append(parts, transcriptParticle{
			lines: []string{m.label(i, selected)}, target: transcriptPoint{b.x + 2, b.y + 3 + i - m.start},
			color: m.rowColor(i, selected), swatch: m.rows[i].swatch,
		})
	}
	return parts
}

func (m tabMenuLayout) draw(screen tcell.Screen, selected int) {
	width, height := screen.Size()
	for _, part := range m.fragments(selected) {
		part.draw(screen, part.target, width, height, baseStyle.Foreground(inkColor(part.color)), part.border)
	}
	if m.start > 0 {
		screen.SetContent(m.bounds.x+m.bounds.width-2, m.bounds.y+2, '↑', nil, chartDim)
	}
	if m.end < len(m.rows) {
		screen.SetContent(m.bounds.x+m.bounds.width-2, m.bounds.y+m.bounds.height-1, '↓', nil, chartDim)
	}
}

func (m tabMenuLayout) assemble(width, height, selected int, now time.Time) transcriptFlight {
	f := transcriptFlight{started: now, assembling: true, menuBounds: m.bounds}
	parts := m.fragments(selected)
	for i, part := range parts {
		index, span := time.Duration(i), time.Duration(len(parts)-1)
		part.delay = transcriptMenuDuration * 37 / 100 * index / span
		arrival := transcriptMenuDuration * (53*span + 47*index) / (100 * span)
		part.duration = arrival - part.delay
		f.add(part)
	}
	f.assemble(width, height)
	return f
}
