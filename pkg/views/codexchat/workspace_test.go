package codexchat

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestClickWorkspaceTabsFocusesVisibleSessionsWithoutTranscript(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(60, 24)
	w := &workspace{split: true, overview: true, motionOff: true, active: 5}
	for range 8 {
		w.tabs = append(w.tabs, &chat{ready: true})
	}
	v := &workspaceView{screen: screen, workspace: w}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if len(v.selectionRows) != 0 || !v.visualizationMouse || len(v.tabHits) != 5 {
		t.Fatal("rendered tabs should enable mouse events with no transcript")
	}
	clickWorkspace(t, v, 0, 1)
	if w.active != 3 || w.overview || !w.split {
		t.Fatal("clicking the first visible tab border should select session 4 and leave overview")
	}

	w.sidebar = true
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	last := v.tabHits[len(v.tabHits)-1]
	for _, event := range []*tcell.EventMouse{
		tcell.NewEventMouse(last.end-1, 2, tcell.Button1, 0),
		tcell.NewEventMouse(last.end-1, workspaceTop, tcell.ButtonNone, 0),
	} {
		if err := v.HandleEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	if w.active != 3 {
		t.Fatal("releasing outside the label should leave focus unchanged")
	}
	clickWorkspace(t, v, last.end-1, 2)
	if w.tabs[w.active] != last.pane || !w.sidebar {
		t.Fatal("clicking the last visible tab should switch the main pane")
	}
}

func TestRightClickWorkspaceTabOpensClickableF1Options(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 32)
	a, b := &chat{ready: true}, &chat{ready: true}
	w := &workspace{tabs: []*chat{a, b}, split: true}
	v := &workspaceView{screen: screen, workspace: w}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if err := v.HandleEvent(tcell.NewEventMouse(v.tabHits[1].start, 2, tcell.ButtonSecondary, 0)); err != nil {
		t.Fatal(err)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	layout := v.tabMenuLayout(screen.Size())
	if w.active != 0 || v.fanPane != 1 || v.menu.kind != menuRoot ||
		layout.end != len(v.rootMenuRows()) || v.tabMenu.flight.duration != time.Second || !v.visualizationMouse {
		t.Fatal("right-click should keep focus and animate the targeted pane's complete F1 menu")
	}
	clickWorkspace(t, v, layout.bounds.x+2, layout.bounds.y+3+rootChatAppearance)
	if v.menu.kind != menuChatAppearance || v.tabMenu == nil {
		t.Fatal("clicking an F1 item should open its usual submenu")
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	child := v.tabMenuLayout(screen.Size())
	root := v.tabMenuRoot(screen.Size())
	if root.bounds != layout.bounds || root.contains(child.bounds.x, child.bounds.y) ||
		v.tabMenu.flight.menuBounds != child.bounds || v.tabMenu.flight.duration != time.Second {
		t.Fatal("the first level should stay in place while the second level assembles beside it")
	}
	if char, _, _, _ := screen.GetContent(root.bounds.x, root.bounds.y); char != '┌' {
		t.Fatal("the first-level frame should stay visible over the child assembly")
	}
	clickWorkspace(t, v, child.bounds.x+2, child.bounds.y+3+len(chatSettings))
	if v.menu.kind != menuToolCalls {
		t.Fatal("the tool visibility control should be nested under Chat appearance")
	}
	details := v.tabMenuLayout(screen.Size())
	clickWorkspace(t, v, details.bounds.x+2, details.bounds.y+4)
	if !b.showToolCalls || a.showToolCalls || w.active != 0 || v.menu.kind != menuChatAppearance || v.tabMenu == nil {
		t.Fatal("submenu choices should apply to the right-clicked pane and retain focus")
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEscape, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if v.tabMenuLayout(screen.Size()).bounds != root.bounds || v.tabMenu.flight.active(time.Now()) {
		t.Fatal("confirming the submenu should leave the root in place without replaying its animation")
	}

	clickWorkspace(t, v, 0, 0)
	screen.SetSize(60, 19)
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if err := v.HandleEvent(tcell.NewEventMouse(v.tabHits[1].start, 2, tcell.ButtonSecondary, 0)); err != nil {
		t.Fatal(err)
	}
	layout = v.tabMenuLayout(screen.Size())
	if layout.end == len(layout.rows) {
		t.Fatal("a short terminal should show a scrollable portion of the full menu")
	}
	for range rootRestartDeck {
		if err := v.HandleEvent(tcell.NewEventMouse(layout.bounds.x+2, layout.bounds.y+3, tcell.WheelDown, 0)); err != nil {
			t.Fatal(err)
		}
	}
	layout = v.tabMenuLayout(screen.Size())
	if layout.end != len(layout.rows) || v.menu.list.Selected != rootRestartDeck {
		t.Fatal("scrolling should reach the last F1 option")
	}
}

func TestWorkspacePaneMouseActionsDependOnFocus(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 32)
	a := &chat{ready: true}
	b := &chat{ready: true, items: []item{{Type: "agentMessage", ID: "message", Text: "Answer"}}}
	w := &workspace{tabs: []*chat{a, b}, split: true, motionOff: true}
	v := &workspaceView{screen: screen, workspace: w}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	var message transcriptPoint
	for _, row := range v.selectionRows {
		if row.pane == b && row.message != nil {
			message = transcriptPoint{row.hitX, row.y}
			break
		}
	}
	if message == (transcriptPoint{}) {
		t.Fatal("expected a visible message in the inactive pane")
	}
	pane := v.paneHits[1]
	blank := transcriptPoint{pane.x + 2, pane.y + pane.height - 2}
	for _, point := range []transcriptPoint{blank, message} {
		if err := v.HandleEvent(tcell.NewEventMouse(point.x, point.y, tcell.ButtonSecondary, 0)); err != nil {
			t.Fatal(err)
		}
		if v.tabMenu == nil || v.fanPane != 1 || w.active != 0 || v.selection.menu().bounds.width != 0 ||
			v.rootMenuRows()[rootChatAppearance].disabled {
			t.Fatal("right-clicking anywhere in an inactive pane should open window commands without changing focus")
		}
		if err := v.HandleEvent(tcell.NewEventMouse(point.x, point.y, tcell.ButtonNone, 0)); err != nil {
			t.Fatal(err)
		}
		if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEscape, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	clickWorkspace(t, v, message.x, message.y)
	if w.active != 1 || v.selection.text != "" {
		t.Fatal("left-clicking the inactive message should focus its pane")
	}
	if err := v.HandleEvent(tcell.NewEventMouse(message.x, message.y, tcell.ButtonSecondary, 0)); err != nil {
		t.Fatal(err)
	}
	if v.selection.menu().bounds.width == 0 || v.tabMenu != nil {
		t.Fatal("right-clicking the same message once focused should open Copy/Follow up")
	}
}

func TestRightClickRetargetsOpenWorkspaceContextMenu(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 30)
	a := &chat{ready: true, items: []item{{Type: "agentMessage", ID: "answer", Text: "Answer"}}}
	b := &chat{ready: true}
	w := &workspace{tabs: []*chat{a, b}, split: true}
	v := &workspaceView{screen: screen, workspace: w}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	row := v.selectionRows[0]
	mouse := func(x, y int, buttons tcell.ButtonMask) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventMouse(x, y, buttons, 0)); err != nil {
			t.Fatal(err)
		}
	}
	rightClick := func(x, y int) {
		mouse(x, y, tcell.ButtonSecondary)
		mouse(x, y, tcell.ButtonNone)
	}

	rightClick(v.tabHits[1].start, 2)
	if v.tabMenu == nil || v.tabMenu.pane != b {
		t.Fatal("expected the inactive pane menu")
	}
	first := v.tabMenu
	mouse(v.tabHits[0].start, 2, tcell.ButtonSecondary)
	if v.tabMenu == nil || v.tabMenu == first || v.tabMenu.pane != a || v.tabMenu.at != (transcriptPoint{v.tabHits[0].start, 2}) {
		t.Fatal("a second right-click should rebuild the window menu at the new tab")
	}
	reopened := v.tabMenu
	mouse(row.hitX, row.y, tcell.ButtonSecondary)
	if v.tabMenu != reopened {
		t.Fatal("holding the button while moving should keep the current popup")
	}
	mouse(row.hitX, row.y, tcell.ButtonNone)

	rightClick(row.hitX, row.y)
	if v.tabMenu != nil || v.selection.menu().bounds.width == 0 || v.selection.message.id != "answer" {
		t.Fatal("right-clicking a focused message should replace the window menu with Copy/Follow up")
	}
	rightClick(v.tabHits[1].start, 2)
	if v.tabMenu == nil || v.tabMenu.pane != b || v.selection.menu().bounds.width != 0 || w.active != 0 {
		t.Fatal("right-clicking back should replace the message menu without moving focus")
	}
	rightClick(0, 29)
	if v.tabMenu != nil || v.menu.kind != menuNone || v.selection.menu().bounds.width != 0 {
		t.Fatal("right-clicking a position without a menu should dismiss the old popup")
	}
}

