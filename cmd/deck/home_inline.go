package main

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/ui/transition"
	"github.com/kira-peter/agent_deck/pkg/views"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	visual "github.com/will-to-meaning/terminal_visuals"
)

type homeReturn struct {
	menus []*homeMenu
	robot bool
}

type homeInlineLayout struct {
	bounds   image.Rectangle
	selected int
	below    bool
}

func (m model) inlineLayout() homeInlineLayout {
	menu, entry := m.selector.MenuBounds(), m.selector.SelectedEntry()
	if menu.Empty() {
		return homeInlineLayout{}
	}
	if m.inlineRobot != nil {
		top := menu.Max.Y + 1
		if m.width < 16 || m.height-1-top < 6 {
			return homeInlineLayout{}
		}
		return homeInlineLayout{bounds: image.Rect(0, top, m.width, m.height-1), below: true}
	}
	if len(m.inlineMenus) == 0 {
		return homeInlineLayout{}
	}
	list := m.inlineMenus[len(m.inlineMenus)-1]
	rows := max(1, len(list.choices))
	want := 12
	for _, choice := range list.choices {
		want = max(want, textwidth.StringWidth(choice.label)+2)
	}
	left := menu.Max.X + 6
	if available := m.width - left - 1; available >= min(14, want) {
		top := max(4, min(entry.Min.Y, m.height-5-rows))
		width := min(available, want)
		return homeInlineLayout{bounds: image.Rect(left, top, left+width, top+rows), selected: list.selected}
	}
	top := menu.Max.Y + 2
	if top+rows >= m.height-1 {
		return homeInlineLayout{}
	}
	width := min(m.width-4, want)
	left = (m.width - width) / 2
	return homeInlineLayout{bounds: image.Rect(left, top, left+width, top+rows), selected: list.selected, below: true}
}

func (m model) updateInline(key string) (tea.Model, tea.Cmd) {
	now := time.Now()
	if key == "ctrl+c" {
		return m.requestExit()
	}
	if m.inlineRobot != nil {
		if !m.stageClosing.IsZero() {
			return m.animateHome(now)
		}
		stage := m.inlineRobot
		switch key {
		case "esc", "backspace":
			if m.homeRobotDesign().ID != m.robot.ID {
				m.robotMorph = homeMorph{}
			}
			m.stageClosing = now
		case "left", "right":
			step := 1
			if key == "left" {
				step = -1
			}
			stage.move(step, now, inlineStageArea(m.inlineLayout().bounds))
		case "enter":
			if !m.inlineLayout().bounds.Empty() && stage.selectCurrent() {
				d := stage.settings.Active()
				if m.homeRobotDesign().ID != d.ID {
					m.robotMorph = homeMorph{}
				}
				m.robot = d
				m.stageClosing = now
			}
		case "b", "B":
			d := stage.designs[stage.selected]
			return m.launchHomeView(robotStageID, &robotStage{board: newRobotBoard(d), boardOnly: true, initialID: d.ID})
		}
		return m.animateHome(now)
	}
	list := m.inlineMenus[len(m.inlineMenus)-1]
	n := len(list.choices)
	switch key {
	case "esc", "left", "backspace":
		m.inlineMenus = m.inlineMenus[:len(m.inlineMenus)-1]
	case "up", "k":
		if n > 0 {
			list.selected = (list.selected + n - 1) % n
		}
	case "down", "j":
		if n > 0 {
			list.selected = (list.selected + 1) % n
		}
	case "enter", "right":
		if n == 0 {
			break
		}
		view := list.choices[list.selected].open()
		if submenu, ok := view.(*homeMenu); ok {
			m.inlineMenus = append(m.inlineMenus, submenu)
			break
		}
		return m.launchHomeView(view.Metadata().ID, view)
	}
	return m.animateHome(now)
}

func (m model) launchHomeView(id string, view views.View) (tea.Model, tea.Cmd) {
	// Keep the root entry highlighted when a nested full-screen view closes.
	m.returnHomeID = m.selector.GetSelectedViewID()
	m.returnInline = homeReturn{menus: m.inlineMenus, robot: m.inlineRobot != nil}
	m.selectedViewID, m.nextView = id, view
	m.inlineRobot, m.inlineMenus = nil, nil
	m.homeContext = image.Rectangle{}
	m.selector.SetCompact(false)
	if m.selector.StartTransition(false) {
		return m, frameCmd()
	}
	return m, tea.Quit
}

