package codexchat

import (
	"encoding/json"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestCodexTranscriptShowsThinkingUntilSentenceIsReady(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	now := time.Now()
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: 60, height: 20},
		transcriptFrameAt: now, chatAppearance: map[string]string{"time": "hide"}}
	c := &chat{screen: pane, threadID: "thread", itemIndex: make(map[string]int)}
	receive := func(method, params string) {
		c.receive(rpcMessage{Method: method, Params: json.RawMessage(params)})
	}
	receive("turn/started", `{"turn":{"id":"turn"}}`)
	c.renderTranscript(0, 12, 60)
	label := []rune(local("Thinking", "思考中"))
	if glyph, _, _, _ := screen.GetContent((60-textwidth.StringWidth(string(label)))/2, 11); !c.showThinking() || glyph != label[0] {
		t.Fatal("the running turn should show Thinking on the latest transcript line")
	}

	receive("item/started", `{"item":{"type":"agentMessage","id":"message","text":"A"}}`)
	receive("item/agentMessage/delta", `{"itemId":"message","delta":"新"}`)
	if !c.showThinking() || c.advanceCodexPlayback(c.lastActivity.Add(time.Second)) {
		t.Fatal("incomplete text should stay buffered while Thinking is shown")
	}
	receive("item/agentMessage/delta", `{"itemId":"message","delta":"。"}`)
	receive("item/completed", `{"item":{"type":"agentMessage","id":"message","text":"A新。"}}`)
	playback := c.codexPlayback["message"]
	if c.showThinking() || len(playback.spans) != 3 {
		t.Fatal("a complete sentence should start playing once, even after item completion")
	}
	pane.transcriptFrameAt = playback.spans[0].at.Add(transcriptLetterInterval)
	c.advanceCodexPlayback(pane.transcriptFrameAt)
	c.renderTranscript(0, 12, 60)
	glyph, _, newStyle, _ := screen.GetContent(5, 2)
	newColor, _, _ := newStyle.Decompose()
	if glyph != '新' || newColor == inkColor(ink.Text) || playback.displayText("A新。") != "A新" {
		t.Fatal("the second character should be fading in while punctuation waits for its own time")
	}
	pane.transcriptFrameAt = time.Time{}
	c.renderTranscript(0, 12, 60)
	_, _, instantStyle, _ := screen.GetContent(5, 2)
	if color, _, _ := instantStyle.Decompose(); color != inkColor(ink.Text) {
		t.Fatal("disabled motion should immediately show the full text color")
	}

	receive("item/started", `{"item":{"type":"commandExecution","id":"tool"}}`)
	if !c.showThinking() {
		t.Fatal("hidden tool activity should bring the Thinking indicator back")
	}
	c.showToolCalls = true
	c.renderTranscript(0, 12, 60)
	if glyph, _, _, _ := screen.GetContent((60-textwidth.StringWidth(string(label)))/2, 11); !c.showThinking() || glyph != label[0] {
		t.Fatal("tool details should keep the running indicator visible")
	}
	c.showToolCalls = false
	receive("turn/completed", `{"turn":{"status":"completed"}}`)
	if c.showThinking() {
		t.Fatal("a completed turn should stop showing Thinking")
	}
}

func TestCodexPlaybackIgnoresBurstsAndFlushesUnpunctuatedTail(t *testing.T) {
	now := time.Now()
	c := &chat{}
	const first = "读 report.txt。"
	const second = "下一句！"
	const tail = "最后一行"
	c.bufferCodexText("m", "", "读 report.", false, now)
	if len(c.codexPlayback["m"].spans) != 0 {
		t.Fatal("a period in a filename should not release a sentence")
	}
	c.bufferCodexText("m", "读 report.", first+second+tail, false, now.Add(time.Second))
	p := c.codexPlayback["m"]
	for i := 1; i < len(p.spans); i++ {
		if p.spans[i].at.Sub(p.spans[i-1].at) != transcriptLetterInterval {
			t.Fatal("letters in both buffered sentences should use the same steady interval")
		}
	}
	if p.ready != len(first+second) {
		t.Fatal("only the complete sentences may be played")
	}
	c.bufferCodexText("m", first+second+tail, first+second+tail, true, now.Add(time.Second))
	c.advanceCodexPlayback(now.Add(2 * time.Second))
	if p.displayText(first+second+tail) != first+second+tail {
		t.Fatal("item completion should release the final sentence even without punctuation")
	}
}

func TestThinkingLineKeepsTranscriptRowsInPlace(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(60, 15)
	c := &chat{screen: screen, items: []item{{Type: "agentMessage", Text: "A\nB\nC\nD\nE\nF\nG\nH"}}}
	const bottom = 7
	snapshot := func() []rune {
		c.renderTranscript(0, bottom, 60)
		runes := make([]rune, 0, (bottom-1)*20)
		for y := range bottom - 1 {
			for x := range 20 {
				r, _, _, _ := screen.GetContent(x, y)
				runes = append(runes, r)
			}
		}
		return runes
	}
	idle := string(snapshot())
	c.working = true
	if string(snapshot()) != idle {
		t.Fatal("the transcript should not move when Thinking appears")
	}
	if r, _, _, _ := screen.GetContent(30, bottom-1); r == ' ' {
		t.Fatal("Thinking should be drawn on the reserved row")
	}
	c.codexResponding = true
	if string(snapshot()) != idle {
		t.Fatal("the transcript should not move during output")
	}
	c.working = false
	snapshot()
	if r, _, _, _ := screen.GetContent(30, bottom-1); r != ' ' {
		t.Fatal("the reserved row should be cleared when there is no status")
	}
}
