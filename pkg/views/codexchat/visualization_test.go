package codexchat

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

func clickWorkspace(t *testing.T, v *workspaceView, x, y int) {
	t.Helper()
	for _, buttons := range []tcell.ButtonMask{tcell.Button1, tcell.ButtonNone} {
		if err := v.HandleEvent(tcell.NewEventMouse(x, y, buttons, 0)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTranscriptBubblesAlignBySpeakerAndFitWideCharacters(t *testing.T) {
	const width = 32
	c := &chat{}
	own := item{Type: "userMessage"}
	own.Content = append(own.Content, struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{"text", strings.Repeat("你好", 10) + "\n第二行"})
	ownRows := c.transcriptRows(own, width)
	if ownRows[0].x <= 0 || ownRows[0].x+textwidth.StringWidth(ownRows[0].text) != width || len(ownRows) < 5 {
		t.Fatalf("user message should wrap in a bubble aligned to the right: %+v", ownRows)
	}
	for _, row := range ownRows[1 : len(ownRows)-1] {
		if row.bubble == nil || row.x+textwidth.StringWidth(row.text) > width-2 {
			t.Fatal("a wrapped user line should fit inside the bubble")
		}
	}
	otherRows := c.transcriptRows(item{Type: "agentMessage", Text: "Hello"}, width)
	if otherRows[0].x != 0 || otherRows[1].x != 2 || otherRows[1].text != "Hello" {
		t.Fatalf("agent messages should begin at the left: %+v", otherRows)
	}
}

func TestVisualizationRendersClickableTitle(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 28)
	path := filepath.Join(t.TempDir(), "missing preview.html")
	payload, err := json.Marshal(visualizationPage{Path: path, Title: "Preview title"})
	if err != nil {
		t.Fatal(err)
	}
	reply := "Here is the page:\n\uE200visualize\uE202" + string(payload) + "\uE201\nMore details."
	c := &chat{ready: true, items: []item{{Type: "agentMessage", Text: reply}}}
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{c}, motionOff: true}}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if !v.visualizationMouse || len(v.visualizations) != 1 {
		t.Fatalf("expected one clickable page, got %+v", v.visualizations)
	}
	link := v.visualizations[0]
	r, _, style, _ := screen.GetContent(link.x, link.y)
	_, _, attr := style.Decompose()
	if link.path != path || r != '\u2197' || attr&tcell.AttrUnderline == 0 {
		t.Fatalf("expected underlined link at the rendered position: %+v", link)
	}
	clickWorkspace(t, v, link.x, link.y)
	if !strings.Contains(v.message, filepath.Base(path)) {
		t.Fatalf("click should report file open failures, got %q", v.message)
	}
}

func TestVisualizationIgnoresUnsupportedAndRemoteTargets(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"preview.exe", "https://example.test/demo.html", "//remote/share/test.html", "https://example.test/photo.png"} {
		if got := visualizationPath(root, path); got != "" {
			t.Errorf("unexpected target for %q: %q", path, got)
		}
	}
	if got := visualizationPath(root, "test page.html"); got != filepath.Join(root, "test page.html") {
		t.Errorf("relative preview resolved to %q", got)
	}
}

func TestGeneratedImageAndMarkdownImageAreClickableWithToolsHidden(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 28)
	project := t.TempDir()
	path := filepath.Join(project, "generated image.png")
	c := &chat{ready: true, project: project, threadID: "test", itemIndex: make(map[string]int)}
	data, err := json.Marshal(map[string]any{
		"threadId": c.threadID,
		"item": map[string]string{
			"type": "imageGeneration", "id": "image", "status": "completed", "savedPath": path,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	c.receive(rpcMessage{Method: "item/completed", Params: data})
	c.saveItem(item{ID: "message", Type: "agentMessage", Text: "![](photo%20preview.webp)"})
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{c}, motionOff: true}}
	defer v.stopFrame()
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if len(v.visualizations) != 2 || v.visualizations[0].path != path ||
		v.visualizations[1].path != filepath.Join(project, "photo preview.webp") || !v.visualizationMouse {
		t.Fatalf("generated image and Markdown image should be clickable: %+v", v.visualizations)
	}
	link := v.visualizations[0]
	clickWorkspace(t, v, link.x, link.y)
	if !strings.Contains(v.message, filepath.Base(path)) {
		t.Fatalf("click should try to open the local image, got %q", v.message)
	}
}

func TestDeckPreviewLaunchLink(t *testing.T) {
	project := t.TempDir()
	path := filepath.Join(project, "build", "deck-preview-2.5.1.exe")
	c := &chat{project: project}
	rows := c.transcriptRows(item{Type: "agentMessage", Text: "[打开预览版](" + filepath.ToSlash(path) + ")"}, 100)
	found := false
	for _, row := range rows {
		if row.page == path && strings.Contains(row.text, filepath.Base(path)) {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing preview launch link: %+v", rows)
	}
	for _, bad := range []string{"build/other.exe", "../build/deck-preview-2.5.1.exe", "build/deck-preview-2.5.1.exe --flag"} {
		if visualizationPath(project, bad) != "" {
			t.Fatalf("unexpected launch link %q", bad)
		}
	}
}

func TestMarkdownPreviewIsClickableWithWindowsDrivePrefix(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 28)
	path := filepath.Join(t.TempDir(), "blank page.html")
	markdownPath := strings.ReplaceAll(filepath.ToSlash(path), " ", "%20")
	if filepath.VolumeName(path) != "" {
		markdownPath = "/" + markdownPath
	}
	reply := "[Open blank page](" + markdownPath + "). The page is white."
	c := &chat{ready: true, items: []item{{Type: "agentMessage", Text: reply}}}
	v := &workspaceView{screen: screen, workspace: &workspace{tabs: []*chat{c}, motionOff: true}}
	if err := v.Render(); err != nil {
		t.Fatal(err)
	}
	if len(v.visualizations) != 1 || v.visualizations[0].path != path || !v.visualizationMouse {
		t.Fatalf("expected the rendered Markdown link to point at %q, got %+v", path, v.visualizations)
	}
	link := v.visualizations[0]
	clickWorkspace(t, v, link.x+2, link.y)
	if !strings.Contains(v.message, filepath.Base(path)) {
		t.Fatalf("click should try the decoded target, got %q", v.message)
	}
}
