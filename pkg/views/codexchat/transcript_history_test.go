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
		t.Fatal("clicking a time mark should bring its message to the top")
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

func TestTranscriptTimelineUsesCompactLabelsAndDayColors(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width, height = 36, 12
	screen.SetSize(width, height)
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: width, height: height}}
	start := time.Date(2026, 12, 1, 23, 58, 0, 0, time.Local)
	c := &chat{screen: pane, historyTimeline: transcriptTimeline{open: true, focusItem: 2}, items: []item{
		{ID: "a", Type: "agentMessage", Text: "Before midnight", at: start},
		{ID: "b", Type: "agentMessage", Text: "After midnight", at: start.Add(3 * time.Minute)},
	}}
	columns := historyTimelineWidth(width, "12h")
	if columns != 8 || historyTimelineWidth(80, "12h") != 10 || historyTimelineWidth(80, "24h") != 7 {
		t.Fatal("timeline width should adapt to the pane and clock format")
	}
	left := width - columns
	c.drawHistoryTimeline(pane, 0, height, left, width, "12h")
	var colors []tcell.Color
	var labels []string
	for _, hit := range pane.historyHits {
		if hit.target.item <= 0 {
			continue
		}
		_, _, style, _ := screen.GetContent(left, hit.y)
		fg, _, _ := style.Decompose()
		colors = append(colors, fg)
		var text []rune
		for x := hit.x + 1; x < hit.x+hit.width; x++ {
			r, _, _, _ := screen.GetContent(x, hit.y)
			text = append(text, r)
		}
		labels = append(labels, string(text))
	}
	if fmt.Sprint(labels) != "[12/01 11:58p 12/02 12:01a]" || len(colors) != 4 || colors[0] != colors[1] || colors[2] != colors[3] || colors[0] == colors[2] {
		t.Fatalf("expected compact date and time labels with alternating day colors: %v", labels)
	}
}
