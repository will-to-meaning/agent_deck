package codexchat

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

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
