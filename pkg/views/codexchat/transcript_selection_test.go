package codexchat

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestWorkspaceSelectsPartialTextWithoutBubbleBorders(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(40, 28)
	c := &chat{items: []item{{Type: "agentMessage", Text: "甲乙1234567890123456789012345678901234567890\n丁戊"}}}
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{c}, motionOff: true}}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if len(v.selectionRows) != 5 || !v.visualizationMouse {
		t.Fatal("the transcript should support mouse selection even without links")
	}
	first, last := v.selectionRows[1], v.selectionRows[3]
	for _, event := range []*tcell.EventMouse{
		tcell.NewEventMouse(last.x, last.y, tcell.Button1, 0),
		tcell.NewEventMouse(first.x+3, first.y, tcell.Button1, 0),
		tcell.NewEventMouse(first.x+3, first.y, tcell.ButtonNone, 0),
	} {
		if err := v.HandleEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	const want = "乙1234567890123456789012345678901234567890\n丁"
	if got := v.visitTranscriptSelection(nil); got != want {
		t.Fatalf("selected text = %q, want %q", got, want)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	_, _, style, _ := screen.GetContent(first.x+2, first.y)
	if _, _, attrs := style.Decompose(); attrs&tcell.AttrReverse == 0 {
		t.Fatal("the selected wide character should be highlighted")
	}
	menu := v.selection.menu()
	b := menu.bounds
	if menu.items[0].label != local("Copy", "复制") || b.x < first.bounds.x || b.x+b.width > first.bounds.x+first.bounds.width {
		t.Fatalf("copy menu should open inside the pane, got %+v", menu)
	}
	if r, _, style, _ := screen.GetContent(b.x, b.y); r != '┌' {
		t.Fatalf("expected a visible square copy menu, got %q", r)
	} else if fg, _, _ := style.Decompose(); fg != inkColor(readyBlue) {
		t.Fatal("the context menu frame should be blue")
	}
	copyToDraft := menu.items[2]
	if menu.actionAt(copyToDraft.x, copyToDraft.y) != transcriptCopyToDraft || v.selection.text != want {
		t.Fatal("copy and paste must be available for the original partial selection")
	}
	x, y := menu.items[0].x, b.y+1
	_, _, labelStyle, _ := screen.GetContent(x, y)
	_, bg, _ := labelStyle.Decompose()
	if bg != inkColor(ink.Background) {
		t.Fatal("the copy label should use the regular background without a highlight block")
	}
	v.handleTranscriptMouse(tcell.NewEventMouse(x, y, tcell.Button1, 0))
	if v.handleTranscriptMouse(tcell.NewEventMouse(x, b.y-1, tcell.ButtonNone, 0)) != transcriptNoAction {
		t.Fatal("releasing outside the menu should not copy")
	}
	v.handleTranscriptMouse(tcell.NewEventMouse(x, y, tcell.Button1, 0))
	if v.handleTranscriptMouse(tcell.NewEventMouse(x, y, tcell.ButtonNone, 0)) != transcriptCopy || v.selection.text != want {
		t.Fatal("clicking Copy should act on the original selected text")
	}
}

func TestRightClickDraftOffersEditingActions(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 26)
	active := &chat{draft: []rune("first\nlast"), cursor: 6}
	inactive := &chat{draft: []rune("other")}
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{active, inactive}, split: true, motionOff: true}}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	b := v.paneHits[0].draft
	x, y := b.x+b.width-1, b.y+b.height-1
	for _, buttons := range []tcell.ButtonMask{tcell.ButtonSecondary, tcell.ButtonNone} {
		if err := v.HandleEvent(tcell.NewEventMouse(x, y, buttons, 0)); err != nil {
			t.Fatal(err)
		}
	}
	menu := v.selection.menu()
	if v.tabMenu != nil || len(menu.items) != 4 || v.selection.text != "first\nlast" {
		t.Fatalf("expected the whole draft and four editing actions, got %+v", menu)
	}
	for i, want := range []transcriptAction{transcriptCopy, transcriptPaste, transcriptCut, transcriptClear} {
		if item := menu.items[i]; menu.actionAt(item.x, item.y) != want {
			t.Fatalf("action %d should be available, got %+v", want, item)
		}
	}
	if menu.bounds.height != 9 || !strings.HasPrefix(menu.borderRows()[6], "├") {
		t.Fatalf("right-clicking blank input padding should open the draft menu, got %+v", menu)
	}
	paste := menu.items[1]
	v.handleTranscriptMouse(tcell.NewEventMouse(paste.x, paste.y, tcell.ButtonPrimary, 0))
	if action := v.handleTranscriptMouse(tcell.NewEventMouse(paste.x, paste.y, tcell.ButtonNone, 0)); action != transcriptPaste {
		t.Fatal("clicking the Paste row should dispatch the paste action")
	}
	// Simulate the terminal's reply without modifying the system clipboard.
	pasteTarget := v.pasteDestination()
	pasteTarget.edit = v.selection.pasteEdit
	v.clipboardPaste = pasteTarget
	v.clipboardDeadline = time.Now().Add(time.Second)
	if err := v.HandleEvent(tcell.NewEventClipboard([]byte("粘贴\r\n"))); err != nil {
		t.Fatal(err)
	}
	if string(active.draft) != "first\n粘贴\nlast" || active.cursor != 9 || string(inactive.draft) != "other" {
		t.Fatalf("paste should insert at the cursor and preserve both sides, got %q at %d", string(active.draft), active.cursor)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	b = v.paneHits[0].draft
	for _, buttons := range []tcell.ButtonMask{tcell.ButtonSecondary, tcell.ButtonNone} {
		if err := v.HandleEvent(tcell.NewEventMouse(b.x, b.y, buttons, 0)); err != nil {
			t.Fatal(err)
		}
	}
	clear := v.selection.menu().items[3]
	clickWorkspace(t, v, clear.x, clear.y)
	if len(active.draft) != 0 || active.cursor != 0 || string(inactive.draft) != "other" {
		t.Fatal("clear should empty only the active draft and reset its cursor")
	}
}

