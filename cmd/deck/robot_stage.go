package main

import (
	"errors"
	"image"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/views"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const stageDuration = 440 * time.Millisecond
const stageFrame = 16 * time.Millisecond
const stageGrabTime = 160 * time.Millisecond
const stageShimmerTime = 540 * time.Millisecond
const stageFirstRepeatWait = 520 * time.Millisecond
const stageRepeatReleaseWait = 135 * time.Millisecond

var (
	stageInk   = tcell.NewHexColor(0x17151b)
	stageTitle = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xffbd95)).Bold(true)
	stageMuted = tcell.StyleDefault.Foreground(tcell.NewHexColor(0xb5a5bd))
)

type robotStage struct {
	screen    tcell.Screen
	settings  robot.Selection
	designs   []robot.Design
	selected  int
	slide     stageSlide
	grab      stageGrab
	arrow     stageArrow
	shine     time.Time
	blink     robot.Blink
	timer     *time.Timer
	board     *robotBoard
	boardOnly bool
	initialID string
	notice    string
}

func (v *robotStage) Metadata() views.Metadata {
	return views.Metadata{ID: robotStageID, NameEn: "Robot Stage", NameZh: "机器人展台"}
}

func (v *robotStage) Init(screen tcell.Screen) error {
	v.screen = screen
	v.settings = robot.Load()
	v.designs = v.settings.Designs()
	v.focus(v.settings.Active().ID)
	if v.initialID != "" {
		v.focus(v.initialID)
	}
	v.screen.EnableMouse(tcell.MouseDragEvents)
	v.screen.HideCursor()
	return nil
}

func (v *robotStage) focus(id string) {
	for i, d := range v.designs {
		if d.ID == id {
			v.selected = i
			return
		}
	}
	v.selected = 0
}

func (v *robotStage) Cleanup() error {
	v.stop()
	v.screen.DisableMouse()
	return nil
}

func (v *robotStage) stop() {
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
}

func (v *robotStage) wakeAfter(delay time.Duration) {
	v.stop()
	if delay > 0 {
		screen := v.screen
		v.timer = time.AfterFunc(delay, func() { _ = screen.PostEvent(tcell.NewEventInterrupt(v)) })
	}
}

func (v *robotStage) HandleEvent(event tcell.Event) error {
	if resize, ok := event.(*tcell.EventResize); ok && resize != nil {
		v.screen.Sync()
		return nil
	}
	if v.board != nil {
		previous := v.board
		err := v.handleBoard(event)
		if err == nil && v.boardOnly && v.board == nil {
			v.board = previous
			return errors.New("back")
		}
		return err
	}
	key, ok := event.(*tcell.EventKey)
	if !ok {
		return nil
	}
	switch key.Key() {
	case tcell.KeyEscape:
		return errors.New("back")
	case tcell.KeyLeft, tcell.KeyRight:
		step := 1
		if key.Key() == tcell.KeyLeft {
			step = -1
		}
		w, h := v.screen.Size()
		v.move(step, time.Now(), standaloneStageArea(w, h))
	case tcell.KeyEnter:
		v.selectCurrent()
	case tcell.KeyRune:
		if key.Rune() == 'b' || key.Rune() == 'B' {
			v.notice = ""
			v.board = newRobotBoard(v.designs[v.selected])
		}
	}
	return nil
}

func (v *robotStage) selectCurrent() bool {
	settings := v.settings
	settings.ID = v.designs[v.selected].ID
	if err := settings.Save(); err != nil {
		v.notice = robotText("Could not save the robot: ", "机器人保存失败：") + err.Error()
		return false
	}
	v.settings = settings
	v.notice = robotText("Selected for Home and context menus.", "已设为首页和右键菜单的机器人。")
	return true
}

func (v *robotStage) move(step int, now time.Time, area image.Rectangle) {
	offset, _ := v.offsetAt(now)
	target := offset - float64(step)
	pending := v.arrow.direction != 0
	v.arrow = stageArrow{direction: step, last: now, repeating: pending && v.arrow.direction == step}
	// Keep repeated movement within the visible candidates while the rail is still.
	if pending && math.Abs(target) > math.Abs(offset) && !stageBounds(area, -target, stageSpacing(area.Dx())).In(area) {
		return
	}
	grip := v.grab.at(now, -offset)
	v.selected = (v.selected + step + len(v.designs)) % len(v.designs)
	v.slide = stageSlide{from: target}
	v.grab = stageGrab{}
	if codexchat.MotionEnabled() {
		v.grab = stageGrab{from: grip, start: now}
		v.shine = now
	}
	v.notice = ""
}

