package sessions

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/views"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	"github.com/kira-peter/agent_deck/pkg/views/dirpicker"
)

// SessionsView displays all sessions
type SessionsView struct {
	drawers      *projectDrawers
	origin       core.Source
	screen       tcell.Screen
	sessions     []historySession
	src          core.Source
	width        int
	height       int
	selectedIdx  int
	scrollOffset int

	// Detail mode state
	detailMode         bool
	detailLines        []string
	detailScrollOffset int
	detailSession      *historySession

	// Search / filter state
	searchMode        bool
	searchQuery       string
	filterIndex       int // 0=All 1=Today 2=Week 3=Month
	displayedSessions []historySession
	historyCounts     map[string]int
	historyRows       []historyListRow
	agentFilter       int
	marked            map[sessionKey]bool
	workspaceNotice   string

	// gapAt is the visible list row left blank while rows slide up after a
	// delete; rows below it are drawn one row lower. -1 when not animating.
	gapAt int

	// dim is set while the list is drawn as the backdrop of a popup.
	dim bool
}

// NewSessionsView creates a new sessions view
func NewSessionsView() views.View {
	v := newSessionsView(nil)
	v.drawers = &projectDrawers{action: true, expanded: make(map[string]bool), offsets: make(map[string]int)}
	return v
}

func NewWorkspaceHistory(kind core.SourceKind, home string) views.View {
	v := NewSessionsView().(*SessionsView)
	v.origin = core.SourceAt(kind, home)
	return v
}

// NewAgentSessionsView opens the session list for the workspace's agent and home.
func NewAgentSessionsView(kind core.SourceKind, home string) views.View {
	return newSessionsView(core.SourceAt(kind, home))
}

func newSessionsView(source core.Source) *SessionsView {
	return &SessionsView{
		src:          source,
		selectedIdx:  0,
		scrollOffset: 0,
		gapAt:        -1,
	}
}

func (v *SessionsView) Metadata() views.Metadata {
	return views.Metadata{
		ID:     "sessions",
		NameEn: "Sessions",
		NameZh: "会话",
		DescEn: "Browse all conversation sessions",
		DescZh: "浏览所有会话记录",
		Icon:   "💬",
	}
}

func (v *SessionsView) Init(screen tcell.Screen) error {
	v.screen = screen
	v.width, v.height = screen.Size()

	v.reloadSessions()
	return nil
}

func (v *SessionsView) Render() error {
	if v.detailMode {
		v.screen.Clear()
		v.renderDetail()
	} else {
		v.renderList(false)
	}
	v.screen.Show()
	return nil
}

// renderList draws the whole list page without showing it. dim draws it in
// gray, as the backdrop of a popup.
func (v *SessionsView) renderList(dim bool) {
	v.screen.Clear()
	v.dim = dim
	v.renderTitle()
	if v.drawers != nil {
		v.drawProjects()
	} else {
		v.renderTableHeader()
		v.renderSessionList()
	}
	v.renderHints()
	v.dim = false
}

// ── List view ──────────────────────────────────────────────────────────────

// dimStyle is what everything on the list page is drawn with behind a popup.
var dimStyle = tcell.StyleDefault.Foreground(tcell.NewRGBColor(90, 90, 90))

// st returns style, or the dimmed style while a popup is open.
func (v *SessionsView) st(style tcell.Style) tcell.Style {
	if v.dim {
		return dimStyle
	}
	return style
}

// sessionPath is the project folder a session belongs to, with the home
// directory shortened to ~.
func sessionPath(s core.Session) string {
	p := s.ProjectPath
	if home, err := os.UserHomeDir(); err == nil && home != "" &&
		len(p) >= len(home) && strings.EqualFold(p[:len(home)], home) {
		p = "~" + p[len(home):]
	}
	return p
}

// Column layout of the session table. The prompt column takes whatever width
// is left at the end of the row.
const (
	colID     = 0
	colPath   = 10
	colPathW  = 43
	colMsgs   = 55
	colTime   = 65
	colSize   = 80
	colPrompt = 92
	tableX    = 4
)