func TestF1OpenSessionRoutesToFocusedHomeWithoutStoppingWork(t *testing.T) {
	left := &chat{home: "first-home", working: true}
	right := &chat{home: "second-home", kind: core.SourceClaude, working: true}
	w := &workspace{tabs: []*chat{left, right}, active: 1, split: true}
	v := &workspaceView{workspace: w}
	for _, key := range []tcell.Key{tcell.KeyF1, tcell.KeyDown, tcell.KeyDown} {
		if err := v.HandleEvent(tcell.NewEventKey(key, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	var request SessionPageRequest
	err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if !errors.As(err, &request) || request.Home != right.home || request.Kind != core.SourceClaude {
		t.Fatalf("expected Claude session page for the focused home, got %v (%+v)", err, request)
	}
	if request.ReturnTo != v || v.menu.kind != menuRoot || v.menu.list.Selected != rootSessions || len(w.tabs) != 2 || !left.working || !right.working {
		t.Fatal("navigation should preserve the workspace menu and both running panes")
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(160, 42)
	w.active = 0 // Work in the destination page can change the active pane.
	if err := request.ReturnTo.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	if w.active != 1 || v.fanPane != 1 || v.menu.kind != menuRoot || v.menu.list.Selected != rootSessions {
		t.Fatal("returning should restore the original focus and menu selection")
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyDown, 0, 0)); err != nil {
		t.Fatal(err)
	}
	var project ProjectPageRequest
	err = v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if !errors.As(err, &project) || project.Home != right.home || project.Kind != core.SourceClaude {
		t.Fatalf("expected Claude projects page for the focused home, got %v (%+v)", err, project)
	}
	if project.ReturnTo != v || v.menu.kind != menuRoot || v.menu.list.Selected != rootProjects || !left.working || !right.working {
		t.Fatal("opening projects should preserve the workspace menu and ongoing work")
	}
}

func TestWorkspaceRoutesInputAndKeepsDetachedUpdates(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 30)
	first := &chat{project: "frontend", home: "codex-home", threadID: "front", ready: true, working: true, itemIndex: make(map[string]int)}
	second := &chat{project: "backend", threadID: "back", ready: true, working: true, showToolCalls: true, itemIndex: make(map[string]int)}
	w := &workspace{tabs: []*chat{first, second}}
	v := &workspaceView{workspace: w}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	key := func(code tcell.Key, char rune) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(code, char, 0)); err != nil {
			t.Fatal(err)
		}
	}
	key(tcell.KeyRune, 'a')
	key(tcell.KeyF5, 0)
	key(tcell.KeyRune, 'b')
	v.flushBufferedDraft()
	if string(first.draft) != "a" || string(second.draft) != "b" {
		t.Fatalf("drafts leaked across tabs: %q %q", first.draft, second.draft)
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEscape, 0, 0)); err != errBack {
		t.Fatalf("Escape should leave the workspace: %v", err)
	}
	v.Cleanup()
	first.applyProcessEvent(processEvent{message: rpcMessage{Method: "item/completed", Params: json.RawMessage(`{
		"threadId":"front","item":{"id":"1","type":"agentMessage","text":"Frontend finished while hidden"}
	}`)}})
	first.applyProcessEvent(processEvent{message: rpcMessage{Method: "turn/completed", Params: json.RawMessage(`{
		"threadId":"front","turn":{"status":"completed"}
	}`)}})
	second.applyProcessEvent(processEvent{message: rpcMessage{Method: "item/started", Params: json.RawMessage(`{
		"threadId":"back","item":{"id":"2","type":"commandExecution","command":"go test ./...","status":"inProgress"}
	}`)}})
	w.openFor(core.SourceCodex, "frontend", "codex-home", &core.Session{ID: "front"})
	if len(w.tabs) != 2 || w.active != 0 {
		t.Fatal("resuming an open thread should focus its existing tab")
	}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	key(tcell.KeyF6, 0)
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	cells, _, _ := screen.GetContents()
	var rendered strings.Builder
	for _, cell := range cells {
		rendered.WriteString(string(cell.Runes))
	}
	if strings.Contains(rendered.String(), "Agent Workspace") || len(v.paneHits) != 2 {
		t.Fatal("expected two panes directly below the tabs")
	}
	for _, want := range []string{"● 1 running", "Frontend finished while hidden", "go test ./...", "Done", "Running"} {
		if !strings.Contains(rendered.String(), want) {
			t.Errorf("split is missing %q", want)
		}
	}
	key(tcell.KeyF5, 0)
	key(tcell.KeyF7, 0)
	key(tcell.KeyF7, 0)
	if len(w.tabs) != 2 || v.message == "" || second.closed {
		t.Fatal("a running session should stay open")
	}
	second.working = false
	key(tcell.KeyF7, 0)
	if len(w.tabs) != 1 || w.tabs[0] != first || !second.closed || first.closed {
		t.Fatal("closing a pane should affect only the selected session")
	}
}

