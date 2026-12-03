package codexchat

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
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
	leftAxis := chartLeft - 1
	digit, _, totalAxis, _ := screen.GetContent(leftAxis-1, 7)
	if fg, _, _ := totalAxis.Decompose(); digit != '5' || fg != totalColor {
		t.Error("the cumulative value should be right aligned and match the line color")
	}
	totalLabel := local("Total", "累计")
	if glyph, _, _, _ := screen.GetContent(leftAxis-textwidth.StringWidth(totalLabel), 6); glyph != []rune(totalLabel)[0] {
		t.Error("the cumulative axis title should be right aligned")
	}
	rightAxis := 90 - chartRightInset
	glyph, _, barAxis, _ := screen.GetContent(rightAxis, 7)
	if fg, _, _ := barAxis.Decompose(); glyph != '│' || fg != inputColor {
		t.Error("the bar axis should sit on the right and match the input color")
	}
	if glyph, _, _, _ := screen.GetContent(rightAxis+1, 7); glyph != '1' {
		t.Error("the bar scale values should appear to the right of its axis")
	}
	axisY := 7
	for ; axisY < 30; axisY++ {
		if glyph, _, _, _ := screen.GetContent(leftAxis, axisY); glyph == '┕' {
			break
		}
	}
	leftZero, _, _, _ := screen.GetContent(leftAxis-1, axisY)
	rightZero, _, _, _ := screen.GetContent(rightAxis+1, axisY)
	if leftZero != '0' || rightZero != '0' {
		t.Error("both zero labels should sit next to their axes")
	}
	c.chartCollapsed = true
	c.render()
	checkSummaryRow := func() {
		t.Helper()
		separator, _, _, _ := screen.GetContent(45, 3)
		out, _, style, _ := screen.GetContent(47, 3)
		if fg, _, _ := style.Decompose(); separator != '│' || fg != outputColor || out != []rune(local("OUT", "输出"))[0] {
			t.Error("the token summary should stay on the heading row")
		}
	}
	checkSummaryRow()
	if r, _, _, _ := screen.GetContent(2, 3); r != '▸' {
		t.Fatalf("expected collapsed token row, got %q", r)
	}
	if r, _, _, _ := screen.GetContent(chartLeft-1, 7); r == '│' {
		t.Error("the collapsed chart still occupies plot rows")
	}
	c.chartCollapsed = false
	c.render()
	checkSummaryRow()
	if r, _, _, _ := screen.GetContent(chartLeft-1, 7); r != '│' {
		t.Error("the chart axis did not return after expanding")
	}
}