func (v *SessionsView) renderTitle() {
	filterLabels := []i18n.Text{i18n.FilterAll, i18n.FilterToday, i18n.FilterWeek, i18n.FilterMonth}
	page := i18n.ViewSessions.Get()
	if v.src == nil {
		page = (i18n.Text{En: "Session History", Zh: "会话历史"}).Get() + " · " + historyAgentLabel(v.agentFilter)
	} else {
		page += " · " + v.src.Kind().Label()
	}
	title := fmt.Sprintf("%s (%d/%d)", page, len(v.displayedSessions), len(v.sessions))
	if v.filterIndex > 0 {
		title += fmt.Sprintf(" [%s]", filterLabels[v.filterIndex].Get())
	}
	if v.searchQuery != "" {
		title += fmt.Sprintf(" [%s%s]", i18n.HintSearch.Get(), v.searchQuery)
	}
	if len(v.marked) > 0 {
		title += fmt.Sprintf((i18n.Text{En: " · %d selected", Zh: " · 已选 %d"}).Get(), len(v.marked))
	}
	v.drawCenteredText(1, title, v.st(tcell.StyleDefault.
		Foreground(tcell.ColorLightGreen).Bold(true)))
	v.drawHorizontalLine(3)
}

func (v *SessionsView) renderTableHeader() {
	y := 4
	if v.src == nil {
		v.renderHistoryHeader(y)
		v.drawHorizontalLine(y + 1)
		return
	}
	headers := []struct {
		text string
		col  int
	}{
		{i18n.HeaderID.Get(), colID},
		{i18n.HeaderPath.Get(), colPath},
		{i18n.HeaderMessages.Get(), colMsgs},
		{i18n.HeaderTime.Get(), colTime},
		{i18n.HeaderSize.Get(), colSize},
		{i18n.HeaderFirstPrompt.Get(), colPrompt},
	}
	style := v.st(tcell.StyleDefault.Foreground(tcell.ColorLightCyan).Bold(true))
	for _, h := range headers {
		if tableX+h.col < v.width-2 {
			v.drawText(tableX+h.col, y, h.text, style)
		}
	}
	v.drawHorizontalLine(y + 1)
}

// maxListRows is how many list rows fit on a screen of the given height.
func maxListRows(height int) int { return core.VisibleRows(height - 12) }

func (v *SessionsView) renderSessionList() {
	startY := listStartY
	startX := tableX
	maxVisible := maxListRows(v.height)

	if len(v.displayedSessions) == 0 {
		v.drawCenteredText(startY+2, i18n.StatusNoData.Get(),
			v.st(tcell.StyleDefault.Foreground(tcell.ColorGray)))
		return
	}

	if v.selectedIdx < v.scrollOffset {
		v.scrollOffset = v.selectedIdx
	}
	if v.selectedIdx >= v.scrollOffset+maxVisible {
		v.scrollOffset = v.selectedIdx - maxVisible + 1
	}

	if v.src == nil {
		v.historyRows = v.historyViewport(maxVisible)
	}
	open := make(map[core.Source]map[string]bool)
	for row := 0; row < maxVisible; row++ {
		// while closing a gap, rows below it still show the session above
		i := v.scrollOffset + row
		if v.gapAt >= 0 {
			if row == v.gapAt {
				continue
			}
			if row > v.gapAt {
				i--
			}
		}
		if v.src == nil {
			slot := i - v.scrollOffset
			if slot >= len(v.historyRows) {
				break
			}
			entry := v.historyRows[slot]
			i = entry.index
			if entry.heading {
				v.renderProjectHeading(i, startY+row)
				continue
			}
		}
		if i >= len(v.displayedSessions) {
			break
		}
		session := v.displayedSessions[i]
		y := startY + row

		style := tcell.StyleDefault.Foreground(tcell.ColorWhite)
		if i == v.selectedIdx {
			style = tcell.StyleDefault.
				Foreground(tcell.ColorBlack).
				Background(tcell.ColorLightGreen)
		}
		style = v.st(style)
		if v.marked[session.key()] {
			v.drawText(startX-2, y, "✓", v.st(tcell.StyleDefault.Foreground(tcell.ColorLightCyan).Bold(true)))
		}

		ids, ok := open[session.source]
		if !ok {
			ids = codexchat.OpenSessionIDs(session.source)
			open[session.source] = ids
		}
		if ids[session.ID] {
			v.drawText(startX-1, y, "●", v.st(tcell.StyleDefault.Foreground(tcell.ColorLightGreen)))
		}
		if v.src == nil {
			v.renderHistoryRow(i, y, session, style)
			continue
		}

		sessionID := session.ID
		if len(sessionID) > 8 {
			sessionID = sessionID[:8]
		}
		v.drawText(startX+colID, y, fmt.Sprintf("%-8s", sessionID), style)

		path := textwidth.Truncate(sessionPath(session.Session), colPathW)
		v.drawText(startX+colPath, y, textwidth.PadRight(path, colPathW), style)

		v.drawText(startX+colMsgs, y, fmt.Sprintf("%-8d", session.MessageCount), style)

		timeStr := core.FormatRelativeTime(session.Modified)
		v.drawText(startX+colTime, y, fmt.Sprintf("%-13s", timeStr), style)

		v.drawText(startX+colSize, y, fmt.Sprintf("%-10s", core.FormatSize(session.Size)), style)

		// the prompt fills the rest of the row; the selection bar runs to its end
		if promptW := v.width - 2 - (startX + colPrompt); promptW > 0 {
			prompt := strings.Join(strings.Fields(session.FirstPrompt), " ")
			prompt = textwidth.Truncate(prompt, promptW)
			v.drawText(startX+colPrompt, y, textwidth.PadRight(prompt, promptW), style)
		}
	}
}

