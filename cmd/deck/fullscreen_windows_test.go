package main

import "testing"

func TestRestoreWaitsForForegroundAndObservedState(t *testing.T) {
	full := true
	tracker := fullscreenTracker{saved: &full, restoring: true}
	focused := false
	attempts, writes := 0, 0
	request := func() bool {
		if focused {
			attempts++
		}
		return focused
	}
	save := func(v bool) error {
		writes++
		if v {
			t.Fatal("unexpected fullscreen write")
		}
		return nil
	}
	for _, state := range []bool{false, false} {
		tracker.observe(state, request, save)
	}
	focused = true
	for _, state := range []bool{false, false, true, false, false} {
		tracker.observe(state, request, save)
	}
	if attempts != 1 || writes != 1 || *tracker.saved {
		t.Fatalf("attempts=%d writes=%d saved=%v", attempts, writes, *tracker.saved)
	}
}
