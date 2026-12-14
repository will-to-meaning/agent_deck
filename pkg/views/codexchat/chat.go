// Package codexchat renders a local Codex app-server session inside AgentDeck.
package codexchat

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
)

type item struct {
	approval        *approvalRecord
	pendingUserText string
	at              time.Time
	ID              string               `json:"id"`
	MessageID       string               `json:"-"`
	Type            string               `json:"type"`
	Text            string               `json:"text"`
	Review          string               `json:"review"`
	Command         string               `json:"command"`
	Output          string               `json:"aggregatedOutput"`
	Status          string               `json:"status"`
	SavedPath       string               `json:"savedPath"`
	Delivery        string               `json:"delivery"`
	Questions       []codexAsyncQuestion `json:"questions"`
	Content         []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Changes []struct {
		Path string `json:"path"`
		Diff string `json:"diff"`
	} `json:"changes"`
}

type turn struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Items  []item `json:"items"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (entry item) isToolCall() bool {
	return entry.Type != "userMessage" && entry.Type != "agentMessage" && entry.Type != "imageGeneration"
}

type chat struct {
	approvalOpen                                 map[string]bool
	liveUsage                                    *questionUsage
	usageHistory                                 map[string]questionUsage
	usagePath                                    string
	slashTitle, slashTier                        string
	slashPinned, slashSkillsQueried              bool
	slashSkills                                  []slashSkill
	slashSkillsPending                           bool
	slashSkillsError                             string
	slashModels                                  []slashModelCapability
	slashRequestID, slashRequestName, slashValue string
	slashCompleted                               *slashReply
	slashTokens, slashContext                    int64

	mu                  sync.Mutex
	screen              tcell.Screen
	server              *appServer
	kind                core.SourceKind
	claudePath          string
	stopClaude          context.CancelFunc
	interruptClaude     func()
	wakeClaude          func()
	home                string
	project, sessionID  string
	threadID, model     string
	modelProvider       string
	reasoningEffort     *string
	modeOverride        workMode
	modeReported        workMode
	modeAtStart         workMode
	runningMode         workMode
	desiredModel        string
	pendingModel        string
	restartAfterConnect bool
	models              []string
	turnID, notice      string
	ready, working      bool
	interruptPending    bool
	stopRestore         bool
	connecting, used    bool
	keepItems           bool
	lastTurnStatus      string
	lastSubmittedTask   string
	lastReferences      []messageReference
	lastActivity        time.Time
	toolAt, failedAt    time.Time
	completedAt         time.Time
	closed              bool
	showToolCalls       bool
	showTools           bool // full output for visible tool calls
	autoApprove         bool
	revealTool          bool
	chartCollapsed      bool
	chartSweep          tokenChartSweep
	historyTimeline     transcriptTimeline
	chart               tokenHistory
	usageExit           *questionUsage
	exitAt              time.Time
	retrying            bool
	thinkingDots        tokenDotMeter
	tokenDots           tokenDotMeter
	items               []item
	itemIndex           map[string]int
	codexHistory        []core.SessionMessage
	codexHistoryTurns   []turn
	codexHistoryCursors map[string]struct{}
	codexPlayback       map[string]*codexPlayback
	codexResponding     bool
	quota               codexQuota
	quotaRequest        string
	nextQuotaRead       time.Time
	requests            map[string]string
	nextID              int
	prompts             []sessionPrompt
	asyncSeen           map[string]bool
	asyncReplies        []codexAsyncReply
	asyncReplyRequest   string
	asyncRetryAfter     string
	followups           []outboundMessage
	followupRequest     string
	followupTurn        string
	draft               []rune
	draftTransfer       *draftTransfer
	draftReferences     []messageReference
	cursor, scroll      int
}

func (c *chat) agentKind() core.SourceKind {
	if c.kind == core.SourceClaude {
		return core.SourceClaude
	}
	return core.SourceCodex
}

func (c *chat) toggleToolDetails() string {
	if !c.showToolCalls {
		return local("Enable Show details in F1 › Chat appearance to view tool calls.", "请先在 F1 → 聊天界面开启「显示细节」。")
	}
	clear(c.approvalOpen)
	c.showTools = !c.showTools
	c.revealTool = false
	if !c.showTools {
		return local("Tool details collapsed for this window.", "此窗口的工具详情已收起。")
	}
	if slices.ContainsFunc(c.items, item.isToolCall) {
		return local("Tool details expanded for this window.", "此窗口的工具详情已展开。")
	}
	return local("Tool details expanded. This window has no tool calls yet.", "工具详情已展开，此窗口暂无工具调用。")
}

func (c *chat) setToolCalls(visible bool) {
	if c.showToolCalls == visible {
		return
	}
	clear(c.approvalOpen)
	c.showToolCalls, c.showTools = visible, false
	c.scroll = 0
	c.revealTool = visible && slices.ContainsFunc(c.items, item.isToolCall)
}

func local(en, zh string) string {
	return (i18n.Text{En: en, Zh: zh}).Get()
}

func (c *chat) send(message map[string]any) bool {
	if err := c.server.writer.Encode(message); err != nil {
		c.finishCodexPlayback(time.Now())
		c.finishUsage()
		c.notice, c.ready, c.working = err.Error(), false, false
		c.connecting = false
		c.interruptPending = false
		c.closeApprovalRecords()
		c.prompts = nil
		c.restoreAfterDisconnect()
		return false
	}
	return true
}

func (c *chat) request(method string, params any) bool {
	c.nextID++
	if !c.send(map[string]any{"id": c.nextID, "method": method, "params": params}) {
		return false
	}
	c.requests[strconv.Itoa(c.nextID)] = method
	return true
}

func (c *chat) response(msg rpcMessage) {
	id := string(msg.ID)
	method := c.requests[id]
	delete(c.requests, id)
	if id != "" && id == c.slashRequestID {
		c.finishSlashResponse(method, msg)
		if method != "model/list" || msg.Error != nil {
			return
		}
	}
	if method == "skills/list" {
		c.readSlashSkills(msg)
		return
	}
	if method == codexQuotaMethod {
		c.quotaRequest = ""
		if msg.Error == nil {
			c.readCodexQuota(msg.Result, time.Now())
		}
		return
	}
	if msg.Error != nil {
		c.discardPendingUserMessage(id)
	}
	if id != "" && id == c.followupRequest {
		c.finishFollowup(msg)
		return
	}
	if id == c.asyncReplyRequest && id != "" {
		c.finishCodexAsyncReply(method, msg)
		return
	}
	if msg.Error != nil {
		if method == "model/list" {
			return // the picker still accepts a manually entered model ID
		}
		c.notice = msg.Error.Message
		switch method {
		case "initialize", "thread/start", "thread/resume":
			c.ready, c.connecting = false, false
		case "thread/turns/list":
			c.notice = local("History load incomplete: ", "历史记录未加载完：") + msg.Error.Message
			c.finishCodexHistory()
			c.ready, c.connecting = true, false
		case "turn/start":
			c.finishUsage()
			c.working, c.interruptPending = false, false
			c.draftTransfer = nil
			c.lastTurnStatus = "failed"
			c.restoreStoppedInput()
		case "turn/interrupt":
			c.stopRestore = false
			c.sendFollowups()
		}
		return
	}
	switch method {
	case "initialize":
		if !c.send(map[string]any{"method": "initialized"}) {
			return
		}
		params := map[string]any{"cwd": c.project}
		if c.desiredModel != "" {
			params["model"] = c.desiredModel
		}
		if c.sessionID == "" {
			c.request("thread/start", params)
		} else {
			params["threadId"], params["excludeTurns"] = c.sessionID, true
			c.request("thread/resume", params)
		}
	case "thread/start", "thread/resume":
		var result struct {
			Thread            struct{ ID string }     `json:"thread"`
			Model             string                  `json:"model"`
			ModelProvider     string                  `json:"modelProvider"`
			ReasoningEffort   *string                 `json:"reasoningEffort"`
			ServiceTier       string                  `json:"serviceTier"`
			CollaborationMode struct{ Mode workMode } `json:"collaborationMode"`
		}
		if json.Unmarshal(msg.Result, &result) != nil || result.Thread.ID == "" {
			c.notice = local("Codex did not return a session ID", "Codex 未返回会话 ID")
			c.connecting = false
			return
		}
		c.threadID, c.model = result.Thread.ID, result.Model
		c.modelProvider = result.ModelProvider
		c.reasoningEffort = result.ReasoningEffort
		c.slashTier = result.ServiceTier
		c.modeReported = result.CollaborationMode.Mode
		c.used = method == "thread/resume"
		if c.used && !c.keepItems {
			if !c.requestCodexHistory("") {
				c.finishCodexHistory()
			}
		} else {
			c.ready, c.connecting = true, false
		}
	case "thread/turns/list":
		c.readCodexHistoryPage(msg.Result)
	case "model/list":
		var result struct{ Data []slashModelCapability }
		if json.Unmarshal(msg.Result, &result) == nil {
			c.models = nil
			c.slashModels = result.Data
			for _, option := range result.Data {
				id := option.Model
				if id == "" {
					id = option.ID
				}
				if id != "" && !slices.Contains(c.models, id) {
					c.models = append(c.models, id)
				}
			}
		}
	case "turn/start":
		var result struct{ Turn turn }
		if json.Unmarshal(msg.Result, &result) == nil && c.working {
			c.turnID = result.Turn.ID
			c.flushInterrupt()
			c.sendCodexAsyncReply()
			c.sendFollowups()
		}
	}
}

func (c *chat) receive(msg rpcMessage) {
	if msg.Method == "" {
		c.response(msg)
		return
	}
	if len(msg.ID) > 0 {
		if msg.Method == "item/tool/requestUserInput" {
			c.queueCodexQuestions(msg)
		} else {
			c.queueApproval(msg)
		}
		return
	}
	var params struct {
		TurnID     string          `json:"turnId"`
		WillRetry  bool            `json:"willRetry"`
		ThreadID   string          `json:"threadId"`
		ItemID     string          `json:"itemId"`
		Delta      string          `json:"delta"`
		Item       item            `json:"item"`
		Turn       turn            `json:"turn"`
		RequestID  json.RawMessage `json:"requestId"`
		TokenUsage struct {
			ModelContextWindow int64 `json:"modelContextWindow"`
			Last               struct {
				Total  int64 `json:"totalTokens"`
				Input  int64 `json:"inputTokens"`
				Output int64 `json:"outputTokens"`
			} `json:"last"`
			Total struct {
				Input  int64 `json:"inputTokens"`
				Output int64 `json:"outputTokens"`
			} `json:"total"`
		} `json:"tokenUsage"`
	}
	if json.Unmarshal(msg.Params, &params) != nil || (params.ThreadID != "" && params.ThreadID != c.threadID && params.ThreadID != c.sessionID) {
		return
	}
	switch msg.Method {
	case "error":
		if params.WillRetry && c.liveUsage != nil && (params.TurnID == "" || params.TurnID == c.turnID) {
			c.liveUsage.Retries++
			c.retrying = true
		}
	case "model/rerouted":
		var route struct{ ToModel string }
		if u := c.liveUsage; u != nil && params.TurnID == c.turnID && json.Unmarshal(msg.Params, &route) == nil && route.ToModel != "" {
			u.Model = route.ToModel
		}
	case "thread/tokenUsage/updated":
		c.slashContext, c.slashTokens = params.TokenUsage.ModelContextWindow, params.TokenUsage.Last.Total
		total := params.TokenUsage.Total
		if u := c.liveUsage; u != nil && (params.TurnID == "" || params.TurnID == c.turnID) {
			if !u.Reported && params.TokenUsage.Last.Total > 0 {
				u.baseInput = total.Input - params.TokenUsage.Last.Input
				u.baseOutput = total.Output - params.TokenUsage.Last.Output
			}
			u.Input = max(0, total.Input-u.baseInput)
			u.Output = max(0, total.Output-u.baseOutput)
			u.Reported = true
		}
		c.chart.record(core.CodexTokenSample{At: time.Now(), Input: total.Input, Output: total.Output})
	case "item/started", "item/completed":
		c.retrying = false
		c.lastActivity = time.Now()
		if msg.Method == "item/started" && params.Item.isToolCall() {
			c.toolAt = c.lastActivity
		}
		if _, known := c.itemIndex[params.Item.ID]; !known {
			params.Item.at = c.lastActivity
		}
		switch params.Item.Type {
		case "agentMessage":
			var old string
			if index, ok := c.itemIndex[params.Item.ID]; ok {
				old = c.items[index].Text
			}
			if msg.Method == "item/completed" && params.Item.Text == "" {
				params.Item.Text = old
			}
			ready := c.bufferCodexText(params.Item.ID, old, params.Item.Text, msg.Method == "item/completed", c.lastActivity)
			c.codexResponding = c.codexResponding || ready
		default:
			c.codexResponding = false
		}
		if u := c.liveUsage; u != nil && u.Question == "" && params.Item.Type == "userMessage" {
			u.Question = params.Item.ID
		}
		c.saveItem(params.Item)
		if msg.Method == "item/completed" && params.Item.Delivery == "async" {
			c.queueCodexAsyncQuestions(params.Item)
		}
	case "item/agentMessage/delta", "item/commandExecution/outputDelta":
		c.retrying = false
		c.lastActivity = time.Now()
		if index, ok := c.itemIndex[params.ItemID]; ok {
			if msg.Method == "item/agentMessage/delta" {
				old := c.items[index].Text
				c.items[index].Text += params.Delta
				ready := c.bufferCodexText(params.ItemID, old, c.items[index].Text, false, c.lastActivity)
				c.codexResponding = c.codexResponding || ready
			} else {
				c.items[index].Output += params.Delta
			}
		}
	case "turn/started":
		c.turnID, c.working, c.used = params.Turn.ID, true, true
		c.codexResponding = false
		c.flushInterrupt()
		c.sendCodexAsyncReply()
		c.sendFollowups()
	case "turn/completed":
		c.finishUsage()
		c.finishCodexPlayback(time.Now())
		if c.working && params.Turn.Status == "completed" {
			c.completedAt = time.Now()
		}
		c.turnID, c.working = "", false
		c.interruptPending = false
		c.lastTurnStatus = params.Turn.Status
		if c.lastTurnStatus == "failed" {
			c.failedAt = time.Now()
		}
		c.closeApprovalRecords()
		c.prompts = slices.DeleteFunc(c.prompts, func(p sessionPrompt) bool { return !p.async })
		if params.Turn.Error != nil {
			c.notice = params.Turn.Error.Message
		}
		if c.stopRestore {
			c.restoreStoppedInput()
			return
		}
		c.sendCodexAsyncReply()
		c.sendFollowups()
	case "serverRequest/resolved":
		c.removePrompt(string(params.RequestID))
		c.sendFollowups()
	}
}

func (c *chat) saveItem(entry item) {
	if entry.Type == "exitedReviewMode" && entry.Review != "" {
		entry.Type, entry.Text = "agentMessage", entry.Review
	}
	switch entry.Type {
	case "deckApproval", "userMessage", "agentMessage", "commandExecution", "fileChange", "mcpToolCall", "webSearch", "imageGeneration":
	default:
		return
	}
	if entry.Type == "userMessage" {
		if len(entry.Content) == 0 {
			return
		}
		if _, known := c.itemIndex[entry.ID]; !known {
			if entry.ID != "" {
				c.mergePendingUserMessage(entry)
			}
		}
	}
	if index, ok := c.itemIndex[entry.ID]; ok {
		if entry.at.IsZero() {
			entry.at = c.items[index].at
		}
		if entry.Output == "" {
			entry.Output = c.items[index].Output
		}
		if entry.SavedPath == "" {
			entry.SavedPath = c.items[index].SavedPath
		}
		if entry.MessageID == "" {
			entry.MessageID = c.items[index].MessageID
		}
		c.items[index] = entry
	} else if entry.ID != "" {
		c.itemIndex[entry.ID] = len(c.items)
		c.items = append(c.items, entry)
	}
}

func (c *chat) queueApproval(msg rpcMessage) {
	if msg.Method != "item/commandExecution/requestApproval" && msg.Method != "item/fileChange/requestApproval" {
		c.notice = local("Open the original CLI for this request: ", "此请求请使用原版 CLI：") + msg.Method
		c.send(map[string]any{"id": msg.ID, "error": map[string]any{"code": -32601, "message": "Unsupported AgentDeck request"}})
		return
	}
	var params struct {
		ThreadID  string                           `json:"threadId"`
		ItemID    string                           `json:"itemId"`
		Kind      string                           `json:"kind"`
		Command   string                           `json:"command"`
		CWD       string                           `json:"cwd"`
		Reason    string                           `json:"reason"`
		Root      string                           `json:"grantRoot"`
		Network   *struct{ Host, Protocol string } `json:"networkApprovalContext"`
		Decisions []json.RawMessage                `json:"availableDecisions"`
	}
	if json.Unmarshal(msg.Params, &params) != nil || params.ThreadID != c.threadID || (params.Kind != "" && params.Kind != "command") {
		c.send(map[string]any{"id": msg.ID, "result": map[string]string{"decision": "cancel"}})
		return
	}
	accept, decline := len(params.Decisions) == 0, len(params.Decisions) == 0
	for _, decision := range params.Decisions {
		accept = accept || string(decision) == `"accept"`
		decline = decline || string(decision) == `"decline"`
	}
	var details []string
	hasTarget := false
	switch {
	case params.Network != nil:
		details = append(details, params.Network.Protocol+": "+params.Network.Host)
		hasTarget = params.Network.Host != ""
	case msg.Method == "item/commandExecution/requestApproval":
		details = append(details, params.Command, params.CWD)
		hasTarget = params.Command != ""
	default:
		if params.Root != "" {
			details = append(details, params.Root)
			hasTarget = true
		}
		if index, ok := c.itemIndex[params.ItemID]; ok {
			for _, change := range c.items[index].Changes {
				details = append(details, change.Path, change.Diff)
				hasTarget = hasTarget || change.Path != ""
			}
		}
	}
	oneTimeOperation := params.Network == nil && params.Root == ""
	c.queuePermission(string(msg.ID), params.Reason, strings.Join(details, "\n"), accept && hasTarget, oneTimeOperation, func(allowed bool) {
		decision := "cancel"
		if allowed {
			decision = "accept"
		} else if decline {
			decision = "decline"
		}
		c.send(map[string]any{"id": msg.ID, "result": map[string]string{"decision": decision}})
	})
}

func (c *chat) flushInterrupt() {
	if c.interruptPending && c.turnID != "" {
		c.interruptPending = false
		c.request("turn/interrupt", map[string]string{"threadId": c.threadID, "turnId": c.turnID})
	}
}

func (c *chat) interrupt() {
	switch {
	case c.working && c.interruptClaude != nil:
		c.stopRestore = true
		c.interruptClaude()
	case c.working && c.server != nil:
		if c.stopRestore {
			return
		}
		c.stopRestore = true
		c.interruptPending = true
		c.flushInterrupt()
	case len(c.prompts) > 0:
		c.finishPrompt(nil)
	case len(c.followups) > 0:
		c.stopRestore = true
		c.restoreStoppedInput()
	}
}

func (c *chat) handleKey(event *tcell.EventKey) {
	if event.Key() == tcell.KeyF9 {
		if c.canContinue() {
			instruction := local(
				"Continue the interrupted task. Check what already completed and carry out the remaining steps.",
				"请继续被中断的任务。先检查已经完成的步骤，再完成剩下的步骤。",
			)
			if c.lastSubmittedTask != "" {
				instruction += "\n\n" + local("Original request:", "原始请求：") + "\n" + c.lastSubmittedTask
			}
			c.startTurn(instruction, c.lastReferences...)
		} else {
			c.interrupt()
		}
		return
	}
	if event.Key() == tcell.KeyCtrlC {
		c.interrupt()
		return
	}
	if len(c.prompts) > 0 {
		c.handlePrompt(event)
		return
	}
	switch event.Key() {
	case tcell.KeyPgUp:
		c.scrollTranscript(5)
	case tcell.KeyPgDn:
		c.scrollTranscript(-5)
	case tcell.KeyLeft:
		c.cursor = max(c.cursor-1, 0)
	case tcell.KeyRight:
		c.cursor = min(c.cursor+1, len(c.draft))
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyHome, tcell.KeyEnd:
		c.moveDraftCursor(event.Key(), event.Modifiers())
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if c.cursor > 0 {
			c.draft = slices.Delete(c.draft, c.cursor-1, c.cursor)
			c.cursor--
		}
	case tcell.KeyDelete:
		if c.cursor < len(c.draft) {
			c.draft = slices.Delete(c.draft, c.cursor, c.cursor+1)
		}
	case tcell.KeyRune:
		c.insertDraft(event.Rune())
	case tcell.KeyTab:
		c.insertDraft('\t')
	case tcell.KeyCtrlJ:
		c.insertDraft('\n')
	case tcell.KeyEnter:
		if event.Modifiers()&tcell.ModCtrl != 0 {
			c.sendDraft()
		} else {
			c.insertDraft('\n')
		}
	}
}

func (c *chat) canContinue() bool {
	return c.ready && !c.working && !c.stopRestore && len(c.prompts) == 0 && c.lastTurnStatus == "interrupted"
}

func (c *chat) stopHint() string {
	if c.canContinue() {
		return local("F9 Continue", "F9 继续")
	}
	return local("F9 Stop", "F9 中断")
}

func (c *chat) sendDraft() {
	input := string(c.draft)
	if !c.ready || c.stopRestore || strings.TrimSpace(input) == "" {
		return
	}
	var transfer *draftTransfer
	if c.working || c.followupRequest != "" {
		alreadyQueued := len(c.followups) != 0
		c.followups = append(c.followups, outboundMessage{input, c.draftReferences})
		c.notice = local("Follow-up queued.", "??????")
		c.sendFollowups()
		if !alreadyQueued && c.followupRequest != "" {
			transfer = newDraftTransfer(input, c.draft, c.cursor)
			c.stageUserMessage(transfer, c.followupRequest, c.draftReferences)
		}
	} else {
		before := len(c.items)
		if !c.startTurn(input, c.draftReferences...) {
			return
		}
		transfer = newDraftTransfer(input, c.draft, c.cursor)
		// Claude records the user item locally while starting the turn.
		if len(c.items) > before {
			transfer.match(c.items[before], time.Now())
		} else if c.agentKind() == core.SourceCodex {
			c.stageUserMessage(transfer, strconv.Itoa(c.nextID), c.draftReferences)
		}
		c.lastSubmittedTask = input
		c.lastReferences = c.draftReferences
	}
	c.draftTransfer = transfer
	c.draft, c.cursor = nil, 0
	c.draftReferences = nil
}

func (c *chat) startTurn(input string, references ...messageReference) bool {
	if !c.ready || c.working || strings.TrimSpace(input) == "" {
		return false
	}
	if c.agentKind() == core.SourceClaude {
		c.startClaudeTurn(input, references...)
		return c.working
	}
	c.notice = ""
	if !c.request("turn/start", c.codexTurnInput(input, references...)) {
		return false
	}
	c.beginUsage("")
	c.beginMode()
	c.scroll, c.working = 0, true
	c.codexResponding = false
	return true
}