func TestTokenTimeAxisColorsDatesAndFitsLabels(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 4)
	c := chat{screen: screen}
	start := time.Date(2026, time.December, 3, 23, 30, 0, 0, time.Local)
	end := start.Add(90 * time.Minute)
	buckets := []tokenBucket{{input: 10}, {}, {output: 20}, {}}
	labels := func(y, width int) string {
		var line strings.Builder
		for x := range width {
			r, _, _, _ := screen.GetContent(chartLeft+x, y)
			line.WriteRune(r)
		}
		return line.String()
	}
	c.drawTokenTimeAxis(0, 96, buckets, start, end, 30*time.Minute)
	_, _, before, _ := screen.GetContent(chartLeft+23, 0)
	mark, _, after, _ := screen.GetContent(chartLeft+24, 0)
	if mark != '┯' || before == after {
		t.Fatal("local midnight should separate two date colors")
	}
	wide := labels(1, 96)
	if !strings.HasPrefix(wide, "23:30") || !strings.HasSuffix(wide, "01:00") ||
		strings.Count(wide, "/") != 1 || wide[22:27] != "12/04" || !strings.Contains(wide, " 00:30 ") {
		t.Fatalf("expected endpoint times, a date under midnight, and bar time, got %q", wide)
	}
	c.drawTokenTimeAxis(2, 16, buckets, start, end, 30*time.Minute)
	if narrow := labels(3, 16); narrow != "23:30 12/04     " {
		t.Fatalf("expected narrow time axis to keep the start time and midnight date, got %q", narrow)
	}
	screen.Clear()
	start = time.Date(2026, time.December, 2, 6, 0, 0, 0, time.Local)
	c.drawTokenTimeAxis(0, 22, make([]tokenBucket, 7), start, start.Add(41*time.Hour), 6*time.Hour)
	if narrow := labels(1, 22); narrow != "06:00   12/03    23:00" {
		t.Fatalf("expected endpoint times with the midnight date between them, got %q", narrow)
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

func TestPaneTokenDotsGrowInOppositeDirections(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(60, 20)
	now := time.Now()
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: 60, height: 20}, transcriptFrameAt: now}
	c := &chat{screen: pane}
	initial := core.CodexTokenSample{Input: 8, Output: 1}
	c.drawTokenDots(4, 60, initial)
	glyph, _, style, _ := screen.GetContent(29, 4)
	fg, _, _ := style.Decompose()
	if glyph != '⣿' || fg != inputColor {
		t.Fatal("input should start immediately to the left of center in its own color")
	}
	glyph, _, style, _ = screen.GetContent(31, 4)
	fg, _, _ = style.Decompose()
	if glyph != '⠁' || fg != outputColor {
		t.Fatal("output should start immediately to the right of center in its own color")
	}
	updated := core.CodexTokenSample{Input: 10, Output: 2}
	c.drawTokenDots(4, 60, updated)
	if c.tokenDots.input.settled != 8 || c.tokenDots.input.target != 10 || !pane.tokenDotsAnimating {
		t.Fatal("extra points should remain in flight before changing the bar")
	}
	left, _, _, _ := screen.GetContent(1, 4)
	right, _, _, _ := screen.GetContent(58, 4)
	if left != '⠂' || right == '⠂' {
		t.Fatal("only the first input point should start flying")
	}
	screen.Clear()
	pane.transcriptFrameAt = now.Add(tokenDotFlight / 2)
	c.drawTokenDots(4, 60, updated)
	left, _, _, _ = screen.GetContent(15, 4)
	right, _, _, _ = screen.GetContent(44, 4)
	if left != '⠂' || right == '⠂' {
		t.Fatal("the input point should move inward while output waits")
	}
	screen.Clear()
	pane.transcriptFrameAt = now.Add(3 * tokenDotFlight)
	c.drawTokenDots(4, 60, updated)
	right, _, _, _ = screen.GetContent(58, 4)
	if c.tokenDots.input.settled != 9 || c.tokenDots.output.settled != 1 || right != '⠂' {
		t.Fatal("even after a delayed frame, only the input point should land and the output point should start")
	}
	screen.Clear()
	pane.transcriptFrameAt = pane.transcriptFrameAt.Add(tokenDotFlight)
	c.drawTokenDots(4, 60, updated)
	left, _, _, _ = screen.GetContent(1, 4)
	if c.tokenDots.input.settled != 9 || c.tokenDots.output.settled != 2 || left != '⠂' {
		t.Fatal("once output lands, the next input point should start")
	}
	screen.Clear()
	pane.transcriptFrameAt = pane.transcriptFrameAt.Add(tokenDotFlight)
	c.drawTokenDots(4, 60, updated)
	if glyph, _, _, _ := screen.GetContent(28, 4); glyph != '⠘' || pane.tokenDotsAnimating {
		t.Fatal("the two added input dots should fill the next cell from its right edge")
	}
}

func TestPaneTokenDotsQueueNewPointsAtUpdatedScale(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(60, 20)
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: 60, height: 20}, transcriptFrameAt: time.Now()}
	c := &chat{screen: pane}
	c.drawTokenDots(4, 60, core.CodexTokenSample{Input: 216})
	c.drawTokenDots(4, 60, core.CodexTokenSample{Input: 220})
	if m := c.tokenDots; m.unit != 2 || m.input.settled != 108 || m.input.target != 110 || !m.flight.addsDot {
		t.Fatalf("the new scale should redraw existing usage and queue only the increase, got %+v", m)
	}
}

