//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestDrainInputConsumesQueuedBytes(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := w.WriteString("line2\nline3\n"); err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	drainInput(r.Fd(), 20*time.Millisecond, time.Second)
	fds := []unix.PollFd{{Fd: int32(r.Fd()), Events: unix.POLLIN}}
	if n, _ := unix.Poll(fds, 0); n != 0 {
		t.Fatal("input still pending after drain")
	}
}

func TestDrainInputHonoursHardCap(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		defer w.Close()
		for {
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
				if _, err := w.WriteString("x"); err != nil {
					return
				}
			}
		}
	}()
	start := time.Now()
	drainInput(r.Fd(), 250*time.Millisecond, 500*time.Millisecond)
	if d := time.Since(start); d < 400*time.Millisecond || d > 2*time.Second {
		t.Fatalf("drain took %v, want about the 500ms cap", d)
	}
}

func TestDrainInputReturnsOnIdle(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	start := time.Now()
	drainInput(r.Fd(), 50*time.Millisecond, 5*time.Second)
	if d := time.Since(start); d < 50*time.Millisecond || d > 2*time.Second {
		t.Fatalf("idle drain took %v, want about 50ms", d)
	}
}

func TestDrainInputReturnsOnHangup(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	w.Close()
	start := time.Now()
	drainInput(r.Fd(), 5*time.Second, 5*time.Second)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("drain on a closed pipe took %v, want an immediate return", d)
	}
}
