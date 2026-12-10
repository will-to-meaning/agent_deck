package sessions

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestDrawerScrollThenMoveToNextProject(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(65, 16)
	v := NewSessionsView().(*SessionsView)
	v.screen = screen
	v.width, v.height = screen.Size()
	src := core.NewClaudeDir(t.TempDir())
	for i, path := range []string{"group", "group", "group", "group", "other"} {
		v.sessions = append(v.sessions, historySession{core.Session{ID: fmt.Sprint(i), ProjectPath: path}, src})
	}
	v.rebuildDisplay()
	press := func(key tcell.Key) {
		t.Helper()
		if err := v.handleListEvent(tcell.NewEventKey(key, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	press(tcell.KeyDown)
	press(tcell.KeyEnter)
	clear(v.drawers.transitions)
	for range 3 {
		press(tcell.KeyDown)
	}
	v.drawProjects()
	if pos := v.drawers.offsets["group"]; pos != 0 {
		t.Fatalf("early scroll %d", pos)
	}
	press(tcell.KeyDown)
	v.drawProjects()
	if v.drawers.offsets["group"] != 1 || v.selectedIdx != 3 {
		t.Fatalf("last row not shown: %+v", v.drawers)
	}
	_ = v.handleListEvent(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	press(tcell.KeyDown)
	if !v.drawers.heading || v.selectedIdx != 4 {
		t.Fatal("did not move directly to next project")
	}
	press(tcell.KeyF7)
	if len(v.marked) != 1 {
		t.Fatal("collapse lost selection")
	}
	if got := middleTitle("甲乙一二三四五六丙丁", 9); got != "甲乙…丙丁" {
		t.Fatal(got)
	}
}
