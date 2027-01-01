package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// simScreen renders a frame into tcell's simulation screen (CLI-R07).
func TestFrameRenders(t *testing.T) { // CLI-R07
	stubCollect(t, fakeStats(), nil)
	socks, _ := collect()
	sc := tcell.NewSimulationScreen("UTF-8")
	if err := sc.Init(); err != nil {
		t.Fatal(err)
	}
	sc.SetSize(100, 30)
	defer sc.Fini()

	ui := &wState{sortKey: "port"}
	frame(sc, ui, socks, 1)

	cells, _, _ := sc.GetContents()
	var lines []string
	w, h := sc.Size()
	for y := 0; y < h; y++ {
		var b []rune
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			if len(c.Runes) > 0 {
				b = append(b, c.Runes[0])
			}
		}
		lines = append(lines, string(b))
	}
	out := ""
	for _, l := range lines {
		out += l + "\n"
	}
	for _, want := range []string{"vyport", "PROTO", "PROCESS", "nginx"} {
		if !contains(out, want) {
			t.Fatalf("frame missing %q:\n%s", want, out)
		}
	}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}

func TestHandleKeyQuit(t *testing.T) { // CLI-R07
	ui := &wState{sortKey: "port"}
	if handleKey(ui, tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)) {
		t.Fatal("Ctrl+C should quit")
	}
	if handleKey(ui, tcell.NewEventKey(tcell.KeyRune, 'q', 0)) {
		t.Fatal("q should quit")
	}
}

func TestHandleKeySortCycle(t *testing.T) { // CLI-R07
	ui := &wState{sortKey: "port"}
	handleKey(ui, tcell.NewEventKey(tcell.KeyRune, 's', 0))
	if ui.sortKey != "pid" {
		t.Fatalf("sort=%s", ui.sortKey)
	}
}

func TestHandleKeySearch(t *testing.T) { // CLI-R07
	ui := &wState{sortKey: "port"}
	handleKey(ui, tcell.NewEventKey(tcell.KeyRune, '/', 0))
	if !ui.searchMode {
		t.Fatal("/ should enter search")
	}
	handleKey(ui, tcell.NewEventKey(tcell.KeyRune, 'n', 0))
	handleKey(ui, tcell.NewEventKey(tcell.KeyRune, 'g', 0))
	if ui.search != "ng" {
		t.Fatalf("search=%q", ui.search)
	}
	handleKey(ui, tcell.NewEventKey(tcell.KeyEscape, 0, 0))
	if ui.searchMode || ui.search != "" {
		t.Fatal("esc should clear search")
	}
}

func TestKillOverlayFlow(t *testing.T) { // CLI-R10
	sent := stubSignal(t, nil)
	ui := &wState{sortKey: "port", confirm: &socket{PID: 111, Proc: "nginx"}}
	// cancel with n
	handleKey(ui, tcell.NewEventKey(tcell.KeyRune, 'n', 0))
	if ui.confirm != nil || len(*sent) != 0 {
		t.Fatal("n should cancel without signalling")
	}
	// confirm with y
	ui.confirm = &socket{PID: 111, Proc: "nginx"}
	handleKey(ui, tcell.NewEventKey(tcell.KeyRune, 'y', 0))
	if ui.confirm != nil || len(*sent) != 1 || (*sent)[0] != 111 {
		t.Fatalf("y should signal once: %v", *sent)
	}
}
