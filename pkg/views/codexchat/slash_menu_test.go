package codexchat

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestSlashMenuFiltersWithoutChangingTheDraft(t *testing.T) {
	c := &chat{threadID: "test-session"}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}}
	key := func(k tcell.Key, r rune) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(k, r, 0)); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range "/st" {
		key(tcell.KeyRune, r)
	}
	if v.slash == nil || len(v.slash.commands()) != 1 || v.slash.commands()[0].name != "status" {
		t.Fatal("/st should select only /status")
	}
	key(tcell.KeyEnter, 0)
	if v.slash.title != "/status" || !strings.Contains(strings.Join(v.slash.lines, "\n"), "test-session") || len(c.draft) != 0 {
		t.Fatal("status must display the selected thread without sending a message")
	}
	key(tcell.KeyEscape, 0)
	key(tcell.KeyRune, 'x')
	key(tcell.KeyRune, '/')
	if v.slash != nil || string(c.draft) != "x/" {
		t.Fatalf("literal slash was lost: %q", c.draft)
	}
}

func TestSlashReviewUsesBaseBranchRPC(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{ready: true, threadID: "test-session", requests: map[string]string{}, server: &appServer{writer: json.NewEncoder(&sent)}}
	v := &workspaceView{slash: &slashMenu{pane: c}, workspace: &workspace{tabs: []*chat{c}}}
	if err := v.runSlash(slashCommand{name: "review", codex: true}, "main"); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Method string
		Params struct {
			ThreadID string
			Target   map[string]string
		}
	}
	if err := json.Unmarshal(sent.Bytes(), &request); err != nil {
		t.Fatal(err)
	}
	if request.Method != "review/start" || request.Params.ThreadID != c.threadID || request.Params.Target["type"] != "baseBranch" || request.Params.Target["branch"] != "main" {
		t.Fatalf("unexpected review request: %+v", request)
	}
	c.response(rpcMessage{ID: json.RawMessage("1"), Result: json.RawMessage(`{"turn":{"id":"review-turn"}}`)})
	v.applySlashReplies()
	if c.turnID != "review-turn" || v.slash.waiting {
		t.Fatal("the review acknowledgment should be displayed")
	}
}

func TestSlashPanelUsesTheTranscriptDividerAndAlignedDescriptions(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width, height = 80, 28
	screen.SetSize(width, height)
	c := &chat{ready: true}
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: width, height: height}, focused: true}
	c.screen = pane
	c.render()
	input := height - 2 - layoutDraft(nil, 0, width, height).rows
	if r, _, _, _ := screen.GetContent(2, input-1); r != '─' {
		t.Fatal("the closed divider should be above the composer")
	}
	screen.Clear()
	pane.slash = &slashPanel{query: "/st", choices: []slashCommand{{name: "status", en: "Session status", zh: "会话状态"}, {name: "stop", en: "Stop", zh: "停止"}}}
	rows, _ := pane.slash.height((input-4)/2, time.Time{})
	c.render()
	divider := input - 1 - rows
	if r, _, _, _ := screen.GetContent(2, divider); r != '─' {
		t.Fatal("opening the menu should move the transcript divider upward")
	}
	for i := range 2 {
		if r, _, _, _ := screen.GetContent(2, divider+1+i); r != '/' {
			t.Fatalf("command %d is not left aligned", i)
		}
		_, _, detail, _ := screen.GetContent(26, divider+1+i)
		fg, _, _ := detail.Decompose()
		muted, _, _ := chartDim.Decompose()
		if fg != muted {
			t.Fatalf("description %d does not use the shared muted column", i)
		}
	}
	if r, _, _, _ := screen.GetContent(2, input); r != '/' {
		t.Fatal("the query should stay in the composer")
	}
	pane.slash.openedAt = time.Now()
	if initial, active := pane.slash.height(10, pane.slash.openedAt); initial != 0 || !active {
		t.Fatal("the divider should start closed")
	}
	if end, active := pane.slash.height(10, pane.slash.openedAt.Add(slashPanelDuration)); end != 10 || active {
		t.Fatal("the divider should reach the full panel height")
	}
}

func TestSlashMenuScrollsOnlyWhenSelectionLeavesTheWindow(t *testing.T) {
	const count, rows = 9, 4
	start := 0
	for _, step := range []struct{ selected, want int }{
		{1, 0}, {2, 0}, {3, 0}, {4, 1}, {5, 2}, {4, 2}, {3, 2}, {2, 2}, {1, 1}, {0, 0},
		{8, 5}, {0, 0},
	} {
		start = slashWindowStart(start, step.selected, count, rows)
		if start != step.want {
			t.Fatalf("selection %d: list starts at %d, want %d", step.selected, start, step.want)
		}
	}
}

func TestSlashPanelClosingUsesTheSameSpeedRampAsOpening(t *testing.T) {
	now := time.Now()
	opening := &slashPanel{openedAt: now}
	closing := &slashPanel{openedAt: now, from: 1, closing: true}
	previous := 0.0
	var speeds []float64
	for step := range 9 {
		at := now.Add(time.Duration(step) * slashPanelDuration / 8)
		up, active := opening.visibility(at)
		down, closingActive := closing.visibility(at)
		if up+down != 1 || active != closingActive {
			t.Fatalf("step %d: opening and closing should have mirrored progress", step)
		}
		if step > 0 {
			speeds = append(speeds, up-previous)
		}
		previous = up
	}
	if !(speeds[0] < speeds[1] && speeds[1] < speeds[2] && speeds[2] < speeds[3] &&
		speeds[4] > speeds[5] && speeds[5] > speeds[6] && speeds[6] > speeds[7]) {
		t.Fatalf("speed should ramp up and down: %v", speeds)
	}
	if rows, animating := closing.height(10, time.Time{}); rows != 0 || animating {
		t.Fatal("closing should be immediate when animations are disabled")
	}
}

func TestClosingSlashReleasesInputButKeepsSlidingPanel(t *testing.T) {
	c := &chat{}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}, slash: &slashMenu{pane: c, openedAt: time.Now().Add(-slashPanelDuration)}}
	shown := v.visibleSlashPanel(time.Now())
	shown.offset = 3
	v.closeSlash()
	if v.slash != nil || v.slashClosing == nil || v.slashClosing.pane != c || v.slashClosing.offset != 3 {
		t.Fatal("closing should release the menu input and keep the displayed pane during the transition")
	}
	if panel := v.visibleSlashPanel(v.slashClosing.openedAt.Add(slashPanelDuration)); panel != nil {
		t.Fatal("the closing snapshot should disappear once the animation completes")
	}
}