type stageArrow struct {
	direction int
	last      time.Time
	repeating bool
}

func (v *robotStage) advanceArrow(now time.Time, down, known, motion bool) bool {
	if v.arrow.direction == 0 || now.Before(v.grab.start.Add(stageGrabTime)) {
		return false
	}
	wait := stageFirstRepeatWait
	if v.arrow.repeating {
		wait = stageRepeatReleaseWait
	}
	if (known && down) || (!known && now.Sub(v.arrow.last) < wait) {
		return false
	}
	v.arrow = stageArrow{}
	if motion {
		v.slide.start = now
		v.shine = now
	} else {
		v.slide = stageSlide{}
	}
	return true
}

func (v *robotStage) tickArrow(now time.Time, motion bool) {
	if v.arrow.direction != 0 {
		down, known := stageArrowDown(v.arrow.direction)
		v.advanceArrow(now, down, known, motion)
	}
}

func (v *robotStage) offsetAt(now time.Time) (float64, bool) {
	if v.arrow.direction != 0 {
		return v.slide.from, false
	}
	return v.slide.at(now)
}

func (v *robotStage) shimmerAt(now time.Time) float64 {
	age := now.Sub(v.shine)
	if v.shine.IsZero() || age < 0 || age >= stageShimmerTime {
		return -1
	}
	return float64(age) / float64(stageShimmerTime)
}

func standaloneStageArea(w, h int) image.Rectangle {
	return image.Rect(0, 3, w, max(4, h-4))
}

func stageName(screen tcell.Screen, w, y int, name string, style tcell.Style) {
	if y >= 0 && w > 0 {
		textwidth.DrawCentered(screen, w, y, textwidth.Truncate(name, w-2), style)
	}
}

func (v *robotStage) Render() error {
	v.screen.Clear()
	defer v.screen.Show()
	w, h := v.screen.Size()
	if w < 15 || h < 8 {
		v.stop()
		textwidth.Draw(v.screen, 0, 0, textwidth.Truncate(robotText("Enlarge the terminal · Esc Back", "请放大终端 · Esc 返回"), w), stageMuted)
		return nil
	}
	if v.board != nil {
		v.renderBoard(w, h)
		return nil
	}
	now := time.Now()
	motion := codexchat.MotionEnabled()
	blink := v.blink.Advance(now, motion)
	v.tickArrow(now, motion)
	offset, changing := v.offsetAt(now)
	shine := -1.0
	if motion {
		shine = v.shimmerAt(now)
	}
	delay := time.Duration(0)
	if next := v.blink.Next(); next.After(now) {
		delay = next.Sub(now)
	}
	if changing || shine >= 0 {
		delay = stageFrame
	} else if v.arrow.direction != 0 {
		// Keep checking for release while the stationary stage has no frames to draw.
		delay = 40 * time.Millisecond
	}
	v.wakeAfter(delay)

	s := v.screen
	stageName(s, w, 1, robotText("Robot Stage", "机器人展台"), stageTitle)
	v.drawCarouselFrame(v.screen, standaloneStageArea(w, h), image.Rect(0, 0, w, h), offset, blink, false, stageTransition{}, shine)
	if v.notice != "" {
		stageName(s, w, h-3, v.notice, stageMuted)
	}
	stageName(s, w, h-1, robotText("← → Browse · Enter Select · B Drawing board · Esc Back", "← → 切换 · Enter 选用 · B 画板 · Esc 返回"), stageMuted)
	return nil
}

type stageSlide struct {
	from  float64
	start time.Time
}

type stageGrab struct {
	from  stageGripPose
	start time.Time
}

type stageGripPose struct {
	offset, lift float64
}

