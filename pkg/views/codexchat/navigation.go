package codexchat

import (
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	ctrlPollInterval = 50 * time.Millisecond
	ctrlHintDelay    = time.Second
	ctrlHintFade     = 320 * time.Millisecond
	ctrlHintStagger  = 150 * time.Millisecond
)

type ctrlHoldEvent struct {
	since       time.Time
	watch       chan struct{}
	down, ready bool
}

func (v *workspaceView) startCtrlWatch() {
	if !watchCtrl {
		return
	}
	stop := make(chan struct{})
	v.stopCtrlWatch = stop
	screen := v.screen
	go func() {
		ticker := time.NewTicker(ctrlPollInterval)
		defer ticker.Stop()
		var since time.Time
		var previous ctrlHoldEvent
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				down := nativeCtrlDown()
				if !down {
					since = time.Time{}
				} else if since.IsZero() {
					since = now
				}
				event := ctrlHoldEvent{since, stop, down, down && now.Sub(since) >= ctrlHintDelay}
				if event.down != previous.down || event.ready != previous.ready {
					if screen.PostEvent(tcell.NewEventInterrupt(event)) == nil {
						previous = event
					}
				}
			}
		}
	}()
}

func isArrow(key tcell.Key) bool {
	return key == tcell.KeyLeft || key == tcell.KeyRight || key == tcell.KeyUp || key == tcell.KeyDown
}

func (v *workspaceView) moveDirectional(key tcell.Key) {
	w := v.workspace
	if w.sidebar {
		w.active = sidebarTarget(w.active, len(w.tabs), key)
		v.focusSince = time.Now()
		return
	}
	width, height := v.screen.Size()
	panes, start := arrangePanes(paneBounds{width: width, height: height - workspaceTop - 1}, len(w.tabs), w.active, w.split)
	target := directionTarget(panes, start, w.active, len(w.tabs), key)
	w.active, w.overview = target, false
	v.focusSince = time.Now()
}

func sidebarTarget(active, count int, key tcell.Key) int {
	switch key {
	case tcell.KeyUp, tcell.KeyLeft:
		return (active + count - 1) % count
	case tcell.KeyDown, tcell.KeyRight:
		return (active + 1) % count
	default:
		return active
	}
}

func directionTarget(panes []paneBounds, start, active, count int, key tcell.Key) int {
	p := panes[active-start]
	best := active
	bestScore := int(^uint(0) >> 1)
	for i, q := range panes {
		dx, dy := 2*(q.x-p.x)+q.width-p.width, 2*(q.y-p.y)+q.height-p.height
		horizontal := key == tcell.KeyLeft || key == tcell.KeyRight
		if horizontal && (dy != 0 || (key == tcell.KeyRight && dx <= 0) || (key == tcell.KeyLeft && dx >= 0)) {
			continue
		}
		if !horizontal && ((key == tcell.KeyDown && dy <= 0) || (key == tcell.KeyUp && dy >= 0)) {
			continue
		}
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		score := dy*(1+p.width*count*2) + dx
		if score < bestScore {
			best, bestScore = start+i, score
		}
	}
	if best == active {
		if key == tcell.KeyRight && active == start+len(panes)-1 && active+1 < count {
			return active + 1
		}
		if key == tcell.KeyLeft && active == start && active > 0 {
			return active - 1
		}
	}
	return best
}

func (v *workspaceView) drawCtrlHint(area paneBounds) {
	w := v.workspace
	panes, start := w.layout(w.active).boxes(area)
	b := panes[w.active-start]
	label := local("Arrow keys select a window", "用方向键选择窗口")
	if w.sidebar {
		label = local("Arrow keys switch main pane", "用方向键切换主窗格")
	}
	if b.width < 30 {
		label = local("Arrows to switch", "方向键切换")
	}
	labelWidth := textwidth.StringWidth(label)
	// Scale horizontal spacing in terminal cells to the active pane.
	stride := min(3, max(1, b.width/minPaneWidth))
	fieldWidth := max(6*stride+1, labelWidth)
	if b.width < fieldWidth+2 || b.height < 10 {
		return
	}
	cx, cy := b.x+b.width/2, b.y+(b.height-7)/2+2
	elapsed := time.Since(v.ctrlHintSince)
	fade := func(delay time.Duration) float64 {
		if w.motionOff {
			return 1
		}
		t := min(1.0, max(0.0, float64(elapsed-delay)/float64(ctrlHintFade)))
		return t * t * (3 - 2*t)
	}
	progress := fade(0)
	region := visual.FanRect{X: cx - fieldWidth/2 - 1, Y: cy - 3, Width: fieldWidth + 2, Height: 8}
	bounds := visual.FanRect{X: b.x, Y: b.y, Width: b.width, Height: b.height}
	v.shadeRegions(bounds, []visual.FanRect{region}, progress, 3)
	if progress == 1 {
		for y := region.Y; y < region.Y+region.Height; y++ {
			for x := region.X; x < region.X+region.Width; x++ {
				v.clearFanCell(bounds, x, y)
			}
		}
	}
	draw := func(x, y int, glyph string, color visual.RGB) {
		left := x - textwidth.StringWidth(glyph)/2
		if progress < 1 {
			// A glyph on the trailing cell of a CJK character is skipped by the terminal.
			for col := left; col < left+textwidth.StringWidth(glyph); col++ {
				v.clearFanCell(bounds, col, y)
			}
		}
		style := baseStyle.Foreground(inkColor(visual.Mix(ink.Background, color, progress))).Bold(true)
		textwidth.Draw(v.screen, left, y, glyph, style)
	}
	arrowLight := (visual.Sweep{Duration: 850 * time.Millisecond, Radius: 1.3}).Loop(elapsed, 200*time.Millisecond, 3)
	for _, arm := range []struct {
		key    tcell.Key
		dx, dy int
		glyph  string
	}{
		{tcell.KeyUp, 0, -1, "⌃"}, {tcell.KeyDown, 0, 1, "⌄"},
		{tcell.KeyLeft, -stride, 0, "‹"}, {tcell.KeyRight, stride, 0, "›"},
	} {
		var available bool
		if w.sidebar {
			available = sidebarTarget(w.active, len(w.tabs), arm.key) != w.active
		} else {
			available = directionTarget(panes, start, w.active, len(w.tabs), arm.key) != w.active
		}
		for step := 1; step <= 3; step++ {
			color := ink.Muted
			if available {
				color = visual.Mix(ink.Muted, ink.Accent, fade(time.Duration(step)*ctrlHintStagger))
			}
			if available && !w.motionOff {
				intensity := arrowLight.Strength(step - 1)
				color = visual.Mix(visual.Mix(ink.Muted, color, .38), visual.Mix(color, ink.Text, .62), intensity)
			}
			draw(cx+step*arm.dx, cy+step*arm.dy, arm.glyph, color)
		}
	}
	draw(cx, cy, "●", ink.Accent)
	band := (visual.Sweep{Duration: 2100 * time.Millisecond, Radius: 3.5}).Loop(elapsed, 300*time.Millisecond, labelWidth)
	column := 0
	for _, r := range label {
		glyph := string(r)
		width := textwidth.StringWidth(glyph)
		color := ink.Text
		if !w.motionOff {
			color = visual.Mix(ink.Text, ink.Accent, band.Strength(column+width/2))
		}
		draw(cx-labelWidth/2+column+width/2, cy+4, glyph, color)
		column += width
	}
	v.screen.HideCursor()
}
