package codexchat

import (
	"github.com/kira-peter/agent_deck/pkg/core"
	"path/filepath"
	"time"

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
	rowStyle := baseStyle.Background(inkColor(background))
	dimmed := pane != nil && pane.dimmed
	for x := range width {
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
		r := ' '
		style := rowStyle
		if !inBadge && max(a, b) > .60 {
			r = '╍'
			color := visual.Mix(leftColor, rightColor, b/(a+b))
			style = style.Foreground(inkColor(visual.Mix(color, ink.Highlight, recent*.35)))
		}
		if framed && (x == 0 || x == width-1) {
			c.screen.SetContent(x, 1, '│', nil, frame)
		} else {
			c.screen.SetContent(x, 1, r, nil, style)
		}
	}
	leftText := agent
	if project := filepath.Base(c.project); textwidth.StringWidth(leftText)+4 < badgeStart-2 {
		leftText += " / " + project
	}
	textwidth.Draw(c.screen, 1, 1, textwidth.Truncate(leftText, badgeStart-2), rowStyle.Foreground(inkColor(ink.Text)).Bold(true))
	settings := mode
	if c.autoApprove {
		settings += local(" / Auto-approve", " / 自动同意")
	}
	available := max(0, width-badgeEnd-2)
	if c.model != "" {
		tier := c.slashTier
		if tier == "" {
			tier = "?"
			if c.agentKind() == core.SourceCodex && c.ready {
				tier = "default"
			}
		}
		speed := "Fast " + tier
		model := c.model
		if c.pendingModel != "" && c.pendingModel != c.model {
			model += " → " + c.pendingModel
		}
		full := settings + " / " + model + " · " + speed
		if textwidth.StringWidth(full) <= available {
			settings = full
		} else {
			modelRoom := available - textwidth.StringWidth(speed) - 3
			if modelRoom >= 4 {
				settings = textwidth.Truncate(model, modelRoom) + " · " + speed
			} else {
				settings = speed
			}
		}
	} else if c.pendingModel != "" {
		settings += " → " + c.pendingModel
	}
	settings = textwidth.Truncate(settings, available)
	textwidth.Draw(c.screen, width-1-textwidth.StringWidth(settings), 1, settings, rowStyle.Foreground(inkColor(ink.Muted)).Bold(true))
	statusColor := status.color
	if status.mark == '●' && pane != nil && !pane.statusFrameAt.IsZero() {
		mid := badgeStart + badgeWidth/2
		color := visual.Mix(frameColor, leftColor, left.Strength(mid))
		statusColor = inkColor(visual.Mix(color, rightColor, right.Strength(mid)))
	}
	statusStyle := rowStyle.Foreground(statusColor).Bold(true)
	if dimmed {
		statusStyle = statusStyle.Background(dimColor(inkColor(background), ink.Background, .30))
		pane.dimmed = false
		defer func() { pane.dimmed = true }()
	}
	textwidth.Draw(c.screen, badgeStart+1, 1, string(marker)+" "+label, statusStyle)
}
