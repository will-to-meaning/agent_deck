package codexchat

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	minPaneWidth  = 36
	minPaneHeight = 12
	workspaceTop  = 3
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
	v.transcriptAnimating = false
	v.tabHits = v.tabHits[:0]
	v.paneHits = v.paneHits[:0]
	v.titleHits = v.titleHits[:0]
	v.visualizations = v.visualizations[:0]
	v.selectionRows = v.selectionRows[:0]
	v.referenceCloseHits = v.referenceCloseHits[:0]
	defer v.updateWorkspaceMouse()
	width, height := screen.Size()
	now := time.Now()
	slash := v.visibleSlashPanel(now)
	appearance := v.displayedChatAppearance()
	if style := chatCaretStyle(appearance["caret"], w.motionOff); style != v.cursorStyle {
		screen.SetCursorStyle(style)
		v.cursorStyle = style
	}
	screen.Fill(' ', baseStyle)
	screen.HideCursor()
	defer screen.Show()
	defer v.renderRootFan(width, height)
	if width < minPaneWidth || height < minPaneHeight+workspaceTop+1 {
		if v.closingAll || v.restoring != nil {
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
		v.renderEmpty(width, height, elapsed, now)
		v.drawEmptySlash(slash, width, height, now)
		return nil
	}
	area := paneBounds{width: width, height: height - workspaceTop - 1, y: workspaceTop}
	focus := w.active
	preview := v.previewWindow()
	if preview >= 0 {
		focus = preview
	}
	panes, _ := v.paneFrames(area, focus)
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
	summary := workspaceCounts{running, waiting}
	selecting := !w.overview || preview >= 0
	tabFocus := -1
	if selecting {
		tabFocus = focus
	}
	if len(w.tabs) > 0 {
		v.renderTabs(width, statuses, now, tabFocus)
	}
	if v.tokenDetails && len(w.tabs) > 0 {
		pane := v.tokenDetailsPane
		if pane == nil {
			pane = w.tabs[w.active]
		}
		v.renderTokenDetails(area, pane)
		v.renderWorkspaceFooter(width, height-1, local("F3 / Esc Close Token details", "F3 / Esc 关闭 Token 详情"), now, summary)
		return nil
	}
	for i, entry := range panes {
		bounds := entry.bounds
		c := entry.chat
		focused := selecting && focus < len(w.tabs) && c == w.tabs[focus]
		flashing := preview >= 0 && c == w.tabs[preview] && !w.motionOff && visual.Blink(time.Since(v.menu.flashAt))
		content := entry.content()
		framed := entry.framed
		pane := &paneScreen{Screen: screen, paneBounds: content, focused: focused && !entry.reveal, dimmed: selecting && !focused && !entry.reveal, flashing: flashing, chatAppearance: appearance}
		pane.hover, pane.single = v.titleHover, !w.split
		if slash != nil && slash.pane == c && !entry.reveal {
			pane.slash = slash
		}
		if !entry.reveal {
			pane.addTranscriptRow = func(x, y int, row transcriptRow, message *transcriptMessage) {
				hitX, hitWidth := x, textwidth.StringWidth(row.text)
				if row.bubble != nil {
					hitX, hitWidth = x-row.x+row.bubble.x, row.bubble.width
				}
				v.selectionRows = append(v.selectionRows, selectionRow{
					pane: c, bounds: content, x: x, y: y,
					hitX: hitX, hitWidth: hitWidth, message: message, border: row.border,
					text: row.text, continuation: row.continuation,
				})
				if row.page != "" {
					v.visualizations = append(v.visualizations, visualizationHit{x, y, textwidth.StringWidth(row.text), row.page})
				}
			}
			pane.addReferenceClose = func(x, y, width int) {
				v.referenceCloseHits = append(v.referenceCloseHits, referenceCloseHit{pane: c, x: x, y: y, width: width})
			}
		}

		var top, bottom int
		if entry.reveal {
			top, bottom = visual.SplitLines(bounds.height, entry.openness)
			top, bottom = bounds.y+top, bounds.y+bottom
			pane.clipped, pane.clipTop, pane.clipBottom = true, top, bottom
		}
		c.mu.Lock()
		playback := c.advanceCodexPlayback(now)
		if w.motionOff {
			clear(c.codexPlayback)
		}
		if !c.draftTransfer.active(now) {
			c.draftTransfer = nil
		}
		if !w.motionOff && !entry.reveal && content.width >= minPaneWidth && content.height >= minPaneHeight {
			pane.transcriptFrameAt = now
			v.transcriptAnimating = v.transcriptAnimating || playback
			v.statusAnimating = v.statusAnimating || c.scroll == 0 &&
				(c.working || appearance["send"] != "off" && c.draftTransfer != nil && len(c.draft) == 0)
		}
		showMotion := pane.focused || c.statusAnimationActive(now)
		if showMotion && !w.motionOff && !entry.reveal && content.width >= minPaneWidth && content.height >= minPaneHeight {
			pane.focusElapsed = elapsed
			pane.statusFrameAt = now
			pane.statusPhase = time.Duration(i) * 210 * time.Millisecond
			v.statusAnimating = v.statusAnimating || c.statusAnimationActive(now)
		}
		c.screen = pane
		if w.sidebar && (content.width < minPaneWidth || content.height < minPaneHeight) {
			c.renderSidebarPreview(content.width, content.height)
		} else {
			c.render()
		}
		if !entry.reveal {
			v.titleHits = append(v.titleHits, pane.controls...)
			v.paneHits = append(v.paneHits, workspacePaneHit{
				pane: c, paneBounds: bounds, draft: pane.draftBounds, draftRows: pane.draftRows,
				transcript: pane.transcriptBounds, history: pane.historyHits,
				historyRail: pane.historyRail,
			})
		}
		v.transcriptAnimating = v.transcriptAnimating || pane.usageAnimating || pane.slashAnimating || pane.tokenDotsAnimating || pane.chartSweeping || pane.historySliding || pane.historyHighlighting
		c.screen = nil
		c.mu.Unlock()
		if entry.reveal {
			v.drawSplitLines(bounds, top, bottom)
		} else if framed {
			v.drawPaneFrame(bounds, focused, flashing, elapsed)
		}
	}
	v.visitTranscriptSelection(func(x, y int, _ rune) {
		r, comb, style, _ := screen.GetContent(x, y)
		screen.SetContent(x, y, r, comb, style.Reverse(true))
	})
	if v.ctrlHintReady && v.menu.kind == menuNone && !v.closingAll && !v.selection.dragged && len(w.tabs) > 1 && nativeCtrlDown() {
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
		footer = local("Overview · F8 Main pane · Ctrl+Arrows Focus · F1 Options · Esc Back", "总览 · F8 主窗格 · Ctrl+方向键 选择窗口 · F1 选项 · Esc 返回")
	} else if w.sidebar {
		footer = local("Ctrl+Arrows Switch main pane · F8 Split · F1 Options · Esc Back", "Ctrl+方向键 切换主窗格 · F8 分屏 · F1 选项 · Esc 返回")
	}
	if waiting > 0 {
		footer = local("Tab Focus a waiting form · ", "Tab 跳到待填写的表单 · ") + footer
	}
	if h := v.titleHover; h.action == "fast" && !h.disabled {
		h.pane.mu.Lock()
		fast := h.pane.fastSetting()
		h.pane.mu.Unlock()
		footer = local("Fast off · Click to enable", "Fast 已关闭 · 点击开启")
		if fast != nil && *fast {
			footer = local("Fast on · Click to disable", "Fast 已开启 · 点击关闭")
		}
	}
	if v.message != "" {
		footer = v.message
	}
	if v.closingAll {
		footer = local("Closing windows…", "正在逐个关闭窗口…")
	}
	if v.restoring != nil {
		footer = local("Opening windows…", "正在逐个打开窗口…")
	}
	v.renderTranscriptMenu(now)
	v.renderTranscriptFlight(now)
	v.renderWorkspaceFooter(width, height-1, footer, now, summary)
	return nil
}

