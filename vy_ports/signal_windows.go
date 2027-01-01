//go:build windows

package main

import (
	"errors"
	"os"
	"strings"
)

// ErrGone is the platform error for a dead process (used by tests).
var ErrGone = os.ErrProcessDone

// signalProc terminates the process; Windows has no signal semantics, so
// TERM and KILL both map to a hard kill (PRT-R07).
func signalProc(pid int32, _ bool) error {
	p, err := os.FindProcess(int(pid))
	if err != nil {
		return err
	}
	return p.Kill()
}

// gone reports whether err means the process already exited (PRT-R08).
func gone(err error) bool {
	return errors.Is(err, os.ErrProcessDone) ||
		strings.Contains(err.Error(), "already") ||
		strings.Contains(err.Error(), "invalid parameter")
}
