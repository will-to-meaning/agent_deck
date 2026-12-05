package main

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/ui/transition"
	"github.com/kira-peter/agent_deck/pkg/views"
)

func TestHomeWireRetractsToSharedPrefix(t *testing.T) {
	start := time.Now()
	old := homeRoute(image.Pt(1, 4), image.Pt(5, 4), image.Pt(5, 8), image.Pt(7, 8))
	next := homeRoute(image.Pt(1, 4), image.Pt(5, 4), image.Pt(5, 6), image.Pt(7, 6))
	var wire homeWire
	wire.set(old, start, false)
	wire.set(next, start, true)
	shared := homeRoute(image.Pt(1, 4), image.Pt(5, 4), image.Pt(5, 6))
	if shown, _ := wire.visible(start.Add(wireTime)); !slices.Equal(shown, shared) {
		t.Fatalf("wire retracted to %v, want exactly %v", shown, shared)
	}
	if intermediate, _ := wire.visible(start.Add(3 * wireTime / 2)); len(intermediate) <= len(shared) || len(intermediate) >= len(next) {
		t.Fatalf("wire did not extend progressively from the joint: %v", intermediate)
	}
	if done, busy := wire.visible(start.Add(2 * wireTime)); busy || !slices.Equal(done, next) {
		t.Fatalf("wire never reached the new entry: %v", done)
	}
}

func TestWireTipGrowsThroughTheCorner(t *testing.T) {
	start := time.Now()
	route := homeRoute(image.Pt(1, 2), image.Pt(4, 2), image.Pt(4, 6))
	var wire homeWire
	wire.set(route, start, true)
	area := image.Rect(0, 0, 8, 8)
	panel := newHomePanel(area, make([]string, area.Dy()))
	path, length, _ := wire.trace(start.Add(wireTime * 55 / 100))
	if length <= 4 || length >= 5 {
		t.Fatalf("expected a partially lit cell just after the bend, got length %.2f", length)
	}
	drawHomeWire(panel, path, length)
	if bend, tip := panel.row(2)[4], panel.row(3)[4]; bend.ch != '┐' || tip.ch != '│' || tip.style == homeWireStyle {
		t.Fatal("the line should light the corner and extend through the next cell gradually")
	}
	turnAt := start.Add(wireTime * 55 / 100)
	wire.set(homeRoute(image.Pt(1, 2), image.Pt(4, 2), image.Pt(4, 0)), turnAt, true)
	newPath, newLength, _ := wire.trace(turnAt)
	if newLength != length || !slices.Equal(newPath, path[:int(math.Ceil(length))]) {
		t.Fatal("switching branches must preserve the partially lit tip")
	}
}

func TestHomeMenuPositionKeepsRoomForRobotStage(t *testing.T) {
	for _, size := range []image.Point{image.Pt(80, 24), image.Pt(120, 34)} {
		m := initialModel()
		m.width, m.height = size.X, size.Y
		m.selector.SetSize(m.width, m.height)
		m.selector.SelectByID(robotStageID)

		menu := m.selector.MenuBounds()
		if center := menu.Min.Y + menu.Dy()/2; abs(center-size.Y/2) > 2 {
			t.Fatalf("the home menu should sit near the center at %v: %v", size, menu)
		}
		next, _ := m.openHomeView(robotStageID)
		m = next.(model)
		if m.selector.MenuBounds() != menu || m.inlineLayout().bounds.Dy() < 8 {
			t.Fatalf("opening the stage must leave the menu in place and fit the stage at %v", size)
		}
	}
}

