package sessions

import (
	"fmt"
	"path/filepath"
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
	agentX = tableX + 5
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

	v.drawText(agentX, y, "Agent", style)
	v.drawText(promptX, y, textwidth.Truncate(i18n.HeaderFirstPrompt.Get(), timeX-promptX), style)
	if timeX < v.width-2 {
		v.drawText(timeX, y, i18n.HeaderTime.Get(), style)
	}
}

type historyListRow struct {
	index   int
	heading bool
}

func (v *SessionsView) sameProject(i, j int) bool {
	return core.ProjectKey(v.displayedSessions[i].ProjectPath) == core.ProjectKey(v.displayedSessions[j].ProjectPath)
}

// Offset and selection are session indices. Physical rows also include group headings.
func (v *SessionsView) historyViewport(limit int) []historyListRow {
	if limit <= 0 || len(v.displayedSessions) == 0 {
		return nil
	}
	if limit == 1 {
		v.scrollOffset = v.selectedIdx
		return []historyListRow{{index: v.selectedIdx}}
	}
	start := v.selectedIdx
	used := 2
	for start > v.scrollOffset {
		cost := 1
		if !v.sameProject(start-1, start) {
			cost++
		}
		if used+cost > limit {
			break
		}
		used += cost
		start--
	}
	v.scrollOffset = start
	var rows []historyListRow
	for i := start; i < len(v.displayedSessions) && len(rows) < limit; i++ {
		if i == start || !v.sameProject(i-1, i) {
			if limit-len(rows) < 2 {
				break
			}
			rows = append(rows, historyListRow{index: i, heading: true})
		}
		rows = append(rows, historyListRow{index: i})
	}
	return rows
}

func (v *SessionsView) renderProjectHeading(i, y int) {
	record := v.displayedSessions[i]
	path := sessionPath(record.Session)
	name := filepath.Base(record.ProjectPath)
	if record.ProjectPath == "" {
		name = (i18n.Text{En: "Unknown project", Zh: "未知项目"}).Get()
	}
	count := v.historyCounts[core.ProjectKey(record.ProjectPath)]
	label := fmt.Sprintf((i18n.Text{En: "%d sessions", Zh: "%d 个会话"}).Get(), count)
	dim := v.st(tcell.StyleDefault.Foreground(tcell.ColorGray))
	right := v.width - 2
	if right-tableX > textwidth.StringWidth(label)+8 {
		right -= textwidth.StringWidth(label)
		v.drawText(right, y, label, dim)
		right -= 2
	}
	name = textwidth.Truncate(name, max(0, right-tableX))
	v.drawText(tableX, y, name, v.st(tcell.StyleDefault.Foreground(tcell.ColorLightCyan).Bold(true)))
	x := tableX + textwidth.StringWidth(name) + 2
	if right-x >= 5 && path != name {
		v.drawText(x, y, shortenProject(path, right-x), dim)
	}
}

func (v *SessionsView) renderHistoryRow(index, y int, record historySession, style tcell.Style) {
	agentX, promptX, timeX := v.historyColumns()
	branch := "├───"
	if index+1 == len(v.displayedSessions) || !v.sameProject(index, index+1) {
		branch = "└───"
	}
	v.drawText(tableX, y, branch, v.st(tcell.StyleDefault.Foreground(tcell.ColorGray)))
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
