package codexchat

import (
	"math"

	"time"

	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	readyBlue  visual.RGB = 0x64aaff
	flowCyan   visual.RGB = 0x49dfff
	flowViolet visual.RGB = 0xb379ff
)

func (c *chat) statusAnimationActive(now time.Time) bool {
	switch c.status().mark {
	case '●', '!':
		return true
	case '×':
		return !c.failedAt.IsZero() && now.Sub(c.failedAt) < 600*time.Millisecond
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
	if width < 40 && status.mark == '●' {
		label = local("Run", "运行")
	}
	if width < 32 {
		label = ""
	}
	badgeWidth := textwidth.StringWidth(label) + 4
	if label == "" {
		badgeWidth = 3
	}
	badgeStart := (width - badgeWidth) / 2
	badgeEnd := badgeStart + badgeWidth
	marker := status.mark
	light := c.light(status, time.Time{}, 0)
	if pane != nil {
		light = c.light(status, pane.statusFrameAt, pane.statusPhase)
		if light.mark == '✓' && light.age >= 0 && light.age < visual.MergeArrival.Seconds() {
			marker = '◉'
		}
	}
	var focusLight visual.Band
	if pane != nil && pane.focused && !pane.statusFrameAt.IsZero() && status.mark != '●' {
		focusLight = focusSweep.At(pane.focusElapsed, width)
	}
	rowStyle := baseStyle.Background(inkColor(background))
	dimmed := pane != nil && pane.dimmed
	for x := range width {
		upper, lower := light.edges(x, width)
		strength := focusLight.Strength(x) * .55
		frame := baseStyle.Foreground(inkColor(visual.Mix(upper, ink.Highlight, strength)))
		bottomFrame := baseStyle.Foreground(inkColor(visual.Mix(lower, ink.Highlight, strength)))
		top, bottom := '─', '─'
		switch x {
		case 0:
			top, bottom = '╭', '╰'
		case width - 1:
			top, bottom = '╮', '╯'
		}
		if framed {
			c.screen.SetContent(x, 0, top, nil, frame)
			c.screen.SetContent(x, 2, bottom, nil, bottomFrame)
		}
		if framed && (x == 0 || x == width-1) {
			c.screen.SetContent(x, 1, '│', nil, frame)
		} else {
			c.screen.SetContent(x, 1, ' ', nil, rowStyle)
		}
	}
	track := 0
	if light.mark == '●' {
		track = min(9, max(0, (width-30)/7))
	}
	c.drawTitleControls(pane, width, badgeStart-track, badgeEnd+track, rowStyle)
	statusColor := status.color
	if light.mark == '●' || light.mark == '!' || light.mark == '×' {
		statusColor = inkColor(light.color(0))
	}
	statusStyle := rowStyle.Foreground(statusColor).Bold(true)
	if dimmed {
		statusStyle = statusStyle.Background(dimColor(inkColor(background), ink.Background, .30))
		pane.dimmed = false
		defer func() { pane.dimmed = true }()
	}
	light.eachBlock(track, background, func(i int, color visual.RGB) {
		style := statusStyle.Foreground(inkColor(color))
		c.screen.SetContent(badgeStart-1-i, 1, '▪', nil, style)
		c.screen.SetContent(badgeEnd+i, 1, '▪', nil, style)
	})
	caption := string(marker)
	if label != "" {
		caption += " " + label
	}
	textwidth.Draw(c.screen, badgeStart+1, 1, caption, statusStyle)
}

// Sample earlier positions so the fading tail follows each reversal.
func (light statusLight) eachBlock(track int, background visual.RGB, draw func(int, visual.RGB)) {
	if track <= 0 {
		return
	}
	phase := light.phase * 2 * math.Pi / 2.3
	for i := range track {
		strength := 0.0
		for j := range 5 {
			head := float64(track-1) * (.5 + .5*math.Cos(phase-float64(j)*.21))
			strength = max(strength, glowPeak((float64(i)-head)/1.4)*(1-.19*float64(j)))
		}
		if strength < .04 {
			continue
		}
		color := visual.Mix(flowViolet, flowCyan, strength)
		if light.retry {
			color = 0xffaa42
		} else if light.pulseColor != 0 {
			color = light.pulseColor
		}
		draw(i, visual.Mix(background, color, strength))
	}
}
