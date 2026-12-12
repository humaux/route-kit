package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func isClaudeTerminal(input *os.File) bool {
	var state syscall.Termios
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, input.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&state)))
	runtime.KeepAlive(input)
	return err == 0
}
