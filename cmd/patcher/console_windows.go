package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
)

// setupConsole switches the console to UTF-8 so Ukrainian text prints correctly.
func setupConsole() {
	kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	kernel32.NewProc("SetConsoleCP").Call(65001)
}

// interactive: stdin is a real console (double-click or terminal), not the launcher's NUL/pipe.
func interactive() bool {
	var mode uint32
	r, _, _ := kernel32.NewProc("GetConsoleMode").Call(uintptr(syscall.Handle(os.Stdin.Fd())), uintptr(unsafe.Pointer(&mode)))
	return r != 0
}

// showError: when the launcher runs the installer, its output is not shown, so errors get a dialog.
func showError(m string) {
	if interactive() {
		return
	}
	t, _ := syscall.UTF16PtrFromString(m)
	c, _ := syscall.UTF16PtrFromString("Witcher 3: український переклад")
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
