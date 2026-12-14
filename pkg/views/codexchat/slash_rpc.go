package codexchat

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kira-peter/agent_deck/pkg/core"
)

func (c *chat) finishSlashResponse(method string, msg rpcMessage) {
	name, value := c.slashRequestName, c.slashValue
	c.slashRequestID, c.slashRequestName, c.slashValue = "", "", ""
	reply := slashReply{pane: c, name: name, home: c.home, newKind: c.agentKind()}
	if msg.Error != nil {
		if name == "review" || name == "compact" {
			c.working = false
		}
		reply.lines = []string{msg.Error.Message}
		c.slashCompleted = &reply
		return
	}
	switch method {
	case "model/list":
		var result struct{ Data []slashModelCapability }
		if json.Unmarshal(msg.Result, &result) == nil {
			c.slashModels = result.Data
		}
		if name == "titleFast" {
			if why := c.toggleTitleFast(false); why != "" {
				reply.lines = []string{why}
				c.slashCompleted = &reply
			}
			return
		}
		reply.lines = []string{local("Model capabilities loaded. Run the command again.", "模型能力已加载，请再次执行命令。")}
		if model := c.slashModel(); name == "reasoning" && (model.ID != "" || model.Model != "") {
			var choices []string
			for _, option := range model.SupportedReasoningEfforts {
				choices = append(choices, option.ReasoningEffort)
			}
			reply.lines = []string{local("Available: ", "可用力度：") + strings.Join(choices, ", "), "/reasoning <effort>"}
		}
	case "thread/name/set":
		c.slashTitle = value
		reply.lines = []string{value}
	case "thread/settings/update":
		if name == "reasoning" {
			c.reasoningEffort = &value
		} else {
			c.slashTier = value
			if name == "titleFast" {
				return
			}
		}
		if value == "" {
			value = local("Default", "默认")
		}
		reply.lines = []string{local("Applied: ", "已应用：") + value}
	case "thread/goal/get", "thread/goal/set":
		var result struct {
			Goal *struct{ Objective, Status string }
		}
		if json.Unmarshal(msg.Result, &result) != nil || result.Goal == nil {
			reply.lines = []string{local("No active goal", "当前没有目标")}
		} else {
			reply.lines = []string{result.Goal.Objective, result.Goal.Status}
		}
	case "thread/goal/clear":
		reply.lines = []string{local("Goal cleared", "目标已清除")}
	case "thread/memoryMode/set":
		reply.lines = []string{local("Memory mode: ", "记忆模式：") + value}
	case "thread/memory/read":
		var result struct{ Summary string }
		if json.Unmarshal(msg.Result, &result) == nil {
			reply.lines = []string{local("/memories on | /memories off", "/memories on 开启 · /memories off 关闭")}
			if result.Summary != "" {
				reply.lines = append(reply.lines, strings.Split(result.Summary, "\n")...)
			}
			if result.Summary == "" {
				reply.lines = append(reply.lines, local("No memory summary reported.", "当前没有返回记忆摘要。"))
			}
		}
	case "mcpServerStatus/list":
		var result struct {
			Data []struct {
				Name, AuthStatus string
				Tools            map[string]json.RawMessage
			}
			NextCursor string
		}
		if json.Unmarshal(msg.Result, &result) == nil {
			for _, server := range result.Data {
				reply.lines = append(reply.lines, fmt.Sprintf("%s  ·  %s  ·  %d tools", server.Name, server.AuthStatus, len(server.Tools)))
			}
		}
		if len(reply.lines) == 0 {
			reply.lines = []string{local("No MCP servers reported", "没有已报告的 MCP 服务器")}
		}
		if result.NextCursor != "" {
			reply.lines = append(reply.lines, local("More servers are available from the app server.", "app-server 还有更多服务器记录。"))
		}
	case "thread/fork":
		var result struct {
			Thread struct{ ID, Cwd string }
			Cwd    string
		}
		if json.Unmarshal(msg.Result, &result) == nil && result.Thread.ID != "" {
			reply.path, reply.session = result.Cwd, result.Thread.ID
			if reply.path == "" {
				reply.path = result.Thread.Cwd
			}
			if reply.path == "" {
				reply.path = c.project
			}
		}
	case "thread/archive":
		reply.archive = true
	case "review/start":
		var result struct{ Turn turn }
		if json.Unmarshal(msg.Result, &result) == nil && c.working {
			c.turnID = result.Turn.ID
		}
		reply.lines = []string{local("Review started", "审查已启动")}
	case "thread/compact/start":
		reply.lines = []string{local("Compaction started", "上下文压缩已启动")}
	case codexQuotaMethod:
		c.readCodexQuota(msg.Result, time.Now())
		reply.lines = c.slashQuotaLines()
	case "account/read":
		var result struct{ Account *struct{ Type string } }
		if json.Unmarshal(msg.Result, &result) == nil && result.Account != nil && result.Account.Type == "chatgpt" {
			if err := openSlashURL("https://chatgpt.com/codex/settings/usage"); err != nil {
				reply.lines = []string{err.Error()}
			} else {
				reply.lines = []string{local("Opened account usage in the browser", "已在浏览器打开用量设置")}
			}
		} else {
			reply.lines = []string{local("The ChatGPT usage page requires a ChatGPT sign-in.", "请使用 ChatGPT 账号登录后打开用量页面。")}
		}
	case "feedback/upload":
		reply.lines = []string{local("Feedback sent", "反馈已提交")}
	}
	if len(reply.lines) == 0 && reply.path == "" && !reply.archive {
		reply.lines = []string{local("Codex returned no usable result.", "Codex 未返回可用结果。")}
	}
	c.slashCompleted = &reply
}

func (v *workspaceView) applySlashReplies() {
	for _, c := range slices.Clone(v.workspace.tabs) {
		c.mu.Lock()
		reply := c.slashCompleted
		c.slashCompleted = nil
		c.mu.Unlock()
		if reply != nil {
			v.applySlashReply(*reply)
		}
	}
}

func (v *workspaceView) applySlashReply(reply slashReply) {
	if reply.name == "titleFast" {
		v.message = strings.Join(reply.lines, " ")
		return
	}
	w := v.workspace
	if v.slash != nil && v.slash.pane == reply.pane && v.slash.waiting && v.slash.title == "/"+reply.name {
		if reply.path != "" || reply.archive {
			v.closeSlash()
		} else {
			v.slash.show("/"+reply.name, reply.lines...)
		}
	}
	if reply.path != "" {
		var session *core.Session
		if reply.session != "" {
			session = &core.Session{ID: reply.session}
		}
		w.openFor(reply.newKind, reply.path, reply.home, session)
	} else if reply.archive {
		if index := slices.Index(w.tabs, reply.pane); index >= 0 {
			v.closeSelectedWindow(index)
		}
	}
}
