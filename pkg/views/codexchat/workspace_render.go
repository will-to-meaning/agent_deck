package codexchat

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	minPaneWidth  = 36
	minPaneHeight = 12
	workspaceTop  = 4
)

type sessionStatus struct {
	text  string
	mark  rune
	color tcell.Color
}

// status is read while holding the session lock.
func (c *chat) status() sessionStatus {
	switch {
	case len(c.prompts) > 0:
		return sessionStatus{local("Waiting for input", "等待选择"), '!', inkColor(ink.Warning)}
	case c.working:
		return sessionStatus{local("Running", "运行中"), '●', inkColor(ink.Accent)}
	case c.ready:
		switch c.lastTurnStatus {
		case "completed":
			return sessionStatus{local("Done", "已完成"), '✓', inkColor(ink.Success)}
		case "failed":
			return sessionStatus{local("Failed", "失败"), '×', inkColor(ink.Danger)}
		case "interrupted":
			return sessionStatus{local("Interrupted", "已中断"), '–', inkColor(ink.Muted)}
		default:
			return sessionStatus{local("Ready", "就绪"), '○', inkColor(readyBlue)}
		}
	case c.notice != "":
		return sessionStatus{local("Unavailable", "不可用"), '×', inkColor(ink.Danger)}
	default:
		return sessionStatus{local("Connecting", "正在连接"), '…', inkColor(ink.Muted)}
	}
}

func (v *workspaceView) Render() error {
	if v.paste != nil {
		return nil
	}
	if v.bufferedDraft != nil {
		if time.Now().Before(v.draftDeadline) {
			return nil
		}
		v.flushBufferedDraft()
	}
	screen := v.screen
	w := v.workspace
	v.statusAnimating = false
	v.visualizations = v.visualizations[:0]
	defer v.updateVisualizationMouse()
	width, height := screen.Size()
	screen.Fill(' ', baseStyle)
	screen.HideCursor()
	defer screen.Show()
	defer v.renderRootFan(width, height)
	if width < minPaneWidth || height < minPaneHeight+workspaceTop+1 {
		if v.closingAll {
			v.startPaneMotion()
			v.scheduleFrame(v.elapsed())
		} else {
			v.stopFrame()
		}
		textwidth.Draw(screen, 0, 0, textwidth.Truncate(local("Resize terminal · Esc Back", "请放大终端 · Esc 返回"), width), chartDim)
		return nil
	}
	elapsed := v.elapsed()
	v.startPaneMotion()
	defer v.scheduleFrame(elapsed)
	if len(w.tabs) == 0 && v.motion == nil {
		v.renderEmpty(width, height, elapsed)
		return nil
	}
	area := paneBounds{width: width, height: height - workspaceTop - 1, y: workspaceTop}
	focus := w.active
	preview := v.previewWindow()
	if preview >= 0 {
		focus = preview
	}
	panes, paneCount := v.paneFrames(area, focus)
	mode := local("Single", "单窗")
	if w.split {
		mode = local("Split", "分屏")
	}
	var waiting, running int
	statuses := make([]sessionStatus, len(w.tabs))
	for i, c := range w.tabs {
		c.mu.Lock()
		statuses[i] = c.status()
		c.mu.Unlock()
		switch statuses[i].mark {
		case '!':
			waiting++
		case '●':
			running++
		}
	}
	header := fmt.Sprintf(local("Agent Workspace · %s %d/%d", "Agent 工作区 · %s %d/%d"), mode, paneCount, len(w.tabs))
	counts := fmt.Sprintf(local("%d running  ·  %d waiting", "%d 运行中  ·  %d 等待选择"), running, waiting)
	chrome := focusStyle.Background(inkColor(ink.Surface))
	paintRow(screen, 0, 0, width, chrome)
	countsX := (width - textwidth.StringWidth(counts)) / 2
	if countsX >= 10 {
		textwidth.Draw(screen, 2, 0, textwidth.Truncate(header, countsX-4), chrome)
	}
	textwidth.DrawCentered(screen, width, 0, counts, chrome.Bold(true))
	selecting := !w.overview || preview >= 0
	tabFocus := -1
	if selecting {
		tabFocus = focus
	}
	now := time.Now()
	if len(w.tabs) > 0 {
		v.renderTabs(width, statuses, now, tabFocus)
	}
	for i, entry := range panes {
		bounds := entry.bounds
		c := entry.chat
		focused := selecting && focus < len(w.tabs) && c == w.tabs[focus]
		flashing := preview >= 0 && c == w.tabs[preview] && !w.motionOff && visual.Blink(time.Since(v.menu.flashAt))
		content := bounds
		framed := entry.framed
		if framed {
			content = paneBounds{x: bounds.x + 1, y: bounds.y + 1, width: bounds.width - 2, height: bounds.height - 2}
		}
		pane := &paneScreen{Screen: screen, paneBounds: content, focused: focused && !entry.reveal, dimmed: selecting && !focused && !entry.reveal, flashing: flashing}
		if !entry.reveal {
			pane.addVisualization = func(link visualizationHit) { v.visualizations = append(v.visualizations, link) }
		}

		var top, bottom int
		if entry.reveal {
			top, bottom = visual.SplitLines(bounds.height, entry.openness)
			top, bottom = bounds.y+top, bounds.y+bottom
			pane.clipped, pane.clipTop, pane.clipBottom = true, top, bottom
		}
		c.mu.Lock()
		showMotion := pane.focused || !selecting && c.status().mark == '●'
		if showMotion && !w.motionOff && !entry.reveal && content.width >= minPaneWidth && content.height >= minPaneHeight {
			pane.focusElapsed = elapsed
			pane.statusFrameAt = now
			pane.statusPhase = time.Duration(i) * 210 * time.Millisecond
			v.statusAnimating = v.statusAnimating || c.statusAnimationActive(now)
		}
		c.screen = pane
		c.render()
		c.screen = nil
		c.mu.Unlock()
		if entry.reveal {
			v.drawSplitLines(bounds, top, bottom)
		} else if framed {
			v.drawPaneFrame(bounds, focused, flashing, elapsed)
		}
	}
	if v.ctrlHintReady && v.menu.kind == menuNone && !v.closingAll && len(w.tabs) > 1 && nativeCtrlDown() {
		v.drawCtrlHint(area)
	}
	if left := time.Until(v.modelToastUntil); left > 0 {
		label := textwidth.Truncate(v.modelToast, width-6)
		cols := textwidth.StringWidth(label)
		x, y := (width-cols)/2, height/2
		strength := 1.0
		if !w.motionOff {
			strength = min(1.0, float64(left)/float64(300*time.Millisecond))
		}
		rect := visual.FanRect{X: x - 1, Y: y - 1, Width: cols + 2, Height: 3}
		v.shadeRegions(visual.FanRect{Width: width, Height: height}, []visual.FanRect{rect}, strength, 3)
		style := baseStyle.Foreground(inkColor(visual.Mix(ink.Background, ink.Accent, strength))).Bold(true)
		for col := x; col < x+cols; col++ {
			v.clearFanCell(visual.FanRect{Width: width, Height: height}, col, y)
		}
		textwidth.Draw(screen, x, y, label, style)
	}
	footer := local("F1 Options · Ctrl+Arrows Switch · F6 Split · F7 Close · F8 Overview · Esc Back · Alt+M Motion", "F1 选项 · Ctrl+方向键 切换 · F6 分屏 · F7 关闭 · F8 总览 · Esc 返回 · Alt+M 动效")
	if w.overview {
		footer = local("Overview · F8 Exit overview · Ctrl+Arrows Focus · F1 Options · Esc Back", "总览 · F8 退出总览 · Ctrl+方向键 选择窗口 · F1 选项 · Esc 返回")
	}
	if waiting > 0 {
		footer = local("Tab Focus a waiting form · ", "Tab 跳到待填写的表单 · ") + footer
	}
	if v.message != "" {
		footer = v.message
	}
	if v.closingAll {
		footer = local("Closing windows…", "正在逐个关闭窗口…")
	}
	paintRow(screen, 0, height-1, width, chrome)
	textwidth.Draw(screen, 2, height-1, textwidth.Truncate(footer, width-4), chrome)
	return nil
}

