package codexchat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

func TestReferenceLabelShowsQuotedHeadAndTail(t *testing.T) {
	references := []messageReference{{Body: "开头文字\n\n省略的部分足够长 结尾文字"}}
	prefix := local("↪ Reply to ", "↪ 引用 ")
	width := textwidth.StringWidth(prefix + "“开头…文字”")
	if got := referenceLabel(references, width); got != prefix+"“开头…文字”" {
		t.Fatalf("expected a quoted preview with both ends, got %q", got)
	}
	references[0].Body = "第一行\n\n第二行"
	if got := referenceLabel(references, 60); got != prefix+"“第一行 第二行”" {
		t.Fatalf("expected a short preview on one line, got %q", got)
	}
}

func TestMessageReferenceSeparatesTextFromProtocolContext(t *testing.T) {
	for _, kind := range []core.SourceKind{core.SourceCodex, core.SourceClaude} {
		c := &chat{kind: kind, threadID: "session-id"}
		c.referenceMessage(&transcriptMessage{id: "source-message-id", text: "first line\nsecond line"})
		const question = "What does this mean?"
		var context string
		var blocks []map[string]string
		if kind == core.SourceCodex {
			blocks = c.codexTurnInput(question, c.draftReferences...)["input"].([]map[string]string)
			if len(blocks) != 2 || blocks[0]["text"] != question {
				t.Fatalf("Codex question and reference must use separate text blocks: %+v", blocks)
			}
			context = blocks[1]["text"]
		} else {
			input := claudeInput(question, c.draftReferences)
			blocks = []map[string]string{{"type": "text", "text": input}}
			context = strings.TrimPrefix(input, question+"\n\n")
		}
		var actual []messageReference
		if body, ok := strings.CutPrefix(context, referencePrefix); !ok || json.Unmarshal([]byte(body), &actual) != nil ||
			len(actual) != 1 || actual[0] != (messageReference{kind, "session-id", "source-message-id", "first line\nsecond line"}) {
			t.Fatalf("request should contain the exact message and session IDs, got %s", context)
		}
		payload, err := json.Marshal(map[string]any{"type": "userMessage", "content": blocks})
		if err != nil {
			t.Fatal(err)
		}
		var entry item
		if err := json.Unmarshal(payload, &entry); err != nil {
			t.Fatal(err)
		}
		const width = 72
		want := referenceLabel(c.draftReferences, width-4) + "\n" + question
		if _, got, _ := c.formatItem(entry, width); got != want {
			t.Fatalf("%s transcript = %q, want %q", kind, got, want)
		}
	}
}

func TestClaudeReferencesUseNativeMessageUUID(t *testing.T) {
	c := &chat{kind: core.SourceClaude, itemIndex: make(map[string]int)}
	turn := claudeTurn{prefix: "local-"}
	var event claudeEvent
	data := []byte(`{"type":"assistant","uuid":"native-event-id","message":{"id":"api-id","content":[{"type":"text","text":"answer"}]}}`)
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatal(err)
	}
	turn.apply(c, event)
	message := newTranscriptMessage(c.items[0], c.transcriptRows(c.items[0], 55))
	if message.id != "native-event-id" || message.key != "local-assistant" {
		t.Fatalf("Claude references should keep the native message identity, got %+v", message)
	}
}
