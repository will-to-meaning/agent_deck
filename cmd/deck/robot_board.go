package main

import (
	"image"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
)

type robotBoard struct {
	design        robot.Design
	closed        bool
	brush         byte
	cursor        image.Point
	template      bool
	templateIndex int
	canvas        image.Rectangle
	cellSize      image.Point
	zoom          int
	swatches      [6]image.Rectangle
	mouseDown     bool
	holding       bool
	last          image.Point
	past          []robot.Design
}

func newRobotBoard(template robot.Design) *robotBoard {
	board := &robotBoard{brush: 'R'}
	board.load(template)
	return board
}

func (b *robotBoard) load(template robot.Design) {
	defaults := robot.Blank()
	b.design = template.Clone()
	b.design.ID, b.design.En, b.design.Zh = defaults.ID, defaults.En, defaults.Zh
	for slot, color := range defaults.Palette {
		if _, ok := b.design.Palette[slot]; !ok {
			b.design.Palette[slot] = color
		}
	}
	b.closed = false
}

func (b *robotBoard) remember() {
	if len(b.past) == 32 {
		b.past = b.past[1:]
	}
	b.past = append(b.past, b.design.Clone())
}

func (b *robotBoard) active() []string {
	if b.closed {
		return b.design.Closed
	}
	return b.design.Open
}

func (b *robotBoard) paint(at image.Point, brush byte) {
	row := []byte(b.active()[at.Y])
	row[at.X] = brush
	b.active()[at.Y] = string(row)
}

func (b *robotBoard) autoBlink() bool {
	found := false
	closed := make([]string, robot.Height)
	for y, row := range b.design.Open {
		target := []byte(row)
		for x, slot := range target {
			if slot != 'E' {
				continue
			}
			if y > 0 && b.design.Open[y-1][x] == 'E' {
				target[x] = 'R'
			} else if y+1 < robot.Height && b.design.Open[y+1][x] == 'E' {
				target[x] = 'B'
				found = true
			}
		}
		closed[y] = string(target)
	}
	if found {
		b.remember()
		b.design.Closed = closed
		b.closed = true
	}
	return found
}

func (v *robotStage) handleBoard(event tcell.Event) error {
	b := v.board
	if mouse, ok := event.(*tcell.EventMouse); ok && !b.template {
		v.boardMouse(mouse)
		return nil
	}
	key, ok := event.(*tcell.EventKey)
	if !ok {
		return nil
	}
	if b.template {
		switch key.Key() {
		case tcell.KeyEscape:
			b.template = false
		case tcell.KeyLeft:
			b.templateIndex = (b.templateIndex + len(v.designs) - 1) % len(v.designs)
		case tcell.KeyRight:
			b.templateIndex = (b.templateIndex + 1) % len(v.designs)
		case tcell.KeyEnter:
			b.remember()
			b.load(v.designs[b.templateIndex])
			b.template = false
			v.notice = robotText("Template loaded.", "已载入模板。")
		}
		return nil
	}
	v.notice = ""
	switch key.Key() {
	case tcell.KeyEscape:
		v.board = nil
	case tcell.KeyLeft:
		b.cursor.X = max(0, b.cursor.X-1)
	case tcell.KeyRight:
		b.cursor.X = min(robot.Width-1, b.cursor.X+1)
	case tcell.KeyUp:
		b.cursor.Y = max(0, b.cursor.Y-1)
	case tcell.KeyDown:
		b.cursor.Y = min(robot.Height-1, b.cursor.Y+1)
	case tcell.KeyTab:
		b.closed = !b.closed
	case tcell.KeyEnter:
		b.remember()
		b.paint(b.cursor, b.brush)
	case tcell.KeyF2:
		v.saveBoard()
	case tcell.KeyCtrlZ:
		if len(b.past) > 0 {
			b.design = b.past[len(b.past)-1]
			b.past = b.past[:len(b.past)-1]
		}
	case tcell.KeyRune:
		switch key.Rune() {
		case ' ':
			b.remember()
			b.paint(b.cursor, b.brush)
		case '0', '1', '2', '3', '4', '5':
			b.brush = boardBrushes[key.Rune()-'0']
		case '+', '=':
			v.zoomBoard(1)
		case '-':
			v.zoomBoard(-1)
		case 't', 'T':
			b.template, b.templateIndex = true, v.selected
		case 'n', 'N':
			b.remember()
			b.load(robot.Blank())
		case 'b', 'B':
			if b.autoBlink() {
				v.notice = robotText("Closed frame generated.", "已生成闭眼帧。")
			} else {
				v.notice = robotText("Draw two vertical eye pixels in the open frame.", "请在睁眼帧里画两格高的眼睛。")
			}
		case 's', 'S':
			v.saveBoard()
		}
	}
	return nil
}

