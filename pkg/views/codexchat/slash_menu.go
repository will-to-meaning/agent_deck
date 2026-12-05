package codexchat

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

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
}

func (v *workspaceView) beginSlash() bool {
	w := v.workspace
	if v.menu.kind != menuNone || v.tokenDetails || w.overview {
		return false
	}
	var pane *chat
	if len(w.tabs) > 0 {
		pane = w.tabs[w.active]
		pane.mu.Lock()
		defer pane.mu.Unlock()
		if len(pane.draft) != 0 {
			return false
		}
		pane.listSlashSkills()
	}
	v.slash = &slashMenu{pane: pane}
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
	for _, c := range slashCommands {
		if strings.HasPrefix(c.name, prefix) && (!arguments || c.name == prefix) {
			choices = append(choices, c)
		}
	}
	if m.pane != nil {
		m.pane.mu.Lock()
		skills, home := slices.Clone(m.pane.slashSkills), m.pane.home
		m.pane.mu.Unlock()
		for _, skill := range skills {
			if strings.HasPrefix(strings.ToLower(skill), prefix) {
				choices = append(choices, slashCommand{name: skill, en: "Insert skill", zh: "插入技能"})
			}
		}
		if strings.HasPrefix("prompts:", prefix) || strings.HasPrefix(prefix, "prompts:") {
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
		v.slash = nil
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
				v.slash = nil
			}
		}
		return nil
	}
	switch event.Key() {
	case tcell.KeyCtrlJ:
		if m.pane != nil {
			m.pane.mu.Lock()
			m.pane.draft = []rune("/" + string(m.query))
			m.pane.cursor = len(m.pane.draft)
			m.pane.mu.Unlock()
			v.slash = nil
		}
	case tcell.KeyRune:
		if unicode.IsPrint(event.Rune()) {
			m.query = append(m.query, event.Rune())
			m.selected = 0
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if len(m.query) == 0 {
			v.slash = nil
		} else {
			m.query = m.query[:len(m.query)-1]
			m.selected = 0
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
			m.query = []rune(choices[m.selected].name + " ")
			m.selected = 0
		case tcell.KeyEnter:
			_, args, _ := splitSlashQuery(string(m.query))
			choice := choices[m.selected]
			if args == "" && choice.unavailable(m.pane) == "" && (strings.HasPrefix(choice.usage, "<") || choice.usage == "confirm") {
				m.query = []rune(choice.name + " ")
				m.selected = 0
				return nil
			}
			return v.runSlash(choice, args)
		}
	}
	return nil
}

func (m *slashMenu) show(title string, lines ...string) {
	m.title, m.lines, m.offset, m.waiting = title, lines, 0, false
}

func (v *workspaceView) drawSlash(width, height int) {
	m := v.slash
	if m == nil || width < 12 || height < 8 {
		return
	}
	maxRows := min(12, height-6)
	style := baseStyle.Background(inkColor(ink.Raised))
	panelWidth := min(90, width-4)
	x := (width - panelWidth) / 2
	var lines []string
	var selected = -1
	title := "/" + string(m.query)
	footer := local("↑↓ Select · Tab Complete · Enter Run · Ctrl+J Draft · Esc Close", "↑↓ 选择 · Tab 补全 · Enter 执行 · Ctrl+J 写入草稿 · Esc 关闭")
	if m.title != "" {
		title = m.title
		start := min(m.offset, max(0, len(m.lines)-1))
		lines = m.lines[start:min(len(m.lines), start+maxRows)]
		footer = local("↑↓ Scroll · Esc Close", "↑↓ 翻阅 · Esc 关闭")
	} else {
		choices := m.commands()
		if len(choices) == 0 {
			lines = []string{local("No matching commands", "没有匹配的命令")}
		} else {
			selection := min(m.selected, len(choices)-1)
			start := max(0, min(selection, len(choices)-maxRows))
			selected = selection - start
			for _, c := range choices[start:min(len(choices), start+maxRows)] {
				detail := local(c.en, c.zh)
				if why := c.unavailable(m.pane); why != "" {
					detail = why
				}
				lines = append(lines, slashCommandLabel(c)+"  "+detail)
			}
		}
	}
	y := height - 4 - len(lines)
	draw := func(y int, s string, fill tcell.Style) {
		paintRow(v.screen, x, y, panelWidth, fill)
		textwidth.Draw(v.screen, x+1, y, textwidth.Truncate(cleanLine(s), panelWidth-2), fill)
	}
	draw(y, title, style.Foreground(inkColor(ink.Accent)).Bold(true))
	for i, line := range lines {
		fill := style
		if i == selected {
			fill = fill.Reverse(true)
		}
		draw(y+i+1, line, fill)
	}
	draw(y+len(lines)+1, footer, style)
	v.screen.HideCursor()
}

func slashCommandLabel(c slashCommand) string {
	if strings.HasPrefix(c.name, "$") {
		return c.name
	}
	return strings.TrimSpace("/" + c.name + " " + c.usage)
}
