package codexchat

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

type slashReply struct {
	pane          *chat
	name          string
	lines         []string
	path, session string
	archive       bool
	newKind       core.SourceKind
	home          string
}

type slashModelCapability struct {
	ID, Model                 string
	SupportedReasoningEfforts []struct{ ReasoningEffort string }
	ServiceTiers              []struct{ ID string }
	AdditionalSpeedTiers      []string
}

func (v *workspaceView) runSlash(command slashCommand, args string) error {
	m, w := v.slash, v.workspace
	c := m.pane
	name := command.name
	if why := command.unavailable(c); why != "" {
		m.show("/"+name, why)
		return nil
	}
	switch name {
	case "config":
		current := core.GetConfig().GetDisplay().SlashHideUnavailable
		if args == "all" || args == "available" {
			err := core.GetConfig().UpdateDisplay(func(config *core.DisplayConfig) { config.SlashHideUnavailable = args == "available" })
			if err != nil {
				m.show("/config", err.Error())
				return nil
			}
			current = args == "available"
		}
		m.show("/config", fmt.Sprintf(local("Hide unavailable commands: %t", "隐藏不可用命令：%t"), current), local("/config available · Only available commands", "/config available · 只显示可用命令"), local("/config all · Show all commands", "/config all · 显示全部命令"))
		return nil
	case "cloud", "cloud-environment":
		v.closeSlash()
		if err := openSlashURL("https://chatgpt.com/codex"); err != nil {
			v.message = err.Error()
		} else if name == "cloud-environment" {
			v.message = local("Choose the environment in Codex Cloud.", "请在 Codex 云端网页选择环境。")
		}
		return nil
	case "project", "local":
		v.closeSlash()
		source := core.CurrentSource()
		kind, home := source.Kind(), source.Dir()
		if c != nil {
			kind, home = c.agentKind(), c.home
		}
		v.returnPane, v.returnOverview = c, w.overview
		return ProjectPageRequest{Home: home, Kind: kind, ReturnTo: v}
	case "chat":
		configDir := core.GetConfigDir()
		if configDir == "" {
			m.show("/chat", local("Config directory unavailable", "配置目录不可用"))
			return nil
		}
		project := filepath.Join(configDir, "unscoped-chat")
		if err := os.MkdirAll(project, 0o700); err != nil {
			m.show("/chat", err.Error())
			return nil
		}
		source := core.CurrentSource()
		kind, home := source.Kind(), source.Dir()
		if c != nil {
			kind, home = c.agentKind(), c.home
		}
		v.closeSlash()
		w.openFor(kind, project, home, nil)
		return nil
	case "new", "side":
		if name == "side" {
			w.split, w.sidebar = true, false
		}
		v.closeSlash()
		w.openFor(c.agentKind(), c.project, c.home, nil)
		return nil
	case "model":
		v.closeSlash()
		if args != "" {
			if strings.ContainsAny(args, " \t\r\n") {
				v.message = local("Enter a model ID without spaces.", "请输入不带空格的模型 ID。")
				return nil
			}
			if c.agentKind() == core.SourceClaude {
				v.selectClaudeModel(c, args)
			} else {
				v.stageModel(w.active, args)
			}
			return nil
		}
		v.fanPane = w.active
		v.openMenu(menuModel, 0)
		v.menu.claudeSlashModel = c.agentKind() == core.SourceClaude
		v.menu.window = w.active
		c.mu.Lock()
		if c.agentKind() == core.SourceCodex && c.server != nil && c.ready {
			c.request("model/list", map[string]bool{})
		}
		c.mu.Unlock()
		return nil
	case "pin":
		c.mu.Lock()
		c.slashPinned = !c.slashPinned
		pinned := c.slashPinned
		c.mu.Unlock()
		w.rememberLayout()
		w.tabs = slices.Delete(w.tabs, w.active, w.active+1)
		index := 0
		if !pinned {
			for index < len(w.tabs) && w.tabs[index].slashPinned {
				index++
			}
		}
		w.tabs, w.active = slices.Insert(w.tabs, index, c), index
		v.closeSlash()
		return nil
	case "init":
		path := filepath.Join(c.project, "AGENTS.md")
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			m.show("/init", err.Error())
			return nil
		}
		_, writeErr := fmt.Fprintf(f, "# %s\n\n## Project instructions\n\n- Describe the setup and test commands.\n- Record the repository's conventions and constraints.\n", filepath.Base(c.project))
		closeErr := f.Close()
		if writeErr != nil {
			m.show("/init", writeErr.Error())
		} else if closeErr != nil {
			m.show("/init", closeErr.Error())
		} else {
			m.show("/init", path)
		}
		return nil
	case "worktree":
		if args == "" {
			m.show("/worktree", local("Usage: /worktree <new directory>", "用法：/worktree <新目录>"))
			return nil
		}
		path := args
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(c.project), path)
		}
		path = filepath.Clean(path)
		m.show("/worktree", local("Creating Git worktree…", "正在创建 Git worktree…"))
		m.waiting = true
		screen := v.screen
		go func(project, path, home string, kind core.SourceKind) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			out, err := exec.CommandContext(ctx, "git", "-C", project, "worktree", "add", "--detach", "--", path).CombinedOutput()
			reply := slashReply{pane: c, name: "worktree", path: path, home: home, newKind: kind}
			if err != nil {
				reply.path = ""
				reply.lines = []string{err.Error(), strings.TrimSpace(string(out))}
			}
			screen.PostEvent(tcell.NewEventInterrupt(reply))
		}(c.project, path, c.home, c.agentKind())
		return nil
	}
	if command.promptPath != "" {
		body, err := os.ReadFile(command.promptPath)
		if err != nil {
			m.show("/"+name, err.Error())
			return nil
		}
		input := strings.ReplaceAll(string(body), "$ARGUMENTS", args)
		if !strings.Contains(string(body), "$ARGUMENTS") && args != "" {
			input += "\n" + args
		}
		c.mu.Lock()
		c.draft = []rune(input)
		c.cursor = len(c.draft)
		c.mu.Unlock()
		v.closeSlash()
		return nil
	}
	if strings.HasPrefix(name, "$") {
		c.mu.Lock()
		c.insertDraft([]rune(strings.TrimSpace(name+" "+args) + " ")...)
		c.mu.Unlock()
		v.closeSlash()
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch name {
	case "plan":
		if c.nextMode() == modePlan {
			c.modeOverride = modeDefault
		} else {
			c.modeOverride = modePlan
		}
		m.show("/plan", c.nextMode().label())
	case "approve":
		i := slices.IndexFunc(c.prompts, func(p sessionPrompt) bool { return len(p.questions) > 0 && p.questions[0].ID == "decision" })
		if i < 0 {
			m.show("/approve", local("No pending permission prompt in this pane.", "此窗格没有待审批请求。"))
			return nil
		}
		p := c.prompts[i]
		copy(c.prompts[1:i+1], c.prompts[:i])
		c.prompts[0] = p
		v.closeSlash()
	case "status":
		id := c.threadID
		if id == "" {
			id = c.sessionID
		}
		lines := []string{"ID  " + id, local("Project  ", "项目  ") + c.project, local("Model  ", "模型  ") + c.model, local("Mode  ", "模式  ") + c.modeText()}
		if c.slashContext > 0 {
			lines = append(lines, fmt.Sprintf(local("Context  %d / %d tokens", "上下文  %d / %d tokens"), c.slashTokens, c.slashContext))
		}
		if !c.quota.readAt.IsZero() {
			lines = append(lines, fmt.Sprintf(local("Quota remaining  %.0f%%", "剩余额度  %.0f%%"), c.quota.remaining))
		}
		m.show("/status", lines...)
	case "rename":
		if args == "" {
			m.show("/rename", local("Usage: /rename <name>", "用法：/rename <名称>"))
			return nil
		}
		if c.agentKind() == core.SourceClaude {
			c.slashTitle = args
			m.show("/rename", args)
			return nil
		}
		if c.slashRequest(m, name, "thread/name/set", map[string]any{"name": args}) {
			c.slashValue = args
		}
	case "goal":
		switch args {
		case "":
			c.slashRequest(m, name, "thread/goal/get", nil)
		case "clear":
			c.slashRequest(m, name, "thread/goal/clear", nil)
		default:
			c.slashRequest(m, name, "thread/goal/set", map[string]any{"objective": args, "origin": "user"})
		}
	case "review":
		if c.slashBusy(m, name) {
			return nil
		}
		target := map[string]string{"type": "uncommittedChanges"}
		if args != "" {
			target = map[string]string{"type": "baseBranch", "branch": args}
		}
		if c.slashRequest(m, name, "review/start", map[string]any{"target": target, "delivery": "inline"}) {
			c.working = true
		}
	case "compact":
		if !c.slashBusy(m, name) && c.slashRequest(m, name, "thread/compact/start", nil) {
			c.working = true
		}
	case "fork":
		if c.slashBusy(m, name) {
			return nil
		}
		params := map[string]any{"excludeTurns": true}
		if args != "" {
			path := args
			if !filepath.IsAbs(path) {
				path = filepath.Join(c.project, path)
			}
			if !isDirectory(path) {
				m.show("/fork", local("The checkout directory does not exist.", "指定目录不存在。"))
				return nil
			}
			params["cwd"] = path
		}
		c.slashRequest(m, name, "thread/fork", params)
	case "archive":
		if args != "confirm" {
			m.show("/archive", local("Enter /archive confirm to archive and close this conversation.", "输入 /archive confirm 确认归档并关闭会话。"))
			return nil
		}
		if !c.slashBusy(m, name) {
			c.slashRequest(m, name, "thread/archive", nil)
		}
	case "reasoning":
		if !c.slashModelInfo(m, name) {
			return nil
		}
		var supported []string
		for _, option := range c.slashModel().SupportedReasoningEfforts {
			supported = append(supported, option.ReasoningEffort)
		}
		if args == "" || !slices.Contains(supported, args) {
			m.show("/reasoning", local("Options: ", "可用力度：")+strings.Join(supported, ", "), local("Usage: /reasoning <effort>", "用法：/reasoning <力度>"))
			return nil
		}
		if c.slashRequest(m, name, "thread/settings/update", map[string]any{"effort": args}) {
			c.slashValue = args
		}
	case "fast":
		if !c.slashModelInfo(m, name) {
			return nil
		}
		tier := c.slashModel().fastTier()
		if tier == "" {
			m.show("/fast", local("This model does not report Fast support.", "当前模型未报告支持 Fast。"))
			return nil
		}
		var value any = tier
		if args == "off" || (args != "on" && c.slashTier == tier) {
			value = nil
			tier = ""
		}
		if c.slashRequest(m, name, "thread/settings/update", map[string]any{"serviceTier": value}) {
			c.slashValue = tier
		}
	case "mcp":
		c.slashRequest(m, name, "mcpServerStatus/list", map[string]any{"limit": 100})
	case "memories":
		switch args {
		case "":
			c.slashRequest(m, name, "thread/memory/read", nil)
		case "on", "off":
			mode := "enabled"
			if args == "off" {
				mode = "disabled"
			}
			if c.slashRequest(m, name, "thread/memoryMode/set", map[string]any{"mode": mode}) {
				c.slashValue = mode
			}
		default:
			m.show("/memories", local("Usage: /memories on or /memories off", "用法：/memories on 或 /memories off"))
		}
	case "usage":
		if args == "open" {
			c.slashRequest(m, name, "account/read", map[string]any{"refreshToken": false})
		} else if c.quota.readAt.IsZero() {
			c.slashRequest(m, name, codexQuotaMethod, map[string]any{"excludeResetCreditDetails": true})
		} else {
			m.show("/usage", c.slashQuotaLines()...)
		}
	case "feedback":
		reason := strings.TrimSpace(strings.TrimPrefix(args, "logs:"))
		if reason == "" {
			m.show("/feedback", local("Use /feedback <message> or /feedback logs:<message> to include logs.", "用 /feedback <内容> 提交反馈，或用 /feedback logs:<内容> 附带日志。"))
			return nil
		}
		c.slashRequest(m, name, "feedback/upload", map[string]any{"classification": "other", "reason": reason, "includeLogs": strings.HasPrefix(args, "logs:")})
	}
	return nil
}

