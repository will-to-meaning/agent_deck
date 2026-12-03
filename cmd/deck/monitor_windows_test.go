package main

import "testing"

func TestTerminalMonitorRestoresOnceThenRecordsUserMoves(t *testing.T) {
	tracker := terminalMonitorTracker{saved: "secondary", restoring: true}
	var moves, saves []string
	move := func(name string) { moves = append(moves, name) }
	save := func(name string) error { saves = append(saves, name); return nil }
	for _, current := range []string{"primary", "secondary", "secondary", "third", "third"} {
		if err := tracker.observe(current, true, move, save); err != nil {
			t.Fatal(err)
		}
	}
	if len(moves) != 1 || moves[0] != "secondary" || len(saves) != 1 || saves[0] != "third" {
		t.Fatalf("startup moves = %v; later writes = %v", moves, saves)
	}
}

func TestMissingTerminalMonitorDoesNotEraseRememberedDisplay(t *testing.T) {
	tracker := terminalMonitorTracker{saved: "unplugged", restoring: true}
	for _, allowMove := range []bool{true, true, false} {
		err := tracker.observe("primary", allowMove, func(string) {}, func(name string) error {
			t.Fatalf("fallback display should not replace the remembered monitor: %s", name)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestTerminalMonitorPlacementFitsSmallerDisplayAtNegativeCoordinates(t *testing.T) {
	from := terminalRect{0, 0, 1920, 1040}
	to := terminalRect{-1280, -48, 0, 672}
	if got := relocateTerminalRect(terminalRect{900, 600, 2500, 1600}, from, to); got != to {
		t.Fatalf("oversized window moved to %+v, want %+v", got, to)
	}
	if got := relocateTerminalRect(terminalRect{100, 50, 600, 350}, from, to); got != (terminalRect{-1180, 2, -680, 302}) {
		t.Fatalf("relative placement was lost: %+v", got)
	}
}