func TestInlineMenuKeysAndRobotFrame(t *testing.T) {
	m := initialModel()
	m.width, m.height, m.ready = 80, 24, true
	m.selector.SetSize(m.width, m.height)
	m.selector.SelectByID(agentManagementID)
	parent := &homeMenu{choices: []homeChoice{
		{label: "Agent A"},
		{label: "Agent B", open: func() views.View { return &homeMenu{choices: []homeChoice{{label: "Tools"}}} }},
	}}
	m.inlineMenus = []*homeMenu{parent}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(model)
	if parent.selected != 1 || m.selectedViewID != "" {
		t.Fatal("the down arrow should stay in the inline menu")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if len(m.inlineMenus) != 2 || !strings.Contains(m.View(), "Tools") {
		t.Fatal("a small child menu should open inline")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if len(m.inlineMenus) != 1 || m.inlineMenus[0].selected != 1 {
		t.Fatal("back should restore the parent selection")
	}
	before := m.selector.MenuBounds()
	next, _ = m.openHomeView(robotStageID)
	m = next.(model)
	if m.inlineRobot == nil || m.inlineLayout().bounds.Empty() {
		t.Fatal("a standard terminal should fit the robot frame")
	}
	if m.selector.MenuBounds() != before {
		t.Fatal("opening robot choices must not move home entries")
	}
	m.stageOpened = time.Now().Add(-stageEntranceTime)
	m.childWire.start = time.Time{}
	got := ansi.Strip(m.View())
	if !strings.Contains(got, "┌") {
		t.Fatal("the homepage should render the frame")
	}
	name := m.inlineRobot.designs[m.inlineRobot.selected].Name()
	for _, line := range stageLabelLines(name, stageSpacing(m.width)-2) {
		if !strings.Contains(got, line) {
			t.Fatalf("the homepage should render the centered robot name: %q", line)
		}
	}
	current := m.inlineRobot.selected
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = next.(model)
	if m.inlineRobot.selected != (current+1)%len(m.inlineRobot.designs) {
		t.Fatal("right should browse the embedded carousel")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	closing := m.stageClosing
	m, _ = m.animateHome(closing.Add(stageCloseTime + stageGripReleaseTime + time.Millisecond))
	m, _ = m.animateHome(closing.Add(stageCloseTime + stageGripReleaseTime + wireTime + 2*time.Millisecond))
	if m.inlineRobot != nil || m.selector.GetSelectedViewID() != robotStageID || m.selector.MenuBounds() != before {
		t.Fatal("back should restore the fixed highlighted home entry")
	}
}

func TestStageCapAndRailFollowWindowAndSelectedRobot(t *testing.T) {
	m := initialModel()
	now := time.Now()
	for i, size := range []image.Point{image.Pt(82, 24), image.Pt(156, 38), image.Pt(156, 38)} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: size.X, Height: size.Y})
		m = next.(model)
		if i == 0 {
			next, _ = m.openHomeView(robotStageID)
			m = next.(model)
		}
		m.stageOpened = now.Add(-stageEntranceTime)
		if i == 2 {
			m.inlineRobot.slide = stageSlide{from: -.5, start: now.Add(-stageDuration / 2)}
		}
		frame := m.inlineLayout().bounds
		inner := image.Rect(frame.Min.X, frame.Min.Y+1, frame.Max.X, frame.Max.Y)
		panelArea := image.Rect(0, 0, size.X, size.Y)
		panel := newHomePanel(panelArea, make([]string, size.Y))
		m.drawInlineStage(panel, frame, now)
		offset, _ := m.inlineRobot.slide.at(now)
		grip := m.inlineRobot.grab.at(now, -offset).box(inner)
		top, left, right := grip.Min.Y, grip.Min.X, grip.Max.X-1
		if panel.row(top)[left].ch != '┌' || panel.row(top)[right].ch != '┐' {
			t.Fatalf("the cap should follow the selected robot at %v (offset %.2f)", size, offset)
		}
		if i < 2 && (panel.row(top + 1)[left].ch != '│' || panel.row(top + 1)[right].ch != '│') {
			t.Fatalf("the cap should be closed around the settled robot at %v", size)
		}
		rail := panel.row(stageSurface(inner))
		if frame.Min.X != 0 || frame.Max.X != size.X || rail[0].ch != '━' || rail[size.X-1].ch != '━' {
			t.Fatalf("the stage should reach both window edges at %v", size)
		}
	}
}

func TestCentralRobotLabelFitsTwoLines(t *testing.T) {
	area := image.Rect(0, 3, 16, 23)
	at := stageBounds(area, 0, stageSpacing(area.Dx()))
	label := "Invisible Woman · Sue Storm"
	lines := stageLabelLines(label, max(at.Dx(), stageSpacing(area.Dx())-1))
	if !slices.Equal(lines, []string{"Invisible Woman", "Sue Storm"}) {
		t.Fatalf("wanted the complete label on two rows; got %q", lines)
	}
	for _, line := range lines {
		if textwidth.StringWidth(line) > area.Dx() {
			t.Fatalf("label line does not fit: %q", line)
		}
	}
}

