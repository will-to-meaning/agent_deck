package codexchat

import "github.com/kira-peter/agent_deck/pkg/ui/textwidth"

// Each entry is the exclusive screen column of one visible draft rune.
type draftHitRow struct {
	x, y, start int
	ends        []int
}

func newDraftHitRow(x, y, start, cells int, text []rune) draftHitRow {
	row := draftHitRow{x: x, y: y, start: start}
	limit := x + cells
	for i := 0; i < len(text) && x < limit; i++ {
		x = min(limit, x+max(1, textwidth.StringWidth(displayDraft(text[i:i+1]))))
		row.ends = append(row.ends, x)
	}
	return row
}

func draftOffset(rows []draftHitRow, point transcriptPoint, inclusive bool) int {
	first, last := rows[0], rows[len(rows)-1]
	if point.y < first.y {
		return first.start
	}
	if point.y > last.y {
		return last.start + len(last.ends)
	}
	row := rows[point.y-first.y]
	for i, x := range row.ends {
		if point.x < x {
			if inclusive && point.x >= row.x {
				i++
			}
			return row.start + i
		}
	}
	return row.start + len(row.ends)
}

func (s transcriptSelection) draftRange(rows []draftHitRow) draftLine {
	first, last := s.limits()
	return draftLine{draftOffset(rows, first, false), draftOffset(rows, last, true)}
}

func (v *workspaceView) visitDraftSelection(highlight func(x, y int, glyph rune)) string {
	s := v.selection
	for _, hit := range v.paneHits {
		if hit.pane != s.pane || len(hit.draftRows) == 0 {
			continue
		}
		rows := hit.draftRows
		selection := s.draftRange(rows)
		start, end := selection.start, selection.end
		if start >= end {
			return ""
		}
		if highlight == nil {
			hit.pane.mu.Lock()
			defer hit.pane.mu.Unlock()
			if end <= len(hit.pane.draft) {
				return string(hit.pane.draft[start:end])
			}
			return ""
		}
		for _, row := range rows {
			x := row.x
			for i, right := range row.ends {
				if offset := row.start + i; offset >= start && offset < end {
					for col := x; col < right; {
						glyph, _, _, cells := v.screen.GetContent(col, row.y)
						highlight(col, row.y, glyph)
						col += max(1, cells)
					}
				}
				x = right
			}
		}
		break
	}
	return ""
}
