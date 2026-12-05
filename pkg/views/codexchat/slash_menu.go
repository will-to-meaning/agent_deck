package codexchat

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

type slashCommand struct {
	name, en, zh, usage string
	codex, desktop      bool
	promptPath          string
}

var slashCommands = []slashCommand{
	{name: "plan", en: "Toggle plan mode", zh: "切换计划模式"},
	{name: "goal", en: "View, set or clear a goal", zh: "查看、设置或清除目标", usage: "[objective | clear]", codex: true},
	{name: "review", en: "Review changes or compare a base branch", zh: "审查改动或与基准分支比较", usage: "[base branch]", codex: true},
	{name: "init", en: "Create AGENTS.md in this project", zh: "为项目创建 AGENTS.md"},
	{name: "approve", en: "Open the pending approval", zh: "打开待审批操作"},
	{name: "model", en: "Choose the session model", zh: "选择会话模型", usage: "[model ID]"},
	{name: "reasoning", en: "Set the next turn's reasoning effort", zh: "设置后续推理力度", usage: "[low | medium | high | …]", codex: true},
	{name: "fast", en: "Toggle the model's Fast tier", zh: "切换模型的 Fast 档位", usage: "[on | off]", codex: true},
	{name: "status", en: "Show session and context usage", zh: "查看会话与上下文用量"},
	{name: "compact", en: "Compact the current conversation", zh: "压缩当前会话", codex: true},
	{name: "new", en: "Start a chat in this project", zh: "在当前项目新建会话"},
	{name: "chat", en: "Start a chat without a selected project", zh: "新建无指定项目的会话"},
	{name: "project", en: "Choose a project", zh: "选择项目"},
	{name: "side", en: "Open a parallel chat in split view", zh: "分屏打开并行会话"},
	{name: "fork", en: "Fork this conversation", zh: "派生当前会话", usage: "[existing worktree path]", codex: true},
	{name: "rename", en: "Rename the current conversation", zh: "重命名当前会话", usage: "<name>"},
	{name: "pin", en: "Pin or unpin this workspace tab", zh: "置顶或取消置顶当前会话"},
	{name: "archive", en: "Archive the current conversation", zh: "归档当前会话", usage: "confirm", codex: true},
	{name: "local", en: "Select a local project", zh: "选择本地项目"},
	{name: "worktree", en: "Start a chat in a Git worktree", zh: "在 Git worktree 中开始新会话", usage: "<new path>"},
	{name: "cloud", en: "Open Codex Cloud in the browser", zh: "在浏览器打开 Codex 云端"},
	{name: "cloud-environment", en: "Select an environment in Codex Cloud", zh: "在 Codex 云端选择运行环境"},
	{name: "ide-context", en: "Desktop IDE context sharing", zh: "桌面端 IDE 上下文共享", desktop: true},
	{name: "mcp", en: "List connected MCP servers", zh: "查看已连接的 MCP 服务器", codex: true},
	{name: "memories", en: "Read or change this thread's memory mode", zh: "查看或切换当前会话记忆模式", usage: "[on | off]", codex: true},
	{name: "usage", en: "Show the Codex quota and usage page", zh: "查看 Codex 用量与额度", usage: "[open]", codex: true},
	{name: "feedback", en: "Send Codex feedback, with logs only when requested", zh: "提交 Codex 反馈，可选择附带日志", usage: "<message | logs:message>", codex: true},
	{name: "pet", en: "ChatGPT desktop pet", zh: "ChatGPT 桌面宠物", desktop: true},
	{name: "config", en: "Configure the slash menu", zh: "设置斜杠命令菜单", usage: "[all | available]"},
}

type slashMenu struct {
	pane             *chat
	query            []rune
	selected, offset int
	title            string
	lines            []string
	waiting          bool
	openedAt         time.Time
	openedFrom       float64
	skillsOnly       bool
	queryPrefix      string
}

func (v *workspaceView) beginSlash(trigger rune) bool {
	w := v.workspace
	if v.menu.kind != menuNone || v.tokenDetails || w.overview {
		return false
	}
	var pane *chat
	skillsOnly := trigger == '$'
	prefix := ""
	if len(w.tabs) > 0 {
		pane = w.tabs[w.active]
		pane.mu.Lock()
		defer pane.mu.Unlock()
		if skillsOnly {
			if pane.agentKind() != core.SourceCodex || len(pane.prompts) > 0 ||
				pane.cursor > 0 && !unicode.IsSpace(pane.draft[pane.cursor-1]) {
				return false
			}
			prefix = string(pane.draft[:pane.cursor])
		} else if len(pane.draft) != 0 {
			return false
		}
		pane.listSlashSkills()
	} else if skillsOnly {
		return false
	}
	now := time.Now()
	from := 0.0
	if closing := v.slashClosing; closing != nil && closing.pane == pane && !w.motionOff {
		from, _ = closing.visibility(now)
	}
	v.slashClosing = nil
	v.slashShown = nil
	v.slash = &slashMenu{pane: pane, openedAt: now, openedFrom: from, skillsOnly: skillsOnly, queryPrefix: prefix}
	return true
}

