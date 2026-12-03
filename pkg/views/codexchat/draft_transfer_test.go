package codexchat

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestSendDraftCrossfadesMatchingWideCharacters(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(70, 26)
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: 70, height: 26}, focused: true}
	var sent bytes.Buffer
	c := &chat{screen: pane, ready: true, threadID: "thread", requests: make(map[string]string),
		itemIndex: make(map[string]int), server: &appServer{writer: json.NewEncoder(&sent)}}
	c.insertDraft([]rune("A中B\n末行")...)
	c.draftReferences = []messageReference{{MessageID: "old", Body: "quoted text"}}
	c.sendDraft()
	transfer := c.draftTransfer
	if transfer == nil || len(c.draft) != 0 || transfer.landed.IsZero() || len(c.items) != 1 {
		t.Fatal("the animation and local bubble should start before Codex echoes the message")
	}
	pane.transcriptFrameAt = transfer.landed.Add(transfer.duration / 2)
	c.render()
	if glyph, _, _, _ := screen.GetContent(2, 20); glyph != ' ' {
		t.Fatal("Thinking should wait until the visible send animation has finished")
	}
	for _, test := range []struct {
		glyph  rune
		offset int
		x, y   int
	}{{'中', len("A"), 6, 22}, {'末', len("A中B\n"), 5, 23}} {
		t.Run(string(test.glyph), func(t *testing.T) {
			opacity := transfer.progress(test.offset, pane.transcriptFrameAt)
			if opacity <= 0 || opacity >= 1 {
				t.Fatalf("expected an in-progress fade, got %v", opacity)
			}
			sourceStyle := fadeTextStyle(baseStyle.Background(inkColor(ink.Raised)), 1-opacity)
			sourceColor, _, _ := sourceStyle.Decompose()
			glyph, _, actualStyle, cells := screen.GetContent(test.x, test.y)
			actualColor, _, _ := actualStyle.Decompose()
			if glyph != test.glyph || cells != 2 || actualColor != sourceColor {
				t.Fatal("the composer should fade the original full-width character out")
			}
			targetStyle := fadeTextStyle(baseStyle.Background(inkColor(ink.Surface)), opacity)
			targetColor, _, _ := targetStyle.Decompose()
			for y := 5; y < 21; y++ {
				for x := 2; x < 68; x++ {
					glyph, _, style, cells := screen.GetContent(x, y)
					color, _, _ := style.Decompose()
					if glyph == test.glyph && cells == 2 && color == targetColor {
						return
					}
				}
			}
			t.Fatal("the same character should fade in inside the sent bubble on the same frame")
		})
	}
	landed := transfer.landed
	c.receive(rpcMessage{Method: "item/started", Params: json.RawMessage(
		`{"item":{"type":"userMessage","id":"sent","content":[{"type":"text","text":"A中B\n末行"},{"type":"text","text":"Referenced messages for this follow-up (AgentDeck):\n[{\"message_id\":\"old\",\"body\":\"quoted text\"}]"}]}}`)})
	if transfer.itemID != "sent" || transfer.landed != landed || len(c.items) != 1 || c.items[0].pendingUserText != "" {
		t.Fatal("the server echo should replace the local item without replaying its animation")
	}
	pane.transcriptFrameAt = time.Time{}
	if _, _, ghost, _ := c.renderingDraft(); ghost != nil {
		t.Fatal("disabling motion should immediately show the cleared composer")
	}
}

func TestDraftTransferDurationScalesWithTextLength(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		text string
		want time.Duration
	}{
		{"短消息\n还有一行", 500 * time.Millisecond},
		{strings.Repeat("字 \n", 70), 750 * time.Millisecond},
		{strings.Repeat("字", 120), time.Second},
		{strings.Repeat("字", 1000), time.Second},
	} {
		transfer := newDraftTransfer(test.text, []rune(test.text), 0)
		transfer.landed = now
		if transfer.duration != test.want {
			t.Fatalf("duration = %s, want %s", transfer.duration, test.want)
		}
		end := now.Add(test.want)
		if !transfer.active(end.Add(-time.Millisecond)) || transfer.active(end) || transfer.progress(0, end) != 1 {
			t.Fatal("the two sides of the transition must finish together by the duration limit")
		}
	}
}

func TestDraftTransferMatchesClaudeMessageWithReference(t *testing.T) {
	const draft = "继续说明"
	c := &chat{itemIndex: make(map[string]int)}
	c.draftTransfer = newDraftTransfer(draft, []rune(draft), 4)
	c.appendClaudeMessage("claude-user", "user", claudeInput(draft, []messageReference{{MessageID: "source"}}), "native")
	c.draftTransfer.match(c.items[0], time.Now())
	if c.draftTransfer.itemID != "claude-user" || c.draftTransfer.landed.IsZero() {
		t.Fatal("Claude's user message should match the draft despite its appended reference")
	}
	c.insertDraft('新')
	if c.draftTransfer != nil || string(c.draft) != "新" {
		t.Fatal("beginning a new draft should immediately give the composer back to the user")
	}
}
