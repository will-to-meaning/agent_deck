package main

import (
	"errors"
	"fmt"
	"image"
	"log"
	"math/rand"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/ui/robot"
	"github.com/kira-peter/agent_deck/pkg/ui/selector"
	"github.com/kira-peter/agent_deck/pkg/ui/transition"
	"github.com/kira-peter/agent_deck/pkg/views"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	"github.com/kira-peter/agent_deck/pkg/views/projects"
)

// tickMsg is sent on every tick to update animations
type tickMsg time.Time

// model represents the application state
type model struct {
	selector                  *selector.BubbleTeaSelector
	selectedViewID            string // 保存用户选择的视图 ID
	ready                     bool
	width                     int
	height                    int
	exitPopup                 *exitPopup
	robot                     robot.Design
	robotBlink                robot.Blink
	robotClosed               bool
	homeContext               image.Rectangle
	inlineMenus               []*homeMenu
	inlineRobot               *robotStage
	rootWire, childWire       homeWire
	robotMorph                homeMorph
	stageOpened, stageClosing time.Time
	homeAnimating             bool
	startupSpider             bool
	spiderFlight              homeSpiderFlight
	nextView                  views.View
	returnHomeID              string
	returnInline              homeReturn
}

// lastViewID remembers the view opened last, so the selector highlights it
// again when the user comes back from that view.
var lastViewID string

// returning is set when the selector is shown again after a view, so it opens
// with the page transition played backwards.
var returning bool

func initialModel() model {
	sel := selector.NewBubbleTeaSelector(homeEntries()...)
	sel.SetActivity(codexchat.Activity())
	sel.SelectByID(lastViewID)
	return model{
		selector: sel,
		ready:    false,
		robot:    robot.Load().Active(),
	}
}

func (m model) Init() tea.Cmd {
	return tickCmd(80 * time.Millisecond)
}

