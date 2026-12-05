package main

import (
	"image"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
)

func robotText(en, zh string) string { return (i18n.Text{En: en, Zh: zh}).Get() }

func (m model) openHomeView(id string) (tea.Model, tea.Cmd) {
	m.selector.SelectByID(id)
	m.selectedViewID = ""
	m.homeContext = image.Rectangle{}
	m.inlineMenus, m.inlineRobot = nil, nil
	m.stageOpened, m.stageClosing = time.Time{}, time.Time{}
	switch id {
	case newSessionID, agentManagementID:
		menu := agentChooser(id).(*homeMenu)
		menu.selected = 0
		m.inlineMenus = []*homeMenu{menu}
	case robotStageID:
		m.inlineRobot = newInlineRobot()
		m.stageOpened = time.Now()
		m.inlineRobot.shine = m.stageOpened.Add(stageEntranceTime)
	default:
		return m.launchHomeView(id, nil)
	}
	return m.animateHome(time.Now())
}

func (m model) handleHomeMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.exitPopup != nil || m.selector.Animating() || msg.Action != tea.MouseActionPress {
		return m, nil
	}
	point := image.Pt(msg.X, msg.Y)
	if msg.Button == tea.MouseButtonRight {
		w, h := min(m.width, 22), 4
		if w < 8 || m.height < h {
			return m, nil
		}
		x, y := min(max(point.X, 0), m.width-w), min(max(point.Y, 0), m.height-h)
		m.homeContext = image.Rect(x, y, x+w, y+h)
		return m, nil
	}
	if msg.Button == tea.MouseButtonLeft && !m.homeContext.Empty() {
		if point.In(m.homeContext) {
			switch point.Y - m.homeContext.Min.Y {
			case 1:
				return m.openHomeView(m.selector.GetSelectedViewID())
			case 2:
				return m.openHomeView(robotStageID)
			}
		}
		m.homeContext = image.Rectangle{}
	}
	return m, nil
}

func (m model) drawHomeRobot(background string, now time.Time) string {
	if m.robot.ID == "" || m.selector.Animating() {
		return background
	}
	lines := strings.Split(background, "\n")
	area := image.Rect(0, 0, m.width, len(lines))
	if area.Empty() {
		return background
	}
	panel := newHomePanel(area, lines)
	if !m.homeContext.Empty() && m.homeContext.In(area) {
		menu := m.homeContext
		width := menu.Dx() - 2
		edge := strings.Repeat("─", width)
		rows := []string{"┌" + edge + "┐",
			"│" + homeContextLabel(robotText("Open selected", "打开所选项"), width) + "│",
			"│" + homeContextLabel(robotText("Robot Stage", "机器人展台"), width) + "│",
			"└" + edge + "┘"}
		style := tcell.StyleDefault.Foreground(tcell.NewHexColor(0xf9ae8c)).Background(tcell.NewHexColor(0x201b18))
		for i, line := range rows {
			drawStageText(panel, menu.Min.X, menu.Min.Y+i, line, style)
		}
		at := robot.Beside(area, menu)
		if !at.Empty() {
			robot.DrawUniform(panel, at, area, m.robot, m.robotClosed, tcell.ColorDefault)
		}
		return strings.Join(panel.rows(), "\n")
	}
	menu := m.selector.MenuBounds()
	at := homeRobotBounds(menu)
	if !at.Empty() && at.In(area) {
		if step := m.spiderFlight.step(now); m.spiderFlight.departing || step > 0 {
			drawPackMotion(panel, area, area, at, m.robot, step, !m.spiderFlight.departing, true, tcell.ColorDefault)
		} else {
			m.drawHomeMascot(panel, at, menu, now)
		}
	}
	root, rootLength, _ := m.rootWire.trace(now)
	drawHomeWire(panel, root, rootLength)
	if m.inlineRobot == nil {
		child, childLength, _ := m.childWire.trace(now)
		drawHomeWire(panel, child, childLength)
	}
	m.drawInline(panel, now)
	return strings.Join(panel.rows(), "\n")
}

const homeWireMinimum = 2

func robotRightEdge(d robot.Design, width, height int) int {
	row := height / 2
	cells := d.Cells(width, height, false, tcell.ColorDefault)
	for x := width - 1; x >= 0; x-- {
		if index := row*width + x; index < len(cells) && cells[index].Glyph != 0 {
			return x + 1
		}
	}
	return width
}

func (m model) homeRobotDesign() robot.Design {
	if m.robotMorph.target.ID != "" {
		return m.robotMorph.target
	}
	return m.robot
}

func (m model) homeWireOrigin(bounds image.Rectangle) image.Point {
	edge := robotRightEdge(m.homeRobotDesign(), bounds.Dx(), bounds.Dy())
	return image.Pt(bounds.Min.X+edge, bounds.Min.Y+bounds.Dy()/2)
}

func homeRobotBounds(menu image.Rectangle) image.Rectangle {
	// Reserve the wire clearance against the canvas, even for a narrow silhouette.
	available := menu.Min.X - 1 - 2*homeWireMinimum
	width := min(robot.Width, available)
	if menu.Empty() || width < 4 {
		return image.Rectangle{}
	}
	height := robot.UniformRows(width)
	center := (7*menu.Min.X + 4) / 8
	x := max(0, min(center-width/2, available-width))
	y := menu.Min.Y + (menu.Dy()-height)/2
	return image.Rect(x, y, x+width, y+height)
}

func balancedHomeRoute(start, end image.Point) []image.Point {
	distance := end.X - start.X
	if distance < 2*homeWireMinimum {
		return nil
	}
	// An odd gap uses one lead-in cell at the robot edge before the equal spans.
	bend := end.X - distance/2
	return homeRoute(start, image.Pt(bend, start.Y), image.Pt(bend, end.Y), end)
}

func homeContextLabel(label string, width int) string {
	return textwidth.PadRight(" "+textwidth.Truncate(label, width-1), width)
}
