//go:build !gui

// Package gui hosts the optional Fyne GUI (system-tray aware). It is
// only compiled with the `gui` build tag because it requires CGO and
// X11/OpenGL development headers; `make gui` handles that.
package gui

import (
	"errors"

	"vycpulimit/internal/cpufreq"
)

// Run reports that this binary was built without GUI support.
func Run(_ cpufreq.Provider, _ int, _ string) error {
	return errors.New("this build has no GUI: rebuild with `make gui` " +
		"(requires gcc + libgl1-mesa-dev + xorg-dev on Linux)")
}
