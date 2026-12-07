package codexchat

import (
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/gdamore/tcell/v2"
	visual "github.com/will-to-meaning/terminal_visuals"
)

type chatChoice struct {
	id, en, zh string
	color      visual.RGB
}

func (c chatChoice) label() string { return local(c.en, c.zh) }

func formatChatTime(at time.Time, clock string) string {
	format := "15:04"
	if clock == "12h" {
		format = "3:04 PM"
	}
	return at.Local().Format(format)
}

type chatSetting struct {
	key, en, zh string
	choices     []chatChoice
}

func (s chatSetting) label() string { return local(s.en, s.zh) }

func (s chatSetting) selected(values map[string]string) int {
	return max(0, slices.IndexFunc(s.choices, func(c chatChoice) bool { return c.id == values[s.key] }))
}

func (s chatSetting) swatch(choice chatChoice) visual.RGB {
	if choice.color != 0 {
		return choice.color
	}
	switch s.key {
	case "selfText", "agentText":
		return ink.Text
	case "selfBorder":
		return ink.Secondary
	case "agentBorder":
		return ink.Accent
	}
	return 0
}

var chatColors = []chatChoice{
	{"", "Theme default", "随主题", 0},
	{"red", "Red", "红", 0xe05a5a}, {"orange", "Orange", "橙", 0xe8853a},
	{"yellow", "Yellow", "黄", 0xd8c23a}, {"amber", "Amber", "琥珀", 0xd9a23a},
	{"lime", "Lime", "浅绿", 0x9ac43c}, {"green", "Green", "绿", 0x5bb873},
	{"teal", "Teal", "青绿", 0x2fa89a}, {"cyan", "Cyan", "青", 0x3fb8c8},
	{"sky", "Sky blue", "天蓝", 0x5cb4ec}, {"blue", "Blue", "蓝", 0x5a8de0},
	{"violet", "Violet", "紫", 0x9a78d8}, {"pink", "Pink", "粉", 0xe88ac8},
	{"rose", "Rose", "玫红", 0xe06a8a}, {"gray", "Gray", "灰", 0x9aa0aa},
	{"white", "White", "白", 0xffffff},
}

var chatSettings = []chatSetting{
	{"width", "Bubble width", "气泡宽度", []chatChoice{
		{"", "Deck default", "Deck 默认", 0}, {"50", "50%", "50%", 0}, {"60", "60%", "60%", 0}, {"70", "70%", "70%", 0}, {"80", "80%", "80%", 0}, {"90", "90%", "90%", 0}, {"100", "100%", "100%", 0},
	}},
	{"density", "Message density", "消息疏密", []chatChoice{
		{"", "Compact", "紧凑", 0}, {"comfortable", "Comfortable", "舒展", 0},
	}},
	{"border", "Message borders", "消息边框", []chatChoice{
		{"", "Show", "显示", 0}, {"hide", "Hide", "隐藏", 0},
	}},
	{"time", "Bubble time", "气泡时间", []chatChoice{
		{"", "Show", "显示", 0}, {"hide", "Hide", "隐藏", 0},
	}},
	{"clock", "Time format", "时间格式", []chatChoice{
		{"", "24-hour", "24 小时制", 0}, {"12h", "12-hour", "12 小时制", 0},
	}},
	{"selfText", "My text color", "我的文字色", chatColors},
	{"agentText", "Agent text color", "Agent 文字色", chatColors},
	{"selfBorder", "My border color", "我的边框色", chatColors},
	{"agentBorder", "Agent border color", "Agent 边框色", chatColors},
	{"compose", "Send key", "发送键", []chatChoice{
		{"", "Ctrl+Enter sends", "Ctrl+Enter 发送", 0}, {"enter", "Enter sends", "Enter 发送", 0},
	}},
	{"caret", "Cursor style", "光标样式", []chatChoice{
		{"", "Terminal default", "终端默认", 0}, {"bar", "Blinking bar", "闪烁竖线", 0},
		{"block", "Blinking block", "闪烁方块", 0}, {"underline", "Blinking underline", "闪烁下划线", 0},
	}},
	{"send", "Send effect", "发送动效", []chatChoice{
		{"", "Crossfade", "同步淡入淡出", 0}, {"off", "Off", "关", 0},
	}},
	{"usage", "Usage details", "消耗细节", []chatChoice{{"", "Show", "显示", 0}, {"hide", "Hide", "隐藏", 0}}},
}

func (v *workspaceView) displayedChatAppearance() map[string]string {
	values := v.workspace.chatAppearance
	if v.menu.kind != menuChatChoice {
		return values
	}
	setting := chatSettings[v.menu.chatSetting]
	values = maps.Clone(values)
	if values == nil {
		values = make(map[string]string)
	}
	values[setting.key] = setting.choices[v.menu.list.Selected].id
	return values
}

func (c *chat) chatAppearance() map[string]string {
	if pane, ok := c.screen.(*paneScreen); ok {
		return pane.chatAppearance
	}
	return nil
}

func chatColor(id string, fallback tcell.Color) tcell.Color {
	index := slices.IndexFunc(chatColors[1:], func(choice chatChoice) bool { return choice.id == id })
	if index < 0 {
		return fallback
	}
	return inkColor(chatColors[index+1].color)
}

func chatBubbleWidth(width int, setting string) int {
	switch setting {
	case "50", "60", "70", "80", "90", "100":
		percent, _ := strconv.Atoi(setting)
		return max(12, width*percent/100)
	default:
		return width - 2
	}
}

func chatCaretStyle(setting string, motionOff bool) tcell.CursorStyle {
	switch setting {
	case "bar":
		if motionOff {
			return tcell.CursorStyleSteadyBar
		}
		return tcell.CursorStyleBlinkingBar
	case "block":
		if motionOff {
			return tcell.CursorStyleSteadyBlock
		}
		return tcell.CursorStyleBlinkingBlock
	case "underline":
		if motionOff {
			return tcell.CursorStyleSteadyUnderline
		}
		return tcell.CursorStyleBlinkingUnderline
	}
	return tcell.CursorStyleDefault
}
