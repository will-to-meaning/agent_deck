package codexchat

import (
	"reflect"
	"testing"

	"github.com/gdamore/tcell/v2"
	visual "github.com/will-to-meaning/terminal_visuals"
)

func TestFanMouseTargetsVisibleLevelsAndTitleOrigin(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(160, 42)
	c := &chat{ready: true, model: "gpt-6.3-astra"}
	w := &workspace{tabs: []*chat{c}, motionOff: true}
	v := &workspaceView{workspace: w, screen: screen}
	defer v.Cleanup()
	render := func() {
		t.Helper()
		if err := v.Render(); err != nil {
			t.Fatal(err)
		}
		if !v.visualizationMouse {
			t.Fatal("mouse disabled")
		}
	}
	click := func(depth, index int) {
		t.Helper()
		render()
		for _, h := range v.fanHits {
			if h.depth == depth && h.index == index {
				clickWorkspace(t, v, h.x+h.width-1, h.y)
				return
			}
		}
		t.Fatalf("missing level %d option %d", depth, index)
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyF1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	click(0, rootModel)
	click(1, 0)
	if v.menu.kind != menuModel {
		t.Fatal("mouse did not open model choices")
	}
	click(0, rootTheme)
	if v.menu.kind != menuTheme {
		t.Fatal("parent not clickable")
	}
	render()
	clickWorkspace(t, v, 157, 1)
	if v.menu.kind != menuNone || c.closed {
		t.Fatal("outside click should only dismiss")
	}
	for _, action := range []string{"mode", "model"} {
		render()
		var hit titleHit
		for _, h := range v.titleHits {
			if h.action == action {
				hit = h
				break
			}
		}
		if hit.width == 0 {
			t.Fatal(action)
		}
		x := hit.x + hit.width/2
		clickWorkspace(t, v, x, hit.y)
		render()
		_, rows := v.menuRows()
		layout := v.fanLayouts(160, 42, rows, v.menu.list.Selected, false)[0].layout
		if len(layout.Connector) == 0 || layout.Connector[0].X != x || layout.Connector[0].Y != hit.y+1 {
			t.Fatalf("%s connector %v", action, layout.Connector)
		}
		want := visual.FanRight
		if action == "mode" {
			want = visual.FanLeft
		}
		if layout.Direction != want || layout.Connector[1].Glyph != '│' || layout.Anchor.Y <= hit.y+2 {
			t.Fatalf("wrong turn for %s: %v", action, layout.Connector)
		}
		before := v.menu.list.Selected
		if err := v.HandleEvent(tcell.NewEventMouse(x, hit.y, tcell.WheelDown, 0)); err != nil {
			t.Fatal(err)
		}
		if !v.menu.flashAt.IsZero() || before == v.menu.list.Selected {
			t.Fatal("wheel should change only the option")
		}
		clickWorkspace(t, v, 0, 0)
		if v.menu.kind != menuNone {
			t.Fatal("title menu stayed open")
		}
	}
}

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

func TestNestedFanColumnsKeepLabelsAndConnectorsSeparate(t *testing.T) {
	for _, width := range []int{32, 80, 160} {
		for _, direction := range []visual.FanDirection{visual.FanLeft, visual.FanRight} {
			levels := []fanLevel{
				{rows: []menuRow{{label: "Long unselected root option"}, {label: "聊天表现"}}, layout: visual.FanLayout{Direction: direction}},
				{rows: []menuRow{{label: "气泡宽度"}, {label: "Another long option"}}},
				{rows: []menuRow{{label: "50%"}, {label: "100%"}}},
			}
			rootX := 1
			if direction == visual.FanLeft {
				rootX = width - 9
			}
			root := &levels[0].layout
			for j := range levels[0].rows {
				root.Options = append(root.Options, visual.FanOption{FanPosition: visual.FanPosition{Index: j, X: rootX, Y: j + 2}, Width: 8})
			}
			root.Anchor = visual.FanRect{X: rootX, Y: 3, Width: 8, Height: 1}
			before := *root
			layoutFanColumns(visual.FanRect{Width: width, Height: 12}, levels, []int{1, 0, 1})
			if !reflect.DeepEqual(before, levels[0].layout) {
				t.Fatal("opening a child moved the root menu")
			}
			seen := map[visual.FanPoint]bool{}
			for _, level := range levels {
				if len(level.layout.Options) != len(level.rows) {
					t.Fatal("lost parent menu options")
				}
				for _, opt := range level.layout.Options {
					for x := opt.X; x < opt.X+opt.Width; x++ {
						point := visual.FanPoint{X: x, Y: opt.Y}
						if seen[point] || x < 0 || x >= width {
							t.Fatalf("overlapping or clipped menu at %v", point)
						}
						seen[point] = true
					}
				}
			}
			for _, level := range levels[1:] {
				if len(level.layout.Connector) == 0 {
					t.Fatal("missing submenu connector")
				}
				for _, cell := range level.layout.Connector {
					if seen[cell.FanPoint] {
						t.Fatalf("connector crosses label at %v", cell)
					}
				}
			}
		}
	}
}
