package main

import (
	"image"
	"math"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const mascotMorphTime = 600 * time.Millisecond
const mascotScatterTime = 228 * time.Millisecond
const mascotCellCount = robot.Width * robot.Height / 2

type shardPoint struct{ x, y float64 }

func (p shardPoint) to(q shardPoint, t float64) shardPoint {
	return shardPoint{p.x + (q.x-p.x)*t, p.y + (q.y-p.y)*t}
}

type mascotPose struct {
	pos     shardPoint
	cell    robot.Cell
	opacity float64
}

type mascotShard struct {
	from mascotPose
	out  shardPoint
	to   mascotPose
}

type homeMorph struct {
	target             robot.Design
	began, turn, until time.Time
	shards             [mascotCellCount]mascotShard
}

func (m homeMorph) active(now time.Time) bool { return now.Before(m.until) }

func mascotPoses(d robot.Design) (poses [mascotCellCount]mascotPose) {
	for i, c := range d.Cells(robot.Width, robot.Height/2, false, tcell.ColorDefault) {
		poses[i] = mascotPose{pos: shardPoint{float64(i % robot.Width), float64(i / robot.Width)}, cell: c}
		if c.Glyph != 0 {
			poses[i].opacity = 1
		}
	}
	return poses
}

func (m *homeMorph) retarget(source, target robot.Design, now time.Time, motion bool) {
	if m.target.ID == target.ID || m.target.ID == "" && source.ID == target.ID {
		return
	}
	if !motion {
		*m = homeMorph{target: target}
		return
	}
	dest := mascotPoses(target)
	retargeting := m.active(now)
	if retargeting && now.Before(m.turn) {
		// Outbound fragments retain their original trajectories and speeds.
		m.target = target
		for i := range m.shards {
			m.shards[i].to = dest[i]
		}
		return
	}

	start := mascotPoses(source)
	until := now.Add(mascotMorphTime)
	turn := now.Add(mascotScatterTime)
	if retargeting {
		// Sample first: the new outward leg begins at the actual displayed
		// locations, even if the old assembly is already close to completion.
		for i := range start {
			start[i] = m.sample(i, now)
		}
		until = m.until
		turn = now.Add(until.Sub(now) * 2 / 5)
	}
	for i := range m.shards {
		p := start[i]
		destination := dest[i]
		if p.cell.Glyph == 0 && destination.cell.Glyph != 0 {
			// A fragment can emerge during assembly, but it starts invisible.
			p.cell = destination.cell
		}
		// Reverse toward the existing scatter point, so a piece only travels
		// the distance it already covered on its way back.
		out := m.shards[i].out
		if !retargeting {
			out = scatterPoint(p.pos, i)
		}
		m.shards[i] = mascotShard{from: p, out: out, to: destination}
	}
	m.target, m.began, m.turn, m.until = target, now, turn, until
}

func scatterPoint(p shardPoint, i int) shardPoint {
	dx, dy := p.x-float64(robot.Width-1)/2, (p.y-float64(robot.Height/2-1)/2)*2
	length := math.Hypot(dx, dy)
	if length < .2 {
		dx, dy, length = 1, -1, math.Sqrt2
	}
	travel := float64(3 + (i*11)%6)
	return shardPoint{p.x + dx/length*travel, p.y + dy/length*travel*.55}
}

func (m homeMorph) sample(i int, now time.Time) mascotPose {
	piece := m.shards[i]
	if !now.After(m.began) {
		return piece.from
	}
	if !now.Before(m.until) {
		return piece.to
	}
	shards := [...]rune{'▪', '·', '▀', '▄'}
	if now.Before(m.turn) {
		t := float64(now.Sub(m.began)) / float64(m.turn.Sub(m.began))
		ease := 1 - math.Pow(1-t, 3)
		out := piece.from
		out.pos = piece.from.pos.to(piece.out, ease)
		if ease > .08 && out.cell.Glyph != 0 {
			out.cell.Glyph = shards[i%len(shards)]
			out.cell.Background = tcell.ColorDefault
		}
		return out
	}
	t := visual.EaseInOutCubic(float64(now.Sub(m.turn)) / float64(m.until.Sub(m.turn)))
	out := piece.to
	out.pos = piece.out.to(piece.to.pos, t)
	out.opacity = piece.from.opacity + (piece.to.opacity-piece.from.opacity)*t
	out.cell.Foreground = blendMascotColor(piece.from.cell.Foreground, piece.to.cell.Foreground, t)
	if t < .89 {
		out.cell.Glyph = shards[i%len(shards)]
		out.cell.Background = tcell.ColorDefault
	}
	return out
}

func blendMascotColor(a, b tcell.Color, t float64) tcell.Color {
	if a.Hex() < 0 {
		return b
	}
	if b.Hex() < 0 {
		return a
	}
	return tcell.NewHexColor(int32(visual.Mix(visual.RGB(a.Hex()), visual.RGB(b.Hex()), t)))
}

func (m model) advanceHomeRobotArrow(now time.Time, down, known, motion bool) model {
	stage := m.inlineRobot
	if stage.advanceArrow(now, down, known, motion) {
		target := stage.designs[stage.selected]
		if !target.Entrance.Available() {
			m.spiderFlight = homeSpiderFlight{}
		}
		m.robotMorph.retarget(m.homeRobotDesign(), target, now, motion)
	}
	return m
}

func (m model) drawHomeMascot(panel *homePanel, at, menu image.Rectangle, now time.Time) {
	morph := m.robotMorph
	if !morph.active(now) {
		robot.DrawUniform(panel, at, panel.area, m.homeRobotDesign(), m.robotClosed, tcell.ColorDefault)
		return
	}
	clip := image.Rect(0, max(4, menu.Min.Y-3), menu.Min.X-1, min(panel.area.Max.Y-1, menu.Max.Y+2))
	if m.inlineRobot != nil {
		clip.Max.Y = min(clip.Max.Y, menu.Max.Y+1)
	}
	for i := range morph.shards {
		p := morph.sample(i, now)
		if p.cell.Glyph == 0 || p.opacity < .04 {
			continue
		}
		x := at.Min.X + int(math.Round(p.pos.x*float64(at.Dx())/float64(robot.Width)))
		y := at.Min.Y + int(math.Round(p.pos.y*float64(at.Dy())/float64(robot.Height/2)))
		if !image.Pt(x, y).In(clip) {
			continue
		}
		fg := blendMascotColor(tcell.NewHexColor(0x17151b), p.cell.Foreground, p.opacity)
		style := tcell.StyleDefault.Foreground(fg).Background(p.cell.Background)
		panel.SetContent(x, y, p.cell.Glyph, nil, style)
	}
}
