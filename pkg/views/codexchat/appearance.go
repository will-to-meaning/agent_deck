package codexchat

import (
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

var (
	currentTheme = "ink"
	ink          = visual.Ink()
	baseStyle    = tcell.StyleDefault.Foreground(inkColor(ink.Text)).Background(inkColor(ink.Background))
	borderStyle  = baseStyle.Foreground(inkColor(ink.Border))
	focusStyle   = baseStyle.Foreground(inkColor(ink.Accent)).Bold(true)
	selectedTab  = focusStyle.Background(inkColor(ink.Selection))
	focusSweep   = visual.Sweep{Duration: 720 * time.Millisecond, Radius: 9}
)

func applyTheme(id string) {
	currentTheme = "ink"
	for _, theme := range visual.Themes() {
		if id == theme.ID {
			currentTheme = id
			break
		}
	}
	ink = visual.PaletteFor(currentTheme)
	baseStyle = tcell.StyleDefault.Foreground(inkColor(ink.Text)).Background(inkColor(ink.Background))
	borderStyle = baseStyle.Foreground(inkColor(ink.Border))
	focusStyle = baseStyle.Foreground(inkColor(ink.Accent)).Bold(true)
	selectedTab = focusStyle.Background(inkColor(ink.Selection))
	chartDim = baseStyle.Foreground(inkColor(ink.Muted))
}

func themeName(id string) string {
	switch id {
	case "black":
		return local("Classic black", "原版黑色")
	case "violet":
		return local("Violet", "暮紫")
	default:
		return local("Ink", "墨色")
	}
}

func inkColor(color visual.RGB) tcell.Color { return tcell.NewHexColor(int32(color)) }

func (v *workspaceView) scheduleFrame(elapsed time.Duration) {
	v.stopFrame()
	now := time.Now()
	clockDelay := now.Truncate(time.Second).Add(time.Second).Sub(now)
	var delay time.Duration
	switch left := v.modelToastUntil.Sub(now); {
	case left > 0:
		delay = left
		if !v.workspace.motionOff {
			delay = min(delay, 30*time.Millisecond)
		}
	case v.restoring != nil && v.restoring.pending != nil:
		delay = 80 * time.Millisecond
		if !v.workspace.motionOff {
			delay = 33 * time.Millisecond
		}
	case v.restoring != nil:
		delay = 16 * time.Millisecond
	case v.workspace.motionOff:
		// Only refresh the clock when animations are disabled.
	case v.transcriptAnimating || v.quotaBar.animating(now) || v.transcriptFlight.active(now) || v.tabMenu != nil && v.tabMenu.flight.active(now):
		delay = 16 * time.Millisecond
	case v.ctrlHintReady && len(v.workspace.tabs) > 1 && v.menu.kind == menuNone && !v.closingAll:
		delay = 40 * time.Millisecond
	case v.motion != nil:
		delay = 16 * time.Millisecond
	case v.closingAll:
		delay = 30 * time.Millisecond
	case v.menu.wrap.Active(now):
		delay = 16 * time.Millisecond
	case v.fanClosing() || v.menu.kind != menuNone:
		delay = 30 * time.Millisecond
	case len(v.workspace.tabs) == 0:
		delay = 180 * time.Millisecond
	case v.previewWindow() >= 0 && time.Since(v.menu.flashAt) < 640*time.Millisecond:
		delay = 40 * time.Millisecond
	case v.statusAnimating:
		delay = 40 * time.Millisecond
	case !v.workspace.overview && elapsed < focusSweep.Duration:
		delay = 40 * time.Millisecond
	}
	if delay <= 0 || clockDelay < delay {
		delay = clockDelay
	}
	if v.tabMenu == nil && v.selection.menu().bounds.width == 0 {
		v.menuBlink.Advance(now, false)
	} else if next := v.menuBlink.Next(); next.After(now) {
		delay = min(delay, next.Sub(now))
	}
	v.frameTimer = time.AfterFunc(delay, v.workspace.wake)
}

func (v *workspaceView) drawPaneFrame(bounds paneBounds, focused, flashing bool, elapsed time.Duration) {
	w, h := bounds.width, bounds.height
	length := 2*(w+h) - 4
	band := focusSweep.At(elapsed, length)
	if focused {
		band = (visual.Sweep{Duration: focusSweep.Duration, Radius: float64(length) / 11}).At(elapsed, length)
	}
	light := visual.RGB(0xb8ffc4)
	style := func(i int) tcell.Style {
		if !focused {
			return borderStyle
		}
		strength := band.Strength(i)
		if flashing {
			strength = 1
		}
		return baseStyle.Foreground(inkColor(visual.Mix(0x468d68, light, strength))).Bold(true)
	}
	set := func(x, y, i int, r rune) { v.screen.SetContent(bounds.x+x, bounds.y+y, r, nil, style(i)) }
	for x := 1; x < w-1; x++ {
		set(x, 0, x, '─')
		set(x, h-1, 2*(w-1)+h-1-x, '─')
	}
	for y := 1; y < h-1; y++ {
		set(w-1, y, w-1+y, '│')
		set(0, y, length-y, '│')
	}
	set(0, 0, 0, '╭')
	set(w-1, 0, w-1, '╮')
	set(w-1, h-1, w+h-2, '╯')
	set(0, h-1, 2*w+h-3, '╰')
}

func (v *workspaceView) stopFrame() {
	if v.frameTimer != nil {
		v.frameTimer.Stop()
		v.frameTimer = nil
	}
}

func (v *workspaceView) elapsed() time.Duration {
	if v.workspace.motionOff {
		return 0
	}
	return time.Since(v.focusSince)
}

func (v *workspaceView) drawSessionLoading(width, height int, elapsed time.Duration) {
	label := local("Loading sessions", "正在读取会话")
	size := textwidth.StringWidth(label)
	track := min(10, (width-size-10)/2)
	w := size + 2*track + 8
	x, y := (width-w)/2, height/2
	start := x + track + 4
	light := statusLight{base: flowCyan}
	if !v.workspace.motionOff {
		light.mark = '●'
		light.phase = elapsed.Seconds()
		light.age = light.phase
	}
	style := func(color visual.RGB) tcell.Style {
		return baseStyle.Foreground(inkColor(color)).Bold(true)
	}
	for col := range w {
		top, bottom := light.edges(col, w)
		a, b := '─', '─'
		switch col {
		case 0:
			a, b = '╭', '╰'
		case w - 1:
			a, b = '╮', '╯'
		}
		v.screen.SetContent(x+col, y-1, a, nil, style(top))
		v.screen.SetContent(x+col, y+1, b, nil, style(bottom))
		if col == 0 || col == w-1 {
			v.screen.SetContent(x+col, y, '│', nil, style(top))
		}
	}
	if !v.workspace.motionOff {
		light.eachBlock(track, ink.Background, func(i int, color visual.RGB) {
			v.screen.SetContent(start-3-i, y, '▪', nil, style(color))
			v.screen.SetContent(start+size+2+i, y, '▪', nil, style(color))
		})
	}
	col := 0
	for _, r := range label {
		color := light.color(float64(col) / float64(size))
		textwidth.Draw(v.screen, start+col, y, string(r), style(visual.Mix(color, ink.Text, .32)))
		col += textwidth.StringWidth(string(r))
	}
}

func (v *workspaceView) renderEmpty(width, height int, elapsed time.Duration, now time.Time) {
	screen := v.screen
	if v.restoring != nil {
		if v.restoring.pending != nil {
			v.drawSessionLoading(width, height, elapsed)
		}
		v.renderWorkspaceFooter(width, height-1, local("Opening windows…", "正在逐个打开窗口…"), now)
		return
	}
	v.renderWorkspaceHeader(width, local("Agent Workspace", "Agent 工作区"), "", "")
	w := min(54, width-6)
	x, y := (width-w)/2, (height-5)/2
	visual.Starfield(width-4, height-5, min(80, width*height/35), 37, elapsed, func(point visual.Speck) {
		px, py := point.X+2, point.Y+3
		if px >= x-1 && px <= x+w && py >= y-1 && py <= y+5 {
			return
		}
		color := visual.Mix(ink.Background, ink.Muted, point.Brightness)
		screen.SetContent(px, py, '·', nil, baseStyle.Foreground(inkColor(color)))
	})
	style := baseStyle.Background(inkColor(ink.Surface))
	edge := style.Foreground(inkColor(ink.Border))
	textwidth.Draw(screen, x, y, "╭"+strings.Repeat("─", w-2)+"╮", edge)
	for row := 1; row <= 3; row++ {
		textwidth.Draw(screen, x, y+row, "│"+strings.Repeat(" ", w-2)+"│", edge)
	}
	textwidth.Draw(screen, x, y+4, "╰"+strings.Repeat("─", w-2)+"╯", edge)
	catalog := []string{local("Open an agent session from Projects or Sessions", "在「项目」或「会话」中打开编程助手"), local("It will appear here as a tab.", "打开后，会话会显示在这里。")}
	for row, line := range catalog {
		textwidth.Draw(screen, x+3, y+1+row, textwidth.Truncate(line, w-6), style)
	}
	footer := local("F1 Options · Alt+M Motion · Esc Back", "F1 选项 · Alt+M 动效 · Esc 返回")
	if v.message != "" {
		footer = v.message
	}
	v.renderWorkspaceFooter(width, height-1, footer, now)
}

func paintRow(screen tcell.Screen, x, y, width int, style tcell.Style) {
	for col := range width {
		screen.SetContent(x+col, y, ' ', nil, style)
	}
}
