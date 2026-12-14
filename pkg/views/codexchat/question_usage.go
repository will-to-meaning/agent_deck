package codexchat

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kira-peter/agent_deck/pkg/core"
)

type questionUsage struct {
	Question              string
	Fast                  *bool  `json:",omitempty"`
	Model                 string `json:",omitempty"`
	Started               time.Time
	Ended                 time.Time
	Input, Output         int64
	Reported              bool
	Retries               int
	baseInput, baseOutput int64
}

func (u questionUsage) label(now time.Time) string {
	if !u.Ended.IsZero() {
		now = u.Ended
	}
	elapsed := max(time.Duration(0), now.Sub(u.Started)).Truncate(time.Second)
	tokens := "— · —"
	if u.Reported {
		tokens = fmt.Sprintf("%s · %s", compactTokens(u.Input), compactTokens(u.Output))
	}
	result := elapsed.String() + " · " + tokens
	if u.Retries > 0 {
		result += fmt.Sprintf(" · %s %d", local("Retries", "重试"), u.Retries)
	}
	if !u.Ended.IsZero() && u.Model != "" {
		result += " · " + u.Model
	}
	if !u.Ended.IsZero() && u.Fast != nil {
		result += " · " + fastLabel(u.Fast)
	}
	return result
}

func fastLabel(fast *bool) string {
	if fast == nil {
		return "Fast ?"
	}
	if *fast {
		return "Fast ON"
	}
	return "Fast OFF"
}

func (c *chat) fastSetting() *bool {
	if c.agentKind() == core.SourceClaude && c.slashTier == "" || c.agentKind() == core.SourceCodex && !c.ready && c.slashTier == "" {
		return nil
	}
	fast := c.slashTier == "fast" || c.slashTier == "priority"
	return &fast
}

func (c *chat) beginUsage(question string) {
	u := &questionUsage{Started: time.Now(), Question: question, Model: c.model, Fast: c.fastSetting()}
	if n := len(c.chart.samples); n > 0 {
		last := c.chart.samples[n-1]
		u.baseInput, u.baseOutput = last.Input, last.Output
	}
	c.usageExit = nil
	c.toolAt = time.Time{}
	c.failedAt = time.Time{}
	c.retrying = false
	c.thinkingDots = tokenDotMeter{initialized: true}
	c.liveUsage = u
}

func (c *chat) usageFile() string {
	dir := core.GetConfigDir()
	if dir == "" || c.threadID == "" || c.home == "" {
		return ""
	}
	key := sha256.Sum256([]byte(string(c.agentKind()) + "/" + c.threadID))
	return filepath.Join(dir, "question-usage", fmt.Sprintf("%x.jsonl", key))
}

func (c *chat) loadUsage() {
	path := c.usageFile()
	if c.usageHistory != nil && c.usagePath == path {
		return
	}
	c.usagePath = path
	c.usageHistory = map[string]questionUsage{}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var u questionUsage
		if json.Unmarshal(scanner.Bytes(), &u) == nil {
			c.usageHistory[u.Question] = u
		}
	}
}

func (c *chat) finishUsage() {
	u := c.liveUsage
	c.liveUsage = nil
	if u == nil || u.Question == "" {
		return
	}
	u.Ended = time.Now()
	c.usageExit = u
	c.exitAt = u.Ended
	c.loadUsage()
	c.usageHistory[u.Question] = *u
	if c.usagePath == "" {
		return
	}
	err := os.MkdirAll(filepath.Dir(c.usagePath), 0700)
	if err == nil {
		var f *os.File
		f, err = os.OpenFile(c.usagePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err == nil {
			err = json.NewEncoder(f).Encode(u)
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
		}
	}
	if err != nil {
		c.notice = err.Error()
	}
}
