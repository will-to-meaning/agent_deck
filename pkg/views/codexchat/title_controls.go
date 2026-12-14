package codexchat

import (
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type titleHit struct {
	pane        *chat
	action      string
	x, y, width int
	disabled    bool
}

func (c *chat) agentIcon() (string, tcell.Color) {
	if c.agentKind() == core.SourceClaude {
		return "✳", tcell.NewHexColor(0xef996f)
	}
	return "◈", tcell.NewHexColor(0x62e4c1)
}

func fastBadge(active, tab bool, frame time.Time) (string, tcell.Color) {
	if !active {
		if tab {
			return "", inkColor(ink.Muted)
		}
		return "FAST", inkColor(ink.Muted)
	}
	label := "FAST ⚡"
	if tab {
		label = "⚡"
	}
	if !frame.IsZero() && frame.UnixMilli()%4600 < 140 {
		return label, tcell.NewHexColor(0xfff6b8)
	}
	return label, tcell.ColorGold
}

func (c *chat) drawTitleControls(p *paneScreen, width, left, right int, style tcell.Style) {
	draw := func(x int, text, action string, color tcell.Color, disabled bool) {
		size := textwidth.StringWidth(text)
		if x < 1 || size == 0 || x+size > width-1 {
			return
		}
		if disabled {
			color = inkColor(ink.Muted)
		}
		if p != nil {
			hit := titleHit{c, action, p.x + x, p.y + 1, size, disabled}
			p.controls = append(p.controls, hit)
			if !disabled && p.hover == hit {
				if action != "fast" {
					color = tcell.ColorWhite
				}
				if action == "close" {
					color = tcell.ColorRed
				}
			}
		}
		button := action == "restart" || action == "maximize" || action == "close"
		textwidth.Draw(c.screen, x, 1, text, style.Foreground(color).Bold(!button))
	}
	icon, color := c.agentIcon()
	draw(1, icon, "agent", color, false)
	model := c.model
	if c.pendingModel != "" && c.pendingModel != model {
		model = "→" + c.pendingModel
	}
	if model == "" {
		model = local("Model", "模型")
	}
	fast := c.fastSetting()
	active := fast != nil && *fast
	var frame time.Time
	if p != nil {
		frame = p.statusFrameAt
	}
	badge, tint := fastBadge(active, false, frame)
	const separator = " · "
	// Reserve the lightning even when off so the model and FAST stay put.
	badgeWidth := textwidth.StringWidth("FAST ⚡")
	showFast := fast != nil && left >= 3+textwidth.StringWidth("FAST")
	if left < 3+badgeWidth {
		badge = "FAST"
	}
	room := left - 4
	if showFast {
		room -= badgeWidth + textwidth.StringWidth(separator)
	}
	x := 3
	agent := c.agentKind().Label() + separator
	if textwidth.StringWidth(agent+model) <= room {
		draw(x, agent, "agent", color, false)
		x += textwidth.StringWidth(agent)
		room -= textwidth.StringWidth(agent)
	} else {
		model = strings.TrimPrefix(strings.TrimPrefix(model, "gpt-"), "claude-")
		if textwidth.StringWidth(model) > room && strings.Contains(model, "-") {
			model = strings.SplitN(model, "-", 2)[0]
		}
	}
	if room >= 3 {
		model = textwidth.Truncate(model, room)
		draw(x, model, "model", inkColor(ink.Text), false)
		x += textwidth.StringWidth(model)
		if showFast {
			textwidth.Draw(c.screen, x, 1, separator, style.Foreground(inkColor(ink.Muted)))
			x += textwidth.StringWidth(separator)
		}
	}
	if showFast && x < left {
		draw(x, badge, "fast", tint, c.agentKind() != core.SourceCodex)
	}
	const buttonPitch = 3
	x = width - buttonPitch
	draw(x, "×", "close", inkColor(ink.Text), c.busy())
	x -= buttonPitch
	box := "□"
	if p != nil && p.single {
		box = "▣"
	}
	if x >= right {
		draw(x, box, "maximize", inkColor(ink.Text), false)
	}
	if x-buttonPitch >= right+2 {
		x -= buttonPitch
		draw(x, "↻", "restart", inkColor(ink.Text), !c.canRestart())
	}
	mode := "◇ " + c.modeText()
	if c.autoApprove {
		mode = "◆ " + c.modeText()
	}
	if textwidth.StringWidth(mode) > x-right-2 {
		mode = strings.Fields(mode)[0]
	}
	if x-2-textwidth.StringWidth(mode) >= right {
		draw(x-2-textwidth.StringWidth(mode), mode, "mode", inkColor(ink.Muted), false)
	}
}

func (v *workspaceView) handleTitleMouse(e *tcell.EventMouse) bool {
	if !v.visualizationMouse || v.menu.kind != menuNone || v.selection.held || v.leftMouseDown || v.tokenDetails || v.closingAll {
		return false
	}
	x, y := e.Position()
	var hit titleHit
	for _, h := range v.titleHits {
		if y == h.y && x >= h.x && x < h.x+h.width {
			hit = h
			break
		}
	}
	v.titleHover = hit
	if e.Buttons() == tcell.Button1 {
		if v.titlePress.pane == nil {
			v.titlePress = hit
		}
		return v.titlePress.pane != nil
	}
	pressed := v.titlePress
	v.titlePress = titleHit{}
	if pressed.pane == nil {
		return false
	}
	if pressed != hit || hit.disabled || e.Buttons() != tcell.ButtonNone {
		return true
	}
	w := v.workspace
	index := slices.Index(w.tabs, hit.pane)
	if index < 0 {
		return true
	}
	c := hit.pane
	if hit.action == "close" && hit.y == 1 {
		v.closeWindow(index, true)
		return true
	}
	wasSidebar, wasOverview := w.sidebar, w.overview
	v.selectTabFromMouse(index)
	switch hit.action {
	case "close":
		v.closeSelectedWindow(index)
	case "restart":
		w.restart(index)
	case "maximize":
		if w.split {
			v.restoreSidebar, v.restoreOverview = wasSidebar, wasOverview
			w.split, w.sidebar = false, false
		} else {
			w.split, w.sidebar, w.overview = true, v.restoreSidebar, v.restoreOverview
			v.restoreSidebar, v.restoreOverview = false, false
		}
	case "agent":
		c.mu.Lock()
		v.message = c.agentKind().Label() + " · " + c.project + " · " + c.model
		c.mu.Unlock()
	case "mode":
		v.fanPane = index
		c.mu.Lock()
		selected := slices.Index(c.availableModes(), c.nextMode())
		c.mu.Unlock()
		v.openMenu(menuMode, max(0, selected))
	case "fast":
		c.mu.Lock()
		v.message = c.toggleTitleFast(true)
		c.mu.Unlock()
	case "model":
		v.slash = &slashMenu{pane: c, openedAt: time.Now()}
		if err := v.runSlash(slashCommand{name: hit.action}, ""); err != nil {
			v.message = err.Error()
		}
	}
	if v.menu.kind == menuModel || v.menu.kind == menuMode {
		v.fanOrigin = hit
		v.fanOrigin.x = x - hit.x // offset within the control, including after a resize
		v.titleHover = titleHit{}
	}
	return true
}

// Called with the session locked. Keep the composer usable during both RPCs.
func (c *chat) toggleTitleFast(load bool) string {
	var m slashMenu
	method, params := "thread/settings/update", map[string]any{"serviceTier": nil}
	tier := ""
	if fast := c.fastSetting(); fast == nil || !*fast {
		model := c.slashModel()
		tier = model.fastTier()
		if load && model.ID == "" && model.Model == "" {
			method, params = "model/list", nil
		} else if tier == "" {
			return local("This model does not report Fast support.", "当前模型未报告支持 Fast。")
		} else {
			params["serviceTier"] = tier
		}
	}
	if !c.slashRequest(&m, "titleFast", method, params) {
		return strings.Join(m.lines, " ")
	}
	c.slashValue = tier
	return ""
}
