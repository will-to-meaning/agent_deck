package main

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

func TestRobotStageBrowseAndLoadTemplate(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 34)
	settings := robot.Selection{ID: "storm"}
	v := &robotStage{screen: screen, settings: settings, designs: settings.Designs()}
	defer v.stop()
	v.focus("storm")
	send := func(key tcell.Key, r rune) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(key, r, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	send(tcell.KeyRight, 0)
	if v.designs[v.selected].ID != "magneto" || v.settings.ID != "storm" || v.slide.from != -1 {
		t.Fatal("right arrow should browse without saving the selection")
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	v.slide.start = time.Now().Add(-stageDuration * 2)
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	send(tcell.KeyRune, 'b')
	send(tcell.KeyRune, 't')
	send(tcell.KeyLeft, 0)
	send(tcell.KeyEnter, 0)
	if v.board == nil || v.board.design.ID != robot.CustomID || v.board.design.Open[0] != settings.Active().Open[0] {
		t.Fatal("the board should load a copy of the selected template")
	}
	original := settings.Active().Open[0]
	send(tcell.KeyRune, '1')
	send(tcell.KeyEnter, 0)
	if v.board.design.Open[0][0] != 'R' || settings.Active().Open[0] != original {
		t.Fatal("paint should modify only the custom draft")
	}
	send(tcell.KeyCtrlZ, 0)
	if v.board.design.Open[0] != original {
		t.Fatal("undo should restore the loaded template pixel")
	}
	send(tcell.KeyRune, 'b')
	if !v.board.closed || v.board.design.Closed[4][4] != 'B' || v.board.design.Closed[5][4] != 'R' {
		t.Fatal("auto blink should preserve only the bottom line of the upper eye pixel")
	}
}

func TestRobotStageForegroundAndHomeContext(t *testing.T) {
	area := image.Rect(0, 0, 118, 25)
	spacing := stageSpacing(area.Dx())
	front, middle, side := stageBounds(area, 0, spacing), stageBounds(area, .5, spacing), stageBounds(area, 1, spacing)
	if !front.In(area) || !side.In(area) || !(front.Dx() > middle.Dx() && middle.Dx() > side.Dx()) ||
		front.Max.Y != middle.Max.Y || front.Max.Y != side.Max.Y || !(front.Min.X < middle.Min.X && middle.Min.X < side.Min.X) {
		t.Fatalf("expected increasingly smaller robots sliding on a common baseline: %v, %v, %v", front, middle, side)
	}
	start := time.Now()
	slide := stageSlide{from: -1, start: start}
	offset, moving := slide.at(start.Add(stageDuration / 2))
	if !moving || offset != -.5 {
		t.Fatalf("expected an intermediate slide frame, got %v", offset)
	}
	m := initialModel()
	m.width, m.height = 100, 26
	m.selector.SetSize(m.width, m.height)
	result, _ := m.Update(tea.MouseMsg{X: 33, Y: 11, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	m = result.(model)
	if m.homeContext.Empty() || !strings.Contains(m.View(), "机器人展台") && !strings.Contains(m.View(), "Robot Stage") {
		t.Fatal("right-click should open a menu with the robot stage")
	}
	pt := m.homeContext.Min.Add(image.Pt(2, 2))
	result, _ = m.Update(tea.MouseMsg{X: pt.X, Y: pt.Y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if got := result.(model); got.inlineRobot == nil || got.selector.GetSelectedViewID() != robotStageID || got.selectedViewID != "" {
		t.Fatal("the context entry should open the stage inline")
	}
}

func TestStageGripLetsGoThenTracksTheNewRobot(t *testing.T) {
	area := image.Rect(0, 4, 126, 27)
	start := time.Now()
	grab := stageGrab{start: start}
	first := grab.at(start, 1)
	early := grab.at(start.Add(stageGrabTime/10), 1)
	if first.offset != 0 || early.offset != first.offset || early.lift <= 0 {
		t.Fatal("the grip must start over the old robot and lift before travelling")
	}
	middleAt := start.Add(stageGrabTime * 2 / 5)
	middle := grab.at(middleAt, 1)
	if middle.offset <= first.offset || middle.offset >= 1 || middle.box(area).Min.Y >= first.box(area).Min.Y {
		t.Fatalf("expected the lifted grip to move gradually between robots: %+v", middle)
	}
	frame := image.Rect(0, area.Min.Y-1, area.Max.X, area.Max.Y)
	entry := image.Rect(43, 1, 63, 2)
	grip := middle.box(area)
	tip := image.Pt(grip.Min.X+grip.Dx()/2, grip.Min.Y)
	route := stageGripRoute(entry, entry, frame, tip)
	if !slices.Contains(route, image.Pt(entry.Max.X+3, frame.Min.Y-2)) {
		t.Fatal("the fold should start one row higher in the right-hand gutter")
	}
	for _, p := range route {
		if p.In(entry) || p.Y >= area.Min.Y && p.X != tip.X {
			t.Fatal("the wire should turn above the robots and descend only over its grip")
		}
	}
	interrupted := stageGrab{start: middleAt, from: middle}
	if got := interrupted.at(middleAt, 2); got != middle {
		t.Fatalf("retargeting should preserve the visible grip: %+v", got)
	}
	if final := interrupted.at(middleAt.Add(stageGrabTime), 0); final != (stageGripPose{}) {
		t.Fatalf("the grip should settle around the new selection: %+v", final)
	}
}

func TestStageWaitsForArrowReleaseBeforeCentering(t *testing.T) {
	area := image.Rect(0, 4, 126, 27)
	stage := newInlineRobot()
	start := time.Now()
	at := func(index int, offset float64) image.Rectangle {
		for _, card := range stage.carouselAt(area, offset, stageSpacing(area.Dx())) {
			if card.index == index {
				return card.at
			}
		}
		return image.Rectangle{}
	}
	previous := stage.selected
	before := at(previous, 0)
	stage.move(1, start, area)
	heldAt := start.Add(stageGrabTime + time.Second)
	stage.advanceArrow(heldAt, true, true, true)
	offset, moving := stage.offsetAt(heldAt)
	if offset != -1 || moving || at(previous, offset) != before ||
		stage.grab.at(heldAt, -offset).offset != 1 {
		t.Fatal("while the arrow is held, the grip should select the next robot without moving the rail")
	}
	stage.move(1, heldAt, area)
	heldAt = heldAt.Add(stageGrabTime)
	stage.advanceArrow(heldAt, true, true, true)
	offset, moving = stage.offsetAt(heldAt)
	if offset != -2 || moving || at(previous, offset) != before {
		t.Fatal("a repeated press should move the grip another slot while the robots stay put")
	}
	stage.advanceArrow(heldAt, false, true, true)
	offset, moving = stage.offsetAt(heldAt)
	if offset != -2 || !moving {
		t.Fatal("release should start sliding from the same position")
	}
	offset, _ = stage.offsetAt(heldAt.Add(stageDuration / 2))
	if offset != -1 {
		t.Fatalf("the chosen robot should travel halfway toward the center, got offset %.2f", offset)
	}
	offset, moving = stage.offsetAt(heldAt.Add(stageDuration))
	if offset != 0 || moving {
		t.Fatal("the chosen robot should finish in the center")
	}
}

func TestStageTTYFallbackWaitsForRepeatToStop(t *testing.T) {
	area := image.Rect(0, 4, 126, 27)
	stage := newInlineRobot()
	start := time.Now()
	stage.move(-1, start, area)
	repeat := start.Add(stageFirstRepeatWait - time.Millisecond)
	stage.advanceArrow(repeat, false, false, true)
	if stage.arrow.direction == 0 {
		t.Fatal("a terminal without release events should wait for the first repeat")
	}
	stage.move(-1, repeat, area)
	stage.advanceArrow(repeat.Add(stageGrabTime+stageRepeatReleaseWait), false, false, true)
	if stage.arrow.direction != 0 || stage.slide.start.IsZero() {
		t.Fatal("when repeats stop, the selected robot should start centering")
	}
}

func TestStageCloseStaggersFadesWithRail(t *testing.T) {
	area := image.Rect(0, 4, 120, 27)
	stage := newInlineRobot()
	// Exercise the equal slots used by ordinary fade-only cards.
	for i := range stage.designs {
		stage.designs[i].Entrance = robot.Motion{}
		stage.designs[i].Exit = robot.Motion{}
	}
	stage.focus("storm")
	cards := stage.carouselAt(area, 0, stageSpacing(area.Dx()))
	count := len(cards)
	for i := 0; i < count-1; i++ {
		active := (float64(i) + .32) / float64(count)
		pause := (float64(i) + .82) / float64(count)
		activeSteps, pauseSteps := stage.stageSteps(cards, active), stage.stageSteps(cards, pause)
		opacity := func(steps []float64, index int) float64 {
			return stageRobotOpacity(steps[index])
		}
		if alpha := opacity(activeSteps, i); alpha <= 0 || alpha >= 1 {
			t.Fatal("the current robot should be fading")
		}
		if opacity(pauseSteps, i) != 0 || opacity(pauseSteps, i+1) != 1 {
			t.Fatal("each robot must finish fading before the pause and the next robot")
		}
		left, right := stageRailEnds(area, cards, activeSteps)
		laterLeft, laterRight := stageRailEnds(area, cards, pauseSteps)
		if right-left <= laterRight-laterLeft {
			t.Fatal("the rail should continue retracting through each fade slot")
		}
	}
	if left, right := stageRailEnds(area, cards, stage.stageSteps(cards, 1)); left != right {
		t.Fatal("the platform must close at its center")
	}
}

func TestStageEntersFromTheEdgesWithoutFlashingOnEarlyExit(t *testing.T) {
	area := image.Rect(0, 6, 120, 28)
	stage := newInlineRobot()
	stage.focus("storm")
	cards := stage.carouselAt(area, 0, stageSpacing(area.Dx()))
	const progress = .55
	steps := stage.stageSteps(cards, progress)
	if steps[0] != 1 || steps[len(steps)-1] != 0 {
		t.Fatal("outside robots should appear before the center one")
	}
	opening := stageTransition{opening: true, phase: progress}
	left, right := stageRailEnds(area, cards, steps)
	if stageRailOpacity(0, area, left, right, opening) == 0 ||
		stageRailOpacity(area.Max.X-1, area, left, right, opening) == 0 ||
		stageRailOpacity(area.Dx()/2, area, left, right, opening) != 0 {
		t.Fatal("during entrance the rail should be lit from both ends, leaving the center dark")
	}
	base := make([]string, area.Max.Y)
	clip := image.Rect(0, 0, area.Max.X, area.Max.Y)
	entryPanel := newHomePanel(clip, base)
	exitPanel := newHomePanel(clip, base)
	stage.drawCarouselFrame(entryPanel, area, clip, 0, false, true, opening, -1)
	stage.drawCarouselFrame(exitPanel, area, clip, 0, false, true, stageTransition{unrevealed: 1 - progress}, -1)
	if !slices.Equal(entryPanel.rows(), exitPanel.rows()) {
		t.Fatal("starting an exit should not reveal robots that were still entering")
	}
}

func TestSpiderManShootsThenFollowsAReversibleArc(t *testing.T) {
	clip := image.Rect(0, 0, 24, 28)
	area := image.Rect(0, 8, 24, 27)
	stage := newInlineRobot()
	stage.focus(spiderManID)
	cards := stage.carouselAt(area, 0, stageSpacing(area.Dx()))
	if len(cards) != 1 {
		t.Fatalf("expected only Spider-Man on this narrow stage, got %d robots", len(cards))
	}
	at := cards[0].at
	cast := spiderManFlight(clip, area, at, spiderWebPhase*.8)
	if cast.body != at || cast.web.X <= cast.hand.X || cast.web.Y >= cast.hand.Y {
		t.Fatal("the diagonal web should extend up from the hand before the robot flies")
	}
	early := spiderManFlight(clip, area, at, .55)
	apex := spiderManFlight(clip, area, at, .63)
	exited := spiderManFlight(clip, area, at, spiderFlightEnd)
	if early.body.Min.X <= at.Min.X || early.body.Min.Y >= at.Min.Y ||
		apex.body.Min.Y >= exited.body.Min.Y || exited.body.Overlaps(clip) {
		t.Fatalf("expected an upward arc that leaves the screen: %v %v %v", early.body, apex.body, exited.body)
	}
	base := make([]string, clip.Dy())
	enter := newHomePanel(clip, base)
	leave := newHomePanel(clip, base)
	// At equivalent points of entry and exit, the drawing above the rail should match.
	stage.drawCarouselFrame(enter, area, clip, 0, false, true, stageTransition{opening: true, phase: .45}, -1)
	stage.drawCarouselFrame(leave, area, clip, 0, false, true, stageTransition{phase: .55}, -1)
	if !slices.Equal(enter.rows()[:stageSurface(area)], leave.rows()[:stageSurface(area)]) {
		t.Fatal("the entry should travel along the same arc in reverse")
	}
}

func TestStageWireCornerFollowsGripToTheRight(t *testing.T) {
	menu := image.Rect(38, 4, 61, 10)
	entry := image.Rect(38, 8, 59, 9)
	frame := image.Rect(0, 11, 100, 27)
	tip := image.Pt(81, 15)
	route := stageGripRoute(entry, menu, frame, tip)
	corners := 0
	for i, point := range route {
		if glyph := wireGlyph(route, i); glyph != '─' && glyph != '│' {
			corners++
			if point != (image.Point{X: tip.X, Y: entry.Min.Y}) {
				t.Fatalf("the bend should follow the grip to x=%d, got %v", tip.X, point)
			}
		}
	}
	if corners != 1 {
		t.Fatalf("expected one bend to a grip beyond the original elbow, got %d", corners)
	}
}

func TestRobotBoardCenteredZoomAndSwatchPainting(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 34)
	v := &robotStage{screen: screen, board: newRobotBoard(robot.Blank())}
	defer v.stop()
	v.renderBoard(120, 34)
	b := v.board
	if b.canvas.Min.X+b.canvas.Max.X != 120 || b.cellSize.X < 4 || b.cellSize.Y < 2 {
		t.Fatalf("board should be centered and zoomed: %v (%v cells)", b.canvas, b.cellSize)
	}
	swatch := b.swatches[2]
	_, _, swatchStyle, _ := screen.GetContent(swatch.Min.X, swatch.Min.Y)
	_, actual, _ := swatchStyle.Decompose()
	wantStyle, _ := robot.BoardPixel(b.design, 'E', stageInk)
	_, want, _ := wantStyle.Decompose()
	if swatch.Min.Y != b.canvas.Min.Y-2 || want != actual {
		t.Fatalf("eye color should be visible near the canvas: %v, got %v want %v", swatch, actual, want)
	}
	v.boardMouse(tcell.NewEventMouse(swatch.Min.X, swatch.Min.Y, tcell.ButtonPrimary, 0))
	v.boardMouse(tcell.NewEventMouse(swatch.Min.X, swatch.Min.Y, tcell.ButtonNone, 0))
	if b.brush != 'E' {
		t.Fatal("clicking the eye swatch should select its color")
	}
	pixel := b.canvas.Max.Sub(image.Pt(1, 1))
	v.boardMouse(tcell.NewEventMouse(pixel.X, pixel.Y, tcell.ButtonPrimary, 0))
	v.boardMouse(tcell.NewEventMouse(pixel.X, pixel.Y, tcell.ButtonNone, 0))
	if got := b.design.Open[robot.Height-1][robot.Width-1]; got != 'E' {
		t.Fatalf("clicking the bottom-right part of a zoomed cell painted %q", got)
	}
	before := b.canvas
	v.boardMouse(tcell.NewEventMouse(pixel.X, pixel.Y, tcell.WheelDown, 0))
	v.renderBoard(120, 34)
	if b.canvas.Dx() >= before.Dx() || b.canvas.Min.X+b.canvas.Max.X != 120 {
		t.Fatal("scrolling down should zoom around the center")
	}
}

func TestRobotCarouselDrawsNeighborNames(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 34)
	settings := robot.Selection{ID: "storm"}
	v := &robotStage{screen: screen, settings: settings, designs: settings.Designs()}
	v.focus("storm")
	area := image.Rect(1, 3, 119, 30)
	v.drawCarouselFrame(screen, area, area, 0, false, false, stageTransition{}, -1)
	var labelRows [2]string
	for i := range labelRows {
		var row strings.Builder
		for x := area.Min.X; x < area.Max.X; {
			ch, _, _, cells := screen.GetContent(x, stageSurface(area)+1+i)
			row.WriteRune(ch)
			x += max(cells, 1)
		}
		labelRows[i] = row.String()
		if strings.ContainsRune(labelRows[i], '✓') {
			t.Fatal("saved selections should use the same text as other labels")
		}
	}
	for _, step := range []int{-1, 0, 1} {
		option := v.designs[v.selected+step]
		for i, line := range stageLabelLines(option.Name(), stageSpacing(area.Dx())-1) {
			if !strings.Contains(labelRows[i], line) {
				t.Fatalf("%s should have a visible name, got %q", option.ID, labelRows)
			}
		}
	}
}

func TestStageCatalogNamesFitTwoRowsAtMinSpacing(t *testing.T) {
	for _, d := range (robot.Selection{}).Designs() {
		if title, name, ok := strings.Cut(d.En, " · "); !ok || title == "" || name == "" {
			t.Fatalf("%s must have both an English title and a second line", d.ID)
		}
		for _, label := range []string{d.En, d.Zh} {
			limit := stageSpacing(16) - 1
			lines := stageLabelLines(label, limit)
			if len(lines) != 2 {
				t.Fatalf("%s must fit two label rows, got %q", label, lines)
			}
			for _, line := range lines {
				if textwidth.StringWidth(line) > limit {
					t.Fatalf("label line is too wide: %q", line)
				}
			}
		}
	}
}

func TestEnglishStageLabelsKeepNamesOnTheirOwnRow(t *testing.T) {
	for id, expected := range map[string][]string{
		"spider-man":     {"Spider-Man", "Peter Parker"},
		"captain-marvel": {"Captain Marvel", "Carol Danvers"},
		"shang-chi":      {"Shang-Chi", "Zheng Shang-Chi"},
	} {
		d := (robot.Selection{ID: id}).Active()
		if lines := stageLabelLines(d.En, 16); !slices.Equal(lines, expected) {
			t.Fatalf("%s: expected %q, got %q", id, expected, lines)
		}
	}
}

func TestCarouselHidesCutOffNames(t *testing.T) {
	area := image.Rect(0, 0, 100, 26)
	panel := newHomePanel(area, make([]string, area.Dy()))
	label := (robot.Selection{ID: "captain-marvel"}).Active().Zh
	for _, at := range []image.Rectangle{image.Rect(-4, 9, 8, 16), image.Rect(93, 9, 105, 16), image.Rect(0, 9, 4, 16)} {
		drawStageLabel(panel, area, at, label, 14, false, -1)
	}
	y := stageSurface(area) + 1
	if panel.cells[y] != nil || panel.cells[y+1] != nil {
		t.Fatal("a clipped robot or label must hide both rows of its name")
	}
	at := stageBounds(area, 1, stageSpacing(area.Dx()))
	drawStageLabel(panel, area, at, label, 14, false, -1)
	got := panel.rows()
	if !strings.Contains(got[y], "惊奇队长") || strings.Contains(got[y], "·") || !strings.Contains(got[y+1], "卡萝尔·丹弗斯") {
		t.Fatalf("Captain Marvel's full name should be visible on two rows: %q", got[y:y+2])
	}
}

func TestSelectedStageNameOnlyChangesForeground(t *testing.T) {
	area := image.Rect(0, 0, 40, 20)
	at := stageBounds(area, 0, stageSpacing(area.Dx()))
	panel := newHomePanel(area, make([]string, area.Dy()))
	x, y := area.Dx()/2, stageSurface(area)+1
	drawStageLabel(panel, area, at, "Storm", 15, false, .5)
	for _, cell := range panel.row(y)[x-2 : x+3] {
		fg, _, _ := cell.style.Decompose()
		r, g, b := fg.RGB()
		if r < 0 || r != g || g != b {
			t.Fatal("unselected names should be neutral gray even while the shimmer is running")
		}
	}
	drawStageLabel(panel, area, at, "Storm", 15, true, -1)
	idle, _, _ := panel.row(y)[x].style.Decompose()
	if red, green, blue := idle.RGB(); red <= green || green <= blue {
		t.Fatal("the selected name should stay amber between shimmer passes")
	}
	drawStageLabel(panel, area, at, "Storm", 15, true, .3)
	first, bg, _ := panel.row(y)[x-2].style.Decompose()
	last, _, _ := panel.row(y)[x+2].style.Decompose()
	drawStageLabel(panel, area, at, "Storm", 15, true, .7)
	laterFirst, laterBG, _ := panel.row(y)[x-2].style.Decompose()
	laterLast, _, _ := panel.row(y)[x+2].style.Decompose()
	if first == laterFirst || last == laterLast || bg != stageInk || laterBG != bg ||
		panel.row(y)[x-3].style != tcell.StyleDefault {
		t.Fatal("the shimmer should move from left to right and only change text foreground")
	}
}

func TestRobotSitsToLeftOfHomeEntries(t *testing.T) {
	m := initialModel()
	m.width, m.height = 80, 24
	m.selector.SetSize(m.width, m.height)
	menu := m.selector.MenuBounds()
	at := homeRobotBounds(menu)
	if at.Empty() || at.Min.Y < menu.Min.Y || at.Max.Y > menu.Max.Y || at.Overlaps(menu) {
		t.Fatalf("caught an unexpected robot position %v relative to menu %v", at, menu)
	}
	start := m.homeWireOrigin(at)
	desired := (7*menu.Min.X + 4) / 8
	if center := at.Min.X + at.Dx()/2; center > desired || menu.Min.X-1-start.X < 2*homeWireMinimum {
		t.Fatalf("invalid seven-eighths position or wire clearance: %v, %v", at, start)
	}
}
