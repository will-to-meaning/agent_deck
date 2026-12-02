package sessions

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type historySession struct {
	core.Session
	source core.Source
}

type sessionKey struct {
	agent core.SourceKind
	home  string
	id    string
}

func (s historySession) key() sessionKey {
	return sessionKey{s.source.Kind(), core.ProjectKey(s.source.Dir()), s.ID}
}

var historyFilters = [...]core.SourceKind{"", core.SourceCodex, core.SourceClaude}

func historyAgentLabel(index int) string {
	if index == 0 {
		return (i18n.Text{En: "All agents", Zh: "全部 Agent"}).Get()
	}
	return historyFilters[index].Label()
}

func (v *SessionsView) matchesHistoryFilter(s historySession, query string) bool {
	kind := historyFilters[v.agentFilter]
	if kind != "" && s.source.Kind() != kind {
		return false
	}
	if query == "" {
		return true
	}
	for _, field := range []string{s.FirstPrompt, s.ProjectPath, s.ID, s.source.Kind().Label()} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

// groupHistory preserves the newest-first order of projects and their sessions.
func groupHistory(records []historySession) []historySession {
	groups := make(map[string][]historySession)
	var keys []string
	for _, record := range records {
		key := core.ProjectKey(record.ProjectPath)
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], record)
	}
	grouped := make([]historySession, 0, len(records))
	for _, key := range keys {
		grouped = append(grouped, groups[key]...)
	}
	return grouped
}

const historyAgentWidth = 13

func (v *SessionsView) historyColumns() (agentX, promptX, timeX int) {
	projectWidth := min(47, max((v.width-28)/2, 10))
	agentX = tableX + projectWidth + 1
	promptX = agentX + historyAgentWidth
	timeX = v.width - 16
	if timeX-promptX < 16 {
		timeX = v.width - 2
	}
	return
}

func (v *SessionsView) renderHistoryHeader(y int) {
	agentX, promptX, timeX := v.historyColumns()
	style := v.st(tcell.StyleDefault.Foreground(tcell.ColorLightCyan).Bold(true))
	v.drawText(tableX, y, (i18n.Text{En: "Project", Zh: "项目"}).Get(), style)
	v.drawText(agentX, y, "Agent", style)
	v.drawText(promptX, y, textwidth.Truncate(i18n.HeaderFirstPrompt.Get(), timeX-promptX), style)
	if timeX < v.width-2 {
		v.drawText(timeX, y, i18n.HeaderTime.Get(), style)
	}
}

func (v *SessionsView) renderHistoryRow(index, row, y int, record historySession, style tcell.Style) {
	agentX, promptX, timeX := v.historyColumns()
	project := "└"
	if row == 0 || index == 0 ||
		core.ProjectKey(record.ProjectPath) != core.ProjectKey(v.displayedSessions[index-1].ProjectPath) {
		project = sessionPath(record.Session)
		if project == "" {
			project = (i18n.Text{En: "Unknown project", Zh: "未知项目"}).Get()
		}
	}
	projectWidth := agentX - tableX - 1
	v.drawText(tableX, y, textwidth.PadRight(shortenProject(project, projectWidth), projectWidth)+" ", style)
	v.drawText(agentX, y, textwidth.PadRight(record.source.Kind().Label(), historyAgentWidth), style)
	prompt := strings.Join(strings.Fields(record.FirstPrompt), " ")
	if prompt == "" {
		prompt = record.ID
	}
	if w := timeX - promptX; w > 0 {
		v.drawText(promptX, y, textwidth.PadRight(textwidth.Truncate(prompt, w), w), style)
	}
	if timeX < v.width-2 {
		time := textwidth.Truncate(core.FormatRelativeTime(record.Modified), v.width-timeX-2)
		v.drawText(timeX, y, textwidth.PadRight(time, v.width-timeX-2), style)
	}
}

func shortenProject(path string, width int) string {
	if textwidth.StringWidth(path) <= width {
		return path
	}
	tail := []rune(path)
	for len(tail) > 0 && textwidth.StringWidth(string(tail)) > width-1 {
		tail = tail[1:]
	}
	return "…" + string(tail)
}
