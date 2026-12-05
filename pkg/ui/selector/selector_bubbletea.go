package selector

import (
	"fmt"
	"image"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/ui/animation"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/views"
)

// BubbleTeaSelector is the Bubble Tea version of selector
type BubbleTeaSelector struct {
	viewList         []views.Metadata
	selectedIdx      int
	width            int
	height           int
	spinner          *animation.Spinner
	trans            *transition // page transition in progress, nil when idle
	running, waiting int
	compact          bool
}

// NewBubbleTeaSelector creates a new Bubble Tea selector
func NewBubbleTeaSelector(entries ...views.Metadata) *BubbleTeaSelector {
	s := &BubbleTeaSelector{
		selectedIdx: 0,
		spinner:     animation.NewSpinner(),
		viewList:    entries,
	}
	s.spinner.Start()
	return s
}

// SetActivity updates the live workspace status at the top of the homepage.
func (s *BubbleTeaSelector) SetActivity(running, waiting int) {
	s.running, s.waiting = running, waiting
}

// SelectByID moves the selection to the view with the given ID. Unknown IDs
// leave the selection unchanged.
func (s *BubbleTeaSelector) SelectByID(id string) {
	for i, v := range s.viewList {
		if v.ID == id {
			s.selectedIdx = i
			return
		}
	}
}

// SetSize updates the dimensions
func (s *BubbleTeaSelector) SetSize(width, height int) {
	s.width = width
	s.height = height
}

func (s *BubbleTeaSelector) SetCompact(compact bool) { s.compact = compact }

// HandleKey handles keyboard input
// Returns: -1 (continue), -2 (quit), -3 (refresh), >=0 (view index selected)
func (s *BubbleTeaSelector) HandleKey(msg tea.KeyMsg) int {
	switch msg.String() {
	case "ctrl+c", "esc", "q", "Q":
		return -2 // Quit

	case "up", "k", "down", "j":
		if count := len(s.viewList); count > 1 {
			step := 1
			if msg.String() == "up" || msg.String() == "k" {
				step = -1
			}
			s.selectedIdx = (s.selectedIdx + step + count) % count
			currentAnim := s.spinner.GetAnimationType()
			s.spinner.SetAnimationType(animation.RandomAnimationTypeExcept(currentAnim))
		}
		return -1

	case "enter":
		return s.selectedIdx // Select

	case "t", "T":
		// Toggle language
		mgr := i18n.GetManager()
		mgr.Toggle()
		return -3 // Refresh
	}

	return -1
}

const (
	ansiReset = "\033[0m"
	ansiGray  = "\033[90m"
	ansiGreen = "\033[1;32m"
	ansiWarn  = "\033[1;33m"
)

// menuLine is one rendered line of the menu plus the width it needs to be
// shown uncut (0 when it may be truncated).
type menuLine struct {
	text     string
	minWidth int
}

// View renders the selector centered on the screen. When the terminal is too
// small to hold the whole menu it shows a short notice instead.
func (s *BubbleTeaSelector) View() string {
	if s.width == 0 {
		return "Loading..."
	}

	lines, selRow, ok := s.compose()
	if !ok {
		s.trans = nil
		return strings.Join(lines, "\n")
	}
	if s.trans != nil {
		return s.transitionView(lines, selRow)
	}
	return strings.Join(lines, "\n")
}

// compose lays out the full menu screen, one string per terminal row, and
// returns the row of the selected entry. ok is false when the window is too
// small, in which case lines hold the notice instead.
func (s *BubbleTeaSelector) compose() (lines []string, selRow int, ok bool) {
	header, body, footer := s.headerLines(), s.bodyLines(), s.footerLines()
	fullFooterHeight := len(footer)
	if s.compact {
		footer = footer[len(footer)-1:]
	}
	needW := 0
	for _, part := range [][]menuLine{header, body, footer} {
		for _, l := range part {
			needW = max(needW, l.minWidth)
		}
	}
	// at least one blank row between the body and the header / footer
	needH := len(header) + len(body) + len(footer) + 2
	if s.width < needW || s.height < needH {
		return strings.Split(s.tooSmallView(needW, needH), "\n"), 0, false
	}

	// Center the menu using the full footer so opening a panel keeps it anchored.
	// Leave room below for the stage, a blank row, and the compact footer.
	const stageRows = 8
	free := s.height - len(header) - len(body) - len(footer)
	centered := (s.height - len(header) - len(body) - fullFooterHeight) / 2
	stageLimit := s.height - len(header) - len(body) - stageRows - 2
	above := max(1, min(centered, stageLimit))
	var texts []string
	for _, l := range header {
		texts = append(texts, l.text)
	}
	for i := 0; i < above; i++ {
		texts = append(texts, "")
	}
	selRow = len(texts) + s.selectedIdx
	for _, l := range body {
		texts = append(texts, l.text)
	}
	for i := 0; i < free-above; i++ {
		texts = append(texts, "")
	}
	for _, l := range footer {
		texts = append(texts, l.text)
	}
	return texts, selRow, true
}

func (s *BubbleTeaSelector) headerLines() []menuLine {
	const title = "AgentDeck"
	status := fmt.Sprintf((i18n.Text{En: "%d running · %d waiting", Zh: "%d 运行中 · %d 等待输入"}).Get(), s.running, s.waiting)
	sub := s.centerStyledText(core.VersionLabel()+" · "+status, ansiGray)
	if s.waiting > 0 {
		sub = s.centerStyledText(core.VersionLabel()+" · "+status, ansiWarn)
	}
	return []menuLine{
		{text: ""},
		{text: s.centerText(title), minWidth: calculateDisplayWidth(title) + 4},
		{text: sub},
		{text: s.horizontalLine()},
	}
}

