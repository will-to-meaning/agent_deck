package codexchat

import (
	"fmt"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestWorkspaceTranscriptHistory(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 26)
	short := &chat{ready: true, items: []item{{Type: "agentMessage", Text: "Short reply"}}}
	history := &chat{ready: true, itemIndex: make(map[string]int)}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	for i := range 40 {
		history.saveItem(item{Type: "agentMessage", ID: fmt.Sprint(i), Text: "A historical reply", at: start.Add(time.Duration(i) * time.Hour)})
	}
	w := &workspace{tabs: []*chat{short, history}, split: true, motionOff: true}
	v := &workspaceView{screen: screen, workspace: w}
	defer v.stopFrame()
	render := func() {
		t.Helper()
		if err := v.Render(); err != nil {
			t.Fatal(err)
		}
	}
	wheel := func(bounds paneBounds, button tcell.ButtonMask) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventMouse(bounds.x, bounds.y, button, 0)); err != nil {
			t.Fatal(err)
		}
		render()
	}
	clickMark := func(matches func(transcriptHistoryHit) bool) {
		t.Helper()
		for _, hit := range v.paneHits[1].history {
			if matches(hit) {
				clickWorkspace(t, v, hit.x+2, hit.y)
				render()
				return
			}
		}
		t.Fatal("history mark was not rendered")
	}

	render()
	if len(v.paneHits[1].history) != 0 {
		t.Fatal("the timeline should start closed")
	}
	wheel(v.paneHits[0].transcript, tcell.WheelUp)
	wheel(v.paneHits[1].draft, tcell.WheelUp)
	if short.scroll != 0 || history.scroll != 0 {
		t.Fatal("wheel should ignore a short transcript and the draft area")
	}
	wheel(v.paneHits[1].transcript, tcell.WheelUp)
	if history.scroll != 3 || len(v.paneHits[1].history) < 3 || w.active != 0 {
		t.Fatal("wheel should scroll only the transcript under the pointer and reveal its timeline")
	}
	for _, row := range v.selectionRows {
		if row.pane == history && row.hitX+row.hitWidth > v.paneHits[1].history[0].x {
			t.Fatal("message rows should stay left of the timeline")
		}
	}
	var selected transcriptPosition
	clickMark(func(hit transcriptHistoryHit) bool {
		selected = hit.target
		return selected.item > 0
	})
	if history.historyTimeline.anchor.id != selected.id {
		t.Fatal("clicking a date should bring its first message to the top")
	}
	clickMark(func(hit transcriptHistoryHit) bool {
		selected = hit.target
		return selected.item > 1 && selected.item <= 24
	})
	if history.historyTimeline.anchor.id != selected.id {
		t.Fatal("clicking a later time should jump to that message within the same day")
	}
	clickMark(func(hit transcriptHistoryHit) bool { return hit.target.item == historyOldest })
	if history.historyTimeline.anchor.item != 1 {
		t.Fatal("First should show the earliest message")
	}
	clickMark(func(hit transcriptHistoryHit) bool { return hit.target.item == historyLatest })
	if history.scroll != 0 || len(v.paneHits[1].history) != 0 {
		t.Fatal("Latest should restore the full transcript immediately with motion disabled")
	}
	wheel(v.paneHits[1].transcript, tcell.WheelUp)
	wheel(v.paneHits[1].transcript, tcell.WheelDown)
	if history.scroll != 0 || len(v.paneHits[1].history) != 0 {
		t.Fatal("scrolling down to the latest message should also close the timeline")
	}

	for i := range 30 {
		history.saveItem(item{Type: "agentMessage", ID: fmt.Sprintf("day-%d", i), Text: "New day", at: start.AddDate(0, 0, i+2)})
	}
	render()
	wheel(v.paneHits[1].transcript, tcell.WheelUp)
	rail := v.paneHits[1].historyRail
	if rail.maxOffset == 0 {
		t.Fatal("a date list taller than the transcript should have its own scroll area")
	}
	previousScroll := history.scroll
	for range rail.maxOffset {
		wheel(rail.paneBounds, tcell.WheelDown)
	}
	if history.scroll != previousScroll || history.historyTimeline.dayOffset != rail.maxOffset {
		t.Fatal("scrolling on the date rail should reach the final date without moving the transcript")
	}
	firstVisibleID := history.items[history.historyDayItems()[rail.maxOffset][0]].ID
	clickMark(func(hit transcriptHistoryHit) bool { return hit.target.id == firstVisibleID })
	if history.historyTimeline.anchor.id != firstVisibleID {
		t.Fatal("a date revealed by scrolling should still jump to its first message")
	}
}

func TestTranscriptTimelineSlideEasesInBothDirections(t *testing.T) {
	now := time.Now()
	pane := &paneScreen{}
	timeline := transcriptTimeline{}
	for _, open := range []bool{true, false} {
		var widths [5]int
		for i := range widths {
			pane.transcriptFrameAt = now.Add(time.Duration(i) * historySlideDuration / 4)
			widths[i] = timeline.slidingWidth(pane, open, 10)
		}
		if pane.historySliding || open && (widths[0] != 0 || widths[4] == 0) || !open && (widths[0] == 0 || widths[4] != 0) {
			t.Fatalf("incorrect slide endpoints when open=%v: %v", open, widths)
		}
		direction := 1
		if !open {
			direction = -1
		}
		middle := direction * (widths[2] - widths[1])
		if first, last := direction*(widths[1]-widths[0]), direction*(widths[4]-widths[3]); first <= 0 || last <= 0 || first >= middle || last >= middle {
			t.Fatalf("slide should start and end slower than the middle when open=%v: %v", open, widths)
		}
		now = now.Add(historySlideDuration)
	}
}

