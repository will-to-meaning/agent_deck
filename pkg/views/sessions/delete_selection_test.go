package sessions

import (
	"errors"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
)

type testDeleteSource struct {
	core.Source
	calls []string
}

func (s *testDeleteSource) CanDelete() bool { return true }
func (s *testDeleteSource) DeleteSession(record core.Session) error {
	s.calls = append(s.calls, record.ID)
	if record.ID == "failed" {
		return errors.New("test failure")
	}
	return nil
}

func TestDeleteMarkedSessionsAcrossFilter(t *testing.T) {
	src := &testDeleteSource{Source: core.NewClaudeDir(t.TempDir())}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 30)
	v := SessionsView{screen: screen, width: 100, height: 30, gapAt: -1, marked: map[sessionKey]bool{}}
	for _, id := range []string{"hidden", "failed", "cursor"} {
		s := historySession{Session: core.Session{ID: id, FirstPrompt: id}, source: src}
		v.sessions = append(v.sessions, s)
		if id != "cursor" {
			v.marked[s.key()] = true
		}
	}
	v.searchQuery = "cursor"
	v.rebuildDisplay()
	key := func(k tcell.Key) *tcell.EventKey { return tcell.NewEventKey(k, 0, 0) }
	screen.PostEvent(key(tcell.KeyEscape))
	v.handleListEvent(key(tcell.KeyDelete))
	if len(src.calls) != 0 || len(v.marked) != 2 {
		t.Fatal("cancel changed selection")
	}
	for _, k := range []tcell.Key{tcell.KeyDown, tcell.KeyEnter, tcell.KeyEscape} {
		screen.PostEvent(key(k))
	}
	v.handleListEvent(key(tcell.KeyDelete))
	if len(src.calls) != 2 || src.calls[0] != "hidden" || src.calls[1] != "failed" || len(v.marked) != 1 || !v.marked[v.sessions[0].key()] || v.sessions[1].ID != "cursor" {
		t.Fatalf("calls %v, remaining %v", src.calls, v.sessions)
	}
}
