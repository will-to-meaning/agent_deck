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
	markdown     []markdownRun
	x            int
	text         string
	style        tcell.Style
	page         string
	bubble       *transcriptBubble
	border       bool
	continuation bool
	source       string
	textOffset   int
}

type transcriptMessage struct {
	approvalRow   bool
	approval      bool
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
	if entry.pendingUserText != "" {
		id = ""
	}
	if entry.approval != nil {
		return &transcriptMessage{key: entry.ID, text: body.String(), approvalRow: true}
	}
	return &transcriptMessage{key: entry.ID, id: id, text: body.String()}
}

type transcriptBubble struct {
	x, width   int
	edge, fill tcell.Style
	noBorder   bool
}

func visualizationPath(project, path string) string {
	if path == "" || strings.ContainsAny(path, "\x00\r\n") {
		return ""
	}
	// Markdown commonly prefixes a Windows drive path with a slash.
	if strings.HasPrefix(path, "/") && filepath.VolumeName(path[1:]) != "" && filepath.IsAbs(path[1:]) {
		path = path[1:]
	}
	executable := strings.EqualFold(filepath.Ext(path), ".exe")
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm", ".exe":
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
	path = filepath.Clean(path)
	if executable && (!filepath.IsAbs(project) || !strings.EqualFold(filepath.Dir(path), filepath.Join(project, "build")) || !deckPreviewName.MatchString(filepath.Base(path))) {
		return ""
	}
	return path
}

var deckPreviewName = regexp.MustCompile(`(?i)^deck-preview(-[0-9]+\.[0-9]+\.[0-9]+)?\.exe$`)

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
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		title = local("Launch", "启动") + " · " + filepath.Base(path)
	}
	return transcriptRow{
		text: textwidth.Truncate("↗ "+title, width), page: path,
		style: baseStyle.Foreground(inkColor(ink.Accent)).Underline(true),
	}
}

