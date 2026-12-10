package codexchat

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestCtrlCInterruptsOnlyFocusedWindow(t *testing.T) {
	var sent, other bytes.Buffer
	front := &chat{threadID: "focused", working: true, server: &appServer{writer: json.NewEncoder(&sent)}, requests: map[string]string{}}
	back := &chat{threadID: "other", turnID: "other-turn", working: true, server: &appServer{writer: json.NewEncoder(&other)}}
	w := &workspace{tabs: []*chat{front, back}, split: true}
	v := &workspaceView{workspace: w}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)); err != nil || !front.interruptPending || sent.Len() != 0 {
		t.Fatalf("early interrupt was not deferred: %v %s", err, &sent)
	}
	front.receive(rpcMessage{Method: "turn/started", Params: json.RawMessage(`{"threadId":"focused","turn":{"id":"first-turn"}}`)})
	if !strings.Contains(sent.String(), `"method":"turn/interrupt"`) || !strings.Contains(sent.String(), `"turnId":"first-turn"`) || other.Len() != 0 {
		t.Fatalf("incorrect interrupt routing: %s %s", &sent, &other)
	}
	w.overview = true
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)); err != errQuit {
		t.Fatalf("overview Ctrl+C should request Deck exit: %v", err)
	}
}

func TestCodexQuestionKeyboardSendsAnswers(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{threadID: "thread", server: &appServer{writer: json.NewEncoder(&sent)}}
	c.receive(rpcMessage{ID: json.RawMessage(`8`), Method: "item/tool/requestUserInput", Params: json.RawMessage(`{
		"threadId":"thread","questions":[
			{"id":"language","question":"Language?","options":[{"label":"Go"},{"label":"Rust"}]},
			{"id":"notes","question":"Notes?"}
		]
	}`)})
	for _, key := range []tcell.Key{tcell.KeyDown, tcell.KeyEnter} {
		c.handleKey(tcell.NewEventKey(key, 0, 0))
	}
	c.handleKey(tcell.NewEventKey(tcell.KeyRune, '✓', 0))
	c.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if len(c.prompts) != 0 || strings.TrimSpace(sent.String()) != `{"id":8,"result":{"answers":{"language":{"answers":["Rust"]},"notes":{"answers":["✓"]}}}}` {
		t.Fatalf("unexpected answer: %s", &sent)
	}
}

func TestClaudeQuestionMultipleSelectionsAndCancellation(t *testing.T) {
	var request claudeEvent
	err := json.Unmarshal([]byte(`{"type":"control_request","request_id":"request","request":{"subtype":"can_use_tool","tool_name":"AskUserQuestion","input":{"questions":[{"question":"Sections?","multiSelect":true,"options":[{"label":"Intro"},{"label":"Summary"}]}]}}}`), &request)
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	send := func(message map[string]any) {
		raw, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		values = append(values, string(raw))
	}
	c := &chat{autoApprove: true}
	c.queueClaudePrompt(request, send)
	c.handleKey(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	c.handleKey(tcell.NewEventKey(tcell.KeyDown, 0, 0))
	c.handleKey(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	c.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	c.queueClaudePrompt(request, send)
	c.handleKey(tcell.NewEventKey(tcell.KeyEscape, 0, 0))
	if len(c.prompts) != 0 || len(values) != 2 || !strings.Contains(values[0], `"Sections?":"Intro, Summary"`) || !strings.Contains(values[1], `"behavior":"deny"`) {
		t.Fatalf("unexpected Claude replies: %v", values)
	}
}

func TestAutoApproveToggleAppliesToPendingOperationInFocusedPane(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{threadID: "thread", server: &appServer{writer: json.NewEncoder(&sent)}}
	other := &chat{}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c, other}}}
	command := rpcMessage{ID: json.RawMessage(`1`), Method: "item/commandExecution/requestApproval", Params: json.RawMessage(`{
		"threadId":"thread","command":"node --test","availableDecisions":["accept","decline"]
	}`)}
	network := rpcMessage{ID: json.RawMessage(`2`), Method: command.Method, Params: json.RawMessage(`{
		"threadId":"thread","networkApprovalContext":{"host":"example.test","protocol":"https"},"availableDecisions":["accept","decline"]
	}`)}
	c.receive(network)
	c.receive(command)
	if len(c.prompts) != 2 || sent.Len() != 0 {
		t.Fatal("operations should queue by default")
	}
	key := func(k tcell.Key) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(k, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	key(tcell.KeyF1)
	key(tcell.KeyUp)
	key(tcell.KeyUp)
	key(tcell.KeyUp)
	key(tcell.KeyRight)
	if v.menu.kind != menuAutoApprove || c.autoApprove || sent.Len() != 0 {
		t.Fatal("outward from the root should only open the switch picker")
	}
	key(tcell.KeyDown)
	key(tcell.KeyRight)
	if v.menu.kind != menuAutoApprove || c.autoApprove || sent.Len() != 0 {
		t.Fatal("outward from a leaf should not change the setting or send an approval")
	}
	key(tcell.KeyLeft)
	if v.menu.kind != menuRoot || c.autoApprove {
		t.Fatal("back should discard the unconfirmed choice")
	}
	key(tcell.KeyEnter)
	key(tcell.KeyDown)
	key(tcell.KeyEnter)
	if !c.autoApprove || other.autoApprove || len(c.prompts) != 1 || c.prompts[0].id != "2" ||
		strings.TrimSpace(sent.String()) != `{"id":1,"result":{"decision":"accept"}}` {
		t.Fatalf("only the focused pane's command may be approved, got %s", &sent)
	}
	sent.Reset()
	command.ID = json.RawMessage(`3`)
	c.receive(command)
	if len(c.prompts) != 1 || strings.TrimSpace(sent.String()) != `{"id":3,"result":{"decision":"accept"}}` {
		t.Fatalf("the next command should get a one-time approval: %s", &sent)
	}
	if v.menu.kind != menuRoot {
		t.Fatal("confirming the switch should return to its parent")
	}
	key(tcell.KeyEnter)
	if v.menu.list.Selected != 1 {
		t.Fatal("the picker should open on the current setting")
	}
	key(tcell.KeyUp)
	key(tcell.KeyEnter)
	command.ID = json.RawMessage(`4`)
	c.receive(command)
	if c.autoApprove || len(c.prompts) != 2 {
		t.Fatal("disabling auto-approval should restore manual approval")
	}
}

