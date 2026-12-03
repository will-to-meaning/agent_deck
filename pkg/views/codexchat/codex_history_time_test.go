package codexchat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestResumedCodexMessagesUseTheirRecordedTimes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	log := `{"timestamp":"2026-12-03T07:01:00Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"text":"Done"}]}}
{"timestamp":"2026-12-03T07:04:00Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"text":"Done"}]}}`
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	history, err := core.NewCodexDir("").GetSessionMessages(core.Session{FilePath: path}, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := &chat{itemIndex: make(map[string]int), requests: map[string]string{"1": "thread/turns/list"},
		codexHistory: history, screen: &paneScreen{chatAppearance: map[string]string{"time": "show"}}}
	c.response(rpcMessage{ID: json.RawMessage("1"), Result: json.RawMessage(`{
		"data":[{"items":[{"id":"recent","type":"agentMessage","text":"Done"}]},
		{"items":[{"id":"older","type":"agentMessage","text":"Done"}]}]}`)})
	if len(c.items) != 2 || c.items[0].at.Minute() != 1 || c.items[1].at.Minute() != 4 {
		t.Fatal("the last two matching messages should retain their distinct timestamps in order")
	}
	if !startsTranscriptTimeGroup(nil, c.items[0]) || startsTranscriptTimeGroup(c.items[:1], c.items[1]) {
		t.Fatal("the restored timestamps should group nearby historical messages")
	}
}
