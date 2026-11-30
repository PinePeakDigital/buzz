//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package main

// discardPendingInput is a no-op where tcflush is unavailable (Windows).
func discardPendingInput(fd uintptr) {}
