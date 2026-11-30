//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !windows

package main

import "time"

// drainInput is a no-op where neither tcflush nor FlushConsoleInputBuffer is
// available (solaris, aix, plan9, js).
func drainInput(fd uintptr, idle, limit time.Duration) {}
