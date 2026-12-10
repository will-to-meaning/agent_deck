package main

import (
	"errors"
	"image"
	"math"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/ui/transition"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	"github.com/kira-peter/agent_deck/pkg/views/dirpicker"
)

type sessionLauncher struct {
	columnFrom, columnTarget float64
	slideAt                  time.Time
	wires                    []homeWire
	screen                   tcell.Screen
	backdrop                 [][]transition.Cell
	design                   robot.Design
	agents                   []core.SourceKind
	selected                 int
	columns                  []dirpicker.Column
	widths                   []int
	opened, changed          time.Time
	motion                   bool
}

func pickSession(s tcell.Screen, kind core.SourceKind, home string) (core.Source, string, error) {
	l := sessionLauncher{screen: s, backdrop: transition.Capture(s), design: robot.Load().Active(), agents: []core.SourceKind{core.SourceCodex, core.SourceClaude}, opened: time.Now(), motion: codexchat.MotionEnabled()}
	if kind == core.SourceClaude {
		l.selected = 1
	}
	for {
		moving := l.draw(time.Now())
		var timer *time.Timer
		if moving {
			timer = time.AfterFunc(25*time.Millisecond, func() { _ = s.PostEvent(tcell.NewEventInterrupt(nil)) })
		}
		ev := s.PollEvent()
		if timer != nil {
			timer.Stop()
		}
		if ev == nil {
			return nil, "", nil
		}
		key, ok := ev.(*tcell.EventKey)
		if !ok {
			continue
		}
		switch key.Key() {
		case tcell.KeyCtrlC:
			return nil, "", errors.New("quit")
		case tcell.KeyEscape:
			return nil, "", nil
		case tcell.KeyLeft:
			if len(l.columns) == 0 {
				return nil, "", nil
			}
			l.columns = l.columns[:len(l.columns)-1]
			l.widths = l.widths[:len(l.columns)]
			l.changed = time.Time{}
		case tcell.KeyUp, tcell.KeyDown:
			delta := 1
			if key.Key() == tcell.KeyUp {
				delta = -1
			}
			if len(l.columns) == 0 {
				l.selected = (l.selected + delta + len(l.agents)) % len(l.agents)
			} else {
				col := &l.columns[len(l.columns)-1]
				col.Selected = max(0, min(len(col.Entries)-1, col.Selected+delta))
			}
		case tcell.KeyRight, tcell.KeyEnter:
			if len(l.columns) == 0 {
				l.addColumn(dirpicker.RootColumn())
				l.changed = time.Now()
				continue
			}
			col := l.columns[len(l.columns)-1]
			if len(col.Entries) == 0 {
				continue
			}
			e := col.Entries[col.Selected]
			if e.Error != nil {
				continue
			}
			if key.Key() == tcell.KeyRight {
				if e.IsDir {
					l.addColumn(dirpicker.DirectoryColumn(e.FullPath))
					l.changed = time.Now()
				}
				continue
			}
			path := e.FullPath
			if !e.IsDir {
				path = col.Path
			}
			source := core.ConfiguredSource(l.agents[l.selected])
			if source.Kind() == kind && home != "" {
				source = core.SourceAt(kind, home)
			}
			return source, path, nil
		}
	}
}

func launcherPhase(t float64) float64 { t = min(1, max(0, t)); return t * t * (3 - 2*t) }

const directoryGutter = 6

func (l *sessionLauncher) addColumn(col dirpicker.Column) {
	longest := 1
	for _, entry := range col.Entries {
		longest = max(longest, textwidth.StringWidth(entry.Name))
	}
	l.columns = append(l.columns, col)
	l.widths = append(l.widths, min(38, longest+directoryGutter))
}

func directoryLabel(name string, width int) string {
	if textwidth.StringWidth(name) <= width {
		return name
	}
	if width < 1 {
		return ""
	}
	chars := []rune(name)
	end := max(0, len(chars)-3)
	for end < len(chars) && textwidth.StringWidth(string(chars[end:])) > width-1 {
		end++
	}
	tail := string(chars[end:])
	room := width - 1 - textwidth.StringWidth(tail)
	head := 0
	for head < end {
		n := textwidth.StringWidth(string(chars[head]))
		if n > room {
			break
		}
		room -= n
		head++
	}
	return string(chars[:head]) + "…" + tail
}

