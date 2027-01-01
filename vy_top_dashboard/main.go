// vytop is an htop-like live system monitor: per-core CPU bars,
// memory/swap, disk, network rates, top-memory commands and a
// sortable/searchable process table with kill support.
package main

import (
	"flag"
	"io"
	"fmt"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/shirou/gopsutil/v4/process"
)

var (
	interval = flag.Duration("i", time.Second, "refresh interval (e.g. 500ms, 2s)") // TUI-R11
	sortFlag = flag.String("sort", "cpu", "initial sort column: cpu, mem, pid")
	verbose  = flag.Int("v", 0, "verbosity level (-v, -vv, -vvv)")
	showVer  = flag.Bool("version", false, "print version and exit")
)

// uiState holds interactive state (selection, scroll, sort, search).
type uiState struct {
	sortKey   string
	reverse   bool
	search    string
	searching bool
	offset    int
	selected  int
}

// fixScroll keeps selected/offset within the filtered list bounds.
func (u *uiState) fixScroll(n, maxRows int) { // TUI-R06
	if u.selected >= n {
		u.selected = n - 1
	}
	if u.selected < 0 {
		u.selected = 0
	}
	if u.selected >= u.offset+maxRows {
		u.offset = u.selected - maxRows + 1
	}
	if u.selected < u.offset {
		u.offset = u.selected
	}
	if u.offset < 0 {
		u.offset = 0
	}
}

// printVersion writes "vytop <semver>" (TUI-R15).
func printVersion(w io.Writer) {
	fmt.Fprintf(w, "vytop %s\n", version)
}

// usage prints the TUI-R12 usage text (name, version, keys, flags).
func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, "vytop %s — htop-like system monitor\n\n", version)
	fmt.Fprintf(out, "Usage: vytop [flags]\n\nKeys: q quit · s sort · r reverse · / search\n      arrows/PgUp/PgDn/Home/End navigate · enter kill\n\nFlags:\n")
	flag.PrintDefaults()
}

func main() { // TUI-R11, TUI-R12, TUI-R15
	flag.Usage = usage
	flag.Parse()
	if *showVer { // TUI-R15
		printVersion(flag.CommandLine.Output())
		return
	}

	ui := &uiState{sortKey: *sortFlag, reverse: true}
	if err := run(ui, *interval); err != nil {
		fmt.Fprintln(os.Stderr, "vytop:", err)
		os.Exit(1)
	}
}

// run owns the tcell screen, the tick loop and key dispatch.
func run(ui *uiState, every time.Duration) error {
	s, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := s.Init(); err != nil {
		return err
	}
	defer s.Fini()

	events := make(chan tcell.Event, 16)
	go func() {
		for {
			ev := s.PollEvent()
			if ev == nil {
				return
			}
			events <- ev
		}
	}()

	c := newCollector()
	tick := time.NewTicker(every)
	defer tick.Stop()

	st := c.collect()
	for {
		draw(s, st, ui, *verbose)
		s.Show()
		select {
		case <-tick.C:
			st = c.collect()
		case ev := <-events:
			switch e := ev.(type) {
			case *tcell.EventResize: // TUI-R14
				s.Sync()
			case *tcell.EventKey:
				if handleKey(ui, e, st) {
					return nil
				}
			}
		}
	}
}

// handleKey returns true when the app should quit.
func handleKey(ui *uiState, e *tcell.EventKey, st *snapshot) bool { // TUI-R05, TUI-R06, TUI-R13
	if ui.searching {
		return searchKey(ui, e)
	}
	n := len(st.procs)
	switch e.Key() {
	case tcell.KeyRune:
		switch e.Rune() {
		case 'q':
			return true
		case 's':
			keys := []string{"cpu", "mem", "pid"}
			i := 0
			for k, v := range keys {
				if v == ui.sortKey {
					i = k
				}
			}
			ui.sortKey = keys[(i+1)%len(keys)]
		case 'r':
			ui.reverse = !ui.reverse
		case '/':
			ui.search = ""
			ui.searching = true
			ui.offset, ui.selected = 0, 0
		}
	case tcell.KeyCtrlC:
		return true
	case tcell.KeyUp:
		if ui.selected > 0 {
			ui.selected--
		}
	case tcell.KeyDown:
		if ui.selected < n-1 {
			ui.selected++
		}
	case tcell.KeyPgUp:
		ui.selected = maxInt(0, ui.selected-10)
	case tcell.KeyPgDn:
		ui.selected = minInt(n-1, ui.selected+10)
	case tcell.KeyHome:
		ui.selected, ui.offset = 0, 0
	case tcell.KeyEnd:
		ui.selected = n - 1
	case tcell.KeyEnter:
		killSelected(st, ui.selected)
	case tcell.KeyEscape:
		ui.search = ""
	}
	return false
}

// searchKey handles input while the search prompt is active.
func searchKey(ui *uiState, e *tcell.EventKey) bool { // TUI-R07
	switch e.Key() {
	case tcell.KeyEnter:
		ui.searching = false
	case tcell.KeyEscape:
		ui.search, ui.searching = "", false
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if ui.search != "" {
			ui.search = string([]rune(ui.search)[:len([]rune(ui.search))-1])
		}
	case tcell.KeyRune:
		ui.search += string(e.Rune())
	case tcell.KeyCtrlC:
		return true
	}
	return false
}

// killSelected terminates the currently highlighted process (SIGTERM on
// unix, Terminate on Windows), mirroring the Python version.
func killSelected(st *snapshot, sel int) { // TUI-R08, A02
	if sel < 0 || sel >= len(st.procs) {
		return
	}
	if p, err := process.NewProcess(st.procs[sel].pid); err == nil {
		_ = p.Terminate()
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
