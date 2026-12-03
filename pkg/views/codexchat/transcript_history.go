package codexchat

import (
	"math"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	historyOldest        = -1
	historyLatest        = 0
	historySlideDuration = 300 * time.Millisecond
)

// Positive item positions are one-based so the zero value has no anchor.
type transcriptPosition struct {
	item, row int
	id        string
}

type transcriptTimeline struct {
	anchor     transcriptPosition
	focusItem  int
	scrollable bool
	open       bool
	started    time.Time
	from       float64
}

func (h *transcriptTimeline) slidingWidth(pane *paneScreen, open bool, columns int) int {
	now := pane.transcriptFrameAt
	if now.IsZero() {
		h.open, h.started = open, time.Time{}
	}
	phase := h.phase(now)
	if h.open != open {
		h.open, h.started, h.from = open, now, phase
	}
	pane.historySliding = (open && phase < 1) || (!open && phase > 0)
	return int(math.Round(float64(columns) * visual.EaseInOutCubic(phase)))
}

func historyTimelineWidth(width int, clock string) int {
	if clock != "12h" {
		return 7 // Axis, five-character date or time, and edge padding.
	}
	if width < 48 {
		return 8 // Compact 12-hour time, e.g. 11:04p.
	}
	return 10
}

func historyTimeLabel(at time.Time, clock string, width int) string {
	if clock == "12h" && width < 48 {
		return strings.TrimSuffix(at.Local().Format("3:04pm"), "m")
	}
	return formatChatTime(at, clock)
}

func (h *transcriptTimeline) phase(now time.Time) float64 {
	target := 0.0
	if h.open {
		target = 1
	}
	if h.started.IsZero() {
		return target
	}
	travel := max(0, float64(now.Sub(h.started))/float64(historySlideDuration))
	if h.open {
		return min(target, h.from+travel)
	}
	return max(target, h.from-travel)
}

func (c *chat) scrollTranscript(lines int) {
	c.scroll = max(0, c.scroll+lines)
	c.historyTimeline.anchor = transcriptPosition{}
}

type transcriptHistoryHit struct {
	x, y, width int
	target      transcriptPosition
}

type transcriptHistoryPress struct {
	pane   *chat
	target transcriptPosition
}

type transcriptTimeMark struct {
	index, day int
	newDay     bool
}

func (c *chat) drawHistoryTimeline(pane *paneScreen, top, bottom, left, width int, clock string) {
	for y := top; y < bottom; y++ {
		c.draw(left, y, 1, "│", borderStyle)
	}
	labelX := left + 1
	available := width - labelX - 1
	button := func(y int, glyph, label string, target transcriptPosition, style tcell.Style) {
		labelWidth := textwidth.StringWidth(label)
		if available < labelWidth {
			return
		}
		c.draw(left, y, 1, glyph, style)
		c.draw(labelX, y, available, label, style)
		if c.historyTimeline.open {
			pane.historyHits = append(pane.historyHits, transcriptHistoryHit{
				x: pane.x + left, y: pane.y + y, width: labelWidth + 1, target: target,
			})
		}
	}
	button(top, "↑", local("First", "最初"), transcriptPosition{item: historyOldest}, baseStyle)
	if bottom-top < 2 {
		return
	}
	button(bottom-1, "↓", local("End", "最新"), transcriptPosition{item: historyLatest}, baseStyle)
	span := bottom - top - 2
	if span == 0 {
		return
	}
	var marks []transcriptTimeMark
	var previous, day time.Time
	dayIndex := 0
	for i, entry := range c.items {
		if !hasTranscriptTime(entry) {
			continue
		}
		at := entry.at.Local()
		start := localDayStart(at)
		newDay := !start.Equal(day)
		if newDay {
			if !day.IsZero() {
				dayIndex++
			}
			day = start
		}
		if newDay || at.Sub(previous) >= 5*time.Minute {
			marks = append(marks, transcriptTimeMark{index: i, day: dayIndex, newDay: newDay})
		}
		previous = at
	}
	if len(marks) == 0 {
		return
	}
	current := 0
	for i, mark := range marks {
		if mark.index >= c.historyTimeline.focusItem {
			break
		}
		current = i
	}
	count := min(max(1, span/2), len(marks))
	first := max(0, min(current-count/2, len(marks)-count))
	for i, mark := range marks[first : first+count] {
		start := top + 1 + span*i/count
		end := top + 1 + span*(i+1)/count
		style := baseStyle.Foreground(inkColor(timeAxisDayColor(mark.day)))
		for y := start; y < end; y++ {
			c.draw(left, y, 1, "│", style)
		}
		entry := c.items[mark.index]
		target := transcriptPosition{item: mark.index + 1, id: entry.ID}
		label := historyTimeLabel(entry.at, clock, width)
		glyph := "├"
		if first+i == current {
			glyph, style = "◆", style.Bold(true)
		}
		if i == 0 || mark.newDay {
			button(start, "╞", entry.at.Local().Format(timeAxisDayFormat), target, style)
			start++
		}
		if start < end {
			button(start, glyph, label, target, style)
		}
	}
}

func (v *workspaceView) historyAt(x, y int) (transcriptHistoryPress, bool) {
	for _, pane := range v.paneHits {
		for _, hit := range pane.history {
			if hit.y == y && x >= hit.x && x < hit.x+hit.width {
				return transcriptHistoryPress{pane: pane.pane, target: hit.target}, true
			}
		}
	}
	return transcriptHistoryPress{}, false
}

func (v *workspaceView) handleHistoryMouse(event *tcell.EventMouse) bool {
	if !v.visualizationMouse || v.menu.kind != menuNone || v.tokenDetails || v.closingAll || v.paste != nil {
		v.pressedHistory = nil
		return false
	}
	x, y := event.Position()
	buttons := event.Buttons()
	if v.pressedHistory != nil {
		if buttons == tcell.ButtonNone {
			pressed := *v.pressedHistory
			v.pressedHistory = nil
			if hit, ok := v.historyAt(x, y); ok && hit == pressed {
				v.clearMouseSelection()
				c := hit.pane
				c.mu.Lock()
				c.scroll = 0
				if hit.target.item != historyLatest {
					c.scroll = 1
				}
				c.historyTimeline.anchor = hit.target
				c.mu.Unlock()
			}
		}
		return true
	}
	if v.leftMouseDown || v.selection.held || v.selection.menu().contains(x, y) {
		return false
	}
	switch buttons {
	case tcell.ButtonPrimary:
		if hit, ok := v.historyAt(x, y); ok {
			v.pressedHistory = &hit
			return true
		}
	case tcell.WheelUp, tcell.WheelDown:
		for _, hit := range v.paneHits {
			bounds := hit.transcript
			if x < bounds.x || x >= bounds.x+bounds.width || y < bounds.y || y >= bounds.y+bounds.height {
				continue
			}
			v.clearMouseSelection()
			lines := 3
			if buttons == tcell.WheelDown {
				lines = -lines
			}
			hit.pane.mu.Lock()
			if hit.pane.historyTimeline.scrollable {
				hit.pane.scrollTranscript(lines)
			}
			hit.pane.mu.Unlock()
			return true
		}
	}
	return false
}
