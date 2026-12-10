package sessions

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"github.com/kira-peter/agent_deck/pkg/i18n"
	"github.com/kira-peter/agent_deck/pkg/ui/textwidth"
	"github.com/kira-peter/agent_deck/pkg/views/codexchat"
)

type projectDrawers struct {
	action, heading bool
	expanded        map[string]bool
	offsets         map[string]int
	top             int
	transitions     map[string]drawerMotion
	frame           *time.Timer
}

type drawerMotion struct {
	from, to float64
	at       time.Time
}

func (m drawerMotion) phase(now time.Time) float64 {
	t := min(1.0, max(0.0, now.Sub(m.at).Seconds()/0.22))
	return m.from + (m.to-m.from)*t*t*(3-2*t)
}

func (d *projectDrawers) setOpen(key string, open bool) {
	if open == d.expanded[key] {
		return
	}
	now := time.Now()
	from, to := 1.0, 0.0
	if open {
		from, to = 0, 1
	}
	if m, ok := d.transitions[key]; ok {
		from = m.phase(now)
	}
	d.expanded[key] = open
	if codexchat.MotionEnabled() {
		if d.transitions == nil {
			d.transitions = make(map[string]drawerMotion)
		}
		d.transitions[key] = drawerMotion{from, to, now}
	}
}

func (v *SessionsView) groupBounds() (first, end int) {
	first = v.selectedIdx
	for first > 0 && v.sameProject(first-1, first) {
		first--
	}
	return first, first + v.historyCounts[core.ProjectKey(v.displayedSessions[first].ProjectPath)]
}

func (v *SessionsView) drawerKey(ev *tcell.EventKey) (bool, error) {
	d := v.drawers
	key := ev.Key()
	n := len(v.displayedSessions)
	if key == tcell.KeyF5 || d.action && key == tcell.KeyEnter {
		src := v.origin
		if src == nil {
			src = core.CurrentSource()
		}
		return true, codexchat.ProjectPageRequest{Home: src.Dir(), Kind: src.Kind(), ReturnTo: v}
	}
	if key == tcell.KeyF6 || key == tcell.KeyF7 {
		for group := range v.historyCounts {
			d.setOpen(group, key == tcell.KeyF6)
		}
		if n > 0 && !d.action && key == tcell.KeyF7 {
			v.selectedIdx, _ = v.groupBounds()
			d.heading = true
		}
		return true, nil
	}
	if n == 0 {
		d.action = true
	}
	down := key == tcell.KeyDown || ev.Rune() == 'j'
	up := key == tcell.KeyUp || ev.Rune() == 'k'
	if d.action {
		if down && n > 0 {
			d.action = false
			d.heading = true
			v.selectedIdx = 0
		}
	} else if n > 0 {
		first, end := v.groupBounds()
		group := core.ProjectKey(v.displayedSessions[first].ProjectPath)
		switch {
		case d.heading && (key == tcell.KeyEnter || key == tcell.KeyRight || key == tcell.KeyLeft):
			d.setOpen(group, key == tcell.KeyRight || key == tcell.KeyEnter && !d.expanded[group])
			return true, nil
		case down:
			if d.heading && d.expanded[group] {
				d.heading = false
				v.selectedIdx = first
			} else if !d.heading && v.selectedIdx+1 < end {
				v.selectedIdx++
			} else if end < n {
				v.selectedIdx = end
				d.heading = true
			}
		case up:
			if !d.heading && v.selectedIdx > first {
				v.selectedIdx--
			} else if !d.heading {
				d.heading = true
			} else if first == 0 {
				d.action = true
			} else {
				v.selectedIdx = first - 1
				prev, _ := v.groupBounds()
				d.heading = !d.expanded[core.ProjectKey(v.displayedSessions[prev].ProjectPath)]
				if d.heading {
					v.selectedIdx = prev
				}
			}
		case !d.heading && key == tcell.KeyLeft:
			d.heading = true
			v.selectedIdx = first
			return true, nil
		}
	}
	if up || down {
		return true, nil
	}
	if key == tcell.KeyEnter && !d.action && !d.heading && len(v.marked) > 0 {
		return true, v.handleListEvent(tcell.NewEventKey(tcell.KeyF4, 0, 0))
	}
	if d.heading || d.action {
		switch key {
		case tcell.KeyDelete, tcell.KeyF4:
			return len(v.marked) == 0, nil
		case tcell.KeyF2:
			return true, nil
		case tcell.KeyRune:
			switch ev.Rune() {
			case ' ', 'a', 'A':
				return true, nil
			case 'd', 'D':
				return len(v.marked) == 0, nil
			}
		}
	}
	return false, nil
}