func TestWorkspaceMenuStagesModelAndExitFocusesActiveWork(t *testing.T) {
	front := &chat{project: "frontend", model: "model-a", ready: true, models: []string{"model-a", "model-b"}}
	back := &chat{project: "backend", model: "model-a", ready: true, working: true}
	w := &workspace{tabs: []*chat{front, back}}
	v := &workspaceView{workspace: w}
	key := func(code tcell.Key) error { return v.HandleEvent(tcell.NewEventKey(code, 0, 0)) }
	for _, code := range []tcell.Key{tcell.KeyF1, tcell.KeyDown, tcell.KeyEnter, tcell.KeyEnter, tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter} {
		if err := key(code); err != nil {
			t.Fatal(err)
		}
	}
	if !front.closed || w.tabs[0] == front || w.tabs[0].desiredModel != "model-b" || back.pendingModel != "" || v.menu.kind != menuNone {
		t.Fatal("model change should restart only the selected idle pane")
	}
	v.menu.allModels = true
	v.stageModel(0, "model-c")
	if w.tabs[1] != back || back.closed || back.pendingModel != "model-c" || v.modelToastUntil.IsZero() {
		t.Fatal("working pane must retain its turn and show a deferred restart notice")
	}
	if open, running := w.exitStatus(); open != 2 || running != 1 {
		t.Fatalf("exit status = %d open, %d running", open, running)
	}
	w.overview = true
	w.focusForExit()
	if w.active != 1 || w.overview || back.closed || !back.working {
		t.Fatal("jumping from the exit popup should focus the running window without affecting its work")
	}
	v.closeMenu()
	back.working = false
	if open, running := w.exitStatus(); open != 2 || running != 0 {
		t.Fatalf("exit status = %d open, %d running", open, running)
	}
}

func TestRestartDeckAvailableOnlyWithoutActiveWork(t *testing.T) {
	first := &chat{ready: true}
	second := &chat{ready: true}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{first, second}}}
	rows := v.rootMenuRows()
	if rootRestartDeck != len(rows)-1 || rootCloseAll != rootRestartDeck-1 ||
		rows[rootCloseAll].label != local("Close Deck", "关闭 Deck") {
		t.Fatal("Close Deck and Restart Deck should be the final two options, in that order")
	}
	choose := func() error {
		v.openMenu(menuRoot, rootRestartDeck)
		return v.handleMenu(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	}
	second.working = true
	if !v.rootMenuRows()[rootRestartDeck].disabled || choose() != nil || v.menu.notice == "" {
		t.Fatal("an active turn in any pane should block restarting")
	}
	second.working = false
	first.prompts = []sessionPrompt{{id: "waiting"}}
	if !v.rootMenuRows()[rootRestartDeck].disabled || choose() != nil || first.closed || second.closed {
		t.Fatal("a pending form should protect its pane even without an active turn")
	}
	first.prompts = nil
	if v.rootMenuRows()[rootRestartDeck].disabled || !errors.Is(choose(), ErrRestartDeck) {
		t.Fatal("the root action should request an application restart once all windows are idle")
	}
	v.workspace.tabs = nil
	if v.rootMenuRows()[rootRestartDeck].disabled || !errors.Is(choose(), ErrRestartDeck) {
		t.Fatal("an empty workspace should also allow restarting Deck")
	}
}

