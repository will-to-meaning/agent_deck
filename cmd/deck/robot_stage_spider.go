package main

import (
	"image"
	"math"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const spiderManID = "spider-man"
const spiderWebPhase = .24
const spiderFlightEnd = .92

type spiderFlightPose struct {
	body     image.Rectangle
	hand     image.Point
	web      image.Point
	webAlpha float64
}

func spiderManFlight(clip, area, at image.Rectangle, step float64) spiderFlightPose {
	direction := 1
	travel := clip.Max.X - at.Min.X + 2
	handX := at.Max.X - 1 - at.Dx()/14
	if at.Min.X+at.Dx()/2 < area.Min.X+area.Dx()/2 {
		direction = -1
		travel = at.Max.X - clip.Min.X + 2
		handX = at.Min.X + at.Dx()/14
	}
	hand := image.Pt(handX, at.Min.Y+at.Dy()*3/5)
	rise := max(3, min(at.Min.Y/2, at.Dy()*2))
	anchor := hand.Add(image.Pt(direction*(travel+4), -4*rise))
	t := visual.EaseInOutCubic((step - spiderWebPhase) / (spiderFlightEnd - spiderWebPhase))
	delta := image.Pt(int(math.Round(float64(direction*travel)*t)),
		int(math.Round(float64(rise)*(3*t*t-4*t))))
	extension := visual.EaseInOutCubic(step / spiderWebPhase)
	return spiderFlightPose{
		body:     at.Add(delta),
		hand:     hand.Add(delta),
		web:      lerpPoint(hand, anchor, extension),
		webAlpha: 1 - visual.EaseInOutCubic((t-.62)/.38),
	}
}

func drawSpiderManFlight(screen robot.CellWriter, clip, area, at image.Rectangle, d robot.Design, step float64, background tcell.Color) {
	if step >= spiderFlightEnd {
		return
	}
	pose := spiderManFlight(clip, area, at, step)
	robot.DrawUniform(screen, pose.body, clip, d, false, background)
	// Keep the growing diagonal attached to the hand.
	glyph := '╱'
	if (pose.web.X-pose.hand.X)*(pose.web.Y-pose.hand.Y) > 0 {
		glyph = '╲'
	}
	color := visual.Mix(0x17151b, 0xe6eefb, pose.webAlpha)
	style := tcell.StyleDefault.Foreground(tcell.NewHexColor(int32(color)))
	count := max(abs(pose.web.X-pose.hand.X), abs(pose.web.Y-pose.hand.Y))
	for i := 1; i <= count; i++ {
		p := lerpPoint(pose.hand, pose.web, float64(i)/float64(count))
		if p.In(clip) {
			screen.SetContent(p.X, p.Y, glyph, nil, style)
		}
	}
}
