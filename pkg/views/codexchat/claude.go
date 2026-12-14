package codexchat

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kira-peter/agent_deck/pkg/core"
)

type claudeContent struct {
	Type, ID, Name, Text string
	ToolUseID            string `json:"tool_use_id"`
	Input, Content       json.RawMessage
	IsError              bool `json:"is_error"`
}

type claudeUsage struct {
	Speed      string `json:"speed"`
	Input      int64  `json:"input_tokens"`
	Output     int64  `json:"output_tokens"`
	CacheRead  int64  `json:"cache_read_input_tokens"`
	CacheWrite int64  `json:"cache_creation_input_tokens"`
}

type claudeEvent struct {
	Response struct {
		Subtype   string
		RequestID string `json:"request_id"`
		Response  struct{ Models []struct{ Value string } }
	}

	Type, Subtype, Model, Result string
	Attempt                      int
	UUID                         string
	SessionID                    string   `json:"session_id"`
	ParentToolID                 string   `json:"parent_tool_use_id"`
	PermissionMode               workMode `json:"permissionMode"`
	IsError                      bool     `json:"is_error"`
	Errors                       []string
	Denials                      []json.RawMessage `json:"permission_denials"`
	RequestID                    string            `json:"request_id"`
	Request                      struct {
		DecisionReason              string `json:"decision_reason"`
		Subtype, Title, Description string
		ToolName                    string `json:"tool_name"`
		BlockedPath                 string `json:"blocked_path"`
		Input                       map[string]json.RawMessage
	}
	Message struct {
		Usage   *claudeUsage
		ID      string
		Model   string
		Content []claudeContent
	}
	Event struct {
		Type    string
		Index   int
		Message struct {
			ID    string
			Usage *claudeUsage
		}
		Usage *claudeUsage
		Delta struct{ Type, Text string }
	}
	Usage         claudeUsage
	RateLimitInfo claudeRateLimit `json:"rate_limit_info"`
}

func (c *chat) connectClaude(historyPath string, wake func()) {
	path, lookupErr := exec.LookPath("claude")
	var history []core.SessionMessage
	var usage core.Usage
	var modified time.Time
	if historyPath != "" && !c.keepItems {
		history, _ = core.NewClaudeDir(c.home).GetSessionMessagesFromFile(historyPath, 0)
		usage, _ = core.ScanSessionUsage(historyPath)
		if info, err := os.Stat(historyPath); err == nil {
			modified = info.ModTime()
		}
	}
	c.mu.Lock()
	defer wake()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.connecting = false
	if lookupErr != nil {
		c.notice = lookupErr.Error()
		return
	}
	c.claudePath, c.wakeClaude = path, wake
	c.threadID, c.used = c.sessionID, c.sessionID != ""
	if c.desiredModel != "" {
		c.model = c.desiredModel
	}
	for i, message := range history {
		entry := claudeMessage(fmt.Sprintf("claude-history-%d", i), message.Role, message.Content, message.ID)
		entry.at = message.Time
		c.saveItem(entry)
	}
	c.restoreApprovalRecords()
	if !modified.IsZero() && usage.InputTokens+usage.OutputTokens+usage.CacheReadTokens+usage.CacheWriteTokens > 0 {
		c.chart.record(core.CodexTokenSample{At: modified, Input: usage.InputTokens + usage.CacheReadTokens + usage.CacheWriteTokens, Output: usage.OutputTokens})
	}
	if c.quota.readAt.IsZero() {
		if quota, ok := claudeQuotaCache(c.home); ok {
			c.quota = quota
		}
	}
	c.ready = true
}

// Claude starts a new CLI process per turn, including resumed conversations.
func (v *workspaceView) selectClaudeModel(c *chat, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.desiredModel = id
	c.pendingModel = ""
	if !c.working {
		c.model = id
	}
	v.modelToast = fmt.Sprintf(local("Next turn: %s", "下一轮模型：%s"), id)
	v.modelToastUntil = time.Now().Add(time.Second)
}

