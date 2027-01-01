// watch.go — live TUI: refresh table, sort/search keys, k kill overlay
// (CLI-R07, CLI-R10).
package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

var sortKeys = []string{"port", "pid", "proto", "proc", "state"} // CLI-R07

// wState is the interactive state of the watch view.
type wState struct {
	sortKey    string
	search     string
	searchMode bool
	sel, off   int
	cur        *socket // selected row for k
	confirm    *socket // pending k kill (CLI-R10)
	killMsg    string
}

// put writes s at (x,y) in st style.
func put(sc tcell.Screen, x, y int, st tcell.Style, s string) {
	for i, r := range s {
		sc.SetContent(x+i, y, r, nil, st)
	}
}

// frame draws one refresh of the table (CLI-R07).
func frame(sc tcell.Screen, ui *wState, socks []socket, inter time.Duration) {
	sc.Clear()
	w, _ := sc.Size()
	base := tcell.StyleDefault
	hdr := base.Bold(true)
	dim := base.Foreground(tcell.ColorGray)

	title := fmt.Sprintf(" vyport %s · %d socket(s) · every %s ", version, len(socks), inter)
	put(sc, 0, 0, hdr, title)
	if ui.searchMode || ui.search != "" {
		put(sc, 0, 1, base, fmt.Sprintf("Search: %s", ui.search))
	} else {
		put(sc, 0, 1, dim, " s sort · / search · k kill · q quit ")
	}
	put(sc, 0, 2, hdr, fmt.Sprintf("%-6s %-24s %-24s %-12s %-8s %-12s %s",
		"PROTO", "LOCAL", "REMOTE", "STATE", "PID", "USER", "PROCESS"))

	vis := socks
	if ui.search != "" { // / filter — CLI-R07
		var f []socket
		for _, s := range socks {
			line := fmt.Sprintf("%s %s:%d %s:%d %s %d %s %s",
				s.Proto, s.LAddr, s.LPort, s.RAddr, s.RPort, s.State, s.PID, s.User, s.Proc)
			if strings.Contains(strings.ToLower(line), strings.ToLower(ui.search)) {
				f = append(f, s)
			}
		}
		vis = f
	}
	sortSocks(vis, ui.sortKey)
	if ui.sel >= len(vis) {
		ui.sel = len(vis) - 1
	}
	if ui.sel < 0 {
		ui.sel = 0
	}
	_, h := sc.Size()
	maxRows := h - 5
	if maxRows < 0 {
		maxRows = 0
	}
	if ui.sel < ui.off {
		ui.off = ui.sel
	}
	if ui.sel >= ui.off+maxRows {
		ui.off = ui.sel - maxRows + 1
	}
	rev := base.Reverse(true)
	for i := ui.off; i < len(vis) && i-ui.off < maxRows; i++ {
		s := vis[i]
		st := base
		if i == ui.sel {
			st = rev
		}
		pid := "-"
		if s.PID > 0 {
			pid = fmt.Sprintf("%d", s.PID)
		}
		line := fmt.Sprintf("%-6s %-24s %-24s %-12s %-8s %-12s %s",
			s.Proto, addr(s.LAddr, s.LPort), addr(s.RAddr, s.RPort),
			s.State, pid, s.User, s.Proc)
		put(sc, 0, 3+i-ui.off, st, line)
	}
	if ui.confirm != nil { // kill overlay — CLI-R10
		msg := fmt.Sprintf(" Kill PID %d (%s)? [Y/n] ", ui.confirm.PID, ui.confirm.Proc)
		put(sc, 2, 3, base.Reverse(true), msg)
	}
	if ui.killMsg != "" {
		put(sc, 0, h-1, dim, ui.killMsg)
	}
	_ = w
	sc.Show()
}

