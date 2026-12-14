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

type fanHit struct {
	depth, index, x, y, width int
}

func (v *workspaceView) handleFanMouse(e *tcell.EventMouse) error {
	x, y := e.Position()
	var hit fanHit
	// Later levels are drawn on top of earlier ones.
	for i := len(v.fanHits) - 1; i >= 0; i-- {
		h := v.fanHits[i]
		if h.y == y && x >= h.x && x < h.x+h.width {
			hit = h
			break
		}
	}
	switch e.Buttons() {
	case tcell.Button1:
		if !v.fanHeld {
			v.fanHeld, v.fanPress = true, hit
		}
	case tcell.ButtonNone:
		if !v.fanHeld {
			return nil
		}
		v.fanHeld = false
		if hit != v.fanPress {
			return nil
		}
		if hit.width == 0 {
			v.closeMenu()
			return nil
		}
		for len(v.fanTrail) > hit.depth {
			v.popMenu()
		}
		v.menu.list.Selected = hit.index
		v.menu.wrap = visual.FanWrap{}
		v.menu.notice = ""
		return v.handleMenu(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	case tcell.ButtonSecondary:
		if hit.width == 0 {
			v.closeMenu()
			v.rightMouseDown = true
		}
	case tcell.WheelUp, tcell.WheelDown:
		_, rows := v.menuRows()
		direction := v.menuDirection(rows)
		prev, next := tcell.KeyUp, tcell.KeyDown
		if direction == visual.FanDown || direction == visual.FanUp {
			prev, next = tcell.KeyLeft, tcell.KeyRight
		}
		if e.Buttons() == tcell.WheelUp {
			next = prev
		}
		return v.handleMenu(tcell.NewEventKey(next, 0, 0))
	}
	return nil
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
		{label: local("Resume session history", "恢复历史会话")},
		{label: local("Start new session", "开启新会话")},
		{label: local("Close current window and open in native Agent", "关闭当前窗口并用原生 Agent 打开"), disabled: !canOpenNative},
		{label: local("Restart current window", "重启当前窗口"), disabled: !canRestart},
		{label: closeLabel, disabled: empty},
		{label: local("Work mode", "工作模式"), detail: mode, disabled: !canToggle},
		{label: local("Chat appearance", "聊天界面")},
		{label: local("Language", "语言"), detail: workspaceLanguages[workspaceLanguageSelected()].label},
		{label: local("Workspace motion", "工作区动效"), detail: []string{local("Off", "关"), local("On", "开")}[v.workspace.motionChoice()]},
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
	v.fanHits = v.fanHits[:0]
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
	last := len(levels) - 1
	activeAge := visual.FanOpenDuration(len(levels[last].rows))
	if !v.workspace.motionOff && !wrapping {
		activeAge = elapsed
	}
	// Paint every backdrop first so a child's shadow cannot erase parent labels.
	for i, level := range levels {
		shade := 1.0
		if i == last {
			shade = visual.FanAt(len(level.rows), activeAge, closing).Shade
		}
		if shade > 0 {
			regions := level.layout.ShadeRegions()
			v.shadeCells(area, regions, shade, visual.FanFeather, func(x, y int) float64 {
				return visual.FanShade(x, y, area, regions)
			})
		}
	}
	for i, level := range levels {
		age := visual.FanOpenDuration(len(level.rows))
		if i == last {
			age = activeAge
		}
		v.drawFan(area, level, age, i == last && closing, i != last)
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
	depth  int
	rows   []menuRow
	layout visual.FanLayout
}

// Attach the library's horizontal fan to a vertical stem below the title.
func titleFan(pane visual.FanRect, x, y int, left bool, widths []int, selected int) visual.FanLayout {
	bottom := pane.Y + pane.Height
	start := y + 1
	pane.Y = start + 1
	pane.Height = bottom - pane.Y
	if pane.Height < 3 {
		return visual.FanLayout{}
	}
	bend := pane.Y + min((pane.Height-1)/2, max(2, len(widths)/2))
	dir, corner, step := visual.FanRight, '╰', 1
	room := pane.X + pane.Width - x
	if left {
		dir, corner, step = visual.FanLeft, '╯', -1
		room = x - pane.X + 1
	}
	// Keep long model IDs from switching the child layout to a vertical fan.
	limits := make([]int, len(widths))
	for i, w := range widths {
		limits[i] = min(w, max(1, room-7))
	}
	parent := visual.FanLayout{Direction: dir, Anchor: visual.FanRect{X: x - step, Y: bend, Width: 1, Height: 1}}
	layout := visual.ChildFan(pane, parent, limits, selected)
	if len(layout.Connector) == 0 || layout.Direction != dir {
		return visual.FanLayout{}
	}
	stem := make([]visual.FanCell, 0, bend-start+len(layout.Connector))
	for row := start; row < bend; row++ {
		glyph := '│'
		if row == start {
			glyph = '┬'
		}
		stem = append(stem, visual.FanCell{FanPoint: visual.FanPoint{X: x, Y: row}, Glyph: glyph})
	}
	layout.Connector[0].Glyph = corner
	layout.Connector = append(stem, layout.Connector...)
	return layout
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
		if len(levels) == 0 && v.fanOrigin.pane != nil {
			for _, h := range v.titleHits {
				if h.pane == v.fanOrigin.pane && h.action == v.fanOrigin.action {
					x := h.x + min(h.width-1, v.fanOrigin.x)
					layout = titleFan(pane, x, h.y, h.action == "mode", widths, selection)
					break
				}
			}
		}
		if len(levels) == 0 && len(layout.Options) == 0 {
			layout = visual.PaneFan(screen, pane, widths, selection)
			// Reserve space at the opposite edge even before opening a submenu.
			// Keep the pane's original connector direction in split layouts.
			reserve := min(32, (pane.Width*2)/5)
			edge := pane.X + pane.Width - reserve
			for j := range layout.Options {
				option := &layout.Options[j]
				if layout.Direction == visual.FanLeft {
					right := option.X + option.Width
					option.X = max(option.X, pane.X+reserve)
					option.Width = max(0, right-option.X)
				} else {
					option.Width = max(0, min(option.Width, edge-option.X))
				}
				if option.Index == selection {
					layout.Anchor.X, layout.Anchor.Width = option.X, option.Width
				}
			}
		} else if len(levels) > 0 {
			layout = visual.ChildFan(pane, levels[len(levels)-1].layout, widths, selection)
		}
		levels = append(levels, fanLevel{depth: len(levels), rows: rows, layout: layout})
	}
	if !closing {
		for _, parent := range v.fanTrail {
			appendLevel(parent.rows, parent.menu.list.Selected)
		}
	}
	appendLevel(rows, selected)
	if len(levels) > 1 {
		selections := make([]int, 0, len(levels))
		for _, parent := range v.fanTrail {
			selections = append(selections, parent.menu.list.Selected)
		}
		layoutFanColumns(pane, levels, append(selections, selected))
	}
	return levels
}

// Reserve a column for each open menu. Size columns by display cells so
// wide glyphs and details on unselected rows also clear the next level.
func layoutFanColumns(pane visual.FanRect, levels []fanLevel, selections []int) {
	n := len(levels) - 1
	root := levels[0].layout
	leftward := root.Direction == visual.FanLeft
	edge := root.Anchor.X + root.Anchor.Width
	if leftward {
		edge = root.Anchor.X
	}
	for _, opt := range root.Options {
		if opt.Width == 0 {
			continue
		}
		if leftward {
			edge = min(edge, opt.X)
		} else {
			edge = max(edge, opt.X+opt.Width)
		}
	}
	room := pane.X + pane.Width - edge
	if leftward {
		room = edge - pane.X
	}
	gap := min(4, max(1, (room-1)/n-1))
	budget := room - 1 - gap*n
	if budget < n || pane.Height < 1 {
		return
	}
	widths := make([]int, len(levels))
	desired := make([]int, len(levels))
	for i, level := range levels {
		for _, row := range level.rows {
			desired[i] = max(desired[i], textwidth.StringWidth(fanLabel(row)))
		}
	}
	for budget > 0 {
		allocated := false
		for i := 1; i < len(widths); i++ {
			if budget > 0 && widths[i] < desired[i] {
				widths[i]++
				budget--
				allocated = true
			}
		}
		if !allocated {
			break
		}
	}
	x := edge + gap
	if leftward {
		x = edge - gap
	}
	y := root.Anchor.Y
	for i := 1; i < len(levels); i++ {
		level := &levels[i]
		selected := selections[i]
		direction := visual.FanRight
		left := x
		if leftward {
			left -= widths[i]
			direction = visual.FanLeft
		}
		layout := visual.FanLayout{Direction: direction}
		count := min(len(level.rows), pane.Height)
		first := max(0, min(selected-count/2, len(level.rows)-count))
		top := max(pane.Y, min(y-(selected-first), pane.Y+pane.Height-count))
		for j := first; j < first+count; j++ {
			w := min(widths[i], textwidth.StringWidth(fanLabel(level.rows[j])))
			start := left
			if leftward {
				start += widths[i] - w
			}
			pos := visual.FanOption{FanPosition: visual.FanPosition{Index: j, X: start, Y: top + j - first, Distance: min(max(1, len(level.rows)/2), max(j-selected, selected-j))}, Width: w}
			layout.Options = append(layout.Options, pos)
			if j == selected {
				layout.Anchor = visual.FanRect{X: start, Y: pos.Y, Width: w, Height: 1}
			}
		}
		if i > 0 {
			parent := levels[i-1].layout.Anchor
			start, end := parent.X+parent.Width, layout.Anchor.X-1
			if leftward {
				start, end = layout.Anchor.X+layout.Anchor.Width, parent.X-1
			}
			// Route vertical changes in the reserved gap, outside both columns.
			bend := left - 2
			if leftward {
				bend = left + widths[i] + 1
			}
			y1, y2 := parent.Y, layout.Anchor.Y
			if leftward {
				y1, y2 = y2, y1
			}
			for col := start; col <= end; col++ {
				row := y1
				if col > bend {
					row = y2
				}
				glyph := '─'
				if col == bend && y1 != y2 {
					glyph = '╮'
					last := '╰'
					if y2 < y1 {
						glyph, last = '╯', '╭'
					}
					for r := min(y1, y2) + 1; r < max(y1, y2); r++ {
						layout.Connector = append(layout.Connector, visual.FanCell{FanPoint: visual.FanPoint{X: col, Y: r}, Glyph: '│'})
					}
					layout.Connector = append(layout.Connector, visual.FanCell{FanPoint: visual.FanPoint{X: col, Y: y2}, Glyph: last})
				}
				layout.Connector = append(layout.Connector, visual.FanCell{FanPoint: visual.FanPoint{X: col, Y: row}, Glyph: glyph})
			}
		}
		level.layout = layout
		y = layout.Anchor.Y
		x = left + widths[i] + gap
		if leftward {
			x = left - gap
		}
	}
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
	accent := baseStyle.Foreground(inkColor(ink.Accent))
	for _, cell := range layout.Connector[:frame.ConnectorCells(layout)] {
		v.clearFanCell(area, cell.X, cell.Y)
		v.screen.SetContent(cell.X, cell.Y, cell.Glyph, nil, accent)
	}
	for _, pos := range layout.Options {
		strength := frame.LabelOpacity(pos.Distance)
		if strength < .02 {
			continue
		}
		row := level.rows[pos.Index]
		if !closing && pos.Width > 0 {
			v.fanHits = append(v.fanHits, fanHit{level.depth, pos.Index, pos.X, pos.Y, pos.Width})
		}
		label := textwidth.Truncate(fanLabel(row), pos.Width)
		for x := pos.X; x < pos.X+pos.Width; x++ {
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
