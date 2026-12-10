package projects

import (
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
	"math"
	"slices"
	"strconv"
	"time"
)

type sessionDrawer struct {
	list    []core.Session
	open    bool
	offset  int
	from    float64
	changed time.Time
}

func (d *sessionDrawer) phase(now time.Time) float64 {
	target := 0.
	if d.open {
		target = 1
	}
	if !codexchat.MotionEnabled() {
		return target
	}
	t := min(1., max(0., now.Sub(d.changed).Seconds()/.2))
	return d.from + (target-d.from)*t*t*(3-2*t)
}

func (v *ProjectsView) drawer(i int) *sessionDrawer {
	p := v.projects[i]
	return v.drawers[string(v.src.Kind())+"\x00"+v.src.Dir()+"\x00"+p.Path]
}
func (v *ProjectsView) setDrawer(i int, open bool) {
	p := v.projects[i]
	key := string(v.src.Kind()) + "\x00" + v.src.Dir() + "\x00" + p.Path
	d := v.drawers[key]
	if d == nil {
		if !open {
			return
		}
		d = &sessionDrawer{list: v.loadProjectSessions(p)}
		v.drawers[key] = d
	}
	if open != d.open {
		now := time.Now()
		d.from = d.phase(now)
		d.open = open
		d.changed = now
	}
}

func (v *ProjectsView) treeKey(k *tcell.EventKey) (bool, error) {
	i := v.selectedIdx
	if k.Key() == tcell.KeyF6 {
		expand := false
		for j := range v.projects {
			if d := v.drawer(j); d == nil || !d.open {
				expand = true
				break
			}
		}
		for j := range v.projects {
			v.setDrawer(j, expand)
		}
		if !expand {
			v.child = -1
		}
		return true, nil
	}
	if k.Key() == tcell.KeyF4 && len(v.marked) > 0 || k.Key() == tcell.KeyEnter && v.child >= 0 && len(v.marked) > 0 {
		targets := v.marked
		v.marked = nil
		err := codexchat.OpenSessionTargets(v.screen, targets)
		v.width, v.height = v.screen.Size()
		return true, err
	}
	if i < 0 || i >= len(v.projects) {
		if k.Key() == tcell.KeyEnter {
			return true, codexchat.ProjectPageRequest{Kind: v.src.Kind(), Home: v.src.Dir(), ReturnTo: v}
		}
		return false, nil
	}
	d := v.drawer(i)
	if v.child >= 0 && (d == nil || v.child >= len(d.list)) {
		v.child = -1
	}
	switch {
	case k.Key() == tcell.KeyDown || k.Rune() == 'j':
		if d != nil && d.open && v.child+1 < len(d.list) {
			v.child++
		} else if i+1 < len(v.projects) {
			v.selectedIdx++
			v.child = -1
		}
	case k.Key() == tcell.KeyUp || k.Rune() == 'k':
		if v.child >= 0 {
			v.child--
		} else {
			v.selectedIdx--
			if v.selectedIdx >= 0 {
				prev := v.drawer(v.selectedIdx)
				if prev != nil && prev.open {
					v.child = len(prev.list) - 1
				}
			}
		}
	case k.Key() == tcell.KeyLeft:
		v.child = -1
		v.setDrawer(i, false)
	case k.Key() == tcell.KeyRight:
		v.setDrawer(i, true)
	case k.Key() == tcell.KeyEnter && v.child < 0:
		v.setDrawer(i, d == nil || !d.open)
	case v.child >= 0:
		s := d.list[v.child]
		switch {
		case k.Key() == tcell.KeyEnter || k.Key() == tcell.KeyF2:
			return true, v.openAgent(v.projects[i].Path, &s, k.Key() == tcell.KeyF2)
		case k.Rune() == ' ':
			j := v.markIndex(s.ID)
			if j >= 0 {
				v.marked = slices.Delete(v.marked, j, j+1)
			} else {
				v.marked = append(v.marked, codexchat.SessionTarget{Source: v.src, Session: s})
			}
		case k.Rune() == 'd' || k.Rune() == 'D':
			return true, nil
		default:
			return false, nil
		}
	default:
		return false, nil
	}
	return true, nil
}

func (v *ProjectsView) markIndex(id string) int {
	return slices.IndexFunc(v.marked, func(t codexchat.SessionTarget) bool {
		return t.Source.Kind() == v.src.Kind() && t.Source.Dir() == v.src.Dir() && t.Session.ID == id
	})
}

func drawerSummary(s string, w int) string {
	w = min(80, w)
	if w <= 0 {
		return ""
	}
	if textwidth.StringWidth(s) <= w {
		return s
	}
	chars := []rune(s)
	left, right := 0, len(chars)
	used := 0
	for left < len(chars) {
		n := textwidth.StringWidth(string(chars[left]))
		if used+n > (w-1)/2 {
			break
		}
		used += n
		left++
	}
	for right > left {
		n := textwidth.StringWidth(string(chars[right-1]))
		if used+n >= w {
			break
		}
		used += n
		right--
	}
	return string(chars[:left]) + "…" + string(chars[right:])
}