func TestRestartMenuTargetsOnlyFocusedIdleWindow(t *testing.T) {
	first := &chat{project: "first", ready: true}
	current := &chat{kind: core.SourceClaude, project: "current", ready: true}
	w := &workspace{tabs: []*chat{first, current}, active: 1, split: true, overview: true}
	v := &workspaceView{workspace: w}
	key := func(code tcell.Key) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(code, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	v.openMenu(menuRoot, rootRestart)
	if !v.rootMenuRows()[rootRestart].disabled {
		t.Fatal("restart should require a focused pane")
	}
	key(tcell.KeyEnter)
	if w.tabs[1] != current || v.menu.notice == "" {
		t.Fatal("restart should leave the pane alone in overview")
	}
	w.overview = false
	v.openMenu(menuRoot, rootRestart)
	for _, blocked := range []struct{ running, connecting, waiting bool }{
		{running: true}, {connecting: true}, {waiting: true},
	} {
		current.working, current.connecting = blocked.running, blocked.connecting
		current.prompts = nil
		if blocked.waiting {
			current.prompts = []sessionPrompt{{id: "waiting"}}
		}
		if !v.rootMenuRows()[rootRestart].disabled {
			t.Fatal("busy or connecting panes should disable restart")
		}
		key(tcell.KeyEnter)
		if w.tabs[1] != current {
			t.Fatal("restart replaced a protected pane")
		}
	}
	current.prompts = nil
	if v.rootMenuRows()[rootRestart].disabled || v.opensSubmenu() {
		t.Fatal("an idle pane should have a direct restart action")
	}
	key(tcell.KeyEnter)
	if !current.closed || w.tabs[1] == current || w.tabs[0] != first || first.closed ||
		w.active != 1 || v.menu.kind != menuNone {
		t.Fatal("one Enter should restart only the focused pane and close the menu")
	}
}

func TestCloseAllAndQuitWaitsForEveryWindow(t *testing.T) {
	first := &chat{project: "first", ready: true}
	second := &chat{project: "second", ready: true, working: true}
	w := &workspace{tabs: []*chat{first, second}, split: true}
	v := &workspaceView{workspace: w}
	key := func(code tcell.Key) error { return v.HandleEvent(tcell.NewEventKey(code, 0, 0)) }
	advance := func() error { return v.HandleEvent(tcell.NewEventInterrupt(workspaceUpdate{owner: w})) }
	_ = key(tcell.KeyF1)
	_ = key(tcell.KeyUp)
	_ = key(tcell.KeyUp)
	if !v.rootMenuRows()[rootCloseAll].disabled || key(tcell.KeyEnter) != nil || v.menu.notice != closeAllBlocked() || first.closed || second.closed {
		t.Fatal("a running window should block the action before any window is closed")
	}
	second.working = false
	if err := key(tcell.KeyEnter); err != nil || !first.closed || second.closed || len(w.tabs) != 1 {
		t.Fatalf("only the focused window should close first: %v", err)
	}
	if err := advance(); err != nil || v.motion == nil || !v.motion.closing || second.closed {
		t.Fatalf("closing should wait for the first window's animation: %v", err)
	}
	if v.motion.revealDuration() != paneReveal*2/3 || v.motion.reflow(len(w.tabs)) != paneReflow*2/3 {
		t.Fatal("Close Deck should shorten both animation phases by one third")
	}
	v.motion.started = time.Now().Add(-(paneReveal + paneReflow) * 2 / 3)
	backendDone := make(chan struct{})
	v.closingWindow = backendDone
	if err := advance(); err != nil || second.closed {
		t.Fatalf("closing should wait for the first backend to stop: %v", err)
	}
	close(backendDone)
	if err := advance(); err != nil || !second.closed || len(w.tabs) != 0 {
		t.Fatalf("the remaining window should close next: %v", err)
	}
	if err := advance(); err != nil || v.motion == nil || !v.motion.closing {
		t.Fatalf("the final window should still animate before quit: %v", err)
	}
	v.motion.started = time.Now().Add(-paneReveal)
	if err := advance(); err != errQuit {
		t.Fatalf("expected to quit after the final close: %v", err)
	}
}

func TestSplitFitsPanesAndFollowsFocus(t *testing.T) {
	for _, tc := range []struct {
		area                      paneBounds
		count, focus, want, start int
	}{
		{paneBounds{width: 100, height: 21}, 5, 3, 2, 2},
		{paneBounds{width: 60, height: 29}, 2, 1, 2, 0},
		{paneBounds{width: 120, height: 30}, 4, 2, 4, 0},
		{paneBounds{width: 36, height: 12}, 3, 2, 1, 2},
	} {
		panes, start := arrangePanes(tc.area, tc.count, tc.focus, true)
		if len(panes) != tc.want || start != tc.start {
			t.Fatalf("wrong page for %+v: panes=%+v, start=%d", tc, panes, start)
		}
		for _, pane := range panes {
			if pane.width < minPaneWidth || pane.height < minPaneHeight || pane.x+pane.width > tc.area.width || pane.y+pane.height > tc.area.height {
				t.Errorf("pane outside layout bounds: %+v in %+v", pane, tc.area)
			}
		}
	}
}

func TestOverviewShowsEveryPaneAtFullStrength(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 30)
	a := &chat{project: "first", ready: true}
	b := &chat{project: "second", ready: true}
	w := &workspace{tabs: []*chat{a, b}, split: true, motionOff: true}
	v := &workspaceView{workspace: w}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	read := func() (left, right rune, leftFG, rightFG tcell.Color) {
		t.Helper()
		if err := v.Render(); err != nil {
			t.Fatal(err)
		}
		panes, _ := arrangePanes(paneBounds{y: workspaceTop, width: 120, height: 30 - workspaceTop - 1}, 2, 0, true)
		for i, p := range panes {
			r, _, _, _ := screen.GetContent(p.x, p.y+p.height-1)
			_, _, s, _ := screen.GetContent(p.x+3, p.y+2)
			fg, _, _ := s.Decompose()
			if i == 0 {
				left, leftFG = r, fg
			} else {
				right, rightFG = r, fg
			}
		}
		return
	}
	if l, r, lf, rf := read(); l != '╰' || r != '╰' || lf == rf {
		t.Fatal("focus should frame one pane and dim the other")
	}
	for x, want := range map[int]rune{0: '╭', 59: '╮', 60: '╭', 119: '╮'} {
		r, _, style, _ := screen.GetContent(x, 0)
		color, _, _ := style.Decompose()
		if r != want || color != inkColor(readyBlue) {
			t.Fatalf("expected an equally sized blue Ready frame at column %d", x)
		}
	}
	for x, want := range map[int]rune{59: '╮', 60: '╭'} {
		if r, _, _, _ := screen.GetContent(x, workspaceTop); r != want {
			t.Fatalf("pane borders should align with the adjacent tab borders at column %d, got %q", x, r)
		}
	}
	for _, y := range []int{workspaceTop + 1, workspaceTop + 3} {
		if r, _, _, _ := screen.GetContent(70, y); r != ' ' {
			t.Fatalf("unselected title should have no horizontal border, got %q", r)
		}
	}
	_ = v.HandleEvent(tcell.NewEventKey(tcell.KeyF8, 0, 0))
	_ = v.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	if l, r, lf, rf := read(); !w.overview || l != '╰' || r != '╰' || lf != rf || len(a.draft) != 0 {
		t.Fatal("overview should show both panes at full intensity without routing input")
	}
	_ = v.HandleEvent(tcell.NewEventKey(tcell.KeyF8, 0, 0))
	if !w.sidebar || w.overview || w.active != 0 {
		t.Fatal("the second F8 should open the main pane layout with the original session")
	}
	_ = v.HandleEvent(tcell.NewEventKey(tcell.KeyF8, 0, 0))
	_ = v.HandleEvent(tcell.NewEventKey(tcell.KeyF5, 0, 0))
	if l, r, lf, rf := read(); w.overview || w.sidebar || l != '╰' || r != '╰' || lf == rf {
		t.Fatal("switching should focus the next pane")
	}
}

