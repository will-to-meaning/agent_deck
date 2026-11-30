package codexchat

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestCtrlHintOverWideTextInNarrowPane(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(124, 32)
	area := paneBounds{width: 124, height: 24}
	v := workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{{}, {}, {}}, active: 2, split: true}}
	panes, start := arrangePanes(area, 3, 2, true)
	b := panes[2-start]
	x, y := b.x+b.width/2, b.y+(b.height-7)/2+2
	for _, elapsed := range []time.Duration{ctrlHintFade / 2, 2 * ctrlHintFade} {
		for row := y - 3; row < y; row++ {
			screen.SetContent(x-1, row, '界', nil, tcell.StyleDefault)
		}
		v.ctrlHintSince = time.Now().Add(-elapsed)
		v.drawCtrlHint(area)
		screen.Show()
		cells, width, _ := screen.GetContents()
		for row := y - 3; row < y; row++ {
			cell := cells[row*width+x]
			if len(cell.Runes) == 0 || cell.Runes[0] != '⌃' {
				t.Fatalf("missing up arrow at row %d during %s", row, elapsed)
			}
		}
	}
}