func launcherColor(c tcell.Color, f float64) tcell.Color {
	if f >= 1 {
		return c
	}
	r, g, b := c.RGB()
	return tcell.NewRGBColor(int32(float64(max(0, r))*f), int32(float64(max(0, g))*f), int32(float64(max(0, b))*f))
}

func (l *sessionLauncher) draw(now time.Time) bool {
	s := l.screen
	w, h := s.Size()
	age := now.Sub(l.opened).Seconds()
	step := now.Sub(l.changed).Seconds()
	if !l.motion {
		age, step = 10, 10
	}
	s.Clear()
	if w < 8 || h < 5 {
		s.Show()
		return false
	}
	rw := min(robot.Width, max(4, w/4), max(4, h/2))
	rh := robot.UniformRows(rw)
	x := max(0, (w-rw-20)/2)
	cy := max(rh/2, h/6)
	y := cy - rh/2
	bloom := launcherPhase((age - .42) / .58)
	if bloom < 1 {
		radius := math.Hypot(float64(max(w-x-rw/2, x+rw/2)), float64(2*max(h-cy, cy))) + 5
		for row, cells := range l.backdrop {
			if row >= h {
				break
			}
			for col := 0; col < min(w, len(cells)); {
				c := cells[col]
				dist := math.Hypot(float64(col-x-rw/2), float64(2*(row-cy)))
				light := min(1, max(0, (dist+4-radius*bloom)/4))
				if light > 0 {
					fg, bg, _ := c.Style.Decompose()
					style := c.Style
					if light < 1 {
						if fg == tcell.ColorDefault {
							fg = tcell.ColorWhite
						}
						style = style.Foreground(launcherColor(fg, light)).Background(launcherColor(bg, light))
					}
					s.SetContent(col, row, c.R, nil, style)
				}
				col += max(1, c.Width)
			}
		}
	}
	glow := launcherPhase(age / .45)
	for i, c := range l.design.Cells(rw, rh, false, tcell.ColorBlack) {
		if c.Glyph != 0 {
			s.SetContent(x+i%rw, y+i/rw, c.Glyph, nil, tcell.StyleDefault.Foreground(launcherColor(c.Foreground, glow)).Background(launcherColor(c.Background, glow)))
		}
	}
	numWires := 0
	wireMoving := false
	sliding := false
	wire := func(points ...image.Point) {
		route := homeRoute(points...)
		if numWires == len(l.wires) {
			l.wires = append(l.wires, homeWire{})
		}
		segment := &l.wires[numWires]
		numWires++
		segment.set(route, now, l.motion && !sliding)
		visible, moving := segment.visible(now)
		wireMoving = wireMoving || moving
		for i, p := range visible {
			s.SetContent(p.X, p.Y, wireGlyph(visible, i), nil, homeWireStyle)
		}
	}
	label := func(x, y, limit int, value string, selected bool) {
		style := tcell.StyleDefault.Foreground(tcell.ColorWhite)
		if selected {
			style = homeWireStyle.Bold(true)
		}
		textwidth.Draw(s, x, y, textwidth.Truncate(value, max(0, limit)), style)
	}
	hand := image.Pt(x+robotRightEdge(l.design, rw, rh), cy)
	gap := min(10, max(4, w/9))
	ax := min(w-3, hand.X+gap)
	branch := hand.X + (ax-hand.X)/2
	reveal := launcherPhase((age - .93) / .28)
	for i, a := range l.agents {
		ay := cy + 2*i
		if i == l.selected && reveal > 0 {
			wire(hand, image.Pt(branch, cy), image.Pt(branch, ay), image.Pt(ax-1, ay))
		}
		if reveal == 1 {
			label(ax, ay, w-ax, a.Label(), i == l.selected)
		}
	}
	if len(l.columns) > 0 && reveal == 1 {
		ay := cy + 2*l.selected
		end := min(w-2, ax+textwidth.StringWidth(l.agents[l.selected].Label()))
		rightEdge := ax
		for _, agent := range l.agents {
			rightEdge = max(rightEdge, ax+textwidth.StringWidth(agent.Label()))
		}
		turn := min(w-1, rightEdge+3)
		fold := min(h-4, max(cy+2*len(l.agents), ay+max(2, gap/2)))
		top := min(h-3, max(h/2, fold+1))
		{
			available := max(1, h-top-2)
			room := max(1, w-4)
			offsets := make([]int, len(l.widths)+1)
			for i, width := range l.widths {
				offsets[i+1] = offsets[i] + min(width, room)
			}
			total := offsets[len(l.widths)]
			start := 0
			for total-offsets[start] > room {
				start++
			}
			target := float64(max(4, (w-(total-offsets[start]))/2) - offsets[start])
			origin := func() float64 {
				return l.columnFrom + (l.columnTarget-l.columnFrom)*launcherPhase(now.Sub(l.slideAt).Seconds()/.34)
			}
			if l.slideAt.IsZero() || !l.motion {
				l.columnFrom, l.columnTarget, l.slideAt = target, target, now
			} else if target != l.columnTarget {
				l.columnFrom, l.columnTarget, l.slideAt = origin(), target, now
			}
			left := int(math.Round(origin()))
			// Commit the final cell position along with the rest of the slide.
			// Otherwise the wires animate that last one-cell change a second time.
			sliding = l.columnFrom != target
			if sliding && now.Sub(l.slideAt) >= 340*time.Millisecond {
				l.columnFrom = target
			}
			wireMoving = wireMoving || l.motion && now.Sub(l.slideAt) < 340*time.Millisecond
			for idx := start; idx < len(l.columns); idx++ {
				col := &l.columns[idx]
				cx := left + offsets[idx]
				nameWidth := max(1, offsets[idx+1]-offsets[idx]-directoryGutter)
				col.ScrollOff = max(0, min(col.ScrollOff, col.Selected))
				col.ScrollOff = max(col.ScrollOff, col.Selected-available+1)
				targetY := top + col.Selected - col.ScrollOff
				if idx == start {
					wire(image.Pt(end, ay), image.Pt(turn, ay), image.Pt(turn, fold), image.Pt(cx-3, fold), image.Pt(cx-3, targetY), image.Pt(cx-1, targetY))
				}
				if idx > start {
					prev := l.columns[idx-1]
					py := top + prev.Selected - prev.ScrollOff
					joint := cx - 3
					prevWidth := max(1, offsets[idx]-offsets[idx-1]-directoryGutter)
					startX := left + offsets[idx-1] + textwidth.StringWidth(directoryLabel(prev.Entries[prev.Selected].Name, prevWidth))
					wire(image.Pt(startX, py), image.Pt(joint, py), image.Pt(joint, targetY), image.Pt(cx-1, targetY))
				}
				for i := col.ScrollOff; i < min(len(col.Entries), col.ScrollOff+available); i++ {
					if l.motion && idx == len(l.columns)-1 && step < wireTime.Seconds() {
						break
					}
					label(cx, top+i-col.ScrollOff, nameWidth, directoryLabel(col.Entries[i].Name, nameWidth), i == col.Selected)
				}
			}
		}
	}
	if reveal == 1 {
		hint := robotText("↑↓ Agent · Enter Select · Esc Back", "↑↓ 选择 Agent · Enter 确认 · Esc 返回")
		if len(l.columns) > 0 {
			hint = robotText("↑↓ Select · ← Parent · → Browse · Enter Start · Esc Cancel", "↑↓ 选择 · ← 上一级 · → 浏览 · Enter 开启 · Esc 取消")
		}
		textwidth.DrawCentered(s, w, h-1, textwidth.Truncate(hint, w), tcell.StyleDefault.Foreground(tcell.ColorGray))
	}
	s.Show()
	l.wires = l.wires[:numWires]
	return age < 1.22 || step < .37 || wireMoving
}
