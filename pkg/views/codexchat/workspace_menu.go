package codexchat

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/views"
	visual "github.com/will-to-meaning/terminal_visuals"
)

// SessionPageRequest asks Deck to show the session list for this agent home.
type SessionPageRequest struct {
	Home     string
	Kind     core.SourceKind
	ReturnTo views.View
}

func (SessionPageRequest) Error() string { return "open agent session list" }

// ProjectPageRequest opens the project list for the current agent.
type ProjectPageRequest struct {
	Home     string
	Kind     core.SourceKind
	ReturnTo views.View
}

func (ProjectPageRequest) Error() string { return "open agent project list" }

type menuKind int

const (
	menuNone menuKind = iota
	menuRoot
	menuTheme
	menuModelScope
	menuModel
	menuModelText
	menuCloseWindow
	menuMode
	menuAutoApprove
	menuMotion
	menuToolCalls
	menuChatAppearance
	menuChatChoice
	menuLanguage
)

const (
	rootTheme = iota
	rootModel
	rootSessions
	rootProjects
	rootOpenNative
	rootRestart
	rootClose
	rootMode
	rootChatAppearance
	rootLanguage
	rootMotion
	rootTokenChart
	rootAutoApprove
	rootCloseAll
	rootRestartDeck
)

type workspaceMenu struct {
	kind             menuKind
	list             visual.OptionList
	wrap             visual.FanWrap
	allModels        bool
	claudeSlashModel bool
	window           int
	input            []rune
	flashAt          time.Time
	openedAt         time.Time
	notice           string
	chatSetting      int
}

type menuRow struct {
	label, detail string
	disabled      bool
	swatch        visual.RGB
}

var workspaceLanguages = []struct {
	id    i18n.Language
	label string
}{
	{i18n.LanguageEnglish, "English"},
	{i18n.LanguageChinese, "简体中文"},
}

func workspaceLanguageSelected() int {
	current := i18n.GetManager().GetCurrent()
	for i, choice := range workspaceLanguages {
		if choice.id == current {
			return i
		}
	}
	return 0
}

func (c *chat) busy() bool { return c.working || len(c.prompts) != 0 }

// canRestart is checked with the session lock held.
func (c *chat) canRestart() bool { return !c.closed && !c.busy() && !c.connecting }

type nativeAgentTarget struct {
	kind                     core.SourceKind
	home, project, sessionID string
}

// nativeAgentTarget reads the launch target with the session lock held.
func (c *chat) nativeAgentTarget() (nativeAgentTarget, bool) {
	target := nativeAgentTarget{kind: c.agentKind(), home: c.home, project: c.project, sessionID: c.sessionID}
	if c.used && c.threadID != "" {
		target.sessionID = c.threadID
	}
	return target, c.project != "" && c.canRestart()
}

func (v *workspaceView) handOffToNative(index int, launch func(core.Source, string, string) error) {
	c := v.workspace.tabs[index]
	c.mu.Lock()
	target, ok := c.nativeAgentTarget()
	if !ok {
		c.mu.Unlock()
		v.menu.notice = local("The window is not ready to open in a native agent.", "当前窗格暂时无法用原生 Agent 打开。")
		return
	}
	err := launch(core.SourceAt(target.kind, target.home), target.project, target.sessionID)
	if err == nil {
		c.closed = true
	}
	c.mu.Unlock()
	if err != nil {
		v.menu.notice = fmt.Sprintf(i18n.MsgLaunchFailed.Get(), target.kind.Label(), err)
		return
	}
	v.closeSelectedWindow(index)
}