func (v *robotStage) saveBoard() {
	settings := v.settings
	d := v.board.design.Clone()
	settings.ID, settings.Custom = robot.CustomID, &d
	if err := settings.Save(); err != nil {
		v.notice = robotText("Could not save the robot: ", "机器人保存失败：") + err.Error()
		return
	}
	v.settings = settings
	v.designs = settings.Designs()
	v.focus(robot.CustomID)
	v.board = nil
	v.slide = stageSlide{}
	v.notice = robotText("Custom robot selected.", "已设为自定义机器人。")
}

func (v *robotStage) boardMouse(event *tcell.EventMouse) {
	b := v.board
	buttons := event.Buttons()
	x, y := event.Position()
	p := image.Pt(x, y)
	if buttons&(tcell.WheelUp|tcell.WheelDown) != 0 {
		if p.In(b.canvas.Inset(-1)) {
			delta := 1
			if buttons&tcell.WheelDown != 0 {
				delta = -1
			}
			v.zoomBoard(delta)
		}
		return
	}
	if buttons&tcell.ButtonPrimary == 0 && buttons&tcell.ButtonSecondary == 0 {
		b.holding, b.mouseDown = false, false
		return
	}
	fresh := !b.mouseDown
	b.mouseDown = true
	if fresh && buttons&tcell.ButtonPrimary != 0 {
		for i, swatch := range b.swatches {
			if p.In(swatch) {
				b.brush = boardBrushes[i]
				return
			}
		}
	}
	if !p.In(b.canvas) {
		b.holding = false
		return
	}
	p = p.Sub(b.canvas.Min)
	p.X /= b.cellSize.X
	p.Y /= b.cellSize.Y
	brush := b.brush
	if buttons&tcell.ButtonSecondary != 0 {
		brush = '.'
	}
	if !b.holding {
		b.remember()
		b.last = p
		b.holding = true
	}
	steps := max(abs(p.X-b.last.X), abs(p.Y-b.last.Y), 1)
	for i := 0; i <= steps; i++ {
		b.paint(lerpPoint(b.last, p, float64(i)/float64(steps)), brush)
	}
	b.last, b.cursor = p, p
}

const boardBrushes = ".REAMB"

func maxBoardZoom(w, h int) int {
	return max(1, min(3, (h-8)/robot.Height, (w-4)/(2*robot.Width)))
}

func (v *robotStage) zoomBoard(delta int) {
	w, h := v.screen.Size()
	limit := maxBoardZoom(w, h)
	b := v.board
	if b.zoom == 0 {
		b.zoom = limit
	}
	b.zoom = max(1, min(limit, b.zoom+delta))
}

func (v *robotStage) renderBoard(w, h int) {
	s, b := v.screen, v.board
	if b.template {
		v.stop()
		option := v.designs[b.templateIndex]
		stageName(s, w, 1, robotText("Load a robot template", "加载机器人模板"), stageTitle)
		area := image.Rect(1, 2, w-1, max(3, h-3))
		robot.DrawUniform(s, stageBounds(area, 0, stageSpacing(area.Dx())), area, option, false, stageInk)
		for i, line := range stageLabelLines(option.Name(), w-2) {
			stageName(s, w, h-3+i, line, stageTitle)
		}
		stageName(s, w, h-1, robotText("← → Browse · Enter Load · Esc Back", "← → 浏览 · Enter 载入 · Esc 返回"), stageMuted)
		return
	}
	if h < 18 || w < robot.Width+2 {
		v.stop()
		b.canvas = image.Rectangle{}
		b.swatches = [6]image.Rectangle{}
		stageName(s, w, 2, robotText("Enlarge the terminal to draw · Esc Back", "放大终端后绘制 · Esc 返回"), stageMuted)
		return
	}
	now := time.Now()
	blink := v.blink.Advance(now, codexchat.MotionEnabled())
	frame := robotText("Open eyes", "睁眼")
	if b.closed {
		frame = robotText("Closed eyes", "闭眼")
	}
	stageName(s, w, 1, robotText("Drawing Board", "画板")+" · "+frame, stageTitle)

	limit := maxBoardZoom(w, h)
	zoom := b.zoom
	if zoom == 0 {
		zoom = limit
	}
	zoom = min(zoom, limit)
	b.cellSize = image.Pt(max(1, min((w-2)/robot.Width, zoom*2+1)), zoom)
	size := image.Pt(robot.Width*b.cellSize.X, robot.Height*b.cellSize.Y)
	x := (w - size.X) / 2
	y := max(4, min((h-size.Y)/2, h-size.Y-4))
	b.canvas = image.Rect(x, y, x+size.X, y+size.Y)
	drawBoardFrame(s, b.canvas)
	drawBoardSwatches(s, b, w)
	drawEditableRobot(s, b)

	previewX := b.canvas.Max.X + 4
	if previewX+robot.Width <= w {
		textwidth.Draw(s, previewX, y, robotText("Blink preview", "眨眼预览"), stageMuted)
		robot.Draw(s, image.Rect(previewX, y+2, previewX+robot.Width, y+2+robot.Height/2), b.design, blink, stageInk)
		v.wakeAfter(v.blink.Next().Sub(now))
	} else {
		v.stop()
	}
	index := strings.IndexByte(boardBrushes, b.brush)
	brush := robotText("Eraser", "橡皮")
	switch b.brush {
	case 'R':
		brush = robotText("Body", "机身")
	case 'E':
		brush = robotText("Eyes", "眼睛")
	case 'A':
		brush = robotText("Accent", "辅色")
	case 'M':
		brush = robotText("Light", "亮色")
	case 'B':
		brush = robotText("Eyelid", "闭眼线")
	}
	status := robotText("Brush ", "画笔 ") + string(rune('0'+index)) + " · " + brush
	if color := b.design.Palette[string(b.brush)]; color != "" {
		status += " " + color
	}
	if v.notice != "" {
		status = v.notice
	}
	stageName(s, w, b.canvas.Max.Y+1, status, stageTitle)
	stageName(s, w, h-2, robotText("Tab Frame · B Blink frame · T Templates · N Blank", "Tab 切换帧 · B 生成闭眼 · T 载入模板 · N 空白"), stageMuted)
	stageName(s, w, h-1, robotText("Wheel / + − Zoom · Ctrl+Z Undo · S Save · Esc Back", "滚轮 / + − 缩放 · Ctrl+Z 撤销 · S 保存 · Esc 返回"), stageMuted)
}

