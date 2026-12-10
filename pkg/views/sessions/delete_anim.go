package sessions

import (
	"github.com/kira-peter/agent_deck/pkg/ui/rowfx"
)

const listStartY = 7

// selectedRowY is the screen row of the selected session after a render.
func (v *SessionsView) selectedRowY() int {
	if v.src == nil {
		for row, r := range v.historyRows {
			if !r.heading && r.index == v.selectedIdx {
				return listStartY + row
			}
		}
	}
	return listStartY + v.selectedIdx - v.scrollOffset
}

// animateShot plays the delete shot across screen row y.
func (v *SessionsView) animateShot(y int) { rowfx.Shot(v.screen, y) }

// animateSlide closes the gap left at visible row gap. Call it after the
// session has been removed from the list.
func (v *SessionsView) animateSlide(gap int) {
	rowfx.Slide(gap, v.listRows(), func(at int) { v.gapAt = at }, func() { v.Render() })
}

// listRows is how many sessions the list shows at the current size.
func (v *SessionsView) listRows() int {
	if v.drawers != nil {
		return len(v.historyRows)
	}
	if v.src == nil {
		return len(v.historyViewport(maxListRows(v.height)))
	}
	return min(maxListRows(v.height), len(v.displayedSessions)-v.scrollOffset)
}
