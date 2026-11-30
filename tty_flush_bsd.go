//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package main

import "golang.org/x/sys/unix"

// discardPendingInput drops unread bytes from the terminal input queue, so the
// lines of a multi-line paste that ReadPassword did not consume are not read
// by the shell after buzz exits. BSD and macOS spell tcflush(TCIFLUSH) as
// TIOCFLUSH with a pointer to FREAD.
func discardPendingInput(fd uintptr) {
	_ = unix.IoctlSetPointerInt(int(fd), unix.TIOCFLUSH, fread)
}

// fread is the BSD FREAD flag: flush the read (input) queue.
const fread = 1
