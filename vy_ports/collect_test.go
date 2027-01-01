package main

import (
	"errors"
	"testing"

	"github.com/shirou/gopsutil/v4/net"
)

// fakeStats returns a deterministic socket table (PRT-R01).
func fakeStats() []net.ConnectionStat {
	uid := []int32{1000, 1000, 1000, 1000}
	return []net.ConnectionStat{
		{Fd: 3, Family: 2, Type: 1, Laddr: net.Addr{IP: "0.0.0.0", Port: 8080}, Raddr: net.Addr{IP: "0.0.0.0", Port: 0}, Status: "LISTEN", Uids: uid, Pid: 111},
		{Fd: 4, Family: 10, Type: 1, Laddr: net.Addr{IP: "::", Port: 8080}, Raddr: net.Addr{IP: "::", Port: 0}, Status: "LISTEN", Uids: uid, Pid: 111},
		{Fd: 5, Family: 2, Type: 1, Laddr: net.Addr{IP: "10.0.0.1", Port: 40000}, Raddr: net.Addr{IP: "10.0.0.2", Port: 443}, Status: "ESTABLISHED", Uids: uid, Pid: 222},
		{Fd: 6, Family: 2, Type: 2, Laddr: net.Addr{IP: "0.0.0.0", Port: 53}, Raddr: net.Addr{IP: "0.0.0.0", Port: 0}, Status: "NONE", Uids: uid, Pid: 333},
		{Fd: 0, Family: 2, Type: 1, Laddr: net.Addr{IP: "127.0.0.1", Port: 5555}, Raddr: net.Addr{IP: "0.0.0.0", Port: 0}, Status: "LISTEN", Uids: nil, Pid: 0},
		{Fd: 0, Family: 2, Type: 1, Laddr: net.Addr{IP: "1.2.3.4", Port: 0}, Raddr: net.Addr{IP: "0.0.0.0", Port: 0}, Status: "NONE", Uids: nil, Pid: 0},
	}
}

// stubCollect swaps the inventory + process lookups with fakes.
func stubCollect(t *testing.T, stats []net.ConnectionStat, err error) {
	t.Helper()
	oldConn, oldName, oldUser := connSource, procName, procUser
	oldExe, oldCmd, oldPpid := procExe, procCmdline, procPpid
	connSource = func() ([]net.ConnectionStat, error) { return stats, err }
	procExe = func(pid int32) (string, error) {
		exes := map[int32]string{111: "/usr/sbin/nginx", 222: "/usr/bin/curl", 333: "/usr/sbin/dnsmasq", 444: "/usr/bin/node"}
		if e, ok := exes[pid]; ok {
			return e, nil
		}
		return "", errors.New("no such process")
	}
	procCmdline = func(pid int32) (string, error) {
		return "", errors.New("no such process")
	}
	procPpid = func(pid int32) (int32, error) {
		ppids := map[int32]int32{111: 1, 222: 111, 333: 1, 444: 111}
		if p, ok := ppids[pid]; ok {
			return p, nil
		}
		return 1, nil
	}
	procName = func(pid int32) (string, error) {
		names := map[int32]string{111: "nginx", 222: "curl", 333: "dnsmasq"}
		if n, ok := names[pid]; ok {
			return n, nil
		}
		return "", errors.New("no such process")
	}
	procUser = func(pid int32) (string, error) {
		if pid > 0 {
			return "can", nil
		}
		return "", errors.New("no such process")
	}
	t.Cleanup(func() {
		connSource, procName, procUser = oldConn, oldName, oldUser
		procExe, procCmdline, procPpid = oldExe, oldCmd, oldPpid
	})
}

func TestCollectEnrichesAndDegrades(t *testing.T) { // PRT-R01, PRT-R02, PRT-R03
	stubCollect(t, fakeStats(), nil)
	socks, err := collect()
	if err != nil {
		t.Fatal(err)
	}
	if len(socks) != 5 { // the address-less row is omitted — PRT-R09
		t.Fatalf("n=%d", len(socks))
	}
	if socks[0].Proc != "nginx" || socks[0].User != "can" {
		t.Fatalf("enrich failed: %+v", socks[0])
	}
	if socks[4].Proc != "-" || socks[4].User != "-" { // pid 0
		t.Fatalf("pid0 should degrade to '-': %+v", socks[4])
	}
	if socks[0].Proto != "tcp4" || socks[1].Proto != "tcp6" || socks[3].Proto != "udp4" {
		t.Fatalf("proto names: %s %s %s", socks[0].Proto, socks[1].Proto, socks[3].Proto)
	}
}