func (s *BubbleTeaSelector) footerLines() []menuLine {
	desc := ""
	if s.selectedIdx >= 0 && s.selectedIdx < len(s.viewList) {
		view := s.viewList[s.selectedIdx]
		desc = view.DescZh
		if i18n.GetManager().IsEnglish() {
			desc = view.DescEn
		}
	}
	hint := (i18n.Text{En: "↑↓ Select · Enter Open · F1 Agents · T Language · Esc Exit", Zh: "↑↓ 选择 · Enter 打开 · F1 管理 Agent · T 语言 · Esc 退出"}).Get()
	if s.waiting > 0 {
		hint = (i18n.Text{En: "Tab Waiting pane · ↑↓ Select · Enter Open · F1 Agents · Esc Exit", Zh: "Tab 跳转等待窗口 · ↑↓ 选择 · Enter 打开 · F1 管理 Agent · Esc 退出"}).Get()
	}
	return []menuLine{
		{text: s.horizontalLine()},
		{text: s.centerText(desc)},
		{text: s.horizontalLine()},
		{text: s.centerText(hint)},
	}
}

// name returns the entry's label in the current language.
func entryName(v views.Metadata) string {
	if i18n.GetManager().IsEnglish() {
		return v.NameEn
	}
	return v.NameZh
}

// entryWidth is the width of the widest entry including its spinner prefix.
func (s *BubbleTeaSelector) entryWidth() int {
	w := 0
	for _, view := range s.viewList {
		w = max(w, calculateDisplayWidth("⠋ "+entryName(view)))
	}
	return w
}

// entryStartX is the common left edge of the menu entries.
func (s *BubbleTeaSelector) entryStartX() int {
	return max((s.width-s.entryWidth())/2, 2)
}

// MenuBounds returns the rectangle occupied by the actual menu entries.
func (s *BubbleTeaSelector) MenuBounds() image.Rectangle {
	_, row, ok := s.compose()
	if !ok {
		return image.Rectangle{}
	}
	x, y := s.entryStartX(), row-s.selectedIdx
	return image.Rect(x, y, x+s.entryWidth(), y+len(s.viewList))
}

func (s *BubbleTeaSelector) SelectedEntry() image.Rectangle {
	bounds := s.MenuBounds()
	if bounds.Empty() || s.selectedIdx < 0 || s.selectedIdx >= len(s.viewList) {
		return image.Rectangle{}
	}
	y := bounds.Min.Y + s.selectedIdx
	return image.Rect(bounds.Min.X, y, bounds.Min.X+2+calculateDisplayWidth(entryName(s.viewList[s.selectedIdx])), y+1)
}

// bodyLines are the menu entries, aligned on a common left edge.
func (s *BubbleTeaSelector) bodyLines() []menuLine {
	var lines []menuLine
	maxWidth := s.entryWidth()
	startX := s.entryStartX()

	for idx, view := range s.viewList {
		line := strings.Repeat(" ", startX)
		if idx == s.selectedIdx {
			line += fmt.Sprintf("%s%c %s%s", ansiGreen, s.spinner.GetFrame(), entryName(view), ansiReset)
		} else {
			line += "  " + entryName(view)
		}
		lines = append(lines, menuLine{line, maxWidth + 4})
	}
	return lines
}

// tooSmallView asks the user to enlarge the terminal, showing the current and
// required size.
func (s *BubbleTeaSelector) tooSmallView(needW, needH int) string {
	msg := []string{
		i18n.WindowTooSmall.Get(),
		"",
		fmt.Sprintf(i18n.WindowSizeNow.Get(), s.width, s.height),
		fmt.Sprintf(i18n.WindowSizeNeed.Get(), needW, needH),
		"",
		i18n.WindowTooSmallHint.Get(),
	}
	lines := make([]menuLine, len(msg))
	for i, m := range msg {
		color := ansiGray
		if i == 0 {
			color = ansiWarn
		}
		lines[i] = menuLine{text: s.centerStyledText(m, color)}
	}
	return s.vcenter(lines)
}

// vcenter pads the lines with blank rows above so they sit in the middle of
// the screen. Lines with a 0 minWidth are left to be cut by the terminal, so
// keep them on one row by never emitting more lines than the screen holds.
func (s *BubbleTeaSelector) vcenter(lines []menuLine) string {
	if len(lines) > s.height {
		lines = lines[:max(s.height, 0)]
	}
	texts := make([]string, len(lines))
	for i, l := range lines {
		texts[i] = l.text
	}
	top := (s.height - len(lines)) / 2
	return strings.Repeat("\n", top) + strings.Join(texts, "\n")
}

// centerText centers plain text, cutting it when wider than the screen so it
// never wraps onto a second row.
func (s *BubbleTeaSelector) centerText(text string) string {
	text = textwidth.Truncate(text, s.width-2)
	padding := max((s.width-calculateDisplayWidth(text))/2, 0)
	return strings.Repeat(" ", padding) + text
}

// centerStyledText centers text and wraps it in an ANSI color, padding by the
// visible width only.
func (s *BubbleTeaSelector) centerStyledText(text, color string) string {
	text = textwidth.Truncate(text, s.width-2)
	padding := max((s.width-calculateDisplayWidth(text))/2, 0)
	return strings.Repeat(" ", padding) + color + text + ansiReset
}

func (s *BubbleTeaSelector) horizontalLine() string {
	if s.width < 4 {
		return ""
	}
	return "  " + strings.Repeat("─", s.width-4)
}

// GetSelectedViewID 返回当前选中视图的 ID
func (s *BubbleTeaSelector) GetSelectedViewID() string {
	if s.selectedIdx >= 0 && s.selectedIdx < len(s.viewList) {
		return s.viewList[s.selectedIdx].ID
	}
	return ""
}
