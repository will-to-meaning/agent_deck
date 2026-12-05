package main

import (
	"image"
	"math"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const wireTime = 165 * time.Millisecond

var homeWireStyle = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xf2a175))

type homeWire struct {
	from, to          []image.Point
	fromLength, joint float64
	start             time.Time
}

func (w homeWire) trace(now time.Time) (route []image.Point, length float64, moving bool) {
	if w.start.IsZero() {
		return w.to, float64(len(w.to)), false
	}
	flow := func(age time.Duration) float64 {
		t := float64(age) / float64(wireTime)
		return t * t * (3 - 2*t)
	}
	age := max(0, now.Sub(w.start))
	if w.fromLength > w.joint {
		if age < wireTime {
			return w.from, w.fromLength - (w.fromLength-w.joint)*flow(age), true
		}
		age -= wireTime
	}
	if float64(len(w.to)) > w.joint && age < wireTime {
		return w.to, w.joint + (float64(len(w.to))-w.joint)*flow(age), true
	}
	return w.to, float64(len(w.to)), false
}

func (w homeWire) visible(now time.Time) ([]image.Point, bool) {
	route, length, moving := w.trace(now)
	return route[:int(math.Round(length))], moving
}

func (w *homeWire) set(target []image.Point, now time.Time, motion bool) {
	if !motion {
		*w = homeWire{to: target}
		return
	}
	if slices.Equal(w.to, target) {
		return
	}
	from, length, _ := w.trace(now)
	from = from[:int(math.Ceil(length))]
	shared := 0
	for shared < min(len(from), len(target)) && from[shared] == target[shared] {
		shared++
	}
	*w = homeWire{from: from, to: target, fromLength: length, joint: min(length, float64(shared)), start: now}
}

func homeRoute(nodes ...image.Point) []image.Point {
	if len(nodes) == 0 {
		return nil
	}
	points := []image.Point{nodes[0]}
	for _, end := range nodes[1:] {
		p := points[len(points)-1]
		for p != end {
			if p.X != end.X {
				if p.X < end.X {
					p.X++
				} else {
					p.X--
				}
			} else if p.Y < end.Y {
				p.Y++
			} else {
				p.Y--
			}
			points = append(points, p)
		}
	}
	return points
}

func wireGlyph(points []image.Point, index int) rune {
	p := points[index]
	left, right, up, down := false, false, false, false
	for _, j := range []int{index - 1, index + 1} {
		if j < 0 || j >= len(points) {
			continue
		}
		q := points[j]
		left = left || q.X < p.X
		right = right || q.X > p.X
		up = up || q.Y < p.Y
		down = down || q.Y > p.Y
	}
	switch {
	case left && down:
		return '┐'
	case right && down:
		return '┌'
	case left && up:
		return '┘'
	case right && up:
		return '└'
	case up || down:
		return '│'
	default:
		return '─'
	}
}

func drawHomeWire(panel *homePanel, route []image.Point, length float64) {
	count := int(math.Ceil(length))
	for i, p := range route[:count] {
		style := homeWireStyle
		if alpha := length - float64(i); alpha < 1 {
			style = homeWireStyle.Foreground(tcell.NewHexColor(int32(visual.Mix(0x17151b, 0xf2a175, alpha))))
		}
		panel.SetContent(p.X, p.Y, wireGlyph(route[:count], i), nil, style)
	}
}

func stageGripRoute(entry, menu, frame image.Rectangle, tip image.Point) []image.Point {
	elbow := min(max(entry.Max.X+1, menu.Max.X+3, tip.X), frame.Max.X-1)
	foldY := frame.Min.Y - 1
	start := image.Pt(entry.Max.X, entry.Min.Y)
	corner := image.Pt(elbow, start.Y)
	if elbow < menu.Max.X {
		return homeRoute(start, corner, image.Pt(elbow, foldY), image.Pt(tip.X, foldY), tip)
	}
	// Raise the first bend along the right-hand gutter. Cross the menu's
	// horizontal span in the blank row below the entries.
	highY := foldY - 1
	clearX := max(menu.Max.X, tip.X)
	if clearX == tip.X {
		return homeRoute(start, corner, image.Pt(elbow, highY), image.Pt(tip.X, highY), tip)
	}
	return homeRoute(start, corner, image.Pt(elbow, highY), image.Pt(clearX, highY),
		image.Pt(clearX, foldY), image.Pt(tip.X, foldY), tip)
}