func (v *workspaceView) renderTabs(width int, statuses []sessionStatus, now time.Time, focus int) {
	w := v.workspace
	const minTabWidth = 12
	visible := min(len(statuses), max(1, width/minTabWidth))
	anchor := focus
	if anchor < 0 {
		anchor = w.active
	}
	start := min(max(anchor-visible/2, 0), len(statuses)-visible)
	for slot := range visible {
		i := start + slot
		x, end := slot*width/visible, (slot+1)*width/visible
		tabWidth := end - x
		status := statuses[i]
		selected := i == focus
		label := strconv.Itoa(i+1) + " " + filepath.Base(w.tabs[i].project)
		labelStyle := baseStyle
		if selected {
			label = "▸ " + label
			labelStyle = labelStyle.Foreground(inkColor(ink.Success)).Bold(true)
		}
		edgeColor := visual.RGB(status.color.Hex())
		var left, right visual.Band
		if status.mark == '●' {
			edgeColor = visual.Mix(flowCyan, flowViolet, .45)
			if !w.motionOff {
				left, right = runningBands(tabWidth, now, time.Duration(i)*210*time.Millisecond)
				v.statusAnimating = true
			}
		}
		for col := range tabWidth {
			a, b := left.Strength(col), right.Strength(col)
			color := visual.Mix(edgeColor, flowCyan, a)
			color = visual.Mix(color, flowViolet, b)
			frame := baseStyle.Foreground(inkColor(color)).Bold(selected)
			top, bottom := '─', '─'
			switch col {
			case 0:
				top, bottom = '╭', '╰'
			case tabWidth - 1:
				top, bottom = '╮', '╯'
			}
			v.screen.SetContent(x+col, 1, top, nil, frame)
			v.screen.SetContent(x+col, 3, bottom, nil, frame)
			if col == 0 || col == tabWidth-1 {
				v.screen.SetContent(x+col, 2, '│', nil, frame)
				continue
			}
			tint := visual.Mix(ink.Background, flowCyan, .56*a)
			tint = visual.Mix(tint, flowViolet, .56*b)
			v.screen.SetContent(x+col, 2, ' ', nil, baseStyle.Background(inkColor(tint)))
		}
		col := x + 2
		for _, r := range textwidth.Truncate(label, tabWidth-5) {
			_, _, cell, _ := v.screen.GetContent(col, 2)
			_, background, _ := cell.Decompose()
			v.screen.SetContent(col, 2, r, nil, labelStyle.Background(background))
			col += max(1, textwidth.StringWidth(string(r)))
		}
		_, _, markerCell, _ := v.screen.GetContent(end-3, 2)
		v.screen.SetContent(end-3, 2, status.mark, nil, markerCell.Foreground(status.color).Bold(true))
	}
}

