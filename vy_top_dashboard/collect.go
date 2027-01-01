package main

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// diskInfo is one mounted filesystem row.
type diskInfo struct {
	dev   string
	pct   float64
	used  uint64
	total uint64
}

// procInfo is one row of the process table.
type procInfo struct {
	pid  int32
	user string
	cpu  float64
	mem  float64
	rss  uint64
	swap uint64
	cmd  string
}

// memItem aggregates RSS/swap of processes sharing the same command key.
type memItem struct {
	name string
	rss  uint64
	swap uint64
}

// snapshot is a full frame of system metrics.
type snapshot struct {
	host      string
	uptime    time.Duration
	load      [3]float64
	ntasks    int
	cpus      []float64
	memPct    float64
	memUsed   uint64
	swapPct   float64
	swapUsed  uint64
	disks     []diskInfo
	rxBps     float64
	txBps     float64
	topMem    []memItem
	procs     []procInfo
	collected time.Duration
}

// collector keeps state between samples (net counters, process objects
// for meaningful per-process CPU percentages).
type collector struct {
	prevRx, prevTx uint64
	prevT          time.Time
	procs          map[int32]*process.Process
}

func newCollector() *collector { // COL-R02, COL-R03
	c := &collector{procs: map[int32]*process.Process{}}
	if ios, err := net.IOCounters(false); err == nil && len(ios) > 0 {
		c.prevRx, c.prevTx = ios[0].BytesRecv, ios[0].BytesSent
	}
	c.prevT = time.Now()
	// prime per-cpu sampler so the first frame shows deltas, not since-boot
	_, _ = cpu.Percent(0, true)
	return c
}

// collect gathers one frame. Errors are tolerated per metric so a
// partial snapshot still renders.
func (c *collector) collect() *snapshot { // COL-R01, COL-R09
	t0 := time.Now()
	st := &snapshot{}

	if info, err := host.Info(); err == nil {
		st.host = info.Hostname
	}
	if up, err := host.Uptime(); err == nil {
		st.uptime = time.Duration(up) * time.Second
	}
	if avg, err := load.Avg(); err == nil {
		st.load = [3]float64{avg.Load1, avg.Load5, avg.Load15}
	}
	if pids, err := process.Pids(); err == nil {
		st.ntasks = len(pids)
	}
	if pcts, err := cpu.Percent(0, true); err == nil {
		st.cpus = pcts
	}
	if vm, err := mem.VirtualMemory(); err == nil {
		st.memPct, st.memUsed = vm.UsedPercent, vm.Used
	}
	if sw, err := mem.SwapMemory(); err == nil {
		st.swapPct, st.swapUsed = sw.UsedPercent, sw.Used
	}
	st.disks = c.collectDisks()
	st.rxBps, st.txBps = c.collectNet()
	c.collectProcs(st)
	st.topMem = topMemByCmd(st.procs, 5)
	st.collected = time.Since(t0)
	return st
}

func (c *collector) collectDisks() []diskInfo { // COL-R10
	parts, err := disk.Partitions(false)
	if err != nil {
		return nil
	}
	var out []diskInfo
	for _, p := range parts {
		u, err := disk.Usage(p.Mountpoint)
		if err != nil {
			continue
		}
		dev := p.Device
		if i := strings.LastIndexByte(dev, '/'); i >= 0 {
			dev = dev[i+1:]
		}
		out = append(out, diskInfo{dev: truncateRunes(dev, 6), pct: u.UsedPercent, used: u.Used, total: u.Total})
	}
	return out
}

func (c *collector) collectNet() (rx, tx float64) { // COL-R03
	ios, err := net.IOCounters(false)
	now := time.Now()
	if err != nil || len(ios) == 0 {
		return 0, 0
	}
	dt := now.Sub(c.prevT).Seconds()
	if dt > 0 {
		rx = float64(ios[0].BytesRecv-c.prevRx) / dt
		tx = float64(ios[0].BytesSent-c.prevTx) / dt
	}
	c.prevRx, c.prevTx = ios[0].BytesRecv, ios[0].BytesSent
	c.prevT = now
	return rx, tx
}

