package projects

import (
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"strings"
	"testing"
)

func TestProjectDrawerKeepsStatisticsAndScrollsAtItsOwnLimit(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(110, 40)
	src := core.NewCodexDir(t.TempDir())
	v := newProjectsView(src)
	v.screen = s
	v.width, v.height = s.Size()
	v.projects = []core.Project{{Path: "one", SessionCount: 7}, {Path: "two", SessionCount: 7}}
	if core.DefaultConfig().Display.DrawerSessions != 5 {
		t.Fatal("default drawer size")
	}
	n := core.GetConfig().GetDisplay().DrawerSessions
	for _, p := range v.projects {
		key := string(src.Kind()) + "\x00" + src.Dir() + "\x00" + p.Path
		d := &sessionDrawer{open: true}
		for i := 0; i < n+2; i++ {
			d.list = append(d.list, core.Session{ID: fmt.Sprint(i), FirstPrompt: "head" + strings.Repeat("中", 50) + "tail", Model: "model-x"})
		}
		v.drawers[key] = d
	}
	v.selectedIdx = 0
	v.child = n - 1
	v.Render()
	if v.drawer(0).offset != 0 {
		t.Fatal("drawer scrolled before reaching its last row")
	}
	down := tcell.NewEventKey(tcell.KeyDown, 0, 0)
	v.treeKey(down)
	v.Render()
	if v.drawer(0).offset != 1 || v.drawer(1).offset != 0 {
		t.Fatal("drawer offsets must be independent")
	}
	v.treeKey(down)
	v.Render()
	v.treeKey(down)
	if v.selectedIdx != 1 || v.child != -1 {
		t.Fatal("next project should follow the last session")
	}
	v.Render()
	var b strings.Builder
	for y := 0; y < 40; y++ {
		for x := 0; x < 110; x++ {
			r, _, _, width := s.GetContent(x, y)
			b.WriteRune(r)
			if width == 2 {
				x++
			}
		}
		b.WriteRune('\n')
	}
	for _, want := range []string{"one", "two", "model-x", "head", "…", "tail", "├─", "└─"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q", want)
		}
	}
}