func (v *SessionsView) renderHints() {
	y := v.height - 2
	v.drawHorizontalLine(y - 1)
	if v.searchMode {
		query := i18n.HintSearch.Get() + v.searchQuery + "█"
		v.drawCenteredText(y, query, v.st(tcell.StyleDefault.Foreground(tcell.ColorYellow)))
	} else {
		hints := i18n.HintListActions.Get()
		workspaceHint := (i18n.Text{En: "● Open · Space: Mark · F4: Open in workspace · F5: New session", Zh: "● 已打开 · 空格 多选 · F4 加入工作区 · F5 新建会话"}).Get()
		if v.src == nil {
			hints = (i18n.Text{En: "↑↓ Select · Enter Open · F2 Preview · Tab Agent · / Search · Esc Back",
				Zh: "↑↓ 选择 · Enter 打开 · F2 预览 · Tab 切换 Agent · / 搜索 · Esc 返回"}).Get()
			workspaceHint = (i18n.Text{En: "● Open · Space Mark · F4 Open marked · F Time · A Archive · D/d Delete · R Reload",
				Zh: "● 已打开 · 空格 多选 · F4 打开所选 · F 时间 · A 归档 · D/d 删除 · R 刷新"}).Get()
		}
		if v.drawers != nil {
			hints = (i18n.Text{En: "↑↓ Select · Enter Open · F2 Preview · / Search · Tab Agent", Zh: "↑↓ 选择 · Enter 展开或打开 · F2 预览 · / 搜索 · Tab 切换 Agent"}).Get()
			workspaceHint = (i18n.Text{En: "● Open · Space Mark · F4 Open marked · F6 Expand all · F7 Collapse all", Zh: "● 已打开 · 空格 多选 · F4 打开所选 · F6 全部展开 · F7 全部收起"}).Get()
		}
		v.drawCenteredText(y+1, workspaceHint, v.st(tcell.StyleDefault.Foreground(tcell.ColorLightCyan)))
		v.drawCenteredText(y, hints, v.st(tcell.StyleDefault.Foreground(tcell.ColorGray)))
	}
	if v.workspaceNotice != "" {
		v.drawCenteredText(2, v.workspaceNotice, v.st(tcell.StyleDefault.Foreground(tcell.ColorYellow)))
	}
}

// ── Detail view ────────────────────────────────────────────────────────────

