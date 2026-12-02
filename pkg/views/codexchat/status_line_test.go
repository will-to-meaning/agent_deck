package codexchat

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	visual "github.com/will-to-meaning/terminal_visuals"
)

func TestRunningStatusFlowsAndCompletionKeepsGreenCheck(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width = 80
	screen.SetSize(width, 22)
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: width, height: 22}, focused: true, dimmed: true}
	c := &chat{screen: pane, project: "test", threadID: "thread", ready: true, working: true}
	frame := func(at time.Time) [2]tcell.Style {
		t.Helper()
		pane.statusFrameAt = at
		c.renderStatusLine(width)
		_, _, style, _ := screen.GetContent(width/2, 1)
		_, background, _ := style.Decompose()
		_, _, rowStyle, _ := screen.GetContent(width-2, 1)
		_, rowBackground, _ := rowStyle.Decompose()
		if background != rowBackground {
			t.Fatal("the status text should share the surrounding title background")
		}
		if !pane.dimmed {
			t.Fatal("drawing the status leaked into the pane's focus styling")
		}
		_, _, edge, _ := screen.GetContent(width/2, 0)
		return [2]tcell.Style{style, edge}
	}
	begin := time.Unix(0, int64(visual.CrossingPeriod))
	first, second := frame(begin), frame(begin.Add(visual.CrossingPeriod/2))
	if first[0] == second[0] || first[1] == second[1] {
		t.Fatal("the crossing bands should change both the text and the frame")
	}
	// In overview, both bands still run through the title row.
	pane.focused = false
	screen.Clear()
	first, second = frame(begin), frame(begin.Add(visual.CrossingPeriod/2))
	if first[0] == second[0] {
		t.Fatal("overview should animate the Running text")
	}
	if r, _, _, _ := screen.GetContent(width/2, 0); r != ' ' {
		t.Fatal("overview should leave the title unframed")
	}
	pane.focused = true
	c.receive(rpcMessage{Method: "item/agentMessage/delta", Params: json.RawMessage(`{"threadId":"thread","itemId":"message","delta":"hi"}`)})
	if c.lastActivity.IsZero() {
		t.Fatal("streamed output should pulse the status")
	}
	c.receive(rpcMessage{Method: "turn/completed", Params: json.RawMessage(`{"threadId":"thread","turn":{"status":"completed"}}`)})
	now := c.completedAt
	if now.IsZero() || !c.statusAnimationActive(now) {
		t.Fatal("a completed turn should start its one-shot merge")
	}
	marker := func() (rune, tcell.Color) {
		for x := 0; x < width; x++ {
			r, _, style, _ := screen.GetContent(x, 1)
			if r == '◉' || r == '✓' {
				fg, _, _ := style.Decompose()
				return r, fg
			}
		}
		return 0, tcell.ColorDefault
	}
	frame(now)
	if r, _ := marker(); r != '◉' {
		t.Fatalf("completion should begin with a convergence marker, got %q", r)
	}
	settled := frame(now.Add(visual.MergeDuration))
	if fg, _, _ := settled[1].Decompose(); fg != dimColor(inkColor(ink.Success), ink.Text, .32) {
		t.Fatal("the completed title frame should settle in green")
	}
	if r, fg := marker(); r != '✓' || fg != inkColor(ink.Success) || c.statusAnimationActive(now.Add(visual.MergeDuration)) {
		t.Fatalf("completion should settle as a green check, got %q (%v)", r, fg)
	}
	frame(time.Time{})
	if r, _ := marker(); r != '✓' {
		t.Fatalf("reduced motion should show the final check immediately, got %q", r)
	}
	for _, status := range []string{"interrupted", "failed", ""} {
		c.lastTurnStatus = status
		frame(time.Time{})
	}
}
