// vynfs reports health of NFS mounts: options, RPC stats
// (RTT, retransmissions, timeouts) from /proc/self/mountstats and a live
// stat-latency probe per mount point.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type mount struct {
	dev, mnt, server, export, opts string
	xprt                           map[string]string
	events                         map[string]int64
	perOp                          map[string][]float64 // op -> [ops, rtt_ms]
}

func main() { // CLI-R01, CLI-R06, CLI-R08
	os.Exit(run(os.Args[1:], "/proc/self/mountstats", os.Stdout, os.Stderr))
}

// run parses flags and prints the per-mount report. Exit codes: 0 ok,
// 1 operational (no mounts), 2 flag misuse. CLI-R01, CLI-R06, CLI-R08
func run(args []string, statsPath string, w, errW io.Writer) int {
	fs := flag.NewFlagSet("vynfs", flag.ContinueOnError)
	fs.SetOutput(errW)
	verbose := fs.Int("v", 0, "verbosity level (-v, -vv, -vvv)")
	serverSSH := fs.String("server", "", "also query the NFS server via ssh (user@host or bare host for root)")
	watch := fs.Bool("watch", false, "live TUI dashboard (htop-style)")
	showVersion := fs.Bool("version", false, "print version and exit")
	if err := fs.Parse(args); err != nil { // CLI-R08
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *showVersion { // CLI-R11
		fmt.Fprintf(w, "vynfs %s\n", version)
		return 0
	}
	if *watch { // CLI-R07
		dashboard()
		return 0
	}
	mounts := parseMountstats(statsPath)
	if len(mounts) == 0 { // CLI-R01
		fmt.Fprintln(w, "no NFS mounts found")
		return 1
	}
	for _, m := range mounts {
		report(w, m)
		if *serverSSH != "" || *verbose >= 2 { // CLI-R06
			serverReport(w, m, *serverSSH)
		}
	}
	return 0
}

// serverReport ssh's into the NFS server (a Proxmox host in this setup)
// and prints load, nfsd saturation and export disk pressure.
func serverReport(w io.Writer, m *mount, serverSSH string) { // CLI-R05, A02
	target := serverSSH
	if target == "" {
		target = "root@" + m.server
	}
	out, err := exec.Command("ssh", "-o", "ConnectTimeout=4", "-o", "BatchMode=yes",
		target, `uptime | sed 's/.*load/load/';`+
			`echo "threads: $(cat /proc/fs/nfsd/threads 2>/dev/null)";`+
			`cat /proc/net/rpc/nfsd 2>/dev/null | awk '/^th/{print "nfsd th: threads="$2" full-enqueue="$4" (th10%=drops when busy)"}';`+
			`iostat -dx 1 2 2>/dev/null | awk 'NR>3 && $1~/sd|nvme|zd/{u=$NF} END{}';`+
			`for d in $(awk '{print $2}' /proc/exports | sort -u); do printf "export %s: " $d; df -h $d | tail -1 | awk '{print $4" free"}'; done;`+
			`awk '/Dirty|Writeback|NFS_Unstable/{print}' /proc/meminfo`,
	).Output()
	if err != nil {
		fmt.Fprintf(w, "  server: ssh %s failed: %v\n", target, err)
		return
	}
	fmt.Fprintln(w, "  server:")
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fmt.Fprintf(w, "    %s\n", l)
	}
}

func report(w io.Writer, m *mount) { // CLI-R02, CLI-R03
	fmt.Fprintf(w, "=== %s\n", m.mnt)
	fmt.Fprintf(w, "  server: %s:%s (%s)\n", m.server, m.export, m.dev)
	if m.opts != "" {
		fmt.Fprintf(w, "  options: %s\n", m.opts)
		if strings.Contains(m.opts, "soft") {
			fmt.Fprintln(w, "  WARN: soft mount — I/O errors return to callers after timeo")
		}
	}
	// xprt line carries RTT smoothing metrics
	if m.xprt != nil {
		fmt.Fprintf(w, "  xprt: proto=%s sends=%s recvs=%s badxids=%s maxslots=%s\n",
			m.xprt["proto"], m.xprt["sends"], m.xprt["recvs"],
			m.xprt["badxids"], m.xprt["maxslots"])
	}
	if b, ok := m.events["inoderevalidates"]; ok && b > 0 {
		fmt.Fprintf(w, "  revalidations: %d (attr cache churn)\n", b)
	}
	// per-op cumulative stats: [ops, timeouts, rtt_ms]
	if len(m.perOp) > 0 {
		fmt.Fprintln(w, "  ops:")
		for _, op := range []string{"NULL", "READ", "WRITE", "GETATTR", "LOOKUP", "ACCESS", "READDIR", "READDIRPLUS", "STATFS", "FSINFO", "OPEN", "CLOSE", "SETATTR", "REMOVE", "MKDIR", "COMMIT"} {
			if v, ok := m.perOp[op]; ok && len(v) >= 3 && v[0] > 0 {
				fmt.Fprintf(w, "    %-12s n=%-9d timeouts=%-6d avg_rtt=%.2fms\n",
					op, int64(v[0]), int64(v[1]), v[2]/v[0])
			}
		}
	}
	// live probe: stat the mount dir a few times
	probe(w, m.mnt, m.server, 0)
}