type paneBounds struct{ x, y, width, height int }

func arrangePanes(area paneBounds, count, active int, split bool) ([]paneBounds, int) {
	if count <= 1 || !split {
		return []paneBounds{area}, active
	}
	maxCols := max(1, (area.width+1)/(minPaneWidth+3))
	maxRows := max(1, (area.height+1)/(minPaneHeight+3))
	cols := min(maxCols, max(2, (count+maxRows-1)/maxRows))
	capacity := cols * maxRows
	start := active / capacity * capacity
	visible := min(count-start, capacity)
	cols = min(cols, visible)
	rows := (visible + cols - 1) / cols
	panes := make([]paneBounds, visible)
	for i := range panes {
		row, col := i/cols, i%cols
		columnsInRow := min(cols, visible-row*cols)
		left, right := col*(area.width+1)/columnsInRow, (col+1)*(area.width+1)/columnsInRow-1
		top, bottom := row*(area.height+1)/rows, (row+1)*(area.height+1)/rows-1
		panes[i] = paneBounds{x: area.x + left, y: area.y + top, width: right - left, height: bottom - top}
	}
	return panes, start
}

// paneScreen clips local drawing to a rectangle and gives cursor control to
// the focused pane. The workspace owns clearing, event polling, and flushing.
type paneScreen struct {
	tcell.Screen
	paneBounds
	focused             bool
	dimmed, flashing    bool
	dimStyles           map[tcell.Style]tcell.Style
	clipped             bool
	clipTop, clipBottom int
	focusElapsed        time.Duration
	statusFrameAt       time.Time
	statusPhase         time.Duration
	addVisualization    func(visualizationHit)
}

func (p *paneScreen) Size() (int, int) { return p.width, p.height }
func (p *paneScreen) Clear()           {}
func (p *paneScreen) Show()            {}
func (p *paneScreen) HideCursor()      {}

func (p *paneScreen) contains(x, y int) bool {
	return x >= 0 && y >= 0 && x < p.width && y < p.height && (!p.clipped || y+p.y > p.clipTop && y+p.y < p.clipBottom)
}

func (p *paneScreen) SetContent(x, y int, mainc rune, combc []rune, style tcell.Style) {
	if p.contains(x, y) && (x < p.width-1 || textwidth.StringWidth(string(mainc)) <= 1) {
		if p.dimmed {
			dim, ok := p.dimStyles[style]
			if !ok {
				if p.dimStyles == nil {
					p.dimStyles = make(map[tcell.Style]tcell.Style)
				}
				fg, bg, _ := style.Decompose()
				dim = style.Foreground(dimColor(fg, ink.Text, .32)).Background(dimColor(bg, ink.Background, .30)).Bold(false)
				if ul := style.GetUnderlineColor(); ul != tcell.ColorDefault {
					dim = dim.Underline(dimColor(ul, ink.Text, .32))
				}
				p.dimStyles[style] = dim
			}
			style = dim
		}
		p.Screen.SetContent(x+p.x, y+p.y, mainc, combc, style)
	}
}

func dimColor(color tcell.Color, fallback visual.RGB, strength float64) tcell.Color {
	rgb := fallback
	if hex := color.Hex(); hex >= 0 {
		rgb = visual.RGB(hex)
	}
	return inkColor(visual.Mix(ink.Background, rgb, strength))
}

func (p *paneScreen) GetContent(x, y int) (rune, []rune, tcell.Style, int) {
	if p.contains(x, y) {
		return p.Screen.GetContent(x+p.x, y+p.y)
	}
	return ' ', nil, tcell.StyleDefault, 1
}

func (p *paneScreen) ShowCursor(x, y int) {
	if p.focused && p.contains(x, y) {
		p.Screen.ShowCursor(x+p.x, y+p.y)
	}
}
