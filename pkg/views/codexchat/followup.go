package codexchat

import (
	"strconv"
	"strings"

	"github.com/kira-peter/agent_deck/pkg/core"
)

// sendFollowups runs with the chat locked. Codex can steer an active turn.
// Claude print processes are turn-scoped, so their queue drains between turns.
func (c *chat) sendFollowups() {
	if !c.ready || c.stopRestore || len(c.followups) == 0 || c.followupRequest != "" || len(c.prompts) > 0 {
		return
	}
	message := c.followups[0]
	if !c.working {
		// Leave queued messages pending after a stop or failure. A new turn
		// gives the user control over when the queue resumes.
		if c.lastTurnStatus == "completed" && c.startTurn(message.text, message.references...) {
			c.lastSubmittedTask = message.text
			c.lastReferences = message.references
			c.popFollowup()
		}
		return
	}
	if c.agentKind() == core.SourceClaude || c.turnID == "" || c.turnID == c.followupTurn {
		return
	}
	params := c.codexInput(message.text, message.references...)
	params["expectedTurnId"] = c.turnID
	if c.request("turn/steer", params) {
		c.followupRequest = strconv.Itoa(c.nextID)
		c.followupTurn = c.turnID
	}
}

func (c *chat) popFollowup() {
	c.followups[0] = outboundMessage{}
	c.followups = c.followups[1:]
}

func (c *chat) finishFollowup(msg rpcMessage) {
	c.followupRequest = ""
	if msg.Error != nil {
		// Avoid another request against the same turn. On completion the
		// original message can be sent as the next turn without duplication.
		c.notice = local("Follow-up queued for the next turn.", "追问将在下一轮发送。")
	} else {
		if c.lastSubmittedTask != "" {
			c.lastSubmittedTask += "\n\n"
		}
		c.lastSubmittedTask += c.followups[0].text
		c.lastReferences = append(c.lastReferences, c.followups[0].references...)
		c.popFollowup()
		c.followupTurn = ""
		if len(c.followups) == 0 {
			c.notice = ""
		}
	}
	if c.stopRestore {
		c.restoreStoppedInput()
		return
	}
	c.sendFollowups()
}

func (c *chat) restoreAfterDisconnect() {
	if c.stopRestore {
		delete(c.requests, c.followupRequest)
		c.followupRequest = ""
		c.lastTurnStatus = "interrupted"
		c.restoreStoppedInput()
	}
}

func (c *chat) restoreStoppedInput() {
	if !c.stopRestore || c.working || c.followupRequest != "" {
		return
	}
	c.stopRestore = false
	var recovered []string
	var references []messageReference
	if c.lastTurnStatus != "completed" && c.lastSubmittedTask != "" {
		recovered = append(recovered, c.lastSubmittedTask)
		references = append(references, c.lastReferences...)
	}
	for _, message := range c.followups {
		recovered = append(recovered, message.text)
		references = append(references, message.references...)
	}
	c.followups, c.followupTurn = nil, ""
	if len(recovered) == 0 {
		return
	}
	if len(c.draft) > 0 {
		recovered = append(recovered, string(c.draft))
	}
	c.draft = []rune(strings.Join(recovered, "\n\n"))
	c.draftReferences = append(references, c.draftReferences...)
	c.cursor = len(c.draft)
	if c.ready {
		c.notice = local("Input restored. Edit it and send again.", "输入已恢复，可修改后重新发送。")
	}
}
