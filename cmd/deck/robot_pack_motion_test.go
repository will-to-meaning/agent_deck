package main

import (
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"image"
	"testing"
)

type packFrame map[image.Point]string

func (f packFrame) SetContent(x, y int, r rune, _ []rune, s tcell.Style) {
	f[image.Pt(x, y)] = fmt.Sprint(r, s)
}
func TestCharacterMotionSamples(t *testing.T) {
	designs := robot.Selection{}.Designs()
	if len(designs) != 30 {
		t.Fatalf("expected all 30 built-in designs, got %d", len(designs))
	}
	for _, d := range designs {
		id := d.ID
		if !d.Entrance.Available() || !d.Exit.Available() {
			t.Fatalf("%s lacks a motion", id)
		}
		for _, enter := range []bool{true, false} {
			frames := map[string]bool{}
			for i := 1; i <= 16; i++ {
				f := packFrame{}
				clip := image.Rect(1, 1, 62, 24)
				drawPackMotion(f, clip, clip, image.Rect(22, 10, 36, 15), d, float64(i)/17, enter, false, tcell.ColorDefault)
				for p := range f {
					if !p.In(clip) {
						t.Fatal(id, p)
					}
				}
				if len(f) > 0 {
					frames[fmt.Sprint(f)] = true
				}
			}
			if len(frames) < 5 {
				t.Fatal(id, enter, len(frames))
			}
		}
	}
}