type homeFrameMsg time.Time

func homeFrameCmd() tea.Cmd {
	return tea.Tick(stageFrame, func(now time.Time) tea.Msg { return homeFrameMsg(now) })
}

func (m model) animateHome(now time.Time) (model, tea.Cmd) {
	motion := codexchat.MotionEnabled()
	spiderStep := m.spiderFlight.step(now)
	if m.spiderFlight.departing && (!motion || spiderStep >= spiderFlightEnd) {
		return m, tea.Quit
	}
	if !m.spiderFlight.departing && spiderStep == 0 {
		m.spiderFlight = homeSpiderFlight{}
	}
	m.selector.SetCompact(m.inlineRobot != nil || len(m.inlineMenus) > 0 && m.width < 62)
	if stage := m.inlineRobot; stage != nil && !m.spiderFlight.departing && m.stageClosing.IsZero() && stage.arrow.direction != 0 {
		down, known := stageArrowDown(stage.arrow.direction)
		m = m.advanceHomeRobotArrow(now, down, known, motion)
	}
	entry := m.selector.SelectedEntry()
	robot := homeRobotBounds(m.selector.MenuBounds())
	var root, child []image.Point
	if !entry.Empty() && !robot.Empty() && !m.spiderFlight.departing && spiderStep == 0 {
		start := m.homeWireOrigin(robot)
		root = balancedHomeRoute(start, image.Pt(entry.Min.X-1, entry.Min.Y))
	}
	layout := m.inlineLayout()
	closing := m.stageProgress(now)
	releasing := m.inlineRobot != nil && motion && closing >= 1 &&
		now.Before(m.stageClosing.Add(stageCloseTime+stageGripReleaseTime))
	if !entry.Empty() && !layout.bounds.Empty() && (closing < 1 || releasing) {
		start := image.Pt(entry.Max.X, entry.Min.Y)
		switch {
		case m.inlineRobot != nil:
			frame := layout.bounds
			inner := inlineStageArea(frame)
			pose := stageGripPose{}
			if !m.stageClosing.IsZero() {
				offset, _ := m.inlineRobot.offsetAt(m.stageClosing)
				pose = m.inlineRobot.grab.at(m.stageClosing, -offset)
			}
			grip := pose.box(inner)
			tip := image.Pt(grip.Min.X+grip.Dx()/2, grip.Min.Y)
			child = stageGripRoute(entry, m.selector.MenuBounds(), frame, tip)
		case layout.below:
			elbow := max(start.X+1, m.selector.MenuBounds().Max.X+3)
			elbow = min(elbow, layout.bounds.Max.X-2)
			last := image.Pt(elbow, layout.bounds.Min.Y-1)
			child = homeRoute(start, image.Pt(elbow, start.Y), last)
		default:
			end := image.Pt(layout.bounds.Min.X-1, layout.bounds.Min.Y+layout.selected)
			elbow := min(max(start.X, (start.X+end.X)/2), end.X)
			child = homeRoute(start, image.Pt(elbow, start.Y), image.Pt(elbow, end.Y), end)
		}
	}
	m.rootWire.set(root, now, motion)
	m.childWire.set(child, now, motion)
	_, moving := m.rootWire.visible(now)
	childVisible, childMoving := m.childWire.visible(now)
	if m.inlineRobot != nil {
		if closing >= 1 && !releasing && !childMoving && len(childVisible) == 0 {
			m.inlineRobot = nil
			m.stageOpened, m.stageClosing = time.Time{}, time.Time{}
			m.selector.SetCompact(false)
		} else {
			stage := m.inlineRobot
			if m.stageClosing.IsZero() {
				_, sliding := stage.offsetAt(now)
				moving = moving || sliding || motion && stage.shimmerAt(now) >= 0
			}
			moving = moving || releasing || motion && (m.stageEntranceProgress(now) < 1 || !m.stageClosing.IsZero() && closing < 1)
		}
	}
	moving = moving || motion && (m.robotMorph.active(now) || m.spiderFlight.departing || spiderStep > 0)
	if (moving || childMoving) && !m.homeAnimating {
		m.homeAnimating = true
		return m, homeFrameCmd()
	}
	return m, nil
}
