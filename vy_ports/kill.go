// kill.go — resolve the PIDs bound to a port and signal them (PRT-R06..R08,
// CLI-R04..R06).
package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// signaler signals a PID (TERM; KILL when the flag is set) — swapped by
// tests (PRT-R07).
var signaler = signalProc

// resolveTargets returns the unique PIDs bound to port on LISTEN sockets,
// from a fresh collect — the listing may be stale (PRT-R06, D03).
func resolveTargets(port uint16) ([]int32, error) {
	socks, err := collect()
	if err != nil {
		return nil, err
	}
	seen := map[int32]bool{}
	var pids []int32
	for _, s := range socks {
		if s.State == "LISTEN" && s.LPort == uint32(port) && s.PID > 0 && !seen[s.PID] {
			seen[s.PID] = true
			pids = append(pids, s.PID)
		}
	}
	return pids, nil
}

// procLabel renders "pid (name)" for prompts and result lines.
func procLabel(pid int32) string {
	n, err := procName(pid)
	if err != nil || n == "" {
		return fmt.Sprintf("%d", pid)
	}
	return fmt.Sprintf("%d (%s)", pid, n)
}

// confirm asks "[y/N]" on the terminal; non-tty stdin without -y aborts
// (CLI-R05, D04).
func confirm(in io.Reader, tty bool, pid int32, port uint16) bool {
	fmt.Fprintf(out2w, "Kill PID %s on :%d? [y/N] ", procLabel(pid), port)
	if !tty {
		fmt.Fprintln(out2w)
		return false
	}
	line, _ := bufio.NewReader(in).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(line), "y")
}

// out2w is the prompt/result writer — set by run() to stdout.
var out2w io.Writer

// killPort signals every PID bound to port; returns the per-PID results
// (CLI-R04, CLI-R06, PRT-R07, PRT-R08).
func killPort(port uint16, force, sig9 bool, in io.Reader, tty bool, w io.Writer) (int, []string) {
	pids, err := resolveTargets(port)
	if err != nil {
		fmt.Fprintf(w, "vyport: collect failed: %v\n", err)
		return 1, nil
	}
	if len(pids) == 0 {
		fmt.Fprintf(w, "no process listening on :%d\n", port)
		return 1, nil
	}
	var results []string
	failed := false
	for _, pid := range pids {
		if !force && !confirm(in, tty, pid, port) {
			results = append(results, fmt.Sprintf("pid %d skipped", pid))
			continue
		}
		err := signaler(pid, sig9)
		switch {
		case err == nil:
			results = append(results, fmt.Sprintf("killed %s", procLabel(pid)))
		case gone(err): // PRT-R08
			results = append(results, fmt.Sprintf("pid %d already gone", pid))
		default:
			failed = true
			results = append(results, fmt.Sprintf("pid %d failed: %v", pid, err))
		}
	}
	for _, r := range results {
		fmt.Fprintln(w, r)
	}
	if failed {
		return 1, results
	}
	return 0, results
}
