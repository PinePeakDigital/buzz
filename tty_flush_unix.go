//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"time"

	"golang.org/x/sys/unix"
)

// drainInput reads and discards input from fd until none has arrived for idle,
// or until limit has elapsed, then flushes whatever is still queued. The caller
// keeps echo off for the duration, so the rest of a multi-line paste that
// ReadPassword left behind is neither echoed nor read by the shell.
func drainInput(fd uintptr, idle, limit time.Duration) {
	deadline := time.Now().Add(limit)
	buf := make([]byte, 4096)
	for {
		wait := minDuration(idle, time.Until(deadline))
		if wait <= 0 {
			break
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, int(wait.Milliseconds()))
		if err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 || fds[0].Revents&unix.POLLIN == 0 {
			break // error, idle, or hangup/invalid fd with nothing to read
		}
		m, err := unix.Read(int(fd), buf)
		if err == unix.EINTR {
			continue
		}
		if err != nil || m == 0 {
			break // read error or EOF/hangup
		}
	}
	discardPendingInput(fd)
}
