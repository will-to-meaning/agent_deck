package main

import (
	"image"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/transition"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
)

const homeSpiderFlightTime = 640 * time.Millisecond

type homeSpiderFlight struct {
	duration  time.Duration
	started   time.Time
	from      float64
	departing bool
}

func (f homeSpiderFlight) step(now time.Time) float64 {
	if f.started.IsZero() {
		return 0
	}
	duration := f.duration
	if duration <= 0 {
		duration = homeSpiderFlightTime
	}
	delta := max(0, float64(now.Sub(f.started))/float64(duration)) * spiderFlightEnd
	if f.departing {
		return min(spiderFlightEnd, f.from+delta)
	}
	return max(0, f.from-delta)
}

func (m model) beginExit(now time.Time) (tea.Model, tea.Cmd) {
	m.selectedViewID = ""
	m.returnInline = homeReturn{}
	m.exitPopup = nil
	if !m.robot.Exit.Available() || !codexchat.MotionEnabled() || homeRobotBounds(m.selector.MenuBounds()).Empty() {
		return m, tea.Quit
	}
	m.homeContext = image.Rectangle{}
	m.spiderFlight = homeSpiderFlight{duration: time.Duration(m.robot.Exit.Duration) * time.Millisecond, started: now, from: m.spiderFlight.step(now), departing: true}
	return m.animateHome(now)
}

// Keep the existing terminal screen open when exiting from a workspace or another view.
func playHomeSpiderDeparture(screen tcell.Screen) {
	if !codexchat.MotionEnabled() {
		return
	}
	m := initialModel()
	if !m.robot.Exit.Available() {
		return
	}
	w, h := screen.Size()
	m.selector.SetSize(w, h)
	at := homeRobotBounds(m.selector.MenuBounds())
	if at.Empty() {
		return
	}
	area := image.Rect(0, 0, w, h)
	backdrop := &transition.Frame{Rows: transition.FromANSI(strings.Split(m.selector.View(), "\n"), w)}
	layer := &transition.Offscreen{Screen: screen, Hold: true}
	flight := homeSpiderFlight{duration: time.Duration(m.robot.Exit.Duration) * time.Millisecond, started: time.Now(), departing: true}
	ticker := time.NewTicker(stageFrame)
	defer ticker.Stop()
	screen.HideCursor()
	for {
		if width, height := screen.Size(); width != w || height != h {
			return
		}
		step := flight.step(time.Now())
		transition.ShowLine(layer, backdrop)
		drawPackMotion(screen, area, area, at, m.robot, step, false, true, tcell.ColorDefault)
		screen.Show()
		if step >= spiderFlightEnd {
			return
		}
		<-ticker.C
	}
}