// handleKey dispatches one key event; returns false to quit (CLI-R07).
func handleKey(ui *wState, ev *tcell.EventKey) bool {
	if ui.confirm != nil { // overlay grabs keys — CLI-R10
		switch {
		case ev.Key() == tcell.KeyEscape, ev.Rune() == 'n', ev.Rune() == 'N':
			ui.confirm = nil
			ui.killMsg = "kill cancelled"
		case ev.Rune() == 'y', ev.Rune() == 'Y', ev.Key() == tcell.KeyEnter:
			pid := ui.confirm.PID
			err := signaler(pid, false) // SIGTERM
			if err != nil {
				ui.killMsg = fmt.Sprintf("pid %d failed: %v", pid, err)
			} else {
				ui.killMsg = fmt.Sprintf("killed %s", procLabel(pid))
			}
			ui.confirm = nil
		}
		return true
	}
	if ui.searchMode {
		switch ev.Key() { // CLI-R07
		case tcell.KeyEnter:
			ui.searchMode = false
		case tcell.KeyEscape:
			ui.searchMode, ui.search = false, ""
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if len(ui.search) > 0 {
				ui.search = ui.search[:len(ui.search)-1]
			}
		case tcell.KeyRune:
			ui.search += string(ev.Rune())
		case tcell.KeyCtrlC:
			return false
		}
		return true
	}
	switch {
	case ev.Key() == tcell.KeyCtrlC, ev.Rune() == 'q':
		return false
	case ev.Rune() == 's': // cycle sort keys — CLI-R07
		i := 0
		for k, v := range sortKeys {
			if v == ui.sortKey {
				i = k
			}
		}
		ui.sortKey = sortKeys[(i+1)%len(sortKeys)]
	case ev.Rune() == '/':
		ui.searchMode, ui.search = true, ""
	case ev.Key() == tcell.KeyUp:
		ui.sel--
	case ev.Key() == tcell.KeyDown:
		ui.sel++
	case ev.Key() == tcell.KeyPgUp:
		ui.sel -= 10
	case ev.Key() == tcell.KeyPgDn:
		ui.sel += 10
	case ev.Rune() == 'k': // CLI-R10
		ui.confirm = ui.cur
	}
	return true
}

// watchRun owns the screen and the tick loop (CLI-R07, CLI-R10).
func watchRun(socks []socket, o opts, w, errW io.Writer) int {
	_ = w
	sc, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintf(errW, "vyport: %v\n", err)
		return 1
	}
	if err := sc.Init(); err != nil {
		fmt.Fprintf(errW, "vyport: %v\n", err)
		return 1
	}
	defer sc.Fini()

	ui := &wState{sortKey: o.sortKey}
	cur := socks
	tick := time.NewTicker(o.inter)
	defer tick.Stop()
	events := make(chan tcell.Event, 16)
	quit := make(chan struct{})
	go sc.ChannelEvents(events, quit)

	collectErr := ""
	for {
		ui.cur = visAt(cur, ui)
		frame(sc, ui, cur, o.inter)
		if collectErr != "" {
			ui.killMsg = collectErr
		}
		select {
		case ev := <-events:
			if k, ok := ev.(*tcell.EventKey); ok && !handleKey(ui, k) {
				return 0
			}
			if _, ok := ev.(*tcell.EventResize); ok {
				sc.Sync()
			}
		case <-tick.C:
			c, err := collect()
			if err != nil {
				collectErr = fmt.Sprintf("collect: %v", err)
			} else {
				collectErr = ""
				cur = applyFilters(c, o.f)
			}
		}
	}
}

// visAt computes the currently visible/selected socket for kill (CLI-R10).
func visAt(socks []socket, ui *wState) *socket {
	if ui.search != "" {
		var f []socket
		for _, s := range socks {
			line := fmt.Sprintf("%s %s:%d %s:%d %s %d %s %s",
				s.Proto, s.LAddr, s.LPort, s.RAddr, s.RPort, s.State, s.PID, s.User, s.Proc)
			if strings.Contains(strings.ToLower(line), strings.ToLower(ui.search)) {
				f = append(f, s)
			}
		}
		socks = f
	}
	sortSocks(socks, ui.sortKey)
	if ui.sel < 0 || ui.sel >= len(socks) {
		return nil
	}
	return &socks[ui.sel]
}
