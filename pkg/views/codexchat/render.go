package codexchat

import (
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const tokenChartSweepDuration = 500 * time.Millisecond

type tokenChartSweep struct {
	started time.Time
	from    float64
}

func (s tokenChartSweep) phase(now time.Time, collapsed bool) float64 {
	if s.started.IsZero() || now.IsZero() {
		if collapsed {
			return 0
		}
		return 1
	}
	travel := max(0, float64(now.Sub(s.started))/float64(tokenChartSweepDuration))
	if collapsed {
		return max(0, s.from-travel)
	}
	return min(1, s.from+travel)
}

func (c *chat) render() {
	width, height := c.screen.Size()
	c.screen.Clear()
	c.screen.HideCursor()
	defer c.screen.Show()
	if width < minPaneWidth || height < minPaneHeight {
		c.draw(0, 0, width, local("Resize terminal · Esc to return", "请放大终端 · Esc 返回"), chartDim)
		return
	}
	c.renderStatusLine(width)
	pane, _ := c.screen.(*paneScreen)
	var slash *slashPanel
	if pane != nil {
		slash = pane.slash
	}
	if len(c.prompts) > 0 && slash == nil {
		c.renderPrompt(width, height)
		return
	}
	draftText, cursor, _, _ := c.renderingDraft()
	draft := layoutDraft(draftText, cursor, width, height)
	inputTop := height - 2 - draft.rows
	transcriptBottom := inputTop - 1
	if len(c.draftReferences) > 0 {
		transcriptBottom -= c.thinkingRows()
	}
	slashRows := 0
	if slash != nil {
		slashRows, pane.slashAnimating = slash.height((transcriptBottom-3)/2, pane.transcriptFrameAt)
		transcriptBottom -= slashRows
	}
	y := 3
	if y < transcriptBottom {
		showDots := c.tokenDotsFit(transcriptBottom)
		closedEnd := y + 1
		if showDots {
			closedEnd++
		}
		var now time.Time
		if pane != nil {
			now = pane.transcriptFrameAt
		}
		phase := c.chartSweep.phase(now, c.chartCollapsed)
		rows := c.tokenChartRows(height, transcriptBottom+1)
		expanded := phase > 0 && tokenChartFits(rows, width)
		if expanded && showDots {
			withDots := c.tokenChartRows(height, transcriptBottom)
			showDots = tokenChartFits(withDots, width)
			if showDots {
				rows = withDots
			}
		}
		y = c.drawTokenChart(y, rows, width, expanded, showDots)
		if !c.chartSweep.started.IsZero() {
			if now.IsZero() || (c.chartCollapsed && phase == 0) || (!c.chartCollapsed && phase == 1) {
				c.chartSweep = tokenChartSweep{}
			} else {
				pane.chartSweeping = true
				visibleEnd := closedEnd + int(math.Round(float64(y-closedEnd)*visual.EaseInOutCubic(phase)))
				for row := visibleEnd; row < y; row++ {
					paintRow(c.screen, 0, row, width, baseStyle)
				}
				y = visibleEnd
			}
		}
	}
	if c.notice != "" && y < transcriptBottom {
		c.draw(2, y, width-4, cleanLine(c.notice), baseStyle.Foreground(inkColor(ink.Warning)))
		y++
	}
	if y+1 < transcriptBottom {
		c.draw(2, y, width-4, strings.Repeat("─", width-4), borderStyle)
		c.renderTranscript(y+1, transcriptBottom, width)
	}
	if transcriptBottom >= 3 {
		c.draw(2, transcriptBottom, width-4, strings.Repeat("─", width-4), borderStyle)
	}
	if slash != nil {
		slash.draw(c.screen, width, transcriptBottom+1, slashRows)
	}
	if len(c.draftReferences) > 0 {
		c.renderReferenceBadge(width, inputTop-1)
	}
	if slash != nil && !slash.closing {
		slash.drawQuery(c.screen, width, inputTop)
	} else if draft.compact {
		c.renderCompactDraft(width, inputTop)
	} else {
		c.renderInput(width, inputTop, draft.rows, draft.lines, draft.cursorRow)
	}
	if pane, ok := c.screen.(*paneScreen); ok && !pane.focused {
		return
	}
	if slash != nil && !slash.closing {
		c.draw(2, height-1, width-4, slash.hint, chartDim)
		return
	}
	keys := local(" · Enter Newline · Ctrl+Enter Send", " · Enter 换行 · Ctrl+Enter 发送")
	if c.chatAppearance()["compose"] == "enter" {
		keys = local(" · Enter Send · Shift+Enter Newline", " · Enter 发送 · Shift+Enter 换行")
	}
	hint := c.stopHint() + keys + local(" · Shift+Tab Mode", " · Shift+Tab 模式")
	if c.showToolCalls {
		if c.showTools {
			hint += local(" · F2 Hide tool details", " · F2 收起工具详情")
		} else {
			hint += local(" · F2 Show tool details", " · F2 展开工具详情")
		}
	}
	c.draw(2, height-1, width-4, hint+local(" · / Commands · $ Skills · PgUp/Dn Scroll", " · / 命令 · $ 技能 · PgUp/Dn 滚动"), chartDim)
}

func (c *chat) tokenDotsFit(transcriptBottom int) bool {
	if c.reservesThinkingLine() {
		transcriptBottom--
	}
	return transcriptBottom >= 7 && c.hasTokenUsage()
}

func (c *chat) tokenChartRows(height, inputTop int) int {
	// Keep room below an expanded chart for the transcript and its borders.
	rows := min((height-8)/4, 5, inputTop-11)
	if c.notice != "" {
		rows--
	}
	return rows
}

func (c *chat) canExpandTokenChart(width, height int) bool {
	if len(c.prompts) > 0 || !c.hasTokenUsage() {
		return false
	}
	inputTop := height - 2 - c.layoutDraft(width, height).rows
	if len(c.draftReferences) > 0 {
		inputTop--
	}
	return tokenChartFits(c.tokenChartRows(height, inputTop), width)
}

func (c *chat) renderTranscript(top, bottom, width int) {
	if bottom <= top {
		return
	}
	pane, _ := c.screen.(*paneScreen)
	fullWidth := width
	transcriptBottom := bottom
	history := &c.historyTimeline
	appearance := c.chatAppearance()
	var historyDays [][]int
	var historyRows int
	if pane != nil {
		pane.transcriptBounds = paneBounds{x: pane.x + 2, y: pane.y + top, width: width - 4, height: bottom - top}
		open := bottom-top >= 2 && c.scroll > 0 && history.scrollable
		if open || history.phase(pane.transcriptFrameAt) > 0 {
			historyDays = c.historyDayItems()
		}
		historyRows = 3
		daySpan := bottom - top - 2*historyButtonRows(bottom-top)
		if 3*len(historyDays) > daySpan {
			historyRows = 2
		}
		if daySpan < 2*len(historyDays) || daySpan < historyRows {
			historyRows = 1
		}
		columns := historyTimelineWidth(width, appearance["clock"], historyRows)
		width -= history.slidingWidth(pane, open, columns)
	}
	_, _, transfer, transferFrame := c.renderingDraft()
	now := time.Now()
	animated := pane != nil && !pane.transcriptFrameAt.IsZero()
	if animated {
		now = pane.transcriptFrameAt
	}
	fade := 0.0
	usage := c.liveUsage
	if exit := c.usageExit; exit != nil {
		usage = exit
		if animated && len(c.codexPlayback) > 0 {
			c.exitAt = now
		} else if animated {
			fade = min(1, max(0, float64(now.Sub(c.exitAt))/float64(480*time.Millisecond)))
		} else {
			fade = 1
		}
		if fade >= 1 {
			c.usageExit = nil
			usage = nil
		} else if pane != nil {
			pane.usageAnimating = true
		}
	}
	var fields []usageField
	thinking := (c.working || c.usageExit != nil) && len(c.prompts) == 0 && transfer == nil
	if c.reservesThinkingLine() {
		rows := min(c.thinkingRows(), bottom-top)
		bottom -= rows
		for y := bottom; y < bottom+rows; y++ {
			paintRow(c.screen, 2, y, width-4, baseStyle)
		}
		if thinking && c.scroll == 0 {
			fields = c.drawThinking(2, bottom+rows-1, width-4, rows, pane, usage, fade)
		}
	}
	visible := bottom - top
	if visible <= 0 {
		return
	}
	if len(c.items) == 0 {
		history.scrollable = false
		if thinking {
			return
		}
		c.draw(2, top, width-4, local("Send a message to start the conversation.", "发送消息开始对话。"), chartDim)
		return
	}
	type renderedRow struct {
		transcriptRow
		message     *transcriptMessage
		reveals     []messageReveal
		sending     bool
		draftOffset int
		receipt     bool
		spacer      bool
		position    transcriptPosition
	}
	spaced := appearance["density"] == "comfortable"
	var rows []renderedRow
	anchor := history.anchor
	if c.scroll == 0 || c.revealTool {
		anchor = transcriptPosition{}
	}
	anchorItem := anchor.item
	if anchor.id != "" {
		if index, ok := c.itemIndex[anchor.id]; ok {
			anchorItem = index + 1
		} else {
			anchorItem = 0
		}
	}
	for i := len(c.items) - 1; i >= 0 && (c.revealTool || anchorItem != 0 || len(rows) <= visible+c.scroll); i-- {
		entry := c.items[i]
		var reveals []messageReveal
		if entry.Type == "agentMessage" && pane != nil && !pane.transcriptFrameAt.IsZero() {
			if playback := c.codexPlayback[entry.ID]; playback != nil {
				entry.Text = playback.displayText(entry.Text)
				if entry.Text == "" && entry.Delivery != "async" {
					continue
				}
				reveals = playback.spans
			}
		}
		if thinking && entry.Type == "agentMessage" && entry.Text == "" && entry.Delivery != "async" {
			continue
		}
		if entry.isToolCall() && !c.showToolCalls {
			continue
		}
		lines := c.transcriptRows(entry, fullWidth-4)
		if entry.Type == "userMessage" && len(lines) > 0 && lines[0].bubble != nil {
			frame := lines[0].bubble
			shift := min(fullWidth-width, frame.x)
			frame.x -= shift
			for j := range lines {
				lines[j].x -= shift
			}
		}
		message := newTranscriptMessage(entry, lines)
		bodyLines := len(lines)
		closing := false
		if entry.Type == "userMessage" && appearance["usage"] != "hide" {
			c.loadUsage()
			id := entry.MessageID
			if id == "" {
				id = entry.ID
			}
			u, ok := c.usageHistory[id]
			if !ok {
				u, ok = c.usageHistory[entry.ID]
			}
			if ok {
				closing = c.usageExit != nil && c.usageExit.Question == u.Question
				wrapSourceRows(u.label(u.Ended), max(1, fullWidth-4), func(text string, offset int, _ bool) {
					lines = append(lines, transcriptRow{x: max(0, width-4-textwidth.StringWidth(text)), text: text, textOffset: offset, style: chartDim})
				})
			}
		}

		sending, draftOffset := false, 0
		if transfer != nil && transfer.itemID != "" && transfer.itemID == entry.ID {
			_, text, _ := c.formatItem(entry, fullWidth-4)
			sending = strings.HasSuffix(text, transfer.text)
			draftOffset = len(text) - len(transfer.text)
		}
		if spaced && len(rows) > 0 {
			rows = append(rows, renderedRow{spacer: true})
		}
		itemStart := len(rows)
		for j := len(lines) - 1; j >= 0; j-- {
			rows = append(rows, renderedRow{receipt: closing && j >= bodyLines, transcriptRow: lines[j], message: message, reveals: reveals,
				sending: sending, draftOffset: draftOffset, position: transcriptPosition{item: i + 1, id: entry.ID}})
		}
		showTime, newDay := transcriptTimeGroup(c.items[:i], entry)
		if showTime {
			stamp := formatChatTime(entry.at, appearance["clock"])
			if newDay && width < fullWidth {
				stamp = " " + entry.at.Local().Format(timeAxisDayFormat) + " " + stamp + " "
				padding := max(0, width-4-textwidth.StringWidth(stamp))
				stamp = strings.Repeat("─", padding/2) + stamp + strings.Repeat("─", padding-padding/2)
			}
			rows = append(rows, renderedRow{transcriptRow: transcriptRow{
				x: max(0, (width-4-textwidth.StringWidth(stamp))/2), text: stamp, style: chartDim,
			}, position: transcriptPosition{item: i + 1, id: entry.ID}})
		}
		for j := itemStart; j < len(rows); j++ {
			rows[j].position.row = len(rows) - 1 - j
		}
		if anchorItem == i+1 {
			row := min(anchor.row, len(rows)-itemStart-1)
			c.scroll = max(len(rows)-row-visible, 0)
			anchorItem = 0
		}
		if c.revealTool && entry.isToolCall() {
			c.scroll = max(len(rows)-visible, 0)
			break
		}
	}
	c.revealTool = false
	if anchorItem == historyOldest {
		c.scroll = max(len(rows)-visible, 0)
	}
	history.scrollable = len(rows) > visible
	c.scroll = min(c.scroll, max(len(rows)-visible, 0))
	end := min(len(rows), c.scroll+visible)
	history.anchor = transcriptPosition{}
	if c.scroll > 0 {
		for i := end - 1; i >= c.scroll; i-- {
			if rows[i].position.item > 0 {
				history.anchor = rows[i].position
				history.focusItem = history.anchor.item
				break
			}
		}
	}
	targets := map[int]transcriptPoint{}
	for i := end - 1; i >= c.scroll; i-- {
		row := rows[i]
		if row.spacer || row.message == nil && i == c.scroll {
			continue
		}
		y := top + end - 1 - i
		if frame := row.bubble; frame != nil && !row.border {
			left := 2 + frame.x
			if frame.noBorder {
				paintRow(c.screen, left, y, frame.width, frame.fill)
			} else {
				paintRow(c.screen, left+1, y, frame.width-2, frame.fill)
				c.draw(left, y, 1, "│", frame.edge)
				c.draw(left+frame.width-1, y, 1, "│", frame.edge)
			}
		}
		x := 2 + row.x
		if row.receipt {
			for _, f := range fields {
				idx := f.receiptOffset - row.textOffset
				if idx >= 0 && idx < len(row.text) {
					targets[f.receiptOffset] = transcriptPoint{x + textwidth.StringWidth(row.text[:idx]), y}
				}

			}
			continue
		}
		if len(row.markdown) > 0 {
			_, bg, _ := row.style.Decompose()
			for _, run := range row.markdown {
				style := run.style.Background(bg)
				if row.sending {
					c.drawDraftTransfer(x, y, fullWidth-x-2, run.text, run.offset-row.draftOffset, style, transfer, transferFrame, false)
				} else if len(row.reveals) > 0 {
					c.drawRevealingText(x, y, fullWidth-x-2, transcriptRow{source: run.text, textOffset: run.offset, style: style}, row.reveals, pane.transcriptFrameAt)
				} else {
					c.draw(x, y, fullWidth-x-2, run.text, style)
				}
				x += textwidth.StringWidth(run.text)
			}
			x = 2 + row.x
		} else if row.sending && row.source != "" {
			c.drawDraftTransfer(x, y, fullWidth-x-2, row.source, row.textOffset-row.draftOffset, row.style, transfer, transferFrame, false)
		} else if len(row.reveals) > 0 && row.source != "" {
			c.drawRevealingText(x, y, fullWidth-x-2, row.transcriptRow, row.reveals, pane.transcriptFrameAt)
		} else {
			c.draw(x, y, fullWidth-x-2, row.text, row.style)
		}
		if row.message != nil && pane != nil && pane.addTranscriptRow != nil && pane.contains(x, y) {
			hit := row.transcriptRow
			if width < fullWidth {
				if x >= width {
					continue
				}
				used := 0
				for index, glyph := range hit.text {
					used += textwidth.StringWidth(string(glyph))
					if used > width-x {
						hit.text = hit.text[:index]
						break
					}
				}
				if hit.bubble != nil {
					frame := *hit.bubble
					frame.width = min(frame.width, width-2-frame.x)
					hit.bubble = &frame
				}
			}
			pane.addTranscriptRow(pane.x+x, pane.y+y, hit, row.message)
		}
	}
	if fade > 0 && appearance["usage"] != "hide" && c.scroll == 0 {
		for _, f := range fields {
			dest, ok := targets[f.receiptOffset]
			if !ok {
				dest = transcriptPoint{f.x, top}
			}
			point := transcriptParticle{origin: transcriptPoint{f.x, f.y}, target: dest}.position(fade)
			text := f.text
			if fade > .8 && !strings.Contains(f.final, " ") {
				text = f.final
			}
			style := chartDim
			if !ok {
				style = fadeTextStyle(style, 1-fade)
			}
			c.draw(point.x, point.y, width-point.x-2, text, style)
		}
	}
	if pane != nil && width < fullWidth {
		for y := top; y < transcriptBottom; y++ {
			clearTranscriptWideOverlap(c.screen, width, y)
			paintRow(c.screen, width, y, fullWidth-width, baseStyle)
		}
		c.drawHistoryTimeline(pane, top, transcriptBottom, width, fullWidth, appearance["clock"], historyDays, historyRows)
	}
}

func transcriptTimeGroup(previous []item, current item) (showTime, newDay bool) {
	if !hasTranscriptTime(current) {
		return false, false
	}
	for i := len(previous) - 1; i >= 0; i-- {
		if hasTranscriptTime(previous[i]) {
			newDay = !localDayStart(current.at).Equal(localDayStart(previous[i].at))
			return newDay || current.at.Sub(previous[i].at) >= 5*time.Minute, newDay
		}
	}
	return true, true
}

func hasTranscriptTime(entry item) bool {
	if entry.at.IsZero() || entry.isToolCall() {
		return false
	}
	return entry.Type != "agentMessage" || strings.TrimSpace(entry.Text) != "" || len(entry.Questions) != 0
}

func (c *chat) formatItem(entry item, width int) (label, message string, style tcell.Style) {
	switch entry.Type {
	case "userMessage":
		var parts []string
		var references []messageReference
		for _, input := range entry.Content {
			if input.Type == "text" {
				text, attached := splitReferenceContext(input.Text)
				references = append(references, attached...)
				if text != "" {
					parts = append(parts, formatCodexQuestionReply(text))
				}
			} else {
				parts = append(parts, "["+input.Type+"]")
			}
		}
		if len(references) != 0 {
			// Match the draft badge's width before wrapping inside the bubble.
			parts = append([]string{referenceLabel(references, width-4)}, parts...)
		}
		return local("You", "你"), strings.Join(parts, "\n"), baseStyle
	case "agentMessage":
		if entry.Delivery == "async" && entry.Text == "" && len(entry.Questions) > 0 {
			questions := make([]string, len(entry.Questions))
			for i, question := range entry.Questions {
				questions[i] = question.Title
			}
			return c.agentKind().Label(), strings.Join(questions, "\n"), baseStyle
		}
		return c.agentKind().Label(), entry.Text, baseStyle
	case "imageGeneration":
		switch entry.Status {
		case "failed":
			message = local("Image generation failed.", "图片生成失败。")
		case "inProgress", "in_progress":
			message = local("Generating image…", "正在生成图片…")
		default:
			message = local("The agent did not provide a local image file.", "Agent 没有提供本地图片文件。")
		}
		return c.agentKind().Label(), message, baseStyle
	}
	label = local("▸ Tool  ", "▸ 工具  ")
	message = entry.Type
	if entry.Command != "" {
		message = entry.Command
	}
	if entry.Status != "" {
		message += "  [" + entry.Status + "]"
	}
	if c.showTools {
		label = local("▾ Tool  ", "▾ 工具  ")
		if entry.Output != "" {
			message += "\n" + entry.Output
		}
		for _, change := range entry.Changes {
			message += "\n" + change.Path + "\n" + change.Diff
		}
	} else {
		message = textwidth.Truncate(strings.Join(strings.Fields(message), " "), max(width-textwidth.StringWidth(label), 1))
	}
	return label, message, chartDim
}

func cleanLine(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}

func wrap(text string, width int) []string {
	var out []string
	wrapRows(text, width, func(line string, _ bool) { out = append(out, line) })
	return out
}

func wrapRows(text string, width int, emit func(line string, continuation bool)) {
	wrapSourceRows(text, width, func(line string, _ int, continuation bool) {
		emit(cleanLine(line), continuation)
	})
}

func wrapSourceRows(text string, width int, emit func(line string, offset int, continuation bool)) {
	offset := 0
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		start, used := 0, 0
		for i, r := range line {
			if unicode.IsControl(r) {
				r = ' '
			}
			cells := textwidth.StringWidth(string(r))
			if used+cells > width && i > start {
				emit(line[start:i], offset+start, start != 0)
				start, used = i, 0
			}
			used += cells
		}
		emit(line[start:], offset+start, start != 0)
		offset += len(raw) + 1
	}
}
