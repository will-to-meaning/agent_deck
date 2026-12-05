package robot

import (
	"image"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestAllRobotsHaveSymmetricBlinkFrames(t *testing.T) {
	if len(catalog) != 30 {
		t.Fatalf("catalog has %d robots", len(catalog))
	}
	for _, d := range catalog {
		if !d.Valid() {
			t.Fatalf("invalid robot %s", d.ID)
		}
		for _, frame := range [][]string{d.Open, d.Closed} {
			for _, row := range frame {
				for x := 0; x < Width/2; x++ {
					if row[x] != row[Width-1-x] {
						t.Fatalf("%s is asymmetric", d.ID)
					}
				}
			}
		}
		for _, x := range []int{4, 9} {
			if d.Open[4][x] != 'E' || d.Open[5][x] != 'E' || d.Closed[4][x] != 'B' || d.Closed[5][x] != 'R' {
				t.Fatalf("%s loses a blink pixel", d.ID)
			}
			if c := d.Cells(Width, Height/2, true, tcell.ColorBlack)[2*Width+x]; c.Glyph != '─' {
				t.Fatalf("%s closed eye must render as a horizontal line", d.ID)
			}
		}
	}
}

func TestBlinkAndMenuPlacement(t *testing.T) {
	var b Blink
	first := time.Now()
	if b.Advance(first, true) || b.Next().Sub(first) < 2*time.Second {
		t.Fatal("robot should start open")
	}
	if !b.Advance(b.Next(), true) {
		t.Fatal("robot did not blink at its deadline")
	}
	if b.Advance(b.Next(), true) {
		t.Fatal("robot did not reopen its eyes")
	}
	if b.Advance(b.Next(), false) || !b.Next().IsZero() {
		t.Fatal("disabled motion should stop blink updates")
	}
	area := image.Rect(0, 0, 80, 24)
	menu := image.Rect(48, 6, 80, 16)
	at := Beside(area, menu)
	if at.Empty() || !at.In(area) || at.Overlaps(menu) {
		t.Fatalf("invalid menu placement: %v", at)
	}
}
