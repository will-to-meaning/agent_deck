package main

import (
	"github.com/gdamore/tcell/v2"
	"github.com/kira-peter/agent_deck/pkg/core"
	"testing"
)

func TestSessionLauncherCancelAndStartAtDrive(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(84, 28)
	press := func(keys ...tcell.Key) {
		for _, k := range keys {
			if err := s.PostEvent(tcell.NewEventKey(k, 0, 0)); err != nil {
				t.Fatal(err)
			}
		}
	}
	press(tcell.KeyEnter, tcell.KeyLeft, tcell.KeyEscape)
	if src, path, err := pickSession(s, core.SourceCodex, ""); err != nil || src != nil || path != "" {
		t.Fatalf("cancel: %v %q %v", src, path, err)
	}
	press(tcell.KeyDown, tcell.KeyEnter, tcell.KeyEnter)
	if src, path, err := pickSession(s, core.SourceCodex, ""); err != nil || src == nil || src.Kind() != core.SourceClaude || path == "" {
		t.Fatalf("launch: %v %q %v", src, path, err)
	}
	if launcherPhase(0) != 0 || launcherPhase(1) != 1 || launcherPhase(.5) != .5 {
		t.Fatal("animation phase")
	}
}
