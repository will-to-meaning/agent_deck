package codexchat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestResumeCodexReadsEveryHistoryPage(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{connecting: true, nextID: 1, requests: map[string]string{"1": "thread/resume"},
		itemIndex: make(map[string]int), server: &appServer{writer: json.NewEncoder(&sent)}}
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i := range 12 {
		c.codexHistory = append(c.codexHistory, core.SessionMessage{Role: "assistant", Content: "Done", Time: start.Add(time.Duration(i) * time.Minute)})
	}
	c.response(rpcMessage{ID: json.RawMessage("1"), Result: json.RawMessage(`{"thread":{"id":"test-thread"}}`)})
	readRequest := func(id int, cursor string) {
		t.Helper()
		var request struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct{ Cursor, ItemsView, SortDirection string }
		}
		if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &request); err != nil {
			t.Fatal(err)
		}
		if request.ID != id || request.Method != "thread/turns/list" || request.Params.Cursor != cursor || request.Params.ItemsView != "full" || request.Params.SortDirection != "desc" {
			t.Fatalf("unexpected history request: %+v", request)
		}
		sent.Reset()
	}
	respond := func(id, newest, oldest int, cursor string) {
		t.Helper()
		page := struct {
			Data       []turn `json:"data"`
			NextCursor string `json:"nextCursor"`
		}{NextCursor: cursor}
		for i := newest; i >= oldest; i-- {
			page.Data = append(page.Data, turn{Items: []item{{ID: fmt.Sprint(i), Type: "agentMessage", Text: "Done"}}})
		}
		body, err := json.Marshal(page)
		if err != nil {
			t.Fatal(err)
		}
		c.response(rpcMessage{ID: json.RawMessage(fmt.Sprint(id)), Result: body})
	}
	readRequest(2, "")
	respond(2, 11, 2, "older-page")
	if c.ready || !c.connecting {
		t.Fatal("the session should keep loading while older turns remain")
	}
	readRequest(3, "older-page")
	c.saveItem(item{ID: "11", Type: "agentMessage", Text: "Done, updated live"})
	respond(3, 1, 0, "")
	if !c.ready || c.connecting || len(c.items) != 12 || sent.Len() != 0 {
		t.Fatalf("expected a complete session with 12 turns, got %d items", len(c.items))
	}
	for i, entry := range c.items {
		if entry.ID != fmt.Sprint(i) || !entry.at.Equal(start.Add(time.Duration(i)*time.Minute)) || c.itemIndex[entry.ID] != i {
			t.Fatalf("item %d is out of order or has the wrong time: %+v", i, entry)
		}
	}
	if c.items[11].Text != "Done, updated live" {
		t.Fatal("history loading should preserve the latest live content")
	}
}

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
	first, _ := transcriptTimeGroup(nil, c.items[0])
	second, _ := transcriptTimeGroup(c.items[:1], c.items[1])
	if !first || second {
		t.Fatal("the restored timestamps should group nearby historical messages")
	}
}