func TestMainPaneLayoutStacksOtherSessionsAndCyclesFocus(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width, height = 120, 35
	screen.SetSize(width, height)
	w := &workspace{
		tabs: []*chat{
			{project: "one", ready: true},
			{project: "two", ready: true},
			{project: "three", ready: true},
			{project: "four", ready: true},
			{project: "five", ready: true},
		},
		split: true, sidebar: true, motionOff: true,
	}
	v := &workspaceView{workspace: w, screen: screen}
	defer v.stopFrame()
	area := paneBounds{y: workspaceTop, width: width, height: height - workspaceTop - 1}
	boxes, start := w.layout(w.active).boxes(area)
	if start != 0 || boxes[0] != (paneBounds{x: 30, y: workspaceTop, width: 90, height: area.height}) {
		t.Fatalf("unexpected main pane bounds: %v", boxes[0])
	}
	y := workspaceTop
	for _, b := range boxes[1:] {
		if b.x != 0 || b.width != 30 || b.height != area.height/4 && b.height != (area.height+3)/4 || b.y != y {
			t.Fatalf("side windows should evenly divide the left column, got %v", boxes[1:])
		}
		y += b.height
	}
	if y != workspaceTop+area.height {
		t.Fatal("the sidebar should fill the workspace height")
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := screen.GetContent(3, boxes[1].y+1); r != 't' {
		t.Fatalf("the small pane should show its project name, got %q", r)
	}
	for _, step := range []struct {
		key    tcell.Key
		active int
	}{{tcell.KeyUp, 4}, {tcell.KeyDown, 0}, {tcell.KeyLeft, 4}, {tcell.KeyRight, 0}, {tcell.KeyRight, 1}} {
		if err := v.HandleEvent(tcell.NewEventKey(step.key, 0, tcell.ModCtrl)); err != nil {
			t.Fatal(err)
		}
		if !w.sidebar || w.active != step.active {
			t.Fatalf("switch should keep the layout and focus %d, got %d", step.active, w.active)
		}
	}
	if saved := w.snapshot(); !saved.Sidebar || saved.Focused != 1 {
		t.Fatalf("the snapshot should preserve layout and focus, got %+v", saved)
	}
}

func TestOpenSessionsReusesTabsAndFocusesFirstSelection(t *testing.T) {
	first := &chat{project: "front", home: "codex", threadID: "one"}
	second := &chat{project: "back", home: "codex", threadID: "two"}
	w := &workspace{tabs: []*chat{first, second}, overview: true}
	w.openSessions(core.SourceCodex, "codex", []core.Session{{ID: "two"}, {ID: "one"}, {ID: "two"}})
	if len(w.tabs) != 2 || w.tabs[0] != first || w.tabs[1] != second || w.active != 1 || !w.split || w.overview {
		t.Fatal("batch open should reuse tabs, focus the first selected session and open split view")
	}
}

func TestThemePreviewUsesFanAndCancelsWithoutSaving(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(112, 26)
	v := &workspaceView{workspace: &workspace{tabs: []*chat{{project: "a"}, {project: "b"}}, active: 1, split: true, motionOff: true}}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	configured := core.GetConfig().GetDisplay().WorkspaceTheme
	original := currentTheme
	key := func(k tcell.Key) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(k, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	key(tcell.KeyF1)
	key(tcell.KeyEnter)
	key(tcell.KeyDown)
	if v.menu.kind != menuTheme || len(v.fanTrail) != 1 || currentTheme == original || core.GetConfig().GetDisplay().WorkspaceTheme != configured {
		t.Fatal("theme should only preview within the same menu until Enter")
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	cells, _, _ := screen.GetContents()
	var joined strings.Builder
	for _, cell := range cells {
		joined.WriteString(string(cell.Runes))
	}
	if !strings.Contains(joined.String(), "Theme") || !strings.Contains(joined.String(), themeName(currentTheme)) {
		t.Fatal("parent and child options did not render together")
	}
	key(tcell.KeyRight)
	if v.menu.kind != menuTheme {
		t.Fatal("only Enter should confirm a theme")
	}
	key(tcell.KeyEscape)
	if v.menu.kind != menuRoot || currentTheme != original || core.GetConfig().GetDisplay().WorkspaceTheme != configured {
		t.Fatal("return should restore the original theme without saving")
	}
}

func TestPaneMotionReflowsBeforeOpeningAndAfterClosing(t *testing.T) {
	a := &chat{project: "first"}
	b := &chat{project: "second"}
	w := &workspace{tabs: []*chat{a}, split: true}
	v := &workspaceView{workspace: w}
	area := paneBounds{width: 124, height: 28, y: 3}
	w.rememberLayout()
	w.tabs = append(w.tabs, b)
	w.active = 1
	v.startPaneMotion()
	v.motion.started = time.Now().Add(-paneReflow / 2)
	frames, _ := v.paneFrames(area, w.active)
	if len(frames) != 1 || frames[0].chat != a || frames[0].bounds.width >= area.width || frames[0].bounds.width <= 61 {
		t.Fatalf("existing pane should shrink first: %+v", frames)
	}
	v.motion.started = time.Now().Add(-paneReflow - paneReveal/2)
	frames, _ = v.paneFrames(area, w.active)
	if len(frames) != 2 || frames[0].reveal || !frames[1].reveal || frames[1].openness <= 0 || frames[1].openness >= 1 {
		t.Fatalf("only the added pane should open: %+v", frames)
	}
	v.closeSelectedWindow(1)
	v.startPaneMotion()
	v.motion.started = time.Now().Add(-paneReveal / 2)
	frames, _ = v.paneFrames(area, w.active)
	if len(w.tabs) != 1 || len(frames) != 2 || frames[0].reveal || !frames[1].reveal || !b.closed {
		t.Fatalf("the closing pane should collapse before reflow: %+v", frames)
	}
	v.motion.started = time.Now().Add(-paneReveal - paneReflow/2)
	frames, _ = v.paneFrames(area, w.active)
	if len(frames) != 1 || frames[0].bounds.width <= 61 || frames[0].bounds.width >= area.width {
		t.Fatalf("the surviving pane should expand after closing: %+v", frames)
	}
}

func TestWindowFanUsesFocusedPaneAndScheduledFrames(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(124, 30)
	for screen.HasPendingEvent() {
		screen.PollEvent()
	}
	w := &workspace{tabs: []*chat{{project: "first"}, {project: "second"}}, active: 1, split: true}
	v := &workspaceView{workspace: w}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	_ = v.HandleEvent(tcell.NewEventKey(tcell.KeyF1, 0, 0))
	area := v.fanArea(124, 30)
	if v.menu.kind != menuRoot || area.X < 60 || area.X+area.Width > 124 {
		t.Fatalf("F1 is anchored to the wrong pane: %+v", area)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if v.frameTimer == nil {
		t.Fatal("opening F1 did not schedule a redraw")
	}
	deadline := time.Now().Add(time.Second)
	for !screen.HasPendingEvent() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !screen.HasPendingEvent() {
		t.Fatal("the animation timer did not post a redraw event")
	}
	if _, ok := screen.PollEvent().(*tcell.EventInterrupt); !ok {
		t.Fatal("expected a redraw interrupt")
	}
	v.menu.openedAt = time.Now().Add(-400 * time.Millisecond)
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	y := area.Y + area.Height/2
	if got, _, _, _ := screen.GetContent(area.X+7, y); got != '─' {
		t.Fatalf("no connector at the right pane: %q", got)
	}
	if got, _, _, _ := screen.GetContent(7, y); got == '─' {
		t.Fatal("F1 should not draw a second connector from the screen edge")
	}
}

func TestWorkspaceShowsToolSummariesAndDetailsOnlyInTheFocusedWindow(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(124, 30)
	left := &chat{project: "first", ready: true}
	right := &chat{project: "second", ready: true, items: []item{
		{Type: "commandExecution", Command: "go test ./...", Output: "tool output visible here"},
		{Type: "agentMessage", Text: strings.Repeat("A newer response line\n", 40)},
	}}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{left, right}, active: 1, split: true, motionOff: true}}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	key := func(code tcell.Key) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(code, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	render := func() string {
		t.Helper()
		if err := v.Render(); err != nil {
			t.Fatal(err)
		}
		cells, _, _ := screen.GetContents()
		var output strings.Builder
		for _, cell := range cells {
			output.WriteString(string(cell.Runes))
		}
		return output.String()
	}
	const command = "go test ./..."
	const result = "tool output visible here"
	key(tcell.KeyF2)
	if right.showToolCalls || right.showTools || strings.Contains(render(), command) {
		t.Fatal("tool summaries should remain hidden until enabled in F1")
	}
	openDetails := func() {
		t.Helper()
		v.openMenu(menuRoot, rootChatAppearance)
		key(tcell.KeyEnter)
		v.menu.list.Selected = len(chatSettings)
		key(tcell.KeyEnter)
	}
	openDetails()
	key(tcell.KeyPgDn)
	key(tcell.KeyEnter)
	key(tcell.KeyF1) // Inspect the transcript after dismissing the cascading menu.
	if output := render(); left.showToolCalls || !right.showToolCalls || right.showTools ||
		!strings.Contains(output, command) || strings.Contains(output, result) {
		t.Fatal("F1 should show just the focused pane's tool summaries")
	}
	key(tcell.KeyF2)
	if output := render(); left.showTools || !right.showTools || right.scroll == 0 || !strings.Contains(output, result) {
		t.Fatal("F2 did not show the earlier output in the focused pane")
	}
	key(tcell.KeyF2)
	if output := render(); !right.showToolCalls || right.showTools || right.scroll == 0 || !strings.Contains(output, command) || strings.Contains(output, result) {
		t.Fatal("F2 should collapse details and keep the same command visible")
	}
	right.scroll = 0
	render()
	key(tcell.KeyF2)
	if output := render(); right.scroll != 0 || strings.Contains(output, command) {
		t.Fatal("expanding at the bottom should keep the newest message visible")
	}

	openDetails()
	key(tcell.KeyPgUp)
	key(tcell.KeyEnter)
	if right.showToolCalls || right.showTools || strings.Contains(render(), command) {
		t.Fatal("turning Show details off should hide tool entries")
	}
}

func TestWorkspaceMotionSettlesAndCanBeDisabled(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(80, 26)
	c := &chat{project: "frontend", ready: true}
	w := &workspace{tabs: []*chat{c}}
	v := &workspaceView{workspace: w}
	if err := v.Init(screen); err != nil {
		t.Fatal(err)
	}
	defer v.Cleanup()
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: 80, height: 22, y: workspaceTop}, focused: true}
	c.screen = pane
	pane.statusFrameAt = time.Now()
	pane.focusElapsed = focusSweep.Duration
	c.renderStatusLine(80)
	_, _, settled, _ := pane.GetContent(40, 0)
	pane.focusElapsed = focusSweep.Duration / 2
	c.renderStatusLine(80)
	_, _, moving, _ := pane.GetContent(40, 0)
	c.screen = nil
	if moving == settled {
		t.Fatal("the active rule should brighten as the band passes")
	}
	v.scheduleFrame(0)
	if v.frameTimer == nil {
		t.Fatal("an active sweep should schedule a frame")
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'm', tcell.ModAlt)); err != nil {
		t.Fatal(err)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	_, _, disabled, _ := pane.GetContent(40, 0)
	if disabled != settled || v.frameTimer == nil || v.elapsed() != time.Duration(0) || len(c.draft) != 0 {
		t.Fatal("Alt+M should settle the sweep, keep the clock scheduled, and leave draft input alone")
	}
}

func TestWorkspaceChromeReservesSpaceForVersionAndClock(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width = 36
	screen.SetSize(width, 20)
	version := "2026-12-01 13:45"
	v := &workspaceView{screen: screen, versionLabel: version}
	v.renderWorkspaceHeader(width, "Agent Workspace", "1 running · 2 waiting", "1 run · 2 wait")
	v.renderWorkspaceFooter(width, 19, strings.Repeat("A", width), time.Date(2026, 12, 1, 14, 5, 9, 0, time.Local))
	check := func(y int, want string) {
		t.Helper()
		var row strings.Builder
		for x := range width {
			r, _, _, _ := screen.GetContent(x, y)
			row.WriteRune(r)
		}
		if !strings.HasSuffix(row.String(), want+"  ") {
			t.Errorf("row %d should end in %q, got %q", y, want, row.String())
		}
	}
	check(0, version)
	check(19, "14:05:09")
	screen.SetSize(120, 20)
	v.versionLabel = "v2.5.1"
	for _, tc := range []struct {
		counts workspaceCounts
		want   string
	}{
		{workspaceCounts{2, 1}, "● 2 running  ! 1 waiting  │  v2.5.1  · 14:05:09"},
		{workspaceCounts{}, "v2.5.1  · 14:05:09"},
	} {
		v.renderWorkspaceFooter(120, 19, "", time.Date(2026, 12, 1, 14, 5, 9, 0, time.Local), tc.counts)
		var row strings.Builder
		for x := range 120 {
			r, _, _, _ := screen.GetContent(x, 19)
			row.WriteRune(r)
		}
		if strings.TrimSpace(row.String()) != tc.want {
			t.Errorf("unexpected footer %q", row.String())
		}
	}
}

func TestF9ContinuesInterruptedTurnWithoutSendingDraft(t *testing.T) {
	var sent bytes.Buffer
	c := &chat{ready: true, threadID: "thread",
		draft: []rune("commit and push"), requests: map[string]string{},
		server: &appServer{writer: json.NewEncoder(&sent)}}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}}
	pressF9 := func() {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyF9, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl)); err != nil {
		t.Fatal(err)
	}
	c.receive(rpcMessage{Method: "turn/started", Params: json.RawMessage(`{"threadId":"thread","turn":{"id":"turn"}}`)})
	c.draft, c.cursor = []rune("unsent draft"), 4
	sent.Reset()
	pressF9()
	if !strings.Contains(sent.String(), `"method":"turn/interrupt"`) {
		t.Fatalf("expected F9 to interrupt the active turn: %s", &sent)
	}
	c.receive(rpcMessage{Method: "turn/completed", Params: json.RawMessage(`{"threadId":"thread","turn":{"id":"turn","status":"interrupted"}}`)})
	if !c.canContinue() {
		t.Fatal("interrupted pane should offer continuation")
	}
	sent.Reset()
	pressF9()
	if !strings.Contains(sent.String(), `"method":"turn/start"`) ||
		!strings.Contains(sent.String(), `"threadId":"thread"`) || !strings.Contains(sent.String(), "commit and push") || !c.working ||
		strings.Contains(sent.String(), "unsent draft") || string(c.draft) != "commit and push\n\nunsent draft" || c.cursor != len(c.draft) {
		t.Fatalf("F9 should continue in the same thread while preserving draft and cursor: %s", &sent)
	}
}