func (c *chat) slashBusy(m *slashMenu, name string) bool {
	if !c.busy() {
		return false
	}
	m.show("/"+name, local("Finish the active turn or approval first.", "请先结束当前任务或处理审批。"))
	return true
}

func (c *chat) slashModel() slashModelCapability {
	for _, model := range c.slashModels {
		if model.Model == c.model || model.ID == c.model {
			return model
		}
	}
	return slashModelCapability{}
}

func (m slashModelCapability) fastTier() string {
	for _, tier := range m.ServiceTiers {
		if tier.ID == "fast" || tier.ID == "priority" {
			return tier.ID
		}
	}
	if slices.Contains(m.AdditionalSpeedTiers, "fast") {
		return "fast"
	}
	return ""
}

func (c *chat) slashModelInfo(m *slashMenu, name string) bool {
	model := c.slashModel()
	if model.ID != "" || model.Model != "" {
		return true
	}
	c.slashRequest(m, name, "model/list", map[string]any{})
	return false
}

func (c *chat) slashRequest(m *slashMenu, name, method string, params map[string]any) bool {
	if c.server == nil || !c.ready || c.threadID == "" {
		m.show("/"+name, local("The Codex session is still connecting.", "Codex 会话尚未连接。"))
		return false
	}
	if c.slashRequestID != "" {
		m.show("/"+name, local("Another slash request is pending.", "已有斜杠命令在执行。"))
		return false
	}
	if params == nil {
		params = make(map[string]any)
	}
	if strings.HasPrefix(method, "thread/") || method == "review/start" || method == "feedback/upload" || method == "mcpServerStatus/list" {
		params["threadId"] = c.threadID
	}
	m.show("/"+name, local("Waiting for Codex…", "正在等待 Codex…"))
	if !c.request(method, params) {
		m.show("/"+name, c.notice)
		return false
	}
	c.slashRequestID, c.slashRequestName = strconv.Itoa(c.nextID), name
	m.waiting = true
	return true
}