func (c slashCommand) unavailable(pane *chat) string {
	if c.desktop {
		return local("ChatGPT desktop only", "仅 ChatGPT 桌面端")
	}
	if c.name == "config" || c.name == "chat" || c.name == "project" || c.name == "local" || c.name == "cloud" || c.name == "cloud-environment" {
		return ""
	}
	if pane == nil {
		return local("Open a session first", "请先打开会话")
	}
	if c.codex && pane.agentKind() != core.SourceCodex {
		return local("Codex only", "仅 Codex 会话")
	}
	return ""
}

func splitSlashQuery(query string) (string, string, bool) {
	if i := strings.IndexFunc(query, unicode.IsSpace); i >= 0 {
		return strings.ToLower(query[:i]), strings.TrimSpace(query[i:]), true
	}
	return strings.ToLower(query), "", false
}

func (m *slashMenu) commands() []slashCommand {
	prefix, _, arguments := splitSlashQuery(string(m.query))
	var choices []slashCommand
	if !m.skillsOnly {
		for _, c := range slashCommands {
			if strings.HasPrefix(c.name, prefix) && (!arguments || c.name == prefix) {
				choices = append(choices, c)
			}
		}
	}
	if m.pane != nil {
		m.pane.mu.Lock()
		skills, home := slices.Clone(m.pane.slashSkills), m.pane.home
		m.pane.mu.Unlock()
		skillPrefix := strings.TrimPrefix(prefix, "$")
		for _, skill := range skills {
			name := strings.ToLower(skill.Name)
			if strings.HasPrefix(name, skillPrefix) && (!arguments || name == skillPrefix) {
				choices = append(choices, slashCommand{name: "$" + skill.Name, en: skill.Description, zh: skill.Description})
			}
		}
		if !m.skillsOnly && (strings.HasPrefix("prompts:", prefix) || strings.HasPrefix(prefix, "prompts:")) {
			for _, file := range promptFiles(home) {
				name := "prompts:" + strings.TrimSuffix(file.Name(), ".md")
				if strings.HasPrefix(strings.ToLower(name), prefix) && (!arguments || strings.EqualFold(name, prefix)) {
					choices = append(choices, slashCommand{name: name, en: "Insert custom prompt", zh: "插入自定义提示词", promptPath: filepath.Join(home, "prompts", file.Name())})
				}
			}
		}
	}
	if core.GetConfig().GetDisplay().SlashHideUnavailable {
		choices = slices.DeleteFunc(choices, func(c slashCommand) bool { return c.unavailable(m.pane) != "" })
	}
	return choices
}

func promptFiles(home string) []os.DirEntry {
	if home == "" {
		return nil
	}
	entries, _ := os.ReadDir(filepath.Join(home, "prompts"))
	return slices.DeleteFunc(entries, func(entry os.DirEntry) bool {
		return !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md")
	})
}