func (w *workspace) restart(index int) bool {
	old := w.tabs[index]
	old.mu.Lock()
	if !old.canRestart() {
		old.mu.Unlock()
		return false
	}
	id := old.sessionID
	if old.used && old.threadID != "" {
		id = old.threadID
	}
	c := &chat{
		kind: old.kind, project: old.project, home: old.home, sessionID: id,
		model: old.model, desiredModel: old.desiredModel, models: old.models, modelProvider: old.modelProvider,
		modeOverride: old.modeOverride, modeReported: old.modeReported,
		connecting: true, keepItems: true, lastTurnStatus: old.lastTurnStatus, lastSubmittedTask: old.lastSubmittedTask,
		lastReferences: old.lastReferences, draftReferences: old.draftReferences,
		showToolCalls: old.showToolCalls, showTools: old.showTools,
		chartCollapsed: old.chartCollapsed, chart: old.chart,
		historyTimeline: old.historyTimeline,
		slashTitle:      old.slashTitle, slashPinned: old.slashPinned,
		autoApprove: old.autoApprove,
		items:       old.items, itemIndex: old.itemIndex, requests: make(map[string]string),
		draft: old.draft, cursor: old.cursor, scroll: old.scroll, followups: old.followups,
	}
	if old.pendingModel != "" {
		c.desiredModel = old.pendingModel
	}
	if c.desiredModel == "" {
		c.desiredModel = c.model
	}
	old.closed = true
	server := old.server
	old.mu.Unlock()
	w.tabs[index] = c
	w.active = index
	w.overview = false
	go func() {
		if server != nil {
			server.close()
		}
		c.connect("", w.wake)
	}()
	return true
}

func (v *workspaceView) openMenu(kind menuKind, selected int) {
	v.fanHits, v.fanHeld = nil, false
	if kind == menuRoot {
		v.fanOrigin = titleHit{}
		v.fanTrail = nil
		v.fanPane = -1
		if len(v.workspace.tabs) > 0 && !v.workspace.overview {
			v.fanPane = v.workspace.active
		}
	}
	now := time.Now()
	v.fanClosedAt = time.Time{}
	v.menu = workspaceMenu{kind: kind, list: visual.OptionList{Selected: selected}, openedAt: now}
	if kind == menuCloseWindow {
		v.menu.flashAt = now
	}
}

func (v *workspaceView) pushMenu(kind menuKind, selected int) {
	_, rows := v.menuRows()
	if v.tabMenu != nil && v.menu.kind == menuRoot {
		v.pinTabMenuRoot()
	}
	v.fanTrail = append(v.fanTrail, fanParent{menu: v.menu, rows: rows})
	v.openMenu(kind, selected)
}

func (v *workspaceView) finishMenuChoice() {
	if v.tabMenu == nil {
		v.closeMenu()
		return
	}
	for v.menu.kind != menuRoot {
		v.popMenu()
	}
}

func (v *workspaceView) menuTarget() int {
	if v.fanPane >= 0 && v.fanPane < len(v.workspace.tabs) {
		return v.fanPane
	}
	return v.workspace.active
}

func (v *workspaceView) popMenu() {
	v.fanHits, v.fanHeld = nil, false
	v.restoreTheme()
	if n := len(v.fanTrail); n > 0 {
		v.menu = v.fanTrail[n-1].menu
		v.fanTrail = v.fanTrail[:n-1]
		return
	}
	if v.fanOrigin.pane != nil {
		v.closeMenu()
		return
	}
	v.openMenu(menuRoot, 0)
}

func (v *workspaceView) restoreTheme() {
	if v.themeBefore != "" {
		applyTheme(v.themeBefore)
		v.themeBefore = ""
	}
}

func (v *workspaceView) closeMenu() {
	v.fanOrigin, v.fanHits, v.fanHeld = titleHit{}, nil, false
	v.restoreTheme()
	if v.menu.kind == menuRoot && v.tabMenu == nil && !v.workspace.motionOff {
		v.fanClosedAt, v.fanClosedSelection = time.Now(), v.menu.list.Selected
	}
	v.tabMenu = nil
	v.menu = workspaceMenu{}
	v.fanTrail = nil
}

func (v *workspaceView) previewWindow() int {
	if v.tabMenu != nil {
		return -1
	}
	var index int
	switch v.menu.kind {
	case menuCloseWindow:
		index = v.menu.list.Selected
	case menuModel, menuModelText:
		index = v.menu.window
	default:
		return -1
	}
	if index < 0 || index >= len(v.workspace.tabs) {
		return -1
	}
	return index
}

