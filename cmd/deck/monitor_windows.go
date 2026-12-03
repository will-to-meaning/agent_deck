package main

import (
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	monitorFromWindow   = terminalUser32.NewProc("MonitorFromWindow")
	getMonitorInfo      = terminalUser32.NewProc("GetMonitorInfoW")
	enumDisplayMonitors = terminalUser32.NewProc("EnumDisplayMonitors")
	getWindowRect       = terminalUser32.NewProc("GetWindowRect")
	setWindowPos        = terminalUser32.NewProc("SetWindowPos")
	isZoomed            = terminalUser32.NewProc("IsZoomed")
	showWindow          = terminalUser32.NewProc("ShowWindow")
)

type terminalRect struct{ left, top, right, bottom int32 }

type terminalMonitorInfo struct {
	size          uint32
	monitor, work terminalRect
	flags         uint32
	device        [32]uint16
}

func (info terminalMonitorInfo) deviceName() string {
	return windows.UTF16ToString(info.device[:])
}

func readTerminalMonitor(handle uintptr) (terminalMonitorInfo, bool) {
	info := terminalMonitorInfo{size: uint32(unsafe.Sizeof(terminalMonitorInfo{}))}
	ok, _, _ := getMonitorInfo.Call(handle, uintptr(unsafe.Pointer(&info)))
	return info, ok != 0
}

func monitorOfWindow(host uintptr) (terminalMonitorInfo, bool) {
	const nearestMonitor = 2
	handle, _, _ := monitorFromWindow.Call(host, nearestMonitor)
	if handle == 0 {
		return terminalMonitorInfo{}, false
	}
	return readTerminalMonitor(handle)
}

// EnumDisplayMonitors invokes its callback synchronously. Serialize searches
// so the Win32 callback can use Go state without passing a Go pointer.
var terminalMonitorSearch struct {
	sync.Mutex
	name   string
	result terminalMonitorInfo
}

var findTerminalMonitorCallback = windows.NewCallback(func(handle, _, _, _ uintptr) uintptr {
	info, ok := readTerminalMonitor(handle)
	if ok && strings.EqualFold(info.deviceName(), terminalMonitorSearch.name) {
		terminalMonitorSearch.result = info
		return 0
	}
	return 1
})

func findTerminalMonitor(name string) (terminalMonitorInfo, bool) {
	terminalMonitorSearch.Lock()
	defer terminalMonitorSearch.Unlock()
	terminalMonitorSearch.name, terminalMonitorSearch.result = name, terminalMonitorInfo{}
	enumDisplayMonitors.Call(0, 0, findTerminalMonitorCallback, 0)
	info := terminalMonitorSearch.result
	return info, info.size != 0
}

func moveTerminalToMonitor(host uintptr, fullscreen bool, current terminalMonitorInfo, name string) {
	target, ok := findTerminalMonitor(name)
	if !ok {
		return
	}
	rect := target.monitor
	maximized, _, _ := isZoomed.Call(host)
	if !fullscreen {
		var original terminalRect
		if maximized != 0 {
			showWindow.Call(host, 9)       // SW_RESTORE
			defer showWindow.Call(host, 3) // SW_MAXIMIZE
		}
		if ok, _, _ := getWindowRect.Call(host, uintptr(unsafe.Pointer(&original))); ok == 0 {
			return
		}
		rect = relocateTerminalRect(original, current.work, target.work)
	}
	const flags = 0x0010 | 0x0004 // SWP_NOACTIVATE | SWP_NOZORDER
	setWindowPos.Call(host, 0, uintptr(rect.left), uintptr(rect.top),
		uintptr(rect.right-rect.left), uintptr(rect.bottom-rect.top), flags)
}

func relocateTerminalRect(rect, from, to terminalRect) terminalRect {
	width := min(rect.right-rect.left, to.right-to.left)
	height := min(rect.bottom-rect.top, to.bottom-to.top)
	x := min(max(to.left+rect.left-from.left, to.left), to.right-width)
	y := min(max(to.top+rect.top-from.top, to.top), to.bottom-height)
	return terminalRect{x, y, x + width, y + height}
}

type terminalMonitorTracker struct {
	saved, observed string
	restoring       bool
}

func (t *terminalMonitorTracker) observe(current string, allowMove bool, move func(string), save func(string) error) error {
	if current == "" {
		return nil
	}
	if t.restoring {
		if allowMove {
			t.restoring, t.observed = false, current
			if !strings.EqualFold(t.saved, current) {
				move(t.saved)
			}
		}
		return nil
	}
	if strings.EqualFold(current, t.observed) {
		return nil
	}
	if !strings.EqualFold(current, t.saved) {
		if err := save(current); err != nil {
			return err
		}
		t.saved = current
	}
	t.observed = current
	return nil
}
