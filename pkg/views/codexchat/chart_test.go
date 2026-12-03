package codexchat

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

func TestTokenBucketsAccumulateRunningTotalsOnce(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 30, 0, 0, time.UTC)
	var history tokenHistory
	for _, sample := range []core.CodexTokenSample{
		{At: start, Input: 100, Output: 10},
		{At: start.Add(800 * time.Millisecond), Input: 160, Output: 20},
		{At: start.Add(time.Second), Input: 160, Output: 20},     // duplicate
		{At: start.Add(2 * time.Second), Input: 120, Output: 20}, // stale update
		{At: start.Add(3 * time.Second), Input: 200, Output: 27},
	} {
		history.record(sample)
	}
	buckets, origin, step := history.buckets(8, start.Add(4*time.Second))
	if !origin.Equal(start) || step != time.Second || len(buckets) != 5 {
		t.Fatalf("unexpected time axis: %v %v %v", origin, step, buckets)
	}
	want := []tokenBucket{{160, 20, 180}, {0, 0, 180}, {0, 0, 180}, {40, 7, 227}, {0, 0, 227}}
	for i, b := range buckets {
		if b != want[i] {
			t.Errorf("bucket %d: got %+v, want %+v", i, b, want[i])
		}
	}
	compressed, _, step := history.buckets(2, start.Add(4*time.Second))
	if len(compressed) > 2 || step <= time.Second || compressed[len(compressed)-1].total != 227 {
		t.Fatalf("unexpected compressed buckets: %v %v", step, compressed)
	}
}

func TestTokenNotificationDrawsLineAndStackedColors(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(90, 30)
	c := chat{screen: screen, project: "demo", threadID: "active"}
	c.receive(rpcMessage{Method: "thread/tokenUsage/updated", Params: json.RawMessage(`{
		"threadId":"other","tokenUsage":{"total":{"inputTokens":800,"outputTokens":800}}
	}`)})
	c.receive(rpcMessage{Method: "thread/tokenUsage/updated", Params: json.RawMessage(`{
		"threadId":"active","tokenUsage":{"total":{"inputTokens":100,"cachedInputTokens":90,"outputTokens":35}}
	}`)})
	if len(c.chart.samples) != 1 || c.chart.samples[0].Input != 100 || c.chart.samples[0].Output != 35 {
		t.Fatalf("wrong token totals: %+v", c.chart.samples)
	}
	c.render()
	var line, inputs, outputs, overlap bool
	cells, _, _ := screen.GetContents()
	for _, cell := range cells {
		if len(cell.Runes) == 0 {
			continue
		}
		fg, bg, _ := cell.Style.Decompose()
		r := cell.Runes[0]
		isLine := r > '⠀' && r <= '⣿' && fg == totalColor
		line = line || isLine
		overlap = overlap || (isLine && (bg == inputColor || bg == outputColor))
		if r == '█' || r == '▄' {
			inputs = inputs || fg == inputColor || bg == inputColor
			outputs = outputs || fg == outputColor || bg == outputColor
		}
	}
	if !line || !inputs || !outputs || !overlap {
		t.Fatalf("missing graph layers, line=%t input=%t output=%t overlap=%t", line, inputs, outputs, overlap)
	}
	_, _, totalAxis, _ := screen.GetContent(1, 6)
	if fg, _, _ := totalAxis.Decompose(); fg != totalColor {
		t.Error("cumulative axis should match the line color")
	}
	_, _, barAxis, _ := screen.GetContent(8, 6)
	if fg, _, _ := barAxis.Decompose(); fg != inputColor {
		t.Error("bar axis should match the input color")
	}
	c.chartCollapsed = true
	c.render()
	if r, _, _, _ := screen.GetContent(2, 3); r != '▸' {
		t.Fatalf("expected collapsed token row, got %q", r)
	}
	if r, _, _, _ := screen.GetContent(chartLeft-1, 6); r == '│' {
		t.Error("the collapsed chart still occupies plot rows")
	}
	c.chartCollapsed = false
	c.render()
	if r, _, _, _ := screen.GetContent(chartLeft-1, 6); r != '│' {
		t.Error("the chart axis did not return after expanding")
	}
}