func TestPaneTokenDotsShowActivityBelowOnePoint(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width = 60
	screen.SetSize(width, 20)
	now := time.Now()
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: width, height: 20}, transcriptFrameAt: now}
	c := &chat{screen: pane}
	initial := core.CodexTokenSample{Input: 5_001, Output: 2_501}
	c.drawTokenDots(4, width, initial)
	oldInput, oldOutput := c.tokenDots.input.settled, c.tokenDots.output.settled
	updated := core.CodexTokenSample{Input: 5_002, Output: 2_502}
	c.drawTokenDots(4, width, updated)
	if c.tokenDots.input.settled != oldInput || c.tokenDots.output.settled != oldOutput ||
		c.tokenDots.flight.direction != -1 || c.tokenDots.flight.addsDot || !c.tokenDots.output.pulse || !pane.tokenDotsAnimating {
		t.Fatal("both sides should queue activity without incrementing their bars")
	}
	pane.transcriptFrameAt = now.Add(tokenDotFlight)
	c.drawTokenDots(4, width, updated)
	if !pane.tokenDotsAnimating || c.tokenDots.flight.direction != 1 || c.tokenDots.flight.addsDot {
		t.Fatal("the output pulse should begin when the input pulse ends")
	}
	pane.transcriptFrameAt = now.Add(2 * tokenDotFlight)
	c.drawTokenDots(4, width, updated)
	if pane.tokenDotsAnimating || c.tokenDots.input.settled != oldInput || c.tokenDots.output.settled != oldOutput {
		t.Fatal("activity should finish without adding phantom points or replaying on redraw")
	}

	c.drawTokenTotals(3, width, "▸ TOKENS [F3]", updated)
	var center strings.Builder
	for x := width/2 - 3; x <= width/2+4; x++ {
		r, _, _, _ := screen.GetContent(x, 3)
		center.WriteRune(r)
	}
	if center.String() != "IN │ OUT" {
		t.Fatalf("the labels should face one another on the center line, got %q", center.String())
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

func TestF3TokenDividerReversesAtCurrentRow(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(90, 35)
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: 90, height: 30}}
	c := &chat{screen: pane, chartCollapsed: true}
	c.chart.record(core.CodexTokenSample{At: time.Now(), Input: 100})
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{c}}}
	divider := func(now time.Time) int {
		t.Helper()
		screen.Clear()
		pane.transcriptFrameAt = now
		c.render()
		for y := 3; y < 28; y++ {
			if glyph, _, _, _ := screen.GetContent(2, y); glyph == '─' {
				return y
			}
		}
		t.Fatal("missing transcript divider")
		return 0
	}
	f3 := func() {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyF3, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	closed := divider(time.Now())
	f3()
	start := c.chartSweep.started
	middle := divider(start.Add(tokenChartSweepDuration / 2))
	if middle <= closed {
		t.Fatal("the divider should move down during opening")
	}
	if glyph, _, _, _ := screen.GetContent(chartLeft-1, middle+1); glyph == '│' {
		t.Fatal("graph rows below the moving divider should still be hidden")
	}
	c.chartSweep.started = time.Now().Add(-tokenChartSweepDuration / 2)
	f3()
	reversed := c.chartSweep.started
	if divider(reversed) != middle || divider(reversed.Add(tokenChartSweepDuration)) != closed {
		t.Fatal("reversing should keep the divider in place and return it to the original row")
	}
	f3()
	start = c.chartSweep.started
	if divider(start.Add(tokenChartSweepDuration)) <= middle || !c.chartSweep.started.IsZero() {
		t.Fatal("opening should finish at full height after half a second")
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