func TestBalancedHomeRobotWireAcrossWidths(t *testing.T) {
	designs := (robot.Selection{}).Designs()
	for _, leftGap := range []int{12, 19, 28, 45, 65, 110} {
		menu := image.Rect(leftGap, 5, leftGap+20, 12)
		bounds := homeRobotBounds(menu)
		if bounds.Empty() {
			t.Fatalf("robots should fit in %d columns", leftGap)
		}
		for _, d := range designs {
			m := model{robot: d}
			from := m.homeWireOrigin(bounds)
			to := image.Pt(leftGap-1, menu.Min.Y)
			route := balancedHomeRoute(from, to)
			if len(route) == 0 || route[0] != from || route[len(route)-1] != to {
				t.Fatalf("no connected yellow route for %s at gap %d", d.ID, leftGap)
			}
			for i, cell := range route[1:] {
				if cell.Y != from.Y {
					bend := route[i].X
					lead := (to.X - from.X) % 2
					if bend-from.X-lead != to.X-bend || to.X-bend < homeWireMinimum {
						t.Fatalf("wire sections are not equal or long enough for %s: %v", d.ID, route)
					}
					break
				}
			}
		}
		ideal := (7*leftGap + 4) / 8
		center := bounds.Min.X + bounds.Dx()/2
		if center > ideal || leftGap >= 110 && ideal-center > 1 {
			t.Fatalf("robot missed the seven-eighths anchor: %v", bounds)
		}
	}
}

func TestHomeRobotDoesNotShiftWhenPreviewIsConfirmed(t *testing.T) {
	m := initialModel()
	m.width, m.height = 80, 24
	m.selector.SetSize(m.width, m.height)
	m.selector.SelectByID(robotStageID)
	m.robot = (robot.Selection{ID: "iron-man"}).Active()
	at := homeRobotBounds(m.selector.MenuBounds())
	oldOrigin := m.homeWireOrigin(at)
	for _, candidate := range (robot.Selection{}).Designs() {
		confirmed := m
		confirmed.robot = candidate
		if confirmed.homeWireOrigin(at) == oldOrigin {
			continue
		}
		// The preview has finished morphing, but the selection has not been saved.
		m.robotMorph.target = candidate
		confirmed.robotMorph = m.robotMorph
		if m.homeWireOrigin(at) != confirmed.homeWireOrigin(at) || m.homeWireOrigin(at) == oldOrigin {
			t.Fatal("the wire should follow the previewed silhouette before confirmation")
		}
		before := transition.FromANSI(strings.Split(m.View(), "\n"), m.width)
		after := transition.FromANSI(strings.Split(confirmed.View(), "\n"), m.width)
		for y := at.Min.Y; y < at.Max.Y; y++ {
			if !slices.Equal(before[y][at.Min.X:at.Max.X], after[y][at.Min.X:at.Max.X]) {
				t.Fatalf("confirming %s moved the preview relative to the fixed canvas", candidate.ID)
			}
		}
		return
	}
	t.Fatal("the test needs two different silhouettes")
}

func TestStageClosesBeforeRetractingConnector(t *testing.T) {
	m := initialModel()
	m.width, m.height, m.ready = 80, 24, true
	m.selector.SetSize(m.width, m.height)
	next, _ := m.openHomeView(robotStageID)
	m = next.(model)
	m.stageOpened = time.Now().Add(-stageEntranceTime)
	start := time.Now()
	m.childWire.start = time.Time{}
	m.stageClosing = start
	m, _ = m.animateHome(start.Add(stageCloseTime / 2))
	if len(m.childWire.to) == 0 || m.inlineRobot == nil || m.stageProgress(start.Add(stageCloseTime/2)) != .5 {
		t.Fatal("the connector must stay during the stage collapse")
	}
	m, _ = m.animateHome(start.Add(stageCloseTime))
	if len(m.childWire.to) == 0 || m.inlineRobot == nil {
		t.Fatal("the connector should stay in place while the grip releases")
	}
	m, _ = m.animateHome(start.Add(stageCloseTime + stageGripReleaseTime))
	if len(m.childWire.to) != 0 || m.inlineRobot == nil {
		t.Fatal("the stage should stay mounted until the connector retracts")
	}
	m, _ = m.animateHome(start.Add(stageCloseTime + stageGripReleaseTime + wireTime))
	if m.inlineRobot != nil {
		t.Fatal("the panel should be removed after the wire returns")
	}
}