func TestDraftDragCopiesOnlyTheSelectedSourceText(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(80, 26)
	const draft = "a汉\t字\nsecond line"
	c := &chat{draft: []rune(draft)}
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{c}, motionOff: true}}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	rows := v.paneHits[0].draftRows
	first, second := rows[0], rows[1]
	for _, event := range []*tcell.EventMouse{
		tcell.NewEventMouse(second.x+2, second.y, tcell.ButtonPrimary, 0),
		tcell.NewEventMouse(first.x+2, first.y, tcell.ButtonPrimary, 0),
		tcell.NewEventMouse(first.x+2, first.y, tcell.ButtonNone, 0),
	} {
		if err := v.HandleEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	const selected = "汉\t字\nsec"
	if v.selection.text != selected || v.selection.menu().bounds.width != 0 {
		t.Fatalf("expected a selection spanning the tab and newline, got %q", v.selection.text)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	glyph, _, style, _ := screen.GetContent(first.x+1, first.y)
	if _, _, attrs := style.Decompose(); glyph != '汉' || attrs&tcell.AttrReverse == 0 {
		t.Fatal("the selected wide glyph should be highlighted")
	}
	b := v.paneHits[0].draft
	if err := v.HandleEvent(tcell.NewEventMouse(b.x+b.width-1, second.y, tcell.ButtonSecondary, 0)); err != nil {
		t.Fatal(err)
	}
	menu := v.selection.menu()
	if menu.items[0].action != transcriptCopy || !menu.items[0].enabled || v.selection.text != selected || string(c.draft) != draft {
		t.Fatalf("the draft menu's Copy should use the selection and leave the draft intact, got %q", v.selection.text)
	}

	edit := v.selection.pasteEdit
	paste := &draftPaste{target: c, edit: edit}
	paste.insert("")
	if string(c.draft) != draft {
		t.Fatal("an empty clipboard must preserve the selected text")
	}
	paste.insert("新")
	if got := string(c.draft); got != "a新ond line" || c.cursor != 2 {
		t.Fatalf("paste should replace just the selected range, got %q at %d", got, c.cursor)
	}
	paste.insert("stale")
	if got := string(c.draft); got != "a新ond line" {
		t.Fatalf("a delayed paste must preserve a newer draft, got %q", got)
	}
}

func TestRightClickBubblePaddingAttachesMessageIDWithoutChangingDraft(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(112, 30)
	left := &chat{draft: []rune("current tab")}
	const body = "First paragraph\n\nSecond line\ncontinued"
	right := &chat{threadID: "right-session", draft: []rune("why?"), items: []item{{ID: "reply-42", Type: "agentMessage", Text: body}}}
	w := &workspace{tabs: []*chat{left, right}, active: 1, split: true}
	v := &workspaceView{screen: screen, workspace: w}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	for _, row := range v.selectionRows {
		if row.pane == right && row.text == "" {
			if err := v.HandleEvent(tcell.NewEventMouse(row.hitX+1, row.y, tcell.ButtonSecondary, 0)); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	menu := v.selection.menu()
	if v.selection.text != body || menu.bounds.width == 0 || len(menu.items) != 3 ||
		menu.actionAt(menu.items[2].x, menu.items[2].y) != transcriptCopyToDraft || menu.items[0].y+2 != menu.items[1].y ||
		menu.actionAt(menu.items[0].x, menu.items[0].y+1) != transcriptNoAction {
		t.Fatalf("right click should use the full message and stack menu items, got %q", v.selection.text)
	}
	f := v.transcriptFlight
	if !f.active(f.started) || !f.assembling || len(f.parts) != 9 || f.duration != time.Second {
		t.Fatal("opening the menu should assemble its text and frame")
	}
	width, height := screen.Size()
	origin := f.parts[0].position(0)
	var arrival time.Duration
	spirals := make(map[float64]bool)
	var paired, overshoots int
	for _, part := range f.parts {
		if part.position(0) != origin || (origin.x >= 0 && origin.x < width) || (origin.y >= 0 && origin.y < height) {
			t.Fatalf("menu parts should start at the same offscreen corner, got %+v", part.position(0))
		}
		if part.overshoot {
			overshoots++
		}
		spirals[part.spiral] = true
		nextArrival := part.delay + part.duration
		if nextArrival-arrival <= 14*time.Millisecond {
			paired++
		}
		if nextArrival < arrival || part.position(1) != part.target {
			t.Fatal("menu parts should settle at their destinations in arrival order")
		}
		arrival = nextArrival
	}
	if len(spirals) != len(f.parts) || overshoots < 2 || overshoots > 3 || paired != 1 {
		t.Fatal("menu parts should follow distinct spiral paths, with a close pair and some overshoots")
	}
	if top := f.parts[0]; !strings.HasPrefix(top.lines[0], "┌") || top.position(1) != (transcriptPoint{menu.bounds.x, menu.bounds.y}) {
		t.Fatal("the menu border should assemble at its final position")
	}
	v.renderTranscriptFlight(f.started.Add(transcriptMenuDuration))
	if len(v.transcriptFlight.parts) != 0 {
		t.Fatal("the fragments should disappear after the flight")
	}
	clickWorkspace(t, v, menu.items[1].x, menu.items[1].y)
	if got := string(right.draft); got != "why?" || string(left.draft) != "current tab" || w.active != 1 || v.selection.text != "" {
		t.Fatalf("follow-up should preserve the destination draft text, got %q", got)
	}
	if refs := right.draftReferences; len(refs) != 1 || refs[0].MessageID != "reply-42" || refs[0].SessionID != "right-session" || refs[0].Body != body {
		t.Fatalf("expected a structured reference to the clicked message, got %+v", refs)
	}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if len(v.referenceCloseHits) != 1 {
		t.Fatal("attached references should have a clickable dismiss control")
	}
	closeRef := v.referenceCloseHits[0]
	clickWorkspace(t, v, closeRef.x, closeRef.y)
	if len(right.draftReferences) != 0 || string(right.draft) != "why?" {
		t.Fatal("clicking the reference close control should preserve the question")
	}
}

func TestTranscriptMenuBorderCoversOverlappingWideGlyphs(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(40, 20)
	v := &workspaceView{
		screen: screen, workspace: &workspace{},
		selection: transcriptSelection{
			text: "selected", bounds: paneBounds{width: 40, height: 20}, menuAt: transcriptPoint{5, 4},
		},
	}
	menu := v.selection.menu()
	x, y := menu.bounds.x, menu.bounds.y
	now := time.Now()
	v.transcriptFlight = transcriptFlight{started: now, assembling: true, menuBounds: menu.bounds}
	v.transcriptFlight.add(transcriptParticle{
		lines: []string{menu.borderRows()[0]}, target: transcriptPoint{x, y},
		color: readyBlue, duration: 10 * time.Millisecond, border: true,
	})
	v.transcriptFlight.add(transcriptParticle{
		lines: []string{"字"}, origin: transcriptPoint{x - 1, y}, target: transcriptPoint{x - 1, y},
		color: ink.Text, duration: time.Second,
	})
	screen.SetContent(x+1, y+1, '字', nil, baseStyle)
	v.renderTranscriptFlight(now.Add(time.Second / 2))
	screen.Show()
	cells, width, _ := screen.GetContents()
	if got := string(cells[y*width+x].Runes); got != "┌" {
		t.Fatalf("settled border corner must win over a moving wide glyph, got %q", got)
	}
	if got := string(cells[(y+1)*width+x+1].Runes); got != " " {
		t.Fatalf("menu background should conceal underlying words, got %q", got)
	}

	screen.SetContent(x-1, y, '字', nil, baseStyle)
	v.renderTranscriptMenu(now.Add(time.Second))
	screen.Show()
	cells, width, _ = screen.GetContents()
	if got := string(cells[y*width+x].Runes); got != "┌" {
		t.Fatalf("the final border should cover a wide background glyph crossing its edge, got %q", got)
	}
}

func TestCopyFlightUsesSelectedGlyphsAtTheirOriginalPositions(t *testing.T) {
	c := &chat{}
	v := &workspaceView{
		workspace:     &workspace{tabs: []*chat{c}},
		selectionRows: []selectionRow{{pane: c, x: 4, y: 5, text: "甲乙ab"}},
		selection: transcriptSelection{
			pane: c, bounds: paneBounds{width: 40, height: 20}, dragged: true,
			start: transcriptPoint{6, 5}, end: transcriptPoint{8, 5},
		},
	}
	click := transcriptPoint{12, 10}
	v.selection.glyphs = v.transcriptCopyGlyphs()
	flight := v.newTranscriptCopyFlight(click)
	if len(flight.parts) != 2 || flight.parts[0].lines[0] != "乙" || flight.parts[0].position(0) != (transcriptPoint{6, 5}) ||
		flight.parts[1].lines[0] != "a" || flight.parts[1].position(0) != (transcriptPoint{8, 5}) {
		t.Fatalf("copy flight should start with the original selected glyph positions, got %+v", flight.parts)
	}
	for _, part := range flight.parts {
		if part.position(1) != click {
			t.Fatal("copied glyphs should converge at the mouse click")
		}
	}
	v.workspace.motionOff = true
	if got := v.newTranscriptCopyFlight(click); len(got.parts) != 0 {
		t.Fatal("reduced motion should disable the flight")
	}
}

func TestDragOnPreviewDoesNotOpenIt(t *testing.T) {
	c := &chat{}
	v := &workspaceView{
		visualizationMouse: true,
		selectionRows:      []selectionRow{{pane: c, x: 3, y: 5, text: "↗ example"}},
		visualizations:     []visualizationHit{{x: 3, y: 5, width: 9, path: "missing.html"}},
	}
	v.handleTranscriptMouse(tcell.NewEventMouse(5, 5, tcell.Button1, 0))
	v.handleTranscriptMouse(tcell.NewEventMouse(8, 5, tcell.Button1, 0))
	v.handleTranscriptMouse(tcell.NewEventMouse(8, 5, tcell.ButtonNone, 0))
	if got := v.visitTranscriptSelection(nil); got != "exam" ||
		v.message != local("Ctrl+C Copy selected text · Esc Clear selection", "Ctrl+C 复制所选文字 · Esc 取消选择") {
		t.Fatalf("drag should select text instead of opening the preview, got %q (%q)", got, v.message)
	}
}
