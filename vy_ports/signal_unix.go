//go:build !windows

package main

import (
	"errors"
	"syscall"
)

// ErrGone is the platform error for a dead process (used by tests).
var ErrGone = syscall.ESRCH

// signalProc sends SIGTERM, or SIGKILL when kill is set (PRT-R07).
func signalProc(pid int32, kill bool) error {
	sig := syscall.SIGTERM
	if kill {
		sig = syscall.SIGKILL
	}
	return syscall.Kill(int(pid), sig)
}

// gone reports whether err means the process already exited (PRT-R08).
func gone(err error) bool {
	return errors.Is(err, syscall.ESRCH)
}