func newClaudeID() string {
	id := make([]byte, 16)
	rand.Read(id)
	id[6] = (id[6] & 15) | 64
	id[8] = (id[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func (c *chat) appendClaudeMessage(id, role, text, messageID string) {
	entry := claudeMessage(id, role, text, messageID)
	if _, known := c.itemIndex[id]; !known {
		entry.at = time.Now()
	}
	c.saveItem(entry)
}

func claudeMessage(id, role, text, messageID string) item {
	if role == "assistant" {
		return item{ID: id, MessageID: messageID, Type: "agentMessage", Text: text}
	}
	return newUserMessage(id, messageID, text)
}

func newUserMessage(id, messageID, text string) item {
	entry := item{ID: id, MessageID: messageID, Type: "userMessage"}
	entry.Content = append(entry.Content, struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{Type: "text", Text: text})
	return entry
}

// startClaudeTurn is called with the chat locked. Claude Code's print process is
// scoped to one turn; later turns resume the same local session ID.
func (c *chat) startClaudeTurn(input string, references ...messageReference) {
	if c.threadID == "" {
		c.threadID = newClaudeID()
	}
	args := []string{"--print", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio"}
	if c.used {
		args = append(args, "--resume="+c.threadID)
	} else {
		args = append(args, "--session-id="+c.threadID)
	}
	if c.desiredModel != "" {
		args = append(args, "--model="+c.desiredModel)
		c.model = c.desiredModel
	}
	if mode := c.claudeModeFlag(); mode != "" {
		args = append(args, mode)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := claudeCommand(ctx, c.claudePath, args)
	if err != nil {
		cancel()
		c.notice = err.Error()
		return
	}
	cmd.Dir = c.project
	cmd.Env = append(cmd.Environ(), "CLAUDE_CONFIG_DIR="+c.home)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	var stdin io.WriteCloser
	if err == nil {
		stdin, err = cmd.StdinPipe()
	}
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		if stdout != nil {
			stdout.Close()
		}
		if stdin != nil {
			stdin.Close()
		}
		c.notice = err.Error()
		return
	}
	c.nextID++
	prefix := fmt.Sprintf("claude-%d-", c.nextID)
	userID := newClaudeID()
	message := claudeInput(input, references)
	c.appendClaudeMessage(prefix+"user", "user", message, userID)
	c.codexResponding = false
	c.slashTier = ""
	c.beginUsage(userID)
	c.beginMode()
	c.scroll, c.working = 0, true
	c.notice, c.stopClaude = "", cancel
	writer := json.NewEncoder(stdin)
	interrupted := false
	var stopTimer *time.Timer
	send := func(event map[string]any) {
		if err := writer.Encode(event); err != nil {
			c.notice = err.Error()
			_ = stdin.Close()
		}
	}
	control := func(id, subtype string) {
		send(map[string]any{"type": "control_request", "request_id": id, "request": map[string]string{"subtype": subtype}})
	}
	c.interruptClaude = func() {
		if interrupted {
			return
		}
		interrupted = true
		c.closeApprovalRecords()
		c.prompts = nil
		c.notice, c.lastTurnStatus = "", "interrupted"
		stopTimer = time.AfterFunc(2*time.Second, cancel)
		control("deck-interrupt", "interrupt")
	}
	sessionID := c.threadID
	wake := c.wakeClaude
	go func() {
		defer cancel()
		c.mu.Lock()
		if !c.closed && !interrupted {
			control("deck-init", "initialize")
			send(map[string]any{"type": "user", "session_id": sessionID, "uuid": userID, "parent_tool_use_id": nil,
				"message": map[string]string{"role": "user", "content": message}})
		}
		c.mu.Unlock()
		state := claudeTurn{prefix: prefix}
		scan := bufio.NewScanner(stdout)
		scan.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for scan.Scan() {
			var event claudeEvent
			if json.Unmarshal(scan.Bytes(), &event) != nil {
				continue
			}
			c.mu.Lock()
			if !c.closed {
				switch event.Type {
				case "control_request":
					if !interrupted {
						c.queueClaudePrompt(event, send)
					}
				case "control_cancel_request":
					c.removePrompt(event.RequestID)
				case "result":
					if interrupted {
						state.finished = true
					} else {
						state.apply(c, event)
					}
				default:
					state.apply(c, event)
				}
				if state.finished {
					_ = stdin.Close()
				}
			}
			c.mu.Unlock()
			wake()
		}
		if scan.Err() != nil {
			_ = cmd.Process.Kill()
		}
		waitErr := cmd.Wait()
		c.mu.Lock()
		if stopTimer != nil {
			stopTimer.Stop()
		}
		if !c.closed {
			c.finishUsage()
			c.working, c.stopClaude, c.interruptClaude = false, nil, nil
			c.closeApprovalRecords()
			c.prompts = nil
			switch {
			case interrupted || ctx.Err() != nil:
				c.lastTurnStatus = "interrupted"
				c.notice = ""
			case scan.Err() != nil:
				c.notice, c.lastTurnStatus = scan.Err().Error(), "failed"
			case waitErr != nil || !state.finished:
				c.lastTurnStatus = "failed"
				if c.notice == "" {
					c.notice = strings.TrimSpace(stderr.String())
					if c.notice == "" && waitErr != nil {
						c.notice = waitErr.Error()
					}
					if c.notice == "" {
						c.notice = local("Claude Code closed before sending a result.", "Claude Code 在返回结果前退出。")
					}
				}
			}
			if c.lastTurnStatus == "failed" {
				c.failedAt = time.Now()
			}
			if !interrupted && waitErr == nil && state.finished && c.lastTurnStatus == "completed" {
				c.completedAt = time.Now()
			}
			if !c.used {
				path := filepath.Join(c.home, "projects", core.EncodePath(c.project), c.threadID+".jsonl")
				if _, err := os.Stat(path); err == nil {
					c.used = true
				}
			}
			if c.stopRestore {
				c.restoreStoppedInput()
			} else {
				c.sendFollowups()
			}
		}
		c.mu.Unlock()
		wake()
	}()
}

func (c *chat) queueClaudePrompt(event claudeEvent, send func(map[string]any)) {
	id, request := event.RequestID, event.Request
	if id == "" {
		return
	}
	reply := func(subtype string, payload map[string]any) {
		payload["subtype"], payload["request_id"] = subtype, id
		send(map[string]any{"type": "control_response", "response": payload})
	}
	if request.Subtype != "can_use_tool" {
		reply("error", map[string]any{"error": "Unsupported AgentDeck control request"})
		return
	}
	decide := func(allow bool) {
		response := map[string]any{"behavior": "deny", "message": "User declined this request"}
		if allow {
			response = map[string]any{"behavior": "allow", "updatedInput": request.Input}
		}
		reply("success", map[string]any{"response": response})
	}
	if request.ToolName == "AskUserQuestion" {
		var questions []promptQuestion
		if json.Unmarshal(request.Input["questions"], &questions) != nil || len(questions) == 0 {
			decide(false)
			return
		}
		for i := range questions {
			questions[i].ID = questions[i].Question
			questions[i].IsOther = true
		}
		c.queueQuestions(id, questions, func(answers map[string][]string) {
			if len(answers) == 0 {
				decide(false)
				return
			}
			values := make(map[string]string, len(answers))
			for question, selections := range answers {
				values[question] = strings.Join(selections, ", ")
			}
			request.Input["answers"], _ = json.Marshal(values)
			decide(true)
		})
		return
	}
	parts := []string{request.Title, request.Description, request.DecisionReason}
	literal := maps.Clone(request.Input)
	keys := []string{"description"}
	if request.ToolName == "ExitPlanMode" {
		keys = append(keys, "plan")
	}
	for _, key := range keys {
		var value string
		if json.Unmarshal(literal[key], &value) == nil && strings.TrimSpace(value) != "" {
			if value != request.Description {
				parts = append(parts, value)
			}
			delete(literal, key)
		}
	}
	input, _ := json.MarshalIndent(literal, "", "  ")
	explanation := strings.TrimSpace(strings.Join(parts, "\n\n"))
	detail := request.ToolName + "\n"
	if request.BlockedPath != "" {
		detail += request.BlockedPath + "\n"
	}
	detail += string(input)
	c.queuePermission(id, explanation, detail, request.ToolName != "" && request.Input != nil, claudeAutoEligible(request.ToolName, request.BlockedPath, request.Input), decide)
}

func claudeAutoEligible(tool, blockedPath string, input map[string]json.RawMessage) bool {
	if blockedPath != "" {
		return false
	}
	var field string
	switch tool {
	case "Bash", "PowerShell":
		field = "command"
	case "Edit", "MultiEdit", "Write":
		field = "file_path"
	case "NotebookEdit":
		field = "notebook_path"
	default:
		return false
	}
	var target string
	return json.Unmarshal(input[field], &target) == nil && strings.TrimSpace(target) != ""
}

type claudeTurn struct {
	usage             map[string]claudeUsage
	prefix            string
	streamMessageID   string
	streamed          string
	finished, replied bool
}

var (
	claudeQuotas   = map[string]codexQuota{}
	claudeQuotasMu sync.Mutex
)

func claudeQuotaCache(home string) (codexQuota, bool) {
	claudeQuotasMu.Lock()
	defer claudeQuotasMu.Unlock()
	quota, ok := claudeQuotas[home]
	return quota, ok
}

type claudeRateLimit struct {
	Status        string
	RateLimitType string `json:"rateLimitType"`
	Utilization   float64
	ResetsAt      int64
}

func (c *chat) recordClaudeQuota(info claudeRateLimit) {
	minutes := 0
	switch info.RateLimitType {
	case "five_hour":
		minutes = 300
	case "seven_day":
		minutes = 10080
	default:
		return
	}
	if !c.quota.readAt.IsZero() && minutes < c.quota.minutes {
		return
	}
	used := info.Utilization
	if used < 0 {
		used = 0
	} else if used > 1 {
		used = 1
	}
	c.quota = codexQuota{remaining: (1 - used) * 100, minutes: minutes, reset: info.ResetsAt, readAt: time.Now()}
	claudeQuotasMu.Lock()
	claudeQuotas[c.home] = c.quota
	claudeQuotasMu.Unlock()
}

func (c *chat) recordClaudeSpeed(speed string) {
	if speed != "fast" && speed != "standard" {
		return
	}
	c.slashTier = speed
	if c.liveUsage != nil {
		c.liveUsage.Fast = c.fastSetting()
	}
}

func (t *claudeTurn) observeUsage(c *chat, id string, value *claudeUsage) {
	if value != nil {
		c.recordClaudeSpeed(value.Speed)
	}
	u := c.liveUsage
	if u == nil || value == nil || id == "" {
		return
	}
	if t.usage == nil {
		t.usage = make(map[string]claudeUsage)
	}
	previous := t.usage[id]
	current := claudeUsage{Input: max(previous.Input, value.Input), CacheRead: max(previous.CacheRead, value.CacheRead), CacheWrite: max(previous.CacheWrite, value.CacheWrite), Output: max(previous.Output, value.Output)}
	u.Input += current.Input - previous.Input + current.CacheRead - previous.CacheRead + current.CacheWrite - previous.CacheWrite
	u.Output += current.Output - previous.Output
	u.Reported = true
	t.usage[id] = current
}

func (t *claudeTurn) textID() string {
	return t.prefix + "assistant"
}

// replyText keeps one assistant bubble for the whole turn. A streamed prefix is
// replaced by its final snapshot; text from the next model call is appended.
func (t *claudeTurn) replyText(current, block string) string {
	if t.streamed != "" && strings.HasPrefix(block, t.streamed) {
		current = strings.TrimSuffix(current, t.streamed)
	} else if t.streamed != "" && strings.HasPrefix(t.streamed, block) {
		return current
	}
	t.streamed = ""
	if current == "" {
		return block
	}
	return current + "\n\n" + block
}

func (t *claudeTurn) apply(c *chat, event claudeEvent) {
	if event.ParentToolID != "" && event.Type != "user" {
		return
	}
	if event.SessionID != "" && event.ParentToolID == "" {
		c.threadID = event.SessionID
	}
	switch event.Type {
	case "control_response":
		reply := event.Response
		if reply.Subtype == "success" && reply.RequestID == "deck-init" && len(reply.Response.Models) > 0 {
			var models []string
			for _, m := range reply.Response.Models {
				if m.Value != "" {
					models = append(models, m.Value)
				}
			}
			if len(models) > 0 {
				c.models = models
			}
		}
	case "system":
		if event.Subtype == "api_retry" && c.liveUsage != nil {
			c.retrying = true
			c.liveUsage.Retries = max(c.liveUsage.Retries, event.Attempt)
		}
		if event.Subtype == "init" && event.Model != "" {
			c.model = event.Model
			if c.liveUsage != nil {
				c.liveUsage.Model = c.model
			}
		}
		if event.Subtype == "init" || event.Subtype == "status" {
			c.recordClaudeMode(event.PermissionMode)
		}
	case "rate_limit_event":
		c.recordClaudeQuota(event.RateLimitInfo)
	case "stream_event":
		c.retrying = false
		if event.Event.Type == "message_start" {
			t.streamMessageID = event.Event.Message.ID
			c.codexResponding = false
			t.observeUsage(c, t.streamMessageID, event.Event.Message.Usage)
		}
		t.observeUsage(c, t.streamMessageID, event.Event.Usage)
		if event.Event.Delta.Type == "text_delta" {
			c.codexResponding = true
			c.lastActivity = time.Now()
			id := t.textID()
			t.streamed += event.Event.Delta.Text
			if i, ok := c.itemIndex[id]; ok {
				c.items[i].Text += event.Event.Delta.Text
			} else {
				c.appendClaudeMessage(id, "assistant", event.Event.Delta.Text, t.streamMessageID)
			}
		}
	case "assistant":
		c.retrying = false
		t.observeUsage(c, event.Message.ID, event.Message.Usage)
		c.lastActivity = time.Now()
		c.used = true
		if event.Message.Model != "" && event.Message.Model != "<synthetic>" {
			c.model = event.Message.Model
			if c.liveUsage != nil {
				c.liveUsage.Model = c.model
			}
		}
		messageID := event.UUID
		if messageID == "" {
			messageID = event.Message.ID
		}
		for _, part := range event.Message.Content {
			switch part.Type {
			case "text":
				c.codexResponding = true
				id := t.textID()
				var current string
				if i, ok := c.itemIndex[id]; ok {
					current = c.items[i].Text
				}
				c.appendClaudeMessage(id, "assistant", t.replyText(current, part.Text), messageID)
				t.replied = true
			case "tool_use":
				c.toolAt = c.lastActivity
				c.codexResponding = false
				command := part.Name
				var args struct {
					Command  string
					FilePath string `json:"file_path"`
				}
				if json.Unmarshal(part.Input, &args) == nil {
					if args.Command != "" {
						command = args.Command
					} else if args.FilePath != "" {
						command += " " + args.FilePath
					}
				}
				c.saveItem(item{ID: part.ID, Type: "commandExecution", Command: command, Status: "inProgress"})
			}
		}
		t.streamMessageID = ""
	case "user":
		for _, part := range event.Message.Content {
			if part.Type != "tool_result" {
				continue
			}
			c.lastActivity = time.Now()
			if i, ok := c.itemIndex[part.ToolUseID]; ok {
				var output string
				if json.Unmarshal(part.Content, &output) != nil {
					var blocks []claudeContent
					if json.Unmarshal(part.Content, &blocks) == nil {
						var lines []string
						for _, b := range blocks {
							if b.Type == "text" {
								lines = append(lines, b.Text)
							}
						}
						output = strings.Join(lines, "\n")
					}
				}
				c.items[i].Output, c.items[i].Status = output, "completed"
				if part.IsError {
					c.items[i].Status = "failed"
				}
			}
		}
	case "result":
		t.finished = true
		c.lastTurnStatus = "completed"
		if event.IsError || strings.HasPrefix(event.Subtype, "error") {
			c.lastTurnStatus = "failed"
			c.notice = event.Result
			if c.notice == "" {
				c.notice = strings.Join(event.Errors, "\n")
			}
			if c.notice == "" {
				c.notice = event.Subtype
			}
		} else {
			c.used = true
			if !t.replied && event.Result != "" {
				c.appendClaudeMessage(t.textID(), "assistant", event.Result, event.UUID)
			}
			if len(event.Denials) > 0 {
				c.notice = local("A Claude Code tool call was declined.", "Claude Code 工具调用被拒绝。")
			}
		}
		c.recordClaudeSpeed(event.Usage.Speed)
		input := event.Usage.Input + event.Usage.CacheRead + event.Usage.CacheWrite
		output := event.Usage.Output
		if u := c.liveUsage; u != nil {
			u.Input, u.Output, u.Reported = input, output, true
		}
		if n := len(c.chart.samples); n > 0 {
			input += c.chart.samples[n-1].Input
			output += c.chart.samples[n-1].Output
		}
		c.chart.record(core.CodexTokenSample{At: time.Now(), Input: input, Output: output})
	}
}