func (m model) drawInline(panel *homePanel, now time.Time) {
	layout := m.inlineLayout()
	if m.inlineRobot != nil {
		if layout.bounds.Empty() {
			m.homeHint(panel, robotText("Enlarge terminal · Esc Back · B Drawing board", "请放大终端 · Esc 返回 · B 画板"))
			return
		}
		m.drawInlineStage(panel, layout.bounds, now)
		return
	}
	if len(m.inlineMenus) == 0 {
		return
	}
	list := m.inlineMenus[len(m.inlineMenus)-1]
	if layout.bounds.Empty() {
		m.homeHint(panel, robotText("Enlarge terminal · Esc Back", "请放大终端 · Esc 返回"))
		return
	}
	if len(list.choices) == 0 {
		line := textwidth.Truncate(robotText("No agents found", "未找到 Agent"), layout.bounds.Dx())
		drawStageText(panel, layout.bounds.Min.X, layout.bounds.Min.Y, line, stageMuted)
	} else {
		for i, option := range list.choices {
			style, prefix := stageMuted, "  "
			if i == list.selected {
				style, prefix = homeWireStyle, "› "
			}
			label := textwidth.Truncate(prefix+option.label, layout.bounds.Dx())
			drawStageText(panel, layout.bounds.Min.X, layout.bounds.Min.Y+i, label, style)
		}
	}
	m.homeHint(panel, robotText("↑↓ Select · Enter Open · Esc Back", "↑↓ 选择 · Enter 打开 · Esc 返回"))
}

func (m model) homeHint(panel *homePanel, label string) {
	y := panel.area.Max.Y - 1
	for x := panel.area.Min.X; x < panel.area.Max.X; x++ {
		panel.SetContent(x, y, ' ', nil, tcell.StyleDefault)
	}
	label = textwidth.Truncate(label, m.width-2)
	gap := max(0, (m.width-textwidth.StringWidth(label))/2)
	drawStageText(panel, gap, y, label, tcell.StyleDefault.Foreground(tcell.ColorGray))
}

const stageCloseTime = 1650 * time.Millisecond
const stageGripReleaseTime = 95 * time.Millisecond
const stageOpenTime = 320 * time.Millisecond
const stageEntranceTime = 1800 * time.Millisecond

func (m model) stageProgress(now time.Time) float64 {
	if m.stageClosing.IsZero() {
		return 0
	}
	if !codexchat.MotionEnabled() {
		return 1
	}
	return min(1, max(0, float64(now.Sub(m.stageClosing))/float64(stageCloseTime)))
}

func (m model) stageOpeningProgress(now time.Time) float64 {
	if m.stageOpened.IsZero() || !codexchat.MotionEnabled() {
		return 1
	}
	return min(1, max(0, float64(now.Sub(m.stageOpened))/float64(stageOpenTime)))
}

func (m model) stageEntranceProgress(now time.Time) float64 {
	if m.stageOpened.IsZero() || !codexchat.MotionEnabled() {
		return 1
	}
	return min(1, max(0, float64(now.Sub(m.stageOpened))/float64(stageEntranceTime)))
}

func inlineStageArea(frame image.Rectangle) image.Rectangle {
	return image.Rect(frame.Min.X, frame.Min.Y+1, frame.Max.X, frame.Max.Y)
}

func (m model) drawInlineStage(panel *homePanel, frame image.Rectangle, now time.Time) {
	stage := m.inlineRobot
	inner := inlineStageArea(frame)
	closing := m.stageProgress(now)
	opening := m.stageOpeningProgress(now)
	poseAt := now
	if closing > 0 {
		poseAt = m.stageClosing
	}
	offset, _ := stage.offsetAt(poseAt)
	grip := stage.grab.at(poseAt, -offset).box(inner)
	m.drawStageCap(panel, frame, grip, opening, closing, now)
	if closing < 1 {
		shine := -1.0
		if codexchat.MotionEnabled() {
			shine = stage.shimmerAt(poseAt)
		}
		transition := stageTransition{phase: closing}
		if m.stageClosing.IsZero() {
			transition = stageTransition{opening: true, phase: m.stageEntranceProgress(now)}
		} else {
			transition.unrevealed = 1 - m.stageEntranceProgress(m.stageClosing)
		}
		stage.drawCarouselFrame(panel, inner, panel.area, offset, m.robotClosed, true, transition, shine)
	}
	if stage.notice != "" {
		m.homeHint(panel, stage.notice)
	} else {
		m.homeHint(panel, robotText("← → Browse · Enter Select · B Draw · Esc Back", "← → 切换 · Enter 选用 · B 画板 · Esc 返回"))
	}
}