// loadSessionDetail fetches messages for the given session and pre-renders lines.
func (v *SessionsView) loadSessionDetail(session historySession) {
	v.detailSession = &session
	v.detailScrollOffset = 0
	v.detailLines = nil

	// Metadata header lines
	id := session.ID
	if len(id) > 36 {
		id = id[:36]
	}
	v.detailLines = append(v.detailLines, fmt.Sprintf("ID: %s", id))

	project := textwidth.Truncate(session.ProjectPath, max(v.width-12, 1))
	v.detailLines = append(v.detailLines, fmt.Sprintf("Project: %s", project))

	meta := fmt.Sprintf("Messages: %d   Size: %s", session.MessageCount, core.FormatSize(session.Size))
	if session.GitBranch != "" {
		meta += fmt.Sprintf("   Branch: %s", session.GitBranch)
	}
	if session.HasSubagents {
		meta += "   [has subagents]"
	}
	v.detailLines = append(v.detailLines, meta)
	v.detailLines = append(v.detailLines, strings.Repeat("─", max(v.width-4, 0)))
	v.detailLines = append(v.detailLines, "")

	// Load messages
	messages, err := session.source.GetSessionMessages(session.Session, 0)
	if err != nil {
		v.detailLines = append(v.detailLines, fmt.Sprintf("Error loading messages: %v", err))
		return
	}

	if len(messages) == 0 {
		v.detailLines = append(v.detailLines, "(no messages)")
		return
	}

	wrapWidth := v.width - 8
	if wrapWidth < 20 {
		wrapWidth = 20
	}

	for _, msg := range messages {
		// Role header
		if msg.Role == "user" {
			header := "[ USER ]"
			if !msg.Time.IsZero() {
				header = fmt.Sprintf("[ USER  %s ]", msg.Time.Format("15:04:05"))
			}
			v.detailLines = append(v.detailLines, header)
		} else {
			header := "[ ASSISTANT ]"
			if !msg.Time.IsZero() {
				header = fmt.Sprintf("[ ASSISTANT  %s ]", msg.Time.Format("15:04:05"))
			}
			v.detailLines = append(v.detailLines, header)
		}

		// Word-wrapped content
		for _, line := range strings.Split(msg.Content, "\n") {
			wrapped := wordWrap(line, wrapWidth)
			v.detailLines = append(v.detailLines, wrapped...)
		}
		v.detailLines = append(v.detailLines, "")
	}
}

func (v *SessionsView) renderDetail() {
	if v.detailSession == nil {
		return
	}

	// Title bar
	shortID := v.detailSession.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	title := fmt.Sprintf("%s · %s", v.detailSession.source.Kind().Label(), shortID)
	v.drawCenteredText(1, title, tcell.StyleDefault.
		Foreground(tcell.ColorLightGreen).Bold(true))
	v.drawHorizontalLine(3)

	// Content area
	startY := 4
	maxVisible := v.height - 7

	maxScroll := len(v.detailLines) - maxVisible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if v.detailScrollOffset > maxScroll {
		v.detailScrollOffset = maxScroll
	}

	for i := v.detailScrollOffset; i < len(v.detailLines) && i < v.detailScrollOffset+maxVisible; i++ {
		line := v.detailLines[i]
		y := startY + (i - v.detailScrollOffset)

		style := tcell.StyleDefault.Foreground(tcell.ColorWhite)
		if strings.HasPrefix(line, "[ USER") {
			style = tcell.StyleDefault.Foreground(tcell.ColorYellow).Bold(true)
		} else if strings.HasPrefix(line, "[ ASSISTANT") {
			style = tcell.StyleDefault.Foreground(tcell.ColorLightCyan).Bold(true)
		} else if strings.HasPrefix(line, "ID:") || strings.HasPrefix(line, "Project:") || strings.HasPrefix(line, "Messages:") {
			style = tcell.StyleDefault.Foreground(tcell.ColorLightBlue)
		} else if strings.HasPrefix(line, "─") {
			style = tcell.StyleDefault.Foreground(tcell.ColorGray)
		}

		v.drawText(4, y, line, style)
	}

	// Scroll indicator + hints
	v.drawHorizontalLine(v.height - 3)
	scrollInfo := fmt.Sprintf("[%d/%d]", v.detailScrollOffset+1, len(v.detailLines))
	v.drawText(v.width-15, v.height-2, scrollInfo,
		tcell.StyleDefault.Foreground(tcell.ColorGray))

	hints := "↑↓/jk: Scroll  PgUp/PgDn: Fast Scroll  ESC: Back"
	if !i18n.GetManager().IsEnglish() {
		hints = "↑↓/jk: 滚动  PgUp/PgDn: 快速滚动  ESC: 返回"
	}
	v.drawCenteredText(v.height-2, hints, tcell.StyleDefault.Foreground(tcell.ColorGray))
}