func (c *chat) listSlashSkills() {
	if c.slashSkillsQueried || c.server == nil || !c.ready || c.agentKind() != core.SourceCodex {
		return
	}
	c.slashSkillsError = ""
	c.slashSkillsQueried = c.request("skills/list", map[string]any{"cwds": []string{c.project}})
	c.slashSkillsPending = c.slashSkillsQueried
	if c.slashSkillsQueried && len(c.slashModels) == 0 {
		c.request("model/list", map[string]any{})
	}
}

type slashSkill struct {
	Name, Path, Description, ShortDescription string
	Enabled                                   bool
}

func (c *chat) readSlashSkills(msg rpcMessage) {
	c.slashSkillsPending = false
	if msg.Error != nil {
		c.slashSkillsError = msg.Error.Message
		c.slashSkillsQueried = false
		return
	}
	var result struct {
		Data []struct{ Skills []slashSkill }
	}
	if err := json.Unmarshal(msg.Result, &result); err != nil {
		c.slashSkillsError = err.Error()
		c.slashSkillsQueried = false
		return
	}
	seen := make(map[string]bool)
	for _, entry := range result.Data {
		for _, skill := range entry.Skills {
			if !skill.Enabled || skill.Name == "" || skill.Path == "" || seen[skill.Name] {
				continue
			}
			seen[skill.Name] = true
			if skill.ShortDescription != "" {
				skill.Description = skill.ShortDescription
			}
			if skill.Description == "" {
				skill.Description = local("Insert skill", "插入技能")
			}
			c.slashSkills = append(c.slashSkills, skill)
		}
	}
	slices.SortFunc(c.slashSkills, func(a, b slashSkill) int { return strings.Compare(a.Name, b.Name) })
}

