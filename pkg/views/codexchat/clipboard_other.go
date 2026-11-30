//go:build !windows

package codexchat

const hasNativeClipboard = false

func nativeClipboardText() string { return "" }