func TestCollectErrorPropagates(t *testing.T) { // PRT-R01 failure path
	stubCollect(t, nil, errors.New("boom"))
	if _, err := collect(); err == nil {
		t.Fatal("expected error")
	}
}

func TestFilters(t *testing.T) { // PRT-R04
	stubCollect(t, fakeStats(), nil)
	socks, _ := collect()

	byPort := applyFilters(socks, filters{ports: []uint16{8080}})
	if len(byPort) != 2 { // both v4+v6 listeners of pid 111
		t.Fatalf("port filter n=%d", len(byPort))
	}
	byRemotePort := applyFilters(socks, filters{ports: []uint16{443}})
	if len(byRemotePort) != 1 || byRemotePort[0].Proc != "curl" {
		t.Fatalf("remote port filter: %+v", byRemotePort)
	}
	listen := applyFilters(socks, filters{listen: true})
	if len(listen) != 3 {
		t.Fatalf("listen n=%d", len(listen))
	}
	udp := applyFilters(socks, filters{proto: "udp"})
	if len(udp) != 1 || udp[0].Proto != "udp4" {
		t.Fatalf("proto filter: %+v", udp)
	}
	tcp4 := applyFilters(socks, filters{proto: "tcp4"})
	for _, s := range tcp4 {
		if s.Proto != "tcp4" {
			t.Fatalf("exact proto filter leaked %s", s.Proto)
		}
	}
	if len(applyFilters(socks, filters{proto: "tcp6"})) != 1 {
		t.Fatal("tcp6 filter")
	}
	and := applyFilters(socks, filters{ports: []uint16{8080}, listen: true, proc: "NGIN"})
	if len(and) != 2 {
		t.Fatalf("AND filters n=%d", len(and))
	}
	if n := len(applyFilters(socks, filters{pid: 999})); n != 0 {
		t.Fatalf("pid filter n=%d", n)
	}
}

func TestSort(t *testing.T) { // PRT-R05
	stubCollect(t, fakeStats(), nil)
	socks, _ := collect()
	sortSocks(socks, "port")
	if socks[0].LPort != 53 || socks[1].LPort != 5555 {
		t.Fatalf("port sort: %d %d", socks[0].LPort, socks[1].LPort)
	}
	sortSocks(socks, "proc")
	want := []string{"-", "curl", "dnsmasq", "nginx", "nginx"}
	for i, p := range want {
		if socks[i].Proc != p {
			t.Fatalf("proc sort: got %v want %v",
				[]string{socks[0].Proc, socks[1].Proc, socks[2].Proc, socks[3].Proc, socks[4].Proc}, want)
		}
	}
	sortSocks(socks, "bogus") // falls back to port
	if socks[0].LPort != 53 {
		t.Fatal("bad key should sort by port")
	}
}

func TestFriendlyNameThreadSuffix(t *testing.T) { // PRT-R10
	stubCollect(t, fakeStats(), nil)
	oldName := procName
	procName = func(pid int32) (string, error) {
		if pid == 444 {
			return "node-MainThread", nil
		}
		if pid == 555 {
			return "MainThread", nil
		}
		return oldName(pid)
	}
	defer func() { procName = oldName }()

	if got := friendlyName(444); got != "node" { // exe basename wins
		t.Fatalf("friendlyName(444) = %q", got)
	}
	// comm MainThread + no exe + no cmdline -> "-"
	if got := friendlyName(555); got != "-" {
		t.Fatalf("friendlyName(555) = %q", got)
	}
	if got := friendlyName(111); got != "nginx" { // normal comm kept
		t.Fatalf("friendlyName(111) = %q", got)
	}
}

func TestCollectPPid(t *testing.T) { // PRT-R10
	stubCollect(t, fakeStats(), nil)
	socks, _ := collect()
	for _, s := range socks {
		if s.PID == 222 && s.PPid != 111 {
			t.Fatalf("pid 222 ppid = %d, want 111", s.PPid)
		}
	}
}
