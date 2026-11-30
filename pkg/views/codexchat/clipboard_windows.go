//go:build windows

package codexchat

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const hasNativeClipboard = true

var (
	clipboardUser32   = windows.NewLazySystemDLL("user32.dll")
	clipboardKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard     = clipboardUser32.NewProc("OpenClipboard")
	closeClipboard    = clipboardUser32.NewProc("CloseClipboard")
	getClipboardData  = clipboardUser32.NewProc("GetClipboardData")
	globalSize        = clipboardKernel32.NewProc("GlobalSize")
	globalLock        = clipboardKernel32.NewProc("GlobalLock")
	globalUnlock      = clipboardKernel32.NewProc("GlobalUnlock")
	copyMemory        = clipboardKernel32.NewProc("RtlMoveMemory")
)

func nativeClipboardText() string {
	const unicodeText = 13
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if opened, _, _ := openClipboard.Call(0); opened == 0 {
		return ""
	}
	defer closeClipboard.Call()
	handle, _, _ := getClipboardData.Call(unicodeText)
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
