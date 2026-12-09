package sessions

import (
	"github.com/kira-peter/agent_deck/pkg/core"
	"testing"
)

func TestHistoryViewportPinsProjectAndKeepsSelectionVisible(t *testing.T) {
	v := &SessionsView{}
	for _, path := range []string{"a", "a", "a", "a", "b", "c"} {
		v.displayedSessions = append(v.displayedSessions, historySession{Session: core.Session{ProjectPath: path}})
	}
	for _, height := range []int{1, 2, 3, 4, 5, 7} {
		for _, index := range []int{0, 1, 2, 3, 4, 5, 4, 2, 0} {
			v.selectedIdx = index
			rows := v.historyViewport(height)
			found := false
			for j, r := range rows {
				if r.heading && (j+1 == len(rows) || rows[j+1].index != r.index) {
					t.Fatalf("orphan heading %+v", rows)
				}
				if !r.heading && r.index == index {
					found = true
				}
			}
			if !found || len(rows) > height || height > 1 && !rows[0].heading {
				t.Fatalf("height %d selection %d: %+v", height, index, rows)
			}
		}
	}
}
