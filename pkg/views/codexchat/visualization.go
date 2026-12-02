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

var visualizationMarkup = regexp.MustCompile("(?s)\\x{E200}visualize\\x{E202}(.*?)\\x{E201}|!?\\[([^\\]\\r\\n]*)\\]\\((<[^>\\r\\n]+>|[^)\\r\\n]+)\\)")

type visualizationPage struct {
	Path  string
	Title string
}

type transcriptRow struct {
	x            int
	text         string
	style        tcell.Style
	page         string
	bubble       *transcriptBubble
	border       bool
	continuation bool
}

type transcriptMessage struct {
	key, id, text string
}

func newTranscriptMessage(entry item, rows []transcriptRow) *transcriptMessage {
	var body strings.Builder
	first := true
	for _, row := range rows {
		if row.border {
			continue
		}
		if !first && !row.continuation {
			body.WriteByte('\n')
		}
		first = false
		body.WriteString(row.text)
	}
	id := entry.MessageID
	if id == "" {
		id = entry.ID
	}
	return &transcriptMessage{key: entry.ID, id: id, text: body.String()}
}

type transcriptBubble struct {
	x, width   int
	edge, fill tcell.Style
}

func visualizationPath(project, path string) string {
	if path == "" || strings.ContainsAny(path, "\x00\r\n") {
		return ""
	}
	// Markdown commonly prefixes a Windows drive path with a slash.
	if strings.HasPrefix(path, "/") && filepath.VolumeName(path[1:]) != "" && filepath.IsAbs(path[1:]) {
		path = path[1:]
	}
	// Limit previews to local HTML and common image files.
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
	default:
		if !isPreviewImage(path) {
			return ""
		}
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

func isPreviewImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	default:
		return false
	}
}

func previewLink(path, title string, width int) transcriptRow {
	title = strings.TrimSpace(cleanLine(title))
	if title == "" {
		title = filepath.Base(path)
	}
	if isPreviewImage(path) {
		title = local("Open image", "打开图片") + " · " + title
	}
	return transcriptRow{
		text: textwidth.Truncate("↗ "+title, width), page: path,
		style: baseStyle.Foreground(inkColor(ink.Accent)).Underline(true),
	}
}

func (c *chat) transcriptRows(entry item, width int) []transcriptRow {
	label, message, style := c.formatItem(entry, width)
	if entry.isToolCall() || width < 12 {
		if !entry.isToolCall() {
			label += " "
		}
		var rows []transcriptRow
		wrapRows(label+message, max(width, 1), func(line string, continuation bool) {
			rows = append(rows, transcriptRow{text: line, style: style, continuation: continuation})
		})
		return rows
	}
	own := entry.Type == "userMessage"
	bubbleWidth := width - 2
	if own {
		bubbleWidth = max(12, width*4/5)
	}
	bodyWidth := bubbleWidth - 4
	finish := func(rows []transcriptRow) []transcriptRow {
		name := " " + textwidth.Truncate(label, bubbleWidth-4) + " "
		contentWidth := textwidth.StringWidth(name) + 2
		for _, row := range rows {
			contentWidth = max(contentWidth, textwidth.StringWidth(row.text)+4)
		}
		bubble := &transcriptBubble{
			width: contentWidth,
			edge:  baseStyle.Foreground(inkColor(ink.Accent)),
			fill:  baseStyle.Background(inkColor(ink.Surface)),
		}
		rail := strings.Repeat("─", contentWidth-2-textwidth.StringWidth(name))
		top := name + rail
		if own {
			bubble.x = width - contentWidth
			bubble.edge = baseStyle.Foreground(inkColor(ink.Secondary))
			top = rail + name
		}
		bordered := make([]transcriptRow, 0, len(rows)+2)
		bordered = append(bordered, transcriptRow{x: bubble.x, text: "╭" + top + "╮", style: bubble.edge, bubble: bubble, border: true})
		for _, row := range rows {
			row.x, row.bubble = bubble.x+2, bubble
			row.style = row.style.Background(inkColor(ink.Surface))
			bordered = append(bordered, row)
		}
		bottom := "╰" + strings.Repeat("─", contentWidth-2) + "╯"
		return append(bordered, transcriptRow{x: bubble.x, text: bottom, style: bubble.edge, bubble: bubble, border: true})
	}
	var rows []transcriptRow
	appendText := func(text string) {
		wrapRows(text, bodyWidth, func(line string, continuation bool) {
			rows = append(rows, transcriptRow{text: line, style: style, continuation: continuation})
		})
	}
	if own {
		appendText(message)
		return finish(rows)
	}
	if entry.Type == "imageGeneration" && isPreviewImage(entry.SavedPath) {
		if path := visualizationPath(c.project, entry.SavedPath); path != "" {
			return finish([]transcriptRow{previewLink(path, "", bodyWidth)})
		}
	}
	var consumed int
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
		if before != "" {
			appendText(before)
		}
		rows = append(rows, previewLink(path, page.Title, bodyWidth))
		consumed = match[1]
	}
	after := message[consumed:]
	if consumed != 0 {
		after = strings.TrimLeft(after, "\r\n")
	}
	if after != "" || len(rows) == 0 {
		appendText(after)
	}
	return finish(rows)
}

type visualizationHit struct {
	x, y, width int
	path        string
}

func (v *workspaceView) updateTranscriptMouse() {
	enable := (len(v.selectionRows) > 0 || len(v.referenceCloseHits) > 0) && v.menu.kind == menuNone && !v.fanClosing()
	if enable == v.visualizationMouse {
		return
	}
	v.visualizationMouse = enable
	if enable {
		v.screen.EnableMouse(tcell.MouseDragEvents)
	} else {
		v.screen.DisableMouse()
	}
}

func (v *workspaceView) openVisualizationAt(x, y int) {
	for _, link := range v.visualizations {
		if y != link.y || x < link.x || x >= link.x+link.width {
			continue
		}
		v.message = ""
		if err := openVisualization(link.path); err != nil {
			v.message = fmt.Sprintf(local("Cannot open preview: %v", "无法打开预览：%v"), err)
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
		return fmt.Errorf("%s", local("the preview is not a regular file", "预览目标不是普通文件"))
	}
	return openLocalPreview(path)
}