func TestClaudeAutoApprovalKeepsNonOperationPrompts(t *testing.T) {
	var responses [][]byte
	send := func(msg map[string]any) {
		payload, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		responses = append(responses, payload)
	}
	c := &chat{autoApprove: true}
	for _, raw := range []string{
		`{"request_id":"command","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"echo example"}}}`,
		`{"request_id":"plan","request":{"subtype":"can_use_tool","tool_name":"ExitPlanMode","input":{}}}`,
	} {
		var event claudeEvent
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			t.Fatal(err)
		}
		c.queueClaudePrompt(event, send)
	}
	if len(responses) != 1 || !bytes.Contains(responses[0], []byte(`"behavior":"allow"`)) ||
		len(c.prompts) != 1 || c.prompts[0].id != "plan" {
		t.Fatalf("expected automatic approval for the command and a pending Plan prompt, got %q", responses)
	}
}
func TestApprovalDetailMarkdownAndLiteralArguments(t *testing.T) {
	rows := promptDetailRows("**Approve**", "echo **literal**", 40)
	if len(rows) != 2 || rows[0].text != "Approve" || rows[1].text != "echo **literal**" {
		t.Fatalf("unexpected detail rows: %+v", rows)
	}
	rows = promptDetailRows("{\"n\":1234567890123456789,\"s\":\"**literal**\"}", "", 60)
	if len(rows) != 4 || rows[1].text != "  \"n\": 1234567890123456789," || rows[2].text != "  \"s\": \"**literal**\"" {
		t.Fatalf("unexpected JSON display: %+v", rows)
	}
}
func TestClaudeApprovalPlanAndWholeCardCopy(t *testing.T) {
	c := &chat{}
	var event claudeEvent
	if err := json.Unmarshal([]byte(`{"request_id":"42","request":{"subtype":"can_use_tool","tool_name":"ExitPlanMode","input":{"plan":"# Plan\n**Review**","command":"echo **literal**"}}}`), &event); err != nil {
		t.Fatal(err)
	}
	c.queueClaudePrompt(event, func(map[string]any) {})
	p := &c.prompts[0]
	if !p.approval || p.question().Question != "# Plan\n**Review**" || !strings.Contains(p.detail, "echo **literal**") {
		t.Fatal("Claude plan should be Markdown and command should be literal")
	}
	text := p.approvalText("Claude")
	if !strings.Contains(text, "# Plan\n**Review**") || !strings.Contains(text, "echo **literal**") || !strings.Contains(text, p.question().Options[1].Label) {
		t.Fatal("full card copy should include source text, arguments and choices")
	}
	if len(event.Request.Input) != 2 {
		t.Fatal("approval rendering changed tool input")
	}
}
func TestApprovalRecordsRestoreOnceAndExpand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	c := &chat{threadID: "thread", home: home}
	c.queuePermission("1", "**Reason**", "echo one", true, false, func(bool) {})
	c.finishPrompt(map[string][]string{"decision": {local("Allow once", "允许本次")}})
	c.autoApprove = true
	c.queuePermission("2", "Retry", "echo two", true, true, func(bool) {})
	c.queuePermission("3", "Check", "cmd", true, false, func(bool) {})
	c.removePrompt("3")
	restored := &chat{threadID: c.threadID, home: home}
	restored.restoreApprovalRecords()
	restored.restoreApprovalRecords()
	if len(restored.items) != 3 {
		t.Fatalf("restored %d records", len(restored.items))
	}
	for i, status := range []string{"allowed", "auto", "closed"} {
		if restored.items[i].approval.Status != status {
			t.Fatalf("unexpected decision: %+v", restored.items[i].approval)
		}
	}
	first := restored.items[0]
	if rows := restored.transcriptRows(first, 60); len(rows) != 1 {
		t.Fatal("record should start collapsed")
	}
	restored.approvalOpen = map[string]bool{first.ID: true}
	if rows := restored.transcriptRows(first, 60); len(rows) < 3 || rows[1].text != "Reason" || rows[2].text != "echo one" {
		t.Fatalf("missing recorded details: %+v", rows)
	}
}
