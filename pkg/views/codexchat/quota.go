package codexchat

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	visual "github.com/will-to-meaning/terminal_visuals"
)

const (
	codexQuotaMethod   = "account/rateLimits/read"
	codexQuotaInterval = 10 * time.Second
	quotaFlightTime    = 260 * time.Millisecond
)

type codexRateWindow struct {
	UsedPercent *float64 `json:"usedPercent"`
	Minutes     int      `json:"windowDurationMins"`
	Reset       int64    `json:"resetsAt"`
}

type codexRateSnapshot struct {
	Primary, Secondary *codexRateWindow
}

type codexQuota struct {
	remaining float64
	minutes   int
	reset     int64
	readAt    time.Time
	accountID string
}

// Poll over the session's own app-server connection, which is already
// authenticated for that pane's Codex home.
func (c *chat) pollCodexQuota(now time.Time) {
	if now.Before(c.nextQuotaRead) {
		return
	}
	c.nextQuotaRead = now.Add(codexQuotaInterval)
	if c.quotaRequest != "" {
		delete(c.requests, c.quotaRequest)
		c.quotaRequest = ""
	}
	if c.request(codexQuotaMethod, map[string]bool{"excludeResetCreditDetails": true}) {
		c.quotaRequest = strconv.Itoa(c.nextID)
	}
}

func (c *chat) readCodexQuota(raw json.RawMessage, now time.Time) {
	var result struct {
		RateLimits          codexRateSnapshot
		RateLimitsByLimitID map[string]codexRateSnapshot
		AccountID           string
	}
	if json.Unmarshal(raw, &result) != nil {
		return
	}
	bucket, ok := result.RateLimitsByLimitID["codex"]
	if !ok {
		bucket = result.RateLimits
	}
	var window *codexRateWindow
	for _, candidate := range []*codexRateWindow{bucket.Primary, bucket.Secondary} {
		if candidate != nil && candidate.UsedPercent != nil && (window == nil || candidate.Minutes > window.Minutes) {
			window = candidate
		}
	}
	if window == nil {
		c.quota = codexQuota{}
		return
	}
	c.quota = codexQuota{
		remaining: min(100, max(0, 100-*window.UsedPercent)),
		minutes:   window.Minutes, reset: window.Reset, readAt: now, accountID: result.AccountID,
	}
}

type workspaceQuotaBar struct {
	source   *chat
	quota    codexQuota
	from, to int
	started  time.Time
}

func (v *workspaceView) updateWorkspaceQuota(now time.Time) {
	w := v.workspace
	if v.closingAll || len(w.tabs) == 0 {
		v.quotaBar = workspaceQuotaBar{}
		return
	}
	for offset := range w.tabs {
		c := w.tabs[(w.active+offset)%len(w.tabs)]
		c.mu.Lock()
		if !c.ready || c.closed {
			c.mu.Unlock()
			continue
		}
		switch c.agentKind() {
		case core.SourceCodex:
			if c.server == nil {
				c.mu.Unlock()
				continue
			}
			c.pollCodexQuota(now)
		case core.SourceClaude:
			if c.quota.readAt.IsZero() {
				c.mu.Unlock()
				continue
			}
		default:
			c.mu.Unlock()
			continue
		}
		quota := c.quota
		c.mu.Unlock()
		v.quotaBar.update(c, quota, now, w.motionOff)
		return
	}
	v.quotaBar = workspaceQuotaBar{}
}

func (bar *workspaceQuotaBar) update(source *chat, quota codexQuota, now time.Time, motionOff bool) {
	if source == bar.source && quota == bar.quota {
		if motionOff {
			bar.started = time.Time{}
		}
		return
	}
	points := int(math.Round(quota.remaining))
	old := *bar
	*bar = workspaceQuotaBar{source: source, quota: quota, from: points, to: points}
	if !motionOff && source == old.source && !old.quota.readAt.IsZero() && !quota.readAt.IsZero() &&
		quota.accountID == old.quota.accountID && quota.minutes == old.quota.minutes &&
		quota.reset == old.quota.reset && points < old.to {
		bar.from, bar.started = old.to, now
	}
}

func (b workspaceQuotaBar) step() time.Duration {
	return min(65*time.Millisecond, 1100*time.Millisecond/time.Duration(max(1, b.from-b.to)))
}

func (b workspaceQuotaBar) animating(now time.Time) bool {
	return !b.started.IsZero() && now.Sub(b.started) < time.Duration(b.from-b.to-1)*b.step()+quotaFlightTime
}

func brailleDots(count int, mirror bool) rune {
	bits := [...]rune{1, 2, 4, 64, 8, 16, 32, 128}
	if mirror {
		bits = [...]rune{8, 16, 32, 128, 1, 2, 4, 64}
	}
	mask := rune(0x2800)
	for _, bit := range bits[:max(0, min(count, 8))] {
		mask |= bit
	}
	return mask
}