// canExpandPaneTokenChart is called with the active session locked.
func (v *workspaceView) canExpandPaneTokenChart(c *chat, index int) bool {
	if v.screen == nil {
		return false
	}
	w, h := v.screen.Size()
	ws := v.workspace
	boxes, start := ws.layout(ws.active).boxes(paneBounds{width: w, height: h - workspaceTop - 1})
	if index < start || index-start >= len(boxes) {
		return false
	}
	bounds := boxes[index-start]
	if len(boxes) > 1 {
		bounds.width -= 2
		bounds.height -= 2
	}
	return c.canExpandTokenChart(bounds.width, bounds.height)
}

func (c *chat) renderSidebarPreview(width, height int) {
	status := c.status()
	label := filepath.Base(c.project)
	c.draw(0, 0, 1, string(status.mark), baseStyle.Foreground(status.color).Bold(true))
	c.draw(2, 0, width-2, label, focusStyle)
	if height > 1 {
		c.draw(2, 1, width-2, status.text, baseStyle.Foreground(status.color))
	}
	for i := len(c.items) - 1; height > 2 && i >= 0; i-- {
		entry := c.items[i]
		if entry.Type == "agentMessage" && entry.Text != "" {
			c.draw(2, 2, width-2, cleanLine(entry.Text), baseStyle)
			break
		}
	}
}

