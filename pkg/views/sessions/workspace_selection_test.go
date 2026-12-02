package sessions

import (
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestWorkspaceMarksSurviveFilteringBySessionID(t *testing.T) {
	source := core.NewClaudeDir("")
	first := historySession{Session: core.Session{ID: "first", FirstPrompt: "frontend"}, source: source}
	second := historySession{Session: core.Session{ID: "second", FirstPrompt: "backend"}, source: source}
	v := &SessionsView{src: source, sessions: []historySession{first, second}}
	space := tcell.NewEventKey(tcell.KeyRune, ' ', 0)
	v.rebuildDisplay()
	_ = v.handleListEvent(space)
	v.searchQuery = "back"
	v.rebuildDisplay()
	_ = v.handleListEvent(space)
	if len(v.marked) != 2 || !v.marked[first.key()] || !v.marked[second.key()] {
		t.Fatal("filtering removed a mark or marked the wrong session")
	}
	_ = v.handleListEvent(space)
	if len(v.marked) != 1 || !v.marked[first.key()] {
		t.Fatal("Space should toggle only the session at the cursor")
	}
	selected := v.workspaceSelection()
	if len(selected) != 1 || selected[0].ID != "first" {
		t.Fatal("opening Claude sessions should include selections filtered out of view")
	}
	selected = v.workspaceSelection()
	if len(selected) != 1 || selected[0].ID != "second" {
		t.Fatal("F4 with no marks should use the active Claude session")
	}
}

func TestMixedHistoryGroupsProjectsAndKeepsDistinctSessionMarks(t *testing.T) {
	codex := core.NewCodexDir("codex")
	claude := core.NewClaudeDir("claude")
	project := filepath.Join("source", "app")
	recent := historySession{Session: core.Session{ID: "shared", ProjectPath: project}, source: codex}
	otherProject := historySession{Session: core.Session{ID: "other", ProjectPath: filepath.Join("other", "app")}, source: codex}
	older := historySession{Session: core.Session{ID: "shared", ProjectPath: project + string(filepath.Separator)}, source: claude}
	v := &SessionsView{sessions: []historySession{recent, otherProject, older}}

	v.rebuildDisplay()
	if len(v.displayedSessions) != 3 || v.displayedSessions[0].key() != recent.key() ||
		v.displayedSessions[1].key() != older.key() || v.displayedSessions[2].key() != otherProject.key() {
		t.Fatal("history should keep a project's recent and older sessions together")
	}
	space := tcell.NewEventKey(tcell.KeyRune, ' ', 0)
	tab := tcell.NewEventKey(tcell.KeyTab, 0, 0)
	_ = v.handleListEvent(space)
	_ = v.handleListEvent(tab)
	if len(v.displayedSessions) != 2 {
		t.Fatal("Codex filter should show only Codex history")
	}
	_ = v.handleListEvent(tab)
	if len(v.displayedSessions) != 1 || v.displayedSessions[0].key() != older.key() {
		t.Fatal("Claude filter should show only Claude history")
	}
	_ = v.handleListEvent(space)
	selected := v.workspaceSelection()
	if len(selected) != 2 || selected[0].key() != recent.key() || selected[1].key() != older.key() {
		t.Fatal("identical session IDs must remain independently selectable across agents")
	}
}
