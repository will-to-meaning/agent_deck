package codexchat

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type messageReference struct {
	Agent     core.SourceKind `json:"agent"`
	SessionID string          `json:"session_id"`
	MessageID string          `json:"message_id"`
	Body      string          `json:"body"`
}

type outboundMessage struct {
	text       string
	references []messageReference
}

// Neither CLI accepts a reply-to item field. Give the agent the exact
// identifiers with the referenced body available as context.
const referencePrefix = "Referenced messages for this follow-up (AgentDeck):\n"

func referenceContext(references []messageReference) string {
	if len(references) == 0 {
		return ""
	}
	payload, _ := json.Marshal(references)
	return referencePrefix + string(payload)
}

func claudeInput(text string, references []messageReference) string {
	if context := referenceContext(references); context != "" {
		return text + "\n\n" + context
	}
	return text
}

func splitReferenceContext(text string) (string, []messageReference) {
	index := strings.LastIndex(text, referencePrefix)
	if index < 0 {
		return text, nil
	}
	var references []messageReference
	if json.Unmarshal([]byte(text[index+len(referencePrefix):]), &references) != nil || len(references) == 0 {
		return text, nil
	}
	return strings.TrimSuffix(text[:index], "\n\n"), references
}

func (c *chat) referenceMessage(message *transcriptMessage) {
	session := c.threadID
	if session == "" {
		session = c.sessionID
	}
	c.draftReferences = []messageReference{{
		Agent: c.agentKind(), SessionID: session, MessageID: message.id, Body: message.text,
	}}
}

func referenceLabel(references []messageReference, width int) string {
	prefix := local("↪ Reply to ", "↪ 引用 ")
	suffix := ""
	if extra := len(references) - 1; extra > 0 {
		suffix = fmt.Sprintf(" +%d", extra)
	}
	body := strings.Join(strings.Fields(references[0].Body), " ")
	if body == "" {
		body = references[0].MessageID
	}
	const openQuote, closeQuote = "“", "”"
	available := min(36, width-textwidth.StringWidth(prefix+openQuote+closeQuote+suffix))
	return prefix + openQuote + middleEllipsis(body, available) + closeQuote + suffix
}

func middleEllipsis(body string, width int) string {
	if width <= 0 {
		return ""
	}
	if textwidth.StringWidth(body) <= width {
		return body
	}
	const ellipsis = "…"
	remaining := width - textwidth.StringWidth(ellipsis)
	runes := []rune(body)
	head, tail := 0, len(runes)
	headBudget := (remaining + 1) / 2
	for head < tail {
		cells := textwidth.StringWidth(string(runes[head]))
		if cells > headBudget {
			break
		}
		headBudget -= cells
		remaining -= cells
		head++
	}
	for tail > head {
		cells := textwidth.StringWidth(string(runes[tail-1]))
		if cells > remaining {
			break
		}
		remaining -= cells
		tail--
	}
	return string(runes[:head]) + ellipsis + string(runes[tail:])
}

type referenceCloseHit struct {
	pane        *chat
	x, y, width int
}

func (c *chat) renderReferenceBadge(width, y int) {
	const closeLabel = "[×]"
	closeX := width - 2 - textwidth.StringWidth(closeLabel)
	c.draw(2, y, closeX-3, referenceLabel(c.draftReferences, closeX-3), focusStyle)
	c.draw(closeX, y, width-closeX-2, closeLabel, focusStyle)
	if pane, ok := c.screen.(*paneScreen); ok && pane.addReferenceClose != nil && pane.contains(closeX, y) {
		pane.addReferenceClose(pane.x+closeX, pane.y+y, width-closeX-2)
	}
}

func (v *workspaceView) clearReferenceAt(x, y int) bool {
	for _, hit := range v.referenceCloseHits {
		if y != hit.y || x < hit.x || x >= hit.x+hit.width {
			continue
		}
		hit.pane.mu.Lock()
		hit.pane.draftReferences = nil
		hit.pane.mu.Unlock()
		return true
	}
	return false
}
