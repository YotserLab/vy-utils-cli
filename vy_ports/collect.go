// collect.go — socket inventory: collect, enrich, filter, sort (PRT-R01..R05).
package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// socket is one row of kernel connection state plus owning-process data (PRT-R01).
type socket struct {
	Proto string `json:"proto"`
	LAddr string `json:"laddr"`
	LPort uint32 `json:"lport"`
	RAddr string `json:"raddr"`
	RPort uint32 `json:"rport"`
	State string `json:"state"`
	PID   int32  `json:"pid"`
	UID   int32  `json:"uid"`
	Proc  string `json:"proc"`
	User  string `json:"user"`
	PPid  int32  `json:"ppid"`
	Exe   string `json:"exe"`
}

// filters combine with AND over the inventory (PRT-R04).
type filters struct {
	ports  []uint16 // -port comma list; empty = any
	pid    int32    // -pid; 0 = any
	proc   string   // -proc substring, case-insensitive
	proto  string   // -proto tcp|udp|all
	listen bool     // -listen
}

// connSource is the socket table provider — swapped by tests (PRT-R01).
var connSource = func() ([]net.ConnectionStat, error) {
	return net.Connections("all")
}

// procName/procUser resolve process fields; swapped by tests (PRT-R03).
var procName = func(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Name()
}
var procUser = func(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Username()
}

// procExe/procCmdline/procPpid enrich the label and the tree (PRT-R10).
var procExe = func(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Exe()
}
var procCmdline = func(pid int32) (string, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "", err
	}
	return p.Cmdline()
}
var procPpid = func(pid int32) (int32, error) {
	p, err := process.NewProcess(pid)
	if err != nil {
		return 0, err
	}
	return p.Ppid()
}

// friendlyName resolves the display label: comm unless it is a thread
// name, then the exe basename, then cmdline[0], then "-" (PRT-R10).
func friendlyName(pid int32) string {
	n, err := procName(pid)
	if err != nil || n == "" {
		return "-"
	}
	if n != "MainThread" && !strings.HasSuffix(n, "-MainThread") {
		return n
	}
	if exe, err := procExe(pid); err == nil && exe != "" {
		return filepath.Base(exe)
	}
	if cmd, err := procCmdline(pid); err == nil && cmd != "" {
		return filepath.Base(strings.Fields(cmd)[0])
	}
	return "-"
}

// protoName maps the connection family+type to a short protocol label (PRT-R01).
func protoName(c net.ConnectionStat) string {
	v := "4"
	if c.Family == 10 { // AF_INET6
		v = "6"
	}
	switch c.Type {
	case 1: // SOCK_STREAM
		return "tcp" + v
	case 2: // SOCK_DGRAM
		return "udp" + v
	default:
		return fmt.Sprintf("t%d", c.Type)
	}
}

// uidOf returns the first UID or -1 (PRT-R01).
func uidOf(c net.ConnectionStat) int32 {
	if len(c.Uids) == 0 {
		return -1
	}
	return c.Uids[0]
}

// collect builds the socket inventory and enriches each row with process
// fields; unresolvable PIDs/dead processes degrade to "-" (PRT-R01..R03).
func collect() ([]socket, error) {
	stats, err := connSource()
	if err != nil {
		return nil, err
	}
	socks := make([]socket, 0, len(stats))
	for _, c := range stats {
		if c.Laddr.Port == 0 && c.Raddr.Port == 0 { // PRT-R09
			continue
		}
		s := socket{
			Proto: protoName(c),
			LAddr: c.Laddr.IP, LPort: c.Laddr.Port,
			RAddr: c.Raddr.IP, RPort: c.Raddr.Port,
			State: c.Status,
			PID:   c.Pid,
			UID:   uidOf(c),
			Proc:  "-",
			User:  "-",
		}
		if s.PID > 0 { // PRT-R02, PRT-R03, PRT-R10
			s.Proc = friendlyName(s.PID)
			s.Exe = "-"
			if u, err := procUser(s.PID); err == nil {
				s.User = u
			}
			if pp, err := procPpid(s.PID); err == nil {
				s.PPid = pp
			}
			if e, err := procExe(s.PID); err == nil && e != "" {
				s.Exe = e
			}
		}
		socks = append(socks, s)
	}
	return socks, nil
}

// matchPorts reports whether the socket matches the -port list on either end (PRT-R04).
func matchPorts(s socket, ports []uint16) bool {
	if len(ports) == 0 {
		return true
	}
	for _, p := range ports {
		if s.LPort == uint32(p) || s.RPort == uint32(p) {
			return true
		}
	}
	return false
}

// matchProto filters by tcp|udp family or exact tcp4/tcp6/udp4/udp6 (PRT-R04).
func matchProto(s socket, proto string) bool {
	switch proto {
	case "", "all":
		return true
	case "tcp", "udp":
		return strings.HasPrefix(s.Proto, proto)
	default:
		return s.Proto == proto
	}
}

// applyFilters returns the subset matching every active filter (PRT-R04).
func applyFilters(socks []socket, f filters) []socket {
	out := make([]socket, 0, len(socks))
	for _, s := range socks {
		if !matchPorts(s, f.ports) || !matchProto(s, f.proto) {
			continue
		}
		if f.pid != 0 && s.PID != f.pid {
			continue
		}
		if f.proc != "" && !strings.Contains(strings.ToLower(s.Proc), strings.ToLower(f.proc)) {
			continue
		}
		if f.listen && s.State != "LISTEN" {
			continue
		}
		out = append(out, s)
	}
	return out
}

// sortSocks orders by the -sort key (PRT-R05).
func sortSocks(socks []socket, key string) {
	less := map[string]func(a, b socket) bool{
		"port":  func(a, b socket) bool { return a.LPort < b.LPort },
		"pid":   func(a, b socket) bool { return a.PID < b.PID },
		"proto": func(a, b socket) bool { return a.Proto < b.Proto },
		"proc":  func(a, b socket) bool { return a.Proc < b.Proc },
		"state": func(a, b socket) bool { return a.State < b.State },
	}
	l, ok := less[key]
	if !ok {
		l = less["port"]
	}
	sort.SliceStable(socks, func(i, j int) bool {
		if l(socks[i], socks[j]) != l(socks[j], socks[i]) {
			return l(socks[i], socks[j])
		}
		return socks[i].PID < socks[j].PID // stable secondary key
	})
}