func (v *workspaceView) menuRows() (string, []menuRow) {
	w := v.workspace
	switch v.menu.kind {
	case menuRoot:
		return local("Workspace options", "工作区选项"), v.rootMenuRows()
	case menuChatAppearance:
		values := w.chatAppearance
		rows := make([]menuRow, 0, len(chatSettings)+1)
		for _, setting := range chatSettings {
			choice := setting.choices[setting.selected(values)]
			rows = append(rows, menuRow{label: setting.label(), detail: choice.label(), swatch: setting.swatch(choice)})
		}
		details := menuRow{label: local("Show details", "显示细节"), disabled: v.fanPane < 0}
		if !details.disabled {
			c := w.tabs[v.fanPane]
			c.mu.Lock()
			details.detail = local("Off", "关")
			if c.showToolCalls {
				details.detail = local("On", "开")
			}
			c.mu.Unlock()
		}
		return local("Chat appearance", "聊天界面"), append(rows, details)
	case menuChatChoice:
		setting := chatSettings[v.menu.chatSetting]
		rows := make([]menuRow, len(setting.choices))
		saved := setting.selected(w.chatAppearance)
		for i, choice := range setting.choices {
			rows[i].label = choice.label()
			rows[i].swatch = setting.swatch(choice)
			if i == saved {
				rows[i].detail = "✓"
			}
		}
		return setting.label(), rows
	case menuLanguage:
		rows := make([]menuRow, len(workspaceLanguages))
		for i, choice := range workspaceLanguages {
			rows[i].label = choice.label
		}
		rows[workspaceLanguageSelected()].detail = "✓"
		return local("Language", "语言"), rows
	case menuMode:
		var rows []menuRow
		for _, mode := range w.tabs[v.fanPane].availableModes() {
			rows = append(rows, menuRow{label: mode.label()})
		}
		return local("Work mode", "工作模式"), rows
	case menuMotion:
		rows := []menuRow{{label: local("Off", "关")}, {label: local("On", "开")}}
		rows[w.motionChoice()].detail = "✓"
		return local("Workspace motion", "工作区动效"), rows
	case menuAutoApprove, menuToolCalls:
		c := w.tabs[v.fanPane]
		c.mu.Lock()
		enabled := c.autoApprove
		title := local("Auto-approve operations", "自动同意操作")
		if v.menu.kind == menuToolCalls {
			enabled = c.showToolCalls
			title = local("Show details", "显示细节")
		}
		c.mu.Unlock()
		rows := []menuRow{{label: local("Off", "关")}, {label: local("On", "开")}}
		current := 0
		if enabled {
			current = 1
		}
		rows[current].detail = "✓"
		return title, rows
	case menuTheme:
		var rows []menuRow
		for _, theme := range visual.Themes() {
			row := menuRow{label: themeName(theme.ID), swatch: visual.PaletteFor(theme.ID).Accent}
			if v.themeBefore == theme.ID {
				row.detail = "✓"
			}
			rows = append(rows, row)
		}
		return local("Theme", "主题"), rows
	case menuModelScope:
		return local("Window model", "窗口模型"), []menuRow{{label: local("Current window", "当前窗口"), disabled: v.fanPane < 0}, {label: local("All windows", "所有窗口")}}
	case menuCloseWindow:
		rows := make([]menuRow, 0, len(w.tabs))
		for i, c := range w.tabs {
			c.mu.Lock()
			status := c.status().text
			blocked := c.busy()
			c.mu.Unlock()
			rows = append(rows, menuRow{label: fmt.Sprintf("%d  %s", i+1, filepath.Base(c.project)), detail: status, disabled: blocked})
		}
		return local("Close window", "关闭窗口"), rows
	case menuModel, menuModelText:
		c := w.tabs[v.menu.window]
		c.mu.Lock()
		defer c.mu.Unlock()
		title := local("Model · ", "模型 · ") + filepath.Base(c.project)
		if v.menu.kind == menuModelText {
			return title, []menuRow{{label: "› " + string(v.menu.input)}}
		}
		rows := []menuRow{{label: local("Enter a model ID…", "手动输入模型 ID…")}}
		models := slices.Clone(c.models)
		if c.agentKind() == core.SourceCodex && !slices.Contains(models, core.GPT63Astra) {
			models = append(models, core.GPT63Astra)
		}
		if c.agentKind() == core.SourceClaude && len(models) == 0 {
			models = []string{"sonnet", "opus", "haiku"}
		}
		for _, id := range []string{c.model, c.pendingModel} {
			if id != "" && !slices.Contains(models, id) {
				models = append(models, id)
			}
		}
		for _, id := range models {
			detail := ""
			switch {
			case id == c.model:
				detail = local("Current", "当前")
			case id == c.pendingModel:
				detail = local("Pending restart", "待重启")
			}
			rows = append(rows, menuRow{label: id, detail: detail})
		}
		return title, rows
	}
	return "", nil
}

