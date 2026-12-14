package codexchat

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestSessionLoadingMotion(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	v := &workspaceView{workspace: &workspace{}, screen: screen}
	for _, width := range []int{minPaneWidth, 121} {
		screen.SetSize(width, 20)
		frame := func(at time.Duration) (tcell.Style, int) {
			screen.Fill(' ', baseStyle)
			v.drawSessionLoading(width, 20, at)
			_, _, edge, _ := screen.GetContent(width/2, 9)
			blocks := 0
			for x := range width {
				if r, _, _, _ := screen.GetContent(x, 10); r == '▪' {
					blocks++
				}
			}
			return edge, blocks
		}
		v.workspace.motionOff = false
		a, n := frame(0)
		b, m := frame(time.Second)
		if a == b || n == 0 || m == 0 || n%2 != 0 || m%2 != 0 {
			t.Fatal("expected moving frame and paired blocks")
		}
		v.workspace.motionOff = true
		a, n = frame(0)
		b, m = frame(time.Second)
		if a != b || n+m != 0 {
			t.Fatal("reduced motion should stay static")
		}
	}
}

func TestWorkspaceRestoreOpensPanesInOrderAfterEachReveal(t *testing.T) {
	w := &workspace{}
	v := &workspaceView{workspace: w, restoring: &workspaceOpening{
		saved: workspaceSnapshot{Split: true, Sidebar: true},
		plan: workspaceRestorePlan{focused: 0, panes: []paneToRestore{
			{savedPane: savedPane{Agent: core.SourceCodex, Project: "first"}},
			{savedPane: savedPane{Agent: core.SourceClaude, Project: "second"}},
		}},
	}}
	open := func(kind core.SourceKind, project, home string, session *core.Session) {
		w.rememberLayout()
		w.tabs = append(w.tabs, &chat{kind: kind, project: project})
		w.active = len(w.tabs) - 1
	}
	plans := make(chan workspaceRestorePlan, 1)
	v.restoring.pending = plans
	plan := v.restoring.plan
	v.restoring.plan = workspaceRestorePlan{}
	v.advanceWorkspaceRestore(open)
	if len(w.tabs) != 0 || v.restoring == nil {
		t.Fatal("restore must wait for discovery without blocking the view")
	}
	plans <- plan
	v.advanceWorkspaceRestore(open)
	if len(w.tabs) != 1 || w.tabs[0].project != "first" || v.motion == nil {
		t.Fatal("startup should open only the first saved pane")
	}
	v.advanceWorkspaceRestore(open)
	if len(w.tabs) != 1 {
		t.Fatal("the next session must wait for the opening animation")
	}
	if v.motion.revealDuration() != paneReveal*2/3 || v.motion.reflow(len(w.tabs)) != 0 {
		t.Fatal("the first pane should open at the same speed as the final pane closes")
	}
	v.motion.started = time.Now().Add(-v.motion.revealDuration())
	v.advanceWorkspaceRestore(open)
	if len(w.tabs) != 2 || w.tabs[1].project != "second" || v.motion == nil {
		t.Fatal("the second saved pane should open after the first")
	}
	if v.motion.revealDuration() != paneReveal*2/3 || v.motion.reflow(len(w.tabs)) != paneReflow*2/3 {
		t.Fatal("the opening and reflow phases should match Close Deck")
	}
	v.motion.started = time.Now().Add(-v.motion.revealDuration() - v.motion.reflow(len(w.tabs)))
	v.advanceWorkspaceRestore(open)
	if v.restoring != nil || w.active != 0 || !w.sidebar {
		t.Fatal("the saved focus and layout should be restored after all panes have opened")
	}
}

func TestClosingAllSavesWorkspaceBeforeRemovingPanes(t *testing.T) {
	w := &workspace{tabs: []*chat{
		{kind: core.SourceCodex, project: "client", home: "codex", threadID: "old", used: true, autoApprove: true},
		{kind: core.SourceClaude, project: "server", home: "claude", threadID: "not-persisted"},
	}, active: 1, split: true, sidebar: true, motionOff: true}
	v := &workspaceView{workspace: w}
	for _, key := range []tcell.Key{tcell.KeyF1, tcell.KeyUp, tcell.KeyUp, tcell.KeyEnter} {
		if err := v.HandleEvent(tcell.NewEventKey(key, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.advanceCloseAll(); err != nil {
		t.Fatal(err)
	}
	if err := v.advanceCloseAll(); err != errQuit {
		t.Fatalf("expected to quit: %v", err)
	}
	saved := w.exitSnapshot()
	if len(w.tabs) != 0 || len(saved.Panes) != 2 || saved.Focused != 1 || !saved.Split || !saved.Sidebar ||
		saved.Panes[0].Session != "old" || saved.Panes[1].Session != "" {
		t.Fatalf("close-all lost its original open windows: %+v", saved)
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	for _, split := range []bool{false, true} {
		saved.Split = split
		saved.Sidebar = split
		if err := writeWorkspaceSnapshot(path, saved); err != nil {
			t.Fatal(err)
		}
		roundTrip, err := readWorkspaceSnapshot(path)
		if err != nil || !reflect.DeepEqual(roundTrip, saved) {
			t.Fatalf("snapshot readback = %+v, %v", roundTrip, err)
		}
	}
}

func TestRestorePlanFindsMixedSessionsAndKeepsExistingProjects(t *testing.T) {
	project := t.TempDir()
	codexHome, claudeHome := t.TempDir(), t.TempDir()
	write := func(path, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	codexFile := filepath.Join(codexHome, "sessions", "rollout-history.jsonl")
	claudeFile := filepath.Join(claudeHome, "projects", core.EncodePath(project), "saved-claude.jsonl")
	write(codexFile, fmt.Sprintf(`{"type":"session_meta","payload":{"id":"saved-codex","cwd":%q}}`, project))
	write(claudeFile, fmt.Sprintf(`{"type":"user","sessionId":"saved-claude","cwd":%q,"message":{"role":"user","content":"hello"}}`, project))
	saved := workspaceSnapshot{Focused: 2, Panes: []savedPane{
		{Agent: core.SourceCodex, Home: codexHome, Project: project, Session: "saved-codex"},
		{Agent: core.SourceCodex, Home: codexHome, Project: filepath.Join(project, "missing")},
		{Agent: core.SourceClaude, Home: claudeHome, Project: project, Session: "saved-claude"},
		{Agent: core.SourceClaude, Home: claudeHome, Project: project, Session: "deleted-session"},
	}}
	plan := saved.restorePlan()
	if plan.focused != 1 || plan.skipped != 1 || plan.newSessions != 1 || len(plan.panes) != 3 {
		t.Fatalf("unexpected restore plan: %+v", plan)
	}
	for i, want := range []string{codexFile, claudeFile} {
		if got := plan.panes[i].session; got == nil || got.FilePath != want {
			t.Fatalf("pane %d restored session = %+v, want path %q", i, got, want)
		}
	}
	if plan.panes[2].session != nil || plan.panes[2].Project != project {
		t.Fatal("a missing session should reopen its project as a new pane")
	}
}
