package main

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
)

// htop-like color scheme.
var (
	stHeader   = tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorTeal).Bold(true)
	stBarLow   = tcell.StyleDefault.Foreground(tcell.ColorGreen)
	stBarMid   = tcell.StyleDefault.Foreground(tcell.ColorYellow)
	stBarHigh  = tcell.StyleDefault.Foreground(tcell.ColorRed)
	stText     = tcell.StyleDefault.Foreground(tcell.ColorWhite)
	stDim      = tcell.StyleDefault.Foreground(tcell.ColorAqua)
	stPath     = tcell.StyleDefault.Foreground(tcell.ColorFuchsia)
	stSelected = tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorGreen)
	stZebra    = tcell.StyleDefault
)

var kindStyle = map[string]tcell.Style{
	"exe":  stBarHigh, // executable: red-ish accent like python color_pair(4)
	"flag": stBarMid,  // flags yellow
	"str":  stBarLow,  // quoted strings green
	"path": stPath,    // paths magenta
	"val":  stBarMid,  // flag values yellow
	"arg":  stText,    // plain args white
	"sp":   stText,
}

// puts writes a string at (x, y); tcell clips at the screen edge, so no
// curses-style boundary crashes are possible.
func puts(s tcell.Screen, x, y int, st tcell.Style, str string) {
	col := x
	for _, r := range str {
		s.SetContent(col, y, r, nil, st)
		col++
	}
}

func fillRow(s tcell.Screen, y, w int, st tcell.Style) {
	for x := 0; x < w; x++ {
		s.SetContent(x, y, ' ', nil, st)
	}
}