func (v *workspaceView) renderTokenDetails(area paneBounds, c *chat) {
	c.mu.Lock()
	defer c.mu.Unlock()
	pane := &paneScreen{Screen: v.screen, paneBounds: area}
	c.screen = pane
	defer func() { c.screen = nil }()
	title := local("Token details · ", "Token 详情 · ") + filepath.Base(c.project)
	c.draw(2, 1, area.width-4, title, focusStyle)
	c.drawTokenChart(3, min(12, area.height-8), area.width, true, false)
	if !c.hasTokenUsage() {
		c.draw(2, 5, area.width-4, local("Usage appears after the agent reports it.", "Agent 上报用量后会显示图表。"), chartDim)
	}
}

func (v *workspaceView) renderWorkspaceHeader(width int, title, counts, shortCounts string) {
	chrome := focusStyle.Background(inkColor(ink.Surface))
	paintRow(v.screen, 0, 0, width, chrome)
	end := width - 2
	versionX := end - textwidth.StringWidth(v.versionLabel)
	textwidth.Draw(v.screen, versionX, 0, v.versionLabel, chrome.Foreground(inkColor(ink.Muted)))
	if counts == "" {
		textwidth.Draw(v.screen, 2, 0, textwidth.Truncate(title, versionX-4), chrome)
		return
	}
	countsWidth := textwidth.StringWidth(counts)
	countsX := (width - countsWidth) / 2
	if countsX+countsWidth > versionX-2 {
		textwidth.Draw(v.screen, 2, 0, textwidth.Truncate(shortCounts, versionX-4), chrome.Bold(true))
		return
	}
	if countsX >= 10 {
		textwidth.Draw(v.screen, 2, 0, textwidth.Truncate(title, countsX-4), chrome)
	}
	textwidth.Draw(v.screen, countsX, 0, counts, chrome.Bold(true))
}

type workspaceCounts struct{ running, waiting int }