func drawBoardFrame(screen tcell.Screen, canvas image.Rectangle) {
	edge := stageMuted.Background(stageInk)
	line := strings.Repeat("─", canvas.Dx())
	textwidth.Draw(screen, canvas.Min.X-1, canvas.Min.Y-1, "┌"+line+"┐", edge)
	textwidth.Draw(screen, canvas.Min.X-1, canvas.Max.Y, "└"+line+"┘", edge)
	for y := canvas.Min.Y; y < canvas.Max.Y; y++ {
		screen.SetContent(canvas.Min.X-1, y, '│', nil, edge)
		screen.SetContent(canvas.Max.X, y, '│', nil, edge)
	}
}

func drawBoardSwatches(screen tcell.Screen, b *robotBoard, w int) {
	width := min(5, max(1, (w-5)/len(boardBrushes)))
	start := (w - (width+1)*len(boardBrushes) + 1) / 2
	y := b.canvas.Min.Y - 2
	for i, slot := range []byte(boardBrushes) {
		x := start + i*(width+1)
		b.swatches[i] = image.Rect(x, y, x+width, y+1)
		style, glyph := robot.BoardPixel(b.design, slot, stageInk)
		for dx := 0; dx < width; dx++ {
			screen.SetContent(x+dx, y, glyph, nil, style)
		}
		_, bg, _ := style.Decompose()
		r, g, blue := bg.RGB()
		fg := tcell.ColorWhite
		if (r*3+g*6+blue)/10 > 144 {
			fg = tcell.NewHexColor(0x211822)
		}
		textStyle := tcell.StyleDefault.Foreground(fg).Background(bg).Bold(slot == b.brush)
		screen.SetContent(x+width/2, y, rune('0'+i), nil, textStyle)
		if slot == b.brush && x > 0 {
			screen.SetContent(x-1, y, '›', nil, stageTitle)
		}
	}
}

func drawEditableRobot(screen tcell.Screen, b *robotBoard) {
	for y, row := range b.active() {
		for x, slot := range []byte(row) {
			p := b.canvas.Min.Add(image.Pt(x*b.cellSize.X, y*b.cellSize.Y))
			surface := stageInk
			if (x+y)%2 == 0 {
				surface = tcell.NewHexColor(0x24212a)
			}
			style, glyph := robot.BoardPixel(b.design, slot, surface)
			for dy := 0; dy < b.cellSize.Y; dy++ {
				for dx := 0; dx < b.cellSize.X; dx++ {
					tileStyle, tileGlyph := style, glyph
					if slot == 'B' && dy < b.cellSize.Y-1 {
						tileGlyph = ' '
					}
					if x == b.cursor.X && y == b.cursor.Y && dx == b.cellSize.X/2 && dy == b.cellSize.Y/2 {
						_, bg, _ := style.Decompose()
						tileStyle = tcell.StyleDefault.Foreground(tcell.ColorWhite).Background(bg)
						tileGlyph = '▣'
					}
					screen.SetContent(p.X+dx, p.Y+dy, tileGlyph, nil, tileStyle)
				}
			}
		}
	}
}