func (g stageGrab) at(now time.Time, target float64) stageGripPose {
	if g.start.IsZero() || !now.Before(g.start.Add(stageGrabTime)) {
		return stageGripPose{offset: target}
	}
	t := max(0, float64(now.Sub(g.start))/float64(stageGrabTime))
	travel := visual.EaseInOutCubic((t - .1) / .8)
	lift := g.from.lift + (1-g.from.lift)*visual.EaseInOutCubic(t/.28)
	lift *= 1 - visual.EaseInOutCubic((t-.58)/.42)
	return stageGripPose{offset: g.from.offset + (target-g.from.offset)*travel, lift: lift}
}

func (p stageGripPose) box(area image.Rectangle) image.Rectangle {
	at := stageBounds(area, p.offset, stageSpacing(area.Dx()))
	x := min(area.Max.X-1, max(area.Min.X, at.Min.X+at.Dx()/2))
	y := max(area.Min.Y-1, at.Min.Y-1-int(math.Round(2*p.lift)))
	width := at.Dx() + 2 + 2*int(math.Round(2*p.lift))
	legs := int(math.Round(float64(min(2, at.Dy())) * (1 - p.lift)))
	return image.Rect(x-width/2, y, x-width/2+width, y+1+legs)
}

func (s stageSlide) at(now time.Time) (float64, bool) {
	age := now.Sub(s.start)
	if s.start.IsZero() || age >= stageDuration {
		return 0, false
	}
	eased := visual.EaseInOutCubic(float64(age) / float64(stageDuration))
	return s.from * (1 - eased), true
}

func stageSpacing(width int) int { return max(17, min(23, (width-2)/3)) }

func stageSurface(area image.Rectangle) int {
	return max(area.Min.Y, area.Max.Y-3)
}

func stageBounds(area image.Rectangle, offset float64, spacing int) image.Rectangle {
	center := max(0, 1-math.Abs(offset))
	center = visual.EaseInOutCubic(center)
	edge := min(1, max(0, (float64(area.Dx())/2-math.Abs(offset*float64(spacing))+float64(spacing)/2)/float64(spacing)))
	sideWidth, centerWidth := min(12, spacing-3), min(26, spacing+3)
	maxWidth := max(1, min(area.Dx()-2, 2*(stageSurface(area)-area.Min.Y)*robot.Width/robot.Height))
	width := max(1, min(maxWidth, int(math.Round((float64(sideWidth)+float64(centerWidth-sideWidth)*center)*(.50+.50*edge)))))
	height := robot.UniformRows(width)
	x := area.Min.X + area.Dx()/2 + int(math.Round(offset*float64(spacing))) - width/2
	y := stageSurface(area) - height
	return image.Rect(x, y, x+width, y+height)
}

type carouselRobot struct {
	index  int
	offset float64
	at     image.Rectangle
}

func (v *robotStage) carouselAt(area image.Rectangle, offset float64, spacing int) []carouselRobot {
	half := float64(area.Dx())/(2*float64(spacing)) + .55
	start, end := int(math.Ceil(offset-half)), int(math.Floor(offset+half))
	cards := make([]carouselRobot, 0, end-start+1)
	for slot := start; slot <= end; slot++ {
		index := (v.selected + slot) % len(v.designs)
		if index < 0 {
			index += len(v.designs)
		}
		position := float64(slot) - offset
		at := stageBounds(area, position, spacing)
		if at.Overlaps(area) {
			cards = append(cards, carouselRobot{index, position, at})
		}
	}
	sort.SliceStable(cards, func(i, j int) bool { return math.Abs(cards[i].offset) > math.Abs(cards[j].offset) })
	return cards
}

type stageTransition struct {
	opening    bool
	phase      float64
	unrevealed float64
}