func (v *workspaceView) renderWorkspaceFooter(width, y int, footer string, now time.Time, summary ...workspaceCounts) {
	chrome := focusStyle.Background(inkColor(ink.Surface))
	paintRow(v.screen, 0, y, width, chrome)
	clock := now.Format("15:04:05")
	clockX := width - 2 - len(clock)
	end := clockX - 2
	if len(summary) > 0 {
		counts := summary[0]
		muted := chrome.Foreground(inkColor(ink.Muted)).Bold(false)
		// Lay out from the clock inwards. Activity takes priority over the version.
		reserve := 30
		if v.quotaBar.source != nil {
			reserve = 45
		}
		run, wait := "", ""
		if counts.running > 0 {
			run = fmt.Sprintf("● %d", counts.running)
		}
		if counts.waiting > 0 {
			wait = fmt.Sprintf("! %d", counts.waiting)
		}
		space := func(a, b string) int {
			n := textwidth.StringWidth(a) + textwidth.StringWidth(b)
			if a != "" && b != "" {
				n += 2
			}
			if n > 0 {
				n += 3
			}
			return n
		}
		if end-space(run, wait) < reserve {
			run = ""
		}
		if end-space(run, wait) < reserve {
			wait = ""
		}
		if n := textwidth.StringWidth(v.versionLabel); n > 0 && end-space(run, wait)-n-3 >= reserve {
			end -= n + 2
			textwidth.Draw(v.screen, end, y, v.versionLabel+"  ·", muted)
			end -= 2
		}
		fullRun, fullWait := run, wait
		if run != "" {
			fullRun += local(" running", " 运行中")
		}
		if wait != "" {
			fullWait += local(" waiting", " 等待")
		}
		if end-space(fullRun, fullWait) >= reserve+16 {
			run, wait = fullRun, fullWait
		}
		if run != "" || wait != "" {
			textwidth.Draw(v.screen, end-1, y, "│", muted)
			end -= 3
			for _, item := range []struct {
				text  string
				color tcell.Color
			}{{wait, inkColor(ink.Warning)}, {run, inkColor(flowCyan)}} {
				if item.text == "" {
					continue
				}
				end -= textwidth.StringWidth(item.text)
				textwidth.Draw(v.screen, end, y, item.text, chrome.Foreground(item.color))
				end -= 2
			}
		}
	}
	x := v.renderQuotaBar(2, y, end-2, now, chrome)
	textwidth.Draw(v.screen, x, y, textwidth.Truncate(footer, max(0, end-x)), chrome)
	textwidth.Draw(v.screen, clockX, y, clock, chrome.Foreground(inkColor(ink.Muted)))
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
		x, end := columnRange(width, slot, visible)
		tabWidth := end - x
		v.tabHits = append(v.tabHits, workspaceTabHit{pane: w.tabs[i], start: x, end: end})
		status := statuses[i]
		selected := i == focus
		c := w.tabs[i]
		c.mu.Lock()
		title, pinned := c.slashTitle, c.slashPinned
		icon, brand := c.agentIcon()
		model, fast, busy := c.model, c.fastSetting(), c.busy()
		frameAt := time.Time{}
		if !w.motionOff {
			frameAt = now
			v.statusAnimating = v.statusAnimating || c.statusAnimationActive(now)
		}
		light := c.light(status, frameAt, time.Duration(i)*210*time.Millisecond)
		c.mu.Unlock()
		if title == "" {
			title = filepath.Base(c.project)
		}
		if pinned {
			title = "• " + title
		}
		label := strconv.Itoa(i+1) + " " + title
		labelStyle := baseStyle
		if selected {
			if tabWidth >= 32 {
				label = "▸ " + label
			}
			labelStyle = labelStyle.Foreground(inkColor(ink.Success)).Bold(true)
		}
		for col := range tabWidth {
			upper, lower := light.edges(col, tabWidth)
			frame := baseStyle.Foreground(inkColor(upper)).Bold(selected)
			top, bottom := '─', '─'
			switch col {
			case 0:
				top, bottom = '╭', '╰'
			case tabWidth - 1:
				top, bottom = '╮', '╯'
			}
			v.screen.SetContent(x+col, 0, top, nil, frame)
			v.screen.SetContent(x+col, 2, bottom, nil, frame.Foreground(inkColor(lower)))
			if col == 0 || col == tabWidth-1 {
				v.screen.SetContent(x+col, 1, '│', nil, frame)
				continue
			}
			v.screen.SetContent(x+col, 1, ' ', nil, baseStyle)
		}
		caption := string(status.mark)
		size := textwidth.StringWidth(caption)
		mid := x + (tabWidth-size)/2
		track := 0
		if light.mark == '●' && tabWidth >= 16 {
			track = min(7, 1+(tabWidth-16)/10)
		}
		light.eachBlock(track, ink.Background, func(j int, color visual.RGB) {
			style := baseStyle.Foreground(inkColor(color)).Bold(true)
			v.screen.SetContent(mid-1-j, 1, '▪', nil, style)
			v.screen.SetContent(mid+size+j, 1, '▪', nil, style)
		})
		textwidth.Draw(v.screen, mid, 1, caption, baseStyle.Foreground(status.color).Bold(true))
		col := x + 1
		if tabWidth >= 28 {
			textwidth.Draw(v.screen, col, 1, icon, baseStyle.Foreground(brand).Bold(true))
			col += 2
		}
		textwidth.Draw(v.screen, col, 1, textwidth.Truncate(label, max(0, mid-track-col-1)), labelStyle)
		closeX := end - 3
		hit := titleHit{c, "close", closeX, 1, 1, busy}
		v.titleHits = append(v.titleHits, hit)
		tint := inkColor(ink.Text)
		if busy {
			tint = inkColor(ink.Muted)
		} else if v.titleHover == hit {
			tint = tcell.ColorRed
		}
		v.screen.SetContent(closeX, 1, '×', nil, baseStyle.Foreground(tint))
		right := closeX - 1
		left := mid + size + track + 1
		if fast != nil {
			if n := textwidth.StringWidth("⚡"); n <= right-left {
				right -= n
				if *fast {
					badge, color := fastBadge(true, true, frameAt)
					textwidth.Draw(v.screen, right, 1, badge, baseStyle.Foreground(color).Bold(true))
				}
				right--
			}
		}
		if room := right - left; room >= 3 {
			model = strings.TrimPrefix(strings.TrimPrefix(model, "gpt-"), "claude-")
			model = textwidth.Truncate(model, room)
			textwidth.Draw(v.screen, right-textwidth.StringWidth(model), 1, model, baseStyle.Foreground(inkColor(ink.Text)))
		}
	}
}

