package codexchat

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	visual "github.com/will-to-meaning/terminal_visuals"
)

func TestBottomPaneMenuUsesItsConnectorForNavigation(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 38)
	v := &workspaceView{screen: screen, workspace: &workspace{
		tabs: []*chat{{}, {}, {}}, active: 2, split: true, motionOff: true,
	}}
	press := func(key tcell.Key) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(key, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	press(tcell.KeyF1)
	_, rows := v.menuRows()
	if v.menuDirection(rows) != visual.FanDown {
		t.Fatal("the bottom pane should open down from the shared edge")
	}
	press(tcell.KeyRight)
	if v.menu.list.Selected != rootModel {
		t.Fatal("right should select the next item on a vertical connector")
	}
	press(tcell.KeyDown)
	if v.menu.kind != menuModelScope {
		t.Fatal("down should enter the model submenu")
	}
	_, rows = v.menuRows()
	back := map[visual.FanDirection]tcell.Key{
		visual.FanDown: tcell.KeyUp, visual.FanUp: tcell.KeyDown,
		visual.FanRight: tcell.KeyLeft, visual.FanLeft: tcell.KeyRight,
	}
	press(back[v.menuDirection(rows)])
	if v.menu.kind != menuRoot || v.menu.list.Selected != rootModel {
		t.Fatal("following the submenu connector back should restore the parent selection")
	}
	press(tcell.KeyUp)
	if v.menu.kind != menuNone {
		t.Fatal("up should close the downward-opening root menu")
	}
}
