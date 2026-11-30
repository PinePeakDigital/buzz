//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package main

// discardPendingInput is a no-op where tcflush is unavailable (Windows, solaris, aix, plan9, js).
func discardPendingInput(fd uintptr) {}
