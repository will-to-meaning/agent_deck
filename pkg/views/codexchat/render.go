package codexchat

import (
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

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
	if len(c.prompts) > 0 {
		c.renderPrompt(width, height)
		return
	}
	var lines []draftLine
	var cursorRow int
	compact := c.compactDraft()
	inputRows := 3
	if !compact {
		lines, cursorRow = c.draftLines()
		inputRows = min(len(lines), max(1, min(height/3, 6)))
	}
	inputTop := height - 2 - inputRows
	y := c.drawTokenChart(3, c.tokenChartRows(height, inputTop), width, !c.chartCollapsed)
	if c.notice != "" {
		c.draw(2, y, width-4, cleanLine(c.notice), baseStyle.Foreground(inkColor(ink.Warning)))
		y++
	}
	c.draw(2, y, width-4, strings.Repeat("─", width-4), borderStyle)
	c.renderTranscript(y+1, inputTop-1, width)
	c.draw(2, inputTop-1, width-4, strings.Repeat("─", width-4), borderStyle)
	if compact {
		c.renderCompactDraft(width, inputTop)
	} else {
		c.renderInput(width, inputTop, inputRows, lines, cursorRow)
	}
	if pane, ok := c.screen.(*paneScreen); ok && !pane.focused {
		return
	}
	tools := local("F2 Show tool details", "F2 展开工具详情")
	if c.showTools {
		tools = local("F2 Hide tool details", "F2 收起工具详情")
	}
	c.draw(2, height-1, width-4, c.stopHint()+local(" · Enter Newline · Ctrl+Enter Send · Shift+Tab Mode · ", " · Enter 换行 · Ctrl+Enter 发送 · Shift+Tab 模式 · ")+tools+local(" · PgUp/Dn Scroll", " · PgUp/Dn 滚动"), chartDim)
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
	rows := 3
	if !c.compactDraft() {
		lines, _ := c.draftLines()
		rows = min(len(lines), max(1, min(height/3, 6)))
	}
	return tokenChartFits(c.tokenChartRows(height, height-2-rows), width)
}

func (c *chat) renderTranscript(top, bottom, width int) {
	visible := bottom - top
	if visible <= 0 {
		return
	}
	if len(c.items) == 0 {
		c.draw(2, top, width-4, local("Send a message to start the conversation.", "发送消息开始对话。"), chartDim)
		return
	}
	var rows []transcriptRow
	for i := len(c.items) - 1; i >= 0 && (c.revealTool || len(rows) < visible+c.scroll); i-- {
		entry := c.items[i]
		lines := c.transcriptRows(entry, width-4)
		for j := len(lines) - 1; j >= 0; j-- {
			rows = append(rows, lines[j])
		}
		if c.revealTool && entry.Type != "userMessage" && entry.Type != "agentMessage" {
			c.scroll = max(len(rows)-visible, 0)
			break
		}
	}
	c.revealTool = false
	c.scroll = min(c.scroll, max(len(rows)-visible, 0))
	end := min(len(rows), c.scroll+visible)
	for i := end - 1; i >= c.scroll; i-- {
		row := rows[i]
		y := top + end - 1 - i
		c.draw(2, y, width-4, row.text, row.style)
		if row.page != "" {
			if pane, ok := c.screen.(*paneScreen); ok && pane.addVisualization != nil && pane.contains(2, y) {
				pane.addVisualization(visualizationHit{pane.x + 2, pane.y + y, textwidth.StringWidth(row.text), row.page})
			}
		}
	}
}

func (c *chat) formatItem(entry item, width int) (label, message string, style tcell.Style) {
	switch entry.Type {
	case "userMessage":
		var parts []string
		for _, input := range entry.Content {
			if input.Type == "text" {
				parts = append(parts, formatCodexQuestionReply(input.Text))
			} else {
				parts = append(parts, "["+input.Type+"]")
			}
		}
		return local("You  ›  ", "你  ›  "), strings.Join(parts, "\n"), baseStyle.Foreground(inkColor(ink.Secondary))
	case "agentMessage":
		if entry.Delivery == "async" && entry.Text == "" && len(entry.Questions) > 0 {
			questions := make([]string, len(entry.Questions))
			for i, question := range entry.Questions {
				questions[i] = question.Title
			}
			return c.agentKind().Label() + "  ›  ", strings.Join(questions, "\n"), baseStyle
		}
		return c.agentKind().Label() + "  ›  ", entry.Text, baseStyle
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
	for _, line := range strings.Split(text, "\n") {
		line = cleanLine(strings.TrimSuffix(line, "\r"))
		start, used := 0, 0
		for i, r := range line {
			cells := textwidth.StringWidth(string(r))
			if used+cells > width && i > start {
				out = append(out, line[start:i])
				start, used = i, 0
			}
			used += cells
		}
		out = append(out, line[start:])
	}
	return out
}