func drawerTokens(n int64) string {
	units := [...]string{"", "K", "M", "B", "T", "P", "E"}
	value := float64(n)
	i := 0
	for value >= 999.95 && i < len(units)-1 {
		value /= 1000
		i++
	}
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64) + units[i]
}

func (v *ProjectsView) drawProjectTree(height int) {
	type slot struct{ project, child int }
	var rows []slot
	focus := 0
	moving := false
	now := time.Now()
	limit := core.GetConfig().GetDisplay().DrawerSessions
	if limit < 1 {
		limit = 5
	}
	for i := range v.projects {
		if i == v.selectedIdx {
			focus = len(rows)
		}
		rows = append(rows, slot{i, -1})
		d := v.drawer(i)
		if d == nil {
			continue
		}
		phase := d.phase(now)
		if codexchat.MotionEnabled() && now.Sub(d.changed) < 200*time.Millisecond {
			moving = true
		}
		if i == v.selectedIdx && v.child >= 0 {
			d.offset = max(0, min(d.offset, v.child), v.child-limit+1)
		}
		n := int(math.Round(phase * float64(min(limit, len(d.list)))))
		for j := d.offset; j < min(len(d.list), d.offset+n); j++ {
			if i == v.selectedIdx && j == v.child {
				focus = len(rows)
			}
			rows = append(rows, slot{i, j})
		}
		if phase == 1 && d.offset+limit < len(d.list) {
			rows = append(rows, slot{i, -2})
		}
	}
	open := codexchat.OpenSessionColors(v.src)
	if (moving || len(open) > 0) && v.drawerFrame == nil {
		screen := v.screen
		delay := 500 * time.Millisecond
		if moving {
			delay = 24 * time.Millisecond
		}
		v.drawerFrame = time.AfterFunc(delay, func() { _ = screen.PostEvent(tcell.NewEventInterrupt(nil)) })
	}
	height = max(1, height)
	v.scrollOffset = max(0, min(v.scrollOffset, focus, max(0, len(rows)-height)), focus-height+1)
	v.focusedRow = focus - v.scrollOffset
	for k := v.scrollOffset; k < min(len(rows), v.scrollOffset+height); k++ {
		r := rows[k]
		y := projectListY + k - v.scrollOffset
		if v.gapAt >= 0 && k-v.scrollOffset >= v.gapAt {
			y++
			if y >= projectListY+height {
				break
			}
		}
		d := v.drawer(r.project)
		style := v.st(tcell.StyleDefault.Foreground(tcell.ColorGray))
		if r.child == -1 {
			v.drawProjectRow(r.project, y, k == focus && v.selectedIdx >= 0 && v.child < 0)
			arrow := "▸"
			if d != nil && d.open {
				arrow = "▾"
			}
			v.drawText(2, y, arrow, style)
			continue
		}
		if r.child == -2 {
			v.drawText(9, y, "└─────…", style)
			continue
		}
		s := d.list[r.child]
		branch := "├─────"
		if r.child == len(d.list)-1 {
			branch = "└─────"
		}
		v.drawText(9, y, branch, style)
		style = v.st(tcell.StyleDefault.Foreground(tcell.ColorSilver))
		if k == focus {
			style = v.st(tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorLightGreen))
			v.fillSelection(15, v.width-1, y, style)
		}
		if color, ok := open[s.ID]; ok {
			v.drawText(7, y, "●", v.st(tcell.StyleDefault.Foreground(color)))
		}
		if v.markIndex(s.ID) >= 0 {
			v.drawText(5, y, "✓", v.st(tcell.StyleDefault.Foreground(tcell.ColorLightCyan)))
		}
		model := s.Model
		if model == "" {
			model = "—"
		}
		prefix := v.src.Kind().Label() + " · " + model + "  "
		stamp := "—"
		if !s.LastMessage.IsZero() {
			stamp = s.LastMessage.Local().Format("01-02 15:04")
		}
		meta := fmt.Sprintf("%6s tok", drawerTokens(s.Tokens))
		right := max(0, v.width-1-len(meta))
		if right >= 39 {
			right -= 14
			v.drawText(right, y, fmt.Sprintf("%11s · ", stamp), style)
		}
		bodyWidth := max(0, right-16)
		body := prefix + drawerSummary(promptOneLine(s.FirstPrompt), bodyWidth-textwidth.StringWidth(prefix))
		if bodyWidth > 0 {
			v.drawText(15, y, textwidth.Truncate(body, bodyWidth), style)
		}
		v.drawText(max(0, v.width-1-len(meta)), y, meta, style)
	}
}
