//go:build !windows

package codexchat

import "github.com/gdamore/tcell/v2"

const hasNativeClipboard = false

func nativeClipboardText() string { return "" }

func writeClipboard(screen tcell.Screen, text string) error {
	screen.SetClipboard([]byte(text))
	return nil
}
