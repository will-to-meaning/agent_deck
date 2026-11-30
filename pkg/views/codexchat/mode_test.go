package codexchat

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestShiftTabChangesOnlyFocusedCodexNextTurn(t *testing.T) {
	var sent bytes.Buffer
	effort := "high"
	c := &chat{ready: true, model: "chosen-model", reasoningEffort: &effort, threadID: "c",
		requests: map[string]string{}, server: &appServer{writer: json.NewEncoder(&sent)}}
	other := &chat{kind: core.SourceClaude, ready: true}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c, other}, split: true}}
	key := func(k tcell.Key) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(k, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	key(tcell.KeyBacktab)
	if c.modeText() != "Plan" || other.modeText() != "Default" || sent.Len() != 0 {
		t.Fatal("Shift+Tab must only stage the focused pane's next mode")
	}
	c.draft = []rune("Make a plan.")
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent.String(), `"collaborationMode":{"mode":"plan","settings":{"developer_instructions":null,"model":"chosen-model","reasoning_effort":"high"}}`) {
		t.Fatalf("expected the native Codex Plan settings: %s", &sent)
	}
	key(tcell.KeyBacktab)
	if c.modeText() != "Plan → Default" {
		t.Fatalf("expected both active and next modes, got %q", c.modeText())
	}
	c.receive(rpcMessage{Method: "turn/completed", Params: json.RawMessage(`{"threadId":"c","turn":{"status":"completed"}}`)})
	sent.Reset()
	c.draft = []rune("Continue.")
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent.String(), `"mode":"default"`) {
		t.Fatalf("expected Codex to return to Default: %s", &sent)
	}
}

func TestClaudeModeCycleAndReportedMode(t *testing.T) {
	c := &chat{kind: core.SourceClaude}
	if c.claudeModeFlag() != "" {
		t.Fatal("initial mode should let Claude use its configuration")
	}
	for _, want := range []string{"default", "acceptEdits", "plan", "auto"} {
		c.cycleMode()
		if got := c.claudeModeFlag(); got != "--permission-mode="+want {
			t.Fatalf("mode flag = %q, want %q", got, want)
		}
	}
	c.cycleMode()
	c.beginMode()
	c.working = true
	var event claudeEvent
	if err := json.Unmarshal([]byte(`{"type":"system","subtype":"init","permissionMode":"default"}`), &event); err != nil {
		t.Fatal(err)
	}
	(&claudeTurn{}).apply(c, event)
	if c.modeText() != "Manual" || c.claudeModeFlag() != "" {
		t.Fatal("Claude's reported mode should label the active turn, while Default follows its settings")
	}
}
