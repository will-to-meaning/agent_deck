package codexchat

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	visual "github.com/will-to-meaning/terminal_visuals"
)

func TestTabCenterAndBackgroundClose(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 32)
	a, b, c := &chat{ready: true}, &chat{ready: true, working: true, project: "long project name"}, &chat{ready: true, slashTier: "priority"}
	w := &workspace{tabs: []*chat{a, b, c}, active: 2}
	v := &workspaceView{screen: screen, workspace: w}
	defer v.Cleanup()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	tab := v.tabHits[1]
	mid := (tab.start + tab.end - 1) / 2
	if r, _, _, _ := screen.GetContent(mid, 1); r != '●' {
		t.Fatal("missing center marker")
	}
	blocks := 0
	for offset := 1; offset <= 3; offset++ {
		left, _, _, _ := screen.GetContent(mid-offset, 1)
		right, _, _, _ := screen.GetContent(mid+offset, 1)
		if left != right {
			t.Fatal("asymmetric running track")
		}
		if left == '▪' {
			blocks++
		}
	}
	if blocks == 0 {
		t.Fatal("missing running animation")
	}
	clickWorkspace(t, v, tab.end-3, 1)
	if b.closed || w.active != 2 {
		t.Fatal("running tab changed")
	}
	clickWorkspace(t, v, v.tabHits[0].end-3, 1)
	if !a.closed || len(w.tabs) != 2 || w.tabs[w.active] != c {
		t.Fatal("background close moved focus")
	}
	for _, tc := range []struct {
		active, tab bool
		want        string
	}{{false, false, "FAST"}, {true, false, "FAST ⚡"}, {false, true, ""}, {true, true, "⚡"}} {
		if label, _ := fastBadge(tc.active, tc.tab, time.Time{}); label != tc.want {
			t.Fatal(label)
		}
	}
}

func TestTabFastPosition(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 4)
	c := &chat{ready: true, model: "gpt-6.3-astra"}
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{c}}}
	for width := 30; width <= 90; width++ {
		var off []rune
		for _, tier := range []string{"", "priority", ""} {
			c.slashTier = tier
			v.renderTabs(width, []sessionStatus{c.status()}, time.Time{}, 0)
			row := make([]rune, width)
			bolt := false
			for x := range row {
				r, _, _, _ := screen.GetContent(x, 1)
				if r == '⚡' {
					bolt = true
					r = ' '
				}
				row[x] = r
			}
			if bolt != (tier != "") || off != nil && !slices.Equal(off, row) {
				t.Fatalf("width %d: %q -> %q", width, string(off), string(row))
			}
			off = row
		}
	}
}

func TestTitleFastPosition(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(140, 4)
	c := &chat{ready: true, model: "gpt-6.3-astra", screen: screen}
	for left := 11; left <= 60; left++ {
		first := -1
		for _, tier := range []string{"", "priority"} {
			c.slashTier = tier
			p := &paneScreen{}
			c.drawTitleControls(p, 140, left, 80, baseStyle)
			for _, h := range p.controls {
				if h.action != "fast" {
					continue
				}
				if first >= 0 && h.x != first {
					t.Fatalf("FAST moved at %d", left)
				}
				first = h.x
				if h.x > 3 {
					if r, _, _, _ := screen.GetContent(h.x-2, 1); r != '·' {
						t.Fatal("missing separator")
					}
				}
			}
			if first < 0 {
				t.Fatal("missing FAST")
			}
		}
	}
}

func TestTitleFastClickLoadsAndAppliesWithoutMenu(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{ready: true, model: "test", threadID: "thread", requests: map[string]string{}, server: &appServer{writer: json.NewEncoder(&sent)}}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}, visualizationMouse: true, titleHits: []titleHit{{c, "fast", 5, 6, 4, false}}}
	clickWorkspace(t, v, 5, 6)
	if v.slash != nil || c.requests["1"] != "model/list" {
		t.Fatal(sent.String())
	}
	c.response(rpcMessage{ID: json.RawMessage("1"), Result: json.RawMessage(`{"data":[{"model":"test","serviceTiers":[{"id":"priority"}]}]}`)})
	if c.requests["2"] != "thread/settings/update" || c.slashValue != "priority" {
		t.Fatal(sent.String())
	}
	c.response(rpcMessage{ID: json.RawMessage("2")})
	if c.slashTier != "priority" || c.slashCompleted != nil {
		t.Fatal("unexpected Fast confirmation")
	}
	clickWorkspace(t, v, 5, 6)
	c.response(rpcMessage{ID: json.RawMessage("3")})
	if c.slashTier != "" || v.slash != nil || !bytes.Contains(sent.Bytes(), []byte(`"serviceTier":null`)) {
		t.Fatal(sent.String())
	}
}

func TestTitleControlsTargetAndGuardRunningPane(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(180, 36)
	c := &chat{ready: true, working: true, model: "gpt-6.3-astra", slashTier: "priority"}
	w := &workspace{tabs: []*chat{c, {ready: true}}, split: true, motionOff: true}
	v := &workspaceView{workspace: w, screen: screen}
	defer v.Cleanup()
	click := func(action string) {
		t.Helper()
		if err := v.Render(); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(v.titleHits, func(h titleHit) bool { return h.pane == c && h.action == action })
		if i < 0 {
			t.Fatalf("missing %s", action)
		}
		h := v.titleHits[i]
		clickWorkspace(t, v, h.x, h.y)
	}
	click("close")
	click("restart")
	if len(w.tabs) != 2 || w.tabs[0] != c || c.closed {
		t.Fatal("running pane was replaced or closed")
	}
	click("maximize")
	if w.split {
		t.Fatal("maximize did not switch to single view")
	}
	click("maximize")
	if !w.split {
		t.Fatal("split view was not restored")
	}
	click("mode")
	if v.menu.kind != menuMode {
		t.Fatal("mode picker missing")
	}
	v.closeMenu()
	click("model")
	if v.menu.kind != menuModel || v.menu.window != 0 {
		t.Fatal("model picker missing")
	}
}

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
		t.Fatal("the aurora should change both the text and the frame")
	}
	// Overview keeps the animated text without adding a second frame.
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
