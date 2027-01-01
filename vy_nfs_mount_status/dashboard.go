// dashboard.go — live TUI (htop-style) for NFS mounts: per-op rates,
// RTT, probe latency sparkline and server health. No external deps:
// plain ANSI escapes + terminal raw mode via stty.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// tick renders the whole frame; Ctrl+C or 'q' exits.
func dashboard() { // CLI-R07, CLI-R10, A01
	restore := rawMode()
	defer restore()
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigc)

	keys := make(chan rune, 8)
	go func() {
		buf := make([]byte, 1)
		for {
			if n, err := os.Stdin.Read(buf); err == nil && n > 0 {
				keys <- rune(buf[0])
			}
		}
	}()

	var prev map[string][]float64
	var prevT time.Time
	var hist []float64
	server := ""
	srvAt := time.Now().Add(-time.Minute)
	srvCache := ""
	tick := time.NewTicker(time.Second)

	for {
		ms := parseMountstats("/proc/self/mountstats")
		if len(ms) == 0 { // CLI-R07: nothing to watch
			fmt.Print("\033[2J\033[Hno NFS mounts found\n")
			return
		}
		m := ms[0] // A01
		now := time.Now()
		frame := render(m, prev, now.Sub(prevT), &hist, srvCache)
		if now.Sub(srvAt) > 10*time.Second {
			srvAt = now
			if server == "" {
				server = "root@" + m.server
			}
			go func(t string) {
				out, err := exec.Command("ssh", "-o", "ConnectTimeout=3",
					"-o", "BatchMode=yes", t,
					`awk -v l="$(cut -d' ' -f1-3 /proc/loadavg)" '{print "load "l" nfsd_th="$(NF)}' /proc/fs/nfsd/threads /dev/null 2>/dev/null; cat /proc/fs/nfsd/threads`).Output()
				if err == nil {
					srvCache = strings.TrimSpace(string(out))
				}
			}(server)
		}
		fmt.Print("\033[H" + frame + "\033[J")
		prev, prevT = m.perOp, now
		select {
		case <-tick.C:
		case <-sigc:
			fmt.Print("\033[2J\033[H")
			return
		case k := <-keys:
			if k == 'q' || k == 3 {
				fmt.Print("\033[2J\033[H")
				return
			}
		}
	}
}

func rawMode() func() {
	exec.Command("stty", "-F", "/dev/tty", "cbreak", "-echo").Run()
	fmt.Print("\033[?25l\033[2J\033[H")
	return func() {
		exec.Command("stty", "-F", "/dev/tty", "-cbreak", "echo").Run()
		fmt.Print("\033[?25h")
	}
}

func render(m *mount, prev map[string][]float64, dt time.Duration, hist *[]float64, srv string) string { // CLI-R09
	var b strings.Builder
	fmt.Fprintf(&b, "vynfs  %s  %s:%s  %.0fs\n",
		m.mnt, m.server, m.export, dt.Seconds())
	if strings.Contains(m.opts, "soft") {
		b.WriteString("mount: SOFT (soft,timeo=150) — erros voltam ao processo\n")
	}
	// probe + sparkline
	lat := probeLatency(m.mnt)
	*hist = append(*hist, float64(lat.Microseconds()))
	if len(*hist) > 40 {
		*hist = (*hist)[len(*hist)-40:]
	}
	fmt.Fprintf(&b, "probe: %-10s %s\n\n", lat.Round(time.Microsecond), spark(*hist))
	// per-op table: rate/s since last frame + avg rtt of the delta
	b.WriteString("op          ops/s   t/o/s   avg_rtt   \n")
	secs := dt.Seconds()
	if secs <= 0 {
		secs = 1
	}
	for _, op := range []string{"READ", "WRITE", "COMMIT", "GETATTR", "LOOKUP",
		"ACCESS", "READDIR", "READDIRPLUS", "STATFS", "OPEN", "CLOSE", "SETATTR", "REMOVE"} {
		cur, ok := m.perOp[op]
		if !ok {
			continue
		}
		ops, tmo, rtt := cur[0], cur[1], cur[2]
		if p, ok := prev[op]; ok {
			ops, tmo, rtt = ops-p[0], tmo-p[1], rtt-p[2]
		}
		avg := 0.0
		if ops > 0 {
			avg = rtt / ops
		}
		fmt.Fprintf(&b, "%-11s %7.1f %6.1f %8.2fms %s\n",
			op, ops/secs, tmo/secs, avg, bar(avg, 200))
	}
	if srv != "" {
		fmt.Fprintf(&b, "\nserver: %s\n", firstLine(srv))
	}
	b.WriteString("\n'q' or Ctrl+C to quit — refreshing 1s")
	return b.String()
}

func probeLatency(dir string) time.Duration { // CLI-R07
	t0 := time.Now()
	_, _ = os.Stat(dir)
	return time.Since(t0)
}

var sparkChars = []rune("▁▂▃▄▅▆▇█")

func spark(vals []float64) string {
	max := 1.0
	for _, v := range vals {
		if v > max {
			max = v
		}
	}
	var sb strings.Builder
	for _, v := range vals {
		i := int(v / max * float64(len(sparkChars)-1))
		sb.WriteRune(sparkChars[i])
	}
	return sb.String()
}

func bar(ms, scale float64) string {
	if ms < 0 {
		ms = 0
	}
	n := int(ms / scale * 20)
	if n > 20 {
		n = 20
	}
	return strings.Repeat("█", n)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