type paneBounds struct{ x, y, width, height int }

func (l paneLayout) boxes(area paneBounds) ([]paneBounds, int) {
	count := len(l.tabs)
	if !l.sidebar || count < 2 {
		return arrangePanes(area, count, l.active, l.split)
	}
	leftWidth := area.width / 4
	mainWidth := area.width - leftWidth
	if mainWidth < minPaneWidth+2 || area.height <= 0 {
		return []paneBounds{area}, l.active
	}
	boxes := make([]paneBounds, count)
	boxes[l.active] = paneBounds{x: area.x + leftWidth, y: area.y, width: mainWidth, height: area.height}
	visible := min(count-1, area.height)
	first := min(max(l.active-visible/2, 0), count-1-visible)
	for row := range visible {
		index := first + row
		if index >= l.active {
			index++
		}
		top := row * area.height / visible
		bottom := (row + 1) * area.height / visible
		boxes[index] = paneBounds{x: area.x, y: area.y + top, width: leftWidth, height: bottom - top}
	}
	return boxes, 0
}

func arrangePanes(area paneBounds, count, active int, split bool) ([]paneBounds, int) {
	if count <= 1 || !split {
		return []paneBounds{area}, active
	}
	maxCols := max(1, area.width/(minPaneWidth+2))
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
		left, right := columnRange(area.width, col, columnsInRow)
		top, bottom := row*(area.height+1)/rows, (row+1)*(area.height+1)/rows-1
		panes[i] = paneBounds{x: area.x + left, y: area.y + top, width: right - left, height: bottom - top}
	}
	return panes, start
}

func columnRange(width, column, count int) (start, end int) {
	return column * width / count, (column + 1) * width / count
}

// paneScreen clips local drawing to a rectangle and gives cursor control to
// the focused pane. The workspace owns clearing, event polling, and flushing.
type paneScreen struct {
	controls []titleHit
	hover    titleHit
	single   bool
	tcell.Screen
	paneBounds
	focused             bool
	dimmed, flashing    bool
	dimStyles           map[tcell.Style]tcell.Style
	clipped             bool
	clipTop, clipBottom int
	focusElapsed        time.Duration
	statusFrameAt       time.Time
	transcriptFrameAt   time.Time
	usageAnimating      bool
	tokenDotsAnimating  bool
	chartSweeping       bool
	historySliding      bool
	slashAnimating      bool
	slash               *slashPanel
	historyHighlighting bool
	statusPhase         time.Duration
	chatAppearance      map[string]string
	draftBounds         paneBounds
	draftRows           []draftHitRow
	transcriptBounds    paneBounds
	historyHits         []transcriptHistoryHit
	historyRail         transcriptHistoryRail
	addTranscriptRow    func(x, y int, row transcriptRow, message *transcriptMessage)
	addReferenceClose   func(x, y, width int)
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
