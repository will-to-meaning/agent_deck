package codexchat

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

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
	if err := v.HandleEvent(tcell.NewEventMouse(link.x, link.y, tcell.Button1, 0)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(v.message, filepath.Base(path)) {
		t.Fatalf("click should report file open failures, got %q", v.message)
	}
}

func TestVisualizationIgnoresNonHTMLTargets(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"preview.exe", "https://example.test/demo.html", "//remote/share/test.html"} {
		if got := visualizationPath(root, path); got != "" {
			t.Errorf("unexpected target for %q: %q", path, got)
		}
	}
	if got := visualizationPath(root, "test page.html"); got != filepath.Join(root, "test page.html") {
		t.Errorf("relative preview resolved to %q", got)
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
	if err := v.HandleEvent(tcell.NewEventMouse(link.x+2, link.y, tcell.Button1, 0)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(v.message, filepath.Base(path)) {
		t.Fatalf("click should try the decoded target, got %q", v.message)
	}
}
