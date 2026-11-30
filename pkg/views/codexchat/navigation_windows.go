//go:build windows

package codexchat

import "golang.org/x/sys/windows"

const watchCtrl = true

var ctrlKeyState = windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")

func nativeCtrlDown() bool {
	state, _, _ := ctrlKeyState.Call(0x11)
	return state&0x8000 != 0
}
