package codexchat

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestRunningDraftSteersCodexAndSurvivesTurnEnd(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{
		ready: true, working: true, threadID: "thread",
		requests: map[string]string{}, server: &appServer{writer: json.NewEncoder(&sent)},
	}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}}
	const question = "First line\nSecond line"
	c.draft = []rune(question)
	c.draftReferences = []messageReference{{Agent: core.SourceCodex, SessionID: "thread", MessageID: "item-42", Body: "original text"}}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl)); err != nil {
		t.Fatal(err)
	}
	if len(c.draft) != 0 || len(c.draftReferences) != 0 || len(c.followups) != 1 || sent.Len() != 0 {
		t.Fatal("the follow-up should wait for the active turn ID")
	}
	c.receive(rpcMessage{Method: "turn/started", Params: json.RawMessage([]byte("{\"threadId\":\"thread\",\"turn\":{\"id\":\"turn\"}}"))})
	if !strings.Contains(sent.String(), "\"method\":\"turn/steer\"") ||
		!strings.Contains(sent.String(), "\"expectedTurnId\":\"turn\"") ||
		!strings.Contains(sent.String(), "First line\\nSecond line") || !strings.Contains(sent.String(), "item-42") {
		t.Fatalf("expected a single multiline steer request, got %s", &sent)
	}
	sent.Reset()
	c.receive(rpcMessage{Method: "turn/completed", Params: json.RawMessage([]byte("{\"threadId\":\"thread\",\"turn\":{\"id\":\"turn\",\"status\":\"completed\"}}"))})
	if sent.Len() != 0 {
		t.Fatal("must wait for the steer response before sending the next turn")
	}
	var response rpcMessage
	if err := json.Unmarshal([]byte("{\"id\":"+c.followupRequest+",\"error\":{\"message\":\"turn already ended\"}}"), &response); err != nil {
		t.Fatal(err)
	}
	c.receive(response)
	if !strings.Contains(sent.String(), "\"method\":\"turn/start\"") ||
		!strings.Contains(sent.String(), "First line\\nSecond line") || !strings.Contains(sent.String(), "item-42") || len(c.followups) != 0 {
		t.Fatalf("the rejected steer should send the original text as the next turn, got %s", &sent)
	}
}

func TestRunningClaudeDraftWaitsForTheCurrentTurn(t *testing.T) {
	c := &chat{kind: core.SourceClaude, ready: true, working: true, draft: []rune("one follow-up")}
	c.sendDraft()
	if len(c.draft) != 0 || len(c.followups) != 1 || c.followups[0].text != "one follow-up" || c.followupRequest != "" {
		t.Fatal("Claude follow-up should be accepted into the next-turn queue")
	}
}

func TestStopRestoresQueuedInputEvenIfTurnFinishesFirst(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{
		ready: true, working: true, threadID: "thread", turnID: "turn",
		lastSubmittedTask: "previous command", followups: []outboundMessage{
			{text: "queued question", references: []messageReference{{MessageID: "queued-reference"}}},
		},
		draft: []rune("unfinished draft"), requests: map[string]string{},
		server: &appServer{writer: json.NewEncoder(&sent)},
	}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}}
	stop := func() {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	stop()
	if !strings.Contains(sent.String(), "turn/interrupt") {
		t.Fatal("Ctrl+C should interrupt the current turn")
	}
	sent.Reset()
	c.receive(rpcMessage{Method: "turn/completed", Params: json.RawMessage("{\"threadId\":\"thread\",\"turn\":{\"id\":\"turn\",\"status\":\"completed\"}}")})
	if sent.Len() != 0 || string(c.draft) != "queued question\n\nunfinished draft" || len(c.followups) != 0 ||
		len(c.draftReferences) != 1 || c.draftReferences[0].MessageID != "queued-reference" {
		t.Fatal("a completed command should stay completed and pending input should return to the draft")
	}
	stop()
	if string(c.draft) != "queued question\n\nunfinished draft" {
		t.Fatal("Ctrl+C in an idle pane must keep the draft")
	}
}
