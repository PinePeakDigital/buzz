//go:build windows

package main

import (
	"time"

	"golang.org/x/sys/windows"
)

// drainInput discards console input until none has arrived for idle, or until
// limit has elapsed, so the rest of a multi-line paste that ReadPassword left
// behind is not read by the shell after buzz exits.
func drainInput(fd uintptr, idle, limit time.Duration) {
	h := windows.Handle(fd)
	deadline := time.Now().Add(limit)
	for {
		wait := minDuration(idle, time.Until(deadline))
		if wait <= 0 {
			break
		}
		ev, err := windows.WaitForSingleObject(h, uint32(wait.Milliseconds()))
		if err != nil || ev != windows.WAIT_OBJECT_0 {
			break // error or idle
		}
		if windows.FlushConsoleInputBuffer(h) != nil {
			break
		}
	}
	_ = windows.FlushConsoleInputBuffer(h)
}
