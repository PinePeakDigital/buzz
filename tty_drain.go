package main

import "time"

const (
	// drainIdle is how long the terminal input must stay silent before the
	// drain after a hidden read is considered finished.
	drainIdle = 150 * time.Millisecond
	// drainMax bounds the drain when input keeps arriving.
	drainMax = 2 * time.Second
)

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
