package codexchat

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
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
	if c.quota.remaining != 94 || c.quota.minutes != 10080 || c.quotaRequest != "" {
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
