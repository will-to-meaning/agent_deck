package main

import (
	"fmt"
	"os"
	"time"
	"unsafe"

	"github.com/kira-peter/agent_deck/pkg/core"
	"golang.org/x/sys/windows"
)

var (
	terminalUser32   = windows.NewLazySystemDLL("user32.dll")
	getConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")
	getAncestor      = terminalUser32.NewProc("GetAncestor")
	getClassName     = terminalUser32.NewProc("GetClassNameW")
	getWindowStyle   = terminalUser32.NewProc("GetWindowLongW")
	getForeground    = terminalUser32.NewProc("GetForegroundWindow")
	sendInput        = terminalUser32.NewProc("SendInput")
	getAsyncKeyState = terminalUser32.NewProc("GetAsyncKeyState")
)

// Resolve the owner of our ConPTY window, including after a tab is moved.
func terminalFullscreen() (uintptr, bool) {
	console, _, _ := getConsoleWindow.Call()
	if console == 0 {
		return 0, false
	}
	host, _, _ := getAncestor.Call(console, 3) // GA_ROOTOWNER
	var name [128]uint16
	n, _, _ := getClassName.Call(host, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	if windows.UTF16ToString(name[:n]) != "CASCADIA_HOSTING_WINDOW_CLASS" {
		return 0, false
	}
	style, _, _ := getWindowStyle.Call(host, uintptr(^uint32(15))) // GWL_STYLE
	if style == 0 {
		return 0, false
	}
	return host, style&0x80000000 != 0 // Windows Terminal sets WS_POPUP in fullscreen.
}

// INPUT contains an aligned union whose largest member is MOUSEINPUT.
type terminalKeyInput struct {
	kind uint32
	key  struct {
		virtual, scan    uint16
		flags, timestamp uint32
		extra            uintptr
		padding          [8]byte
	}
}

func requestTerminalF11(host uintptr) bool {
	for _, vk := range []uintptr{0x10, 0x11, 0x12, 0x5b, 0x5c, 0x7a} {
		state, _, _ := getAsyncKeyState.Call(vk)
		if state&0x8000 != 0 {
			return false
		}
	}
	foreground, _, _ := getForeground.Call()
	if foreground != host {
		return false
	}
	var input [2]terminalKeyInput
	for i := range input {
		input[i].kind = 1
		input[i].key.virtual = 0x7a
		input[i].key.scan = 0x57
	}
	input[1].key.flags = 2 // KEYEVENTF_KEYUP
	n, _, _ := sendInput.Call(2, uintptr(unsafe.Pointer(&input[0])), unsafe.Sizeof(input[0]))
	return n == 2
}

type fullscreenTracker struct {
	saved                *bool
	restoring, requested bool
}

func (t *fullscreenTracker) observe(full bool, request func() bool, save func(bool) error) error {
	if t.restoring {
		if full != *t.saved {
			if !t.requested {
				t.requested = request()
			}
			return nil
		}
		t.restoring = false
	}
	if t.saved != nil && *t.saved == full {
		return nil
	}
	if err := save(full); err != nil {
		return err
	}
	t.saved = &full
	return nil
}

func restoreFullscreen(config *core.Config) func() {
	stored := config.GetDisplay().Fullscreen
	tracker := fullscreenTracker{saved: stored, restoring: stored != nil}
	stop, done := make(chan struct{}), make(chan struct{})
	observe := func(allowRequest bool) {
		host, full := terminalFullscreen()
		if host == 0 {
			return
		}
		err := tracker.observe(full, func() bool { return allowRequest && requestTerminalF11(host) }, func(value bool) error {
			return config.UpdateDisplay(func(d *core.DisplayConfig) { d.Fullscreen = &value })
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "AgentDeck:", err)
		}
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for {
			observe(true)
			select {
			case <-ticker.C:
			case <-stop:
				observe(false)
				return
			}
		}
	}()
	return func() { close(stop); <-done }
}
