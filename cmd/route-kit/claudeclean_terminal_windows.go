package main

import (
	"os"
	"runtime"
	"syscall"
)

func isClaudeTerminal(input *os.File) bool {
	var mode uint32
	err := syscall.GetConsoleMode(syscall.Handle(input.Fd()), &mode)
	runtime.KeepAlive(input)
	return err == nil
}