func quotaCountdown(reset int64, now time.Time) string {
	if reset <= 0 {
		return ""
	}
	seconds := reset - now.Unix()
	if seconds <= 0 {
		return local("awaiting reset", "等待刷新")
	}
	days, hours, minutes := seconds/86400, seconds/3600%24, seconds/60%60
	switch {
	case days > 0:
		return fmt.Sprintf(local("resets in %dd %dh", "%d天%d小时后重置"), days, hours)
	case hours > 0:
		return fmt.Sprintf(local("resets in %dh %dm", "%d小时%d分钟后重置"), hours, minutes)
	case minutes > 0:
		return fmt.Sprintf(local("resets in %dm", "%d分钟后重置"), minutes)
	default:
		return local("resets in <1m", "不到1分钟后重置")
	}
}

func (v *workspaceView) renderQuotaBar(x, y, available int, now time.Time, style tcell.Style) int {
	b := v.quotaBar
	if b.source == nil || available < 15 {
		return x
	}
	label := local("Quota", "额度")
	percent := "—"
	reset := ""
	if !b.quota.readAt.IsZero() {
		switch {
		case b.quota.minutes == 7*1440:
			label = local("Weekly", "周额度")
		case b.quota.minutes > 0 && b.quota.minutes%1440 == 0:
			label = fmt.Sprintf(local("%dd", "%d天"), b.quota.minutes/1440)
		case b.quota.minutes > 0 && b.quota.minutes%60 == 0:
			label = fmt.Sprintf(local("%dh", "%d小时"), b.quota.minutes/60)
		}
		percent = fmt.Sprintf("%g%%", math.Round(b.quota.remaining*10)/10)
		if now.Sub(b.quota.readAt) >= 3*codexQuotaInterval {
			percent += "~"
		}
		reset = quotaCountdown(b.quota.reset, now)
	}
	left := x + textwidth.StringWidth(label) + 1
	room := available - (left - x) - textwidth.StringWidth(percent) - 3
	if room < 1 {
		return x
	}
	columns := min(13, room)
	if reset != "" {
		spare := room - textwidth.StringWidth(reset) - 3
		if spare >= 4 {
			columns = min(columns, spare)
		} else {
			reset = ""
		}
	}
	textwidth.Draw(v.screen, x, y, label, style)
	capacity := min(100, columns*8)
	displayed := b.to
	if b.animating(now) {
		displayed = max(b.to, b.from-1-int(now.Sub(b.started)/b.step()))
	}
	filled := (displayed*capacity + 50) / 100
	for i := range columns {
		count := filled - i*8
		if count <= 0 {
			empty := min(8, capacity-i*8)
			v.screen.SetContent(left+i, y, brailleDots(empty, false), nil, style.Foreground(inkColor(ink.Muted)))
		} else {
			v.screen.SetContent(left+i, y, brailleDots(count, false), nil, style.Foreground(inkColor(ink.Accent)))
		}
	}
	if b.animating(now) && v.menu.kind == menuNone && !v.tokenDetails &&
		!v.selection.held && v.selection.menu().bounds.width == 0 {
		v.drawQuotaFlights(b, left, y, capacity, now)
	}
	tail := percent
	if reset != "" {
		tail += " · " + reset
	}
	textwidth.Draw(v.screen, left+columns+1, y, tail, style)
	return left + columns + 1 + textwidth.StringWidth(tail) + 2
}

func (v *workspaceView) drawQuotaFlights(b workspaceQuotaBar, x, y, capacity int, now time.Time) {
	for i := range b.from - b.to {
		age := now.Sub(b.started) - time.Duration(i)*b.step()
		if age < 0 || age >= quotaFlightTime {
			continue
		}
		before := ((b.from-i)*capacity + 50) / 100
		after := ((b.from-i-1)*capacity + 50) / 100
		if before <= after {
			continue
		}
		col := x + (before-1)/8
		phase := float64(age) / float64(quotaFlightTime)
		point := transcriptParticle{
			origin:  transcriptPoint{col, y},
			target:  transcriptPoint{col + 1 + i%3, y - 3 - i%2},
			scatter: transcriptPoint{2, -1},
		}.position(phase)
		if point.y >= y {
			continue
		}
		width, _ := v.screen.Size()
		if point.x > 0 && point.x < width-1 {
			clearTranscriptWideOverlap(v.screen, point.x, point.y)
			color := visual.Mix(ink.Background, ink.Accent, 1-phase)
			v.screen.SetContent(point.x, point.y, '⠂', nil, baseStyle.Foreground(inkColor(color)))
		}
	}
}