// ── Event handling ─────────────────────────────────────────────────────────

func (v *SessionsView) HandleEvent(event tcell.Event) error {
	switch ev := event.(type) {
	case *tcell.EventKey:
		if v.detailMode {
			return v.handleDetailEvent(ev)
		}
		return v.handleListEvent(ev)
	case *tcell.EventResize:
		v.width, v.height = v.screen.Size()
		v.screen.Sync()
	}
	return nil
}

func (v *SessionsView) handleListEvent(ev *tcell.EventKey) error {
	v.workspaceNotice = ""
	if v.searchMode {
		return v.handleSearchInput(ev)
	}
	if v.drawers != nil {
		if handled, err := v.drawerKey(ev); handled {
			return err
		}
	}
	switch ev.Key() {
	case tcell.KeyDelete:
		v.deleteSelection(false)
	case tcell.KeyEscape:
		return fmt.Errorf("back")
	case tcell.KeyUp:
		v.movePrev()
	case tcell.KeyDown:
		v.moveNext()
	case tcell.KeyTab:
		if v.src == nil {
			v.agentFilter = (v.agentFilter + 1) % len(historyFilters)
			v.rebuildDisplay()
		}
	case tcell.KeyF4:
		if selected := v.workspaceSelection(); len(selected) > 0 {
			targets := make([]codexchat.SessionTarget, 0, len(selected))
			for _, session := range selected {
				targets = append(targets, codexchat.SessionTarget{Source: session.source, Session: session.Session})
			}
			return v.returnFromWorkspace(codexchat.OpenSessionTargets(v.screen, targets))
		}
	case tcell.KeyF5:
		if v.src == nil {
			return nil
		}
		project, err := dirpicker.PickDirectory(v.screen)
		v.width, v.height = v.screen.Size()
		if err != nil {
			if err.Error() == "quit" {
				return err
			}
			v.workspaceNotice = err.Error()
		} else if project != "" {
			return v.returnFromWorkspace(codexchat.Open(v.screen, project, v.src, nil))
		}
	case tcell.KeyEnter, tcell.KeyF2:
		if len(v.displayedSessions) > 0 && v.selectedIdx < len(v.displayedSessions) {
			session := v.displayedSessions[v.selectedIdx]
			if v.src == nil && ev.Key() == tcell.KeyEnter {
				return v.returnFromWorkspace(codexchat.Open(v.screen, session.ProjectPath, session.source, &session.Session))
			}
			v.loadSessionDetail(session)
			v.detailMode = true
		}
	case tcell.KeyRune:
		switch ev.Rune() {
		case ' ':
			if v.selectedIdx >= 0 && v.selectedIdx < len(v.displayedSessions) {
				key := v.displayedSessions[v.selectedIdx].key()
				if v.marked == nil {
					v.marked = make(map[sessionKey]bool)
				}
				if v.marked[key] {
					delete(v.marked, key)
				} else if key.id != "" {
					v.marked[key] = true
				}
			}
		case 'q', 'Q':
			return fmt.Errorf("quit")
		case 'k':
			v.movePrev()
		case 'j':
			v.moveNext()
		case 'r', 'R':
			v.reloadSessions()
		case 'd', 'D':
			v.deleteSelection(ev.Rune() == 'D')
		case 'a', 'A':
			if len(v.displayedSessions) > 0 && v.selectedIdx < len(v.displayedSessions) {
				v.archiveSession(v.displayedSessions[v.selectedIdx])
			}
		case '/':
			v.searchMode = true
		case 'f', 'F':
			v.filterIndex = (v.filterIndex + 1) % 4
			v.rebuildDisplay()
		}
	}
	return nil
}