// collectProcs fills st.procs keeping *process.Process objects alive in
// c.procs so CPUPercent returns a delta since the previous sample.
func (c *collector) collectProcs(st *snapshot) { // COL-R04
	ps, err := process.Processes()
	if err != nil {
		return
	}
	seen := make(map[int32]bool, len(ps))
	for _, p := range ps {
		seen[p.Pid] = true
		c.procs[p.Pid] = p // keep object for next-tick CPU delta
		var pi procInfo
		pi.pid = p.Pid
		if u, err := p.Username(); err == nil { // COL-R05
			pi.user = u
			if i := strings.LastIndexAny(u, "\\/"); i >= 0 {
				pi.user = u[i+1:]
			}
		}
		if pi.user == "" {
			pi.user = "?"
		}
		if v, err := p.CPUPercent(); err == nil {
			pi.cpu = v
		}
		if v, err := p.MemoryPercent(); err == nil {
			pi.mem = float64(v)
		}
		if mi, err := p.MemoryInfo(); err == nil && mi != nil {
			pi.rss = mi.RSS
			pi.swap = mi.Swap
		}
		pi.cmd = procCmd(p)
		st.procs = append(st.procs, pi)
	}
	// drop stale process objects
	for pid := range c.procs {
		if !seen[pid] {
			delete(c.procs, pid)
		}
	}
}

// procCmd returns the joined command line (or process name fallback),
// sanitized and truncated for display.
func procCmd(p *process.Process) string { // COL-R06, COL-R07
	args, err := p.CmdlineSlice()
	if err == nil && len(args) > 0 {
		return truncateRunes(sanitize(strings.Join(args, " ")), 200)
	}
	name, err := p.Name()
	if err != nil || name == "" {
		return "?"
	}
	return truncateRunes(sanitize(name), 200)
}

// topMemByCmd aggregates RSS/swap per command key and returns the top n.
func topMemByCmd(procs []procInfo, n int) []memItem { // COL-R08
	type acc struct{ rss, swap uint64 }
	m := map[string]*acc{}
	for _, pi := range procs {
		key := truncateRunes(pi.cmd, 40)
		a, ok := m[key]
		if !ok {
			a = &acc{}
			m[key] = a
		}
		a.rss += pi.rss
		a.swap += pi.swap
	}
	out := make([]memItem, 0, len(m))
	for k, a := range m {
		out = append(out, memItem{name: k, rss: a.rss, swap: a.swap})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rss > out[j].rss })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// sortProcs orders the table by the ui sort key/direction.
func sortProcs(procs []procInfo, key string, reverse bool) { // COL-R11
	less := map[string]func(a, b procInfo) bool{
		"cpu": func(a, b procInfo) bool { return a.cpu < b.cpu },
		"mem": func(a, b procInfo) bool { return a.mem < b.mem },
		"pid": func(a, b procInfo) bool { return a.pid < b.pid },
	}[key]
	if less == nil {
		less = func(a, b procInfo) bool { return a.cpu < b.cpu }
	}
	sort.SliceStable(procs, func(i, j int) bool {
		if reverse {
			return less(procs[j], procs[i])
		}
		return less(procs[i], procs[j])
	})
}

// filteredProcs applies the search string (cmd substring or pid match).
func filteredProcs(procs []procInfo, search string) []procInfo { // COL-R12
	if search == "" {
		return procs
	}
	low := strings.ToLower(search)
	out := make([]procInfo, 0, len(procs))
	for _, p := range procs {
		if strings.Contains(strings.ToLower(p.cmd), low) ||
			strings.Contains(strconv.Itoa(int(p.pid)), search) {
			out = append(out, p)
		}
	}
	return out
}
