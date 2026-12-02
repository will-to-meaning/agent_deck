package codexchat

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestWorkspaceDraftSendsOneMultilineMessage(t *testing.T) {
	for _, sendKey := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl),
	} {
		t.Run(sendKey.Name(), func(t *testing.T) {
			var sent bytes.Buffer
			c := &chat{ready: true, threadID: "thread", requests: map[string]string{},
				draft: []rune("  首"), cursor: 3, server: &appServer{writer: json.NewEncoder(&sent)}}
			v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}}
			handle := func(event tcell.Event) {
				t.Helper()
				if err := v.HandleEvent(event); err != nil {
					t.Fatal(err)
				}
			}
			key := func(k tcell.Key) { handle(tcell.NewEventKey(k, 0, 0)) }
			key(tcell.KeyEnter)
			handle(tcell.NewEventPaste(true))
			key(tcell.KeyTab)
			handle(tcell.NewEventKey(tcell.KeyRune, '甲', 0))
			key(tcell.KeyEnter)
			key(tcell.KeyCtrlJ)
			handle(tcell.NewEventKey(tcell.KeyRune, '乙', 0))
			handle(sendKey) // Pasted key events cannot submit the draft.
			if sent.Len() != 0 {
				t.Fatal("the draft was submitted before paste completed")
			}
			handle(tcell.NewEventPaste(false))
			key(tcell.KeyEnter)
			const want = "  首\n\t甲\n乙\n"
			if got := string(c.draft); got != want || sent.Len() != 0 {
				t.Fatalf("draft = %q, want %q, sent = %s", got, want, &sent)
			}
			handle(sendKey)
			var request struct {
				Method string
				Params struct{ Input []struct{ Text string } }
			}
			if err := json.Unmarshal(sent.Bytes(), &request); err != nil {
				t.Fatal(err)
			}
			if request.Method != "turn/start" || len(request.Params.Input) != 1 || request.Params.Input[0].Text != want || len(c.draft) != 0 {
				t.Fatalf("expected one complete message and a cleared draft: %+v", request)
			}
		})
	}
}

func TestDraftNavigationAndRenderingAcrossLines(t *testing.T) {
	c := &chat{draft: []rune("中文\nab\n第三行"), cursor: 1, ready: true}
	c.moveDraftCursor(tcell.KeyDown, 0)
	if c.cursor != 5 {
		t.Fatalf("Down should keep the display column, got cursor %d", c.cursor)
	}
	c.moveDraftCursor(tcell.KeyHome, 0)
	if c.cursor != 3 {
		t.Fatal("Home should move to the start of the current line")
	}
	c.moveDraftCursor(tcell.KeyEnd, tcell.ModCtrl)
	lines, row := c.draftLines()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	c.screen = screen
	c.renderInput(40, 4, 3, lines, row)
	for i, want := range []rune{'中', 'a', '第'} {
		if got, _, _, _ := screen.GetContent(5, 4+i); got != want {
			t.Fatalf("row %d starts with %q, want %q", i, got, want)
		}
	}
}

func TestRawPasteBuffersUntilOneFrameAndKeepsAllText(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 26)
	var sent bytes.Buffer
	c := &chat{ready: true, threadID: "thread", requests: map[string]string{}, server: &appServer{writer: json.NewEncoder(&sent)}}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}, motionOff: true}}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	key := func(key tcell.Key, r rune) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(key, r, 0)); err != nil {
			t.Fatal(err)
		}
	}
	text := strings.Repeat("example ", 65536)
	key(tcell.KeyRune, 'x')
	v.draftDeadline = time.Now().Add(time.Hour)
	for _, r := range text {
		key(tcell.KeyRune, r)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if len(c.draft) != 0 {
		t.Fatal("a pending batch should stay buffered until the next frame")
	}
	key(tcell.KeyEnter, 0)
	v.flushBufferedDraft()
	key(tcell.KeyCtrlJ, 0)
	key(tcell.KeyRune, 'y')
	v.draftDeadline = time.Time{}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	want := "x" + text + "\ny"
	if string(c.draft) != want || !c.layoutDraft(100, 26).compact {
		t.Fatal("large input should retain every character and collapse to a preview")
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl)); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Params struct{ Input []struct{ Text string } }
	}
	if err := json.Unmarshal(sent.Bytes(), &request); err != nil {
		t.Fatal(err)
	}
	if len(request.Params.Input) != 1 || request.Params.Input[0].Text != want {
		t.Fatal("sending a compact draft should submit the complete original text")
	}
}

func TestLargeDraftPreviewTakesThreeRows(t *testing.T) {
	text := "First line\n" + strings.Repeat("Hidden middle\n", 150) + "Last line"
	c := &chat{draft: []rune(text), cursor: len([]rune(text)), ready: true}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	c.screen = screen
	c.renderCompactDraft(60, 4)
	for y, want := range map[int]rune{4: 'F', 5: '…', 6: 'L'} {
		if got, _, _, _ := screen.GetContent(5, y); got != want {
			t.Fatalf("preview row %d starts with %q, want %q", y, got, want)
		}
	}
	c.handleKey(tcell.NewEventKey(tcell.KeyLeft, 0, 0))
	if c.layoutDraft(60, 24).compact || string(c.draft) != text {
		t.Fatal("moving into the draft should expand it for editing with the full text intact")
	}
}

func TestDraftFitsUpToHalfPaneHeight(t *testing.T) {
	c := &chat{draft: []rune(strings.Repeat("草稿\n", 8) + "末行")}
	c.cursor = len(c.draft)
	if layout := c.layoutDraft(40, 18); layout.compact || layout.rows != 9 || layout.cursorRow != 8 {
		t.Fatalf("nine lines should stay visible at exactly half the pane height, got %+v", layout)
	}
	if layout := c.layoutDraft(40, 17); !layout.compact {
		t.Fatal("the same draft should compact when it exceeds half the pane height")
	}
	c.cursor = 0
	if layout := c.layoutDraft(40, 17); layout.compact || layout.rows != 8 {
		t.Fatalf("editing should show a scrollable draft, got %+v", layout)
	}
}