func middleTitle(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if textwidth.StringWidth(s) <= w {
		return s
	}
	// Truncate may append its own ellipsis; build both ends in terminal cells.
	var head strings.Builder
	chars := []rune(s)
	used := 0
	for _, r := range chars {
		size := textwidth.StringWidth(string(r))
		if used+size > (w-1)/2 {
			break
		}
		head.WriteRune(r)
		used += size
	}
	remain := w - 1 - used
	start := len(chars)
	for start > 0 {
		size := textwidth.StringWidth(string(chars[start-1]))
		if size > remain {
			break
		}
		remain -= size
		start--
	}
	return head.String() + "…" + string(chars[start:])
}

func (v *SessionsView) drawProjects() {
	d := v.drawers
	normal := v.st(tcell.StyleDefault.Foreground(tcell.ColorWhite))
	accent := v.st(tcell.StyleDefault.Foreground(tcell.ColorLightGreen).Bold(true))
	muted := v.st(tcell.StyleDefault.Foreground(tcell.ColorGray))
	actionStyle := normal
	if d.action {
		actionStyle = accent
	}
	v.drawText(tableX, 4, (i18n.Text{En: "+ Start new session", Zh: "+ 开启新会话"}).Get(), actionStyle)
	v.drawHorizontalLine(5)
	type row struct {
		index        int
		header, more bool
	}
	var rows []row
	focus := 0
	height := max(1, v.height-listStartY-4)
	limit := core.VisibleRows(max(1, height-2))
	for i := 0; i < len(v.displayedSessions); {
		key := core.ProjectKey(v.displayedSessions[i].ProjectPath)
		count := v.historyCounts[key]
		if count <= 0 {
			break
		}
		if !d.action && d.heading && v.selectedIdx >= i && v.selectedIdx < i+count {
			focus = len(rows)
		}
		rows = append(rows, row{index: i, header: true})
		visible := min(count, limit)
		if m, ok := d.transitions[key]; ok {
			now := time.Now()
			if now.Sub(m.at) >= 220*time.Millisecond || !codexchat.MotionEnabled() {
				delete(d.transitions, key)
			} else {
				visible = int(math.Round(float64(visible) * m.phase(now)))
			}
		}
		_, moving := d.transitions[key]
		if d.expanded[key] || moving {
			off := min(d.offsets[key], max(0, count-limit))
			if !d.heading && !d.action && v.selectedIdx >= i && v.selectedIdx < i+count {
				cursor := v.selectedIdx - i
				off = max(0, min(off, cursor), cursor-limit+1)
			}
			d.offsets[key] = off
			for j := off; j < min(count, off+visible); j++ {
				if !d.heading && v.selectedIdx == i+j {
					focus = len(rows)
				}
				rows = append(rows, row{index: i + j})
			}
			if off+limit < count && visible == limit {
				rows = append(rows, row{more: true})
			}
		}
		i += count
	}
	if d.frame != nil {
		d.frame.Stop()
		d.frame = nil
	}
	if len(d.transitions) > 0 {
		screen := v.screen
		d.frame = time.AfterFunc(24*time.Millisecond, func() { _ = screen.PostEvent(tcell.NewEventInterrupt(nil)) })
	}
	d.top = max(0, min(d.top, focus, max(0, len(rows)-height)), focus-height+1)
	opened := map[core.Source]map[string]bool{}
	v.historyRows = nil
	for k := d.top; k < min(len(rows), d.top+height); k++ {
		r := rows[k]
		y := listStartY + k - d.top
		v.historyRows = append(v.historyRows, historyListRow{index: r.index, heading: r.header || r.more})
		if r.more {
			v.drawText(tableX+4, y, "…", muted)
			continue
		}
		rec := v.displayedSessions[r.index]
		style := normal
		if !d.action && k == focus {
			style = accent
		}
		if r.header {
			key := core.ProjectKey(rec.ProjectPath)
			arrow := "▸"
			if d.expanded[key] {
				arrow = "▾"
			}
			title := fmt.Sprintf("%s %s (%d)  %s", arrow, filepath.Base(rec.ProjectPath), v.historyCounts[key], rec.ProjectPath)
			v.drawText(tableX, y, middleTitle(title, v.width-tableX-2), style)
			continue
		}
		ids := opened[rec.source]
		if ids == nil {
			ids = codexchat.OpenSessionIDs(rec.source)
			opened[rec.source] = ids
		}
		if ids[rec.ID] {
			v.drawText(tableX-1, y, "●", accent)
		}
		if v.marked[rec.key()] {
			v.drawText(tableX-3, y, "✓", accent)
		}
		model := rec.Model
		if model == "" {
			model = "—"
		}
		prefix := "  " + rec.source.Kind().Label() + " · " + model + "  "
		prompt := strings.Join(strings.Fields(rec.FirstPrompt), " ")
		if prompt == "" {
			prompt = rec.ID
		}
		v.drawText(tableX, y, textwidth.Truncate(prefix+middleTitle(prompt, v.width-tableX-textwidth.StringWidth(prefix)-2), max(1, v.width-tableX-2)), style)
	}
}