func TestOpenSessionIDsAreScopedToAgentAndHome(t *testing.T) {
	w := &workspace{tabs: []*chat{
		{kind: core.SourceClaude, home: "my-home", sessionID: "resumed", threadID: "connected"},
		{kind: core.SourceClaude, home: "my-home", threadID: "fresh"},
		{kind: core.SourceClaude, home: "my-home", sessionID: "closed", closed: true},
		{kind: core.SourceClaude, home: "other-home", sessionID: "other-home"},
		{kind: core.SourceCodex, home: "my-home", sessionID: "other-agent"},
	}}
	got := w.openSessionIDs(core.SourceClaude, "my-home")
	if len(got) != 3 || !got["resumed"] || !got["connected"] || !got["fresh"] {
		t.Fatalf("unexpected open session markers: %v", got)
	}
}

func TestOpenSessionTargetsKeepsAgentAndHomeDistinct(t *testing.T) {
	const id = "same-id"
	primary := &chat{kind: core.SourceCodex, sessionID: id, home: "primary"}
	alternate := &chat{kind: core.SourceCodex, sessionID: id, home: "alternate"}
	claude := &chat{kind: core.SourceClaude, sessionID: id, home: "primary"}
	w := &workspace{tabs: []*chat{primary, alternate, claude}}
	w.openSessionTargets([]SessionTarget{
		{Source: core.NewClaudeDir("primary"), Session: core.Session{ID: id}},
		{Source: core.NewCodexDir("alternate"), Session: core.Session{ID: id}},
	})
	if len(w.tabs) != 3 || w.active != 2 || !w.split {
		t.Fatal("mixed-agent batch should focus its first existing pane and show the split")
	}
	w.openSessionTargets([]SessionTarget{
		{Source: core.NewCodexDir("alternate"), Session: core.Session{ID: id}},
	})
	if len(w.tabs) != 3 || w.active != 1 {
		t.Fatal("resuming a matching session should focus the pane with the correct home")
	}
}

