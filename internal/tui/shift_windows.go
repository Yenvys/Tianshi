package tui

import "syscall"

var asyncKeyState = syscall.NewLazyDLL("user32.dll").NewProc("GetAsyncKeyState")

// shiftHeld bertanya langsung ke Windows, karena konsol membuang Shift dari Shift+Enter dan Ctrl+Shift+C
// kalau terminalnya tidak memakai protokol keyboard kitty.
func shiftHeld() bool {
	state, _, _ := asyncKeyState.Call(0x10)
	return state&0x8000 != 0
}