func (m model) drawStageCap(panel *homePanel, frame, grip image.Rectangle, opening, closing float64, now time.Time) {
	center := image.Pt(grip.Min.X+grip.Dx()/2, grip.Min.Y)
	width, legs := grip.Dx(), grip.Dy()-1
	attached := true
	releaseAt := m.stageClosing.Add(stageCloseTime)
	if closing >= 1 && !now.Before(releaseAt.Add(stageGripReleaseTime)) {
		route, length, _ := m.childWire.trace(now)
		drawHomeWire(panel, route, length)
		return
	}
	spread := 1.0
	if closing >= 1 {
		spread = 1 - visual.EaseInOutCubic(float64(now.Sub(releaseAt))/float64(stageGripReleaseTime))
	}
	if opening < 1 && closing < 1 {
		route, length, _ := m.childWire.trace(now)
		drawHomeWire(panel, route, length)
		if length <= 0 {
			return
		}
		center = route[int(math.Ceil(length))-1]
		attached = center.Y >= frame.Min.Y
		spread = visual.EaseInOutCubic((opening - .42) / .58)
	} else {
		route := stageGripRoute(m.selector.SelectedEntry(), m.selector.MenuBounds(), frame, center)
		drawHomeWire(panel, route, float64(len(route)))
	}
	if !attached {
		return
	}
	width = 1 + int(math.Round(float64(width-1)*spread))
	legs = int(math.Round(float64(legs) * spread))
	if width < 2 {
		return
	}
	left := center.X - width/2
	row := "┌" + strings.Repeat("─", width-2) + "┐"
	if attached && width > 2 {
		middle := center.X - left
		row = "┌" + strings.Repeat("─", middle-1) + "┴" + strings.Repeat("─", width-middle-2) + "┐"
	}
	drawStageText(panel, left, center.Y, row, homeWireStyle)
	for y := center.Y + 1; y <= center.Y+legs; y++ {
		panel.SetContent(left, y, '│', nil, homeWireStyle)
		panel.SetContent(left+width-1, y, '│', nil, homeWireStyle)
	}
}

type panelCell struct {
	ch    rune
	style tcell.Style
}

type homePanel struct {
	area  image.Rectangle
	base  []string
	cells [][]panelCell
}

func newHomePanel(area image.Rectangle, base []string) *homePanel {
	return &homePanel{area: area, base: base, cells: make([][]panelCell, area.Dy())}
}

func (p *homePanel) row(y int) []panelCell {
	if row := p.cells[y]; row != nil {
		return row
	}
	row := make([]panelCell, p.area.Dx())
	for x, cell := range transition.FromANSI(p.base[y:y+1], p.area.Dx())[0] {
		ch := cell.R
		if cell.Width == 0 {
			ch = -1
		}
		row[x] = panelCell{ch: ch, style: cell.Style}
	}
	p.cells[y] = row
	return row
}

func (p *homePanel) SetContent(x, y int, ch rune, _ []rune, style tcell.Style) {
	point := image.Pt(x, y)
	if !point.In(p.area) {
		return
	}
	width := textwidth.StringWidth(string(ch))
	if width < 1 || x+width > p.area.Max.X {
		return
	}
	row := p.row(y - p.area.Min.Y)
	index := x - p.area.Min.X
	for i := index; i < index+width; i++ {
		if row[i].ch == -1 {
			row[i-1] = panelCell{ch: ' ', style: row[i-1].style}
		} else if i+1 < len(row) && row[i+1].ch == -1 {
			row[i+1] = panelCell{ch: ' ', style: row[i].style}
		}
	}
	row[index] = panelCell{ch: ch, style: style}
	if width > 1 {
		row[index+1] = panelCell{ch: -1}
	}
}

func (p *homePanel) rows() []string {
	lines := make([]string, p.area.Dy())
	for y := range lines {
		var line strings.Builder
		var style tcell.Style
		row := p.cells[y]
		if row == nil {
			lines[y] = p.base[y]
			continue
		}
		for len(row) > 0 {
			last := row[len(row)-1]
			if (last.ch != ' ' && last.ch != 0) || last.style != tcell.StyleDefault {
				break
			}
			row = row[:len(row)-1]
		}
		for _, cell := range row {
			if cell.ch == -1 {
				continue
			}
			if cell.style != style {
				style = cell.style
				line.WriteString("\033[0m")
				fg, bg, attr := style.Decompose()
				if attr&tcell.AttrBold != 0 {
					line.WriteString("\033[1m")
				}
				for _, item := range []struct {
					color   tcell.Color
					channel int
				}{{fg, 38}, {bg, 48}} {
					if item.color == tcell.ColorDefault {
						continue
					}
					r, g, b := item.color.RGB()
					fmt.Fprintf(&line, "\033[%d;2;%d;%d;%dm", item.channel, r, g, b)
				}
			}
			ch := cell.ch
			if ch == 0 {
				ch = ' '
			}
			line.WriteRune(ch)
		}
		if style != tcell.StyleDefault {
			line.WriteString("\033[0m")
		}
		lines[y] = line.String()
	}
	return lines
}

func newInlineRobot() *robotStage {
	settings := robot.Load()
	stage := &robotStage{settings: settings, designs: settings.Designs()}
	stage.focus(settings.Active().ID)
	return stage
}