// hbar draws a pct-filled bar of width w using block runes.
func hbar(s tcell.Screen, x, y, w int, pct float64) { // TUI-R03
	if w < 3 {
		return
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	n := int(pct / 100 * float64(w))
	st := stBarLow
	if pct > 80 {
		st = stBarHigh
	} else if pct > 50 {
		st = stBarMid
	}
	for i := 0; i < w; i++ {
		r := '░'
		if i < n {
			r = '█'
		}
		s.SetContent(x+i, y, r, nil, st)
	}
}

// drawCmd renders a command line with syntax colors within maxw cells.
func drawCmd(s tcell.Screen, x, y int, cmd string, maxw int, sel bool) { // TUI-R04
	col, mw := x, maxw
	for _, t := range tokenizeCmd(cmd) {
		if t.text == "" || mw <= 0 {
			break
		}
		st := kindStyle[t.kind]
		if sel {
			st = stSelected
		}
		for _, r := range t.text {
			if mw <= 0 {
				return
			}
			s.SetContent(col, y, r, nil, st)
			col++
			mw--
		}
	}
}

// draw renders the full frame; mirrors the Python layout.
func draw(s tcell.Screen, st *snapshot, ui *uiState, verbose int) { // TUI-R01
	s.Clear()
	w, h := s.Size()
	if h < 12 || w < 60 { // TUI-R02
		puts(s, 0, 0, stText, "Terminal too small")
		return
	}
	y := 0

	// header bar
	up := st.uptime
	d := int(up.Hours()) / 24
	hr := int(up.Hours()) % 24
	mi := int(up.Minutes()) % 60
	hdr := fmt.Sprintf(" %s  |  UPTIME: %dd %02d:%02d  |  LOAD: %.2f %.2f %.2f  |  TASKS: %d",
		st.host, d, hr, mi, st.load[0], st.load[1], st.load[2], st.ntasks)
	fillRow(s, y, w, stHeader)
	puts(s, 0, y, stHeader, hdr)
	y++

	// CPU meters (2 columns when many cores)
	puts(s, 0, y, tcell.StyleDefault.Bold(true), "  CPU")
	y++
	percents := st.cpus
	n := len(percents)
	cols := 1
	if n > 4 {
		cols = 2
	}
	rows := (n + cols - 1) / cols
	cw := w / cols
	for r := 0; r < rows && y < h-1; r++ {
		fillRow(s, y, w, stZebra)
		for c := 0; c < cols; c++ {
			i := r + c*rows
			if i >= n {
				continue
			}
			p := percents[i]
			xb := c * cw
			lst := stDim
			if p > 50 {
				lst = stBarHigh
			}
			puts(s, xb, y, lst, fmt.Sprintf("  %3d", i))
			hbar(s, xb+6, y, cw-14, p)
			vst := stBarLow
			if p > 50 {
				vst = stBarMid
			}
			puts(s, xb+cw-8, y, vst, fmt.Sprintf("%5.1f%%", p))
		}
		y++
	}

	// Mem + Swap
	half := w / 2
	fillRow(s, y, w, stZebra)
	puts(s, 0, y, tcell.StyleDefault.Bold(true), "  Mem:")
	hbar(s, 7, y, half-17, st.memPct)
	puts(s, half-10, y, pctStyle(st.memPct), fmt.Sprintf("%5.1f%%", st.memPct))
	puts(s, half-3, y, stText, "used:"+fmtBytes(st.memUsed))
	puts(s, half, y, tcell.StyleDefault.Bold(true), "Swp:")
	hbar(s, half+5, y, half-17, st.swapPct)
	puts(s, w-11, y, pctStyle(st.swapPct), fmt.Sprintf("%5.1f%%", st.swapPct))
	puts(s, w-4, y, stText, fmtBytes(st.swapUsed))
	y++

	// Disk (up to 4 mounts)
	if len(st.disks) > 0 && y < h-1 {
		fillRow(s, y, w, stZebra)
		puts(s, 0, y, tcell.StyleDefault.Bold(true), "  Disk:")
		xpos := 7
		for i, dk := range st.disks {
			if i >= 4 || xpos+30 > w {
				break
			}
			puts(s, xpos, y, stDim, fmt.Sprintf("%-6s", dk.dev))
			xpos += 6
			hbar(s, xpos, y, 10, dk.pct)
			xpos += 11
			puts(s, xpos, y, pctStyle(dk.pct), fmt.Sprintf("%3.0f%%", dk.pct))
			xpos += 5
		}
		y++
	}

	// Network
	fillRow(s, y, w, stZebra)
	puts(s, 0, y, tcell.StyleDefault.Bold(true), "  Net:")
	puts(s, 7, y, stBarLow, "RX:"+fmtBps(st.rxBps))
	puts(s, half, y, stBarMid, "TX:"+fmtBps(st.txBps))
	y++

	// Top Mem (top 5 commands by aggregated RSS)
	if len(st.topMem) > 0 {
		fillRow(s, y, w, stZebra)
		puts(s, 0, y, tcell.StyleDefault.Bold(true), "  Top Mem:")
		y++
		maxRss := uint64(1)
		for _, m := range st.topMem {
			if m.rss > maxRss {
				maxRss = m.rss
			}
		}
		for _, m := range st.topMem {
			if y >= h-1 {
				break
			}
			fillRow(s, y, w, stZebra)
			hbar(s, 2, y, w-26, float64(m.rss)/float64(maxRss)*100)
			puts(s, 3, y, stBarMid, fmt.Sprintf("%7s", fmtBytes(m.rss)))
			if m.swap > 0 {
				puts(s, 12, y, stBarHigh, "+"+fmtBytes(m.swap))
			}
			drawCmd(s, w-24, y, " "+truncateRunes(m.name, w-25), w-25, false)
			y++
		}
	}

	// process table
	y++
	sepY := y
	fillRow(s, sepY, w, stHeader)
	si := map[string]string{"cpu": "^", "mem": "  ^", "pid": "^"}[ui.sortKey]
	puts(s, 0, sepY, stHeader, "  PID     USER    CPU%   MEM%    RSS  COMMAND"+si)

	procs := filteredProcs(st.procs, ui.search)
	sortProcs(procs, ui.sortKey, ui.reverse)
	st.procs = procs // keep for key handling

	maxRows := h - sepY - 2
	if maxRows < 1 {
		maxRows = 1
	}
	ui.fixScroll(len(procs), maxRows)
	visible := procs[ui.offset:minInt(ui.offset+maxRows, len(procs))]
	for i, p := range visible {
		rowY := sepY + 1 + i
		if rowY >= h-1 {
			break
		}
		isSel := ui.offset+i == ui.selected
		bg := stZebra
		if isSel {
			bg = stSelected
		} else if i%2 != 0 {
			bg = tcell.StyleDefault
		}
		fillRow(s, rowY, w, bg)
		prefix := fmt.Sprintf("  %5d  %8s  %5.1f%%  %5.1f%%  %4dM  ",
			p.pid, truncateRunes(p.user, 8), p.cpu, p.mem, p.rss>>20)
		pst := bg
		if !isSel && p.cpu > 50 {
			pst = stBarHigh
		}
		puts(s, 0, rowY, pst, prefix)
		drawCmd(s, len(prefix), rowY, p.cmd, w-len(prefix)-1, isSel)
	}

	// footer
	foot := " q:quit  s:sort  r:reverse  /:search  arrows:nav  enter:kill" // TUI-R09
	if ui.searching {
		foot = "Search: " + ui.search + "_"
	} else if ui.search != "" {
		foot += "  search: " + ui.search
	}
	if verbose >= 1 {
		foot += fmt.Sprintf("  [collect %s  %d/%d procs]",
			st.collected.Round(1000), len(visible), len(procs))
	}
	fillRow(s, h-1, w, stHeader)
	puts(s, 0, h-1, stHeader, truncateRunes(foot, w-1))
}

func pctStyle(p float64) tcell.Style {
	if p > 50 {
		return stBarMid
	}
	return stBarLow
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
