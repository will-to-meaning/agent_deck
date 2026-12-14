package codexchat

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/views"
)

const RestoreViewID = "restore-workspace"

type savedPane struct {
	Agent   core.SourceKind `json:"agent"`
	Home    string          `json:"home"`
	Project string          `json:"project"`
	Session string          `json:"session,omitempty"`
	Title   string          `json:"title,omitempty"`
	Pinned  bool            `json:"pinned,omitempty"`
}

type workspaceSnapshot struct {
	Panes    []savedPane `json:"panes"`
	Focused  int         `json:"focused"`
	Split    bool        `json:"split"`
	Overview bool        `json:"overview"`
	Sidebar  bool        `json:"sidebar,omitempty"`
}

func (w *workspace) snapshot() workspaceSnapshot {
	saved := workspaceSnapshot{Split: w.split, Overview: w.overview, Sidebar: w.sidebar}
	for i, c := range w.tabs {
		c.mu.Lock()
		pane := savedPane{Agent: c.agentKind(), Home: c.home, Project: c.project, Session: c.sessionID, Title: c.slashTitle, Pinned: c.slashPinned}
		if c.used && c.threadID != "" {
			pane.Session = c.threadID
		}
		c.mu.Unlock()
		if pane.Project != "" {
			if i <= w.active {
				saved.Focused = len(saved.Panes)
			}
			saved.Panes = append(saved.Panes, pane)
		}
	}
	return saved
}

func (w *workspace) exitSnapshot() workspaceSnapshot {
	saved := w.snapshot()
	if len(saved.Panes) == 0 {
		return w.beforeCloseAll
	}
	return saved
}

func savedWorkspacePath() (string, error) {
	dir := core.GetConfigDir()
	if dir == "" {
		return "", errors.New(local("AgentDeck config directory is unavailable", "无法找到 AgentDeck 的配置目录"))
	}
	return filepath.Join(dir, "workspace.json"), nil
}

func readWorkspaceSnapshot(path string) (workspaceSnapshot, error) {
	var saved workspaceSnapshot
	data, err := os.ReadFile(path)
	if err != nil {
		return saved, err
	}
	return saved, json.Unmarshal(data, &saved)
}

func writeWorkspaceSnapshot(path string, saved workspaceSnapshot) error {
	data, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "workspace-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// SavedWorkspaceEntry is offered only when a saved layout can be opened into
// an empty workspace.
func SavedWorkspaceEntry() (views.Metadata, bool) {
	entry := views.Metadata{
		ID: RestoreViewID, NameEn: "Restore Last Workspace", NameZh: "恢复上次工作区",
		DescEn: "Reopen the projects and sessions from your last workspace",
		DescZh: "恢复上次打开的项目、会话和窗口布局",
	}
	if HasSessions() {
		return entry, false
	}
	path, err := savedWorkspacePath()
	if err != nil {
		return entry, false
	}
	saved, err := readWorkspaceSnapshot(path)
	return entry, err == nil && len(saved.Panes) > 0
}

// NewRestoredWorkspace opens the saved layout using the regular Workspace view.
func NewRestoredWorkspace() views.View {
	v := &workspaceView{workspace: &liveWorkspace}
	if HasSessions() {
		return v
	}
	path, err := savedWorkspacePath()
	if err != nil {
		v.message = err.Error()
		return v
	}
	saved, err := readWorkspaceSnapshot(path)
	if err != nil {
		v.message = local("Could not open the last workspace.", "无法读取上次工作区。")
		return v
	}
	// Session discovery can scan a large history. Let the first frame and
	// transition render while it runs, even if this view is later discarded.
	plans := make(chan workspaceRestorePlan, 1)
	v.restoring = &workspaceOpening{saved: saved, pending: plans}
	go func() { plans <- saved.restorePlan() }()
	return v
}

type workspaceOpening struct {
	pending <-chan workspaceRestorePlan
	saved   workspaceSnapshot
	plan    workspaceRestorePlan
	next    int
}

func (v *workspaceView) advanceWorkspaceRestore(open func(core.SourceKind, string, string, *core.Session)) {
	state := v.restoring
	if state.pending != nil {
		select {
		case state.plan = <-state.pending:
			state.pending = nil
		default:
			return
		}
	}
	w := v.workspace
	v.startPaneMotion()
	if v.motion != nil {
		return
	}
	saved, plan := state.saved, state.plan
	if state.next < len(plan.panes) {
		w.split = saved.Split
		w.sidebar = saved.Split && saved.Sidebar && !saved.Overview
		pane := plan.panes[state.next]
		state.next++
		open(pane.Agent, pane.Project, pane.Home, pane.session)
		if w.active < len(w.tabs) {
			c := w.tabs[w.active]
			c.mu.Lock()
			c.slashTitle, c.slashPinned = pane.Title, pane.Pinned
			c.mu.Unlock()
		}
		v.focusSince = time.Now()
		v.startPaneMotion()
		return
	}
	w.active = min(plan.focused, max(len(w.tabs)-1, 0))
	w.split, w.overview = saved.Split, saved.Split && saved.Overview
	w.sidebar = saved.Split && saved.Sidebar && !w.overview
	v.restoring = nil
	if plan.skipped+plan.newSessions > 0 {
		v.message = fmt.Sprintf(local(
			"Restored %d windows · %d unavailable projects skipped · %d missing sessions opened as new",
			"已恢复 %d 个窗口 · 跳过 %d 个不可用项目 · %d 个会话已改为新建",
		), len(plan.panes), plan.skipped, plan.newSessions)
	}
}

type paneToRestore struct {
	savedPane
	session *core.Session
}

type workspaceRestorePlan struct {
	panes                         []paneToRestore
	focused, skipped, newSessions int
}

func (saved workspaceSnapshot) restorePlan() workspaceRestorePlan {
	type sourceKey struct {
		agent core.SourceKind
		home  string
	}
	sessions := make(map[sourceKey]map[string]core.Session)
	plan := workspaceRestorePlan{}
	for i, pane := range saved.Panes {
		if pane.Agent != core.SourceCodex && pane.Agent != core.SourceClaude || pane.Home == "" || !isDirectory(pane.Project) {
			plan.skipped++
			continue
		}
		restored := paneToRestore{savedPane: pane}
		if pane.Session != "" {
			key := sourceKey{pane.Agent, pane.Home}
			if _, ok := sessions[key]; !ok {
				sessions[key] = indexWorkspaceSessions(pane)
			}
			if session, ok := sessions[key][pane.Session]; ok {
				restored.session = &session
			} else {
				plan.newSessions++
			}
		}
		if i <= saved.Focused {
			plan.focused = len(plan.panes)
		}
		plan.panes = append(plan.panes, restored)
	}
	return plan
}

func isDirectory(path string) bool {
	stat, err := os.Stat(path)
	return err == nil && stat.IsDir()
}

func indexWorkspaceSessions(pane savedPane) map[string]core.Session {
	var source core.Source = core.NewClaudeDir(pane.Home)
	if pane.Agent == core.SourceCodex {
		source = core.NewCodexDir(pane.Home)
	}
	found, _ := source.GetSessions()
	sessions := make(map[string]core.Session, len(found))
	for _, session := range found {
		if stat, err := os.Stat(session.FilePath); err == nil && stat.Mode().IsRegular() {
			sessions[session.ID] = session
		}
	}
	return sessions
}
