package codexchat

import (
	"math"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

type fanParent struct {
	menu workspaceMenu
	rows []menuRow
}

func (v *workspaceView) rootMenuRows() []menuRow {
	open, running := v.workspace.exitStatus()
	empty := open == 0
	canToggle := v.fanPane >= 0 && v.fanPane < open && (!v.workspace.overview || v.tabMenu != nil)
	state, mode := "", ""
	canRestart, canOpenNative := false, false
	closeLabel := local("Close window", "关闭窗口")
	tokenChartLabel := local("Show Token chart", "显示 Token 图表")
	if !empty {
		index := v.menuTarget()
		c := v.workspace.tabs[index]
		c.mu.Lock()
		if !c.chartCollapsed && v.canExpandPaneTokenChart(c, index) {
			tokenChartLabel = local("Hide Token chart", "收起 Token 图表")
		}
		c.mu.Unlock()
	}
	if canToggle {
		closeLabel = local("Close current window", "关闭当前窗口")
		c := v.workspace.tabs[v.fanPane]
		c.mu.Lock()
		canRestart = c.canRestart()
		canOpenNative = canRestart && c.project != ""
		mode = c.nextMode().label()
		state = local("Off", "关")
		if c.autoApprove {
			state = local("On", "开")
		}
		c.mu.Unlock()
	}
	return []menuRow{
		{label: local("Theme", "主题"), detail: themeName(currentTheme)},
		{label: local("Window model", "窗口模型"), disabled: empty},
		{label: local("Open session", "打开会话")},
		{label: local("Open new project", "打开新项目")},
		{label: local("Close current window and open in native Agent", "关闭当前窗口并用原生 Agent 打开"), disabled: !canOpenNative},
		{label: local("Restart current window", "重启当前窗口"), disabled: !canRestart},
		{label: closeLabel, disabled: empty},
		{label: local("Work mode", "工作模式"), detail: mode, disabled: !canToggle},
		{label: local("Chat appearance", "聊天界面")},
		{label: local("Language", "语言"), detail: workspaceLanguages[workspaceLanguageSelected()].label},
		{label: tokenChartLabel, disabled: empty},
		{label: local("Auto-approve operations", "自动同意操作"), detail: state, disabled: !canToggle},
		{label: local("Close Deck", "关闭 Deck"), disabled: running > 0},
		{label: local("Restart Deck", "重启 Deck"), disabled: !v.workspace.canRestartDeck()},
	}
}

func (v *workspaceView) fanClosing() bool {
	return !v.workspace.motionOff && !v.fanClosedAt.IsZero() && time.Since(v.fanClosedAt) < visual.FanCloseDuration
}

func (v *workspaceView) renderRootFan(width, height int) {
	if v.tabMenu != nil {
		v.drawTabMenu(width, height, time.Now())
		return
	}
	if v.menu.kind == menuNone && !v.fanClosing() {
		return
	}
	area := v.fanArea(width, height)
	if area.Width < 22 || area.Height < 5 {
		return
	}
	_, rows := v.menuRows()
	closing := v.menu.kind == menuNone
	selected, elapsed := v.menu.list.Selected, time.Since(v.menu.openedAt)
	wrapping := !closing && !v.workspace.motionOff && v.menu.wrap.Active(time.Now())
	if wrapping {
		selected = v.menu.wrap.Selection(time.Now())
	}
	if closing {
		rows = v.rootMenuRows()
		selected, elapsed = v.fanClosedSelection, time.Since(v.fanClosedAt)
	}
	levels := v.fanLayouts(width, height, rows, selected, closing)
	for i, level := range levels {
		last := i == len(levels)-1
		age := visual.FanOpenDuration(len(level.rows))
		if last && !v.workspace.motionOff && !wrapping {
			age = elapsed
		}
		v.drawFan(area, level, age, last && closing, !last)
	}
	anchor := levels[len(levels)-1].layout.Anchor
	if !closing {
		v.screen.HideCursor()
		if v.menu.kind == menuModelText && anchor.Width > 0 {
			v.screen.ShowCursor(min(anchor.X+anchor.Width, area.X+area.Width-1), anchor.Y)
		}
		if v.menu.notice != "" {
			y := min(area.Y+area.Height-1, area.Y+area.Height/2+2)
			textwidth.Draw(v.screen, area.X+2, y, textwidth.Truncate(v.menu.notice, area.Width-4), chartDim)
		}
	}
}

func fanLabel(row menuRow) string {
	if row.swatch != 0 {
		row.label = "■ " + row.label
	}
	if row.detail == "" {
		return row.label
	}
	return row.label + "  ·  " + row.detail
}

type fanLevel struct {
	rows   []menuRow
	layout visual.FanLayout
}

func (v *workspaceView) fanLayouts(width, height int, rows []menuRow, selected int, closing bool) []fanLevel {
	screen := visual.FanRect{Y: workspaceTop, Width: width, Height: height - workspaceTop - 1}
	pane := v.fanArea(width, height)
	var levels []fanLevel
	appendLevel := func(rows []menuRow, selection int) {
		widths := make([]int, len(rows))
		for i, row := range rows {
			widths[i] = textwidth.StringWidth(fanLabel(row))
		}
		var layout visual.FanLayout
		if len(levels) == 0 {
			layout = visual.PaneFan(screen, pane, widths, selection)
		} else {
			layout = visual.ChildFan(pane, levels[len(levels)-1].layout, widths, selection)
		}
		levels = append(levels, fanLevel{rows, layout})
	}
	if !closing {
		for _, parent := range v.fanTrail {
			rows := append([]menuRow(nil), parent.rows...)
			if selected := parent.menu.list.Selected; selected >= 0 && selected < len(rows) {
				rows[selected].detail = ""
			}
			appendLevel(rows, parent.menu.list.Selected)
		}
	}
	appendLevel(rows, selected)
	return levels
}

func (v *workspaceView) menuDirection(rows []menuRow) visual.FanDirection {
	if v.tabMenu != nil {
		return visual.FanRight
	}
	width, height := 160, 42
	if v.screen != nil {
		width, height = v.screen.Size()
	}
	levels := v.fanLayouts(width, height, rows, v.menu.list.Selected, false)
	return levels[len(levels)-1].layout.Direction
}

func (v *workspaceView) drawFan(area visual.FanRect, level fanLevel, elapsed time.Duration, closing, muted bool) {
	frame := visual.FanAt(len(level.rows), elapsed, closing)
	layout := level.layout
	if !muted && frame.Shade > 0 {
		regions := layout.ShadeRegions()
		v.shadeCells(area, regions, frame.Shade, visual.FanFeather, func(x, y int) float64 {
			return visual.FanShade(x, y, area, regions)
		})
	}
	accent := baseStyle.Foreground(inkColor(ink.Accent))
	for _, cell := range layout.Connector[:frame.ConnectorCells(layout)] {
		v.clearFanCell(area, cell.X, cell.Y)
		v.screen.SetContent(cell.X, cell.Y, cell.Glyph, nil, accent)
	}
	for _, pos := range layout.Options {
		if muted && pos.Distance != 0 {
			continue
		}
		strength := frame.LabelOpacity(pos.Distance)
		if strength < .02 {
			continue
		}
		row := level.rows[pos.Index]
		label := textwidth.Truncate(fanLabel(row), pos.Width)
		for x := pos.X - 1; x < pos.X+pos.Width; x++ {
			v.clearFanCell(area, x, pos.Y)
		}
		fg := ink.Text
		if pos.Distance == 0 {
			fg = ink.Warning
		}
		if row.disabled {
			fg = ink.Muted
		}
		fg = visual.Mix(ink.Background, fg, strength)
		if pos.Distance == 0 && !closing && !muted && !v.workspace.motionOff && elapsed >= visual.FanOpenDuration(len(level.rows)) && !row.disabled {
			band := frame.LabelSweep(pos.Width)
			x := pos.X
			for _, r := range label {
				color := visual.Mix(fg, ink.Highlight, band.Strength(x-pos.X))
				v.screen.SetContent(x, pos.Y, r, nil, baseStyle.Foreground(inkColor(color)).Bold(true))
				x += max(1, textwidth.StringWidth(string(r)))
			}
		} else {
			textwidth.Draw(v.screen, pos.X, pos.Y, label, baseStyle.Foreground(inkColor(fg)).Bold(pos.Distance == 0))
		}
		if row.swatch != 0 && pos.Width >= 2 {
			color := visual.Mix(ink.Background, row.swatch, strength)
			v.screen.SetContent(pos.X, pos.Y, '■', nil, baseStyle.Foreground(inkColor(color)))
		}
	}
}

func (v *workspaceView) fanArea(width, height int) visual.FanRect {
	area := paneBounds{y: workspaceTop, width: width, height: height - workspaceTop - 1}
	w := v.workspace
	if v.fanPane >= 0 && v.fanPane < len(w.tabs) {
		focus := v.fanPane
		if w.sidebar {
			focus = w.active
		}
		panes, start := w.layout(focus).boxes(area)
		if index := v.fanPane - start; index >= 0 && index < len(panes) && panes[index].height > 0 {
			area = panes[index]
		}
	}
	return visual.FanRect{X: area.x, Y: area.y, Width: area.width, Height: area.height}
}

func (v *workspaceView) shadeRegions(area visual.FanRect, regions []visual.FanRect, strength, feather float64) {
	v.shadeCells(area, regions, strength, feather, func(x, y int) float64 {
		return visual.Feather(x, y, regions, feather)
	})
}

func (v *workspaceView) shadeCells(area visual.FanRect, regions []visual.FanRect, strength, feather float64, opacity func(x, y int) float64) {
	left, right := area.X+area.Width, area.X
	top, bottom := area.Y+area.Height, area.Y
	for _, region := range regions {
		left, right = min(left, region.X), max(right, region.X+region.Width)
		top, bottom = min(top, region.Y), max(bottom, region.Y+region.Height)
	}
	margin := int(math.Ceil(feather))
	for y := max(area.Y, top-margin); y < min(area.Y+area.Height, bottom+margin); y++ {
		for x := max(area.X+1, left-2*margin); x < min(area.X+area.Width, right+2*margin); {
			r, comb, style, cells := v.screen.GetContent(x, y)
			amount := opacity(x, y) * strength
			if amount > 0 && r != 0 && x+max(cells, 1) <= area.X+area.Width {
				fg, bg, _ := style.Decompose()
				style = style.Foreground(dimColor(fg, ink.Text, 1-amount)).Background(dimColor(bg, ink.Background, 1-amount))
				if underline := style.GetUnderlineColor(); underline != tcell.ColorDefault {
					style = style.Underline(dimColor(underline, ink.Text, 1-amount))
				}
				if amount >= 1 {
					style = style.Underline(false)
				}
				v.screen.SetContent(x, y, r, comb, style)
			}
			x += max(cells, 1)
		}
	}
}

func (v *workspaceView) clearFanCell(area visual.FanRect, x, y int) {
	if x <= area.X || x >= area.X+area.Width {
		return
	}
	if _, _, _, cells := v.screen.GetContent(x-1, y); cells == 2 && x > area.X+1 {
		v.screen.SetContent(x-1, y, ' ', nil, baseStyle)
	}
	if _, _, _, cells := v.screen.GetContent(x, y); cells == 2 && x+1 < area.X+area.Width {
		v.screen.SetContent(x+1, y, ' ', nil, baseStyle)
	}
	v.screen.SetContent(x, y, ' ', nil, baseStyle)
}