func TestHomeSpiderManFliesInOnlyOnStartup(t *testing.T) {
	for _, startup := range []bool{true, false} {
		m := initialModel()
		m.robot = (robot.Selection{ID: spiderManID}).Active()
		m.startupSpider = startup
		next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
		m = next.(model)
		at := homeRobotBounds(m.selector.MenuBounds())
		if m.startupSpider || m.spiderFlight.started.IsZero() == startup {
			t.Fatal("the app should start the entrance only on the initial home screen")
		}
		if !startup {
			continue
		}
		backdrop := m.selector.View()
		first := m.drawHomeRobot(backdrop, m.spiderFlight.started)
		if first != backdrop || len(m.rootWire.to) != 0 {
			t.Fatal("Spider-Man and the connector should start out of view")
		}
		middle := m.spiderFlight.started.Add(homeSpiderFlightTime * 2 / 5)
		frame := m.drawHomeRobot(backdrop, middle)
		if frame == backdrop || !strings.Contains(frame, "╲") && !strings.Contains(frame, "╱") {
			t.Fatal("the homepage should render Spider-Man's web partway through the entrance")
		}
		landed := m.spiderFlight.started.Add(homeSpiderFlightTime)
		m, _ = m.animateHome(landed)
		if m.spiderFlight.step(landed) != 0 || at.Empty() || len(m.rootWire.to) == 0 {
			t.Fatal("landing should restore the regular pose and connect the yellow wire")
		}
	}
}

func TestHomeExitWaitsForSpiderManToLeave(t *testing.T) {
	start := time.Now()
	for _, id := range []string{spiderManID, robot.CustomID} {
		m := initialModel()
		m.robot = (robot.Selection{ID: id}).Active()
		if id == robot.CustomID {
			m.robot = robot.Blank()
		}
		m.width, m.height = 100, 28
		m.selector.SetSize(m.width, m.height)
		if id == spiderManID {
			m.spiderFlight = homeSpiderFlight{started: start.Add(-homeSpiderFlightTime / 2), from: spiderFlightEnd}
		}
		initialStep := m.spiderFlight.step(start)
		next, cmd := m.beginExit(start)
		m = next.(model)
		if id != spiderManID {
			if cmd == nil {
				t.Fatal("a custom character without an exit should quit immediately")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatal("a custom character without an exit should quit immediately")
			}
			continue
		}
		if !m.spiderFlight.departing || m.spiderFlight.step(start) != initialStep || len(m.rootWire.to) != 0 {
			t.Fatal("quitting during the entrance should reverse Spider-Man from his current pose")
		}
		m.homeAnimating = true
		m, cmd = m.animateHome(start.Add(homeSpiderFlightTime / 4))
		if cmd != nil || m.spiderFlight.step(start.Add(homeSpiderFlightTime/4)) >= spiderFlightEnd {
			t.Fatal("the exit must keep the terminal open while Spider-Man is flying")
		}
		_, cmd = m.animateHome(start.Add(homeSpiderFlightTime))
		if cmd == nil {
			t.Fatal("the app must exit after Spider-Man has cleared the terminal")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatal("the app must exit after Spider-Man has cleared the terminal")
		}
	}
}

func TestHomeMascotFollowsCenteringAfterArrowRelease(t *testing.T) {
	m := initialModel()
	m.width, m.height = 116, 30
	m.selector.SetSize(m.width, m.height)
	m.robot = (robot.Selection{ID: "iron-man"}).Active()
	m.inlineRobot = newInlineRobot()
	m.inlineRobot.focus(m.robot.ID)
	next, _ := m.updateInline("right")
	m = next.(model)
	stage := m.inlineRobot
	firstRelease := stage.arrow.last.Add(stageGrabTime)
	if m.robotMorph.target.ID != "" {
		t.Fatal("pressing a direction should only move the grip")
	}
	m = m.advanceHomeRobotArrow(firstRelease, true, true, true)
	if m.robotMorph.target.ID != "" {
		t.Fatal("holding the arrow should not start the fragments")
	}
	m = m.advanceHomeRobotArrow(firstRelease, false, true, true)
	if m.robotMorph.began != firstRelease || stage.slide.start != firstRelease ||
		m.robotMorph.target.ID != stage.designs[stage.selected].ID {
		t.Fatal("the fragments and the carousel should start together on release")
	}

	deadline := m.robotMorph.until
	secondPress := firstRelease.Add(300 * time.Millisecond)
	stage.move(1, secondPress, inlineStageArea(m.inlineLayout().bounds))
	secondRelease := secondPress.Add(stageGrabTime)
	oldTarget := m.robotMorph.target.ID
	const piece = 10
	apex := m.robotMorph.shards[piece].out
	m = m.advanceHomeRobotArrow(secondRelease, true, true, true)
	if m.robotMorph.target.ID != oldTarget || m.robotMorph.until != deadline {
		t.Fatal("pressing again should let the current fragments continue")
	}
	before := m.robotMorph.sample(piece, secondRelease)
	m = m.advanceHomeRobotArrow(secondRelease, false, true, true)
	if m.robotMorph.target.ID == oldTarget || m.robotMorph.target.ID != stage.designs[stage.selected].ID ||
		m.robotMorph.until != deadline || m.robotMorph.sample(piece, secondRelease) != before ||
		m.robotMorph.shards[piece].out != apex {
		t.Fatal("a second release should retarget from the existing fragment poses with the same deadline and scatter limit")
	}
}

