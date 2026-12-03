package codexchat

import (
	"strings"
	"time"

	"github.com/kira-peter/agent_deck/pkg/core"
)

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