func probe(w io.Writer, dir, host string, verbose int) { // CLI-R04, A03
	var best, worst, sum time.Duration
	n := 3
	for i := 0; i < n; i++ {
		t0 := time.Now()
		_, err := os.Stat(dir)
		d := time.Since(t0)
		if err != nil {
			fmt.Fprintf(w, "  probe: stat failed: %v\n", err)
			return
		}
		if i == 0 || d < best {
			best = d
		}
		if d > worst {
			worst = d
		}
		sum += d
	}
	avg := sum / time.Duration(n)
	status := "ok"
	if avg > 200*time.Millisecond {
		status = "SLOW"
	}
	fmt.Fprintf(w, "  probe: stat avg=%s best=%s worst=%s [%s]\n",
		avg.Round(time.Microsecond), best.Round(time.Microsecond), worst.Round(time.Microsecond), status)
	// also ping the server when cheap
	if verbose >= 1 && host != "" {
		if out, err := exec.Command("ping", "-c1", "-W2", "-q", host).Output(); err == nil {
			fmt.Print(string(out))
		}
	}
}

// parseMountstats reads a mountstats file for nfs entries.
func parseMountstats(path string) []*mount { // MS-R08
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var ms []*mount
	var cur *mount
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "device ") { // MS-R01
			f := strings.Fields(line)
			fstype := ""
			for i, tok := range f {
				if tok == "fstype" && i+1 < len(f) {
					fstype = f[i+1]
				}
			}
			if strings.HasPrefix(fstype, "nfs") {
				cur = &mount{dev: f[1], xprt: map[string]string{}, events: map[string]int64{}, perOp: map[string][]float64{}}
				// device <dev> mounted on <mnt> with fstype nfs4 [mountaddr x.x.x.x]
				for i, tok := range f {
					if tok == "on" && i+1 < len(f) {
						cur.mnt = f[i+1] // MS-R02
					}
					if tok == "mountaddr" && i+1 < len(f) {
						cur.server = f[i+1]
					}
				}
				if parts := strings.SplitN(f[1], ":", 2); len(parts) == 2 { // MS-R02, MS-R03
					cur.export = parts[1]
					if cur.server == "" {
						cur.server = parts[0]
					}
				}
				ms = append(ms, cur)
			} else {
				cur = nil
			}
			continue
		}
		if cur == nil {
			continue
		}
		f := strings.Fields(line)
		switch {
		case strings.HasPrefix(line, "opts:"):
			cur.opts = strings.TrimSpace(line[5:]) // MS-R04
		case strings.HasPrefix(line, "xprt:"): // MS-R05
			// xprt: tcp 890 1 0 0 0 76482 76482 0 191850 0 124 3185004 93
			// fields: proto port bindv4 ? ? sends recvs ? xids ? retrans? timeouts srtt(us)
			// per nfs docs: tcp slots sends recvs binds connects ... timeouts srtt
			// tcp: proto port bindcnt conncnt conntime idletime sends recvs
			// badxids inflight backlog maxslots ...
			if len(f) >= 11 {
				cur.xprt["proto"] = f[1]
				cur.xprt["sends"] = f[7]
				cur.xprt["recvs"] = f[8]
				cur.xprt["badxids"] = f[9]
				cur.xprt["inflight"] = f[10]
				cur.xprt["backlog"] = f[11]
				if len(f) > 12 {
					cur.xprt["maxslots"] = f[12]
				}
			}
		case strings.HasPrefix(line, "events:"): // MS-R06
			// cumulative counter pairs (name not given; values positional)
			if len(f) >= 27 {
				if v, err := strconv.ParseInt(f[26], 10, 64); err == nil {
					cur.events["inoderevalidates"] = v
				}
			}
		case strings.HasPrefix(line, "per-op"):
			// "per-op statistics" header, then lines: OP name
		default: // MS-R07
			// per-op: <op>: ops ntrans timeouts sent sent_ntrans recv
			// recv_ntrans queue_ms rtt_ms exec_ms errors%
			if len(f) >= 10 && strings.HasSuffix(f[0], ":") {
				op := strings.TrimSuffix(f[0], ":")
				ops, err1 := strconv.ParseFloat(f[1], 64)
				timeouts, _ := strconv.ParseFloat(f[3], 64)
				rtt, _ := strconv.ParseFloat(f[7], 64)
				if err1 == nil {
					cur.perOp[op] = []float64{ops, timeouts, rtt}
				}
			}
		}
	}
	return ms
}
