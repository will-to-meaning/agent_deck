package main

import (
	"errors"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/views"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	"github.com/kira-peter/agent_deck/pkg/views/guide"
	"github.com/kira-peter/agent_deck/pkg/views/memory"
	"github.com/kira-peter/agent_deck/pkg/views/overview"
	"github.com/kira-peter/agent_deck/pkg/views/projects"
	"github.com/kira-peter/agent_deck/pkg/views/settings"
)

const newSessionID = "new-session"
const agentManagementID = "agents"
const robotStageID = "robot-stage"

func homeEntries() []views.Metadata {
	workspace := views.Metadata{
		ID: codexchat.ViewID, NameEn: "Workspace", NameZh: "工作区",
		DescEn: "Switch between active sessions and view them side by side",
		DescZh: "切换当前会话或分屏查看",
	}
	if saved, ok := codexchat.SavedWorkspaceEntry(); ok {
		workspace = saved
	}
	return []views.Metadata{
		workspace,
		{ID: newSessionID, NameEn: "New Session", NameZh: "新建会话",
			DescEn: "Choose an agent and a project", DescZh: "选择 Agent 和项目目录"},
		{ID: "sessions", NameEn: "Session History", NameZh: "会话历史",
			DescEn: "Find and reopen Codex and Claude Code sessions", DescZh: "搜索、预览或批量打开两个 Agent 的会话"},
		{ID: "projects", NameEn: "Projects", NameZh: "项目",
			DescEn: "Browse project directories and their sessions", DescZh: "浏览项目目录和项目会话"},
		{ID: agentManagementID, NameEn: "Agent Management", NameZh: "Agent 管理",
			DescEn: "Memory, guide, configuration and overview for each agent", DescZh: "查看每个 Agent 的记忆、指南、配置和总览"},
		{ID: robotStageID, NameEn: "Robot Stage", NameZh: "机器人展台",
			DescEn: "Choose or draw a terminal robot", DescZh: "选择或绘制终端机器人"},
		{ID: "settings", NameEn: "Settings", NameZh: "设置",
			DescEn: "Adjust AgentDeck preferences", DescZh: "调整 AgentDeck 的应用偏好"},
	}
}

type homePageRequest struct{ view views.View }

func (homePageRequest) Error() string { return "open home page" }

type homeChoice struct {
	label string
	open  func() views.View
}

type homeMenu struct {
	id       string
	title    string
	choices  []homeChoice
	selected int
	screen   tcell.Screen
}

func agentChooser(id string) views.View {
	v := &homeMenu{id: id, title: (i18n.Text{En: "Agent Management · Select Agent", Zh: "Agent 管理 · 选择 Agent"}).Get()}
	if id == newSessionID {
		v.title = (i18n.Text{En: "New Session · Select Agent", Zh: "新建会话 · 选择 Agent"}).Get()
	}
	for _, kind := range core.AvailableSourceKinds() {
		if id == newSessionID && kind == core.GetConfig().GetSource() {
			v.selected = len(v.choices)
		}
		v.choices = append(v.choices, homeChoice{kind.Label(), func() views.View {
			source := core.ConfiguredSource(kind)
			if id == newSessionID {
				return projects.NewSessionProjectsView(source)
			}
			return agentTools(source)
		}})
	}
	return v
}

func agentTools(source core.Source) views.View {
	return &homeMenu{
		id: agentManagementID, title: source.Kind().Label(),
		choices: []homeChoice{
			{(i18n.Text{En: "Memory", Zh: "记忆"}).Get(), func() views.View { return memory.NewAgentMemoryView(source) }},
			{(i18n.Text{En: "Guide", Zh: "指南"}).Get(), func() views.View { return guide.NewAgentGuideView(source.Kind()) }},
			{(i18n.Text{En: "Configuration", Zh: "配置"}).Get(), func() views.View { return settings.NewAgentSettingsView(source) }},
			{(i18n.Text{En: "Overview", Zh: "总览"}).Get(), func() views.View { return overview.NewAgentOverviewView(source) }},
		},
	}
}

func (v *homeMenu) Metadata() views.Metadata { return views.Metadata{ID: v.id} }

func (v *homeMenu) Init(screen tcell.Screen) error {
	v.screen = screen
	return nil
}

func (v *homeMenu) Render() error {
	v.screen.Clear()
	w, h := v.screen.Size()
	normal := tcell.StyleDefault.Foreground(tcell.ColorWhite)
	accent := normal.Foreground(tcell.ColorLightGreen).Bold(true)
	textwidth.DrawCentered(v.screen, w, 1, v.title, accent)
	rows := min(len(v.choices), max(h-4, 0))
	top := max((h-rows)/2, 2)
	first := max(v.selected-rows+1, 0)
	menuWidth := 0
	for _, choice := range v.choices {
		menuWidth = max(menuWidth, textwidth.StringWidth(choice.label)+2)
	}
	for i := first; i < first+rows && i < len(v.choices); i++ {
		style, prefix := normal, "  "
		if i == v.selected {
			style, prefix = accent, "▸ "
		}
		textwidth.Draw(v.screen, max((w-menuWidth)/2, 0), top+i-first, prefix+v.choices[i].label, style)
	}
	if len(v.choices) == 0 {
		textwidth.DrawCentered(v.screen, w, top, (i18n.Text{En: "No agent data found", Zh: "未找到 Agent 数据"}).Get(), normal)
	}
	hint := (i18n.Text{En: "↑↓ Select · Enter Open · Esc Back", Zh: "↑↓ 选择 · Enter 打开 · Esc 返回"}).Get()
	textwidth.DrawCentered(v.screen, w, h-1, hint, normal.Foreground(tcell.ColorGray))
	v.screen.Show()
	return nil
}

func (v *homeMenu) HandleEvent(event tcell.Event) error {
	switch ev := event.(type) {
	case *tcell.EventResize:
		v.screen.Sync()
	case *tcell.EventKey:
		switch ev.Key() {
		case tcell.KeyEscape:
			return errors.New("back")
		case tcell.KeyUp:
			if n := len(v.choices); n != 0 {
				v.selected = (v.selected + n - 1) % n
			}
		case tcell.KeyDown:
			if n := len(v.choices); n != 0 {
				v.selected = (v.selected + 1) % n
			}
		case tcell.KeyEnter:
			if len(v.choices) != 0 {
				return homePageRequest{v.choices[v.selected].open()}
			}
		}
	}
	return nil
}

func (*homeMenu) Cleanup() error { return nil }
