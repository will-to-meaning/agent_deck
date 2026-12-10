package codexchat

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/kira-peter/agent_deck/pkg/core"
)

func (c *chat) requestCodexHistory(cursor string) bool {
	params := map[string]any{"threadId": c.threadID, "limit": 50, "sortDirection": "desc", "itemsView": "full"}
	if cursor != "" {
		params["cursor"] = cursor
	}
	return c.request("thread/turns/list", params)
}

func (c *chat) readCodexHistoryPage(raw json.RawMessage) {
	var page struct {
		Data       []turn `json:"data"`
		NextCursor string `json:"nextCursor"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		c.notice = local("Could not read Codex history: ", "无法读取 Codex 历史：") + err.Error()
	} else {
		c.codexHistoryTurns = append(c.codexHistoryTurns, page.Data...)
		if cursor := page.NextCursor; cursor != "" {
			if _, seen := c.codexHistoryCursors[cursor]; seen {
				c.notice = local("History load stopped at a repeated cursor.", "历史记录加载遇到重复游标。")
			} else {
				if c.codexHistoryCursors == nil {
					c.codexHistoryCursors = make(map[string]struct{})
				}
				c.codexHistoryCursors[cursor] = struct{}{}
				if !c.requestCodexHistory(cursor) {
					c.finishCodexHistory()
				}
				return
			}
		}
	}
	c.finishCodexHistory()
	c.ready, c.connecting = true, false
}

func (c *chat) finishCodexHistory() {
	if turns := c.codexHistoryTurns; len(turns) > 0 {
		matchCodexHistoryTimes(turns, c.codexHistory)
		// Notifications may arrive while the older turns are loading.
		// Reapply those items last so their newer content wins by ID.
		live := c.items
		c.items = nil
		c.itemIndex = make(map[string]int, len(live)+len(turns))
		for i := len(turns) - 1; i >= 0; i-- {
			for _, entry := range turns[i].Items {
				c.saveItem(entry)
			}
		}
		for _, entry := range live {
			c.saveItem(entry)
		}
	}
	c.restoreApprovalRecords()
	c.codexHistoryTurns, c.codexHistoryCursors, c.codexHistory = nil, nil, nil
}

func codexHistoryKey(role, text string) string {
	return role + "\x00" + strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

func matchCodexHistoryTimes(turns []turn, history []core.SessionMessage) {
	type loggedTime struct {
		at   time.Time
		used bool
	}
	byID := make(map[string]*loggedTime)
	byText := make(map[string][]*loggedTime)
	for _, message := range history {
		if message.Time.IsZero() {
			continue
		}
		entry := &loggedTime{at: message.Time}
		if message.ID != "" {
			byID[message.ID] = entry
		}
		key := codexHistoryKey(message.Role, message.Content)
		byText[key] = append(byText[key], entry)
	}
	// The RPC returns newest turns first, with each turn's items in order.
	for _, turn := range turns {
		for i := len(turn.Items) - 1; i >= 0; i-- {
			entry := &turn.Items[i]
			if !entry.at.IsZero() {
				continue
			}
			var key string
			switch entry.Type {
			case "agentMessage":
				key = codexHistoryKey("assistant", entry.Text)
			case "userMessage":
				var parts []string
				for _, input := range entry.Content {
					if text := strings.TrimSpace(input.Text); input.Type == "text" && text != "" {
						parts = append(parts, text)
					}
				}
				key = codexHistoryKey("user", strings.Join(parts, "\n"))
			default:
				continue
			}
			if match := byID[entry.ID]; match != nil && !match.used {
				entry.at, match.used = match.at, true
				continue
			}
			matches := byText[key]
			for len(matches) != 0 {
				match := matches[len(matches)-1]
				matches = matches[:len(matches)-1]
				if !match.used {
					entry.at, match.used = match.at, true
					break
				}
			}
			byText[key] = matches
		}
	}
}