func (c *chat) transcriptRows(entry item, width int) []transcriptRow {
	if a := entry.approval; a != nil {
		expanded := c.approvalExpanded(entry.ID)
		arrow := "▸ "
		if expanded {
			arrow = "▾ "
		}
		summary := arrow + local("Approval", "审批") + " · " + a.statusText() + "  " + strings.Join(strings.Fields(a.Explanation+" "+a.Detail), " ")
		rows := []transcriptRow{{text: textwidth.Truncate(summary, width), style: chartDim}}
		if expanded {
			rows = append(rows, promptDetailRows(a.Explanation, a.Detail, width)...)
		}
		return rows
	}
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
	prefs := c.chatAppearance()
	bubbleWidth := chatBubbleWidth(width, prefs["width"])
	textKey, borderKey := "agentText", "agentBorder"
	borderColor := inkColor(ink.Accent)
	if own {
		textKey, borderKey = "selfText", "selfBorder"
		borderColor = inkColor(ink.Secondary)
	}
	fg, _, _ := style.Decompose()
	style = style.Foreground(chatColor(prefs[textKey], fg))
	noBorder := prefs["border"] == "hide"
	stamp := ""
	if !noBorder && prefs["time"] != "hide" && hasTranscriptTime(entry) {
		stamp = " " + formatChatTime(entry.at, prefs["clock"]) + " "
	}
	bodyWidth := bubbleWidth - 4
	finish := func(rows []transcriptRow) []transcriptRow {
		name := " " + textwidth.Truncate(label, bubbleWidth-4) + " "
		contentWidth := max(textwidth.StringWidth(name), textwidth.StringWidth(stamp)) + 2
		for _, row := range rows {
			contentWidth = max(contentWidth, textwidth.StringWidth(row.text)+4)
		}
		bubble := &transcriptBubble{
			width:    contentWidth,
			edge:     baseStyle.Foreground(chatColor(prefs[borderKey], borderColor)),
			fill:     baseStyle.Background(inkColor(ink.Surface)),
			noBorder: noBorder,
		}
		rail := strings.Repeat("─", contentWidth-2-textwidth.StringWidth(name))
		top := name + rail
		if own {
			bubble.x = width - contentWidth
			top = rail + name
		}
		bordered := make([]transcriptRow, 0, len(rows)+2)
		header, headerStyle := "╭"+top+"╮", bubble.edge
		if bubble.noBorder {
			padding := strings.Repeat(" ", len([]rune(rail))+1)
			header = " " + name + padding
			if own {
				header = padding + name + " "
			}
			headerStyle = baseStyle.Foreground(borderColor).Background(inkColor(ink.Surface))
		}
		bordered = append(bordered, transcriptRow{x: bubble.x, text: header, style: headerStyle, bubble: bubble, border: true})
		for _, row := range rows {
			row.x, row.bubble = bubble.x+2, bubble
			row.style = row.style.Background(inkColor(ink.Surface))
			bordered = append(bordered, row)
		}
		if bubble.noBorder {
			return bordered
		}
		bottom := "╰" + strings.Repeat("─", contentWidth-2-textwidth.StringWidth(stamp)) + stamp + "╯"
		return append(bordered, transcriptRow{x: bubble.x, text: bottom, style: bubble.edge, bubble: bubble, border: true})
	}
	var rows []transcriptRow
	appendText := func(text string, offset int) {
		if strings.ContainsAny(text, "#*`_~>+-") {
			rows = append(rows, markdownRows(text, offset, bodyWidth, style)...)
			return
		}
		wrapSourceRows(text, bodyWidth, func(line string, start int, continuation bool) {
			rows = append(rows, transcriptRow{text: cleanLine(line), style: style, continuation: continuation,
				source: line, textOffset: offset + start})
		})
	}
	if own {
		appendText(message, 0)
		return finish(rows)
	}
	if entry.Type == "imageGeneration" && isPreviewImage(entry.SavedPath) {
		if path := visualizationPath(c.project, entry.SavedPath); path != "" {
			return finish([]transcriptRow{previewLink(path, "", bodyWidth)})
		}
	}
	var consumed int
	matches := visualizationMarkup.FindAllStringSubmatchIndex(message, -1)
	var literal [][2]int
	if len(matches) > 0 {
		literal = markdownCodeRanges(message)
	}
	for _, match := range matches {
		for len(literal) > 0 && literal[0][1] <= match[0] {
			literal = literal[1:]
		}
		if len(literal) > 0 && literal[0][0] <= match[0] {
			continue
		}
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
		segment := message[consumed:match[0]]
		before := strings.TrimLeft(segment, "\r\n")
		offset := consumed + len(segment) - len(before)
		before = strings.TrimRight(before, "\r\n")
		if before != "" {
			appendText(before, offset)
		}
		rows = append(rows, previewLink(path, page.Title, bodyWidth))
		consumed = match[1]
	}
	after := message[consumed:]
	if consumed != 0 {
		after = strings.TrimLeft(after, "\r\n")
	}
	if after != "" || len(rows) == 0 {
		appendText(after, len(message)-len(after))
	}
	return finish(rows)
}

type visualizationHit struct {
	x, y, width int
	path        string
}

func (v *workspaceView) updateWorkspaceMouse() {
	enable := (v.menu.kind != menuNone || len(v.tabHits) > 0 || len(v.selectionRows) > 0 || len(v.referenceCloseHits) > 0) &&
		!v.fanClosing() && !v.tokenDetails && !v.closingAll && v.restoring == nil
	if enable == v.visualizationMouse {
		return
	}
	v.visualizationMouse = enable
	if enable {
		v.screen.EnableMouse(tcell.MouseMotionEvents)
	} else {
		v.pressedFocusPane = nil
		v.titlePress, v.titleHover = titleHit{}, titleHit{}
		v.pressedHistory = nil
		v.leftMouseDown = false
		v.rightMouseDown = false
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
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		if !strings.EqualFold(resolved, path) || !deckPreviewName.MatchString(filepath.Base(path)) {
			return fmt.Errorf("%s", local("Invalid Deck preview path", "无效的 Deck 预览程序路径"))
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s", local("the preview is not a regular file", "预览目标不是普通文件"))
	}
	return openLocalPreview(path)
}
