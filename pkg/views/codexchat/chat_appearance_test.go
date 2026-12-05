package codexchat

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
)

func TestChatBubbleWidthPercentages(t *testing.T) {
	for _, percent := range []int{50, 60, 70, 80, 90, 100} {
		if got := chatBubbleWidth(200, strconv.Itoa(percent)); got != 2*percent {
			t.Errorf("%d%% of 200 columns = %d, want %d", percent, got, 2*percent)
		}
	}
}

func TestChatAppearancePreviewsCancelsAndPersists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config := core.GetConfig()
	previous := config.GetDisplay().WorkspaceChat
	t.Cleanup(func() {
		if err := config.SetWorkspaceChat(previous); err != nil {
			t.Error(err)
		}
	})
	if err := config.SetWorkspaceChat(nil); err != nil {
		t.Fatal(err)
	}

	v := &workspaceView{workspace: &workspace{motionOff: true}}
	key := func(code tcell.Key) {
		t.Helper()
		if err := v.handleMenu(tcell.NewEventKey(code, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	v.openMenu(menuRoot, rootChatAppearance)
	key(tcell.KeyEnter)
	key(tcell.KeyEnter)
	key(tcell.KeyPgDn) // From the default, five choices down selects 90%.
	if v.menu.kind != menuChatChoice || v.displayedChatAppearance()["width"] != "90" ||
		config.GetDisplay().WorkspaceChat["width"] != "" {
		t.Fatal("moving to a width candidate should preview it without saving")
	}
	key(tcell.KeyEscape)
	if v.menu.kind != menuChatAppearance || v.displayedChatAppearance()["width"] != "" {
		t.Fatal("returning to Chat appearance should discard the preview")
	}
	key(tcell.KeyEnter)
	key(tcell.KeyPgDn)
	key(tcell.KeyEnter)
	reloaded, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if v.menu.kind != menuChatAppearance || v.displayedChatAppearance()["width"] != "90" ||
		reloaded.GetDisplay().WorkspaceChat["width"] != "90" {
		t.Fatal("confirming the candidate should persist it and return to Chat appearance")
	}
}

func TestWorkspaceLanguageMenuSavesAndAppliesLanguage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config, manager := core.GetConfig(), i18n.GetManager()
	initialConfig, initialLanguage := config.GetLanguage(), manager.GetCurrent()
	t.Cleanup(func() {
		manager.SetLanguage(initialLanguage)
		if err := config.SetLanguage(initialConfig); err != nil {
			t.Error(err)
		}
	})
	manager.SetLanguage(i18n.LanguageEnglish)
	v := &workspaceView{workspace: &workspace{motionOff: true}}
	v.openMenu(menuRoot, rootLanguage)
	for _, key := range []tcell.Key{tcell.KeyEnter, tcell.KeyPgDn, tcell.KeyEnter} {
		if err := v.handleMenu(tcell.NewEventKey(key, 0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if saved.GetLanguage() != "zh" || v.rootMenuRows()[rootLanguage].label != "语言" {
		t.Fatal("confirming Chinese should immediately translate the workspace and persist it")
	}
}

func TestChatColorChoicesDrawActualSwatches(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(80, 25)
	v := &workspaceView{workspace: &workspace{motionOff: true}, screen: screen}
	v.openMenu(menuChatChoice, 1)
	v.menu.chatSetting = 5 // My text color.
	_, rows := v.menuRows()
	levels := v.fanLayouts(80, 25, rows, 1, false)
	v.drawFan(v.fanArea(80, 25), levels[0], time.Second, false, false)
	for _, option := range levels[0].layout.Options {
		if option.Index == 1 {
			glyph, _, style, _ := screen.GetContent(option.X, option.Y)
			color, _, _ := style.Decompose()
			if glyph != '■' || color != inkColor(chatColors[1].color) {
				t.Fatal("the F1 color entry should draw the selected color in place")
			}
		}
	}
	layout := fitTabMenu("Color", rows, 1, transcriptPoint{4, 4}, 80, 25, 50)
	layout.draw(screen, 1)
	glyph, _, style, _ := screen.GetContent(layout.bounds.x+4, layout.bounds.y+4)
	color, _, _ := style.Decompose()
	if glyph != '■' || color != inkColor(chatColors[1].color) {
		t.Fatal("the right-click menu should draw the same color in its row")
	}
}

func TestChatAppearanceAppliesToTheActualMessageBubble(t *testing.T) {
	c := &chat{screen: &paneScreen{chatAppearance: map[string]string{
		"width": "60", "border": "hide", "time": "show", "clock": "12h",
		"agentText": "green", "agentBorder": "violet",
	}}}
	entry := item{Type: "agentMessage", Text: strings.Repeat("a", 55), at: time.Date(2026, 12, 3, 18, 12, 0, 0, time.Local)}
	rows := c.transcriptRows(entry, 60)
	if len(rows) != 3 || rows[0].bubble.width != 36 || !rows[0].bubble.noBorder || strings.ContainsRune(rows[0].text, '╭') {
		t.Fatalf("expected a 60%% borderless message without a timestamp row, got %+v", rows)
	}
	fg, _, _ := rows[1].style.Decompose()
	edge, _, _ := rows[0].bubble.edge.Decompose()
	if fg != chatColor("green", tcell.ColorDefault) || edge != chatColor("violet", tcell.ColorDefault) {
		t.Fatal("the selected Agent text and border colors should apply to the bubble's styles")
	}
}

func TestChatAppearanceEnterModeChangesOnlyComposerKeys(t *testing.T) {
	var output bytes.Buffer
	c := &chat{ready: true, threadID: "thread", requests: make(map[string]string),
		server: &appServer{writer: json.NewEncoder(&output)}}
	c.insertDraft('A')
	v := &workspaceView{workspace: &workspace{tabs: []*chat{c}, chatAppearance: map[string]string{"compose": "enter"}}}
	key := func(mod tcell.ModMask) {
		t.Helper()
		if err := v.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, mod)); err != nil {
			t.Fatal(err)
		}
	}
	key(tcell.ModShift)
	if string(c.draft) != "A\n" || output.Len() != 0 {
		t.Fatal("Shift+Enter should add a newline")
	}
	key(tcell.ModNone)
	if len(c.draft) != 0 || !strings.Contains(output.String(), `"text":"A\n"`) {
		t.Fatal("Enter should send the complete multiline draft")
	}
}

func TestTranscriptTimeLabelsSeparateMessageGroups(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const width, height = 80, 24
	screen.SetSize(width, height)
	now := time.Date(2026, 12, 3, 18, 42, 0, 0, time.Local)
	prefs := map[string]string{"clock": "12h"}
	pane := &paneScreen{Screen: screen, paneBounds: paneBounds{width: width, height: height}, chatAppearance: prefs}
	first := newUserMessage("first", "", "One")
	first.at = now
	c := &chat{screen: pane, items: []item{
		first,
		{Type: "agentMessage", Text: "Two", at: now.Add(2 * time.Minute)},
		{Type: "commandExecution", at: now.Add(6 * time.Minute)},
		{Type: "agentMessage", Text: "Three", at: now.Add(7 * time.Minute)},
	}}
	c.renderTranscript(0, height, width)
	center := func(y int) string {
		var out strings.Builder
		x := (width - len("6:42 PM")) / 2
		for i := range len("6:42 PM") {
			r, _, _, _ := screen.GetContent(x+i, y)
			out.WriteRune(r)
		}
		return out.String()
	}
	if center(0) != "6:42 PM" || center(7) != "6:49 PM" || center(4) == "6:44 PM" {
		t.Fatal("show the first time and the first message after a five-minute gap above their bubbles")
	}
	rows := c.transcriptRows(first, width-4)
	if !strings.HasSuffix(rows[len(rows)-1].text, " 6:42 PM ╯") {
		t.Fatal("the bubble should have its own time in the bottom-right corner")
	}
	screen.Clear()
	prefs["time"] = "hide"
	c.renderTranscript(0, height, width)
	rows = c.transcriptRows(first, width-4)
	if center(0) != "6:42 PM" || center(7) != "6:49 PM" || strings.Contains(rows[len(rows)-1].text, "PM") {
		t.Fatal("hiding bubble time should preserve both separators")
	}
	screen.Clear()
	prefs["time"] = "show" // Explicit value saved by an older build.
	prefs["border"] = "hide"
	c.renderTranscript(0, height, width)
	rows = c.transcriptRows(first, width-4)
	if center(0) != "6:42 PM" || center(5) != "6:49 PM" || len(rows) != 2 {
		t.Fatal("hiding the border should remove the bubble time and keep both separators")
	}
}
