//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

func init() {
	hideOwnConsole()
}

// hideOwnConsole 若应用在 Windows 下独占了一个控制台窗口（例如未加 -H windowsgui 双击启动），
// 则主动释放该控制台窗口，避免主窗口背后出现多余的黑框；若从已有终端启动则保留终端输出。
func hideOwnConsole() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	hwnd, _, _ := k32.NewProc("GetConsoleWindow").Call()
	if hwnd == 0 {
		return
	}
	var pids [4]uint32
	n, _, _ := k32.NewProc("GetConsoleProcessList").Call(
		uintptr(unsafe.Pointer(&pids[0])),
		uintptr(len(pids)),
	)
	if n == 1 && pids[0] == uint32(os.Getpid()) {
		_, _, _ = k32.NewProc("FreeConsole").Call()
	}
}