func TestMascotMorphRetargetKeepsPositionsAndDeadline(t *testing.T) {
	d := robot.Selection{}.Designs()
	start := time.Now()
	const piece = 10
	var morph homeMorph
	morph.retarget(d[0], d[1], start, true)
	deadline := morph.until
	outboundAt := start.Add(130 * time.Millisecond)
	old := morph.sample(piece, outboundAt)
	morph.retarget(d[0], d[2], outboundAt, true)
	if got := morph.sample(piece, outboundAt); got.pos != old.pos || morph.until != deadline {
		t.Fatal("retarget while scattering should not reset targets, positions, or the clock")
	}
	apex := morph.shards[piece].out
	inboundAt := start.Add(400 * time.Millisecond)
	current := morph.sample(piece, inboundAt)
	morph.retarget(d[0], d[3], inboundAt, true)
	if morph.shards[piece].out != apex || morph.sample(piece, morph.turn).pos != apex {
		t.Fatal("a returning shard should reverse only as far as its previous scatter point")
	}
	if got := morph.sample(piece, inboundAt); got != current || morph.until != deadline {
		t.Fatal("reversing assembly should start at the current fragment pose and keep its deadline")
	}
	out := morph.sample(piece, inboundAt.Add(50*time.Millisecond)).pos
	if out == current.pos || !morph.turn.After(inboundAt) {
		t.Fatal("the fragment should travel outward again")
	}
	secondReturn := morph.turn.Add(10 * time.Millisecond)
	morph.retarget(d[0], d[4], secondReturn, true)
	if morph.shards[piece].out != apex {
		t.Fatal("repeated reversals must not increase the scatter distance")
	}
	if morph.active(deadline) || morph.target.ID != d[4].ID {
		t.Fatal("only the latest candidate should finish")
	}
}

func TestMascotScatterDeceleratesBeforeAssembly(t *testing.T) {
	designs := robot.Selection{}.Designs()
	now := time.Now()
	var m homeMorph
	m.retarget(designs[0], designs[1], now, true)
	dist := func(i int, a, b time.Time) float64 {
		p, q := m.sample(i, a).pos, m.sample(i, b).pos
		return math.Hypot(p.x-q.x, p.y-q.y)
	}
	q := mascotScatterTime / 4
	first, last := dist(39, now, now.Add(q)), dist(39, m.turn.Add(-q), m.turn)
	if last <= 0 || first <= last*4 {
		t.Fatalf("outward velocity did not drop: first %.3f last %.3f", first, last)
	}
	if m.until.Sub(now) != 600*time.Millisecond {
		t.Fatalf("unexpected duration %v", m.until.Sub(now))
	}
}

func TestHomeStartupFramesDoNotAccumulateANSI(t *testing.T) {
	m := initialModel()
	start := time.Now()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 144, Height: 36})
	m = next.(model)
	for i := range 20 {
		now := start.Add(time.Duration(i) * stageFrame)
		next, _ = m.Update(homeFrameMsg(now))
		m = next.(model)
		frame := m.View()
		if len(frame) > m.width*m.height*24 || strings.Count(frame, "\033[") > m.width*m.height {
			t.Fatalf("startup frame grew without visible content: %d bytes", len(frame))
		}
	}
	m, _ = m.animateHome(start.Add(time.Second))
	if _, moving := m.rootWire.visible(start.Add(time.Second)); moving {
		t.Fatal("the startup wire should settle while the homepage is idle")
	}
}

func BenchmarkHomeStartupFrame(b *testing.B) {
	m := initialModel()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 144, Height: 36})
	m = next.(model)
	m.rootWire.start = time.Time{}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = m.View()
	}
}