func (v *robotStage) drawCarouselFrame(screen robot.CellWriter, area, clip image.Rectangle, offset float64, blink, embedded bool, transition stageTransition, shine float64) {
	if area.Empty() || !transition.opening && transition.phase >= 1 {
		return
	}
	surface := stageSurface(area)
	paint := tcell.StyleDefault.Background(stageInk)
	spacing := stageSpacing(area.Dx())
	cards := v.carouselAt(area, offset, spacing)
	steps := v.stageSteps(cards, transition.phase)
	railLeft, railRight := stageRailEnds(area, cards, steps)
	var entered []float64
	var entryLeft, entryRight float64
	if transition.unrevealed > 0 {
		entered = v.stageSteps(cards, 1-transition.unrevealed)
		entryLeft, entryRight = stageRailEnds(area, cards, entered)
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		if embedded && y != surface {
			continue
		}
		for x := area.Min.X; x < area.Max.X; x++ {
			glyph, style := ' ', paint
			alpha := 0.0
			if y == surface {
				alpha = stageRailOpacity(x, area, railLeft, railRight, transition)
				if entered != nil {
					entry := stageTransition{opening: true, phase: 1 - transition.unrevealed}
					alpha = min(alpha, stageRailOpacity(x, area, entryLeft, entryRight, entry))
				}
			}
			if alpha > 0 {
				distance := math.Abs(float64(x-area.Min.X)/float64(max(1, area.Dx()-1))-.5) * 2
				color := visual.Mix(0x544057, 0xb67c73, 1-distance)
				glyph, style = '━', paint.Foreground(tcell.NewHexColor(int32(visual.Mix(0x17151b, color, alpha))))
			} else if embedded {
				continue
			}
			screen.SetContent(x, y, glyph, nil, style)
		}
	}
	for i, card := range cards {
		at := card.at
		d := v.designs[card.index]
		step := steps[i]
		playingEntry := transition.opening || (entered != nil && 1-entered[i] > steps[i])
		if transition.opening {
			step = 1 - step
		} else if entered != nil {
			step = max(step, 1-entered[i])
		}
		alpha := stageRobotOpacity(step)
		animated := d.Exit.Available()
		if playingEntry {
			animated = d.Entrance.Available()
		}
		if animated && step > 0 {
			drawPackMotion(screen, clip, area, at, d, step, playingEntry, false, stageInk)
			if step >= spiderWebPhase {
				continue
			}
		}
		if alpha < .035 {
			continue
		}
		dest := screen
		if alpha < 1 {
			dest = fadingStage{screen, alpha}
		}
		if !animated || step == 0 {
			robot.DrawUniform(dest, at, area, d, blink && math.Abs(card.offset) < .5, stageInk)
		}
		limit := spacing - 1
		if math.Abs(card.offset) < .5 {
			limit = min(area.Dx(), max(limit, at.Dx()))
		}
		selected := card.index == v.selected && math.Abs(card.offset+offset) < .001
		drawStageLabel(dest, area, at, d.Name(), limit, selected, shine)
	}
}

func (v *robotStage) stageSteps(cards []carouselRobot, progress float64) []float64 {
	steps := make([]float64, len(cards))
	spiderWeight := float64(max(3, len(cards)))
	weight := func(card carouselRobot) float64 {
		if v.designs[card.index].Exit.Available() {
			return spiderWeight
		}
		return 1
	}
	total := 0.0
	for _, card := range cards {
		total += weight(card)
	}
	remaining := progress * total
	for i, card := range cards {
		if remaining <= 0 {
			break
		}
		slot := weight(card)
		steps[i] = min(1, remaining/slot)
		remaining -= slot
	}
	return steps
}

func stageRobotOpacity(step float64) float64 {
	// Leave a short beat between this fade and the next robot.
	return 1 - visual.EaseInOutCubic(step/.62)
}

func stageRailEnds(area image.Rectangle, cards []carouselRobot, steps []float64) (left, right float64) {
	left, right = float64(area.Min.X), float64(area.Max.X)
	middle := (left + right) / 2
	for i, card := range cards {
		step := steps[i]
		if step == 0 {
			break
		}
		ease := visual.EaseInOutCubic(step)
		x := float64(card.at.Min.X) + float64(card.at.Dx())/2
		switch {
		case i == len(cards)-1:
			left += (middle - left) * ease
			right += (middle - right) * ease
		case x < middle:
			left += (min(middle, max(left, x)) - left) * ease
		default:
			right += (max(middle, min(right, x)) - right) * ease
		}
	}
	return left, right
}

func stageRailOpacity(x int, area image.Rectangle, left, right float64, transition stageTransition) float64 {
	if transition.phase == 0 || transition.phase == 1 {
		if (transition.phase == 1) == transition.opening {
			return 1
		}
		return 0
	}
	cell := float64(x) + .5
	const edgeSoftness = 2
	if transition.opening {
		return min(1, max(0, max(left-cell, cell-right)/edgeSoftness))
	}
	leftAlpha, rightAlpha := 1.0, 1.0
	if left > float64(area.Min.X) {
		leftAlpha = (cell - left) / edgeSoftness
	}
	if right < float64(area.Max.X) {
		rightAlpha = (right - cell) / edgeSoftness
	}
	return min(1, max(0, min(leftAlpha, rightAlpha)))
}

