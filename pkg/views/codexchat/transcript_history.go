package codexchat

import (
	"math"
	"sort"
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
	dayOffset  int
	scrollable bool
	open       bool
	started    time.Time
	from       float64
}

func (h *transcriptTimeline) slidingWidth(pane *paneScreen, open bool, columns int) int {
	now := pane.transcriptFrameAt
	if open && !h.open {
		h.dayOffset = 0
	}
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

func historyTimelineWidth(width int, clock string, rowsPerDay int) int {
	columns := 7 // Axis, five-character date or time, and edge padding.
	if clock == "12h" {
		columns = 10
		if width < 48 {
			columns = 8 // Compact 12-hour time, e.g. 11:04p.
		}
	}
	if rowsPerDay == 1 {
		columns += len(timeAxisDayFormat) + 1
	}
	return columns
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

type transcriptHistoryRail struct {
	paneBounds
	maxOffset int
}

func (c *chat) historyDayItems() [][]int {
	var days [][]int
	dayIndexes := make(map[time.Time]int)
	for i, entry := range c.items {
		if !hasTranscriptTime(entry) {
			continue
		}
		day := localDayStart(entry.at)
		index, exists := dayIndexes[day]
		if !exists {
			dayIndexes[day] = len(days)
			days = append(days, []int{i})
			continue
		}
		items := days[index]
		previous := c.items[items[len(items)-1]].at
		if !entry.at.Truncate(time.Minute).Equal(previous.Truncate(time.Minute)) {
			days[index] = append(items, i)
		}
	}
	return days
}

func (c *chat) drawHistoryTimeline(pane *paneScreen, top, bottom, left, width int, clock string, days [][]int, minRowsPerDay int) {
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
	count := min(len(days), span/minRowsPerDay)
	if count == 0 {
		return
	}
	history := &c.historyTimeline
	maxOffset := len(days) - count
	first := min(history.dayOffset, maxOffset)
	history.dayOffset = first
	if history.open && maxOffset > 0 && available >= historyTimelineWidth(width, clock, minRowsPerDay)-2 {
		pane.historyRail = transcriptHistoryRail{
			paneBounds: paneBounds{x: pane.x + left, y: pane.y + top + 1, width: width - left, height: span},
			maxOffset:  maxOffset,
		}
		if first > 0 {
			c.draw(width-1, top+1, 1, "↑", chartDim)
		}
		if first < maxOffset {
			arrow := "↓"
			if span == 1 && first > 0 {
				arrow = "↕"
			}
			c.draw(width-1, bottom-2, 1, arrow, chartDim)
		}
	}
	current := sort.Search(len(days), func(i int) bool { return days[i][0] >= history.focusItem }) - 1
	for i, items := range days[first : first+count] {
		start := top + 1 + span*i/count
		end := top + 1 + span*(i+1)/count
		style := baseStyle.Foreground(inkColor(timeAxisDayColor(first + i)))
		for y := start; y < end; y++ {
			c.draw(left, y, 1, "│", style)
		}
		glyph, dateStyle := "╞", style
		if first+i == current {
			glyph, dateStyle = "◆", style.Bold(true)
		}
		entry := c.items[items[0]]
		target := transcriptPosition{item: items[0] + 1, id: entry.ID}
		date := entry.at.Local().Format(timeAxisDayFormat)
		timeRows := end - start - 1
		if timeRows == 0 {
			button(start, glyph, date+" "+historyTimeLabel(entry.at, clock, width), target, dateStyle)
			continue
		}
		button(start, glyph, date, target, dateStyle)
		ticks := min(timeRows, len(items))
		for tick := range ticks {
			y, index := start+1+(timeRows-1)/2, items[0]
			if ticks > 1 {
				y = start + 1 + tick*(timeRows-1)/(ticks-1)
				index = items[tick*(len(items)-1)/(ticks-1)]
			}
			entry := c.items[index]
			button(y, "├", historyTimeLabel(entry.at, clock, width), transcriptPosition{item: index + 1, id: entry.ID}, style)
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
		direction := 1
		if buttons == tcell.WheelUp {
			direction = -1
		}
		for _, hit := range v.paneHits {
			rail := hit.historyRail
			if x >= rail.x && x < rail.x+rail.width && y >= rail.y && y < rail.y+rail.height {
				hit.pane.mu.Lock()
				history := &hit.pane.historyTimeline
				history.dayOffset = max(0, min(rail.maxOffset, history.dayOffset+direction))
				hit.pane.mu.Unlock()
				return true
			}
			bounds := hit.transcript
			if x < bounds.x || x >= bounds.x+bounds.width || y < bounds.y || y >= bounds.y+bounds.height {
				continue
			}
			v.clearMouseSelection()
			hit.pane.mu.Lock()
			if hit.pane.historyTimeline.scrollable {
				hit.pane.scrollTranscript(-3 * direction)
			}
			hit.pane.mu.Unlock()
			return true
		}
	}
	return false
}