func (v *SessionsView) workspaceSelection() []historySession {
	selected := v.selectedSessions()
	clear(v.marked)
	return selected
}

func (v *SessionsView) selectedSessions() []historySession {
	if len(v.marked) == 0 {
		if v.selectedIdx >= 0 && v.selectedIdx < len(v.displayedSessions) {
			return []historySession{v.displayedSessions[v.selectedIdx]}
		}
		return nil
	}
	var selected []historySession
	for _, session := range v.sessions {
		if v.marked[session.key()] {
			selected = append(selected, session)
		}
	}
	return selected
}

func (v *SessionsView) returnFromWorkspace(err error) error {
	v.width, v.height = v.screen.Size()
	if err == nil {
		v.reloadSessions()
		return nil
	}
	return err
}

func (v *SessionsView) loadSessions() error {
	var sources []core.Source
	if v.src != nil {
		sources = []core.Source{core.SourceAt(v.src.Kind(), v.src.Dir())}
	} else {
		kinds := core.AvailableSourceKinds()
		if v.origin != nil && !slices.Contains(kinds, v.origin.Kind()) {
			kinds = append(kinds, v.origin.Kind())
		}
		for _, kind := range kinds {
			if v.origin != nil && kind == v.origin.Kind() {
				sources = append(sources, v.origin)
			} else {
				sources = append(sources, core.ConfiguredSource(kind))
			}
		}
	}
	var records []historySession
	var loadErrors []error
	for _, source := range sources {
		sessions, err := source.GetSessions()
		if err != nil {
			loadErrors = append(loadErrors, fmt.Errorf("%s: %w", source.Kind().Label(), err))
			continue
		}
		for _, session := range sessions {
			records = append(records, historySession{Session: session, source: source})
		}
	}
	if len(sources) != len(loadErrors) || len(sources) == 0 {
		v.sessions = records
	}
	sort.SliceStable(v.sessions, func(i, j int) bool {
		return v.sessions[i].Modified.After(v.sessions[j].Modified)
	})
	return errors.Join(loadErrors...)
}

func (v *SessionsView) reloadSessions() {
	wasHeading := v.drawers != nil && v.drawers.heading
	var selected sessionKey
	if v.selectedIdx >= 0 && v.selectedIdx < len(v.displayedSessions) {
		selected = v.displayedSessions[v.selectedIdx].key()
	}
	if err := v.loadSessions(); err != nil {
		v.workspaceNotice = strings.ReplaceAll(err.Error(), "\n", " · ")
	}
	v.rebuildDisplay()
	for i, session := range v.displayedSessions {
		if session.key() == selected {
			v.selectedIdx = i
			if v.drawers != nil {
				v.drawers.heading = wasHeading || !v.drawers.expanded[core.ProjectKey(session.ProjectPath)]
				if v.drawers.heading {
					v.selectedIdx, _ = v.groupBounds()
				}
			}
			break
		}
	}
}

func (v *SessionsView) handleSearchInput(ev *tcell.EventKey) error {
	switch ev.Key() {
	case tcell.KeyEscape:
		v.searchMode = false
		v.searchQuery = ""
		v.rebuildDisplay()
	case tcell.KeyEnter:
		v.searchMode = false
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		runes := []rune(v.searchQuery)
		if len(runes) > 0 {
			v.searchQuery = string(runes[:len(runes)-1])
			v.rebuildDisplay()
		}
	case tcell.KeyRune:
		v.searchQuery += string(ev.Rune())
		v.rebuildDisplay()
	}
	return nil
}