func (v *workspaceView) opensSubmenu() bool {
	switch v.menu.kind {
	case menuRoot:
		switch v.menu.list.Selected {
		case rootTheme, rootModel, rootMode, rootAutoApprove, rootChatAppearance, rootLanguage, rootMotion:
			return true
		case rootClose:
			return v.fanPane < 0
		}
	case menuModelScope, menuChatAppearance:
		return true
	case menuModel:
		return v.menu.list.Selected == 0
	}
	return false
}

func (v *workspaceView) handleMenu(event *tcell.EventKey) error {
	w := v.workspace
	m := &v.menu
	key := event.Key()
	if isArrow(key) {
		_, rows := v.menuRows()
		arrow := map[tcell.Key]visual.FanDirection{
			tcell.KeyLeft: visual.FanLeft, tcell.KeyRight: visual.FanRight,
			tcell.KeyUp: visual.FanUp, tcell.KeyDown: visual.FanDown,
		}[key]
		switch v.menuDirection(rows).Action(arrow) {
		case visual.FanPrevious:
			key = tcell.KeyUp
		case visual.FanNext:
			key = tcell.KeyDown
		case visual.FanEnter:
			if !v.opensSubmenu() {
				return nil
			}
			key = tcell.KeyEnter
		case visual.FanBack:
			key = tcell.KeyEscape
		}
	}
	if event.Key() == tcell.KeyF1 {
		v.closeMenu()
		return nil
	}
	if key == tcell.KeyEscape {
		switch m.kind {
		case menuRoot:
			v.closeMenu()
		default:
			v.popMenu()
		}
		return nil
	}
	if m.kind == menuModelText {
		switch event.Key() {
		case tcell.KeyRune:
			if len(m.input) < 160 && !unicode.IsControl(event.Rune()) {
				m.input = append(m.input, event.Rune())
			}
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			m.input = m.input[:max(len(m.input)-1, 0)]
		case tcell.KeyEnter:
			id := strings.TrimSpace(string(m.input))
			if id == "" || strings.ContainsFunc(id, unicode.IsSpace) {
				m.notice = local("Enter a model ID without spaces.", "请输入不带空格的模型 ID。")
			} else {
				v.stageModel(m.window, id)
			}
		}
		return nil
	}
	_, rows := v.menuRows()
	switch key {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
		delta := map[tcell.Key]int{tcell.KeyUp: -1, tcell.KeyDown: 1, tcell.KeyPgUp: -5, tcell.KeyPgDn: 5}[key]
		previous := m.list.Selected
		m.list.Move(len(rows), delta)
		now := time.Now()
		m.notice = ""
		if m.kind == menuCloseWindow && previous != m.list.Selected {
			m.flashAt = now
		}
		m.wrap = visual.FanWrap{}
		if !w.motionOff && previous != m.list.Selected && (previous+delta < 0 || previous+delta >= len(rows)) {
			m.wrap = visual.FanWrap{From: previous, To: m.list.Selected, Started: now}
		}
		if m.kind == menuTheme {
			applyTheme(visual.Themes()[m.list.Selected].ID)
		}
	case tcell.KeyEnter:
		i := m.list.Selected
		if i < 0 || i >= len(rows) {
			return nil
		}
		if rows[i].disabled {
			m.notice = local("Unavailable while a window is working or connecting.", "窗口正在工作或连接，暂时无法执行。")
			if m.kind == menuRoot {
				m.notice = local("Open a session first.", "请先打开一个会话。")
				switch {
				case i == rootCloseAll:
					m.notice = closeAllBlocked()
				case i == rootRestartDeck:
					m.notice = local("Finish active turns or forms before restarting Deck.", "请先结束正在运行的任务或处理待填写的表单，再重启 Deck。")
				case len(w.tabs) > 0 && (i == rootAutoApprove || i == rootRestart && v.fanPane < 0):
					m.notice = local("Focus a window with F4 or F5.", "请按 F4 或 F5 选中一个窗口。")
				case len(w.tabs) > 0 && i == rootOpenNative:
					m.notice = local("Focus an idle window before opening its native agent.", "请先选中空闲窗格，再打开原生 Agent。")
				case i == rootRestart && len(w.tabs) > 0:
					m.notice = local("This window cannot be restarted right now.", "当前窗口暂时无法重启。")
				}
			}
			return nil
		}
		switch m.kind {
		case menuRoot:
			switch i {
			case rootTheme:
				v.themeBefore = currentTheme
				v.pushMenu(menuTheme, slices.IndexFunc(visual.Themes(), func(t visual.Theme) bool { return t.ID == currentTheme }))
			case rootModel:
				scope := 0
				if v.fanPane < 0 {
					scope = 1
				}
				v.pushMenu(menuModelScope, scope)
			case rootSessions, rootProjects:
				source := core.CurrentSource()
				home, kind := source.Dir(), source.Kind()
				v.returnPane, v.returnOverview = nil, w.overview
				if len(w.tabs) > 0 {
					v.returnPane = w.tabs[w.active]
					target := w.tabs[v.menuTarget()]
					if target.home != "" {
						home, kind = target.home, target.agentKind()
					}
				}
				if i == rootProjects {
					return ProjectPageRequest{Home: home, Kind: kind, ReturnTo: v}
				}
				return SessionPageRequest{Home: home, Kind: kind, ReturnTo: v}
			case rootOpenNative:
				v.handOffToNative(v.menuTarget(), core.OpenNativeAgent)
			case rootRestart:
				active, overview := w.active, w.overview
				if w.restart(v.fanPane) {
					if v.tabMenu != nil {
						w.active, w.overview = active, overview
					}
					v.closeMenu()
					v.focusSince = time.Now()
				} else {
					m.notice = local("This window cannot be restarted right now.", "当前窗口暂时无法重启。")
				}
			case rootClose:
				if v.fanPane < 0 {
					v.pushMenu(menuCloseWindow, w.active)
				} else {
					v.closeSelectedWindow(v.fanPane)
				}
			case rootMotion:
				v.pushMenu(menuMotion, w.motionChoice())
			case rootAutoApprove:
				c := w.tabs[v.fanPane]
				c.mu.Lock()
				selected := 0
				if c.autoApprove {
					selected = 1
				}
				c.mu.Unlock()
				v.pushMenu(menuAutoApprove, selected)
			case rootChatAppearance:
				v.pushMenu(menuChatAppearance, 0)
			case rootLanguage:
				v.pushMenu(menuLanguage, workspaceLanguageSelected())
			case rootMode:
				c := w.tabs[v.fanPane]
				c.mu.Lock()
				selected := slices.Index(c.availableModes(), c.nextMode())
				c.mu.Unlock()
				v.pushMenu(menuMode, max(0, selected))
			case rootTokenChart:
				index := v.menuTarget()
				v.closeMenu()
				v.toggleTokenChart(index)
			case rootRestartDeck:
				v.closeMenu()
				return ErrRestartDeck
			case rootCloseAll:
				w.beforeCloseAll = w.snapshot()
				v.closeMenu()
				v.fanClosedAt = time.Time{}
				v.closingAll = true
				w.overview = false
				return v.advanceCloseAll()
			}
		case menuMotion:
			v.setMotion(i == 1)
			v.popMenu()
		case menuAutoApprove:
			c := w.tabs[v.fanPane]
			c.mu.Lock()
			c.setAutoApprove(i == 1)
			c.mu.Unlock()
			v.popMenu()
		case menuToolCalls:
			c := w.tabs[v.fanPane]
			c.mu.Lock()
			c.setToolCalls(i == 1)
			c.mu.Unlock()
			v.popMenu()
		case menuChatAppearance:
			if i == len(chatSettings) {
				c := w.tabs[v.fanPane]
				c.mu.Lock()
				visible := c.showToolCalls
				c.mu.Unlock()
				selected := 0
				if visible {
					selected = 1
				}
				v.pushMenu(menuToolCalls, selected)
				return nil
			}
			v.pushMenu(menuChatChoice, chatSettings[i].selected(w.chatAppearance))
			v.menu.chatSetting = i
		case menuChatChoice:
			setting := chatSettings[m.chatSetting]
			value := setting.choices[i].id
			values := maps.Clone(w.chatAppearance)
			if values == nil {
				values = make(map[string]string)
			}
			if value == "" {
				delete(values, setting.key)
			} else {
				values[setting.key] = value
			}
			if err := core.GetConfig().SetWorkspaceChat(values); err != nil {
				m.notice = err.Error()
				return nil
			}
			w.chatAppearance = values
			v.popMenu()
		case menuLanguage:
			language := workspaceLanguages[i].id
			if err := core.GetConfig().SetLanguage(string(language)); err != nil {
				m.notice = err.Error()
				return nil
			}
			i18n.GetManager().SetLanguage(language)
			v.popMenu()
			if v.tabMenu != nil {
				v.tabMenu.root = tabMenuLayout{}
				v.tabMenu.flight = transcriptFlight{}
				v.tabMenu.animated = menuRoot
			}
		case menuMode:
			c := w.tabs[v.fanPane]
			c.mu.Lock()
			c.modeOverride = c.availableModes()[i]
			c.mu.Unlock()
			v.finishMenuChoice()
		case menuTheme:
			id := visual.Themes()[i].ID
			applyTheme(id)
			v.themeBefore = ""
			if err := core.GetConfig().UpdateDisplay(func(d *core.DisplayConfig) { d.WorkspaceTheme = id }); err != nil {
				v.message = err.Error()
			}
			v.popMenu()
		case menuModelScope:
			index := v.menuTarget()
			c := w.tabs[index]
			c.mu.Lock()
			if c.ready && c.server != nil && len(c.models) == 0 {
				params := map[string]any{"limit": 100}
				if c.modelProvider != "" {
					params["modelProvider"] = c.modelProvider
				}
				c.request("model/list", params)
			}
			c.mu.Unlock()
			v.pushMenu(menuModel, 0)
			v.menu.window = index
			v.menu.allModels = i == 1
		case menuModel:
			if i == 0 {
				window, all, claudeSlash := m.window, m.allModels, m.claudeSlashModel
				v.pushMenu(menuModelText, 0)
				v.menu.window = window
				v.menu.allModels = all
				v.menu.claudeSlashModel = claudeSlash
			} else {
				v.stageModel(m.window, rows[i].label)
			}
		case menuCloseWindow:
			v.closeSelectedWindow(i)
		}
	}
	return nil
}

func (v *workspaceView) stageModel(index int, id string) {
	w := v.workspace
	if v.menu.claudeSlashModel {
		v.finishMenuChoice()
		v.selectClaudeModel(w.tabs[index], id)
		return
	}
	active, overview := w.active, w.overview
	all := v.menu.allModels
	v.finishMenuChoice()
	deferred := 0
	for i, c := range w.tabs {
		if !all && i != index {
			continue
		}
		c.mu.Lock()
		c.pendingModel = id
		c.restartAfterConnect = c.connecting && !c.busy()
		c.mu.Unlock()
		if !w.restart(i) {
			deferred++
		}
	}
	w.active, w.overview = active, overview
	if v.tabMenu != nil {
		v.tabMenu.pane = w.tabs[v.fanPane]
	}
	if deferred > 0 {
		v.modelToast = fmt.Sprintf(local("%d window(s): model applies on restart", "%d 个窗口将在下次重启时应用新模型"), deferred)
		v.modelToastUntil = time.Now().Add(time.Second)
	}
}