func TestNativeAgentTargetUsesCurrentSessionAndOwnHome(t *testing.T) {
	c := &chat{kind: core.SourceClaude, home: "custom-home", project: "project", sessionID: "saved-id", threadID: "current-id", used: true}
	target, ok := c.nativeAgentTarget()
	if !ok || target.kind != core.SourceClaude || target.home != "custom-home" || target.project != "project" || target.sessionID != "current-id" {
		t.Fatalf("unexpected native launch target: %+v", target)
	}
	c.used = false
	if target, ok := c.nativeAgentTarget(); !ok || target.sessionID != "saved-id" {
		t.Fatalf("a saved session should retain its ID: %+v", target)
	}
	c.sessionID = ""
	if target, ok := c.nativeAgentTarget(); !ok || target.sessionID != "" {
		t.Fatalf("an unused window should launch a new session: %+v", target)
	}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}, fanPane: 0}
	if row := v.rootMenuRows()[rootOpenNative]; row.disabled {
		t.Fatal("the focused idle pane should expose the native launcher")
	}
	c.working = true
	if row := v.rootMenuRows()[rootOpenNative]; !row.disabled {
		t.Fatal("an active turn should disable the native launcher")
	}
}

func TestHandOffToNativeClosesOnlyAfterSuccessfulLaunch(t *testing.T) {
	current := &chat{kind: core.SourceCodex, home: "custom-home", project: "project", threadID: "existing-thread", used: true, draft: []rune("draft")}
	other := &chat{project: "another-project"}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{current, other}}}
	v.openMenu(menuRoot, rootOpenNative)
	v.handOffToNative(0, func(source core.Source, project, id string) error {
		if current.closed || source.Dir() != "custom-home" || project != "project" || id != "existing-thread" {
			t.Fatal("the native launcher must receive the current pane's session before it closes")
		}
		return errors.New("launch failed")
	})
	if current.closed || len(v.workspace.tabs) != 2 || v.menu.notice == "" || string(current.draft) != "draft" {
		t.Fatal("a failed launch should leave the pane, its draft, and the menu available")
	}
	v.handOffToNative(0, func(core.Source, string, string) error { return nil })
	if !current.closed || len(v.workspace.tabs) != 1 || v.workspace.tabs[0] != other {
		t.Fatal("successful handoff should close only the target pane")
	}
}