func (v *SessionsView) handleDetailEvent(ev *tcell.EventKey) error {
	maxVisible := v.height - 7
	maxScroll := len(v.detailLines) - maxVisible
	if maxScroll < 0 {
		maxScroll = 0
	}

	switch ev.Key() {
	case tcell.KeyEscape:
		v.detailMode = false
	case tcell.KeyUp:
		if v.detailScrollOffset > 0 {
			v.detailScrollOffset--
		}
	case tcell.KeyDown:
		if v.detailScrollOffset < maxScroll {
			v.detailScrollOffset++
		}
	case tcell.KeyPgUp:
		v.detailScrollOffset -= maxVisible / 2
		if v.detailScrollOffset < 0 {
			v.detailScrollOffset = 0
		}
	case tcell.KeyPgDn:
		v.detailScrollOffset += maxVisible / 2
		if v.detailScrollOffset > maxScroll {
			v.detailScrollOffset = maxScroll
		}
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q', 'Q':
			return fmt.Errorf("quit")
		case 'k':
			if v.detailScrollOffset > 0 {
				v.detailScrollOffset--
			}
		case 'j':
			if v.detailScrollOffset < maxScroll {
				v.detailScrollOffset++
			}
		}
	}
	return nil
}

func (v *SessionsView) Cleanup() error {
	if v.drawers != nil && v.drawers.frame != nil {
		v.drawers.frame.Stop()
	}
	return nil
}

// ── Helpers ────────────────────────────────────────────────────────────────

func (v *SessionsView) movePrev() {
	if v.selectedIdx > 0 {
		v.selectedIdx--
	}
}

func (v *SessionsView) moveNext() {
	if v.selectedIdx < len(v.displayedSessions)-1 {
		v.selectedIdx++
	}
}

// rebuildDisplay filters v.sessions by searchQuery and filterIndex into displayedSessions.
func (v *SessionsView) rebuildDisplay() {
	now := time.Now()
	var cutoff time.Time
	switch v.filterIndex {
	case 1:
		y, m, d := now.Date()
		cutoff = time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	case 2:
		cutoff = now.AddDate(0, 0, -7)
	case 3:
		cutoff = now.AddDate(0, 0, -30)
	}

	q := strings.ToLower(v.searchQuery)
	var result []historySession
	for _, s := range v.sessions {
		if v.filterIndex > 0 && s.Modified.Before(cutoff) {
			continue
		}
		if !v.matchesHistoryFilter(s, q) {
			continue
		}
		result = append(result, s)
	}
	if v.src == nil {
		result = groupHistory(result)
		v.historyCounts = make(map[string]int)
		for _, s := range result {
			v.historyCounts[core.ProjectKey(s.ProjectPath)]++
		}
	}
	v.displayedSessions = result
	if v.drawers != nil {
		v.drawers.heading = true
		v.drawers.top = 0
		clear(v.drawers.transitions)
	}
	v.selectedIdx = 0
	v.scrollOffset = 0
}

func (v *SessionsView) deleteSelection(quick bool) {
	targets := v.selectedSessions()
	if len(targets) == 0 {
		return
	}
	if len(v.marked) == 0 {
		if quick {
			v.quickDeleteSession(targets[0])
		} else {
			v.deleteSession(targets[0])
		}
		return
	}
	if !quick {
		action := deleteAction
		action.count = len(targets)
		if !v.confirmAction(action, targets[0].Session) {
			return
		}
	}
	idx := v.selectedIdx
	deleted := map[sessionKey]bool{}
	var failures []string
	for _, s := range targets {
		var problem string
		if !s.source.CanDelete() {
			problem = i18n.MsgDeleteUnsupported.Get()
		} else if err := s.source.DeleteSession(s.Session); err != nil {
			problem = err.Error()
		}
		if problem != "" {
			failures = append(failures, s.ID+": "+problem)
			continue
		}
		deleted[s.key()] = true
		delete(v.marked, s.key())
	}
	v.sessions = slices.DeleteFunc(v.sessions, func(s historySession) bool { return deleted[s.key()] })
	v.rebuildDisplay()
	v.selectedIdx = max(0, min(idx, len(v.displayedSessions)-1))
	if len(failures) > 0 {
		v.showResultBox(fmt.Sprintf("%s (%d/%d): %s", i18n.DeleteDlgFailed.Get(), len(failures), len(targets), failures[0]), tcell.ColorRed, 0)
	}
}

