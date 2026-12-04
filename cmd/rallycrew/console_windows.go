package main

import (
	"os"
	"syscall"
)

// A desktop-subsystem executable can still run the recorder in a PowerShell
// console. Keep redirected pipes intact for logging and scripted clients.
func attachParentConsole() {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	ok, _, _ := kernel.NewProc("AttachConsole").Call(uintptr(^uint32(0)))
	if ok == 0 {
		return
	}
	for _, stream := range []**os.File{&os.Stdout, &os.Stderr} {
		if _, err := (*stream).Stat(); err == nil {
			continue
		}
		if console, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			*stream = console
		}
	}
}
