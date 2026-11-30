//go:build linux

package main

import "golang.org/x/sys/unix"

// discardPendingInput drops unread bytes from the terminal input queue
// (tcflush TCIFLUSH), the last step of drainInput, so the lines of a multi-line paste that ReadPassword did
// not consume are not read by the shell after buzz exits.
func discardPendingInput(fd uintptr) {
	_ = unix.IoctlSetInt(int(fd), unix.TCFLSH, unix.TCIFLUSH)
}
