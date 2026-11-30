//go:build !windows

package codexchat

const watchCtrl = false

func nativeCtrlDown() bool { return false }