func (c *chat) appendSkillInputs(input []map[string]string, text string) []map[string]string {
	if len(c.slashSkills) == 0 || !strings.Contains(text, "$") {
		return input
	}
	seen := make(map[string]bool)
	for token := range strings.FieldsSeq(text) {
		name, mention := strings.CutPrefix(token, "$")
		if !mention {
			continue
		}
		name = strings.TrimRight(name, ".,:;!?)]}，。；：！？、")
		if seen[name] {
			continue
		}
		for _, skill := range c.slashSkills {
			if skill.Name == name {
				input = append(input, map[string]string{"type": "skill", "name": skill.Name, "path": skill.Path})
				seen[name] = true
				break
			}
		}
	}
	return input
}

func (c *chat) slashQuotaLines() []string {
	lines := []string{local("Codex quota unavailable", "暂无 Codex 额度数据")}
	if !c.quota.readAt.IsZero() {
		lines[0] = fmt.Sprintf(local("Remaining %.0f%% · %d minute window", "剩余 %.0f%% · %d 分钟窗口"), c.quota.remaining, c.quota.minutes)
	}
	return append(lines, local("/usage open · Open account usage", "/usage open · 打开账户用量页面"))
}

func openSlashURL(url string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	case "darwin":
		command = exec.Command("open", url)
	default:
		command = exec.Command("xdg-open", url)
	}
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	return nil
}
