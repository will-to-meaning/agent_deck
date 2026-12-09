package codexchat

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestCodexQuotaPollReadsLongestCodexWindowEveryTenSeconds(t *testing.T) {
	var out bytes.Buffer
	c := &chat{server: &appServer{writer: json.NewEncoder(&out)}, requests: make(map[string]string)}
	now := time.Now()
	c.pollCodexQuota(now)
	c.pollCodexQuota(now.Add(9 * time.Second))
	if bytes.Count(out.Bytes(), []byte(codexQuotaMethod)) != 1 {
		t.Fatal("quota should be requested once in the first ten seconds")
	}
	c.response(rpcMessage{ID: json.RawMessage("1"), Result: json.RawMessage(`{
		"rateLimits":{"primary":{"usedPercent":80,"windowDurationMins":300}},
		"rateLimitsByLimitId":{"codex":{
			"primary":{"usedPercent":50,"windowDurationMins":300},
			"secondary":{"usedPercent":6,"windowDurationMins":10080,"resetsAt":1796786379}
		}}}`)})
	if c.quota.remaining != 94 || c.quota.minutes != 10080 || c.quota.reset != 1796786379 || c.quotaRequest != "" {
		t.Fatalf("expected 94%% remaining in the Codex weekly window, got %+v", c.quota)
	}
	c.pollCodexQuota(now.Add(10 * time.Second))
	c.pollCodexQuota(now.Add(20 * time.Second))
	if bytes.Count(out.Bytes(), []byte(codexQuotaMethod)) != 3 || len(c.requests) != 1 || c.quotaRequest != "3" {
		t.Fatal("a slow poll should be replaced on the next ten-second interval")
	}
}

func TestCodexQuotaBarAnimatesEachLostPoint(t *testing.T) {
	now := time.Now()
	c := &chat{}
	bar := workspaceQuotaBar{}
	bar.update(c, codexQuota{remaining: 94, minutes: 10080, reset: 1, readAt: now}, now, false)
	bar.update(c, codexQuota{remaining: 92, minutes: 10080, reset: 1, readAt: now}, now, false)
	if bar.from != 94 || bar.to != 92 || !bar.animating(now.Add(bar.step())) ||
		bar.animating(now.Add(bar.step()+quotaFlightTime)) {
		t.Fatal("two consumed percentage points should launch in sequence")
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 20)
	v := &workspaceView{screen: screen, quotaBar: bar}
	v.renderQuotaBar(2, 19, 80, now.Add(160*time.Millisecond), baseStyle)
	foundDot := false
	for y := 14; y < 19; y++ {
		for x := range 100 {
			r, _, _, _ := screen.GetContent(x, y)
			foundDot = foundDot || r == '⠂'
		}
	}
	if !foundDot || brailleDots(8, false) != '⣿' || brailleDots(0, false) != '⠀' {
		t.Fatal("the indicator should use eight-dot cells and draw the departing dot above the footer")
	}
	bar.update(&chat{}, codexQuota{remaining: 40, minutes: 10080, reset: 1, readAt: now}, now, false)
	if bar.animating(now) {
		t.Fatal("switching to a different pane's account must not animate its balance as spending")
	}
}

func TestClaudeWorkspaceShowsItsOwnQuota(t *testing.T) {
	now := time.Now()
	claude := &chat{kind: core.SourceClaude, ready: true, quota: codexQuota{remaining: 94, minutes: 10080, reset: 200, readAt: now}}
	v := &workspaceView{workspace: &workspace{tabs: []*chat{claude}}}
	v.updateWorkspaceQuota(now)
	if v.quotaBar.source != claude || v.quotaBar.to != 94 {
		t.Fatalf("a Claude pane should drive the footer quota, got %+v", v.quotaBar)
	}
	waiting := &chat{kind: core.SourceClaude, ready: true}
	v = &workspaceView{workspace: &workspace{tabs: []*chat{waiting, claude}, active: 0}}
	v.updateWorkspaceQuota(now)
	if v.quotaBar.source != claude {
		t.Fatal("a Claude pane without a reading should fall through to the next pane")
	}
}

func TestQuotaCountdown(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, tc := range []struct {
		delta int64
		want  string
	}{
		{139 * 3600, local("resets in 5d 19h", "5天19小时后重置")},
		{3601, local("resets in 1h 0m", "1小时0分钟后重置")},
		{61, local("resets in 1m", "1分钟后重置")},
		{1, local("resets in <1m", "不到1分钟后重置")},
		{0, local("awaiting reset", "等待刷新")},
	} {
		if got := quotaCountdown(now.Unix()+tc.delta, now); got != tc.want {
			t.Errorf("delta %d: got %q, want %q", tc.delta, got, tc.want)
		}
	}
	if quotaCountdown(0, now) != "" {
		t.Fatal("missing reset date should omit countdown")
	}
}