// deleteSession deletes a session after the user confirms in a dialog. The
// delete animation is the feedback, so success shows no message box.
func (v *SessionsView) deleteSession(session historySession) {
	if !session.source.CanDelete() {
		v.showResultBox(i18n.MsgDeleteUnsupported.Get(), tcell.ColorYellow, 0)
		return
	}
	if !v.confirmDeleteSession(session.Session) {
		return
	}
	if err := v.removeSession(session, session.source.DeleteSession); err != nil {
		v.showResultBox(fmt.Sprintf("%s: %v", i18n.DeleteDlgFailed.Get(), err), tcell.ColorRed, 0)
	}
}

// quickDeleteSession deletes a session immediately, without confirmation or a
// success message. Failures are still reported.
func (v *SessionsView) quickDeleteSession(session historySession) {
	if !session.source.CanDelete() {
		v.showResultBox(i18n.MsgDeleteUnsupported.Get(), tcell.ColorYellow, 0)
		return
	}
	if err := v.removeSession(session, session.source.DeleteSession); err != nil {
		v.showResultBox(fmt.Sprintf("%s: %v", i18n.DeleteDlgFailed.Get(), err), tcell.ColorRed, 0)
	}
}

// archiveSession moves a session out of the list after the user confirms.
// Like delete, the row animation is the feedback on success.
func (v *SessionsView) archiveSession(session historySession) {
	if !session.source.CanDelete() {
		v.showResultBox(i18n.MsgDeleteUnsupported.Get(), tcell.ColorYellow, 0)
		return
	}
	if !v.confirmArchiveSession(session) {
		return
	}
	if err := v.removeSession(session, session.source.ArchiveSession); err != nil {
		v.showResultBox(fmt.Sprintf("%s: %v", i18n.ArchiveDlgFailed.Get(), err), tcell.ColorRed, 0)
	}
}

// removeSession runs op (delete or archive) on the session and then animates
// the row away: the shot erases it, the session is dropped from the list and
// the rows below slide up. The selection stays in range.
func (v *SessionsView) removeSession(session historySession, op func(core.Session) error) error {
	v.renderList(true) // keep the dimmed backdrop while the agent CLI runs
	v.screen.Show()
	if err := op(session.Session); err != nil {
		return err
	}
	delete(v.marked, session.key())

	v.Render() // the list as it was, without any dialog on top
	gap := v.selectedRowY() - listStartY
	v.animateShot(v.selectedRowY())

	for i, s := range v.sessions {
		if s.key() == session.key() {
			v.sessions = append(v.sessions[:i], v.sessions[i+1:]...)
			break
		}
	}
	idx, offset := v.selectedIdx, v.scrollOffset
	v.rebuildDisplay()
	if n := len(v.displayedSessions); n > 0 {
		v.selectedIdx = min(idx, n-1)
		v.scrollOffset = min(offset, v.selectedIdx)
	}
	if v.scrollOffset == offset {
		v.animateSlide(gap)
	}
	return nil
}

// wordWrap splits a string into lines of at most maxWidth runes.
func wordWrap(text string, maxWidth int) []string {
	if len(text) == 0 {
		return []string{""}
	}
	if len([]rune(text)) <= maxWidth {
		return []string{text}
	}

	var lines []string
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}

	current := ""
	for _, word := range words {
		if current == "" {
			current = word
		} else if len([]rune(current))+1+len([]rune(word)) <= maxWidth {
			current += " " + word
		} else {
			lines = append(lines, current)
			current = word
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func (v *SessionsView) drawText(x, y int, text string, style tcell.Style) {
	textwidth.Draw(v.screen, x, y, text, style)
}

func (v *SessionsView) drawCenteredText(y int, text string, style tcell.Style) {
	textwidth.DrawCentered(v.screen, v.width, y, text, style)
}

func (v *SessionsView) drawHorizontalLine(y int) {
	for x := 2; x < v.width-2; x++ {
		v.screen.SetContent(x, y, '─', nil, tcell.StyleDefault.
			Foreground(tcell.ColorGray))
	}
}
