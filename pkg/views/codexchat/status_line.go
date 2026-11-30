package codexchat

import (
	"path/filepath"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	readyBlue  visual.RGB = 0x64aaff
	flowCyan   visual.RGB = 0x49dfff
	flowViolet visual.RGB = 0xb379ff
)

func runningBands(width int, now time.Time, offset time.Duration) (visual.Band, visual.Band) {
	phase := time.Duration(now.UnixNano()%int64(visual.CrossingPeriod)) + offset
	return visual.CrossingBands(width, phase)
}

func (c *chat) statusAnimationActive(now time.Time) bool {
	switch c.status().mark {
	case '●':
		return true
	case '✓':
		return !c.completedAt.IsZero() && now.Sub(c.completedAt) < visual.MergeDuration
	default:
		return false
	}
}

func (c *chat) renderStatusLine(width int) {
	status := c.status()
	pane, _ := c.screen.(*paneScreen)
	framed := pane == nil || pane.focused
	background := ink.Surface
	if pane != nil && pane.flashing {
		background = ink.Selection
	}
	label := status.text
	if status.mark == '!' {
		label = local("Waiting", "等待选择")
	}
	agent := c.agentKind().Label()
	mode := c.modeText()
	badgeWidth := textwidth.StringWidth(label) + 4
	badgeStart := (width - badgeWidth) / 2
	agentEnd := textwidth.StringWidth(agent) + 2
	modeStart := width - badgeWidth - textwidth.StringWidth(mode) - 2
	if agentEnd <= modeStart {
		badgeStart = min(max(badgeStart, agentEnd), modeStart)
	}
	badgeEnd := badgeStart + badgeWidth
	marker, leftColor, rightColor := status.mark, flowCyan, flowViolet
	var left, right visual.Band
	var flash, recent float64
	if pane != nil && !pane.statusFrameAt.IsZero() {
		now := pane.statusFrameAt
		switch status.mark {
		case '●':
			left, right = runningBands(width, now, pane.statusPhase)
			recent = min(max(0, 1-float64(now.Sub(c.lastActivity))/float64(360*time.Millisecond)), 1)
		case '✓':
			age := now.Sub(c.completedAt)
			left, right, flash = visual.MergingBands(width, badgeStart+1, age)
			if age >= 0 && age < visual.MergeArrival {
				marker = '◉'
			}
			progress := min(max(0, float64(age)/float64(visual.MergeArrival)), 1)
			leftColor = visual.Mix(flowCyan, ink.Success, progress)
			rightColor = visual.Mix(flowViolet, ink.Success, progress)
		}
	}
	frameColor := visual.RGB(status.color.Hex())
	if status.mark == '●' {
		frameColor = visual.Mix(flowCyan, flowViolet, .45)
	}
	var focusLight visual.Band
	if pane != nil && pane.focused && !pane.statusFrameAt.IsZero() && status.mark != '●' {
		focusLight = focusSweep.At(pane.focusElapsed, width)
	}
	styles := make([]tcell.Style, width)
	dimmed := pane != nil && pane.dimmed
	for x := range styles {
		inBadge := x >= badgeStart && x < badgeEnd
		a, b := left.Strength(x), right.Strength(x)
		edge := visual.Mix(frameColor, leftColor, a)
		edge = visual.Mix(edge, rightColor, b)
		edge = visual.Mix(edge, ink.Highlight, max(focusLight.Strength(x), flash)*.55)
		frame := baseStyle.Foreground(inkColor(edge))
		top, bottom := '─', '─'
		switch x {
		case 0:
			top, bottom = '╭', '╰'
		case width - 1:
			top, bottom = '╮', '╯'
		}
		if framed {
			c.screen.SetContent(x, 0, top, nil, frame)
			c.screen.SetContent(x, 2, bottom, nil, frame)
		}
		tint := visual.Mix(background, leftColor, a*(.48+.20*recent))
		tint = visual.Mix(tint, rightColor, b*(.48+.20*recent))
		r := ' '
		style := baseStyle.Foreground(inkColor(visual.Mix(leftColor, rightColor, b/max(a+b, .001))))
		switch {
		case inBadge:
			from := ink.Raised
			if status.mark == '✓' {
				from = visual.Mix(from, ink.Success, .27)
			} else if status.mark == '●' {
				from = visual.Mix(from, flowCyan, .17)
			}
			tint = visual.Mix(from, tint, max(a, b)*.7)
			tint = visual.Mix(tint, ink.Highlight, flash*.35*max(a, b))
		case max(a, b) > .60:
			r = '╍'
		}
		styles[x] = style.Background(inkColor(tint))
		if dimmed {
			pane.dimmed = !inBadge
		}
		if framed && (x == 0 || x == width-1) {
			c.screen.SetContent(x, 1, '│', nil, frame)
		} else {
			c.screen.SetContent(x, 1, r, nil, styles[x])
		}
	}
	if dimmed {
		pane.dimmed = true
	}
	leftText := agent
	if project := filepath.Base(c.project); textwidth.StringWidth(leftText)+4 < badgeStart-2 {
		leftText += " / " + project
	}
	c.drawHeaderText(1, badgeStart-2, leftText, inkColor(ink.Text), styles)
	settings := mode
	if c.autoApprove {
		settings += local(" / Auto-approve", " / 自动同意")
	}
	if c.model != "" {
		settings += " / " + c.model
	}
	if c.pendingModel != "" && c.pendingModel != c.model {
		settings += " → " + c.pendingModel
	}
	settings = textwidth.Truncate(settings, width-badgeEnd-2)
	c.drawHeaderText(width-1-textwidth.StringWidth(settings), textwidth.StringWidth(settings), settings, inkColor(ink.Muted), styles)
	if dimmed {
		pane.dimmed = false
		defer func() { pane.dimmed = true }()
	}
	c.drawHeaderText(badgeStart+1, badgeWidth-2, string(marker)+" "+label, status.color, styles)
}

func (c *chat) drawHeaderText(x, available int, text string, color tcell.Color, styles []tcell.Style) {
	if available <= 0 {
		return
	}
	end := x + available
	for _, r := range textwidth.Truncate(text, available) {
		cells := textwidth.StringWidth(string(r))
		if cells == 0 {
			continue
		}
		if x+cells > end {
			break
		}
		c.screen.SetContent(x, 1, r, nil, styles[x].Foreground(color).Bold(true))
		x += cells
	}
}