type fadingStage struct {
	target robot.CellWriter
	alpha  float64
}

func (f fadingStage) SetContent(x, y int, ch rune, combining []rune, style tcell.Style) {
	fg, bg, attr := style.Decompose()
	fade := func(c tcell.Color) tcell.Color {
		if c == tcell.ColorDefault {
			return c
		}
		return tcell.NewHexColor(int32(visual.Mix(0x17151b, visual.RGB(c.Hex()), f.alpha)))
	}
	f.target.SetContent(x, y, ch, combining, tcell.StyleDefault.Foreground(fade(fg)).Background(fade(bg)).Attributes(attr))
}

func drawStageLabel(screen robot.CellWriter, area, at image.Rectangle, label string, limit int, selected bool, shine float64) {
	if !at.In(area) {
		return
	}
	lines := stageLabelLines(label, limit)
	center := at.Min.X + at.Dx()/2
	y := stageSurface(area) + 1
	for _, line := range lines {
		width := textwidth.StringWidth(line)
		left := center - width/2
		if left < area.Min.X || left+width > area.Max.X {
			return
		}
	}
	if y+len(lines) > area.Max.Y {
		return
	}
	const selectedInk = 0xffbd63
	style := tcell.StyleDefault.Foreground(tcell.NewHexColor(0xa4a4a4)).Background(stageInk)
	if selected {
		style = style.Foreground(tcell.NewHexColor(selectedInk))
	}
	for i, line := range lines {
		width := textwidth.StringWidth(line)
		x := center - width/2
		if !selected || shine < 0 {
			drawStageText(screen, x, y+i, line, style)
			continue
		}
		front := float64(center-width/2) - 3 + shine*float64(width+6)
		for _, ch := range line {
			cells := max(1, textwidth.StringWidth(string(ch)))
			distance := math.Abs(float64(x) + float64(cells)/2 - front)
			light := max(0, 1-distance/3)
			fg := tcell.NewHexColor(int32(visual.Mix(selectedInk, 0xfff1c7, light)))
			screen.SetContent(x, y+i, ch, nil, style.Foreground(fg))
			x += cells
		}
	}
}

func stageLabelLines(label string, limit int) []string {
	if name, alias, ok := strings.Cut(label, " · "); ok {
		if textwidth.StringWidth(name) <= limit && textwidth.StringWidth(alias) <= limit {
			return []string{name, alias}
		}
		label = name + " " + alias
	}
	if textwidth.StringWidth(label) <= limit {
		return []string{label}
	}
	cut, wordBreak := 0, 0
	for index, ch := range label {
		if index == 0 {
			continue
		}
		first, rest := strings.TrimSpace(label[:index]), strings.TrimSpace(label[index:])
		if textwidth.StringWidth(first) > limit {
			break
		}
		if textwidth.StringWidth(rest) <= limit {
			cut = index
			if ch == ' ' {
				wordBreak = index
			}
		}
	}
	if wordBreak > 0 {
		cut = wordBreak
	}
	if cut == 0 {
		return nil
	}
	return []string{strings.TrimSpace(label[:cut]), strings.TrimSpace(label[cut:])}
}

func drawStageText(screen robot.CellWriter, x, y int, label string, style tcell.Style) {
	for _, ch := range label {
		screen.SetContent(x, y, ch, nil, style)
		x += max(1, textwidth.StringWidth(string(ch)))
	}
}

func lerpPoint(from, to image.Point, t float64) image.Point {
	return image.Pt(int(math.Round(float64(from.X)+float64(to.X-from.X)*t)), int(math.Round(float64(from.Y)+float64(to.Y-from.Y)*t)))
}

func stageLine(screen tcell.Screen, area image.Rectangle, from, to image.Point, style tcell.Style) {
	steps := max(abs(to.X-from.X), abs(to.Y-from.Y), 1)
	for i := 0; i <= steps; i++ {
		p := lerpPoint(from, to, float64(i)/float64(steps))
		if p.In(area) {
			screen.SetContent(p.X, p.Y, '·', nil, style)
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