func TestTranscriptTimelineBalancesDaysAndUsesMessageDensity(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width, height = 36, 16
	screen.SetSize(width, height)
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: width, height: height}}
	start := time.Date(2026, 12, 1, 23, 58, 0, 0, time.Local)
	c := &chat{screen: pane, historyTimeline: transcriptTimeline{open: true, focusItem: 2}, items: []item{
		{ID: "untimed", Type: "agentMessage", Text: "No clock"},
		{ID: "a", Type: "agentMessage", Text: "Before midnight", at: start},
		{ID: "b", Type: "agentMessage", Text: "After midnight", at: start.Add(3 * time.Minute)},
		{ID: "same-minute", Type: "agentMessage", Text: "Same minute", at: start.Add(3*time.Minute + time.Second)},
		{ID: "later", Type: "agentMessage", Text: "Later the same day", at: start.Add(2 * time.Hour)},
	}}
	days := c.historyDayItems()
	if fmt.Sprint(days) != "[[1] [2 4]]" {
		t.Fatalf("expected the first timed message in each candidate minute: %v", days)
	}
	columns := historyTimelineWidth(width, "12h", 3)
	if columns != 12 || historyTimelineWidth(80, "12h", 3) != 14 || historyTimelineWidth(80, "24h", 3) != 10 {
		t.Fatal("timeline width should adapt to the pane and clock format")
	}
	left := width - columns
	c.drawHistoryTimeline(pane, 0, height, left, width, "12h", days, 3)
	var colors []tcell.Color
	var labels []string
	var rows []int
	for _, hit := range pane.historyHits {
		if hit.target.item <= 0 {
			continue
		}
		_, _, style, _ := screen.GetContent(hit.x, hit.y)
		fg, _, _ := style.Decompose()
		colors = append(colors, fg)
		var text []rune
		for x := hit.x; x < hit.x+hit.width; x++ {
			r, _, _, _ := screen.GetContent(x, hit.y)
			text = append(text, r)
		}
		labels = append(labels, string(text))
		rows = append(rows, hit.y)
	}
	if fmt.Sprint(labels) != "[12/01 11:58p 12/02 12:01a 1:58a]" || fmt.Sprint(rows) != "[3 5 8 9 11]" {
		t.Fatalf("expected dates halfway apart and more time ticks on the busier day: rows %v, labels %v", rows, labels)
	}
	if colors[0] == colors[2] || colors[1] != inkColor(ink.Text) || colors[1] == colors[3] || colors[3] != colors[4] {
		t.Fatal("the current time should be brighter than ordinary times and dates should retain their colors")
	}
	buttonCenter := (left + 2 + width - 2) / 2
	for _, cell := range []struct {
		x, y int
		want rune
	}{
		{left, 5, '│'}, {left + 2, 3, '╭'}, {width - 2, 7, '╯'}, {left + 2, 8, '╭'},
		{left + 3, 5, '1'}, {left + 4, 5, '1'}, {left + 5, 5, ':'}, {width - 4, 5, 'p'},
		{left + 2, 0, '╭'}, {width - 2, 0, '╮'}, {left + 2, 1, '│'}, {width - 2, 2, '╯'},
		{left + 2, height - 3, '╭'}, {width - 2, height - 2, '│'}, {left + 2, height - 1, '╰'}, {width - 2, height - 1, '╯'},
		{buttonCenter, 1, '⤒'}, {buttonCenter, height - 2, '⤓'},
	} {
		if r, _, _, _ := screen.GetContent(cell.x, cell.y); r != cell.want {
			t.Fatalf("history cell (%d,%d): got %q, want %q", cell.x, cell.y, r, cell.want)
		}
	}
	_, _, stillStyle, _ := screen.GetContent(left+3, 5)
	if pane.historyHighlighting {
		t.Fatal("a static highlight should not request animation frames")
	}
	pane.transcriptFrameAt = time.Unix(0, int64(600*time.Millisecond))
	pane.historyHits = nil
	c.drawHistoryTimeline(pane, 0, height, left, width, "12h", days, 3)
	var varied bool
	for x := left + 3; x < width-2; x++ {
		_, _, animatedStyle, _ := screen.GetContent(x, 5)
		varied = varied || animatedStyle != stillStyle
	}
	if !pane.historyHighlighting || !varied {
		t.Fatal("motion should sweep across the highlighted time")
	}
	pane.historyHits = nil
	pane.transcriptFrameAt = time.Time{}
	const denseHeight = 4
	left = width - historyTimelineWidth(width, "12h", 1)
	c.drawHistoryTimeline(pane, 0, denseHeight, left, width, "12h", days, 1)
	hits := pane.historyHits
	if len(hits) != 4 || hits[2].y != 1 || hits[2].target.id != "a" || hits[3].y != 2 || hits[3].target.id != "b" || pane.historyRail.maxOffset != 0 {
		t.Fatalf("the one-row layout should make both date targets visible alongside the endpoints: %+v", hits)
	}
}
