//go:build windows

package codexchat

import (
	"runtime"
	"strings"
	"unsafe"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/sys/windows"
)

const hasNativeClipboard = true
const clipboardUnicodeText = 13

var (
	clipboardUser32   = windows.NewLazySystemDLL("user32.dll")
	clipboardKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard     = clipboardUser32.NewProc("OpenClipboard")
	closeClipboard    = clipboardUser32.NewProc("CloseClipboard")
	getClipboardData  = clipboardUser32.NewProc("GetClipboardData")
	emptyClipboard    = clipboardUser32.NewProc("EmptyClipboard")
	setClipboardData  = clipboardUser32.NewProc("SetClipboardData")
	createWindowEx    = clipboardUser32.NewProc("CreateWindowExW")
	destroyWindow     = clipboardUser32.NewProc("DestroyWindow")
	globalAlloc       = clipboardKernel32.NewProc("GlobalAlloc")
	globalFree        = clipboardKernel32.NewProc("GlobalFree")
	globalSize        = clipboardKernel32.NewProc("GlobalSize")
	globalLock        = clipboardKernel32.NewProc("GlobalLock")
	globalUnlock      = clipboardKernel32.NewProc("GlobalUnlock")
	copyMemory        = clipboardKernel32.NewProc("RtlMoveMemory")
)

func nativeClipboardText() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if opened, _, _ := openClipboard.Call(0); opened == 0 {
		return ""
	}
	defer closeClipboard.Call()
	handle, _, _ := getClipboardData.Call(clipboardUnicodeText)
	if handle == 0 {
		return ""
	}
	size, _, _ := globalSize.Call(handle)
	units := int(size / 2)
	if units <= 0 {
		return ""
	}
	address, _, _ := globalLock.Call(handle)
	if address == 0 {
		return ""
	}
	defer globalUnlock.Call(handle)
	buffer := make([]uint16, units)
	_, _, _ = copyMemory.Call(uintptr(unsafe.Pointer(&buffer[0])), address, uintptr(units)*2)
	runtime.KeepAlive(buffer)
	return windows.UTF16ToString(buffer)
}

func writeClipboard(_ tcell.Screen, text string) error {
	data, err := windows.UTF16FromString(strings.ReplaceAll(text, "\n", "\r\n"))
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// A message-only window provides clipboard ownership without appearing.
	class := [7]uint16{'S', 'T', 'A', 'T', 'I', 'C'}
	const messageOnlyParent = ^uintptr(2)
	hwnd, _, err := createWindowEx.Call(
		0, uintptr(unsafe.Pointer(&class[0])), 0, 0, 0, 0, 0, 0, messageOnlyParent, 0, 0, 0,
	)
	if hwnd == 0 {
		return err
	}
	defer destroyWindow.Call(hwnd)
	size := uintptr(len(data)) * 2
	const movable = 2
	handle, _, err := globalAlloc.Call(movable, size)
	if handle == 0 {
		return err
	}
	defer func() {
		if handle != 0 {
			globalFree.Call(handle)
		}
	}()
	buffer, _, err := globalLock.Call(handle)
	if buffer == 0 {
		return err
	}
	copyMemory.Call(buffer, uintptr(unsafe.Pointer(&data[0])), size)
	runtime.KeepAlive(data)
	globalUnlock.Call(handle)
	if opened, _, err := openClipboard.Call(hwnd); opened == 0 {
		return err
	}
	defer closeClipboard.Call()
	if emptied, _, err := emptyClipboard.Call(); emptied == 0 {
		return err
	}
	if written, _, err := setClipboardData.Call(clipboardUnicodeText, handle); written == 0 {
		return err
	}
	handle = 0
	return nil
}
