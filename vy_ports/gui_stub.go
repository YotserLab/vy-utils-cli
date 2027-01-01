//go:build !gui

// gui_stub.go — placeholder for the optional Fyne GUI. The real
// implementation (gui_fyne.go) is only compiled with the `gui` build tag
// because it requires CGO and X11/OpenGL development headers;
// `make gui` handles that (GUI-R06).
package main

import (
	"fmt"
	"io"
)

// guiRun reports that this binary was built without GUI support (GUI-R06).
func guiRun(_ opts, errW io.Writer) int {
	fmt.Fprintln(errW, "vyport: this build has no GUI: rebuild with `make gui` "+
		"(requires gcc + libgl1-mesa-dev + xorg-dev on Linux)")
	return 1
}
