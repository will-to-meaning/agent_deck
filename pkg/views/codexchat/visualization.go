package codexchat

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

var visualizationMarkup = regexp.MustCompile("(?s)\\x{E200}visualize\\x{E202}(.*?)\\x{E201}|\\[([^\\]\\r\\n]+)\\]\\((<[^>\\r\\n]+>|[^)\\r\\n]+)\\)")

type visualizationPage struct {
	Path  string
	Title string
}

type transcriptRow struct {
	text  string
	style tcell.Style
	page  string
}

func visualizationPath(project, path string) string {
	if path == "" || strings.ContainsAny(path, "\x00\r\n") {
		return ""
	}
	// Markdown commonly prefixes a Windows drive path with a slash.
	if strings.HasPrefix(path, "/") && filepath.VolumeName(path[1:]) != "" && filepath.IsAbs(path[1:]) {
		path = path[1:]
	}
	// Accept local HTML files only, including pages outside the project folder.
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
	default:
		return ""
	}
	if !filepath.IsAbs(path) {
		if !filepath.IsAbs(project) || filepath.VolumeName(path) != "" {
			return ""
		}
		path = filepath.Join(project, path)
	}
	if strings.HasPrefix(filepath.ToSlash(path), "//") ||
		strings.Contains(strings.TrimPrefix(path, filepath.VolumeName(path)), ":") {
		return ""
	}
	return filepath.Clean(path)
}

func (c *chat) transcriptRows(entry item, width int) []transcriptRow {
	label, message, style := c.formatItem(entry, width)
	var rows []transcriptRow
	appendText := func(text string) {
		for _, line := range wrap(text, width) {
			rows = append(rows, transcriptRow{text: line, style: style})
		}
	}
	if entry.Type != "agentMessage" {
		appendText(label + message)
		return rows
	}
	var consumed int
	prefix := label
	for _, match := range visualizationMarkup.FindAllStringSubmatchIndex(message, -1) {
		var page visualizationPage
		if match[2] >= 0 {
			if json.Unmarshal([]byte(message[match[2]:match[3]]), &page) != nil {
				continue
			}
		} else {
			page.Title = message[match[4]:match[5]]
			page.Path = strings.TrimSpace(message[match[6]:match[7]])
			if inner, ok := strings.CutPrefix(page.Path, "<"); ok {
				page.Path = strings.TrimSuffix(inner, ">")
			}
			if decoded, err := url.PathUnescape(page.Path); err == nil {
				page.Path = decoded
			}
		}
		path := visualizationPath(c.project, page.Path)
		if path == "" {
			continue
		}
		before := strings.Trim(message[consumed:match[0]], "\r\n")
		if prefix != "" || before != "" {
			appendText(prefix + before)
		}
		title := strings.TrimSpace(cleanLine(page.Title))
		if title == "" {
			title = filepath.Base(path)
		}
		link := textwidth.Truncate("↗ "+title, width)
		rows = append(rows, transcriptRow{
			text: link, page: path,
			style: baseStyle.Foreground(inkColor(ink.Accent)).Underline(true),
		})
		consumed, prefix = match[1], ""
	}
	after := message[consumed:]
	if consumed != 0 {
		after = strings.TrimLeft(after, "\r\n")
	}
	if prefix != "" || after != "" {
		appendText(prefix + after)
	}
	return rows
}

type visualizationHit struct {
	x, y, width int
	path        string
}

func (v *workspaceView) updateVisualizationMouse() {
	enable := len(v.visualizations) > 0 && v.menu.kind == menuNone && !v.fanClosing()
	if enable == v.visualizationMouse {
		return
	}
	v.visualizationMouse = enable
	if enable {
		v.screen.EnableMouse(tcell.MouseButtonEvents)
	} else {
		v.screen.DisableMouse()
	}
}

func (v *workspaceView) clickVisualization(event *tcell.EventMouse) {
	if !v.visualizationMouse || v.menu.kind != menuNone || v.closingAll || v.paste != nil {
		return
	}
	if event.Buttons() != tcell.Button1 {
		return
	}
	x, y := event.Position()
	for _, link := range v.visualizations {
		if y != link.y || x < link.x || x >= link.x+link.width {
			continue
		}
		v.message = ""
		if err := openVisualization(link.path); err != nil {
			v.message = fmt.Sprintf(local("Cannot open page: %v", "无法打开页面：%v"), err)
		}
		return
	}
}

func openVisualization(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s", local("the page is not a regular file", "页面不是普通文件"))
	}
	return openLocalHTML(path)
}