func tickCmd(interval time.Duration) tea.Cmd {
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// frameMsg drives the page transition at a smoother rate than the spinner.
type frameMsg time.Time

func frameCmd() tea.Cmd {
	return tea.Tick(16*time.Millisecond, func(t time.Time) tea.Msg {
		return frameMsg(t)
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.spiderFlight.departing {
			return m, nil
		}
		if !m.homeContext.Empty() {
			m.homeContext = image.Rectangle{}
			if msg.String() == "esc" {
				return m, nil
			}
		}
		if m.exitPopup != nil {
			_, running := codexchat.ExitStatus()
			switch m.exitPopup.handle(msg.String(), running) {
			case exitCancel:
				m.exitPopup = nil
			case exitWorkspace:
				codexchat.FocusForExit()
				m.selectedViewID = codexchat.ViewID
				return m, tea.Quit
			case exitConfirm:
				return m.beginExit(time.Now())
			}
			return m, nil
		}
		if m.selector.Animating() {
			if msg.String() == "ctrl+c" {
				m.selector.StopTransition()
				return m.requestExit()
			}
			return m, nil // ignore keys while the transition plays
		}
		if msg.String() == "f1" {
			return m.openHomeView(agentManagementID)
		}
		if m.inlineRobot != nil || len(m.inlineMenus) > 0 {
			return m.updateInline(msg.String())
		}
		switch msg.String() {
		case "tab":
			if codexchat.FocusWaiting() {
				m.selector.SelectByID(codexchat.ViewID)
				m.selectedViewID = codexchat.ViewID
				msg = tea.KeyMsg{Type: tea.KeyEnter}
			}
		}
		result := m.selector.HandleKey(msg)

		if result == -2 {
			return m.requestExit()
		} else if result >= 0 {
			return m.openHomeView(m.selector.GetSelectedViewID())
		}
		return m.animateHome(time.Now())

	case tea.MouseMsg:
		if m.spiderFlight.departing {
			return m, nil
		}
		return m.handleHomeMouse(msg)

	case tea.WindowSizeMsg:
		m.homeContext = image.Rectangle{}
		m.width = msg.Width
		m.height = msg.Height
		m.selector.SetSize(msg.Width, msg.Height)
		m.selector.SetCompact(m.inlineRobot != nil || len(m.inlineMenus) > 0 && m.width < 62)
		if !m.ready {
			m.ready = true
			// the view already closed the split onto the line; shrink it back
			if returning && m.selector.StartTransition(true) {
				returning = false
				return m, frameCmd()
			}
			returning = false
		}
		now := time.Now()
		if m.startupSpider && !homeRobotBounds(m.selector.MenuBounds()).Empty() {
			m.startupSpider = false
			if codexchat.MotionEnabled() {
				m.spiderFlight = homeSpiderFlight{duration: time.Duration(m.robot.Entrance.Duration) * time.Millisecond, started: now, from: spiderFlightEnd}
			}
		}
		return m.animateHome(now)

	case homeFrameMsg:
		m.homeAnimating = false
		return m.animateHome(time.Time(msg))

	case frameMsg:
		if !m.selector.TransitionDone() {
			return m, frameCmd()
		}
		if m.selectedViewID != "" {
			// stretch finished: hand the line frame to the view, which plays
			// the split while uncovering itself
			if lines, row, ok := m.selector.LineFrame(); ok {
				transition.Hand(&transition.Frame{Rows: transition.FromANSI(lines, m.width), Line: row})
			}
			return m, tea.Quit
		}
		return m, nil

	case tickMsg:
		m.robotClosed = m.robotBlink.Advance(time.Time(msg), codexchat.MotionEnabled())
		m.selector.SetActivity(codexchat.Activity())
		interval := 80 * time.Millisecond
		if m.exitPopup != nil {
			interval = m.exitPopup.refreshInterval(interval)
		}
		updated, frame := m.animateHome(time.Time(msg))
		return updated, tea.Batch(tickCmd(interval), frame)
	}

	return m, nil
}

func (m model) View() string {
	background := m.selector.View()
	if m.exitPopup == nil {
		return m.drawHomeRobot(background, time.Now())
	}
	open, running := codexchat.ExitStatus()
	return m.exitPopup.overlay(background, m.width, m.height, open, running)
}

func (m model) requestExit() (tea.Model, tea.Cmd) {
	m.selectedViewID = ""
	m.returnInline = homeReturn{}
	if open, _ := codexchat.ExitStatus(); open == 0 {
		return m.beginExit(time.Now())
	}
	m.exitPopup = newExitPopup()
	return m, nil
}

// The replacement process consumes this before starting any agent subprocesses.
const restartWorkspaceEnv = "AGENTDECK_RESTART_WORKSPACE"

func main() {
	if runDeck() {
		mode := "empty"
		if codexchat.HasSessions() {
			mode = "restore"
		}
		if err := os.Setenv(restartWorkspaceEnv, mode); err != nil {
			fmt.Fprintln(os.Stderr, "AgentDeck:", err)
			return
		}
		if err := restartDeck(); err != nil {
			fmt.Fprintln(os.Stderr, "AgentDeck:", err)
		}
	}
}

func restartWorkspaceStartupView() string {
	mode := os.Getenv(restartWorkspaceEnv)
	_ = os.Unsetenv(restartWorkspaceEnv)
	switch mode {
	case "restore":
		return codexchat.RestoreViewID
	case "empty":
		return codexchat.ViewID
	default:
		return ""
	}
}

func runDeck() (restart bool) {
	selectedViewID := restartWorkspaceStartupView()
	defer func() {
		if err := codexchat.Shutdown(); err != nil {
			fmt.Fprintln(os.Stderr, "AgentDeck:", err)
			restart = false
		}
	}()
	// Initialize random seed
	rand.Seed(time.Now().UnixNano())

	// Initialize configuration
	config := core.GetConfig()

	// Start when either agent's data folder exists; if the saved choice is
	// missing, fall back to the other one.
	claudeOK := core.SourceAvailable(core.SourceClaude)
	codexOK := core.SourceAvailable(core.SourceCodex)
	if !claudeOK && !codexOK {
		fmt.Printf("Error: neither Claude Code (%s) nor Codex (%s) data was found.\n",
			config.GetClaudeDir(), config.GetCodexDir())
		fmt.Println("Please run Claude Code or Codex at least once.")
		os.Exit(1)
	}
	if config.GetSource() == core.SourceCodex && !codexOK {
		_ = config.SetSource(core.SourceClaude)
	} else if config.GetSource() == core.SourceClaude && !claudeOK {
		_ = config.SetSource(core.SourceCodex)
	}

	// Initialize i18n with config language
	mgr := i18n.GetManager()
	if config.GetLanguage() == "zh" {
		mgr.SetLanguage(i18n.LanguageChinese)
	} else {
		mgr.SetLanguage(i18n.LanguageEnglish)
	}

	saveFullscreen := restoreFullscreen(config)
	defer saveFullscreen()

	// Main loop: selector -> view -> back to selector
	var back homeReturn
	startup := selectedViewID == ""
	for {
		var next views.View
		lastHomeID := selectedViewID
		if selectedViewID == "" {
			selectedViewID, next, lastHomeID, back = runSelector(back, startup)
			startup = false
		}
		if selectedViewID == "" {
			return false
		}
		lastViewID = lastHomeID
		if lastViewID == "" {
			lastViewID = selectedViewID
		}
		switch runView(selectedViewID, next) {
		case returnToSelector:
			selectedViewID = ""
		case restartApplication:
			return true
		default:
			return false
		}
	}
}

// runSelector returns the chosen view, including children opened from inline menus.
func runSelector(back homeReturn, startup bool) (string, views.View, string, homeReturn) {
	start := initialModel()
	start.startupSpider = startup && start.robot.Entrance.Available()
	start.inlineMenus = back.menus
	if back.robot {
		start.inlineRobot = newInlineRobot()
	}
	p := tea.NewProgram(
		start,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	finalModel, err := p.Run()
	if err != nil {
		log.Fatalf("Error: %v", err)
	}

	m := finalModel.(model)
	return m.selectedViewID, m.nextView, m.returnHomeID, m.returnInline
}

type viewResult uint8

const (
	exitApplication viewResult = iota
	returnToSelector
	restartApplication
)

func runView(viewID string, provided views.View) viewResult {
	// Initialize tcell screen
	raw, err := tcell.NewScreen()
	if err != nil {
		log.Fatalf("Failed to create screen: %v", err)
	}
	if err := raw.Init(); err != nil {
		log.Fatalf("Failed to initialize screen: %v", err)
	}
	defer raw.Fini()

	// The menu hands over the frame its transition ended on. While it is
	// set, the view draws into the buffer without showing, then the split
	// uncovers it.
	menu := transition.Take()
	if menu != nil {
		if w, h := raw.Size(); h != len(menu.Rows) || (h > 0 && w != len(menu.Rows[0])) {
			menu = nil // window changed size in between: skip the animation
		}
	}
	screen := &transition.Offscreen{Screen: raw, Hold: menu != nil}

	screen.SetStyle(tcell.StyleDefault.
		Background(tcell.ColorBlack).
		Foreground(tcell.ColorWhite))
	if menu != nil {
		// keep the line on screen while the view loads
		transition.ShowLine(screen.Screen, menu)
	} else {
		screen.Clear()
	}

	// Load the view
	view := provided
	if view == nil {
		switch viewID {
		case codexchat.RestoreViewID:
			view = codexchat.NewRestoredWorkspace()
			viewID, lastViewID = codexchat.ViewID, codexchat.ViewID
		case agentManagementID:
			view = agentChooser(viewID)
		case robotStageID:
			view = &robotStage{}
		default:
			view, err = views.GetRegistry().Get(viewID)
		}
	}
	if err != nil {
		raw.Fini()
		fmt.Printf("Error loading view: %v\n", err)
		return exitApplication
	}

	if err := view.Init(screen); err != nil {
		raw.Fini()
		fmt.Printf("Error initializing view: %v\n", err)
		return exitApplication
	}

	// View event loop
	view.Render()
	if menu != nil {
		frame := transition.Capture(raw)
		screen.Hold = false
		transition.Open(raw, menu, frame)
	}
	var parents []views.View
	for {
		ev := screen.PollEvent()
		if ev == nil {
			view.Cleanup()
			return exitApplication
		}
		var err error
		if key, ok := ev.(*tcell.EventKey); ok && key.Key() == tcell.KeyCtrlC && viewID != codexchat.ViewID {
			err = errors.New("quit")
		} else {
			err = view.HandleEvent(ev)
		}
		var sessionPage codexchat.SessionPageRequest
		var projectPage codexchat.ProjectPageRequest
		var next, returnTo views.View
		var page homePageRequest
		switch {
		case errors.As(err, &page):
			next, returnTo = page.view, view
		case errors.As(err, &sessionPage):
			next = projects.NewAgentProjectsView(sessionPage.Kind, sessionPage.Home)
			returnTo = sessionPage.ReturnTo
		case errors.As(err, &projectPage):
			source, path, pickErr := pickSession(screen, projectPage.Kind, projectPage.Home)
			err = pickErr
			if path != "" {
				next = codexchat.NewSessionWorkspace(path, source)
				if viewID != codexchat.ViewID {
					returnTo = view
				}
			} else if err == nil && projectPage.ReturnTo != nil && projectPage.ReturnTo != view {
				next, returnTo = projectPage.ReturnTo, view
			}
		case err != nil && err.Error() == "back" && len(parents) > 0:
			next = parents[len(parents)-1]
			parents = parents[:len(parents)-1]
		}
		if next != nil {
			if returnTo != nil {
				// A workspace opened on this page's screen may have requested
				// a second page. Keep both return destinations.
				if returnTo != view {
					parents = append(parents, view)
				}
				parents = append(parents, returnTo)
			}
			view.Cleanup()
			if err := next.Init(screen); err != nil {
				raw.Fini()
				fmt.Printf("Error opening %s: %v\n", next.Metadata().ID, err)
				return returnToSelector
			}
			view = next
			viewID = next.Metadata().ID
			menu = nil
			view.Render()
			continue
		}

		if err != nil {
			if errors.Is(err, codexchat.ErrRestartDeck) {
				view.Cleanup()
				return restartApplication
			} else if err.Error() == "back" {
				// Return to selector: close the split over the view first
				closeOver(screen, view, menu)
				view.Cleanup()
				return returnToSelector
			} else if err.Error() == "quit" {
				switch confirmExitOnScreen(screen, view) {
				case exitConfirm:
					view.Cleanup()
					playHomeSpiderDeparture(raw)
					return exitApplication
				case exitWorkspace:
					parents = nil
					codexchat.FocusForExit()
					if viewID != codexchat.ViewID {
						view.Cleanup()
						view, err = views.GetRegistry().Get(codexchat.ViewID)
						if err != nil {
							fmt.Printf("Error opening workspace: %v\n", err)
							return returnToSelector
						}
						if err := view.Init(screen); err != nil {
							fmt.Printf("Error opening workspace: %v\n", err)
							return returnToSelector
						}
						viewID, lastViewID, menu = codexchat.ViewID, codexchat.ViewID, nil
					}
				}
			}
			// Other errors: continue
		}

		view.Render()
	}
}

// closeOver plays the split backwards over the view, ending on the line the
// menu then shrinks into its entry. The menu backdrop outside the lines is the
// frame the menu handed over; without one (or after a resize) there is no
// animation and the menu plays nothing either.
func closeOver(screen *transition.Offscreen, view views.View, menu *transition.Frame) {
	w, h := screen.Size()
	if menu == nil || h != len(menu.Rows) || (h > 0 && w != len(menu.Rows[0])) {
		returning = false
		return
	}
	screen.Hold = true
	view.Render()
	frame := transition.Capture(screen.Screen)
	screen.Hold = false
	transition.Close(screen.Screen, menu, frame)
	returning = true
}