func (v *workspaceView) handleSlash(event *tcell.EventKey) error {
	m := v.slash
	if m == nil {
		return nil
	}
	if event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC {
		v.closeSlash()
		return nil
	}
	if m.title != "" {
		switch event.Key() {
		case tcell.KeyPgUp, tcell.KeyUp:
			m.offset = max(0, m.offset-1)
		case tcell.KeyPgDn, tcell.KeyDown:
			m.offset = min(max(0, len(m.lines)-1), m.offset+1)
		case tcell.KeyEnter:
			if !m.waiting {
				v.closeSlash()
			}
		}
		return nil
	}
	switch event.Key() {
	case tcell.KeyCtrlJ:
		if m.pane != nil {
			m.pane.mu.Lock()
			m.pane.insertDraft([]rune(m.triggerText())...)
			m.pane.mu.Unlock()
			v.closeSlash()
		}
	case tcell.KeyRune:
		if unicode.IsPrint(event.Rune()) {
			m.query = append(m.query, event.Rune())
			m.selected, m.offset = 0, 0
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if len(m.query) == 0 {
			v.closeSlash()
		} else {
			m.query = m.query[:len(m.query)-1]
			m.selected, m.offset = 0, 0
		}
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyEnter, tcell.KeyTab:
		choices := m.commands()
		if len(choices) == 0 {
			return nil
		}
		m.selected = min(m.selected, len(choices)-1)
		switch event.Key() {
		case tcell.KeyUp:
			m.selected = (m.selected + len(choices) - 1) % len(choices)
		case tcell.KeyDown:
			m.selected = (m.selected + 1) % len(choices)
		case tcell.KeyTab:
			name := choices[m.selected].name
			if m.skillsOnly {
				m.query = []rune(strings.TrimPrefix(name, "$"))
			} else {
				m.query = []rune(name + " ")
			}
			m.selected, m.offset = 0, 0
		case tcell.KeyEnter:
			_, args, _ := splitSlashQuery(string(m.query))
			choice := choices[m.selected]
			if args == "" && choice.unavailable(m.pane) == "" && (strings.HasPrefix(choice.usage, "<") || choice.usage == "confirm") {
				m.query = []rune(choice.name + " ")
				m.selected, m.offset = 0, 0
				return nil
			}
			return v.runSlash(choice, args)
		}
	}
	return nil
}

func (m *slashMenu) triggerText() string {
	if m.skillsOnly {
		return "$" + string(m.query)
	}
	return "/" + string(m.query)
}

func (m *slashMenu) show(title string, lines ...string) {
	m.title, m.lines, m.offset, m.waiting = title, lines, 0, false
}

// Keep both transitions at rest at the endpoints, with a continuous speed ramp.
const slashPanelDuration = 280 * time.Millisecond

func (v *workspaceView) closeSlash() {
	if v.slash == nil {
		return
	}
	v.slash = nil
	shown := v.slashShown
	v.slashShown = nil
	if v.workspace.motionOff || shown == nil {
		v.slashClosing = nil
		return
	}
	now := time.Now()
	visible, _ := shown.visibility(now)
	if visible <= 0 {
		return
	}
	snapshot := *shown
	snapshot.menu = nil
	snapshot.openedAt = now
	snapshot.from = visible
	snapshot.closing = true
	v.slashClosing = &snapshot
}

func (v *workspaceView) visibleSlashPanel(now time.Time) *slashPanel {
	if v.slash != nil {
		v.slashShown = v.slash.panel()
		return v.slashShown
	}
	if closing := v.slashClosing; closing != nil && !v.workspace.motionOff {
		if _, active := closing.visibility(now); active {
			return closing
		}
	}
	v.slashClosing = nil
	return nil
}

type slashPanel struct {
	pane             *chat
	from             float64
	closing          bool
	menu             *slashMenu
	query, hint      string
	choices          []slashCommand
	lines            []string
	selected, offset int
	openedAt         time.Time
	result           bool
}

func (m *slashMenu) panel() *slashPanel {
	p := &slashPanel{
		pane: m.pane, menu: m, query: m.queryPrefix + m.triggerText(), openedAt: m.openedAt, from: m.openedFrom,
		hint: local("↑↓ Select · Tab Complete · Enter Run · Esc Close", "↑↓ 选择 · Tab 补全 · Enter 执行 · Esc 关闭"),
	}
	if m.title != "" {
		p.query, p.lines, p.offset = m.title, m.lines, m.offset
		p.result = true
		p.hint = local("↑↓ Scroll · Esc Close", "↑↓ 翻阅 · Esc 关闭")
		return p
	}
	if m.skillsOnly {
		p.hint = local("↑↓ Select skill · Tab Complete · Enter Insert · Esc Close", "↑↓ 选择技能 · Tab 补全 · Enter 插入 · Esc 关闭")
	}
	p.choices, p.selected = m.commands(), m.selected
	if len(p.choices) == 0 {
		p.lines = []string{local("No matching commands", "没有匹配的命令")}
		if m.skillsOnly {
			p.lines = []string{local("No matching enabled skills", "没有匹配的已启用技能")}
			m.pane.mu.Lock()
			switch {
			case m.pane.slashSkillsPending:
				p.lines = []string{local("Loading skills…", "正在加载技能…")}
			case !m.pane.ready:
				p.lines = []string{local("Codex is connecting…", "Codex 正在连接…")}
			case m.pane.slashSkillsError != "":
				p.lines = []string{m.pane.slashSkillsError}
			}
			m.pane.mu.Unlock()
		}
	}
	for i := range p.choices {
		if why := p.choices[i].unavailable(m.pane); why != "" {
			p.choices[i].en, p.choices[i].zh = why, why
		}
	}
	return p
}

func (p *slashPanel) height(available int, now time.Time) (rows int, animating bool) {
	rows = min(12, max(0, available))
	visible, animating := p.visibility(now)
	return int(math.Round(float64(rows) * visible)), animating && rows > 0
}

func (p *slashPanel) visibility(now time.Time) (float64, bool) {
	to := 1.0
	if p.closing {
		to = 0
	}
	if now.IsZero() || p.openedAt.IsZero() {
		return to, false
	}
	progress := min(1, max(0, float64(now.Sub(p.openedAt))/float64(slashPanelDuration)))
	// Quintic smoothstep gives zero speed and acceleration at both ends.
	eased := progress * progress * progress * (10 + progress*(-15+6*progress))
	return p.from + (to-p.from)*eased, progress < 1
}

func slashPanelText(screen tcell.Screen, x, y, width int, value string, style tcell.Style) {
	if width > 0 {
		textwidth.Draw(screen, x, y, textwidth.Truncate(cleanLine(value), width), style)
	}
}

func (p *slashPanel) draw(screen tcell.Screen, width, top, rows int) {
	if rows <= 0 {
		return
	}
	const left = 2
	contentWidth := width - 4
	commandWidth := min(22, contentWidth/2)
	detailX := left + commandWidth + 2
	if len(p.choices) == 0 {
		offset := min(p.offset, max(0, len(p.lines)-rows))
		for i, line := range p.lines[offset:min(len(p.lines), offset+rows)] {
			slashPanelText(screen, left, top+i, contentWidth, line, chartDim)
		}
		return
	}
	selected := min(p.selected, len(p.choices)-1)
	start := p.offset
	if p.menu != nil {
		start = p.menu.offset
	}
	start = slashWindowStart(start, selected, len(p.choices), rows)
	p.offset = start
	if p.menu != nil {
		p.menu.offset = start
	}
	for i, command := range p.choices[start:min(len(p.choices), start+rows)] {
		y := top + i
		commandStyle, detailStyle := baseStyle.Foreground(inkColor(ink.Text)), chartDim
		if i+start == selected {
			background := inkColor(ink.Raised)
			commandStyle = commandStyle.Foreground(inkColor(ink.Accent)).Background(background).Bold(true)
			detailStyle = detailStyle.Background(background)
			paintRow(screen, left, y, contentWidth, commandStyle)
		}
		slashPanelText(screen, left, y, commandWidth, slashCommandLabel(command), commandStyle)
		detail := local(command.en, command.zh)
		if command.usage != "" {
			detail += "  ·  " + command.usage
		}
		slashPanelText(screen, detailX, y, width-2-detailX, detail, detailStyle)
	}
}

func slashWindowStart(start, selected, count, rows int) int {
	start = max(0, min(start, count-rows))
	if selected < start {
		return selected
	}
	if selected >= start+rows {
		return selected - rows + 1
	}
	return start
}

func (p *slashPanel) drawQuery(screen tcell.Screen, width, y int) {
	style := baseStyle.Background(inkColor(ink.Raised))
	paintRow(screen, 1, y, width-2, style)
	available := width - 5
	value := p.query
	cells := textwidth.StringWidth(value)
	for cells > available {
		_, size := utf8.DecodeRuneInString(value)
		cells -= textwidth.StringWidth(value[:size])
		value = value[size:]
	}
	slashPanelText(screen, 2, y, available, value, style)
	if !p.result {
		screen.ShowCursor(2+cells, y)
	}
}

func (v *workspaceView) drawEmptySlash(p *slashPanel, width, height int, now time.Time) {
	if p == nil {
		return
	}
	if v.workspace.motionOff {
		now = time.Time{}
	}
	rows, animating := p.height((height-workspaceTop-4)/2, now)
	v.transcriptAnimating = v.transcriptAnimating || animating
	bottom := height - 4
	top := bottom - rows
	for y := top; y <= bottom+2; y++ {
		paintRow(v.screen, 2, y, width-4, baseStyle)
	}
	slashPanelText(v.screen, 2, top, width-4, strings.Repeat("─", width-4), borderStyle)
	p.draw(v.screen, width, top+1, rows)
	if !p.closing {
		p.drawQuery(v.screen, width, bottom+1)
		slashPanelText(v.screen, 2, bottom+2, width-4, p.hint, chartDim)
	}
}

func slashCommandLabel(c slashCommand) string {
	if strings.HasPrefix(c.name, "$") {
		return c.name
	}
	return "/" + c.name
}