func TestWorkspaceF3OpensTokenDetailsWithoutDismissingForm(t *testing.T) {
	first := &chat{}
	active := &chat{prompts: []sessionPrompt{{id: "pending"}}}
	w := &workspace{tabs: []*chat{first, active}, active: 1, split: true, overview: true}
	v := &workspaceView{workspace: w}
	f3 := tcell.NewEventKey(tcell.KeyF3, 0, 0)
	if err := v.HandleEvent(f3); err != nil {
		t.Fatal(err)
	}
	if w.overview || !w.split || w.active != 1 || !v.tokenDetails {
		t.Fatal("F3 should focus the current pane and open its Token details")
	}
	if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEscape, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if v.tokenDetails || len(active.prompts) != 1 || active.prompts[0].id != "pending" {
		t.Fatal("closing Token details should return to the waiting form")
	}
}

func TestWorkspaceMenuOpensTokenDetailsWithoutF3(t *testing.T) {
	w := &workspace{tabs: []*chat{{}}, split: true, overview: true}
	v := &workspaceView{workspace: w}
	for _, key := range []tcell.Key{tcell.KeyF1, tcell.KeyUp, tcell.KeyUp, tcell.KeyUp, tcell.KeyUp, tcell.KeyEnter} {
		if err := v.HandleEvent(tcell.NewEventKey(key, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if v.menu.kind != menuNone || !v.tokenDetails || !w.overview {
		t.Fatal("Token details should be reachable through the workspace menu without changing the layout")
	}
}

func TestWorkspaceMenuTogglesTokenChartInline(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 35)
	c := &chat{chartCollapsed: true}
	c.chart.record(core.CodexTokenSample{At: time.Now(), Input: 200})
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}}, screen: screen}
	for _, wantCollapsed := range []bool{false, true} {
		for _, key := range []tcell.Key{tcell.KeyF1, tcell.KeyUp, tcell.KeyUp, tcell.KeyUp, tcell.KeyUp, tcell.KeyEnter} {
			if err := v.HandleEvent(tcell.NewEventKey(key, 0, 0)); err != nil {
				t.Fatal(err)
			}
		}
		if v.menu.kind != menuNone || v.tokenDetails || c.chartCollapsed != wantCollapsed {
			t.Fatalf("chart should toggle inline, want collapsed=%t", wantCollapsed)
		}
	}
}

func TestWorkspaceF3DisplaysGraphWhenSplitPaneIsShort(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 35)
	c := &chat{project: "main", chartCollapsed: true}
	c.chart.record(core.CodexTokenSample{At: time.Now(), Input: 200, Output: 27})
	w := &workspace{tabs: []*chat{c, {}, {}, {}, {}, {}}, split: true, motionOff: true}
	v := &workspaceView{workspace: w, screen: screen}
	defer v.stopFrame()
	f3 := tcell.NewEventKey(tcell.KeyF3, 0, 0)
	if err := v.HandleEvent(f3); err != nil {
		t.Fatal(err)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := screen.GetContent(chartLeft-1, workspaceTop+6); !v.tokenDetails || r != '│' {
		t.Fatalf("F3 should show the full chart when the pane is too short, got axis %q", r)
	}
	if err := v.HandleEvent(f3); err != nil {
		t.Fatal(err)
	}
	if v.tokenDetails || !w.split || w.active != 0 || !c.chartCollapsed {
		t.Fatal("closing details should retain the original split and chart preference")
	}
	screen.SetSize(160, 70)
	if err := v.HandleEvent(f3); err != nil {
		t.Fatal(err)
	}
	if v.tokenDetails || c.chartCollapsed {
		t.Fatal("F3 should expand the chart inline when the split pane has room")
	}
}

func TestTokenChartFitsNarrowSplitPane(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(40, 16)
	c := chat{screen: screen}
	c.chart.record(core.CodexTokenSample{At: time.Now(), Input: 5_400_000, Output: 47_288})
	c.render()
	if r, _, _, _ := screen.GetContent(chartLeft-1, 6); r != '│' {
		t.Fatal("a 40-by-16 pane should fit an expanded chart")
	}
	c.chartCollapsed = true
	c.render()
	if r, _, _, _ := screen.GetContent(2, 3); r != '▸' {
		t.Fatal("F3 should collapse the chart in a narrow pane")
	}
	var row strings.Builder
	for x := range 40 {
		r, _, _, _ := screen.GetContent(x, 3)
		row.WriteRune(r)
	}
	if !strings.Contains(row.String(), "5.45M") {
		t.Fatalf("collapsed chart should show a compact total, got %q", row.String())
	}
}
